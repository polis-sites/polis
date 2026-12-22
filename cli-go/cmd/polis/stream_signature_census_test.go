// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The discovery service serves an event caused by a registration (a post, comment,
// tag, attestation or site) without a signature: what it holds is the registration
// request's, which does not cover the event and could be sent again. So nothing in
// polis may depend on a stream event having one.
//
// The code that checks one exists (discovery/author_verify.go) and is switched off:
// nothing builds the key cache it needs. Switching it on, or reading an event's
// signature anywhere else, has to deal with the events that have none first.
func TestNothingReadsAStreamEventsSignature(t *testing.T) {
	allowed := map[string]bool{
		"cli-go/pkg/discovery/author_verify.go": true, // the switched-off check
		"cli-go/pkg/discovery/client.go":        true, // decodes the field
	}
	namesEvent := regexp.MustCompile(`\bStreamEvent\b`)
	readsSignature := regexp.MustCompile(`\.Signature\b`)
	buildsCache := regexp.MustCompile(`\bNewAuthorKeyCache\(`)

	root := filepath.Join("..", "..", "..")
	scanned := 0
	for _, tree := range []string{"cli-go", "webapp"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if allowed[rel] {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			event := namesEvent.Match(src)
			if event {
				scanned++
			}
			for i, line := range strings.Split(string(src), "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "//") {
					continue
				}
				if buildsCache.MatchString(line) || (event && readsSignature.MatchString(line)) {
					t.Errorf("%s:%d reads a stream event's signature, and the discovery service serves some events without one: %s",
						rel, i+1, strings.TrimSpace(line))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned == 0 {
		t.Fatal("no file naming StreamEvent was scanned: the test is looking in the wrong place")
	}
}
