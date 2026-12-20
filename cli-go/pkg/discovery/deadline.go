// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNotInTime is a request the discovery service did not answer in the time
// it was given. What was asked may still have been done.
var ErrNotInTime = errors.New("the discovery service did not answer in time")

// Until is this client with every request over by deadline; past it, a request
// is not sent at all. The zero time sets no limit. ⛔ It is a copy: the HTTP
// client may be shared with other requests, so its timeout is never changed.
func (c *Client) Until(deadline time.Time) *Client {
	cp := *c
	cp.deadline = deadline
	return &cp
}

// do sends req, within the client's deadline when it has one.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	if c.deadline.IsZero() {
		return c.HTTPClient.Do(req)
	}
	left := time.Until(c.deadline)
	if left <= 0 {
		return nil, ErrNotInTime
	}
	hc := *c.HTTPClient
	if hc.Timeout == 0 || left < hc.Timeout {
		hc.Timeout = left
	}
	resp, err := hc.Do(req)
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return nil, ErrNotInTime
	}
	return resp, err
}

// StatusError is a discovery service's error answer.
type StatusError struct {
	Status int
	msg    string
}

func (e *StatusError) Error() string { return e.msg }

func statusErrorf(status int, format string, args ...any) error {
	return &StatusError{Status: status, msg: fmt.Sprintf(format, args...)}
}

// Refused reports whether err is the discovery service saying no, which asking
// again would not change. A service that is busy, broken or silent has not
// refused, and neither has one that could not read the site's public key just
// then: it answers that with a 400 too.
func Refused(err error) bool {
	var se *StatusError
	if !errors.As(err, &se) || se.Status < 400 || se.Status >= 500 {
		return false
	}
	return se.Status != http.StatusRequestTimeout && se.Status != http.StatusTooManyRequests &&
		!strings.Contains(se.msg, "Failed to fetch public key")
}

// Unanswered reports whether err is a request the discovery service did not
// answer, or answered by being busy or broken, rather than one whose answer was
// no or could not be used.
func Unanswered(err error) bool {
	var ue *url.Error
	if errors.Is(err, ErrNotInTime) || errors.Is(err, ErrRateLimited) || errors.As(err, &ue) {
		return true
	}
	return StatusOf(err) != 0 && !Refused(err)
}

// NotListed reports whether err is the service's answer to an unpublish of
// something it does not list: it never had it, or has taken it down already.
func NotListed(err error) bool {
	s := StatusOf(err)
	return s == http.StatusNotFound || s == http.StatusConflict
}

// StatusOf is the status of the discovery service's error answer, 0 when err
// is not one.
func StatusOf(err error) int {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Status
	}
	return 0
}

// Lists reports whether the discovery service has version at contentURL and
// shows it. ⚠️ CheckContent alone answers for content that was unpublished too,
// so the site's newest registrations are read as well. One it has but that is
// not among those reads as no: registering it again is harmless.
func (c *Client) Lists(contentType, contentURL, version string) (bool, error) {
	got, err := c.CheckContent(contentType, contentURL)
	if err != nil || !got.Exists || got.Version != version {
		return false, err
	}
	plain := *c
	plain.DSKeyCache = nil // trusted as far as the check above, which is not signed either
	newest, err := plain.QueryContent(contentType, map[string]string{"actor": ExtractDomainFromURL(contentURL), "limit": "100"})
	if err != nil {
		return false, err
	}
	for _, r := range newest.Records {
		if r.URL == contentURL {
			return r.Version == version, nil
		}
	}
	return false, nil
}
