// SPDX-License-Identifier: AGPL-3.0-only

package publish

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// What became of a post's registration, as PublishResult.Discovery says it.
const (
	// DiscoveryRegistered: the discovery service has this version.
	DiscoveryRegistered = announce.Registered
	// DiscoveryPending: the service had not answered when the writer was
	// answered. The registration goes on in the background, and what it does
	// not finish is tried again (RegisterOwedPosts).
	DiscoveryPending = announce.Pending
	// DiscoverySkipped: no discovery service, or the site is not registered.
	DiscoverySkipped = announce.Skipped
	// DiscoveryFailed starts a failure's value: "failed: <why>".
	DiscoveryFailed = announce.Failed
)

// Announcer is how a host registers a post it has just published. The post is
// saved and signed before it is asked, so a discovery service that is slow, or
// that never answers, only delays the announcement.
type Announcer struct {
	// Wait is the longest the writer is kept waiting.
	Wait time.Duration
	// Background, when set, lets the registration go on past Wait. It counts
	// the ones still going, so a caller can wait for them. nil gives up at
	// Wait: the command line has no process left to finish it.
	Background *sync.WaitGroup
	// Report is told how a registration ended when the writer's answer cannot
	// say it all: every failure, and one that was finished in the background.
	// err is nil for a success.
	Report func(result PublishResult, background bool, took time.Duration, err error)
}

// announcePost registers a post just published, or republished, and says what
// became of it. Whatever it leaves unregistered it lists as owed
// (RegisterOwedPosts), before it answers.
func announcePost(site storage.Site, result *PublishResult, privateKey []byte, cfg *Config, marker discovery.AgentMarker) string {
	dsURL, baseURL, ok := registrable(site, cfg)
	if !ok {
		return DiscoverySkipped
	}
	var a Announcer
	if cfg != nil && cfg.Announcer != nil {
		a = *cfg.Announcer
	}
	// Its own copies: the caller may zero its key, or change its result.
	post, key := *result, append([]byte(nil), privateKey...)
	how := announce.Announcer{Wait: a.Wait, Background: a.Background}
	if a.Report != nil {
		how.Report = func(background bool, took time.Duration, err error) { a.Report(post, background, took, err) }
	}
	pending, err := how.Run(announce.Act{
		Send: func(deadline time.Time) error {
			return registerCurrent(site, &post, key, dsURL, baseURL, marker, deadline)
		},
		Owe: func(err error) error {
			if err == nil { // handed over: the registration may be changing post
				return markOwed(site, dsURL, result)
			}
			return markOwed(site, dsURL, &post)
		},
		Done: func() error { return clearIfCurrent(site, dsURL, &post) },
	})
	if err != nil && a.Background == nil && a.Report == nil {
		fmt.Fprintf(os.Stderr, "[!] Published, but not registered with the discovery service: %v\n", err)
	}
	return announce.Outcome(pending, err, DiscoveryRegistered)
}

// registerCurrent registers a post as it was just published, unless a later
// version has replaced it, or it has been taken down, while this one waited
// its turn: then there is nothing of it left to announce.
func registerCurrent(site storage.Site, post *PublishResult, key []byte, dsURL, baseURL string, marker discovery.AgentMarker, deadline time.Time) error {
	return WithRegistrations(site, dsURL, func() error {
		if now, ok := currentPost(site, post.Path); !ok || now.Version != post.Version {
			return nil
		}
		// A move the discovery service was never told of is told now, from
		// where it last knew the post to be.
		from := post.Path
		if post.PreviousPath != "" {
			from = post.PreviousPath
		}
		owed, _ := OwedPosts(site, dsURL)
		for _, o := range owed {
			if o.Path == from && o.PreviousPath != "" {
				post.PreviousPath = o.PreviousPath
			}
		}
		if err := register(site, post, key, dsURL, baseURL, marker, deadline); err != nil {
			return err
		}
		return clearIfCurrent(site, dsURL, post)
	})
}

// clearIfCurrent drops a registered post from the owed list, unless a later
// version of it is published by now: what is owed is that one.
func clearIfCurrent(site storage.Site, dsURL string, post *PublishResult) error {
	if now, ok := currentPost(site, post.Path); ok && now.Version != post.Version {
		return nil
	}
	return clearOwed(site, dsURL, post.Path)
}
