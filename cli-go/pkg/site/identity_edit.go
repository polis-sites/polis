// SPDX-License-Identifier: AGPL-3.0-only

package site

import (
	"fmt"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"regexp"
	"strings"
)

// Routine identity edits.
//
// ⭐ These exist so that setting a display name is a command, not file surgery.
// The two actor sites' names were set by hand on a production volume; that it
// needed `jq` and a truncate-in-place to keep ownership is the reason. Both go
// through LoadWellKnown → SaveWellKnown, the one lossless writer, and are shared
// by `polis site set` and the web app's settings handlers.

// MaxAuthorNameLen is the longest display name accepted, in bytes.
const MaxAuthorNameLen = 50

var avatarHexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// AvatarPatterns are the pattern names an avatar may carry.
var AvatarPatterns = map[string]bool{
	"none": true, "rings": true, "cross": true, "grid": true,
	"dots": true, "stripes": true, "diamond": true, "halves": true,
}

// ValidateAuthorName trims name and checks it, returning the value to store.
func ValidateAuthorName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if len(name) > MaxAuthorNameLen {
		return "", fmt.Errorf("display name must be %d characters or less", MaxAuthorNameLen)
	}
	return name, nil
}

// SetAuthorName sets author_name in .well-known/polis, keeping every other
// member exactly as it was.
//
// It changes .well-known/polis, which Judge snapshots: author_name is a
// cosmetic member, so Judge accepts the change on the sweep that sees it and
// records it, with no alert.
func SetAuthorName(site storage.Site, name string) (string, error) {
	name, err := ValidateAuthorName(name)
	if err != nil {
		return "", err
	}
	wk, err := LoadWellKnown(site)
	if err != nil {
		return "", fmt.Errorf("load .well-known/polis: %w", err)
	}
	wk.AuthorName = name
	if err := SaveWellKnown(site, wk); err != nil {
		return "", err
	}
	return name, nil
}

// DefaultLanguage is the language of a site that states none: English, which
// every page said before a site could state one.
const DefaultLanguage = "en"

// languageTag is a well-formed BCP 47 tag in its common shape: a 2-3 letter
// primary language (or 4-8 letters, which the registry reserves), then subtags
// of 1-8 letters or digits ("en", "pt-BR", "zh-Hant-TW", "sr-Latn").
var languageTag = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

// MaxLanguageLen is the longest language tag accepted, in bytes.
const MaxLanguageLen = 35

// ValidateLanguage trims tag and checks it is a well-formed BCP 47 tag,
// returning the value to store. An empty tag is valid: it means the site
// states none, and its pages say English.
//
// ⛔ It checks the tag's SHAPE only, not that the language exists: the tag
// goes into an HTML attribute, so the shape is what keeps the page safe, and
// a reader's software is what decides what a subtag means.
func ValidateLanguage(tag string) (string, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "", nil
	}
	if len(tag) > MaxLanguageLen || !languageTag.MatchString(tag) {
		return "", fmt.Errorf("invalid language %q: must be a BCP 47 tag such as en, fr or pt-BR", tag)
	}
	return tag, nil
}

// PageLanguage is the language a page of this site is in: the site's stated
// language when it is well formed, else DefaultLanguage. Never the bytes as
// written, so a hand-edited document cannot put markup into a page.
func PageLanguage(stated string) string {
	if tag, err := ValidateLanguage(stated); err == nil && tag != "" {
		return tag
	}
	return DefaultLanguage
}

// SetLanguage sets language in .well-known/polis (an empty tag removes it, so
// the site is English again), keeping every other member exactly as it was.
// A cosmetic member: Judge accepts the change on the sweep that sees it.
func SetLanguage(site storage.Site, tag string) (string, error) {
	tag, err := ValidateLanguage(tag)
	if err != nil {
		return "", err
	}
	wk, err := LoadWellKnown(site)
	if err != nil {
		return "", fmt.Errorf("load .well-known/polis: %w", err)
	}
	wk.Language = tag
	if err := SaveWellKnown(site, wk); err != nil {
		return "", err
	}
	return tag, nil
}

// ValidateAvatar checks an avatar config. A nil config is valid: it means "no
// custom avatar".
func ValidateAvatar(a *AvatarConfig) error {
	if a == nil {
		return nil
	}
	for _, c := range []string{a.BG, a.FG} {
		if !avatarHexColor.MatchString(c) {
			return fmt.Errorf("invalid color %q: must be #RRGGBB hex", c)
		}
	}
	for _, c := range []string{a.Border, a.PatternColor} {
		if c != "" && !avatarHexColor.MatchString(c) {
			return fmt.Errorf("invalid color %q: must be #RRGGBB hex", c)
		}
	}
	if a.BorderW < 0 || a.BorderW > 3 {
		return fmt.Errorf("invalid border width %d: must be 0-3", a.BorderW)
	}
	if a.Pattern != "" && !AvatarPatterns[a.Pattern] {
		return fmt.Errorf("invalid pattern %q", a.Pattern)
	}
	return nil
}

// SetAvatar replaces the avatar block in .well-known/polis (nil removes it),
// keeping every other member, and regenerates favicon.svg from it.
//
// The favicon is a projection: a failure there is returned as a warning, not
// an error, because the identity document is already written.
func SetAvatar(site storage.Site, a *AvatarConfig) (faviconErr error, err error) {
	if err := ValidateAvatar(a); err != nil {
		return nil, err
	}
	wk, err := LoadWellKnown(site)
	if err != nil {
		return nil, fmt.Errorf("load .well-known/polis: %w", err)
	}
	wk.Avatar = a
	if err := SaveWellKnown(site, wk); err != nil {
		return nil, err
	}
	return WriteFavicon(site), nil
}
