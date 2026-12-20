// SPDX-License-Identifier: AGPL-3.0-only

package following

import (
	"fmt"
	"github.com/polis-sites/polis/cli-go/pkg/storage"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/policy"
	"github.com/polis-sites/polis/cli-go/pkg/remote"
	"github.com/polis-sites/polis/cli-go/pkg/stream"
)

// DataDir is the site data directory, used for registration checks.
// Set by the calling application during initialization.
var DataDir string

// DiscoveryURL is the DS URL, used for registration checks.
var DiscoveryURL string

// FollowResult contains the result of a follow operation.
type FollowResult struct {
	AuthorURL       string `json:"author_url"`
	AuthorEmail     string `json:"author_email"`
	CommentsFound   int    `json:"comments_found"`
	CommentsBlessed int    `json:"comments_blessed"`
	CommentsFailed  int    `json:"comments_failed"`
	AlreadyFollowed bool   `json:"already_followed"`
	// BlessedComments names each comment granted, by its URL: a grant is a
	// signed decision in the user's name, so the caller can say which.
	BlessedComments []string `json:"blessed_comments"`
	// Discovery is what became of telling the discovery service: registered,
	// pending (it goes on; the comment counts are not known yet), skipped or
	// "failed: <why>". The follow is saved whichever it is.
	Discovery string `json:"discovery"`
}

// UnfollowResult contains the result of an unfollow operation.
type UnfollowResult struct {
	AuthorURL      string `json:"author_url"`
	CommentsDenied int    `json:"comments_denied"`
	CommentsFailed int    `json:"comments_failed"`
	CommentsFound  int    `json:"comments_found"`
	WasFollowing   bool   `json:"was_following"`
	// Discovery is as FollowResult's.
	Discovery string `json:"discovery"`
}

// FollowWithBlessing adds an author to the following list and re-evaluates
// pending/denied comments against the site's policies. With default policies
// containing "emit pub.polis.comment.blessing from following", this auto-blesses
// comments from the newly followed author — matching the previous hardcoded behavior.
// FollowConfig holds optional configuration for follow/unfollow operations.
// If nil or fields are empty, falls back to package-level globals (deprecated).
//
// In a multi-tenant process (the hosted webapp serves every tenant from one
// process) the package-level globals are last-writer-wins across tenants, so
// they CANNOT be trusted per-request. Callers in that environment MUST pass a
// FollowConfig with DiscoveryURL AND BaseURL — so the
// follow.announced/removed stream events carry the correct actor and pass the
// registration check under the right domain. Omitting BaseURL strands the
// announce (the bug fixed for interactive follows: see webapp handleFollowing /
// handleWidgetFollow).
//
// DataDir is optional: when empty, the site the operation was handed is the
// one checked and announced from, which is what every caller means.
type FollowConfig struct {
	DataDir      string
	DiscoveryURL string
	BaseURL      string
	// Announcer is how the discovery service is told (pkg/announce); nil waits
	// for it however long.
	Announcer *announce.Announcer
}

// announcer is the config's, when there is one.
func announcer(cfg []*FollowConfig) *announce.Announcer {
	if len(cfg) == 0 || cfg[0] == nil {
		return nil
	}
	return cfg[0].Announcer
}

// streamConfig builds a per-tenant *stream.DiscoveryConfig from the optional
// FollowConfig so stream.PublishEvent never falls back to the (multi-tenant-
// unsafe) package globals. Returns nil when no config was supplied, which keeps
// single-tenant CLI callers on the global path.
//
// ⭐ The site the operation runs on is the one the stream event's registration
// check reads, unless the config names a directory explicitly.
func streamConfig(site storage.Site, cfg []*FollowConfig) *stream.DiscoveryConfig {
	if len(cfg) == 0 || cfg[0] == nil {
		return nil
	}
	c := cfg[0]
	dc := &stream.DiscoveryConfig{
		DiscoveryURL: c.DiscoveryURL,
		BaseURL:      c.BaseURL,
		DataDir:      c.DataDir,
	}
	if c.DataDir == "" {
		dc.Site = site
	}
	return dc
}

// registrationSite is the site whose local registration marker gates the DS
// writes: the config's directory when it names one, else the site the
// operation runs on, else the process-wide DataDir.
//
// ⭐ The site handle comes before the package global because the global is
// last-writer-wins across tenants in one process, and the handle is the
// caller's own.
func registrationSite(site storage.Site, cfg []*FollowConfig) storage.Site {
	if len(cfg) > 0 && cfg[0] != nil && cfg[0].DataDir != "" {
		return storage.At(cfg[0].DataDir)
	}
	if site.Valid() {
		return site
	}
	return storage.At(DataDir)
}

func FollowWithBlessing(site storage.Site, authorURL string, discoveryClient *discovery.Client, remoteClient *remote.Client, privKey []byte, policies []policy.Policy, cfg ...*FollowConfig) (*FollowResult, error) {
	return FollowWithBlessingMarked(site, authorURL, discoveryClient, remoteClient, privKey, policies, discovery.AgentMarker{}, cfg...)
}

// FollowWithBlessingMarked is FollowWithBlessing as a user agent's act under
// the owner's grant: the new follow-list entry carries the marker inside the
// list's signature, and each blessing the follow causes goes to the discovery
// service as a marked relationship request. The zero marker is the owner's own
// follow, byte for byte what FollowWithBlessing writes.
//
// ⛔ The marker comes from the act (the request's live grant), never from a
// file. ⚠️ The follow.announced stream event stays unmarked: it is a delivery
// notice, not the record; the signed follow list is the record.
func FollowWithBlessingMarked(site storage.Site, authorURL string, discoveryClient *discovery.Client, remoteClient *remote.Client, privKey []byte, policies []policy.Policy, marker discovery.AgentMarker, cfg ...*FollowConfig) (*FollowResult, error) {
	if (marker.Agent == "") != (marker.Grant == "") {
		return nil, fmt.Errorf("an agent marker needs both agent and grant")
	}
	result := &FollowResult{
		AuthorURL:       authorURL,
		BlessedComments: []string{},
	}

	// Fetch author email from their site
	remoteWK, err := remoteClient.FetchWellKnown(authorURL)
	if err != nil {
		return nil, err
	}
	result.AuthorEmail = remoteWK.Email

	// Add to following.json first (so policy eval includes this author)
	f, err := LoadSite(site)
	if err != nil {
		return nil, err
	}

	added := f.AddMarked(authorURL, marker.Agent, marker.Grant)
	if !added {
		result.AlreadyFollowed = true
	}

	// Enrich with metadata from .well-known/polis (already fetched above)
	if entry := f.Get(authorURL); entry != nil {
		entry.SiteTitle = remoteWK.SiteTitle
		entry.AuthorName = remoteWK.Author
	}

	// Sign after enrichment, so the signature covers the bytes
	// that actually land on disk.
	if err := SaveSigned(site, f, privKey); err != nil {
		return nil, err
	}

	// Writes to the discovery service (grants, the stream event) need a
	// registration, and the comments waiting here are shown only to a site that
	// has one. Without it the follow is local, and nothing is asked.
	du := DiscoveryURL
	if len(cfg) > 0 && cfg[0] != nil && cfg[0].DiscoveryURL != "" {
		du = cfg[0].DiscoveryURL
	}
	result.Discovery = announce.Skipped
	// No discovery service (DISCOVERY_SERVICE_URL=none, or no client): the
	// follow is saved and signed above, and nothing is asked of any DS.
	if discoveryClient == nil || discoveryClient.BaseURL == "" {
		return result, nil
	}
	target := discovery.ExtractDomainFromURL(authorURL)
	if !discovery.IsRegisteredLocally(registrationSite(site, cfg), du) {
		stream.LogSuppressedEmit("pub.polis.follow.announced", "not_registered_locally", "",
			map[string]interface{}{"target_domain": target, "ds_url": du})
		return result, nil
	}

	// The author's comments are judged again by the site's rules, and the
	// follow is announced, as this tenant (the config's), never through the
	// package globals, which are another tenant's in the hosted process.
	act := &followAct{site: site, authors: target, followed: true, ds: discoveryClient, dsURL: du, key: privKey,
		policies: policies, marker: marker, config: streamConfig(site, cfg)}
	t, outcome := act.announce(announcer(cfg))
	result.Discovery = outcome
	result.CommentsFound, result.CommentsBlessed, result.CommentsFailed = t.found, t.done, t.failed
	result.BlessedComments = append(result.BlessedComments, t.changed...)
	return result, nil
}

// UnfollowWithDenial removes an author from the following list and re-evaluates
// granted blessings against policies. Blessings that no longer match an emit/allow
// rule (because the author is no longer followed) get denied.
func UnfollowWithDenial(site storage.Site, authorURL string, discoveryClient *discovery.Client, remoteClient *remote.Client, privKey []byte, policies []policy.Policy, cfg ...*FollowConfig) (*UnfollowResult, error) {
	return UnfollowWithDenialMarked(site, authorURL, discoveryClient, remoteClient, privKey, policies, discovery.AgentMarker{}, cfg...)
}

// UnfollowWithDenialMarked is UnfollowWithDenial as a user agent's act. ⚠️
// Removing an entry leaves no entry to carry the marker, so the unfollow
// itself is recorded in the site's act log by the host; each denial it causes
// goes to the discovery service as a marked relationship request.
func UnfollowWithDenialMarked(site storage.Site, authorURL string, discoveryClient *discovery.Client, remoteClient *remote.Client, privKey []byte, policies []policy.Policy, marker discovery.AgentMarker, cfg ...*FollowConfig) (*UnfollowResult, error) {
	if (marker.Agent == "") != (marker.Grant == "") {
		return nil, fmt.Errorf("an agent marker needs both agent and grant")
	}
	result := &UnfollowResult{
		AuthorURL: authorURL,
	}

	// Remove from following.json first (so policy eval excludes this author)
	f, err := LoadSite(site)
	if err != nil {
		return nil, err
	}

	result.WasFollowing = f.Remove(authorURL)

	// Unfollowing is authorship too — re-sign over the new roster.
	if err := SaveSigned(site, f, privKey); err != nil {
		return nil, err
	}

	du := DiscoveryURL
	if len(cfg) > 0 && cfg[0] != nil && cfg[0].DiscoveryURL != "" {
		du = cfg[0].DiscoveryURL
	}
	result.Discovery = announce.Skipped
	// No discovery service: the unfollow is saved and signed above.
	if discoveryClient == nil || discoveryClient.BaseURL == "" {
		return result, nil
	}
	target := discovery.ExtractDomainFromURL(authorURL)
	if !discovery.IsRegisteredLocally(registrationSite(site, cfg), du) {
		stream.LogSuppressedEmit("pub.polis.follow.removed", "not_registered_locally", "",
			map[string]interface{}{"target_domain": target, "ds_url": du})
		return result, nil
	}
	act := &followAct{site: site, authors: target, ds: discoveryClient, dsURL: du, key: privKey,
		policies: policies, marker: marker, config: streamConfig(site, cfg)}
	t, outcome := act.announce(announcer(cfg))
	result.Discovery = outcome
	result.CommentsFound, result.CommentsDenied, result.CommentsFailed = t.found, t.done, t.failed
	return result, nil
}
