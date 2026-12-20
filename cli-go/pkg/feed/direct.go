// SPDX-License-Identifier: AGPL-3.0-only

package feed

// ⭐ THE FOLLOWING FEED WITH NO DISCOVERY SERVICE: READ EACH FOLLOWED SITE.
//
// Every polis site publishes its own content index, content/pub.polis.core/
// index.jsonl, as a plain file: a polis server serves it, and so does any
// static host (GitHub Pages, a bucket, rsync to a web server). So the feed of
// the sites a site follows can be filled with no discovery service at all, by
// asking each of them for that file. DirectReader does that.
//
// A post read this way becomes the same feed item the discovery service's
// event for it would (ComputeItemID over the author's address and the post's
// source address, which is what the site registered), so a post seen both ways
// is one item.
//
// ⛔ BOUNDED. A site is read at most once per DirectMinInterval, at most
// DirectFetchCap sites per pass (the longest-unread first), DirectAtOnce at a
// time, and only the tail of a large index is kept (DirectMaxIndex); a site
// that sends more than DirectMaxRead in a full answer is a failed read. An
// unchanged index costs the site a 304 (ETag / Last-Modified).
//
// ⛔ UNREACHABILITY IS NEVER EVICTION. A read that fails changes nothing that
// is held: the feed cache keeps every item it had, and the site is retried
// with backoff. Only merging adds; nothing here removes.
//
// ⚠️ What it does not do: it reads posts only (not comments), checks no
// signature (nor does the discovery-service path: the feed is a list of
// links, and the post page is the site's own), and, like the discovery-service
// path, it removes nothing when a post is unpublished.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/atomicfile"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// The bounds of a direct read, and their reasons.
const (
	// DirectMinInterval: a site is read at most once per five minutes, however
	// often the feed is asked for.
	DirectMinInterval = 5 * time.Minute
	// DirectFetchCap: sites read in one pass; the rest wait for the next.
	DirectFetchCap = 20
	// DirectAtOnce: reads in flight at once.
	DirectAtOnce = 4
	// DirectMaxIndex: the most of a site's index kept, from its end, where the
	// newest entries are (asked for with a Range request).
	DirectMaxIndex = 1 << 20
	// DirectMaxRead: the most read of a site that ignores the Range request.
	DirectMaxRead = 8 << 20
	// DirectPostsPerSite: the newest posts taken from one site in one read.
	DirectPostsPerSite = 50
	// DirectTimeout: the longest one read may take.
	DirectTimeout = 15 * time.Second
)

// IndexPath is where every polis site publishes its content index.
const IndexPath = "content/pub.polis.core/index.jsonl"

// DirectStateKey is the direct reader's bookkeeping, beside the feed cache.
func DirectStateKey(discoveryDomain string) string {
	return ".polis/ds/" + discoveryDomain + "/pub.polis.core/state/pub.polis.feed.direct.json"
}

// DirectSite is one followed site: its domain and the address it was followed
// at (its index is read under that address, so a site at a path works).
type DirectSite struct {
	Domain  string
	BaseURL string
	// Unconditional: read the whole answer even if the site says it has not
	// changed (the cache holds nothing of the site, so "unchanged" would leave
	// it empty).
	Unconditional bool
}

// DirectSitesFrom turns followed addresses into sites, skipping any that is
// not an http(s) address and repeats.
func DirectSitesFrom(urls []string) []DirectSite {
	seen := map[string]bool{}
	var out []DirectSite
	for _, raw := range urls {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
			continue
		}
		d := strings.ToLower(u.Hostname())
		if seen[d] {
			continue
		}
		seen[d] = true
		base := u.Scheme + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/")
		out = append(out, DirectSite{Domain: d, BaseURL: base})
	}
	return out
}

// directRow is one site's read bookkeeping.
type directRow struct {
	LastTry      time.Time `json:"last_try,omitempty"`
	LastOK       time.Time `json:"last_ok,omitempty"`
	NextAt       time.Time `json:"next_at,omitempty"`
	Tries        int       `json:"tries,omitempty"`
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"last_modified,omitempty"`
}

type directState struct {
	Sites map[string]directRow `json:"sites"`
}

// DirectReader fills a feed cache from the followed sites themselves.
type DirectReader struct {
	// Site is the reading site; its bookkeeping is kept under StateKey.
	Site     storage.Site
	StateKey string
	// Client reads the sites. ⛔ netguard's wherever the instance faces the
	// internet.
	Client *http.Client
	// Log records one event (name, fields). nil logs nothing.
	Log func(action string, fields map[string]any)
	// Now is the clock (tests).
	Now func() time.Time

	mu sync.Mutex
}

// DirectResult is what one pass did.
type DirectResult struct {
	// Read: sites that answered (an unchanged index included).
	Read int
	// Failed: sites that did not answer usefully; what they had is kept.
	Failed int
	// Waiting: sites read too recently, or over this pass's cap.
	Waiting int
	// Items: the posts the sites listed, for merging.
	Items []FeedItem
}

func (r *DirectReader) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

func (r *DirectReader) log(action string, fields map[string]any) {
	if r.Log != nil {
		r.Log(action, fields)
	}
}

func (r *DirectReader) load(ctx context.Context) directState {
	st := directState{Sites: map[string]directRow{}}
	data, err := r.Site.Store().Get(ctx, r.StateKey)
	if err != nil {
		return st
	}
	_ = json.Unmarshal(data, &st)
	if st.Sites == nil {
		st.Sites = map[string]directRow{}
	}
	return st
}

func (r *DirectReader) save(ctx context.Context, st directState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(ctx, r.Site, r.StateKey, append(data, '\n'), 0600)
}

// Pass reads the sites that are due, within the bounds, and returns their
// posts as feed items. It merges nothing: the caller merges into its cache.
func (r *DirectReader) Pass(ctx context.Context, sites []DirectSite) (DirectResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var res DirectResult
	now := r.now()
	st := r.load(ctx)

	// Due: never read, or past its next time; longest-unread first.
	var due []DirectSite
	for _, s := range sites {
		row := st.Sites[s.Domain]
		if !row.NextAt.IsZero() && row.NextAt.After(now) {
			res.Waiting++
			continue
		}
		due = append(due, s)
	}
	sort.SliceStable(due, func(i, j int) bool {
		return st.Sites[due[i].Domain].LastTry.Before(st.Sites[due[j].Domain].LastTry)
	})
	if len(due) > DirectFetchCap {
		res.Waiting += len(due) - DirectFetchCap
		due = due[:DirectFetchCap]
	}

	type done struct {
		s     DirectSite
		items []FeedItem
		etag  string
		lm    string
		err   error
	}
	out := make(chan done, len(due))
	sem := make(chan struct{}, DirectAtOnce)
	for _, s := range due {
		// ⛔ The row is read HERE, before the goroutine starts: the loop below
		// writes st.Sites while reads are still running, so a goroutine must
		// never touch the map itself.
		row := st.Sites[s.Domain]
		go func(s DirectSite, row directRow) {
			sem <- struct{}{}
			defer func() { <-sem }()
			if s.Unconditional {
				row.ETag, row.LastModified = "", ""
			}
			items, etag, lm, err := ReadSiteIndex(ctx, r.Client, s, row.ETag, row.LastModified)
			out <- done{s, items, etag, lm, err}
		}(s, row)
	}
	for range due {
		d := <-out
		row := st.Sites[d.s.Domain]
		row.LastTry = now
		if d.err != nil {
			// ⛔ Keep what is held; try again later.
			row.Tries++
			row.NextAt = now.Add(directBackoff(row.Tries))
			res.Failed++
			r.log("pub.polis.feed.direct_failed", map[string]any{"target": d.s.Domain, "tries": row.Tries, "error": d.err.Error()})
		} else {
			row.Tries, row.LastOK = 0, now
			row.NextAt = now.Add(DirectMinInterval)
			if d.etag != "" || d.lm != "" {
				row.ETag, row.LastModified = d.etag, d.lm
			}
			res.Read++
			res.Items = append(res.Items, d.items...)
		}
		st.Sites[d.s.Domain] = row
	}
	if len(due) > 0 {
		if err := r.save(ctx, st); err != nil {
			return res, err
		}
		r.log("pub.polis.feed.direct_pass", map[string]any{"read": res.Read, "failed": res.Failed, "waiting": res.Waiting, "items": len(res.Items)})
	}
	return res, nil
}

// directBackoff is the wait after the n-th failed read in a row.
func directBackoff(n int) time.Duration {
	steps := []time.Duration{5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour}
	if n < 1 {
		n = 1
	}
	if n > len(steps) {
		n = len(steps)
	}
	return steps[n-1]
}

// errNotModified is an index unchanged since the last read: no items, no
// failure.
var errNotModified = errors.New("not modified")

// ReadSiteIndex reads one site's content index and returns its newest posts as
// feed items. A 304 is a success with no items. etag and lastModified are the
// validators to send next time.
func ReadSiteIndex(ctx context.Context, client *http.Client, s DirectSite, etag, lastModified string) (items []FeedItem, newETag, newLM string, err error) {
	if client == nil {
		return nil, "", "", errors.New("no client")
	}
	ctx, cancel := context.WithTimeout(ctx, DirectTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL+"/"+IndexPath, nil)
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=-%d", DirectMaxIndex))
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if lastModified != "" {
		req.Header.Set("If-Modified-Since", lastModified)
	}
	resp, err := client.Do(req) //nolint:gosec // G704: the address is a site the owner follows, and the client is netguard's wherever the instance faces the internet
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	data, err := readIndexTail(resp)
	if errors.Is(err, errNotModified) {
		return nil, etag, lastModified, nil
	}
	if err != nil {
		return nil, "", "", err
	}
	return indexPosts(s, data), resp.Header.Get("ETag"), resp.Header.Get("Last-Modified"), nil
}

// readIndexTail is the newest part of an answer: a 206's bytes after its
// first (partial) line, or a 200's last DirectMaxIndex bytes.
func readIndexTail(resp *http.Response) ([]byte, error) {
	switch resp.StatusCode {
	case http.StatusNotModified:
		return nil, errNotModified
	case http.StatusPartialContent:
		data, err := io.ReadAll(io.LimitReader(resp.Body, DirectMaxIndex+1))
		if err != nil {
			return nil, err
		}
		if len(data) > DirectMaxIndex {
			return nil, errors.New("partial answer larger than asked for")
		}
		// The range may start mid-line unless it is the whole file.
		if !strings.HasPrefix(resp.Header.Get("Content-Range"), "bytes 0-") {
			if i := bytes.IndexByte(data, '\n'); i >= 0 {
				data = data[i+1:]
			} else {
				data = nil
			}
		}
		return data, nil
	case http.StatusOK, http.StatusRequestedRangeNotSatisfiable:
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			return nil, nil // an empty index
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, DirectMaxRead+1))
		if err != nil {
			return nil, err
		}
		if len(data) > DirectMaxRead {
			return nil, errors.New("index larger than the read limit")
		}
		if len(data) > DirectMaxIndex {
			data = data[len(data)-DirectMaxIndex:]
			if i := bytes.IndexByte(data, '\n'); i >= 0 {
				data = data[i+1:]
			}
		}
		return data, nil
	default:
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
}

// indexPosts is a site's newest posts, as the feed items the discovery
// service's events for them would be.
func indexPosts(s DirectSite, data []byte) []FeedItem {
	var posts []metadata.IndexEntry
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), DirectMaxIndex)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var e metadata.IndexEntry
		if json.Unmarshal(line, &e) != nil || e.Type != "post" || !directPath(e.Path) {
			continue
		}
		posts = append(posts, e)
	}
	sort.SliceStable(posts, func(i, j int) bool { return PublishedBefore(posts[j].Published, posts[i].Published) })
	if len(posts) > DirectPostsPerSite {
		posts = posts[:DirectPostsPerSite]
	}
	items := make([]FeedItem, 0, len(posts))
	for _, e := range posts {
		it := FeedItem{
			Type:         "post",
			EventType:    "pub.polis.post.published",
			Title:        e.Title,
			URL:          s.BaseURL + "/" + e.Path,
			Published:    e.Published,
			Hash:         e.CurrentVersion,
			AuthorURL:    "https://" + s.Domain,
			AuthorDomain: s.Domain,
		}
		if n := len(e.Previous); n > 0 && directPath(e.Previous[n-1]) {
			it.PreviousURL = s.BaseURL + "/" + e.Previous[n-1]
		}
		items = append(items, it)
	}
	return items
}

// directPath reports whether an index path stays on the site: relative, no
// escape, no scheme.
func directPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "://") || strings.Contains(p, "\\") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." || seg == "." || seg == "" {
			return false
		}
	}
	return true
}

// DirectFill runs one direct pass and merges what it read into cm, returning
// the items newly added (those cm did not already hold) and the pass.
func DirectFill(ctx context.Context, r *DirectReader, cm *CacheManager, sites []DirectSite) ([]FeedItem, DirectResult, error) {
	held := map[string]bool{}
	heldSite := map[string]bool{}
	if existing, lerr := cm.List(); lerr == nil {
		for _, it := range existing {
			held[it.ID] = true
			heldSite[strings.ToLower(it.AuthorDomain)] = true
		}
	} else if !errors.Is(lerr, fs.ErrNotExist) {
		return nil, DirectResult{}, lerr
	}
	asked := make([]DirectSite, len(sites))
	for i, s := range sites {
		s.Unconditional = !heldSite[s.Domain]
		asked[i] = s
	}
	res, err := r.Pass(ctx, asked)
	if err != nil || len(res.Items) == 0 {
		return nil, res, err
	}
	var fresh []FeedItem
	for _, it := range res.Items {
		if !held[ComputeItemID(it.AuthorURL, it.URL)] && (it.PreviousURL == "" || !held[ComputeItemID(it.AuthorURL, it.PreviousURL)]) {
			fresh = append(fresh, it)
		}
	}
	if _, err := cm.MergeItems(res.Items); err != nil {
		return nil, res, err
	}
	return fresh, res, nil
}
