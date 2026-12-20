// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"context"
	"fmt"

	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"github.com/polis-sites/polis/cli-go/pkg/tag"
)

func handleTag(args []string) {
	if len(args) < 1 {
		exitUsage("", printTagUsage)
	}

	subcommand := args[0]
	subArgs := args[1:]

	switch subcommand {
	case "list":
		plainArgs("tag list", subArgs, noArgs, "")
		handleTagList()
	case "show":
		subArgs = plainArgs("tag show", subArgs, exactly(1), "<name>")
		handleTagShow(subArgs[0])
	case "apply":
		subArgs = plainArgs("tag apply", subArgs, exactly(2), "<name> <target-uri>")
		handleTagApply(subArgs[0], subArgs[1])
	case "remove":
		subArgs = plainArgs("tag remove", subArgs, exactly(2), "<name> <target-uri>")
		handleTagRemove(subArgs[0], subArgs[1])
	case "delete":
		subArgs = plainArgs("tag delete", subArgs, exactly(1), "<name>")
		handleTagDelete(subArgs[0])
	default:
		exitUsage(fmt.Sprintf("Unknown tag subcommand: %s", subcommand), printTagUsage)
	}
}

func printTagUsage() {
	fmt.Print(`polis Tag - Content Tagging

Usage:
  polis tag <subcommand> [options]

Subcommands:
  list                          List all tags
  show <name>                   Show targets for a tag
  apply <name> <target-uri>     Tag content with a tag name
  remove <name> <target-uri>    Remove a target from a tag
  delete <name>                 Delete an entire tag

Examples:
  polis tag list
  polis tag show rust
  polis tag apply rust https://alice.com/posts/hello
  polis tag remove rust https://alice.com/posts/hello
  polis tag delete rust
`)
}

func handleTagList() {

	tags, err := tag.ListTags(getSite())
	if err != nil {
		exitError("Failed to list tags: %v", err)
	}

	if jsonOutput {
		tagMaps := make([]map[string]interface{}, 0, len(tags))
		for _, tf := range tags {
			tagMaps = append(tagMaps, map[string]interface{}{
				"tag":     tf.Tag,
				"count":   len(tf.Targets),
				"updated": tf.Updated,
			})
		}
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "tag",
			"data": map[string]interface{}{
				"tags":  tagMaps,
				"count": len(tagMaps),
			},
		})
		return
	}

	if len(tags) == 0 {
		fmt.Println("[i] No tags found")
		return
	}

	for _, tf := range tags {
		fmt.Printf("  %s (%d targets)\n", tf.Tag, len(tf.Targets))
	}
}

func handleTagShow(name string) {

	normalized, err := tag.NormalizeTagName(name)
	if err != nil {
		exitErrorCode(codeInvalidRequest, "Invalid tag name: %v", err)
	}

	tf, err := tag.LoadTag(getSite(), normalized)
	if err != nil {
		exitError("Failed to load tag %q: %v", normalized, err)
	}

	if jsonOutput {
		targets := make([]map[string]interface{}, 0, len(tf.Targets))
		for _, t := range tf.Targets {
			targets = append(targets, map[string]interface{}{
				"uri":   t.URI,
				"added": t.Added,
			})
		}
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "tag",
			"data": map[string]interface{}{
				"tag":     tf.Tag,
				"targets": targets,
				"count":   len(targets),
			},
		})
		return
	}

	fmt.Printf("[i] Tag: %s (%d targets)\n", tf.Tag, len(tf.Targets))
	for _, t := range tf.Targets {
		fmt.Printf("  %s (added %s)\n", t.URI, t.Added)
	}
}

func handleTagApply(name, targetURI string) {
	// ⭐ The operation /v1 serves (tag.apply), in process: the signed tag
	// file, its discovery service sync, its render and its event.
	data := dispatchTag("apply", map[string]any{"tag": name, "target_uri": targetURI})
	tagName, _ := data["tag"].(string)
	count := toInt(data["count"])

	if jsonOutput {
		out := map[string]interface{}{
			"tag":        tagName,
			"target_uri": targetURI,
			"count":      count,
		}
		if tagName != name {
			// The name as typed, beside the name stored, so a script sees the change.
			out["requested"] = name
		}
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "tag",
			"data":    out,
		})
		return
	}

	fmt.Printf("[✓] Tagged %s with %q (%d targets)\n", targetURI, tagName, count)
	if note := tagRenameNote(name, tagName); note != "" {
		fmt.Println(note)
	}
}

// tagRenameNote is the line tag apply prints when the name it stored is not
// the name it was given (a tag name keeps only lowercase a-z, 0-9 and
// hyphens), or "" when they are the same.
func tagRenameNote(requested, stored string) string {
	if requested == stored || stored == "" {
		return ""
	}
	return fmt.Sprintf("[i] Stored the tag as %q, not %q: a tag name keeps only lowercase letters, digits and hyphens", stored, requested)
}

func handleTagRemove(name, targetURI string) {
	// ⭐ The operation /v1 serves (tag.remove), in process.
	data := dispatchTag("remove", map[string]any{"tag": name, "target_uri": targetURI})
	tagName, _ := data["tag"].(string)
	count := toInt(data["count"])

	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "tag",
			"data": map[string]interface{}{
				"tag":        tagName,
				"target_uri": targetURI,
				"count":      count,
			},
		})
		return
	}

	fmt.Printf("[✓] Removed %s from %q (%d targets remaining)\n", targetURI, tagName, count)
}

func handleTagDelete(name string) {
	normalized, err := tag.NormalizeTagName(name)
	if err != nil {
		exitErrorCode(codeInvalidRequest, "Invalid tag name: %v", err)
	}

	// ⭐ The operation /v1 serves (tag.delete), in process: it unregisters
	// every target from the discovery service, then deletes the file.
	dispatchTag("delete", map[string]any{"tag": normalized})

	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "tag",
			"data": map[string]interface{}{
				"tag":     normalized,
				"deleted": true,
			},
		})
		return
	}

	fmt.Printf("[✓] Deleted tag %q\n", normalized)
}

// dispatchTag runs a tag operation through the CLI's action layer and exits on
// failure, as the commands always have.
func dispatchTag(action string, payload map[string]any) map[string]any {
	dir := getDataDir()
	privKey, err := loadPrivateKey(dir)
	if err != nil {
		exitErrorCode(codeNotReady, "Failed to load private key: %v", err)
	}
	defer signing.ZeroKey(privKey)
	pubKey, _ := storage.NewPOSIX(dir).Get(context.Background(), ".polis/keys/id_ed25519.pub")
	engine, err := cliEngine(dir, privKey, pubKey)
	if err != nil {
		exitError("Failed to start: %v", err)
	}
	res, err := engine.Dispatch(cliContext(), ops.ActionRequest{Action: action, ContentType: "pub.polis.tag", Payload: payload})
	if err != nil {
		verbs := map[string]string{"apply": "apply tag", "remove": "remove target", "delete": "delete tag"}
		exitError("Failed to %s: %v", verbs[action], err)
	}
	if dsOff() {
		noteDSSkipped("syncing the tag with the discovery service")
	}
	return res.Data
}

// toInt reads a JSON-ish number.
func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}
