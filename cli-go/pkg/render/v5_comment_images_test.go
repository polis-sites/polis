// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"strings"
	"testing"
)

// An image a commenter put in their words would load from wherever they
// chose as each reader opens the post, telling that server who reads it and
// when. On a v5 page it is a link to the image instead, which loads it only
// when the reader asks. The owner's own images are drawn as they wrote them.
func TestACommentersImageIsALinkAndTheOwnersIsAnImage(t *testing.T) {
	dir := withBlessedComment(t, "Look: ![a cat](https://tracker.example/cat.jpg) and [![logo](https://tracker.example/logo.png)](https://bob.example.org/)", func(dir string) {
		writeStreamPost(t, dir, "20260330", "pictures", "Pictures", "My photo: ![the harbour](https://photos.example/harbour.jpg)")
		writeV5Comment(t, dir, "20260328", "with-a-picture", "https://other.example/posts/20260303/charts.md", "As this shows: ![a chart](https://other.example/chart.png)")
	})
	page := readPage(t, dir, "posts/20260315/alpha.html")
	thread := v5ThreadOf(t, page)
	if strings.Contains(thread, "<img") || strings.Contains(page, "tracker.example/cat.jpg\" alt") {
		t.Errorf("a commenter's image is drawn on the page:\n%s", thread)
	}
	for _, want := range []string{
		`<a class="img-link" href="https://tracker.example/cat.jpg" rel="noopener nofollow ugc" target="_blank">image: a cat <span class="img-at">(tracker.example/cat.jpg)</span></a>`,
		// An image that was a link's words: the link stays, its words say what the image was.
		`<a href="https://bob.example.org/" rel="nofollow ugc"><span class="img-link">image: logo <span class="img-at">(tracker.example/logo.png)</span></span></a>`,
	} {
		if !strings.Contains(thread, want) {
			t.Errorf("the thread lacks %s:\n%s", want, thread)
		}
	}
	own := readPage(t, dir, "posts/20260330/pictures.html")
	if !strings.Contains(own, `<img src="https://photos.example/harbour.jpg" alt="the harbour"`) {
		t.Error("the owner's own image is not drawn as an image")
	}
	// The site's own comments are comments too: their images are links.
	mine := readPage(t, dir, "comments/20260328/with-a-picture.html")
	if strings.Contains(mine, "<img") || !strings.Contains(mine, `<a class="img-link" href="https://other.example/chart.png" rel="noopener" target="_blank">`) {
		t.Errorf("the site's own comment draws its image inline")
	}
	if got := v5ImagesAsLinks(`<p><img src="https://x.example/a.png" alt=""/></p>`, false); got != `<p><a class="img-link" href="https://x.example/a.png" rel="noopener nofollow ugc" target="_blank">image: x.example/a.png</a></p>` {
		t.Errorf("an image with no description = %s", got)
	}
}
