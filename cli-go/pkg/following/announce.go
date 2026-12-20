// SPDX-License-Identifier: AGPL-3.0-only

package following

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/policy"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"github.com/polis-sites/polis/cli-go/pkg/stream"
)

// followAct is a follow or an unfollow, already saved in the signed list, as
// the discovery service is told of it: the author's comments are judged again
// by the site's rules, and the follow (or its end) is announced.
type followAct struct {
	site     storage.Site
	authors  string // the author's domain, as given
	followed bool   // a follow, or an unfollow
	ds       *discovery.Client
	dsURL    string
	key      []byte
	policies []policy.Policy
	marker   discovery.AgentMarker
	config   *stream.DiscoveryConfig // nil: the package's
	item     announce.Item
	listed   bool // item is on the owed list
	earlier  bool // an earlier act on this author may not have reached the service
}

// tally is what judging the comments again came to.
type tally struct {
	found, done, failed int
	changed             []string
}

// announce tells the discovery service of the act, the way the host announces.
// The tally is empty when the answer is pending.
func (a *followAct) announce(how *announce.Announcer) (t tally, outcome string) {
	a.item = announce.NewItem(announce.Follow, strings.ToLower(a.authors), a.marker.Grant)
	a.key = append([]byte(nil), a.key...) // the caller may zero its key
	// Listed before it is sent, so a later act on the same author always knows
	// this one may not have reached the service.
	var err error
	a.earlier, err = announce.Owe(a.site, a.dsURL, a.item)
	a.listed = err == nil
	if err != nil {
		fmt.Fprintf(os.Stderr, "[!] Could not record what the discovery service has yet to be told: %v\n", err)
	}
	var sent tally
	pending, err := how.Run(announce.Act{
		Send: func(deadline time.Time) error {
			return announce.InTurn(a.site, a.dsURL, func() (err error) {
				sent, err = a.send(deadline)
				return err
			})
		},
		Owe: func(err error) error {
			switch {
			case err == nil: // listed above
				return nil
			case announce.Retryable(err):
				return announce.OweStill(a.site, a.dsURL, a.item)
			}
			return announce.Settle(a.site, a.dsURL, a.item)
		},
	})
	if !pending {
		t = sent
	}
	return t, announce.Outcome(pending, err, announce.Registered)
}

func (a *followAct) send(deadline time.Time) (t tally, err error) {
	f, err := LoadSite(a.site)
	if err != nil {
		return t, err
	}
	// Undone while this one waited its turn: the act that undid it tells the
	// service how things stand.
	if follows(f, a.item.Of) != a.followed {
		return t, nil
	}
	// Settled meanwhile by a pass over what is owed: nothing is left to say.
	if a.listed && !announce.IsOwed(a.site, a.dsURL, a.item) {
		return t, nil
	}
	ds := a.ds.Until(deadline)
	t, berr := a.judge(ds, f, time.Time{})
	known := false
	if a.earlier {
		// ⛔ Announcing a follow twice, or the end of one never announced, would
		// leave the service's count of the two wrong.
		known, err = a.known(ds)
		if err != nil && announce.Retryable(err) {
			return t, errors.Join(berr, err)
		}
	}
	if !known {
		if err := a.publish(deadline); err != nil {
			return t, errors.Join(berr, err)
		}
	}
	if berr != nil {
		return t, berr
	}
	return t, announce.Settle(a.site, a.dsURL, a.item)
}

// known reports whether the discovery service already has it as the site does.
func (a *followAct) known(ds *discovery.Client) (bool, error) {
	base := stream.BaseURL
	if a.config != nil {
		base = a.config.BaseURL
	}
	targets, err := ds.FollowedTargets(discovery.ExtractDomainFromURL(base))
	if err != nil {
		return false, err
	}
	has := false
	for _, t := range targets {
		has = has || strings.EqualFold(t, a.authors)
	}
	return has == a.followed, nil
}

// publish emits the stream event.
func (a *followAct) publish(deadline time.Time) error {
	event := "pub.polis.follow.announced"
	if !a.followed {
		event = "pub.polis.follow.removed"
	}
	cfg := stream.DiscoveryConfig{DiscoveryURL: stream.DiscoveryURL, BaseURL: stream.BaseURL, DataDir: stream.DataDir, Site: stream.DefaultSite}
	if a.config != nil {
		cfg = *a.config
	}
	cfg.Deadline = deadline
	return stream.PublishEvent(event, map[string]interface{}{"target_domain": a.authors}, a.key, &cfg)
}

// judge re-evaluates comments against the site's rules now that the follow
// list has changed: after a follow, those waiting or denied that a rule blesses
// are blessed; after an unfollow, those blessed that no rule blesses any more
// are denied. The error is one worth trying again.
//
// made is zero for the act itself. Set, this is a late attempt: it looks only
// at the author's own comments, and only at those nobody has decided on, or
// changed, since the act, so it never overturns a decision made after it.
func (a *followAct) judge(ds *discovery.Client, f *FollowingFile, made time.Time) (t tally, err error) {
	domains := make(map[string]bool)
	for _, entry := range f.Following {
		if d := discovery.ExtractDomainFromURL(entry.URL); d != "" {
			domains[d] = true
		}
	}
	statuses, action := []string{"pending", "denied"}, "grant"
	if !a.followed {
		statuses, action = []string{"granted"}, "deny"
	}
	again := func(e error) {
		if err == nil && announce.Retryable(e) {
			err = e
		}
	}
	for _, status := range statuses {
		resp, qerr := ds.QueryRelationships("pub.polis.comment.blessing", map[string]string{"status": status})
		if qerr != nil {
			fmt.Fprintf(os.Stderr, "[!] Could not check %s blessings: %v\n", status, qerr)
			if discovery.Unanswered(qerr) {
				again(qerr)
			}
			continue
		}
		for _, rel := range resp.Records {
			source := discovery.ExtractDomainFromURL(rel.SourceURL)
			if !made.IsZero() {
				at, perr := time.Parse(time.RFC3339Nano, rel.UpdatedAt)
				if perr != nil || !at.Before(made) || !strings.EqualFold(source, a.authors) {
					continue
				}
			}
			decision, matched := policy.EvaluateExplicit(a.policies,
				policy.Event{Type: "pub.polis.comment.blessing", ActorDomain: source}, policy.EvalContext{FollowingDomains: domains})
			blesses := matched && (decision == policy.Bless || decision == policy.Allow || decision == policy.Emit)
			denies := !matched || decision == policy.Deny || decision == policy.Omit
			if a.followed || denies {
				t.found++
			}
			if (a.followed && !blesses) || (!a.followed && !denies) {
				continue
			}
			if uerr := ds.UpdateRelationshipMarked("pub.polis.comment.blessing", rel.SourceURL, rel.TargetURL, action, a.marker, a.key); uerr != nil {
				t.failed++
				again(uerr)
				continue
			}
			t.done++
			t.changed = append(t.changed, rel.SourceURL)
		}
	}
	return t, err
}

// follows reports whether the list has a site of that domain.
func follows(f *FollowingFile, domain string) bool {
	for _, entry := range f.Following {
		if strings.EqualFold(discovery.ExtractDomainFromURL(entry.URL), domain) {
			return true
		}
	}
	return false
}

// OwedFollow is what SendOwed needs to settle a follow or an unfollow the
// discovery service was not told of, or not for certain.
type OwedFollow struct {
	DS         *discovery.Client // authenticated as the site
	Config     *FollowConfig
	PrivateKey []byte
	Policies   []policy.Policy
	// MayJudge is whether the comments may be judged again: not when an agent
	// made the act and its grant no longer stands. Marker is that agent's.
	MayJudge bool
	Marker   discovery.AgentMarker
}

// SendOwed brings the discovery service level with the follow list as it is
// now, for one author: a follow or its end is announced only where the service
// does not have it so already. sent says one was.
func SendOwed(site storage.Site, item announce.Item, o OwedFollow, deadline time.Time) (sent bool, err error) {
	a := &followAct{site: site, authors: item.Of, ds: o.DS, dsURL: o.Config.DiscoveryURL, key: o.PrivateKey, policies: o.Policies,
		marker: o.Marker, config: streamConfig(site, []*FollowConfig{o.Config}), item: item}
	err = announce.InTurn(site, a.dsURL, func() error {
		f, err := LoadSite(site)
		if err != nil {
			return err
		}
		a.followed = follows(f, item.Of)
		ds := a.ds.Until(deadline)
		known, err := a.known(ds)
		if err != nil {
			return err
		}
		if !known {
			if err := a.publish(deadline); err != nil {
				return err
			}
			sent = true
		}
		made, perr := time.Parse(time.RFC3339Nano, item.Made)
		if !o.MayJudge || perr != nil {
			return nil
		}
		_, err = a.judge(ds, f, made)
		return err
	})
	return sent, err
}
