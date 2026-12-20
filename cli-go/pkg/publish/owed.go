// SPDX-License-Identifier: AGPL-3.0-only

package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// OwedPost is a post that is published on the site and that the discovery
// service has not been told of, or not of its current version.
type OwedPost struct {
	Path         string `json:"path"`
	PreviousPath string `json:"previous_path,omitempty"`
	// Since is when the registration last failed or was left unfinished.
	Since string `json:"since"`
}

// owedPostsKey is where a site lists the posts it still owes a discovery
// service, beside its registration with that service. "" when the URL names no
// domain.
func owedPostsKey(dsURL string) string {
	dsDomain := discovery.ExtractDomainFromURL(dsURL)
	if dsDomain == "" {
		return ""
	}
	return ".polis/ds/" + dsDomain + "/posts_owed.json"
}

// OwedPosts lists the posts the site still owes the discovery service, the one
// waiting longest first.
func OwedPosts(site storage.Site, dsURL string) ([]OwedPost, error) {
	key := owedPostsKey(dsURL)
	if !site.Valid() || key == "" {
		return nil, nil
	}
	data, err := site.Store().Get(context.Background(), key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f struct {
		Posts []OwedPost `json:"posts"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	return f.Posts, nil
}

// changeOwed rewrites the list without path, and with p at its end when p is
// given. A list that cannot be read is started again: it is a to-do list, and
// what it lost is found by the daily parity check on a hosted site.
func changeOwed(site storage.Site, dsURL, path string, p *OwedPost) error {
	key := owedPostsKey(dsURL)
	if key == "" {
		return nil
	}
	return storage.WithKeyLock(site.Store(), key, func() error {
		posts, _ := OwedPosts(site, dsURL)
		kept := make([]OwedPost, 0, len(posts)+1)
		for _, o := range posts {
			// What the service was never told of a move stays with the post:
			// from where it last knew the post to be.
			if p != nil && o.PreviousPath != "" && (o.Path == p.PreviousPath || (o.Path == p.Path && p.PreviousPath == "")) {
				p.PreviousPath = o.PreviousPath
			}
			if o.Path != path {
				kept = append(kept, o)
			}
		}
		if p == nil && len(kept) == len(posts) {
			return nil
		}
		if p != nil {
			kept = append(kept, *p)
		}
		if len(kept) == 0 {
			return site.Store().Delete(context.Background(), key, storage.IgnoreMissing())
		}
		data, err := json.MarshalIndent(map[string]any{"posts": kept}, "", "  ")
		if err != nil {
			return err
		}
		return site.Store().Put(context.Background(), key, append(data, '\n'), storage.WithMode(0600))
	})
}

func markOwed(site storage.Site, dsURL string, result *PublishResult) error {
	return changeOwed(site, dsURL, result.Path, &OwedPost{
		Path: result.Path, PreviousPath: result.PreviousPath, Since: time.Now().UTC().Format(time.RFC3339),
	})
}

func clearOwed(site storage.Site, dsURL, path string) error {
	return changeOwed(site, dsURL, path, nil)
}

// WithRegistrations runs fn while no post of the site is being registered with
// dsURL. Registrations of one site go one at a time, so an older version can
// never land after a newer one. Taking one down takes its turn among them
// (announce.InTurn), and a registration whose turn comes later finds no post.
func WithRegistrations(site storage.Site, dsURL string, fn func() error) error {
	return announce.InTurn(site, dsURL, fn)
}

// RegisterOwedPosts registers the posts the site still owes the discovery
// service, stopping at the first failure (that post goes to the back of the
// list, so one the service refuses does not hold up the rest) and, when limit
// is not zero, once limit has passed. It reports how many it registered and
// how many are still owed.
//
// It is a re-registration, so it carries no agent marker: the post itself
// says who made it. A version the discovery service already holds (its answer
// was lost) is not sent again, which would announce it twice.
func RegisterOwedPosts(site storage.Site, privateKey []byte, cfg *Config, limit time.Duration) (registered, left int, err error) {
	dsURL, baseURL := resolveDiscoveryConfig(cfg)
	if dsURL == "" || baseURL == "" || len(privateKey) == 0 || !discovery.IsRegisteredLocally(site, dsURL) {
		return 0, 0, nil
	}
	posts, err := OwedPosts(site, dsURL)
	if err != nil || len(posts) == 0 {
		return 0, 0, err
	}
	var deadline time.Time
	if limit > 0 {
		deadline = time.Now().Add(limit)
	}
	for _, o := range posts {
		result, ok := currentPost(site, o.Path)
		if !ok { // taken down, or moved: nothing left to register here
			if err = clearOwed(site, dsURL, o.Path); err != nil {
				break
			}
			continue
		}
		result.PreviousPath = o.PreviousPath
		sent := false
		err = WithRegistrations(site, dsURL, func() error {
			held, herr := dsHolds(dsURL, baseURL, result, deadline)
			if herr != nil || held {
				return herr
			}
			sent = true
			return register(site, result, privateKey, dsURL, baseURL, discovery.AgentMarker{}, deadline)
		})
		if err != nil {
			err = fmt.Errorf("%s: %w", o.Path, err)
			if merr := markOwed(site, dsURL, result); merr != nil {
				err = errors.Join(err, merr)
			}
			break
		}
		if err = clearOwed(site, dsURL, o.Path); err != nil {
			break
		}
		if sent {
			registered++
		}
	}
	rest, _ := OwedPosts(site, dsURL)
	return registered, len(rest), err
}

// currentPost is the post at path as a registration names it, read from its
// signed source. False when no post is there.
func currentPost(site storage.Site, path string) (*PublishResult, bool) {
	data, err := site.Store().Get(context.Background(), path)
	if err != nil {
		return nil, false
	}
	fm := ParseFrontmatter(string(data))
	if fm["current-version"] == "" {
		return nil, false
	}
	return &PublishResult{
		Path: path, Version: fm["current-version"],
		Title: strings.ToValidUTF8(UnquoteYAMLString(fm["title"]), "\uFFFD"),
	}, true
}

// dsHolds reports whether the discovery service already has this version.
func dsHolds(dsURL, baseURL string, result *PublishResult, deadline time.Time) (bool, error) {
	return discovery.NewClient(dsURL).Until(deadline).Lists("pub.polis.post", SourceURL(baseURL, result.Path), result.Version)
}

// ForgetOwedPost takes a post that was taken down off the list of posts
// to register, and names the address the discovery service last knew it by
// when it was never told of a move: "" otherwise.
func ForgetOwedPost(site storage.Site, dsURL, path string) (previous string) {
	posts, _ := OwedPosts(site, dsURL)
	for _, o := range posts {
		if o.Path == path {
			previous = o.PreviousPath
		}
	}
	_ = clearOwed(site, dsURL, path) // it stays listed: the next pass finds no post and drops it
	return previous
}
