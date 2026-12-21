// SPDX-License-Identifier: AGPL-3.0-only

package ops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/render"
	"github.com/polis-sites/polis/cli-go/pkg/resolve"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// themeRenderer records whole-site renders.
type themeRenderer struct {
	full int
	err  error
}

func (f *themeRenderer) PublishStream(string) error { return nil }
func (f *themeRenderer) RenderV5Change(string) (*render.RenderStats, bool, error) {
	return nil, false, nil
}
func (f *themeRenderer) RenderAll(bool) (*render.RenderStats, error) {
	f.full++
	return &render.RenderStats{}, f.err
}

type themeEvent struct {
	action string
	fields map[string]any
}

func themeSite(t *testing.T) (ThemeSite, string, *themeRenderer, *[]themeEvent) {
	t.Helper()
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://maya.example"}); err != nil {
		t.Fatal(err)
	}
	r := &themeRenderer{}
	var events []themeEvent
	return ThemeSite{
		Site:        storage.At(dir),
		NewRenderer: func() (SiteRenderer, error) { return r, nil },
		Emit:        func(a string, f map[string]any) { events = append(events, themeEvent{a, f}) },
	}, dir, r, &events
}

func registryOf(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ".polis", "bundles", "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// otherTheme is a selectable theme the site is not on.
func otherTheme(t *testing.T, c ThemeSite) string {
	t.Helper()
	active, _ := bundle.GetActiveThemeName(c.Site)
	choices, err := SelectableThemes(c.Site, "", false)
	if err != nil || len(choices) < 2 {
		t.Fatalf("selectable themes = %v, %v; want at least two", choices, err)
	}
	for _, n := range choices {
		if n != strings.TrimPrefix(active, "pub.polis.themes.") {
			return n
		}
	}
	t.Fatal("no other theme")
	return ""
}

// ⭐ A switch sets the registry, writes the stylesheet, renders the whole site
// and logs the write under its operation, whoever asks for it.
func TestSetThemeSwitchesRendersAndLogs(t *testing.T) {
	c, dir, r, events := themeSite(t)
	name := otherTheme(t, c)
	ctx := WithRequestMeta(context.Background(), &RequestMeta{RequestID: "req-1", Surface: SurfaceCLI})

	got, err := SetTheme(ctx, c, name)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != name || !got.Rendered {
		t.Errorf("answer = %+v, want %s rendered", got, name)
	}
	if !strings.Contains(registryOf(t, dir), `"pub.polis.themes.`+name+`"`) {
		t.Errorf("registry does not name %s: %s", name, registryOf(t, dir))
	}
	if _, err := os.Stat(filepath.Join(dir, "styles.css")); err != nil {
		t.Errorf("styles.css not written: %v", err)
	}
	if r.full != 1 {
		t.Errorf("whole-site renders = %d, want 1", r.full)
	}
	if len(*events) == 0 || (*events)[0].action != "pub.polis.site.theme_switch" {
		t.Fatalf("events = %v, want pub.polis.site.theme_switch first", *events)
	}
	f := (*events)[0].fields
	if f["theme"] != name || f["op"] != "pub.polis.site.set_theme" || f["surface"] != SurfaceCLI || f["request_id"] != "req-1" {
		t.Errorf("event fields = %v", f)
	}
}

// ⛔ A reserved theme, an unknown one and one the shape cannot draw are refused
// before anything changes, and the refusal names the themes that may be chosen.
func TestSetThemeRefusesAndNamesTheChoices(t *testing.T) {
	c, dir, r, events := themeSite(t)

	if err := bundle.SetActiveShapeName(c.Site, "v4"); err != nil {
		t.Fatal(err)
	}
	v4Choices, _ := SelectableThemes(c.Site, "", false)
	before := registryOf(t, dir)
	for _, tc := range []struct{ name, says string }{
		{"sols", "reserved"},
		{"pub.polis.themes.stardust", "reserved"},
		{"nonexistent", "Unknown theme"},
		{"daryl", "not offered for this site's shape"}, // v5-only, on a v4 site
		{"", "theme is required"},
	} {
		_, err := SetTheme(context.Background(), c, tc.name)
		if !errors.Is(err, ErrThemeRefused) || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%q: err = %v, want a refusal saying %q", tc.name, err, tc.says)
			continue
		}
		if tc.name != "" && (len(v4Choices) == 0 || !strings.Contains(err.Error(), "choose one of: "+strings.Join(v4Choices, ", "))) {
			t.Errorf("%q: refusal %q does not name the choices %v", tc.name, err, v4Choices)
		}
	}
	for _, n := range v4Choices {
		if n == "sols" || n == "stardust" || n == "daryl" {
			t.Errorf("choices %v include %s", v4Choices, n)
		}
	}

	if after := registryOf(t, dir); after != before {
		t.Errorf("a refused switch changed the registry:\n%s\n→\n%s", before, after)
	}
	if r.full != 0 || len(*events) != 0 {
		t.Errorf("a refused switch rendered (%d) or logged (%v)", r.full, *events)
	}
}

// A failed render never undoes the switch: the next render uses the theme.
func TestSetThemeKeepsTheSwitchWhenTheRenderFails(t *testing.T) {
	c, dir, r, _ := themeSite(t)
	r.err = errors.New("boom")
	var warned string
	c.Warn = func(f string, a ...any) { warned = f }
	name := otherTheme(t, c)
	got, err := SetTheme(context.Background(), c, name)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rendered || warned == "" {
		t.Errorf("rendered = %v, warned = %q; want an unrendered switch, reported", got.Rendered, warned)
	}
	if !strings.Contains(registryOf(t, dir), `"pub.polis.themes.`+name+`"`) {
		t.Error("the switch was undone by a failed render")
	}
}

// ⭐ A v5 theme defined by its tokens alone (daryl) is offered on a v5 site
// and the switch accepts it: what theme.list offers, the switch takes.
func TestSetThemeAcceptsAV5ThemeDefinedByItsTokensAlone(t *testing.T) {
	c, dir, _, _ := themeSite(t)
	if shape, _ := bundle.GetActiveShapeName(c.Site); shape != "v5" {
		t.Fatalf("a new site is on %s, want v5", shape)
	}
	choices, _ := SelectableThemes(c.Site, "", false)
	if !strings.Contains(strings.Join(choices, ","), "daryl") {
		t.Fatalf("choices %v do not offer daryl on a v5 site", choices)
	}
	if _, err := SetTheme(context.Background(), c, "daryl"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(registryOf(t, dir), `"pub.polis.themes.daryl"`) {
		t.Error("registry does not name daryl")
	}
	if _, err := os.Stat(filepath.Join(dir, "styles.css")); err != nil {
		t.Errorf("styles.css not written: %v", err)
	}
}

// ownTheme installs a theme of the site's own: a v5.json alone, beside the
// themes polis ships.
func ownTheme(t *testing.T, dir, name, tokens string) {
	t.Helper()
	d := filepath.Join(dir, ".polis", "bundles", "pub.polis.core", "themes", name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "v5.json"), []byte(tokens), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ⭐ A theme of the site's own is chosen on a v5 site where the host has no
// operator, and refused where it has one, on another shape, or when its
// definition fails the token contract.
func TestAnOwnThemeIsChosenOnlyWhereTheHostAllowsIt(t *testing.T) {
	c, dir, _, _ := themeSite(t)
	if shape, _ := bundle.GetActiveShapeName(c.Site); shape != "v5" {
		t.Fatalf("a new site is on %q, want v5", shape)
	}
	ownTheme(t, dir, "mine", `{"tokens":{"site":"#2a6f5a"}}`)
	ownTheme(t, dir, "faint", `{"tokens":{"site":"#f4f1ea","bg":"#f5f2eb"}}`)

	// An operator's tenant (OwnThemes false): refused, and not offered.
	if _, err := SetTheme(context.Background(), c, "mine"); !errors.Is(err, ErrThemeRefused) {
		t.Fatalf("with an operator: err = %v, want refused", err)
	}
	if choices, _ := SelectableThemes(c.Site, "", false); strings.Contains(strings.Join(choices, ","), "mine") {
		t.Errorf("with an operator, mine is offered: %v", choices)
	}

	c.OwnThemes = true
	choices, _ := SelectableThemes(c.Site, "", true)
	if !strings.Contains(","+strings.Join(choices, ",")+",", ",mine,") {
		t.Errorf("mine is not offered: %v", choices)
	}
	if strings.Contains(strings.Join(choices, ","), "faint") {
		t.Errorf("a theme failing the token contract is offered: %v", choices)
	}
	if _, err := SetTheme(context.Background(), c, "faint"); !errors.Is(err, ErrThemeRefused) {
		t.Errorf("faint: err = %v, want refused", err)
	}
	out, err := SetTheme(context.Background(), c, "mine")
	if err != nil || out.Theme != "mine" {
		t.Fatalf("mine: %+v, %v", out, err)
	}
	if !strings.Contains(registryOf(t, dir), "pub.polis.themes.mine") {
		t.Errorf("the registry does not name mine: %s", registryOf(t, dir))
	}

	// On another shape, a v5.json alone draws nothing: refused.
	if err := bundle.SetActiveShapeName(c.Site, "v4"); err != nil {
		t.Fatal(err)
	}
	if _, err := SetTheme(context.Background(), c, "mine"); !errors.Is(err, ErrThemeRefused) {
		t.Errorf("on v4: err = %v, want refused", err)
	}
}

// ⭐ The theme list an agent reads before set_theme names the site's own
// themes, marked own, exactly where the switch accepts them.
func TestTheThemeListNamesOwnThemesWhereTheHostAllowsThem(t *testing.T) {
	c, dir, _, _ := themeSite(t)
	ownTheme(t, dir, "mine", `{"tokens":{"site":"#2a6f5a"}}`)
	env := HandlerEnv{Bundle: bundle.DefaultCoreBundle(), Resolver: resolve.New(c.Site, nil)}
	for _, allow := range []bool{false, true} {
		env.OwnThemes = allow
		result, err := (&BuiltinCoreHandler{}).listThemes(env)
		if err != nil {
			t.Fatal(err)
		}
		var own map[string]any
		for _, th := range result.Data["themes"].([]map[string]any) {
			if th["name"] == "mine" {
				own = th
			}
		}
		if allow != (own != nil) {
			t.Errorf("own themes allowed=%v: mine listed = %v", allow, own != nil)
		}
		if own != nil && own["own"] != true {
			t.Errorf("mine is not marked own: %v", own)
		}
	}
}
