// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"errors"
	"net/http"
	"testing"
)

func TestResolveURLKeepsTheDefaultAndHonoursNone(t *testing.T) {
	for raw, want := range map[string]string{
		"":                        DefaultURL, // set nothing: as it always was
		"   ":                     DefaultURL,
		"none":                    "",
		"NONE":                    "",
		" None ":                  "",
		"https://ds.example.com":  "https://ds.example.com",
		" https://ds.example.com": "https://ds.example.com",
	} {
		if got := ResolveURL(raw); got != want {
			t.Errorf("ResolveURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

type countingTransport struct{ n int }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.n++
	return nil, errors.New("must not be called")
}

// A client that names no discovery service sends nothing, whatever it is asked.
func TestAClientWithNoDiscoveryServiceSendsNothing(t *testing.T) {
	ct := &countingTransport{}
	c := NewClientWithHTTP(ResolveURL(NoneValue), &http.Client{Transport: ct})
	if _, err := c.CheckSiteRegistration("alice.example"); !errors.Is(err, ErrNoDiscoveryService) {
		t.Errorf("CheckSiteRegistration: %v, want ErrNoDiscoveryService", err)
	}
	if _, err := c.QueryRelationships("pub.polis.comment.blessing", map[string]string{"status": "pending"}); !errors.Is(err, ErrNoDiscoveryService) {
		t.Errorf("QueryRelationships: %v, want ErrNoDiscoveryService", err)
	}
	if err := c.StreamPublish("pub.polis.follow.announced", "alice.example", map[string]interface{}{}, "sig"); !errors.Is(err, ErrNoDiscoveryService) {
		t.Errorf("StreamPublish: %v, want ErrNoDiscoveryService", err)
	}
	if ct.n != 0 {
		t.Errorf("the transport was used %d time(s), want 0", ct.n)
	}
}
