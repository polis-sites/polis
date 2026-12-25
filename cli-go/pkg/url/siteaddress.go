// SPDX-License-Identifier: AGPL-3.0-only

package url

import (
	"fmt"
	neturl "net/url"
	"strings"
)

// SiteRoot parses a site's address and returns it as scheme://host. A polis
// site lives at the root of its domain, so an address with a path, a query, a
// fragment or credentials is refused.
func SiteRoot(addr string) (string, error) {
	u, err := neturl.Parse(strings.TrimSpace(addr))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("the address %q is not an http(s) URL with a host", addr)
	}
	if u.User != nil {
		// ⛔ Never repeat an address that may hold a password.
		return "", fmt.Errorf("the address must be a site root, with no path, query or credentials: use %s://%s", u.Scheme, u.Host)
	}
	if strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", fmt.Errorf("the address %q must be a site root, with no path, query or credentials: "+
			"a polis site lives at the root of its domain, such as %s://%s, or of a subdomain", addr, u.Scheme, u.Host)
	}
	return u.Scheme + "://" + u.Host, nil
}

// CheckSiteAddress reports whether a new site may have this base address: a
// site root, written as one (a trailing slash is allowed). Addresses are made
// by joining a path to it, so one written another way would give the same post
// two addresses.
func CheckSiteAddress(addr string) error {
	root, err := SiteRoot(addr)
	if err != nil {
		return err
	}
	if strings.TrimRight(addr, "/") != root {
		return fmt.Errorf("write the address %q as %s", addr, root)
	}
	return nil
}
