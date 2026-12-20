// SPDX-License-Identifier: AGPL-3.0-only

package comment

import (
	"context"
	"errors"
	"fmt"
	"os"
	pathpkg "path"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	// ⚠️ ALIASED: `site` is the parameter name throughout the site-handle
	// migration, and an unaliased import of this package shadows it.
	sitepkg "github.com/polis-sites/polis/cli-go/pkg/site"
	polisurl "github.com/polis-sites/polis/cli-go/pkg/url"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// Discovery service configuration. Set by the calling application
// (CLI or webapp) during initialization. Required for BeseechComment.
//
// For multi-tenant use (e.g., hosted service), pass a *DiscoveryConfig
// to BeseechComment instead of using these globals.
var (
	DiscoveryURL string
	BaseURL      string
)

// DiscoveryConfig holds per-tenant discovery service configuration.
// When passed to BeseechComment, it overrides the package-level globals,
// enabling safe multi-tenant operation.
type DiscoveryConfig struct {
	DiscoveryURL string
	BaseURL      string
	Generator    string // e.g. "polis-cli-go/0.59.0" — used in comment metadata
	// Marker is a user agent's, when the send is its act: signed into the
	// registration (and so the blessing request) and sent with it
	// (delegation.md §7). Zero for the owner's own send and for upkeep.
	Marker discovery.AgentMarker
	// Announcer is how the comment just published is sent (pkg/announce); one
	// it could not send is listed as owed, and SendOwed sends it later. nil
	// waits for the discovery service however long, and lists nothing: the
	// caller sends it again itself.
	Announcer *announce.Announcer
}

// BeseechResult contains the result of a comment beseech request.
type BeseechResult struct {
	Success     bool         `json:"success"`
	Status      string       `json:"status"`    // "created" or "updated"
	Discovery   string       `json:"discovery"` // registered, pending (it goes on being sent) or skipped
	Message     string       `json:"message"`
	AutoBlessed bool         `json:"auto_blessed"` // true only if the post author had already blessed it (the DS decides nothing)
	Comment     *CommentMeta `json:"comment"`      // comment metadata (for callers that need it for hooks etc.)
}

// registerCommentContent registers (or re-registers) a comment's content with
// the discovery service. Shared by BeseechComment (first publish) and
// RepublishComment (subsequent versions).
//
// Re-registering an already-known (type, url) pair makes the DS emit
// pub.polis.comment.republished and preserve any existing granted/denied blessing
// relationship — see handleCommentBlessing in
// discovery-service/core/handlers/content.ts. The comment URL is derived from
// baseURL + the comment's published date + ID, so callers MUST keep the published
// timestamp stable across republishes to keep the URL — and thus the DS update
// detection — stable.
// commentRegistrationMetadata builds the signed metadata for a comment content
// registration. When beseech is false it adds metadata.beseech=false, telling
// the DS to register the comment as content WITHOUT requesting a blessing
// (publish-only). When beseech is true the flag is OMITTED, so the payload is
// byte-identical to the historical default (publish + beseech together) and
// existing clients/signatures are unaffected.
func commentRegistrationMetadata(meta *CommentMeta, beseech bool) map[string]interface{} {
	m := map[string]interface{}{
		"in_reply_to": meta.InReplyTo,
		"root_post":   meta.RootPost,
		"timestamp":   meta.Timestamp,
	}
	if meta.InReplyToVersion != "" {
		m["in_reply_to_version"] = meta.InReplyToVersion
	}
	if !beseech {
		m["beseech"] = false
	}
	return m
}

func registerCommentContent(site storage.Site, meta *CommentMeta, commentID string, privateKey []byte, dsURL, baseURL string, beseech bool, marker discovery.AgentMarker, deadline time.Time) (*discovery.ContentRegisterResponse, error) {
	ts, err := time.Parse("2006-01-02T15:04:05Z", meta.Timestamp)
	if err != nil {
		return nil, fmt.Errorf("invalid timestamp: %w", err)
	}
	dateDir := ts.Format("20060102")
	// Register the CANONICAL source-path URL (content/pub.polis.core/comment/...),
	// matching where the signed .md lives and how posts register — NOT the
	// /comments/ mount path. The registered URL is signature-bound and the DS's
	// (type,url) upsert key, so it must be the canonical artifact's; the mount
	// path only reaches the .md through a permanent 301.
	commentURL := polisurl.CommentContentURL(baseURL, dateDir, commentID)

	commentMetadata := commentRegistrationMetadata(meta, beseech)
	// Bind the DS's witness to the whole published comment, not
	// only the body `version` hashes. The file is the one PublishComment (or
	// RepublishComment) just wrote; if it cannot be read the registration goes
	// ahead and the witness binds `version` alone.
	publishedKey := "content/pub.polis.core/comment/" + dateDir + "/" + commentID + ".md"
	if data, rerr := site.Store().Get(context.Background(), publishedKey); rerr == nil {
		commentMetadata[discovery.MetadataArtifactHash] = discovery.ArtifactHash(
			signing.MarkdownSigningBase(string(data), signing.TypeComment))
	}

	canonical, err := discovery.MakeContentCanonicalJSONMarked(
		"pub.polis.comment", commentURL, meta.CommentVersion, meta.Author, commentMetadata, marker,
	)
	if err != nil {
		return nil, fmt.Errorf("canonical JSON: %w", err)
	}

	sig, err := signing.SignContent(canonical, privateKey)
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}

	client := discovery.NewClient(dsURL).Until(deadline)
	resp, err := client.RegisterContent(&discovery.ContentRegisterRequest{
		Type:      "pub.polis.comment",
		URL:       commentURL,
		Version:   meta.CommentVersion,
		Author:    meta.Author,
		Metadata:  commentMetadata,
		Signature: sig,
		Agent:     marker.Agent,
		Grant:     marker.Grant,
	})
	if err == nil && resp != nil && resp.Witness != nil {
		// Never fails the registration; see publish.RegisterPost.
		if _, werr := sitepkg.RecordWitness(site, commentURL, *resp.Witness); werr != nil {
			fmt.Fprintf(os.Stderr, "[!] Could not publish the discovery service's witness for %s: %v\n", commentURL, werr)
		}
	}
	return resp, err
}

// BeseechComment publishes a pending comment, registers it with the discovery
// service, and REQUESTS a blessing — the default "publish + beseech together"
// flow. It is a thin wrapper over publishAndRegisterComment with beseech=true,
// preserving the historical behavior (and byte-identical registration payload).
//
// If dsCfg is non-nil, it overrides package-level discovery globals for
// multi-tenant safety. Pass nil to use globals (single-tenant / CLI mode).
//
// Returns an error if discovery is not configured or the request fails.
func BeseechComment(site storage.Site, commentID string, privateKey []byte, dsCfg ...*DiscoveryConfig) (*BeseechResult, error) {
	return publishAndRegisterComment(site, commentID, privateKey, true, dsCfg...)
}

// publishAndRegisterComment publishes a pending comment to the public content
// tree and registers it with the discovery service. The beseech parameter
// DECOUPLES publication from the blessing request: when true the DS
// also records a (pending) blessing request (the default); when false the comment is
// registered as content only (publish-only, via signed metadata.beseech=false).
// Either way PublishComment runs FIRST and unconditionally — so a comment is
// always published, indexed, rendered, and discoverable regardless of whether a
// blessing is ever requested (it is never stuck unpublished for lack of a
// beseech).
func publishAndRegisterComment(site storage.Site, commentID string, privateKey []byte, beseech bool, dsCfg ...*DiscoveryConfig) (*BeseechResult, error) {
	// ⛔ Before anything else: the id is a path below, and it arrives from a
	// request body. Refusing here keeps a traversing id from reaching the
	// discovery service as well as the disk.
	if err := lookupCommentID(commentID); err != nil {
		return nil, err
	}
	var dsURL, baseURL string
	var marker discovery.AgentMarker
	var announcer *announce.Announcer
	if len(dsCfg) > 0 && dsCfg[0] != nil {
		dsURL = dsCfg[0].DiscoveryURL
		baseURL = dsCfg[0].BaseURL
		marker = dsCfg[0].Marker
		announcer = dsCfg[0].Announcer
	} else {
		dsURL = DiscoveryURL
		baseURL = BaseURL
	}

	// No discovery service (DISCOVERY_SERVICE_URL=none resolves to an empty
	// URL, and an unset one to the default): the comment is published on this
	// site, and nothing is sent anywhere, there being no one to ask.
	dsOff := dsURL == ""
	if baseURL == "" && !dsOff {
		return nil, fmt.Errorf("POLIS_BASE_URL not configured")
	}

	// Get the pending comment
	signed, err := GetComment(site, commentID, StatusPending)
	if err != nil {
		return nil, fmt.Errorf("comment not found in pending: %w", err)
	}

	// Publish the comment to the public content tree BEFORE DS registration —
	// ALWAYS, regardless of beseech. Makes the comment fetchable via HTTPS (so a
	// post owner reviewing a blessing request can fetch it) and, for the
	// publish-only path, ensures it is published even when no blessing is asked.
	// Runs regardless of DS-registration status — when the site isn't registered
	// we still want the comment on the local public mount.
	if err := PublishComment(site, commentID); err != nil {
		return nil, fmt.Errorf("publish comment: %w", err)
	}

	// Registration check is now AFTER the local publish step. When the site
	// hasn't registered with the DS, we don't have a relationship to invoke
	// for blessing — short-circuit with a "deferred" result instead of an
	// error. The comment is already signed (sign step) and on the public
	// mount (PublishComment above); only the DS registration is deferred
	// until the user runs 'polis register' and re-beseeches. Returning an
	// error here would force callers to treat a known + expected state
	// (unregistered site = no DS contact) as a runtime failure, which
	// produced confusing HTTP 500s on the v4 SPA's first comment.
	if dsOff {
		// Published here (above); not sent. The error says why, and the
		// comment stays in pending, so it can be sent once a DS is set.
		return nil, fmt.Errorf("published on this site, not sent: %w", discovery.ErrNoDiscoveryService)
	}
	if !discovery.IsRegisteredLocally(site, dsURL) {
		return &BeseechResult{
			Success:   true,
			Status:    "deferred",
			Discovery: announce.Skipped,
			Message:   "Site not registered with discovery — comment saved locally. Register and re-beseech to send for blessing.",
			Comment:   signed.Meta,
		}, nil
	}

	// Register the comment content with the discovery service (beseech controls
	// whether the DS also requests a blessing).
	//
	// ⚠️ The discovery service decides nothing for the post
	// author, so a FIRST registration always answers "pending" and the post
	// author's own site decides later — the commenter learns asynchronously, and
	// no caller may promise a blessing here. "granted" now means only that the
	// post author blessed this comment earlier (a re-registration), which is a
	// fact worth reflecting locally. (Never granted when beseech=false.)
	result := &BeseechResult{Comment: signed.Meta}
	pending, err := announceComment(site, signed.Meta, privateKey, dsURL, baseURL, beseech, marker, announcer,
		func(resp *discovery.ContentRegisterResponse, granted bool) {
			result.Success, result.Status, result.Message, result.AutoBlessed = resp.Success, resp.Status, resp.Message, granted
		})
	if pending {
		return &BeseechResult{Success: true, Discovery: announce.Pending, Comment: signed.Meta}, nil
	}
	if errors.Is(err, errMoveBlessed) {
		return result, err
	}
	if err != nil {
		return nil, fmt.Errorf("register: %w", err)
	}
	result.Discovery = announce.Registered
	return result, nil
}

// errMoveBlessed is a comment that was sent, and that its post's author had
// already blessed, but that could not be moved to the blessed ones here.
var errMoveBlessed = errors.New("move already-blessed comment")

// announceComment tells the discovery service of a comment as it was just
// published, or republished, the way the host announces. answered is given the
// service's answer, and whether the comment moved to blessed for it; after a
// pending one it is called in the background, so it may only touch what the
// caller no longer reads.
func announceComment(site storage.Site, meta *CommentMeta, privateKey []byte, dsURL, baseURL string, beseech bool, marker discovery.AgentMarker,
	how *announce.Announcer, answered func(resp *discovery.ContentRegisterResponse, granted bool)) (pending bool, err error) {
	path, err := publishedPath(meta)
	if err != nil {
		return false, err
	}
	m, key := *meta, append([]byte(nil), privateKey...) // the caller may zero its key
	item := announce.NewItem(announce.Comment, path, "")
	return how.Run(announce.Act{
		Send: func(deadline time.Time) error {
			return announce.InTurn(site, dsURL, func() error {
				// Edited again, or taken down, while this one waited its turn:
				// there is nothing of it left to announce.
				if now, ok := commentAt(site, path); !ok || now.CommentVersion != m.CommentVersion {
					return nil
				}
				return sendComment(site, &m, key, dsURL, baseURL, beseech, marker, deadline, answered)
			})
		},
		Owe: func(err error) error {
			if how == nil || errors.Is(err, errMoveBlessed) {
				return nil
			}
			if err != nil && !announce.Retryable(err) {
				return announce.Settle(site, dsURL, item)
			}
			if err != nil {
				return announce.OweStill(site, dsURL, item)
			}
			_, oerr := announce.Owe(site, dsURL, item)
			return oerr
		},
		Done: func() error { return announce.Settle(site, dsURL, item) },
	})
}

// sendComment registers the comment and, when its post's author has already
// blessed it, moves it to the blessed ones here.
func sendComment(site storage.Site, meta *CommentMeta, privateKey []byte, dsURL, baseURL string, beseech bool, marker discovery.AgentMarker,
	deadline time.Time, answered func(*discovery.ContentRegisterResponse, bool)) error {
	resp, err := registerCommentContent(site, meta, meta.ID, privateKey, dsURL, baseURL, beseech, marker, deadline)
	if err != nil {
		return err
	}
	granted := false
	if resp.RelationshipStatus == "granted" && localBlessingState(site, meta.ID) == StatusPending {
		if merr := MoveComment(site, meta.ID, StatusPending, StatusBlessed, privateKey); merr != nil {
			err = fmt.Errorf("%w: %w", errMoveBlessed, merr)
		} else {
			granted = true
		}
	}
	if answered != nil {
		answered(resp, granted)
	}
	return err
}

// publishedPath is where the comment's signed source is published.
func publishedPath(meta *CommentMeta) (string, error) {
	ts, err := time.Parse("2006-01-02T15:04:05Z", meta.Timestamp)
	if err != nil {
		return "", fmt.Errorf("invalid timestamp: %w", err)
	}
	return "content/pub.polis.core/comment/" + ts.Format("20060102") + "/" + meta.ID + ".md", nil
}

// commentAt is the comment at path as a registration names it, read
// from its signed source. False when no comment is there.
func commentAt(site storage.Site, path string) (*CommentMeta, bool) {
	data, err := site.Store().Get(context.Background(), path)
	if err != nil {
		return nil, false
	}
	m := metaOf(strings.TrimSuffix(pathpkg.Base(path), ".md"), "", string(data))
	if m.RootPost == "" {
		m.RootPost = m.InReplyTo
	}
	return m, m.CommentVersion != "" && m.InReplyTo != ""
}

// SendOwed sends the comment a site owes the discovery service, as it stands
// now, unless the service has it. Nothing is sent for one that was taken down.
// It is a re-registration, so it carries no agent marker: the comment itself
// says who made it.
func SendOwed(site storage.Site, item announce.Item, privateKey []byte, dsURL, baseURL string, deadline time.Time) (sent bool, err error) {
	err = announce.InTurn(site, dsURL, func() error {
		meta, ok := commentAt(site, item.Of)
		if !ok {
			return nil
		}
		held, err := discovery.NewClient(dsURL).Until(deadline).Lists("pub.polis.comment", strings.TrimRight(baseURL, "/")+"/"+item.Of, meta.CommentVersion)
		if err != nil || held {
			return err
		}
		sent = true
		return sendComment(site, meta, privateKey, dsURL, baseURL, true, discovery.AgentMarker{}, deadline, nil)
	})
	if errors.Is(err, errMoveBlessed) { // it was sent; comment sync moves it
		err = nil
	}
	return sent && err == nil, err
}
