// SPDX-License-Identifier: AGPL-3.0-only

package ops

import (
	"context"
	"errors"
	"fmt"
	"github.com/polis-sites/polis/cli-go/pkg/postpath"
	"github.com/polis-sites/polis/cli-go/pkg/version"
	"io/fs"
	pathpkg "path"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/comment"
	"github.com/polis-sites/polis/cli-go/pkg/contentpath"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/draft"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/publish"
	"github.com/polis-sites/polis/cli-go/pkg/render"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// postSourcePrefix is builtin_core.go's.
const (
	commentSourcePrefix = "content/pub.polis.core/comment/"
	commentDraftsDir    = ".polis/bundles/pub.polis.core/comments/drafts"
)

// UnpublishResult is what taking an item down did.
type UnpublishResult struct {
	Kind       string // "post" or "comment"
	Path       string // the source path it had
	ContentURL string // its address, as the discovery service knew it
	DraftKey   string // where its text now waits, as a draft
	DraftID    string // a post's draft id (the v5 app's drafts); "" for a comment
	// Discovery is what happened at the discovery service: "unpublished",
	// "pending" (it has not answered; the site goes on trying), "skipped" (no
	// discovery service, or this site is not registered with it) or
	// "failed: <why>". A failure there never undoes the local unpublish: the
	// site is the source, and unless the service refused, it is told again
	// later (SendOwed).
	Discovery string
}

// Unpublish takes one of the site's published posts or comments down: the text
// goes back to drafts without its signature and versions, and the published
// file, its version history, its rendered pages and its index entry are
// removed, and the manifest is updated. The discovery service is then told
// (signed with the site's key, when the site is registered there), the way how
// says: the site is the source, so nothing here waits for the service.
// Rendering the site afterwards is the caller's (the after-write module, or
// the CLI's own).
//
// ⭐ THE ONE IMPLEMENTATION: polis unpublish and /v1's post.unpublish both
// call it. It cannot be undone: publishing the draft again is a new
// publication, and blessed comments on a post are orphaned.
func Unpublish(site storage.Site, contentPath, baseURL, discoveryURL string, privateKey []byte, how *announce.Announcer) (*UnpublishResult, error) {
	isPost := strings.HasPrefix(contentPath, postSourcePrefix)
	isComment := strings.HasPrefix(contentPath, commentSourcePrefix)
	if !isPost && !isComment {
		return nil, fmt.Errorf("invalid path: it must start with %s or %s: %s", postSourcePrefix, commentSourcePrefix, contentPath)
	}
	if err := contentpath.Validate(contentPath); err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}
	if !strings.HasSuffix(contentPath, ".md") {
		return nil, fmt.Errorf("invalid path: it must name a published .md file: %s", contentPath)
	}
	ctx := context.Background()
	st := site.Store()
	data, err := st.Get(ctx, contentPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("content %s: %w", contentPath, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", contentPath, err)
	}
	published := string(data)

	res := &UnpublishResult{Kind: "post", Path: contentPath, Discovery: "skipped"}
	if isComment {
		res.Kind = "comment"
	}
	res.ContentURL = strings.TrimRight(baseURL, "/") + "/" + contentPath

	// ⛔ What the discovery service must be told is listed before anything is
	// removed, so a process that stops half way leaves it on record. (While
	// the file is still there, a pass over the list drops the entry: the item
	// was not taken down after all.)
	tell := discoveryURL != "" && baseURL != "" && len(privateKey) > 0 && discovery.IsRegisteredLocally(site, discoveryURL)
	var owed []announce.Item
	if tell {
		it := announce.NewItem(announce.Unpublish, contentPath, "")
		if _, oerr := announce.Owe(site, discoveryURL, it); oerr != nil {
			return nil, fmt.Errorf("record the unpublish: %w", oerr)
		}
		owed = append(owed, it)
	}

	// Back to drafts, stripped of its signature and versions.
	fm := publish.ParseFrontmatter(published)
	title := fm["title"]
	if title == "" {
		title = pathpkg.Base(contentPath)
	}
	body := publish.StripFrontmatter(published)
	base := pathpkg.Base(contentPath)
	if isPost {
		title = publish.UnquoteYAMLString(title)
		text := "# " + title + "\n\n" + render.StripLeadingTitleHeading(body, title)
		id, derr := draft.Save(site, strings.TrimSuffix(base, ".md"), text)
		if derr != nil {
			return nil, fmt.Errorf("write the draft: %w", derr)
		}
		res.DraftID, res.DraftKey = id, draft.Key(id)
	} else {
		res.DraftKey = commentDraftsDir + "/" + base
		if perr := st.Put(ctx, res.DraftKey, []byte(comment.UnpublishedDraftContent(published, title, body))); perr != nil {
			return nil, fmt.Errorf("write the draft: %w", perr)
		}
	}

	// The published file and what was made from it.
	if isPost {
		_ = st.Delete(ctx, version.VersionsKey(contentPath, ".versions"), storage.IgnoreMissing())
	}
	if derr := st.Delete(ctx, contentPath); derr != nil {
		return nil, fmt.Errorf("delete the published file: %w", derr)
	}
	html := strings.TrimSuffix(contentPath, ".md") + ".html"
	_ = st.Delete(ctx, html, storage.IgnoreMissing())
	if isPost {
		// Its page, wherever it is: the post mount, or its author's path.
		if page := postpath.PageFileFor(contentPath); page != "" {
			_ = st.Delete(ctx, page, storage.IgnoreMissing())
		}
	}
	if ierr := metadata.RemoveIndexEntry(site, contentPath); ierr != nil {
		return nil, fmt.Errorf("remove the index entry: %w", ierr)
	}
	if merr := publish.UpdateManifest(site); merr != nil {
		return nil, fmt.Errorf("update the manifest: %w", merr)
	}
	if tell {
		// A post whose move the service was never told of is still listed
		// there at its old address: that is taken down too.
		if was := publish.ForgetOwedPost(site, discoveryURL, contentPath); was != "" {
			it := announce.NewItem(announce.Unpublish, was, "")
			_, _ = announce.Owe(site, discoveryURL, it) // sent below whether or not it could be listed
			owed = append(owed, it)
		}
		res.Discovery = announceUnpublish(site, owed, baseURL, discoveryURL, privateKey, how)
	}
	return res, nil
}

// announceUnpublish tells the discovery service that items were taken down.
func announceUnpublish(site storage.Site, items []announce.Item, baseURL, dsURL string, privateKey []byte, how *announce.Announcer) string {
	key := append([]byte(nil), privateKey...) // the caller may zero its key
	pending, err := how.Run(announce.Act{
		Send: func(deadline time.Time) error {
			var errs []error
			for _, it := range items {
				_, err := sendUnpublish(site, it, baseURL, dsURL, key, deadline)
				errs = append(errs, err)
			}
			return errors.Join(errs...)
		},
		// sendUnpublish keeps the list, where Unpublish put them.
		Owe: func(error) error { return nil },
	})
	return announce.Outcome(pending, err, "unpublished")
}

// sendUnpublish tells the discovery service that one item was taken down, and
// takes it off the owed list once the service has it, or has refused. ⛔ It
// waits its turn behind a registration still being made, so it lands after it;
// and one published again at that address meanwhile is not taken down.
func sendUnpublish(site storage.Site, it announce.Item, baseURL, dsURL string, key []byte, deadline time.Time) (sent bool, err error) {
	err = announce.InTurn(site, dsURL, func() error {
		if _, err := site.Store().Stat(context.Background(), it.Of); err == nil {
			return nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		dsType := "pub.polis.post"
		if strings.HasPrefix(it.Of, commentSourcePrefix) {
			dsType = "pub.polis.comment"
		}
		url, ts := strings.TrimRight(baseURL, "/")+"/"+it.Of, time.Now().UTC().Format(time.RFC3339)
		sig, err := signing.SignContent([]byte(discovery.MakeContentUnpublishCanonicalJSON(dsType, url, ts)), key)
		if err != nil {
			return fmt.Errorf("sign the unpublish request: %w", err)
		}
		err = discovery.NewClient(dsURL).Until(deadline).UnpublishContent(dsType, url, ts, sig)
		// It never had it, or has taken it down already (an answer that was lost).
		if discovery.NotListed(err) {
			return nil
		}
		sent = err == nil
		return err
	})
	if err == nil || !announce.Retryable(err) {
		if serr := announce.Settle(site, dsURL, it); serr != nil {
			return sent, errors.Join(err, serr)
		}
		return sent, err
	}
	return false, errors.Join(err, announce.OweStill(site, dsURL, it))
}
