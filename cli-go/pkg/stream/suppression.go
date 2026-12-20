// SPDX-License-Identifier: AGPL-3.0-only

package stream

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// Reasons a cross-boundary emit is suppressed.
const (
	// ReasonDSOff: the discovery service is switched off
	// (DISCOVERY_SERVICE_URL=none), so there is nowhere to send the emit. The
	// owner chose this; it is not a broken setup.
	ReasonDSOff = "ds_off"
	// ReasonConfigMissing: a setting the emit needs is absent (named in the
	// record's "missing" field), a genuinely partial setup.
	ReasonConfigMissing = "config_missing"
)

// ConfigReason names why an emit with these settings cannot run: ReasonDSOff
// when there is no discovery service URL (every resolver turns an unset value
// into the default service, so an empty one means the owner switched it off),
// else ReasonConfigMissing. missing lists the absent settings that matter for
// that reason: with the service off it does not list the service.
func ConfigReason(dsURL, baseURL string) (reason, missing string) {
	if dsURL == "" {
		return ReasonDSOff, ""
	}
	if baseURL == "" {
		return ReasonConfigMissing, "POLIS_BASE_URL"
	}
	return "", ""
}

var (
	sinkMu sync.Mutex
	sink   func(action string, fields map[string]interface{})
)

// SetSuppressionSink sends every suppression record to fn instead of stderr.
// ⭐ The CLI sets it at start: a command's terminal is the user's, and a raw
// JSON line there looked like an error on the very first `polis post`. The
// CLI's sink writes to its log file (POLIS_LOG_FILE), or nowhere when none is
// set. The self-hosted server (`polis serve`) sends them to its own log the
// same way. The hosted service sets nothing, so its records still go to
// stderr, which the platform ships to the log pipeline. nil restores stderr.
func SetSuppressionSink(fn func(action string, fields map[string]interface{})) {
	sinkMu.Lock()
	sink = fn
	sinkMu.Unlock()
}

// LogSuppressedEmit emits a structured pub.polis.emit.suppressed record so that
// silent skips on the stream/DS publish path are visible in stderr → Fly →
// Axiom rather than vanishing.
//
// Background: prior to this helper, several code paths returned nil when a
// cross-boundary emit could not run (missing registration marker, missing
// config, etc.). Those silent returns hid a months-long incident in which
// every hosted tenant dropped every stream event because the local registration
// marker was never written. Every suppression must now leave a trail — on the
// HOSTED runtime, where being unregistered is anomalous.
//
// On the LOCAL runtime (self-hosted polis-server, CLI), being unregistered is
// the expected initial state of a fresh install: the user simply hasn't run
// `polis register` yet. Emitting a JSON suppression record on every publish/
// comment/follow gives them noise that looks like DS contact happened — when
// in fact the publish path correctly decided NOT to talk to DS. So the
// "not_registered_locally" reason is gated: it only fires when
// POLIS_DIAGNOSE_SUPPRESSIONS=1, which the hosted runtime
// (webapp/cmd/hosted/main.go) sets at startup. Other reasons (e.g.,
// "config_missing", which indicates a genuinely broken partial setup, and
// "ds_off", the owner's choice) still log unconditionally — those are
// useful diagnostic signal in any environment.
//
// The actor field is optional — pass empty string when not derivable.
// The context map carries event-type-specific extra fields.
//
// In CLI invocations and on the self-hosted server it goes to that program's
// log (see SetSuppressionSink), never the terminal; on the hosted service it
// is a JSON line on stderr, which the Fly collector forwards to Axiom where
// the structured fields can be filtered.
func LogSuppressedEmit(eventType, reason, actor string, context map[string]interface{}) {
	// Gate the high-noise "not_registered_locally" reason on an explicit
	// opt-in env var. Local runtime: var unset → skip. Hosted runtime sets
	// the var so production prep-state still leaves a trail.
	if reason == "not_registered_locally" && os.Getenv("POLIS_DIAGNOSE_SUPPRESSIONS") != "1" {
		return
	}
	const action = "pub.polis.emit.suppressed" // the stack-wide name field (C20); never `event`
	rec := map[string]interface{}{
		"ts":         time.Now().UTC().Format(time.RFC3339),
		"action":     action,
		"source":     "cli",
		"event_type": eventType,
		"reason":     reason,
	}
	if actor != "" {
		rec["actor"] = actor
	}
	for k, v := range context {
		// Caller-controlled field names; namespace under "context_" only if
		// they collide with our reserved keys to avoid surprising overrides.
		if _, reserved := rec[k]; reserved {
			rec["context_"+k] = v
		} else {
			rec[k] = v
		}
	}
	sinkMu.Lock()
	fn := sink
	sinkMu.Unlock()
	if fn != nil {
		fields := make(map[string]interface{}, len(rec))
		for k, v := range rec {
			if k != "ts" && k != "action" && k != "source" {
				fields[k] = v
			}
		}
		fn(action, fields)
		return
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return
	}
	fmt.Fprintln(os.Stderr, string(data))
}
