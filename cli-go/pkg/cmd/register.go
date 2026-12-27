// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bufio"
	"context"
	"fmt"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"io"
	"os"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/following"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/projection"
	"github.com/polis-sites/polis/cli-go/pkg/publish"
	"github.com/polis-sites/polis/cli-go/pkg/render"
	"github.com/polis-sites/polis/cli-go/pkg/stream"
	polisurl "github.com/polis-sites/polis/cli-go/pkg/url"
)

// allowDisplayFlag registers a domain even though it is the display website of
// another polis site: the explicit answer a script gives in place of the
// question register asks a person.
const allowDisplayFlag = "allow-display-website"

// displayCheckWait is the longest register waits for that check, which is a
// warning only: with announceWait for the registration itself, a discovery
// service that never answers holds the command for seconds.
const displayCheckWait = 4 * time.Second

func handleRegister(args []string) {
	fs := newFlagSet("register")
	allowDisplay := fs.Bool(allowDisplayFlag, false, "Register even if the domain is the display website of another polis site")
	parseArgs(fs, args, noArgs, "[--allow-display-website]")

	dir := getDataDir()

	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory")
	}

	// Load discovery config from env
	discoveryURL := resolvedDiscoveryURL()
	if discoveryURL == "" {
		exitDSOff("registering")
	}

	// Get domain from POLIS_BASE_URL
	baseURL := os.Getenv("POLIS_BASE_URL")
	if baseURL == "" {
		exitErrorCode(codeNotReady, "POLIS_BASE_URL not set")
	}
	domain := polisurl.ExtractDomain(baseURL)
	if domain == "" {
		exitErrorCode(codeNotReady, "Could not extract domain from POLIS_BASE_URL")
	}

	// Load private key
	privKey, err := loadPrivateKey(dir)
	if err != nil {
		exitErrorCode(codeNotReady, "Failed to load private key: %v", err)
	}

	// A display website is not a polis site: registering one lists the person
	// twice. Ask before going on (warn, never refuse).
	checkCtx, cancel := context.WithTimeout(context.Background(), displayCheckWait)
	display := projection.DisplayedBy(checkCtx, nil, discoveryURL, domain)
	cancel()
	proceed, err := confirmRegisterDespiteDisplay(domain, display, *allowDisplay, isInteractive(), os.Stdin, os.Stderr)
	if err != nil {
		exitErrorCode(codeRefused, "%v", err)
	}
	if !proceed {
		fmt.Println("[i] Registration cancelled. Nothing was registered.")
		return
	}

	client := discovery.NewClient(discoveryURL)

	// Whether this is the site's first registration with this service, read
	// before registering writes the marker.
	first := !discovery.IsRegisteredLocally(storage.At(dir), discoveryURL)

	// Register the site
	handleSiteRegister(client, dir, domain, privKey, &display)

	if offerWidget(storage.At(dir), first, !jsonOutput && isInteractive(), os.Stdin, os.Stderr) {
		handleSiteSetThirdParty(dir, "widget", "on")
		fmt.Println("[i] Publish your site again (deploy its files) for visitors to see Follow and reply.")
	}
}

// offerWidget is register's offer of polis.pub's widget, made once: on a site
// that starts with it off (`polis init`, site.InitOptions.WidgetOff), at its
// first registration with a discovery service, which is when a comment or
// follow made through the widget can first reach the owner. At a terminal it
// asks, nothing pre-selected, and reports true for a yes; with nobody to ask
// it says how to turn the widget on. A site that never chose (absent: on), or
// one turned on, is told nothing.
func offerWidget(site storage.Site, first, interactive bool, in io.Reader, out io.Writer) bool {
	reg, err := bundle.LoadRegistry(site)
	if err != nil || reg.Widget != "off" || !first {
		return false
	}
	const how = "polis site set widget on"
	if !interactive {
		fmt.Fprintf(out, "[i] Your pages load nothing from polis.pub, so visitors can't follow you or reply from them. To add Follow and reply, run: %s\n", how)
		return false
	}
	fmt.Fprintf(out, "Your pages load nothing from polis.pub, so visitors can't follow you or reply from them.\n"+
		"Follow and reply come from polis.pub's widget: each page would load https://polis.pub/widget-%s.js,\n"+
		"pinned by an integrity hash so a changed file does not run.\n"+
		"Turn on Follow and reply? (y/n) ", render.WidgetVersion)
	line, _ := bufio.NewReader(in).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	fmt.Fprintf(out, "[i] Left off. To turn it on later, run: %s\n", how)
	return false
}

// confirmRegisterDespiteDisplay decides whether register goes ahead after the
// display check. Nothing found, or a check that could not run (said on out):
// yes. The domain displays another polis site: the warning is said, and then
// only --allow-display-website, or a typed "yes" at a terminal, goes ahead.
// Under --json or without a terminal there is no one to ask, so without the
// flag it refuses: choosing an output format is not consent.
func confirmRegisterDespiteDisplay(domain string, c projection.OverlapCheck, allow, interactive bool, in io.Reader, out io.Writer) (bool, error) {
	if c.Warning == "" {
		if c.Problem != "" {
			fmt.Fprintf(out, "[!] %s\n", c.Problem)
		}
		return true, nil
	}
	fmt.Fprintf(out, "[!] %s\n", c.Warning)
	if allow {
		fmt.Fprintf(out, "[i] --%s given: registering %s anyway.\n", allowDisplayFlag, domain)
		return true, nil
	}
	if jsonOutput || !interactive {
		return false, fmt.Errorf("%s is the display website of %s, so it was not registered. To register it anyway, run polis register --%s",
			domain, strings.Join(c.Domains, ", "), allowDisplayFlag)
	}
	fmt.Fprintf(out, "Register %s as a polis site anyway? (type 'yes' to confirm) ", domain)
	line, _ := bufio.NewReader(in).ReadString('\n')
	return strings.TrimSpace(line) == "yes", nil
}

// owedLimit bounds each pass over what the site still owes the discovery
// service.
const owedLimit = time.Minute

func handleSiteRegister(client *discovery.Client, dir, domain string, privKey []byte, display *projection.OverlapCheck) {
	result, err := client.Until(time.Now().Add(announceWait)).RegisterSite(domain, privKey)
	if err != nil {
		if strings.Contains(err.Error(), "WELLKNOWN_FETCH_FAILED") {
			if jsonOutput {
				exitError("Failed to register site: could not reach .well-known/polis on %s", domain)
			}
			fmt.Fprintf(os.Stderr, "[x] Failed to register: could not reach .well-known/polis on %s\n", domain)
			fmt.Fprintf(os.Stderr, "[i] Is your site deployed? Registration requires your site to be publicly accessible.\n")
			os.Exit(1)
		}
		exitError("Failed to register site: %v", err)
	}

	// Write local registration marker
	if err := discovery.WriteRegistrationMarker(storage.At(dir), client.BaseURL, domain, result.ServiceAttestation); err != nil {
		fmt.Fprintf(os.Stderr, "[!] Warning: could not write registration marker: %v\n", err)
	}

	// The comments, follows and unpublishes made while the discovery service
	// was not answering: before the guard below, which sees them done.
	owed, oerr := ops.SendOwed(ops.OwedSite{Site: storage.At(dir), PrivateKey: privKey, BaseURL: "https://" + domain, DiscoveryURL: client.BaseURL}, owedLimit)
	if oerr != nil {
		fmt.Fprintf(os.Stderr, "[!] Not announced: %v\n", oerr)
		if owed.Left > 0 {
			fmt.Fprintf(os.Stderr, "[i] %d comment(s), follow(s) or unpublish(es) are still to be announced. To try again, run: polis register\n", owed.Left)
		}
	}

	// Upstream follow-drift guard. A follow made while this site was
	// unregistered had its announce suppressed (writes require registration),
	// leaving the DS short of following.json. Now that we're registered,
	// reconcile the DS up to local so those follows are announced instead of
	// lingering as a "dangling removed" until a Chaplain cycle — and so self-
	// hosters (no Chaplain) recover at all. Best-effort.
	reconciledFollows := 0
	dsCfg := &stream.DiscoveryConfig{
		DiscoveryURL: client.BaseURL,
		BaseURL:      "https://" + domain,
		DataDir:      dir,
		Deadline:     time.Now().Add(owedLimit),
	}
	if reannounced, rerr := following.ReconcileFollowsToDS(storage.At(dir), domain, client.Until(dsCfg.Deadline), privKey, dsCfg); rerr != nil {
		fmt.Fprintf(os.Stderr, "[!] Warning: follow reconcile skipped: %v\n", rerr)
	} else {
		reconciledFollows = len(reannounced)
	}

	// Posts published while the discovery service was not answering.
	announcedPosts, owedPosts, perr := publish.RegisterOwedPosts(storage.At(dir), privKey,
		&publish.Config{DiscoveryURL: client.BaseURL, BaseURL: "https://" + domain}, owedLimit)
	if perr != nil {
		fmt.Fprintf(os.Stderr, "[!] %d post(s) still not announced: %v\n[i] To try again, run: polis register\n", owedPosts, perr)
	}
	if jsonOutput {
		outputSuccess(map[string]interface{}{
			"announced_posts":    announcedPosts,
			"owed_posts":         owedPosts,
			"announced":          map[string]int{"comments": owed.Comments, "follows": owed.Follows, "unpublished": owed.Unpublished},
			"owed":               owed.Left,
			"domain":             domain,
			"created_at":         result.CreatedAt,
			"registry_url":       result.RegistryURL,
			"reconciled_follows": reconciledFollows,
			"display_check":      display,
			"widget":             widgetState(storage.At(dir)),
		})
	} else {
		fmt.Printf("Site registered: %s\n", domain)
		fmt.Printf("Registry URL: %s\n", result.RegistryURL)
		if reconciledFollows > 0 {
			fmt.Printf("[i] Reconciled %d follow(s) to the discovery service\n", reconciledFollows)
		}
		if announcedPosts > 0 {
			fmt.Printf("[i] Announced %d post(s) the discovery service had not been told of\n", announcedPosts)
		}
		if n := owed.Comments + owed.Follows + owed.Unpublished; n > 0 {
			fmt.Printf("[i] Told the discovery service of %d comment(s), %d follow(s) or unfollow(s) and %d unpublish(es) it had not been told of\n",
				owed.Comments, owed.Follows, owed.Unpublished)
		}
	}
}

func handleUnregister(args []string) {
	fs := newFlagSet("unregister")
	var force bool
	fs.BoolVar(&force, "force", false, "Skip the confirmation prompt (same as -f)")
	fs.BoolVar(&force, "f", false, "Skip the confirmation prompt (same as --force)")
	parseArgs(fs, args, noArgs, "[--force]")

	dir := getDataDir()

	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory")
	}

	// Load discovery config from env
	discoveryURL := resolvedDiscoveryURL()
	if discoveryURL == "" {
		exitDSOff("unregistering")
	}

	// Get domain from POLIS_BASE_URL
	baseURL := os.Getenv("POLIS_BASE_URL")
	if baseURL == "" {
		exitErrorCode(codeNotReady, "POLIS_BASE_URL not set")
	}
	domain := polisurl.ExtractDomain(baseURL)
	if domain == "" {
		exitErrorCode(codeNotReady, "Could not extract domain from POLIS_BASE_URL")
	}

	proceed, err := confirmUnregister(domain, force, os.Stdin)
	if err != nil {
		exitErrorCode(codeRefused, "%v", err)
	}
	if !proceed {
		fmt.Println("[i] Unregistration cancelled.")
		return
	}

	// Load private key
	privKey, err := loadPrivateKey(dir)
	if err != nil {
		exitErrorCode(codeNotReady, "Failed to load private key: %v", err)
	}

	client := discovery.NewClient(discoveryURL)

	// Unregister the site
	result, err := client.Until(time.Now().Add(announceWait)).UnregisterSite(domain, privKey)
	if err != nil {
		exitError("Failed to unregister site: %v", err)
	}

	// Remove local registration marker
	if err := discovery.RemoveRegistrationMarker(storage.At(dir), discoveryURL); err != nil {
		fmt.Fprintf(os.Stderr, "[!] Warning: could not remove registration marker: %v\n", err)
	}

	if jsonOutput {
		outputSuccess(map[string]interface{}{
			"domain":  domain,
			"message": result.Message,
		})
	} else {
		fmt.Printf("Site unregistered: %s\n", domain)
	}
}

// confirmUnregister asks before a site leaves the discovery service, as the
// bash CLI does: only a typed "yes" proceeds. --force skips the question.
// --json cannot show one, so without --force it refuses rather than proceed —
// choosing an output format is not consent.
func confirmUnregister(domain string, force bool, in io.Reader) (bool, error) {
	if force {
		return true, nil
	}
	if jsonOutput {
		return false, fmt.Errorf("unregister under --json requires --force (-f): it cannot ask for confirmation. Nothing was unregistered")
	}
	fmt.Println()
	fmt.Println("[!] WARNING: Unregistering will remove your site from the public directory.")
	fmt.Println()
	fmt.Println("This means:")
	fmt.Println("  - Your site will no longer be publicly listed or discoverable")
	fmt.Println("  - Other authors cannot find or interact with your content through the network")
	fmt.Println("  - You can re-register anytime to rejoin the community")
	fmt.Println()
	fmt.Printf("Are you sure you want to unregister %s? (type 'yes' to confirm) ", domain)
	line, _ := bufio.NewReader(in).ReadString('\n')
	return strings.TrimSpace(line) == "yes", nil
}

// widgetState is "on" or "off": whether the site's pages carry polis.pub's
// widget, as register's JSON answer says it.
func widgetState(site storage.Site) string {
	if bundle.LoadThirdParty(site).WidgetOn(resolvedDiscoveryURL() == "") {
		return "on"
	}
	return "off"
}
