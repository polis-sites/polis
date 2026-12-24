// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/publish"
	"github.com/polis-sites/polis/cli-go/pkg/render"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	polisurl "github.com/polis-sites/polis/cli-go/pkg/url"
)

// unpublishArgs is what `polis unpublish` was given on its command line.
type unpublishArgs struct {
	yes   bool
	url   string
	typ   string
	paths []string
}

// unpublishFlags is unpublish's flags, read into a.
func unpublishFlags(a *unpublishArgs) *flag.FlagSet {
	fs := newFlagSet("unpublish")
	fs.BoolVar(&a.yes, "y", false, "Skip confirmation prompt (same as --yes)")
	fs.BoolVar(&a.yes, "yes", false, "Skip confirmation prompt (same as -y)")
	fs.StringVar(&a.url, "url", "", "Unpublish this exact discovery-service URL only; local files are NOT touched. For removing a stale or duplicate (type,url) registration row.")
	fs.StringVar(&a.typ, "type", "", "Content type for --url (pub.polis.post | pub.polis.comment); inferred from the URL when omitted")
	return fs
}

// parseUnpublishArgs reads unpublish's flags wherever they appear, before or
// after the path, so `polis unpublish <path> -y` skips the prompt the same as
// `polis unpublish -y <path>`.
func parseUnpublishArgs(args []string) (unpublishArgs, error) {
	var a unpublishArgs
	paths, err := readArgs(unpublishFlags(&a), args, between(0, 1))
	if err != nil {
		return a, err
	}
	switch {
	case a.url == "" && len(paths) == 0:
		return a, errors.New("missing argument")
	case a.url != "" && len(paths) != 0:
		return a, fmt.Errorf("unexpected argument with --url, which touches no local file: %s", paths[0])
	}
	a.paths = paths
	return a, nil
}

func handleUnpublish(args []string) {
	parsed, err := parseUnpublishArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		printHelp(unpublishFlags(&unpublishArgs{}))
	}
	if err != nil {
		usageError(err, "unpublish", "<path> [-y|--yes]\n  -y, --yes  skip the confirmation prompt (before or after the path)\n  Example: polis unpublish content/pub.polis.core/post/20260201/my-post.md\n  Example: polis unpublish content/pub.polis.core/comment/20260201/comment-id.md\n  Discovery-only: polis unpublish --url https://you.example/comments/20260201/x.md")
	}

	dir := getDataDir()
	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory")
	}

	// Discovery-only unpublish of an explicit URL — does not read or mutate any
	// local file. Use for superseded/duplicate DS rows (e.g. a legacy mount-path
	// registration left behind by a path migration) where the local content and
	// its canonical registration must stay intact.
	if parsed.url != "" {
		if err := RunUnpublishURL(dir, parsed.url, parsed.typ, parsed.yes); err != nil {
			exitErrorCode(unpublishErrorCode(err), "%v", err)
		}
		return
	}

	contentPath := parsed.paths[0]

	if err := RunUnpublish(dir, contentPath, parsed.yes); err != nil {
		exitErrorCode(unpublishErrorCode(err), "%v", err)
	}
}

// errUnpublishNeedsYes is the refusal of an unconfirmed unpublish under --json.
// Unpublishing cannot be undone, and the callers most likely to pass --json —
// scripts and agents — are the ones a skipped prompt would hurt most.
// unpublishErrorCode is the --json error code for a failed unpublish: refused
// when it needed -y, failed otherwise.
func unpublishErrorCode(err error) string {
	switch {
	case errors.Is(err, errUnpublishNeedsYes):
		return codeRefused
	case errors.Is(err, errUnpublishNotFound):
		return codeNotFound
	}
	return codeFailed
}

var errUnpublishNotFound = errors.New("content not found")

var errUnpublishNeedsYes = errors.New("unpublish under --json requires -y (--yes): it cannot ask for confirmation, and unpublishing cannot be undone. Nothing was unpublished")

// RunUnpublish unpublishes a post or comment: notifies the DS, strips frontmatter,
// deletes version history, and saves the content as a draft.
//
// This is a clean break — all published identity (signature, version hash, version
// history) is erased. Any future republish is treated as a completely fresh publication.
func RunUnpublish(dataDir, contentPath string, skipConfirm bool) error {
	// Detect content type from path
	isPost := strings.HasPrefix(contentPath, "content/pub.polis.core/post/")
	isComment := strings.HasPrefix(contentPath, "content/pub.polis.core/comment/")

	if !isPost && !isComment {
		return fmt.Errorf("path must start with content/pub.polis.core/post/ or content/pub.polis.core/comment/: %s", contentPath)
	}
	if strings.Contains(contentPath, "..") {
		return fmt.Errorf("path must not contain '..': %s", contentPath)
	}

	// Verify file exists
	st := storage.NewSite(dataDir)
	ctx := context.Background()
	contentKey := filepath.ToSlash(contentPath)
	// Only a GENUINE absence is "not found"; any other failure is reported by the
	// read below with its own cause, as it was before.
	if present, existsErr := st.Exists(ctx, contentKey); existsErr == nil && !present {
		return fmt.Errorf("%w: %s", errUnpublishNotFound, contentPath)
	}

	// Read content for frontmatter extraction
	contentBytes, err := st.Get(ctx, contentKey)
	if err != nil {
		return fmt.Errorf("failed to read content file: %v", err)
	}
	contentStr := string(contentBytes)

	// Parse frontmatter for title (used in confirmation) and comment metadata
	fm := publish.ParseFrontmatter(contentStr)
	title := fm["title"]
	if title == "" {
		title = filepath.Base(contentPath)
	}

	// Determine content type for DS

	// Confirmation prompt unless -y. --json chooses an output format, not
	// consent: it cannot show a prompt, so it refuses rather than proceed.
	if !skipConfirm && jsonOutput {
		return errUnpublishNeedsYes
	}
	if !skipConfirm {
		contentKind := "post"
		if isComment {
			contentKind = "comment"
		}
		// The stored title is YAML-escaped; show what it says, not how it is
		// stored, or a quoted title prints as ""Foo: Bar"".
		fmt.Printf("Unpublish \"%s\"?\n\n", publish.UnquoteYAMLString(title))
		fmt.Println("This will:")
		fmt.Printf("  - Remove the %s from your site and from discovery\n", contentKind)
		if isPost {
			fmt.Println("  - Delete all version history")
		}
		fmt.Println("  - Move the content back to drafts (stripped of signatures and versions)")
		if isPost {
			fmt.Println("  - Orphan any blessed comments on this post")
		}
		fmt.Println()
		fmt.Println("If you republish this content later, it will be treated as a brand new publication.")
		fmt.Println()
		fmt.Print("Proceed? [y/N] ")

		var response string
		_, _ = fmt.Scanln(&response) // no input reads as "no"
		response = strings.TrimSpace(strings.ToLower(response))
		if response != "y" && response != "yes" {
			fmt.Println("[i] Cancelled")
			return nil
		}
	}

	polisBaseURL := os.Getenv("POLIS_BASE_URL")
	if polisBaseURL == "" {
		return fmt.Errorf("POLIS_BASE_URL not set")
	}
	if polisurl.ExtractDomain(polisBaseURL) == "" {
		return fmt.Errorf("could not extract domain from POLIS_BASE_URL")
	}
	privKey, err := loadPrivateKey(dataDir)
	if err != nil {
		return fmt.Errorf("failed to load private key: %v", err)
	}
	dsURL := resolvedDiscoveryURL()

	// ⭐ The one implementation, which /v1's post.unpublish runs too.
	res, err := ops.Unpublish(storage.At(dataDir), contentPath, polisBaseURL, dsURL, privKey, ops.Announcing(cliAnnouncer(), nil, "", nil))
	if err != nil {
		return err
	}
	contentURL := res.ContentURL
	draftsDir := filepath.Join(dataDir, filepath.FromSlash(pathpkg.Dir(res.DraftKey)))
	baseName := filepath.Base(contentPath)
	if !jsonOutput {
		switch {
		case dsURL == "":
			noteDSSkipped("telling the discovery service")
		case res.Discovery == "unpublished":
			fmt.Println("[✓] Unpublished from discovery service")
		case strings.HasPrefix(res.Discovery, announce.Failed):
			// Said at the end, below.
		default:
			fmt.Println("[i] DS unpublish skipped: site not registered with discovery service")
		}
	}

	// v4 incremental cascade for unpublished posts. Delete-and-cascade:
	// neighbors who showed it as a sibling get re-rendered; the index focus
	// shifts if it was the newest. Only relevant for posts (comments don't
	// participate in v4's per-post cascade today).
	if isPost {
		if shape, err := bundle.GetActiveShapeName(storage.At(dataDir)); err == nil && shape == "v4" {
			if err := unpublishStreamCascade(dataDir, contentPath); err != nil && !jsonOutput {
				fmt.Printf("[!] Warning: v4 unpublish cascade failed: %v\n", err)
			}
		}
	}
	// v5: the pages that showed an unpublished post; a comment renders in full.
	renderV5AfterChange(dataDir, contentPath)

	if jsonOutput {
		contentKind := "post"
		if isComment {
			contentKind = "comment"
		}
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "unpublish",
			"data": map[string]interface{}{
				"type":        contentKind,
				"path":        contentPath,
				"content_url": contentURL,
				"draft_path":  filepath.Join(draftsDir, baseName),
				"discovery":   res.Discovery,
			},
		})
	} else {
		contentKind := "Post"
		if isComment {
			contentKind = "Comment"
		}
		fmt.Println()
		fmt.Printf("[✓] %s unpublished: %s\n", contentKind, contentPath)
		fmt.Printf("[i] Draft saved to: %s\n", filepath.Join(draftsDir, baseName))
	}
	noteNotTold("It is off your site", res.Discovery, !stillOwed(dataDir, dsURL, announce.Unpublish, contentPath))

	return nil
}

// inferContentTypeFromURL guesses the DS content type from a content URL's path:
// comment URLs contain ".../comment(s)/...", post URLs ".../post(s)/...".
func inferContentTypeFromURL(u string) string {
	switch {
	case strings.Contains(u, "/comment"):
		return "pub.polis.comment"
	case strings.Contains(u, "/post"):
		return "pub.polis.post"
	default:
		return ""
	}
}

// RunUnpublishURL retires a single discovery-service registration by EXACT URL,
// signed with the site's identity key. Unlike RunUnpublish it performs NO local
// file changes — it does not strip frontmatter, delete the file, or rebuild the
// index. Use it to drop a superseded or duplicate (type,url) row at the DS (e.g.
// a legacy mount-path registration left by a path migration) while the local
// content and its canonical registration stay intact.
func RunUnpublishURL(dataDir, contentURL, contentType string, skipConfirm bool) error {
	if contentType == "" {
		contentType = inferContentTypeFromURL(contentURL)
	}
	if contentType != "pub.polis.post" && contentType != "pub.polis.comment" {
		return fmt.Errorf("could not determine content type from URL; pass --type pub.polis.post|pub.polis.comment")
	}
	if polisurl.ExtractDomain(contentURL) == "" {
		return fmt.Errorf("could not extract domain from URL: %s", contentURL)
	}

	if !skipConfirm && jsonOutput {
		return errUnpublishNeedsYes
	}
	if !skipConfirm {
		fmt.Printf("Unpublish discovery registration for:\n  %s\n  (type: %s)\n\n", contentURL, contentType)
		fmt.Println("This removes ONLY the discovery-service row. Local files are NOT touched.")
		fmt.Print("Proceed? [y/N] ")
		var response string
		_, _ = fmt.Scanln(&response) // no input reads as "no"
		if r := strings.TrimSpace(strings.ToLower(response)); r != "y" && r != "yes" {
			fmt.Println("[i] Cancelled")
			return nil
		}
	}

	privKey, err := loadPrivateKey(dataDir)
	if err != nil {
		return fmt.Errorf("failed to load private key: %v", err)
	}

	timestamp := discovery.SignedNow()
	canonical := discovery.MakeContentUnpublishCanonicalJSON(contentType, contentURL, timestamp)
	sig, err := signing.SignContent([]byte(canonical), privKey)
	if err != nil {
		return fmt.Errorf("failed to sign unpublish request: %v", err)
	}

	dsURL := resolvedDiscoveryURL()
	if dsURL == "" {
		return fmt.Errorf("discovery service is off (%s=%s): unpublishing a URL with no local file is a discovery-service call", discovery.EnvVar, discovery.NoneValue)
	}
	dsClient := discovery.NewClient(dsURL).Until(time.Now().Add(announceWait))
	if err := dsClient.UnpublishContent(contentType, contentURL, timestamp, sig); err != nil {
		return fmt.Errorf("DS unpublish failed: %v", err)
	}

	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "unpublish",
			"data": map[string]interface{}{
				"type": contentType, "content_url": contentURL, "discovery_only": true,
			},
		})
	} else {
		fmt.Printf("[✓] Unpublished discovery registration: %s\n", contentURL)
		fmt.Println("[i] Local files were not modified.")
	}
	return nil
}

// unpublishStreamCascade dispatches the v4-side cascade after a post is removed
// from a v4 tenant. Mirrors publishStreamCascade in publish.go but routes to
// UnpublishStream for the delete + pad-back-zone re-render.
func unpublishStreamCascade(dir, postPath string) error {
	url := os.Getenv("POLIS_BASE_URL")
	if url == "" {
		url = getBaseURLFromSite(dir)
	}
	coreBundle := loadOrDefaultBundle(dir)
	postsSource, _ := coreBundle.ContentDir("pub.polis.post")
	postsMountDir, _ := coreBundle.MountDir("pub.polis.post")
	commentsSource, _ := coreBundle.ContentDir("pub.polis.comment")
	commentsMountDir, _ := coreBundle.MountDir("pub.polis.comment")

	renderer, err := render.NewPageRenderer(render.PageConfig{
		Site:              storage.At(dir),
		CLIThemesDir:      findCLIThemesDir(),
		BaseURL:           url,
		PostsSourceDir:    postsSource,
		PostsMountDir:     postsMountDir,
		CommentsSourceDir: commentsSource,
		CommentsMountDir:  commentsMountDir,
		DiscoveryOff:      dsOff(),
		Served:            capability.ServedHere(os.Getenv),
		Operator:          capability.OperatorBuild(),
	})
	if err != nil {
		return fmt.Errorf("create renderer: %w", err)
	}
	return renderer.UnpublishStream(postPath)
}
