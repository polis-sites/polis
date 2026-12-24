// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"fmt"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"os"
	"path/filepath"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/actor"
	"github.com/polis-sites/polis/cli-go/pkg/attestation"
	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/following"
	"github.com/polis-sites/polis/cli-go/pkg/license"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/tag"
)

// handleSite is `polis site`: routine edits to the site's identity, and the
// escape hatch for a signed file this build refuses to rewrite.
//
// ⭐ Setting a display name used to be file
// surgery on .well-known/polis. These go through the one lossless writer.
func handleSite(args []string) {
	if len(args) == 0 {
		exitErrorCode(codeInvalidRequest, "Usage: polis site set author-name <name> | polis site set language <tag> | polis site set avatar [flags] | polis site set theme <name> | polis site set fonts|widget|following-latest|hosting <value> | polis site rewrite-unsigned <path>")
	}
	switch args[0] {
	case "set":
		handleSiteSet(args[1:])
	case "rewrite-unsigned":
		handleSiteRewriteUnsigned(args[1:])
	default:
		exitErrorCode(codeInvalidRequest, "Unknown site subcommand: %s", args[0])
	}
}

func handleSiteSet(args []string) {
	if len(args) == 0 {
		exitErrorCode(codeInvalidRequest, "Usage: polis site set author-name <name> | polis site set language <tag> | polis site set avatar [flags] | polis site set theme <name> | polis site set fonts|widget|following-latest|hosting <value>")
	}
	dir := getDataDir()
	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory")
	}

	switch args[0] {
	case "author-name":
		value := plainArgs("site set author-name", args[1:], exactly(1), "<name>")[0]
		name, err := site.SetAuthorName(getSite(), value)
		if err != nil {
			exitError("Failed to set author name: %v", err)
		}
		logCLIAction("site.author_name_update", map[string]interface{}{"author_name": name})
		if jsonOutput {
			outputJSON(map[string]interface{}{
				"status":  "success",
				"command": "site set author-name",
				"data":    map[string]interface{}{"author_name": name},
			})
			return
		}
		fmt.Printf("[✓] author_name set to %q in .well-known/polis\n", name)

	case "language":
		value := plainArgs("site set language", args[1:], exactly(1), "<tag>   (a BCP 47 tag such as fr or pt-BR; \"\" for English, the default)")[0]
		lang, err := site.SetLanguage(getSite(), value)
		if err != nil {
			exitError("Failed to set language: %v", err)
		}
		logCLIAction("site.language_update", map[string]interface{}{"language": lang})
		if jsonOutput {
			outputJSON(map[string]interface{}{
				"status":  "success",
				"command": "site set language",
				"data":    map[string]interface{}{"language": lang},
			})
			return
		}
		if lang == "" {
			fmt.Println("[✓] language removed from .well-known/polis: pages say English (en)")
		} else {
			fmt.Printf("[✓] language set to %q in .well-known/polis\n", lang)
		}
		fmt.Println("    Run `polis render` to put it into every page.")

	case "avatar":
		fs := newFlagSet("site set avatar")
		bg := fs.String("bg", "", "Background colour (#RRGGBB)")
		fg := fs.String("fg", "", "Foreground colour (#RRGGBB)")
		border := fs.String("border", "", "Border colour (#RRGGBB)")
		borderW := fs.Int("border-w", -1, "Border width (0-3)")
		pattern := fs.String("pattern", "", "Pattern: none, rings, cross, grid, dots, stripes, diamond, halves")
		patternColor := fs.String("pattern-color", "", "Pattern colour (#RRGGBB)")
		clearAvatar := fs.Bool("clear", false, "Remove the custom avatar")
		parseArgs(fs, args[1:], noArgs, "[--bg C] [--fg C] [--border C] [--border-w N] [--pattern P] [--pattern-color C] | --clear")

		var avatar *site.AvatarConfig
		if !*clearAvatar {
			wk, err := site.LoadWellKnown(getSite())
			if err != nil {
				exitError("Failed to load .well-known/polis: %v", err)
			}
			// Flags override the current avatar field by field; anything not
			// passed — including members this build does not model — is kept.
			avatar = &site.AvatarConfig{}
			if wk.Avatar != nil {
				copied := *wk.Avatar
				avatar = &copied
			}
			if *bg != "" {
				avatar.BG = *bg
			}
			if *fg != "" {
				avatar.FG = *fg
			}
			if *border != "" {
				avatar.Border = *border
			}
			if *borderW >= 0 {
				avatar.BorderW = *borderW
			}
			if *pattern != "" {
				avatar.Pattern = *pattern
			}
			if *patternColor != "" {
				avatar.PatternColor = *patternColor
			}
		}
		faviconErr, err := site.SetAvatar(getSite(), avatar)
		if err != nil {
			exitError("Failed to set avatar: %v", err)
		}
		logCLIAction("site.avatar_update", map[string]interface{}{"has_avatar": avatar != nil})
		if faviconErr != nil {
			fmt.Fprintf(os.Stderr, "[!] favicon.svg was not regenerated: %v\n", faviconErr)
		}
		if jsonOutput {
			outputJSON(map[string]interface{}{
				"status":  "success",
				"command": "site set avatar",
				"data":    map[string]interface{}{"avatar": avatar},
			})
			return
		}
		fmt.Println("[✓] avatar updated in .well-known/polis")

	case "theme":
		value := plainArgs("site set theme", args[1:], exactly(1), "<name>")[0]
		handleSiteSetTheme(dir, value)

	case "fonts", "widget", "following-latest", "hosting":
		value := plainArgs("site set "+args[0], args[1:], exactly(1), "<"+strings.Join(thirdPartyValues(args[0]), "|")+">")[0]
		handleSiteSetThirdParty(dir, args[0], value)

	default:
		exitErrorCode(codeInvalidRequest, "Unknown site setting: %s (expected author-name, language, avatar, theme, fonts, widget, following-latest or hosting)", args[0])
	}
}

func thirdPartyValues(name string) []string {
	for _, s := range bundle.ThirdPartySettings {
		if s.Name == name {
			return s.Values
		}
	}
	return nil
}

// handleSiteSetThirdParty is `polis site set fonts|widget|following-latest
// <value>`: what the site's public pages ask of anyone else (polis.pub's
// widget, the sites it follows), and whether they draw in web fonts at all
// (always the site's own copy) or the reader's own. Also `hosting
// auto|static|server`: where the pages are published. It records the choice in the
// registry and renders the site with it.
func handleSiteSetThirdParty(dir, name, value string) {
	site := storage.At(dir)
	if err := bundle.SetThirdParty(site, name, value); err != nil {
		exitError("Failed to set %s: %v", name, err)
	}
	value = strings.ToLower(strings.TrimSpace(value))
	logCLIAction("site.third_party_update", map[string]interface{}{"setting": name, "value": value})
	if name == "widget" && value == "on" && dsOff() {
		// stderr, so a --json answer on stdout stays one document.
		fmt.Fprintln(os.Stderr, "[i] The widget is on although the discovery service is off ("+discovery.EnvVar+"="+discovery.NoneValue+
			"): comments and follows made through it will not reach you")
	}
	rendered := false
	var renderErr error
	if r, err := newCascadeRenderer(dir); err != nil {
		renderErr = err
	} else if _, err := r.RenderAll(true); err != nil {
		renderErr = err
	} else {
		rendered = true
	}
	if !rendered {
		fmt.Fprintf(os.Stderr, "[!] the site was not rendered (%v); run 'polis render'\n", renderErr)
	}
	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "site set " + name,
			"data":    map[string]interface{}{"setting": name, "value": value, "rendered": rendered},
		})
		return
	}
	fmt.Printf("[✓] %s set to %s\n", name, value)
	if shape, _ := bundle.GetActiveShapeName(site); shape != "" && shape != "v5" {
		fmt.Fprintf(os.Stderr, "[!] this site is on the %s shape, which does not read this setting: only v5 pages do\n", shape)
	}
	if rendered {
		fmt.Println("[✓] site rendered with it")
	}
	if name == "hosting" {
		noteHosting(bundle.ResolveHosting(site, capability.ServedHere(os.Getenv), capability.OperatorBuild()))
	}
}

// noteHosting says where polis drew the site for, when it guessed, and the
// command that corrects it. A choice the owner made is not repeated to them,
// and an operator's build does not guess.
func noteHosting(h bundle.Hosting) {
	if h.Chosen || capability.OperatorBuild() {
		return
	}
	if h.Static {
		fmt.Println("[i] Pages are drawn for a plain file host (GitHub Pages and the like), which is a guess: you haven't said where the site is published.")
		fmt.Println("    If a polis server serves it: polis site set hosting server. If the guess is right: polis site set hosting static.")
		return
	}
	fmt.Println("[i] Pages are drawn for a polis server, because POLIS_MODE says this machine is one.")
	fmt.Println("    If they go to a plain file host instead: polis site set hosting static")
}

// hostingForJSON is the same fact for --json.
func hostingForJSON(h bundle.Hosting) map[string]interface{} {
	drawn, basis := "server", "guess"
	if h.Static {
		drawn = "static"
	}
	if h.Chosen {
		basis = "choice"
	}
	if capability.OperatorBuild() {
		basis = "operator"
	}
	return map[string]interface{}{"drawn_for": drawn, "basis": basis}
}

// handleSiteSetTheme is `polis site set theme <name>`: the action layer's
// theme switch (ops.SetTheme), the one /v1/site/theme runs, in-process. It
// refuses a reserved theme, one the site does not have and one the site's
// shape cannot draw, naming the themes that may be chosen, and renders the
// site with the new theme.
func handleSiteSetTheme(dir, name string) {
	switched, err := ops.SetTheme(cliContext(), ops.ThemeSite{
		Site:         storage.At(dir),
		CLIThemesDir: findCLIThemesDir(),
		NewRenderer:  func() (ops.SiteRenderer, error) { return newCascadeRenderer(dir) },
		Emit:         func(action string, fields map[string]any) { logCLIAction(action, fields) },
		Warn: func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "[!] "+format+"\n", args...)
		},
		// The CLI is the owner's own tool on the owner's own copy.
		OwnThemes: true,
	}, name)
	if err != nil {
		exitError("Failed to set theme: %v", err)
	}
	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "site set theme",
			"data":    map[string]interface{}{"theme": switched.Theme, "rendered": switched.Rendered},
		})
		return
	}
	fmt.Printf("[✓] theme set to %s\n", switched.Theme)
	if switched.Rendered {
		fmt.Println("[✓] site rendered with the new theme")
	} else {
		fmt.Println("[i] run 'polis render' to render the site with it")
	}
}

// handleSiteRewriteUnsigned is the ESCAPE HATCH named by every refusal to
// rewrite a signed file carrying members this build does not understand.
//
// ⛔ It never signs. It rewrites the file from what this build can read,
// without a signature, and says exactly what it dropped. The user asks for it
// by name; nothing else calls it.
func handleSiteRewriteUnsigned(args []string) {
	args = plainArgs("site rewrite-unsigned", args, exactly(1), "<path>")
	dir := getDataDir()
	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory")
	}
	path, err := filepath.Abs(args[0])
	if err != nil {
		exitErrorCode(codeInvalidRequest, "Invalid path: %v", err)
	}
	artifact, rewrite := unsignedRewriterFor(dir, path)
	if rewrite == nil {
		exitErrorCode(codeInvalidRequest, "%s is not one of the signed files this command rewrites (blessed.json, following.json, a tag file, license.json, an attestation record, the actor registry)", args[0])
	}
	dropped, err := rewrite()
	if err != nil {
		exitError("Failed to rewrite %s: %v", artifact, err)
	}
	logCLIAction("site.rewrite_unsigned", map[string]interface{}{"artifact": artifact, "dropped": dropped})
	if jsonOutput {
		outputJSON(map[string]interface{}{
			"status":  "success",
			"command": "site rewrite-unsigned",
			"data":    map[string]interface{}{"artifact": artifact, "path": path, "dropped": append([]string{}, dropped...), "signed": false},
		})
		return
	}
	if len(dropped) == 0 {
		fmt.Printf("[i] %s carries nothing this polis does not understand; left untouched\n", artifact)
		return
	}
	fmt.Println("[!] " + signing.RewrittenUnsignedNote(artifact, dropped))
}

// unsignedRewriterFor resolves a path to the one package that owns it. Paths
// come from the site's own layout, never from the file's contents.
func unsignedRewriterFor(dataDir, path string) (string, func() ([]string, error)) {
	abs := func(p string) string {
		a, _ := filepath.Abs(p)
		return a
	}
	switch {
	case path == abs(filepath.Join(dataDir, metadata.BundleContentDir, "comment", metadata.BlessedCommentsFilename)):
		return metadata.BlessedCommentsFilename, func() ([]string, error) { return metadata.RewriteBlessedUnsigned(storage.At(dataDir)) }
	case path == abs(filepath.Join(dataDir, following.DefaultKey)):
		return "following.json", func() ([]string, error) { return following.RewriteUnsigned(storage.At(dataDir)) }
	case path == abs(filepath.Join(dataDir, filepath.FromSlash(site.LicenseKey(storage.At(dataDir))))):
		return "license.json", func() ([]string, error) {
			return license.RewriteUnsigned(storage.At(dataDir), site.LicenseKey(storage.At(dataDir)))
		}
	case path == abs(actor.RegistryPath(dataDir)):
		return "actor registry", func() ([]string, error) { return actor.RewriteUnsigned(path) }
	case filepath.Dir(path) == abs(filepath.Join(dataDir, filepath.FromSlash(tag.TagDirKey))):
		return "tag file", func() ([]string, error) { return tag.RewriteUnsigned(storage.At(dataDir), filepath.Base(path)) }
	case filepath.Dir(path) == abs(filepath.Join(dataDir, filepath.FromSlash(attestation.DirKey))):
		return "attestation", func() ([]string, error) {
			return attestation.RewriteUnsigned(storage.At(dataDir), strings.TrimSuffix(filepath.Base(path), ".json"))
		}
	}
	return "", nil
}
