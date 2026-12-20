// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/netguard"
	"github.com/polis-sites/polis/cli-go/pkg/storage"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/feed"
	"github.com/polis-sites/polis/cli-go/pkg/following"
)

func handleDiscover(args []string) {
	fs := newFlagSet("discover")
	specificAuthor := fs.String("author", "", "Check a specific author")
	parseArgs(fs, args, noArgs, "[--author <url>]")

	dir := getDataDir()

	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory")
	}

	if discoveryURL == "" {
		noteDSSkipped("the discovery service's stream; reading the followed sites directly")
	}

	myDomain := discovery.ExtractDomainFromURL(baseURL)

	// Load following list
	f, err := following.LoadSite(getSite())
	if err != nil {
		exitError("Failed to load following.json: %v", err)
	}

	if f.Count() == 0 {
		if !jsonOutput {
			fmt.Println("[i] Not following any authors. Use 'polis follow <url>' to follow someone.")
		}
		if jsonOutput {
			outputJSON(map[string]interface{}{
				"status":  "success",
				"command": "discover",
				"data": map[string]interface{}{
					"authors_checked": 0,
					"total_new_items": 0,
					"items":           []interface{}{},
					"source":          discoverSource(discoveryURL == ""),
					"sites_failed":    0,
					"sites_waiting":   0,
				},
			})
		}
		return
	}

	// Build list of followed domains
	var domains []string
	var followURLs []string
	for _, entry := range f.All() {
		d := discovery.ExtractDomainFromURL(entry.URL)
		if d != "" {
			// If specific author requested, only include that one
			if *specificAuthor != "" {
				specificDomain := discovery.ExtractDomainFromURL(*specificAuthor)
				if d != specificDomain {
					continue
				}
			}
			domains = append(domains, d)
			followURLs = append(followURLs, entry.URL)
		}
	}

	if len(domains) == 0 {
		if *specificAuthor != "" {
			exitErrorCode(codeNotFound, "Not following %s", *specificAuthor)
		}
		exitErrorCode(codeNotFound, "No valid domains in following list")
	}

	// Determine discovery domain for cache scoping
	discoveryDomain := discovery.ExtractDomainFromURL(discoveryURL)
	if discoveryDomain == "" {
		discoveryDomain = "default"
	}

	cm := feed.NewCacheManager(storage.At(dir), discoveryDomain)

	var items []feed.FeedItem
	newCount := 0
	direct := discoveryURL == ""
	if !direct {
		// Query DS stream
		cursor, _ := cm.GetCursor()
		client := discovery.NewClient(discoveryURL)
		typeFilter := "pub.polis.post.published,pub.polis.post.republished,pub.polis.comment.published,pub.polis.comment.republished"
		actorFilter := discovery.JoinDomains(domains)

		result, err := client.StreamQuery(cursor, 1000, typeFilter, actorFilter, "")
		if err != nil {
			// The followed sites can still be read directly, into the same
			// cache: a post the stream brings later is the same item.
			fmt.Fprintf(os.Stderr, "[!] The discovery service's stream did not answer (%v); reading the followed sites directly\n", err)
			direct = true
		} else {
			// Transform events to feed items
			handler := &feed.FeedHandler{
				MyDomain:        myDomain,
				FollowedDomains: make(map[string]bool, len(domains)),
			}
			for _, d := range domains {
				handler.FollowedDomains[d] = true
			}

			items = handler.Process(result.Events)

			// Merge into cache
			if len(items) > 0 {
				newCount, err = cm.MergeItems(items)
				if err != nil {
					exitError("Failed to merge feed items: %v", err)
				}
			}

			// Update cursor
			if result.Cursor != "" && result.Cursor != cursor {
				_ = cm.SetCursor(result.Cursor)
			}
		}
	}
	waiting, failed := 0, 0
	if direct {
		r := &feed.DirectReader{
			Site: storage.At(dir), StateKey: feed.DirectStateKey(discoveryDomain), Client: discoverHTTPClient(),
			Log: func(action string, fields map[string]any) { logCLIAction(action, fields) },
		}
		fresh, res, err := feed.DirectFill(context.Background(), r, cm, feed.DirectSitesFrom(followURLs))
		if err != nil {
			exitError("Failed to read the followed sites: %v", err)
		}
		_ = cm.MarkChecked()
		sort.SliceStable(fresh, func(i, j int) bool {
			if fresh[i].AuthorURL != fresh[j].AuthorURL {
				return fresh[i].AuthorURL < fresh[j].AuthorURL
			}
			return feed.PublishedBefore(fresh[j].Published, fresh[i].Published)
		})
		items, newCount = fresh, len(fresh)
		waiting, failed = res.Waiting, res.Failed
	}

	if !jsonOutput {
		fmt.Printf("[i] Checking %d followed author(s)...\n\n", len(domains))

		// Print items grouped by author
		if len(items) > 0 {
			currentAuthor := ""
			for _, item := range items {
				if item.AuthorURL != currentAuthor {
					currentAuthor = item.AuthorURL
					fmt.Printf("\n%s\n", currentAuthor)
				}
				typeLabel := strings.ToUpper(item.Type)
				dateStr := item.Published
				if len(dateStr) > 10 {
					dateStr = dateStr[:10]
				}
				fmt.Printf("  [%s] %s - %s\n", typeLabel, item.Title, dateStr)
			}
		}

		fmt.Println()
		if failed > 0 {
			fmt.Printf("[!] %d site(s) did not answer; what they had is kept, and they are tried again later\n", failed)
		}
		if waiting > 0 {
			fmt.Printf("[i] %d site(s) were read in the last %d minutes, or wait for the next run\n", waiting, int(feed.DirectMinInterval.Minutes()))
		}
		if newCount > 0 {
			fmt.Printf("[✓] Found %d new item(s)\n", newCount)
		} else {
			fmt.Println("[i] No new content from followed authors")
		}
	}

	if jsonOutput {
		jsonItems := []map[string]interface{}{} // [] when there is nothing new, never null
		for _, item := range items {
			jsonItems = append(jsonItems, map[string]interface{}{
				"author":    item.AuthorURL,
				"type":      item.Type,
				"title":     item.Title,
				"url":       item.URL,
				"published": item.Published,
			})
		}

		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "discover",
			"data": map[string]interface{}{
				"authors_checked": len(domains),
				"total_new_items": newCount,
				"items":           jsonItems,
				"source":          discoverSource(direct),
				"sites_failed":    failed,
				"sites_waiting":   waiting,
			},
		})
	}
}

// discoverHTTPClient reads the followed sites when there is no discovery
// service: netguard's, so a followed address cannot point the CLI at a private
// one. A variable so tests can reach fake sites.
var discoverHTTPClient = func() *http.Client {
	return netguard.NewClient(netguard.Options{Timeout: feed.DirectTimeout, MaxBody: feed.DirectMaxRead + 1})
}

// discoverSource names where discover's items came from.
func discoverSource(direct bool) string {
	if direct {
		return "sites"
	}
	return "discovery"
}
