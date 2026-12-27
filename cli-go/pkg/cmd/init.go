// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	polisurl "github.com/polis-sites/polis/cli-go/pkg/url"
)

// recordBaseURLInEnv writes POLIS_BASE_URL to the site's .env when an address
// is known and the site has no .env yet, so a later shell in the site directory
// finds it (the CLI reads ./.env). An existing .env is the user's and is never
// touched. Mode 0600: the file is private, and the generated .gitignore keeps
// .env* out of a git deploy.
func recordBaseURLInEnv(base string) bool {
	if base == "" || strings.ContainsAny(base, "\n\r") {
		return false
	}
	s := getSite()
	if !s.Store().Capabilities().RealPath {
		return false // on an object store nothing reads it, and a public prefix would serve it
	}
	err := s.Store().Put(context.Background(), ".env", []byte("# polis configuration\nPOLIS_BASE_URL="+base+"\n"),
		storage.IfAbsent(), storage.WithMode(0o600))
	return err == nil
}

// initDiscoveryLine is what init prints about what the site contacts: which
// discovery service it will use, that publishing sends it nothing until polis
// register (publish's registrable), what it sends from then on and what that
// gives, that the pages load nothing from polis.pub until the owner turns the
// widget on (site.InitOptions.WidgetOff), and how to run with no discovery service. Wrapped, so a terminal
// doesn't break it mid-word. It asks nothing; the setting is DISCOVERY_SERVICE_URL, in the environment or the site's .env.
// dsURL is the resolved URL ("" when the discovery service is switched off,
// and then the pages carry no widget either: render.PageConfig.DiscoveryOff).
func initDiscoveryLine(dsURL string) string {
	if dsURL == "" {
		return "[i] Discovery service: none (" + discovery.EnvVar + "=" + discovery.NoneValue +
			"),\n" +
			"    so your pages load no polis.pub widget either; to use one, set " + discovery.EnvVar + " to its URL in .env"
	}
	return "[i] Discovery service: " + dsURL + ". Publishing sends it nothing until you run polis register;\n" +
		"    from then on it sends your site's address, public key and a notice of each post, so comments reach you,\n" +
		"    you get notifications, and the directory lists you. Your pages load nothing from polis.pub: Follow and\n" +
		"    reply for your visitors need polis.pub's widget, which polis register offers to turn on (or run\n" +
		"    polis site set widget on). To run with no discovery service, set " + discovery.EnvVar + "=" + discovery.NoneValue + " in .env"
}

// discoveryServiceForJSON is the discovery service init's JSON answer names:
// its URL, or nil when it is switched off.
func discoveryServiceForJSON() interface{} {
	if discoveryURL == "" {
		return nil
	}
	return discoveryURL
}

func handleInit(args []string) {
	fs := newFlagSet("init")
	siteTitle := fs.String("site-title", "", "Site display name")
	author := fs.String("author", "", "Your name, as readers see it (omit to be asked; none when nobody is there to ask)")
	email := fs.String("email", "", "Email address (optional, private by default)")
	theme := fs.String("theme", "", "Initial theme (default: a random theme, never a reserved one)")
	licenseFlag := fs.String("license", "", "Terms for your posts: reserved, open, or none (omit to be asked)")
	parseArgs(fs, args, noArgs, "[--site-title <title>] [--author <name>] [--email <address>] [--theme <name>] [--license <reserved|open|none>]")

	// The address is checked before anything is asked. Unset is allowed: the
	// site is told its address later.
	if baseURL != "" {
		if err := polisurl.CheckSiteAddress(baseURL); err != nil {
			exitErrorCode(codeInvalidRequest, "POLIS_BASE_URL: %v", err)
		}
	}

	// Ask, unless the caller already answered or there is nobody to ask.
	//
	// A default nobody saw is not consent, so there are exactly two honest
	// paths: prompt an interactive user, with nothing pre-selected, or take an
	// explicit flag. A non-interactive run with no flag states
	// NOTHING rather than choosing silently — absent is a defined state, and
	// scripts that want terms can say so.
	// The name readers see is asked for too, never read from the machine.
	if *author == "" && !jsonOutput && isInteractive() {
		*author = PromptForDisplayName(os.Stdin, os.Stdout)
	}

	licenseChoice := *licenseFlag
	if licenseChoice == "" && !jsonOutput && isInteractive() {
		licenseChoice = PromptForLicense(os.Stdin, os.Stdout)
	}

	opts := site.InitOptions{
		SiteTitle: *siteTitle,
		Author:    *author,
		Email:     *email,
		Theme:     *theme,
		Generator: generator,
		License:   licenseChoice,
		BaseURL:   baseURL,
		WidgetOff: true,
	}

	result, err := site.Init(getSite(), opts)
	if err != nil {
		exitError("Failed to initialize site: %v", err)
	}
	wroteEnv := recordBaseURLInEnv(baseURL)
	if wroteEnv {
		result.FilesCreated = append(result.FilesCreated, ".env")
	}

	// Record whether the site came into existence with a DID. A site
	// initialised without a canonical host gets none, which is correct but
	// invisible; logging both outcomes keeps "nobody told us where this site
	// lives" distinguishable from "the projection failed".
	if result.DID != "" {
		logCLIAction("did.published", map[string]interface{}{
			"did":     result.DID,
			"trigger": "init",
		})
	} else {
		logCLIAction("did.not_published", map[string]interface{}{
			"reason":  "no canonical host at init (POLIS_BASE_URL unset)",
			"trigger": "init",
		})
	}

	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "init",
			"data": map[string]interface{}{
				"directories_created": result.DirsCreated,
				"files_created":       result.FilesCreated,
				"key_paths": map[string]interface{}{
					"private": result.KeyPaths.Private,
					"public":  result.KeyPaths.Public,
				},
				"did":               result.DID,
				"discovery_service": discoveryServiceForJSON(),
				"hosting":           hostingForJSON(bundle.ResolveHosting(getSite(), capability.ServedHere(os.Getenv), capability.OperatorBuild())),
			},
		})
	} else {
		fmt.Printf("[✓] Initialized polis site at: %s\n", result.SiteDir)
		fmt.Printf("[i] Public key: %s\n", result.PublicKey[:50]+"...")
		if result.DID != "" {
			// The same key, said the way the rest of the identity world says
			// it. Shown because a user who does not know they have a DID
			// cannot hand it to anyone.
			fmt.Printf("[i] DID: %s\n", result.DID)
		}

		if *author != "" {
			fmt.Printf("[i] Name: %s\n", *author)
		} else {
			fmt.Println("[i] Name: none given, so your site names no author. Add one whenever you like: polis site set author-name \"Your Name\"")
		}

		// SHOW what was chosen. Recording it is not enough — the consent
		// argument rests on the user having seen it.
		terms, _ := site.SiteTerms(getSite())
		describeLicenseChoice(result.License, terms)

		// Rosie is never asked about: she works only while a polis server runs,
		// so for most sites made here the answer would do nothing. She is off,
		// and a person is told how to switch her on.
		if isInteractive() {
			describeRosieOff()
		}

		fmt.Println(initDiscoveryLine(discoveryURL))

		if len(result.GitignoreAdded) > 0 {
			fmt.Printf("[i] Added %s to your .gitignore, to keep your private key and settings out of git\n", strings.Join(result.GitignoreAdded, " and "))
		}
		// ⛔ Say git leaves them out only when it does.
		envNote, deployNote := "never upload it", "leaving .polis/ and .env out"
		if result.KeptOutOfGit {
			envNote, deployNote = "kept out of git by .gitignore; never upload it", "leaving .polis/ and .env out (git does)"
		}
		if wroteEnv {
			fmt.Printf("[i] Saved POLIS_BASE_URL=%s in .env (%s)\n", baseURL, envNote)
		}

		noteHosting(bundle.ResolveHosting(getSite(), capability.ServedHere(os.Getenv), capability.OperatorBuild()))

		fmt.Println("\nNext steps:")
		step := 1
		if baseURL == "" {
			fmt.Println("  1. Set your site's address: add POLIS_BASE_URL=https://your.site to .env")
			step++
		}
		fmt.Printf("  %d. Create your first post: polis post my-post.md\n", step)
		if port, local := localAddress(baseURL); local {
			// ⭐ A site at localhost is reachable from this computer only (get started,
			// "On this computer only"): registering it would point a discovery service
			// at an address nobody else can open, so the hint is serve, then how to
			// publish later.
			serve := "polis serve"
			if port != "" {
				serve += " --port " + port
			}
			fmt.Printf("  %d. See it here: %s, then open %s/ (only this computer can reach it)\n", step+1, serve, strings.TrimRight(baseURL, "/"))
			fmt.Printf("  %d. To publish it later: choose its address, set POLIS_BASE_URL to it in .env and run polis render,\n", step+2)
			fmt.Println("     then put it on a host, as in get started (GitHub Pages or Vercel)")
			return
		}
		fmt.Printf("  %d. Deploy your site, %s, then run: polis register\n", step+1, deployNote)
	}
}

// localAddress reports whether a site address is on this computer only
// (localhost, a .localhost name, or a loopback IP), and its port if it names one.
func localAddress(baseURL string) (port string, local bool) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return u.Port(), true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return u.Port(), true
	}
	return "", false
}
