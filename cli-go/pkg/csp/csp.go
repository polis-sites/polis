// SPDX-License-Identifier: AGPL-3.0-only

// Package csp holds the Content-Security-Policy a site's public pages are
// served with.
//
// ⭐ IT LIVES IN cli-go BECAUSE TWO PROGRAMS SEND IT. The instance's own server
// sets it on every page it serves, and provisioning writes it into the routing
// of a deployment whose pages are static files the server never sees. The
// provisioner cannot import the server, so the policy lives here and both read
// it. ⛔ A page must get the same policy whichever of the two served it.
package csp

import "strings"

// Origins says which third parties a site's public pages use. ⭐ The zero
// value is a site that uses none; AllOrigins is what every page was served
// with before a site could choose.
type Origins struct {
	// GoogleFonts: the pages load their fonts from Google Fonts.
	GoogleFonts bool
	// Widget: the pages load polis.pub's comment and follow widget (and its
	// visitor nav), and may be embedded by polis.pub.
	Widget bool
	// PolisNetwork: the pages fetch other polis.pub sites' public surfaces
	// from the reader's browser (the widget, or the following page asking
	// each followed site for its latest post).
	PolisNetwork bool
}

// AllOrigins is every origin TenantContent has always allowed.
var AllOrigins = Origins{GoogleFonts: true, Widget: true, PolisNetwork: true}

// TenantContent returns the CSP header value for tenant-served public
// HTML (rendered posts, comments, root pages). Allows the polis-apex
// widget JS plus Google Fonts (loaded by every shape + theme); blocks
// everything else.
//
// ⛔ Byte for byte what it has always been: a deployment's static routing
// carries this string, and polis.pub sends it.
func TenantContent() string { return TenantContentFor(AllOrigins) }

// TenantContentFor is TenantContent allowing only the origins o names: a
// site that serves its own fonts and leaves the widget out is served a policy
// that admits neither Google nor polis.pub.
func TenantContentFor(o Origins) string {
	script, style, font, connect, ancestors := "'self'", "'self' 'unsafe-inline'", "'self' data:", "'self'", "'self'"
	if o.Widget {
		script += " https://polis.pub"
		// R20-D-S1 (2026-05-18): bound who can iframe tenant content.
		// Without `frame-ancestors`, only `X-Frame-Options` would stop
		// clickjacking — but hosted only sets that header for /_/*
		// (admin SPA), not for tenant public pages. An attacker iframes
		// `victim.polis.pub/posts/x.html` invisibly under their own UI
		// and clicks through to the widget auth controls. Allowing self
		// + polis.pub + any *.polis.pub keeps the widget's legitimate
		// embed pattern working.
		ancestors += " https://polis.pub https://*.polis.pub"
	}
	if o.GoogleFonts {
		// Google Fonts CSS is loaded via <link rel="stylesheet"> in every
		// shape + theme (v3/v4 stream, studio13-nk, etc.); gstatic serves
		// the font files (woff2). 'unsafe-inline' (always) permits inline
		// <style> blocks and style="" attributes that theme rendering
		// relies on.
		style += " https://fonts.googleapis.com"
		font += " https://fonts.gstatic.com"
	}
	if o.Widget || o.PolisNetwork {
		// connect-src must include *.polis.pub so cross-tenant client
		// scripts can fetch sibling tenants' public surfaces. Known
		// consumers: (a) nav.js fetches the visitor's own /api/nav/state to
		// hydrate the cross-visit nav widget; (b) widget.js (the inline
		// comment widget) reads the visitor's following.json to decide its
		// auth-aware mount state; (c) the v5 following page asks each
		// followed site for its latest post. All are public/auth-gated APIs
		// on a polis tenant.
		connect += " https://polis.pub https://*.polis.pub"
	}
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + script,
		"style-src " + style,
		"img-src 'self' data: https:",
		"font-src " + font,
		"connect-src " + connect,
		"frame-src 'none'",
		"frame-ancestors " + ancestors,
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
	}, "; ")
}
