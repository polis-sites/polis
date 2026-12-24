// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"fmt"
	"os"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/remote"
)

func handleUnfollow(args []string) {
	args = plainArgs("unfollow", args, exactly(1), "<author-url>")

	authorURL := args[0]
	dir := getDataDir()

	// Validate URL format
	if len(authorURL) < 8 || authorURL[:8] != "https://" {
		exitErrorCode(codeInvalidRequest, "Author URL must use HTTPS (e.g., https://example.com)")
	}

	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "polis not initialized. Run 'polis init' first.")
	}

	// Load discovery client
	discoveryURL := resolvedDiscoveryURL()
	privKey, err := loadPrivateKey(dir)
	if err != nil {
		exitErrorCode(codeNotReady, "Failed to load private key: %v", err)
	}
	baseURL := os.Getenv("POLIS_BASE_URL")

	// ⭐ The one implementation of unfollowing (ops.Unfollow): the site's rules,
	// the signed follow list through its own write point, the stream events.
	// This command used to deny the author's blessings and rewrite
	// following.json by hand, so the DS and other sites never heard of it.
	result, err := ops.Unfollow(cliContext(), ops.FollowSite{
		Site: getSite(), PrivateKey: privKey, BaseURL: baseURL, DiscoveryURL: discoveryURL,
		DS:        discovery.NewAuthenticatedClient(discoveryURL, discovery.ExtractDomainFromURL(baseURL), privKey),
		Remote:    remote.NewClient(),
		Emit:      func(action string, fields map[string]any) { logCLIAction(action, fields) },
		Announcer: cliAnnouncer(),
	}, authorURL)
	if err != nil {
		exitError("Failed to unfollow %s: %v", authorURL, err)
	}
	if discoveryURL == "" {
		noteDSSkipped("re-checking blessings against your rules and announcing the unfollow")
	}
	commentCount, deniedCount, failedCount, removed := result.CommentsFound, result.CommentsDenied, result.CommentsFailed, result.WasFollowing

	noteNotTold("The unfollow is saved on your site", result.Discovery,
		!stillOwed(dir, discoveryURL, announce.Follow, discovery.ExtractDomainFromURL(authorURL)))

	renderFollowingPage(dir)

	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "unfollow",
			"data": map[string]interface{}{
				"author_url":             authorURL,
				"comments_found":         commentCount,
				"comments_denied":        deniedCount,
				"removed_from_following": removed,
				"discovery":              result.Discovery,
			},
		})
	} else {
		fmt.Println()
		fmt.Printf("[✓] Successfully unfollowed %s\n", authorURL)
		fmt.Printf("  - Removed from following.json\n")
		if commentCount > 0 {
			if failedCount == 0 {
				fmt.Printf("  - Denied %d blessed comment(s)\n", deniedCount)
			} else {
				fmt.Printf("  - Denied %d/%d comment(s) (%d failed)\n", deniedCount, commentCount, failedCount)
			}
		}
	}
}
