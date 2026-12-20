// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// ShareCardKey is where a v5 site's link preview image lives: the site root,
// served by exact name (publicfile.RootFiles), so naming it serves no other
// PNG. Every v5 page names it in og:image and twitter:image.
const ShareCardKey = "og.png"

// shareCardPNG is the preview image (1200×630) every v5 site carries. It
// names no site and no host, so one image serves every site wherever it
// runs; the preview's title and description, from the page, say whose it is.
//
// ⭐ IT IS A PNG BECAUSE MOST PLATFORMS RENDER NO SVG PREVIEW. The site's
// favicon.svg used to be the image, and most link previews showed nothing.
// A PNG is also not script-capable (publicfile.ScriptCapableExtensions), so a
// tenant carrying it changes nothing about what may run on a polis.pub origin.
//
// ⛔ GENERATED FROM share-card.html: edit that, never this file. Regenerate
// (chromium, plus network for the webfont):
//
//	cd cli-go/pkg/render
//	chromium --headless --disable-gpu --hide-scrollbars \
//	  --force-device-scale-factor=1 --window-size=1200,630 \
//	  --virtual-time-budget=8000 \
//	  --screenshot=/tmp/card.png "file://$PWD/share-card.html"
//	convert /tmp/card.png -strip -colors 256 PNG8:share-card.png
//
// The palette step takes it from about 150 KB to under 50 KB; every preview
// fetches it. ⚠️ A snap-packaged chromium cannot read or write outside $HOME:
// copy the HTML there and point --screenshot there.
//
// ⚠️ Changing the image changes every v5 page's render inputs only through
// V5ShapeVersion: bump it so Medic re-renders the fleet and each site's copy
// is rewritten.
//
//go:embed share-card.png
var shareCardPNG []byte

// ShareCardPNG returns the preview image's bytes.
func ShareCardPNG() []byte { return shareCardPNG }

// writeShareCard puts the preview image at the site root when it is absent or
// differs. It is polis's own derived file, rewritten like v5.js: a render
// regenerates it, so the write is Rebuildable.
func writeShareCard(site storage.Site) error {
	ctx := context.Background()
	if cur, err := site.Store().Get(ctx, ShareCardKey); err == nil && bytes.Equal(cur, shareCardPNG) {
		return nil
	}
	if err := site.Store().Put(ctx, ShareCardKey, shareCardPNG, storage.Rebuildable()); err != nil {
		return fmt.Errorf("write %s: %w", ShareCardKey, err)
	}
	return nil
}
