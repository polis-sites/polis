// SPDX-License-Identifier: AGPL-3.0-only

package publish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	// ⚠️ ALIASED: `site` is the parameter name in the site-handle migration.
	sitepkg "github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/stream"
	polisurl "github.com/polis-sites/polis/cli-go/pkg/url"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// Discovery service configuration. Set by the calling application
// (CLI or webapp) during initialization. If any are empty, registration
// is skipped with a diagnostic message.
//
// For multi-tenant use (e.g., hosted service), pass a *Config
// to RegisterPost/PublishPost/RepublishPost instead of using these globals.
var (
	DiscoveryURL string
	BaseURL      string
)

// Config is one publish call's configuration: the discovery service and site
// to register with, the generator to stamp, and the author's licence for the
// work. When passed to RegisterPost, PublishPost, or RepublishPost, it overrides
// the package-level globals, enabling safe multi-tenant operation.
type Config struct {
	DiscoveryURL string
	BaseURL      string
	Generator    string // e.g. "polis-cli-go/0.59.0" — used in frontmatter metadata

	// LicenseProfile is the licence the AUTHOR wrote on this specific work
	// ("reserved", "open", "none"), or "" to inherit the site default.
	//
	// It has to arrive from the caller because the command layer strips the
	// source file's frontmatter before handing the body over, so by the time
	// publish sees the markdown the author's own `license:` line is gone.
	// Precedence is work > site, resolved once at publish and frozen into the
	// signed payload.
	LicenseProfile string

	// Announcer is how the post just published is registered (announce.go).
	// nil registers it before publishing returns, however long that takes.
	Announcer *Announcer
}

// resolveDiscoveryConfig returns the effective config: explicit if provided,
// otherwise falls back to package-level globals.
// SourceURL is a post's canonical address: its signed markdown source,
// <base URL>/<content path>. It is the address the discovery service is told
// and what a publish answers as url; the rendered page is a projection of it.
// "" when no base URL is configured.
func SourceURL(baseURL, path string) string {
	if strings.TrimSpace(baseURL) == "" || path == "" {
		return ""
	}
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(path, "/")
}

func resolveDiscoveryConfig(cfg *Config) (dsURL, baseURL string) {
	if cfg != nil {
		return cfg.DiscoveryURL, cfg.BaseURL
	}
	return DiscoveryURL, BaseURL
}

// resolveGenerator returns the generator string from an explicit Config,
// or falls back to the package-level GetGenerator() for backwards compatibility.
func resolveGenerator(cfg *Config) string {
	if cfg != nil && cfg.Generator != "" {
		return cfg.Generator
	}
	return GetGenerator()
}

// registerRetryDelay is how long a failed registration waits before its one
// retry. A variable only so a test need not.
var registerRetryDelay = 3 * time.Second

// RegisterPost registers a published post with the discovery service.
// Called automatically by PublishPost/RepublishPost when discovery is configured.
// Returns nil on success. Returns an error if registration fails.
// If both dsURL and baseURL are empty (unconfigured), returns nil with a
// diagnostic log. If cfg is nil, falls back to package-level globals.
func RegisterPost(site storage.Site, result *PublishResult, privateKey []byte, cfg *Config) error {
	return registerPost(site, result, privateKey, cfg, discovery.AgentMarker{})
}

// registerPost is RegisterPost for the act that published the post: a user
// agent's marker, when it made it, is signed into the registration request and
// sent with it. ⛔ Only the act's own publish passes one: a re-registration
// (Chaplain's upkeep, a repair) is operator custody and carries none
// (delegation.md §5.4), which is why it is not read from the file.
func registerPost(site storage.Site, result *PublishResult, privateKey []byte, cfg *Config, marker discovery.AgentMarker) error {
	dsURL, baseURL, ok := registrable(site, cfg)
	if !ok {
		return nil
	}
	return WithRegistrations(site, dsURL, func() error {
		return register(site, result, privateKey, dsURL, baseURL, marker, time.Time{})
	})
}

// registrable reports whether the site's posts are registered at all: a
// discovery service and an address are configured, and the site is registered
// there. When not, it logs why nothing is sent.
func registrable(site storage.Site, cfg *Config) (dsURL, baseURL string, ok bool) {
	dsURL, baseURL = resolveDiscoveryConfig(cfg)
	if dsURL == "" || baseURL == "" {
		reason, missing := stream.ConfigReason(dsURL, baseURL)
		var extra map[string]interface{}
		if missing != "" {
			extra = map[string]interface{}{"missing": missing}
		}
		stream.LogSuppressedEmit("pub.polis.post.published", reason,
			polisurl.ExtractDomain(baseURL), extra)
		return dsURL, baseURL, false
	}

	if !discovery.IsRegisteredLocally(site, dsURL) {
		stream.LogSuppressedEmit("pub.polis.post.published", "not_registered_locally",
			polisurl.ExtractDomain(baseURL),
			map[string]interface{}{"ds_url": dsURL})
		return dsURL, baseURL, false
	}
	return dsURL, baseURL, true
}

// register sends one post's registration, retrying once, and publishes the
// witness that comes back. Past deadline (when there is one) it gives up. The
// caller holds WithRegistrations.
func register(site storage.Site, result *PublishResult, privateKey []byte, dsURL, baseURL string, marker discovery.AgentMarker, deadline time.Time) error {

	// Determine author identity: email from .well-known/polis, or domain from baseURL
	wk, err := sitepkg.LoadWellKnown(site)
	if err != nil {
		return fmt.Errorf("load .well-known/polis: %w", err)
	}
	author := wk.Email
	if author == "" {
		author = polisurl.ExtractDomain(baseURL)
	}
	if author == "" {
		return fmt.Errorf("no author identity (need email in .well-known/polis or POLIS_BASE_URL)")
	}

	postURL := SourceURL(baseURL, result.Path)

	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	metadata := map[string]interface{}{
		"title":           result.Title,
		"published_at":    now,
		"last_updated_at": now,
	}
	// A republish that moved the post names its old address, inside the
	// signed metadata: the discovery service treats it as the same post moved,
	// and its republish event tells followers where it was.
	if result.PreviousPath != "" {
		metadata["previous_url"] = strings.TrimRight(baseURL, "/") + "/" + result.PreviousPath
	}
	// A hash of the WHOLE signed post, so the DS's witness binds
	// the frontmatter (`published:`, `license:`, title) and not only the body
	// `version` hashes. Inside metadata, so the registration signature covers it.
	// ⚠️ published_at above is the REGISTRATION time, not the post's own
	// `published:` — two different dates with similar names.
	if data, rerr := site.Store().Get(context.Background(), result.Path); rerr == nil {
		metadata[discovery.MetadataArtifactHash] = discovery.ArtifactHash(
			signing.MarkdownSigningBase(string(data), signing.TypePost))
	}

	// Build canonical JSON for signing
	canonical, err := discovery.MakeContentCanonicalJSONMarked(
		"pub.polis.post", postURL, result.Version, author, metadata, marker,
	)
	if err != nil {
		return fmt.Errorf("canonical JSON: %w", err)
	}

	sig, err := signing.SignContent(canonical, privateKey)
	if err != nil {
		return fmt.Errorf("sign: %w", err)
	}

	client := discovery.NewClient(dsURL).Until(deadline)
	req := &discovery.ContentRegisterRequest{
		Type:      "pub.polis.post",
		URL:       postURL,
		Version:   result.Version,
		Author:    author,
		Metadata:  metadata,
		Signature: sig,
		Agent:     marker.Agent,
		Grant:     marker.Grant,
	}

	// Retry once on transient failures (e.g., DS timeout fetching public key).
	// EXCEPT rate limits: a 429/503 won't recover within the 3s retry delay (the
	// budget is per-hour), and re-hitting it only deepens the limit — so fail
	// fast and propagate ErrRateLimited so callers (Chaplain) back off instead.
	var registerErr error
	var registered *discovery.ContentRegisterResponse
	for attempt := 0; attempt < 2; attempt++ {
		resp, err := client.RegisterContent(req)
		if err == nil {
			registerErr = nil
			registered = resp
			break
		}
		registerErr = err
		if errors.Is(err, discovery.ErrRateLimited) {
			break
		}
		// No time left to wait and ask again: this was the last attempt.
		if !deadline.IsZero() && time.Until(deadline) <= registerRetryDelay {
			break
		}
		if attempt == 0 {
			fmt.Fprintf(os.Stderr, "[!] DS registration attempt failed, retrying: %v\n", err)
			time.Sleep(registerRetryDelay)
		}
	}
	if errors.Is(registerErr, discovery.ErrNotInTime) {
		return discovery.ErrNotInTime
	}
	if registerErr != nil {
		return fmt.Errorf("register: %w", registerErr)
	}

	fmt.Fprintf(os.Stderr, "[✓] Registered with discovery service: %s\n", postURL)
	if registered != nil && registered.Witness != nil {
		// Publishing the witness never fails the registration: it happened, and
		// an unpublished witness is lost testimony, not a broken post.
		if _, werr := sitepkg.RecordWitness(site, postURL, *registered.Witness); werr != nil {
			fmt.Fprintf(os.Stderr, "[!] Could not publish the discovery service's witness for %s: %v\n", postURL, werr)
		}
	}
	return nil
}
