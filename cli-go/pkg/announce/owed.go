// SPDX-License-Identifier: AGPL-3.0-only

package announce

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// The kinds of thing a site owes its discovery service here. Posts have a list
// of their own (publish.OwedPosts).
const (
	Comment   = "comment"   // a comment, or its current version
	Unpublish = "unpublish" // a post or comment that was taken down
	Follow    = "follow"    // whether the site follows another
)

// Item is one thing the discovery service has yet to be told. ⭐ It names what
// to look at, not what to say: whoever sends it reads how the site stands by
// then, so a late follow is never announced after an unfollow, nor an
// unpublish sent for a post published again.
type Item struct {
	Kind string `json:"kind"`
	// Of is the content path, or the followed site's domain.
	Of string `json:"of"`
	// Made is when the act was made. It tells one act from a later one on the
	// same thing.
	Made string `json:"made"`
	// Since is when announcing it last failed or was left unfinished.
	Since string `json:"since"`
	// Grant is the grant an agent made the act under, "" for the owner's own.
	Grant string `json:"grant,omitempty"`
}

// NewItem is an act made now.
func NewItem(kind, of, grant string) Item {
	now := time.Now().UTC()
	return Item{Kind: kind, Of: of, Grant: grant, Made: now.Format(time.RFC3339Nano), Since: now.Format(time.RFC3339)}
}

// key is a site's file beside its registration with the discovery service; ""
// when the URL names no domain.
func key(dsURL, name string) string {
	d := discovery.ExtractDomainFromURL(dsURL)
	if d == "" {
		return ""
	}
	return ".polis/ds/" + d + "/" + name
}

// Owed lists what the site owes the discovery service, longest waiting first.
func Owed(site storage.Site, dsURL string) ([]Item, error) {
	k := key(dsURL, "announcements_owed.json")
	if !site.Valid() || k == "" {
		return nil, nil
	}
	data, err := site.Store().Get(context.Background(), k)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", k, err)
	}
	return f.Items, nil
}

// change rewrites the list with what edit makes of it. A list that cannot be
// read is started again: it is a to-do list.
func change(site storage.Site, dsURL string, edit func([]Item) []Item) error {
	k := key(dsURL, "announcements_owed.json")
	if !site.Valid() || k == "" {
		return nil
	}
	return storage.WithKeyLock(site.Store(), k, func() error {
		had, _ := Owed(site, dsURL)
		items := edit(had)
		if len(items) == 0 {
			return site.Store().Delete(context.Background(), k, storage.IgnoreMissing())
		}
		data, err := json.MarshalIndent(map[string]any{"items": items}, "", "  ")
		if err != nil {
			return err
		}
		return site.Store().Put(context.Background(), k, append(data, '\n'), storage.WithMode(0600))
	})
}

// Owe lists it, last, in place of an earlier act on the same thing. It reports
// whether there was one: the service may or may not have been told of that.
func Owe(site storage.Site, dsURL string, it Item) (earlier bool, err error) {
	err = change(site, dsURL, func(items []Item) []Item {
		kept := make([]Item, 0, len(items)+1)
		for _, o := range items {
			if o.Kind == it.Kind && o.Of == it.Of {
				earlier = true
				continue
			}
			kept = append(kept, o)
		}
		return append(kept, it)
	})
	return earlier, err
}

// IsOwed reports whether this very act is still on the list.
func IsOwed(site storage.Site, dsURL string, it Item) bool {
	items, _ := Owed(site, dsURL)
	for _, o := range items {
		if o.Kind == it.Kind && o.Of == it.Of && o.Made == it.Made {
			return true
		}
	}
	return false
}

// OweStill lists it again after a failure, unless a later act on the same
// thing has taken its place.
func OweStill(site storage.Site, dsURL string, it Item) error {
	it.Since = time.Now().UTC().Format(time.RFC3339)
	return change(site, dsURL, func(items []Item) []Item {
		kept := make([]Item, 0, len(items)+1)
		for _, o := range items {
			if o.Kind == it.Kind && o.Of == it.Of {
				if o.Made != it.Made {
					return items
				}
				continue
			}
			kept = append(kept, o)
		}
		return append(kept, it)
	})
}

// Settle takes it off the list, unless a later act on the same thing has taken
// its place.
func Settle(site storage.Site, dsURL string, it Item) error {
	had, err := Owed(site, dsURL)
	if err == nil && len(had) == 0 {
		return nil
	}
	return change(site, dsURL, func(items []Item) []Item {
		kept := make([]Item, 0, len(items))
		for _, o := range items {
			if o.Kind == it.Kind && o.Of == it.Of && o.Made == it.Made {
				continue
			}
			kept = append(kept, o)
		}
		return kept
	})
}

// InTurn runs fn while nothing else of the site's is being announced to dsURL.
// A site's announcements go one at a time, and each reads how the site stands
// when its turn comes, so an older one can never land after a newer one.
func InTurn(site storage.Site, dsURL string, fn func() error) error {
	k := key(dsURL, "posts_owed.json.sending")
	if k == "" {
		return fn()
	}
	return storage.WithKeyLock(site.Store(), k, fn)
}
