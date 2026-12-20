// SPDX-License-Identifier: AGPL-3.0-only

package ops

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/license"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// ⭐⭐ STATING, CHANGING OR WITHDRAWING THE SITE'S TERMS HAS ONE IMPLEMENTATION.
//
// /v1/site/license (the owner app's Terms of use) and polis license both call
// SetTerms. The site is rendered again as part of it, because the terms are
// stated on more than the licence's own files: robots.txt, rsl.xml and the
// terms page, and on a v5 site the feed, the home page and about as well. A
// surface left behind states terms the owner has changed.
//
// ⛔ A post's own terms are not touched: they were frozen into its signed
// frontmatter when it was published, a render only reads them, and nothing
// here signs anything but license.json.

// ErrTermsRefused is a change of terms refused before anything changed:
// errors.Is(err, ErrTermsRefused), with the message the caller shows.
var ErrTermsRefused = errors.New("terms refused")

type termsRefused string

func (t termsRefused) Error() string        { return string(t) }
func (t termsRefused) Is(target error) bool { return target == ErrTermsRefused }

// TermsSite is the site whose terms change, and what its host supplies.
type TermsSite struct {
	Site storage.Site
	// BaseURL is the site's address, written into the terms' links.
	BaseURL    string
	PrivateKey []byte
	// NewRenderer builds the site's renderer; nil renders nothing (the answer
	// then says rendered: false). Called after the terms are written.
	NewRenderer func() (SiteRenderer, error)
	// Emit logs the write's event; nil logs nothing.
	Emit func(action string, fields map[string]any)
	// Warn reports what went wrong after the change (a failed render); nil
	// reports nothing.
	Warn func(format string, args ...any)
}

// TermsSet is what a change of terms did.
type TermsSet struct {
	// Terms are the site's terms now; nil when it states none.
	Terms *license.Terms
	// Rendered is true when the site was rendered again, so every page that
	// states the site's terms states these. A failed render never undoes the
	// change.
	Rendered bool
}

// SetTerms states the site's terms under the named profile ("reserved",
// "open"), or withdraws them ("none"), and renders the site again.
//
// ⛔ The choice is always the caller's to pass on from the owner: an empty
// profile is refused, never read as "none". ParseProfileName reads it that way
// for a prompt, where enter must state nothing; here it would let a malformed
// request withdraw signed terms nobody chose to withdraw.
func SetTerms(ctx context.Context, c TermsSite, profileName string) (*TermsSet, error) {
	if strings.TrimSpace(profileName) == "" {
		return nil, termsRefused("Missing 'profile' (want: reserved, open, none)")
	}
	profile, stated, err := license.ParseProfileName(profileName)
	if err != nil {
		return nil, termsRefused(err.Error())
	}

	// The write itself, logged first, so its event precedes what it caused.
	if stated {
		if _, err := site.StateLicense(c.Site, profileName, c.BaseURL, c.PrivateKey); err != nil {
			return nil, fmt.Errorf("state the terms: %w", err)
		}
		c.emit(ctx, "pub.polis.license.stated", map[string]any{"profile": profile})
	} else {
		if err := site.WithdrawLicense(c.Site); err != nil {
			return nil, fmt.Errorf("withdraw the terms: %w", err)
		}
		c.emit(ctx, "pub.polis.license.withdrawn", map[string]any{})
	}

	out := &TermsSet{}
	if out.Terms, err = site.SiteTerms(c.Site); err != nil {
		return nil, fmt.Errorf("read back the terms: %w", err)
	}
	out.Rendered = c.render(ctx)
	return out, nil
}

// render renders the whole site. Every surface that states the site's terms
// is drawn by it, and it leaves the v5 render record in step with the terms,
// so the next publish is incremental again.
func (c TermsSite) render(ctx context.Context) bool {
	if c.NewRenderer == nil {
		return false
	}
	r, err := c.NewRenderer()
	if err != nil {
		c.warn("the terms changed, but the site did not render: %v", err)
		return false
	}
	mode, stats, err := RenderAfterChange(c.Site, r, "")
	if err != nil {
		c.warn("the terms changed, but the site did not render: %v", err)
		// The licence's own files need none of the pages: a render that failed
		// on one must not leave robots.txt stating the old terms.
		if lr, ok := r.(interface{ RenderLicenseSurfaces() error }); ok {
			if err := lr.RenderLicenseSurfaces(); err != nil {
				c.warn("robots.txt, rsl.xml and the terms page were not written: %v", err)
			}
		}
		return false
	}
	fields := map[string]any{"mode": mode}
	if stats != nil {
		fields["posts"] = stats.PostsRendered
		fields["comments"] = stats.CommentsRendered
	}
	c.emit(ctx, "pub.polis.site.render", fields)
	return true
}

func (c TermsSite) emit(ctx context.Context, action string, fields map[string]any) {
	if c.Emit != nil {
		c.Emit(action, EventFields(ctx, "pub.polis.license.set", MarkerOf(GrantFrom(ctx)), fields))
	}
}

func (c TermsSite) warn(format string, args ...any) {
	if c.Warn != nil {
		c.Warn(format, args...)
	}
}
