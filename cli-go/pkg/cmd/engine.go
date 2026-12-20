// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"context"
	"fmt"
	"github.com/polis-sites/polis/cli-go/pkg/dispatch"
	"os"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/mode"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/publish"
	"github.com/polis-sites/polis/cli-go/pkg/resolve"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// ⭐⭐ THE CLI RUNS THE SAME OPERATIONS THE API SERVES, IN-PROCESS.
//
// polis publish and polis republish dispatch the action layer's post.create
// and post.update against the local site, with no server running: the same
// code /v1 runs for the v5 app and for agents, so the CLI is not a third
// implementation that drifts (it once read the author's licence where the API
// did not). What a write causes runs through the shared after-write module,
// with the CLI's own parts only:
//   - hooks OFF: the CLI runs no publish hook, by decision, even when the
//     site has a hook script (docs/cli/implementation-parity.md);
//   - no render for a v3 site, as polis publish never rendered one;
//   - events to POLIS_LOG_FILE (source cli), with the command's request id.

// announceWait is the longest a command that has published something waits for
// the discovery service, its one retry included. Nothing is left running to
// finish an announcement once the command ends.
const announceWait = 10 * time.Second

// cliAnnouncer is how a command tells the discovery service of a follow, a
// comment or an unpublish.
func cliAnnouncer() *publish.Announcer { return &publish.Announcer{Wait: announceWait} }

// noteNotTold says, on stderr, that what a command did stands on the site but
// the discovery service was not told of it, and what tells it: nothing does
// when the service refused. done is what stands ("The follow is saved on your
// site"). Nothing to say when it was told.
func noteNotTold(done, outcome string, refused bool) {
	why, failed := strings.CutPrefix(outcome, announce.Failed)
	if !failed {
		return
	}
	fmt.Fprintf(os.Stderr, "[!] %s, but not announced (%s).\n", done, why)
	if !refused {
		fmt.Fprintln(os.Stderr, "[i] To announce it, once the discovery service answers, run: polis register")
	}
}

// stillOwed reports whether the site's list of what to tell the discovery
// service has this on it: what the service refused is not.
func stillOwed(dir, dsURL, kind, of string) bool {
	items, _ := announce.Owed(storage.At(dir), dsURL)
	for _, it := range items {
		if it.Kind == kind && strings.EqualFold(it.Of, of) {
			return true
		}
	}
	return false
}

// noteNotAnnounced says, on stderr, that a post is out but the discovery
// service was not told of it, and what tells it. Nothing to say otherwise.
func noteNotAnnounced(outcome string) {
	why, failed := strings.CutPrefix(outcome, publish.DiscoveryFailed)
	if !failed {
		return
	}
	fmt.Fprintf(os.Stderr, "[!] The post is published on your site, but not announced (%s).\n", why)
	fmt.Fprintln(os.Stderr, "[i] To announce it, once your site is deployed and the discovery service answers, run: polis register")
}

// cliEngine is the action layer over the local site at dir.
func cliEngine(dir string, privKey, pubKey []byte) (*ops.Engine, error) {
	site := storage.At(dir)
	bundles := map[string]*bundle.Bundle{"pub.polis.core": loadOrDefaultBundle(dir)}
	base := baseURL
	if base == "" {
		base = getBaseURLFromSite(dir)
	}
	emit := func(action string, fields map[string]any) { logCLIAction(action, fields) }
	// The CLI runs no server to drive the dispatcher, so it delivers right
	// after its own write; what fails waits for the next write (or an
	// explicit retry). ⚠️ This is an outbound call, not a hook: the ruling
	// that the CLI runs no hook is about the owner's own scripts.
	disp := cliDispatcher(site, base, emit)
	after := ops.NewAfterWrite(ops.AfterWriteConfig{
		Dispatch: func(ctx context.Context, w ops.Written) {
			dispatch.RecordWrite(ctx, disp, w.Type, w.Action, w.Path, w.Title, w.Version, w.Previous(), func(f string, a ...any) {
				fmt.Fprintf(os.Stderr, "[!] "+f+"\n", a...)
			})
			dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			_, _ = disp.Drain(dctx, 20)
		},
		Site: site,
		NewRenderer: func() (ops.SiteRenderer, error) {
			return newCascadeRenderer(dir)
		},
		HooksOn:          false,
		Emit:             emit,
		SkipRenderShapes: map[string]bool{"v3": true},
	})
	return ops.NewEngine(ops.EngineConfig{
		Resolver:                 resolve.New(site, bundles),
		Bundles:                  bundles,
		PrivateKey:               privKey,
		PublicKey:                pubKey,
		BaseURL:                  base,
		DiscoveryURL:             discoveryURL,
		CLIThemesDir:             findCLIThemesDir(),
		Capabilities:             capability.For(mode.Local),
		EmitEvent:                emit,
		AfterWrite:               after.Apply,
		AllowPrivateDMRecipients: true, // the owner's own machine
		Announcer:                cliAnnouncer(),
	})
}

// cliDispatcher is the site's dispatcher as the CLI drives it: the site's own
// file queue, and the sinks the CLI can deliver to.
func cliDispatcher(site storage.Site, base string, emit func(string, map[string]any)) *dispatch.Dispatcher {
	return &dispatch.Dispatcher{Site: site, BaseURL: base, Queue: &dispatch.FileQueue{Site: site}, Sinks: cliSinks(), Emit: emit}
}

// cliSinks are the sinks the CLI delivers to.
var cliSinks = func() map[string]dispatch.Sink {
	// The owner's own machine: a webhook may point at its LAN (not strict).
	return map[string]dispatch.Sink{dispatch.SinkWebhook: &dispatch.WebhookSink{Client: dispatch.NewWebhookClient(false)}}
}

// cliContext is the context a command's operation runs in: its request id
// and the cli surface, which every event the write causes carries.
func cliContext() context.Context {
	return ops.WithRequestMeta(context.Background(), &ops.RequestMeta{RequestID: requestID, Surface: ops.SurfaceCLI})
}
