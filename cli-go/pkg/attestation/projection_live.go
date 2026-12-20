// SPDX-License-Identifier: AGPL-3.0-only

package attestation

import (
	"sort"

	sitepkg "github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// did.json names the site's display websites as alsoKnownAs; the records that
// say which they are are this package's.
func init() { sitepkg.DisplayAliases = LiveDisplayOrigins }

// HasLiveProjection reports whether the site has authorised a display
// website: a projection record of its own, not withdrawn. While it has, its
// post pages live on that website (plan S33): the renderer writes none here,
// and polis.pub redirects a request for one there.
func HasLiveProjection(site storage.Site) bool {
	return LiveProjectionOrigin(site) != ""
}

// LiveProjectionOrigin is the display website the site's post pages live on:
// the origin of its newest projection record that is not withdrawn, "" when
// it has none. A record is issued only after the website confirmed it, so
// none live means none confirmed. It is projection.List's first origin, the
// one polis.pub redirects a post page to, and the one the site's feed links
// each post at.
func LiveProjectionOrigin(site storage.Site) string {
	recs, err := List(site)
	if err != nil {
		return ""
	}
	for i := len(recs) - 1; i >= 0; i-- {
		if r := recs[i]; r.Predicate == PredicateProjection && r.WithdrawnBy == "" {
			return r.Subject.ID
		}
	}
	return ""
}

// LiveDisplayOrigins are the display websites the site has authorised: the
// origins its live projection records name, each once, sorted. Every one was
// confirmed by the website before the site signed (the projection package
// checks, then issues).
func LiveDisplayOrigins(site storage.Site) []string {
	recs, err := List(site)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, r := range recs {
		if r.Predicate == PredicateProjection && r.WithdrawnBy == "" && IsDisplayOrigin(r.Subject.ID) && !seen[r.Subject.ID] {
			seen[r.Subject.ID] = true
			out = append(out, r.Subject.ID)
		}
	}
	sort.Strings(out)
	return out
}
