// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"fmt"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"io"
	"os"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/notification"
)

func handleNotifications(args []string) {
	if len(args) < 1 {
		handleNotificationsList([]string{})
		return
	}

	subcommand := args[0]
	subArgs := args[1:]

	switch subcommand {
	case "list":
		handleNotificationsList(subArgs)
	case "clear":
		handleNotificationsClear(subArgs)
	default:
		// Treat as list with options
		handleNotificationsList(args)
	}
}

// handleNotificationsClear empties the local notification state.
//
// ⚠️ This is a DELETE and nothing can undo it — no source anywhere can put the
// entries back. It used to live under `polis rebuild --notifications`, which is
// why the old flag is still accepted with a deprecation pointer: a verb called
// "rebuild" should only contain things that can be rebuilt.
func handleNotificationsClear(args []string) {
	plainArgs("notifications clear", args, noArgs, "")

	dir := getDataDir()
	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory")
	}

	count, err := notification.ClearAll(storage.At(dir))
	if err != nil {
		exitError("Failed to clear notifications: %v", err)
	}

	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "notifications clear",
			"data":    map[string]interface{}{"notifications_cleared": count},
		})
		return
	}
	fmt.Printf("[✓] Cleared %d notification(s)\n", count)
}

func handleNotificationsList(args []string) {
	fs := newFlagSet("notifications list")
	showAll := fs.Bool("all", false, "Show read notifications too")
	fs.BoolVar(showAll, "a", false, "Same as --all")
	parseArgs(fs, args, noArgs, "[--all]")

	dir := getDataDir()

	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory")
	}

	// Determine discovery domain
	discoveryURL := resolvedDiscoveryURL()
	discoveryDomain := extractDomain(discoveryURL)
	if discoveryDomain == "" {
		discoveryDomain = "default"
	}

	// Read notifications from new state file
	mgr := notification.NewManager(storage.At(dir), discoveryDomain)

	var entries []notification.StateEntry
	var err error

	if *showAll {
		entries, _, err = mgr.ListPaginated(0, 0, true)
	} else {
		entries, _, err = mgr.ListPaginated(0, 0, false)
	}
	if err != nil {
		exitError("Failed to list notifications: %v", err)
	}

	// Also this site's own comments whose blessing is still pending
	var pendingBlessings []map[string]interface{}

	baseURL := os.Getenv("POLIS_BASE_URL")

	if discoveryURL == "" {
		noteDSSkipped("looking for your comments awaiting a blessing (local notifications are listed)")
	} else if baseURL != "" {
		domain := extractDomain(baseURL)
		privKey, _ := loadPrivateKey(dir)
		client := discovery.NewAuthenticatedClient(discoveryURL, domain, privKey)

		// A blessing's actor is the commenter, so actor= asks for the requests
		// this site made. Those made to it are `polis blessing requests`.
		resp, err := client.QueryRelationships("pub.polis.comment.blessing", map[string]string{
			"actor":  domain,
			"status": "pending",
		})
		if err == nil {
			for _, r := range resp.Records {
				author, _ := r.Metadata["author"].(string)
				pendingBlessings = append(pendingBlessings, map[string]interface{}{
					"author":      author,
					"in_reply_to": r.TargetURL,
					"comment_url": r.SourceURL,
				})
			}
		}
	}

	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "notifications",
			"data": map[string]interface{}{
				"notifications":     entries,
				"pending_blessings": pendingBlessings,
			},
		})
	} else {
		totalCount := len(entries) + len(pendingBlessings)

		if totalCount == 0 {
			fmt.Println("[i] No notifications")
			return
		}

		fmt.Println()

		if len(entries) > 0 {
			fmt.Printf("[i] === Notifications (%d) ===\n", len(entries))
			for _, e := range entries {
				readMark := " "
				if e.ReadAt != "" {
					readMark = "."
				}
				fmt.Printf("  %s %s %s (%s)\n", readMark, e.Icon, e.Message, e.CreatedAt[:10])
			}
			fmt.Println()
		}

		if len(pendingBlessings) > 0 {
			printCommentsAwaitingBlessing(os.Stdout, pendingBlessings)
		}
	}
}

// printCommentsAwaitingBlessing lists this site's own comments that a post's
// author has not decided. It names no command: the decision is not this site's.
func printCommentsAwaitingBlessing(w io.Writer, pending []map[string]interface{}) {
	fmt.Fprintf(w, "[i] === Your Comments Awaiting a Blessing (%d) ===\n", len(pending))
	for _, b := range pending {
		fmt.Fprintf(w, "  %v\n    on %v\n", b["comment_url"], b["in_reply_to"])
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "[i] The author of each post decides.")
	fmt.Fprintln(w)
}
