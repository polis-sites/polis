// SPDX-License-Identifier: AGPL-3.0-only

package owner

import (
	"crypto/subtle"
	"net/http"
	"strconv"

	"github.com/polis-sites/polis/cli-go/pkg/mode"
)

// The loopback provider: the owner of a laptop's `polis serve`.
//
// ⭐ TWO FACTS, AND BOTH ARE NEEDED. The listener is bound to loopback (so only
// this machine can reach it), AND the request presents the per-launch secret
// (so only someone who could read the owner's files, or was handed the link
// `polis serve` printed, is the owner). Loopback alone was the old rule, and it
// let any local process, any other account on a shared machine, a dev container
// or a forwarded port act as the owner with a bare curl.
//
// ⚠️ THE LISTENER FACT IS STILL TAKEN FROM THE LISTENER. See the comment on
// Instance.Loopback: a request header, RemoteAddr or X-Forwarded-For can each
// be forged, and deriving loopback from any of them would convert this provider
// into a universal bypass. It is set once, from the address the process bound
// to, and never recomputed.
//
// ⛔ What it does not defend against: a program running as the owner's own
// account. It can read the secret file, and it can read the site's private key,
// which is worth more than any session. That is out of scope by construction.

// LaunchSecretHeader carries the per-launch secret for a script (the browser
// carries it in the launch cookie). A browser page cannot set it on another
// site's request without a preflight this server never grants.
const LaunchSecretHeader = "X-Polis-Launch-Secret" //nolint:gosec // G101: a header name, not a credential

// LaunchCookieName is the launch cookie's name for a server on port. ⭐ The
// port is in the name because a browser sends localhost's cookies to every
// port: two sites served side by side would otherwise sign each other out.
func LaunchCookieName(port int) string {
	return "polis-launch-" + strconv.Itoa(port)
}

// LoopbackProvider recognises the owner by the per-launch secret, on a server
// that only this machine can reach.
type LoopbackProvider struct{}

// Name implements Provider.
func (LoopbackProvider) Name() string { return "loopback" }

// Available reports whether loopback trust holds here.
//
// ⛔ BOTH CONDITIONS ARE REQUIRED, and the mode check is not redundant.
// Loopback alone would be true of a custodied deployment reached through a
// local proxy, and of a remote instance someone port-forwards to while
// debugging. ⭐ The mode says what this deployment IS; the bind says what is
// currently true of it. Only when both agree is the launch secret the way in.
//
// ⭐ A DEV SERVER (`polis serve --dev`) is the one exception to the mode check:
// it runs as remote-client-signed so its messaging UI is live, but it is still
// a laptop bound to loopback, and Dev is set only from its command line.
// Without this, --dev answered 403 to every private API call.
func (LoopbackProvider) Available(inst Instance) bool {
	return inst.Loopback && (inst.Mode == mode.Local || inst.Mode == "" || inst.Dev)
}

// Enrolled is true wherever the provider is available.
//
// ⭐ There is nothing to set up: the owner does not enrol their own laptop.
// The secret is made at each launch and printed in the link. ⚠️ It is still
// listed in Statuses, so an owner who moves the site to a server can see that
// it stopped applying rather than wondering why they are suddenly asked to log in.
func (p LoopbackProvider) Enrolled(inst Instance) bool { return p.Available(inst) }

// IsOwner accepts a request that presents this launch's secret, in the launch
// cookie or the script header.
//
// ⛔ FAIL CLOSED: an instance with no secret (one constructed anywhere but
// `polis serve`'s listener) has no owner by this provider. ⛔ And do NOT add
// r.RemoteAddr to the decision: it is request-controlled, and the listener
// already answers "can only this machine reach me".
func (LoopbackProvider) IsOwner(inst Instance, r *http.Request) (bool, error) {
	if inst.LaunchSecret == "" || r == nil {
		return false, nil
	}
	if v := r.Header.Get(LaunchSecretHeader); v != "" {
		return SameSecret(v, inst.LaunchSecret), nil
	}
	if inst.LaunchCookie != "" {
		if c, err := r.Cookie(inst.LaunchCookie); err == nil {
			return SameSecret(c.Value, inst.LaunchSecret), nil
		}
	}
	return false, nil
}

// SameSecret compares two secrets in constant time.
func SameSecret(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func init() {
	// ⭐ Compile-time registration. The binary's capabilities are a property of
	// the binary, not of its configuration.
	Register(LoopbackProvider{})
}
