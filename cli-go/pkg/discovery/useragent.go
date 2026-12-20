// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
)

// The User-Agent every Go request to a discovery service carries.
//
// ⭐ ONE PLACE. The DS logs each request's user agent, so a row says which
// program sent it: `polis-cli-go/0.73.0`, `polis-hosted/0.73.0 (clerk)`.
// Before this, every Go caller but two sent Go's default `Go-http-client/1.1`
// and their rows could not be told apart. Each binary names itself once, at
// start (SetProduct), and every request to a DS gets its header here: the
// Client (doWithTiming), the DS key fetches, and the packages that reach a DS
// without a Client (NewRequest). A caller inside a binary (an actor) adds its
// role with Client.Caller or DSKeys.WithCaller.
//
// ⛔ A new request to a DS goes through NewRequest or a Client, never a bare
// http.NewRequest: the census test in this package fails on one.

var (
	uaMu      sync.RWMutex
	uaProduct = "polis-go"
	uaVersion = "dev"
)

// SetProduct names the running program and its version (`polis-hosted`,
// `0.73.0`) for every DS request it makes. Each binary's main calls it once,
// before any request; an empty argument keeps the current value.
func SetProduct(product, version string) {
	uaMu.Lock()
	defer uaMu.Unlock()
	if p := strings.TrimSpace(product); p != "" {
		uaProduct = p
	}
	if v := strings.TrimSpace(version); v != "" {
		uaVersion = v
	}
}

// UserAgent is the User-Agent for a DS request made by role inside this
// program: `product/version`, or `product/version (role)` when role is set.
func UserAgent(role string) string {
	uaMu.RLock()
	ua := uaProduct + "/" + uaVersion
	uaMu.RUnlock()
	if r := strings.TrimSpace(role); r != "" {
		ua += " (" + r + ")"
	}
	return ua
}

// SetUserAgent gives req the User-Agent for role.
func SetUserAgent(req *http.Request, role string) {
	req.Header.Set("User-Agent", UserAgent(role))
}

// NewRequest builds a request to a discovery service, carrying this program's
// User-Agent. It is http.NewRequestWithContext for any caller that reaches a
// DS without a Client.
func NewRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	return NewRequestAs(ctx, "", method, url, body)
}

// NewRequestAs is NewRequest for a named role inside this program.
func NewRequestAs(ctx context.Context, role, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body) //nolint:gosec // G704: the caller's discovery service, which the caller names
	if err != nil {
		return nil, err
	}
	SetUserAgent(req, role)
	return req, nil
}

// As names the role inside this program (`clerk`) whose requests these are,
// for their User-Agent, on the client and on its DS key cache. It returns c.
func (c *Client) As(role string) *Client {
	c.Caller = role
	if c.DSKeyCache != nil {
		c.DSKeyCache.As(role)
	}
	return c
}
