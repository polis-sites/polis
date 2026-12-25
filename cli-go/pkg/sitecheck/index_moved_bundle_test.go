// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// polis validate checks the index the core bundle's pointer names, as Patrol
// does (patrol's TestCheckIndexJSONLFollowsAMovedBundle). It used to look only
// at the default path, so a site whose bundle had moved, with a broken line in
// its index and nothing at the default path, was reported not_applicable:
// "the site has published nothing".
func TestValidateChecksTheIndexAMovedBundleNames(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".well-known/polis", `{"public_key":"ssh-ed25519 AAAA","bundles":{"pub.polis.core":{"path":"content/moved/bundle.json"}}}`)
	write("content/moved/bundle.json", `{"name":"pub.polis.core","version":"1.0.0","handler":{"type":"builtin"},"types":{"pub.polis.post":{"dir":"post"}}}`)
	write("content/moved/index.jsonl", "{not json\n")

	c := checkByID(t, RunLocal(dir), "index.consistency")
	if c.Outcome != OutcomeFailed {
		t.Fatalf("index.consistency = %s (%q), want failed: validate did not read the index the bundle pointer names", c.Outcome, c.Detail)
	}
	for _, want := range []string{"content/moved/index.jsonl", "malformed"} {
		if !strings.Contains(c.Detail, want) {
			t.Errorf("detail %q does not mention %q", c.Detail, want)
		}
	}
}

// A moved bundle is not itself a finding: a clean index at the declared path
// passes.
func TestValidatePassesACleanIndexAtAMovedBundlesPath(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".well-known/polis", `{"public_key":"ssh-ed25519 AAAA","bundles":{"pub.polis.core":{"path":"content/moved/bundle.json"}}}`)
	write("content/moved/bundle.json", `{"name":"pub.polis.core","version":"1.0.0","handler":{"type":"builtin"},"types":{"pub.polis.post":{"dir":"post"}}}`)
	write("content/moved/index.jsonl", "")

	c := checkByID(t, RunLocal(dir), "index.consistency")
	if c.Outcome != OutcomePassed {
		t.Fatalf("index.consistency = %s (%q), want passed", c.Outcome, c.Detail)
	}
}

// movedSite is a site whose core bundle has moved and keeps its posts in another
// folder (a bundle's content is always under content/<its name>/), with one indexed post and
// one the index does not mention.
func movedSite(t *testing.T) (dir string, files map[string]string) {
	t.Helper()
	files = map[string]string{
		".well-known/polis":                   `{"public_key":"ssh-ed25519 AAAA","bundles":{"pub.polis.core":{"path":"content/moved/bundle.json"}}}`,
		"content/moved/bundle.json":           `{"name":"pub.polis.core","version":"1.0.0","handler":{"type":"builtin"},"types":{"pub.polis.post":{"dir":"writing"}}}`,
		"content/moved/index.jsonl":           `{"type":"post","path":"content/pub.polis.core/writing/a.md","title":"a","published":"2026-01-01T00:00:00Z"}` + "\n",
		"content/pub.polis.core/writing/a.md": "---\ntitle: a\n---\n\na\n",
		"content/pub.polis.core/writing/b.md": "---\ntitle: b\n---\n\nb\n",
	}
	dir = t.TempDir()
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, files
}

// IndexConsistency (Judge's check) and validate give one answer, and the walk
// for unindexed files looks where the bundle says posts are.
func TestIndexConsistencyFindsAnUnindexedFileInAMovedBundle(t *testing.T) {
	dir, _ := movedSite(t)
	st := IndexConsistency(dir)
	want := "phantom: content/pub.polis.core/writing/b.md"
	if st.OK || !strings.Contains(st.Message, want) || strings.Contains(st.Message, "orphan") {
		t.Errorf("IndexConsistency = %v %q, want only %q", st.OK, st.Message, want)
	}
	if c := checkByID(t, RunLocal(dir), "index.consistency"); c.Outcome != OutcomeFailed || !strings.Contains(c.Detail+strings.Join(c.Findings, " "), want) {
		t.Errorf("validate = %s %q", c.Outcome, c.Detail)
	}
}

func TestRemoteValidateFollowsAMovedBundle(t *testing.T) {
	_, files := movedSite(t)
	rs := &remoteSite{files: map[string]string{}}
	for rel, body := range files {
		rs.files["/"+rel] = body
	}
	ts := rs.serve(t)
	c := checkByID(t, NewRemote().RunSite(ts.URL), "index.consistency")
	if c.Outcome != OutcomePassed || !strings.Contains(c.Detail, "post 1") {
		t.Errorf("index.consistency = %s %q, want the moved index read", c.Outcome, c.Detail)
	}
	if rs.hitCount("/content/pub.polis.core/index.jsonl") != 0 {
		t.Error("the default index was read on a site whose bundle has moved")
	}
}

func TestRemoteIndexKeyFallsBackToTheDefaultPlace(t *testing.T) {
	for in, want := range map[string]string{
		"":                                   "content/pub.polis.core/index.jsonl",
		"bundle.json":                        "content/pub.polis.core/index.jsonl",
		"../../etc/bundle.json":              "content/pub.polis.core/index.jsonl",
		"/content/moved/bundle.json":         "content/moved/index.jsonl",
		"content/pub.polis.core/bundle.json": "content/pub.polis.core/index.jsonl",
	} {
		if got := remoteIndexKey(in); got != want {
			t.Errorf("remoteIndexKey(%q) = %q, want %q", in, got, want)
		}
	}
}
