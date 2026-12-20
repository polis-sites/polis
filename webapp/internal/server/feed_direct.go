// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"context"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/feed"
	"github.com/polis-sites/polis/cli-go/pkg/following"
	"github.com/polis-sites/polis/cli-go/pkg/netguard"
)

// ⭐ THE FOLLOWING FEED WITH NO DISCOVERY SERVICE. A self-hosted instance
// with DISCOVERY_SERVICE_URL=none fills its network feed by reading each
// followed site's own public index (feed.DirectReader), within that reader's
// bounds, into the same cache the discovery service's stream fills. It runs
// wherever the stream sync would: at start, on TriggerSync, when the owner
// reads a stale network view, and on a backend that syncs on request.
// polis.pub always has a discovery service, so it never runs there.

// directFeedPassBudget is the longest one direct pass may take.
const directFeedPassBudget = 60 * time.Second

func (s *Server) directFeedReader() *feed.DirectReader {
	s.directFeedOnce.Do(func() {
		client := s.directFeedClient
		if client == nil {
			// ⛔ netguard's: a followed address cannot point the instance at a
			// private one.
			client = netguard.NewClient(netguard.Options{Timeout: feed.DirectTimeout, MaxBody: feed.DirectMaxRead + 1})
		}
		s.directFeed = &feed.DirectReader{
			Site:     s.Site(),
			StateKey: feed.DirectStateKey(s.GetDiscoveryDomain()),
			Client:   client,
			Log:      func(action string, fields map[string]any) { s.LogEvent(action, fields) },
		}
	})
	return s.directFeed
}

// syncFeedDirect runs one direct pass over the followed sites and returns how
// many posts it added to the network feed.
func (s *Server) syncFeedDirect() int {
	cm := s.feedCacheForScope("network")
	f, err := following.LoadSite(s.Site())
	if err != nil {
		// Could be transient: leave the cache stale so the next read retries.
		s.LogDebug("feed (direct): following load error: %v", err)
		return 0
	}
	var urls []string
	if f != nil {
		for _, e := range f.All() {
			urls = append(urls, e.URL)
		}
	}
	if len(urls) == 0 {
		_ = cm.MarkChecked()
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), directFeedPassBudget)
	defer cancel()
	fresh, _, err := feed.DirectFill(ctx, s.directFeedReader(), cm, feed.DirectSitesFrom(urls))
	if err != nil {
		s.LogWarn("feed (direct): %v", err)
		return 0
	}
	_ = cm.MarkChecked()
	if len(fresh) > 0 {
		if items, lerr := cm.List(); lerr == nil {
			s.kickOffExcerptFetch(cm, items)
		}
	}
	return len(fresh)
}
