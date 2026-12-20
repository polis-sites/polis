// SPDX-License-Identifier: AGPL-3.0-only

package serve

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/render"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

var stylesheetLink = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)"`)

// Every stylesheet a new site's terms pages link is served, with what the
// terms table needs in it. A self-hosted site on the v5 shape linked a
// base.css that nothing had written, so the table's words ran together.
func TestATermsPagesStylesheetsAreServed(t *testing.T) {
	root := t.TempDir()
	st := storage.At(root)
	base := "https://" + fixtureHandle + "." + fixtureBaseDomain
	// What polis init makes.
	if _, err := site.Init(st, site.InitOptions{BaseURL: base}); err != nil {
		t.Fatal(err)
	}
	if shape, err := bundle.GetActiveShapeName(st); err != nil || shape != "v5" {
		t.Fatalf("a new site's shape is %q (%v), want v5", shape, err)
	}
	key, err := storage.ReadAtPath(st.Path(".polis/keys/id_ed25519"))
	if err != nil {
		t.Fatal(err)
	}
	if stated, err := site.StateLicense(st, "reserved", base, key); err != nil || !stated {
		t.Fatalf("StateLicense: stated=%v err=%v", stated, err)
	}
	r, err := render.NewPageRenderer(render.PageConfig{Site: st, BaseURL: base, Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}

	srv := shippedHandler(t, root)
	get := func(path string) (int, string) {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	for _, page := range []string{"/license/", "/license/reserved-1.html"} {
		code, html := get(page)
		if code != http.StatusOK {
			t.Fatalf("GET %s = %d", page, code)
		}
		links := stylesheetLink.FindAllStringSubmatch(html, -1)
		if len(links) == 0 {
			t.Fatalf("%s links no stylesheet", page)
		}
		at, _ := url.Parse(page)
		var css strings.Builder
		for _, l := range links {
			ref, err := at.Parse(l[1])
			if err != nil {
				t.Fatal(err)
			}
			code, body := get(ref.Path)
			if code != http.StatusOK {
				t.Errorf("%s links %s, which answers %d", page, ref.Path, code)
			}
			css.WriteString(body)
		}
		if !strings.Contains(css.String(), ".license-table") {
			t.Errorf("%s: no stylesheet it links lays out the terms table", page)
		}
	}
}
