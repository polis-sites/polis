// SPDX-License-Identifier: AGPL-3.0-only

// Package announce is how a site tells its discovery service of what it has
// just done without being held by it: the one shape posts, comments, follows
// and unpublishes share. The act is done and saved on the site first. The
// person is then kept waiting for a bounded time, and what the service could
// not be told is listed as owed (owed.go), to be sent later from how the site
// stands then.
package announce

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
)

// What became of telling the discovery service, as an answer's discovery
// field says it.
const (
	// Registered: the discovery service has it.
	Registered = "registered"
	// Pending: the service had not answered when the person was answered. It
	// goes on in the background, and what that does not finish is tried again.
	Pending = "pending"
	// Skipped: no discovery service, or the site is not registered there.
	Skipped = "skipped"
	// Failed starts a failure's value: "failed: <why>".
	Failed = "failed: "
)

// BackgroundLimit bounds an announcement nobody is waiting for.
const BackgroundLimit = 30 * time.Second

// Announcer is how a host announces what was just done.
type Announcer struct {
	// Wait is the longest the person is kept waiting. Zero with no Background
	// sets no limit.
	Wait time.Duration
	// Background, when set, lets the announcement go on past Wait. It counts
	// the ones still going, so a caller can wait for them. nil gives up at
	// Wait: the command line has no process left to finish it.
	Background *sync.WaitGroup
	// Report is told how an announcement ended when the answer cannot say it
	// all: every failure, and one that was finished in the background. err is
	// nil for a success.
	Report func(background bool, took time.Duration, err error)
}

// Act is one thing to announce.
type Act struct {
	// Send tells the discovery service, giving up at deadline (the zero time
	// sets none). It runs in another goroutine when the host has a Background.
	Send func(deadline time.Time) error
	// Owe lists the act as owed, before the person is answered: err is why it
	// failed, nil when it is only handed over to the background. An act the
	// service refused is not worth owing (Retryable).
	Owe func(err error) error
	// Done settles an act that was handed over, listed as owed, and has now
	// been sent. nil does nothing.
	Done func() error
}

// Run announces an act. pending says the person is answered while it goes on;
// otherwise err is how it ended. A nil Announcer waits for it however long.
func (a *Announcer) Run(act Act) (pending bool, err error) {
	var h Announcer
	if a != nil {
		h = *a
	}
	start := time.Now()
	var deadline time.Time
	switch {
	case h.Background != nil:
		deadline = start.Add(h.Wait + BackgroundLimit)
	case h.Wait > 0:
		deadline = start.Add(h.Wait)
	}
	finish := func(background bool, err error) error {
		if err != nil {
			if oerr := act.Owe(err); oerr != nil {
				err = errors.Join(err, oerr)
			}
		}
		if h.Report != nil && (err != nil || background) {
			h.Report(background, time.Since(start), err)
		}
		return err
	}
	if h.Background == nil {
		return false, finish(false, act.Send(deadline))
	}

	// Either the wait ends first, and the announcement is handed over to the
	// background, or the announcement does. The lock makes it one of the two,
	// and puts the owed record in place before the answer: on a platform that
	// stops a process once it has answered, that record is all that is left.
	var mu sync.Mutex
	var handedOver bool
	done := make(chan error, 1)
	h.Background.Add(1)
	go func() {
		defer h.Background.Done()
		err := act.Send(deadline)
		mu.Lock()
		defer mu.Unlock()
		if handedOver {
			if err == nil && act.Done != nil {
				err = act.Done()
			}
			_ = finish(true, err) // reported; nobody is waiting for it
		}
		done <- err
	}()

	timer := time.NewTimer(h.Wait)
	defer timer.Stop()
	select {
	case err := <-done:
		return false, finish(false, err)
	case <-timer.C:
	}
	mu.Lock()
	defer mu.Unlock()
	select {
	case err := <-done: // it ended as the wait did
		return false, finish(false, err)
	default:
	}
	handedOver = true
	if err := act.Owe(nil); err != nil {
		fmt.Fprintf(os.Stderr, "[!] Could not record what the discovery service has yet to be told: %v\n", err)
	}
	return true, nil
}

// Outcome is an announcement as an answer's discovery field says it; success
// is the word for one that was made.
func Outcome(pending bool, err error, success string) string {
	switch {
	case pending:
		return Pending
	case err != nil:
		return Failed + strings.ReplaceAll(err.Error(), "\n", "; ")
	}
	return success
}

// Retryable reports whether a failed announcement is worth making again: not
// when every part of it that failed was refused.
func Retryable(err error) bool {
	if err == nil {
		return false
	}
	if many, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range many.Unwrap() {
			if Retryable(e) {
				return true
			}
		}
		return false
	}
	return !discovery.Refused(err)
}
