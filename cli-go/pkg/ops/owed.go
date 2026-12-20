// SPDX-License-Identifier: AGPL-3.0-only

package ops

import (
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/comment"
	"github.com/polis-sites/polis/cli-go/pkg/connection"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/following"
	"github.com/polis-sites/polis/cli-go/pkg/policy"
	"github.com/polis-sites/polis/cli-go/pkg/publish"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// Announcing is how a host tells the discovery service of a comment, a follow
// or an unpublish: as it does of a post, with each announcement that failed,
// or that the person did not wait for, logged under event with the fields that
// name it. nil when the host has no announcer.
func Announcing(host *publish.Announcer, emit func(string, map[string]any), event string, fields map[string]any) *announce.Announcer {
	if host == nil {
		return nil
	}
	a := &announce.Announcer{Wait: host.Wait, Background: host.Background}
	if emit == nil {
		return a
	}
	a.Report = func(background bool, took time.Duration, err error) {
		f := maps.Clone(fields)
		if f == nil {
			f = map[string]any{}
		}
		f["background"], f["duration_ms"], f["result"] = background, took.Milliseconds(), "ok"
		if err != nil {
			f["result"], f["error"] = "failed", err.Error()
		}
		emit(event, f)
	}
	return a
}

// OwedSite is the site whose owed announcements are sent.
type OwedSite struct {
	Site         storage.Site
	PrivateKey   []byte
	BaseURL      string
	DiscoveryURL string
}

// OwedSent is what SendOwed sent, by kind, and how many are still owed.
type OwedSent struct {
	Comments, Follows, Unpublished, Left int
}

// Fields is what was sent as an event or an answer states it.
func (o OwedSent) Fields() map[string]any {
	return map[string]any{"comments": o.Comments, "follows": o.Follows, "unpublished": o.Unpublished, "owed": o.Left}
}

// SendOwed tells the discovery service of the comments, follows and unpublishes
// it could not be told of when they were made, each as the site stands now. It
// stops at the first the service does not answer (that one goes to the back of
// the list) and, when limit is not zero, once limit has passed. One the service
// refuses is dropped, and said in the error. Posts have their own list
// (publish.RegisterOwedPosts).
//
// ⛔ It originates nothing: every one is an act the owner, or an agent under a
// live grant, has already made. A comment or an unpublish is sent unmarked, as
// any re-registration is. The blessings an agent's follow causes are the
// agent's, so they are sent only while its grant still stands, and marked.
func SendOwed(c OwedSite, limit time.Duration) (out OwedSent, err error) {
	if c.DiscoveryURL == "" || c.BaseURL == "" || len(c.PrivateKey) == 0 || !discovery.IsRegisteredLocally(c.Site, c.DiscoveryURL) {
		return out, nil
	}
	items, err := announce.Owed(c.Site, c.DiscoveryURL)
	if err != nil || len(items) == 0 {
		return out, err
	}
	var deadline time.Time
	if limit > 0 {
		deadline = time.Now().Add(limit)
	}
	var errs []error
	for _, it := range items {
		// Settled since the list was read, or made again: that act's own
		// announcement has it.
		if !announce.IsOwed(c.Site, c.DiscoveryURL, it) {
			continue
		}
		serr := c.send(it, deadline, &out)
		if serr == nil || !announce.Retryable(serr) {
			serr = errors.Join(serr, announce.Settle(c.Site, c.DiscoveryURL, it))
			if serr != nil {
				errs = append(errs, fmt.Errorf("%s %s: %w", it.Kind, it.Of, serr))
			}
			continue
		}
		errs = append(errs, fmt.Errorf("%s %s: %w", it.Kind, it.Of, serr), announce.OweStill(c.Site, c.DiscoveryURL, it))
		break
	}
	rest, _ := announce.Owed(c.Site, c.DiscoveryURL)
	out.Left = len(rest)
	return out, errors.Join(errs...)
}

func (c OwedSite) send(it announce.Item, deadline time.Time, out *OwedSent) error {
	switch it.Kind {
	case announce.Comment:
		sent, err := comment.SendOwed(c.Site, it, c.PrivateKey, c.DiscoveryURL, c.BaseURL, deadline)
		if sent {
			out.Comments++
		}
		return err
	case announce.Unpublish:
		sent, err := sendUnpublish(c.Site, it, c.BaseURL, c.DiscoveryURL, c.PrivateKey, deadline)
		if sent {
			out.Unpublished++
		}
		return err
	case announce.Follow:
		o := following.OwedFollow{
			DS:         discovery.NewAuthenticatedClient(c.DiscoveryURL, discovery.ExtractDomainFromURL(c.BaseURL), c.PrivateKey),
			Config:     &following.FollowConfig{DiscoveryURL: c.DiscoveryURL, BaseURL: c.BaseURL},
			PrivateKey: c.PrivateKey, MayJudge: true,
		}
		// ⛔ An agent's act is carried on only under the grant it was made
		// under, resolved now: withdrawn meanwhile, or not readable, and
		// nothing more is decided in the owner's name.
		if it.Grant != "" {
			live, err := connection.Resolve(c.Site, it.Grant)
			o.MayJudge = err == nil && live.Valid()
			o.Marker = MarkerOf(live)
		}
		o.Policies, _ = policy.LoadPolicies(c.Site)
		sent, err := following.SendOwed(c.Site, it, o, deadline)
		if sent {
			out.Follows++
		}
		return err
	}
	return nil // a kind this build does not know: nothing it can send
}
