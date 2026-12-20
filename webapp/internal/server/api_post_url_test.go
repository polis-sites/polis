// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// ⭐ A publish and a republish answer the post's canonical address as url: its
// signed markdown source, <base URL>/<path>, never empty and never the rendered
// .html page (a projection of it). An app that recorded url to comment on the
// post got "" for every post until this held.
func TestPostCreateAndUpdateAnswerTheMarkdownSourceAsURL(t *testing.T) {
	s, h := queryRoutes(t)
	base := strings.TrimRight(s.GetBaseURL(), "/")
	if base == "" {
		t.Fatal("the configured test site has no base URL")
	}
	tok := mint(t, s, "publish")

	code, made := apiCall(t, h, "POST", "/v1/content/post", tok, `{"markdown":"# Flowers\n\nExtensive quality control"}`)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %v", code, made)
	}
	path, _ := made["path"].(string)
	if want := base + "/" + path; made["url"] != want || !strings.HasSuffix(want, ".md") {
		t.Fatalf("create url = %v, want the markdown source %q", made["url"], want)
	}

	body, _ := json.Marshal(map[string]string{"path": path, "markdown": "# Flowers\n\nMore quality control"})
	code, again := apiCall(t, h, "PUT", "/v1/content/post/x", tok, string(body))
	if code != http.StatusOK {
		t.Fatalf("update = %d %v", code, again)
	}
	if want := base + "/" + path; again["url"] != want {
		t.Fatalf("update url = %v, want the markdown source %q", again["url"], want)
	}

	// A post with its own page address still answers its source as url.
	code, custom := apiCall(t, h, "POST", "/v1/content/post", tok, `{"markdown":"# Boogie\n\nA chorus.","page_path":"/writing/boogie"}`)
	if code != http.StatusCreated {
		t.Fatalf("create with page_path = %d %v", code, custom)
	}
	if want := base + "/content/pub.polis.core/post/writing/boogie.md"; custom["url"] != want {
		t.Errorf("url with a page_path = %v, want %q (the source, not /writing/boogie)", custom["url"], want)
	}
}
