// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"os"
	"strings"
)

// DefaultURL is the discovery service a site uses when it names none. It is
// defined here and nowhere else: every command, the webapp and the hosted
// service read this constant, and TestTheDefaultDiscoveryServiceIsDefinedOnce
// fails on a second copy of the literal outside tests.
const DefaultURL = "https://ds.polis.pub"

// NoneValue is the setting that switches the discovery service off:
// DISCOVERY_SERVICE_URL=none, in the process environment or a site's .env.
// Matched case-insensitively and with surrounding space ignored.
const NoneValue = "none"

// EnvVar is the setting that names the discovery service.
const EnvVar = "DISCOVERY_SERVICE_URL"

// IsNone reports whether a raw DISCOVERY_SERVICE_URL value switches the
// discovery service off.
func IsNone(raw string) bool {
	return strings.EqualFold(strings.TrimSpace(raw), NoneValue)
}

// ResolveURL turns a raw DISCOVERY_SERVICE_URL value into the URL to use:
// unset or blank is DefaultURL (so a site that sets nothing behaves as it
// always has), "none" is "" (no discovery service; every caller treats an
// empty URL as "skip the DS step"), and anything else is used as given.
func ResolveURL(raw string) string {
	v := strings.TrimSpace(raw)
	switch {
	case v == "":
		return DefaultURL
	case IsNone(v):
		return ""
	default:
		return v
	}
}

// URLFromEnv is ResolveURL over the process environment's
// DISCOVERY_SERVICE_URL (which a command has already filled from the site's
// .env, without overriding the process environment).
func URLFromEnv() string {
	return ResolveURL(os.Getenv(EnvVar))
}

// SkippedNotice is the one line a command prints when it skips a
// discovery-service step because the DS is switched off. what names the step
// ("registration", "the follow notice", …).
func SkippedNotice(what string) string {
	return "[i] Discovery service is off (" + EnvVar + "=" + NoneValue + "): skipped " + what
}
