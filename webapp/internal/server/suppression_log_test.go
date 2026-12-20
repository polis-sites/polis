// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/stream"
)

// On the self-hosted server a skipped discovery-service emit is a line in the
// server's own log file, never a raw JSON line on the terminal (stderr) that
// ran `polis serve`.
func TestTheSelfHostedServerLogsASuppressedEmitToItsOwnLog(t *testing.T) {
	logsDir := filepath.Join(t.TempDir(), "logs")
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	s := &Server{Logger: NewLogger(LogLevelBasic, logsDir)}
	s.LogSuppressionsToOwnLog()
	defer stream.SetSuppressionSink(nil)

	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	func() {
		defer func() { os.Stderr = old }()
		stream.LogSuppressedEmit("pub.polis.post.published", stream.ReasonDSOff, "", nil)
	}()
	w.Close()
	onTerminal, _ := io.ReadAll(r)
	if strings.Contains(string(onTerminal), "pub.polis.emit.suppressed") {
		t.Errorf("the record reached the terminal: %s", onTerminal)
	}

	entries, err := os.ReadDir(logsDir)
	if err != nil {
		t.Fatal(err)
	}
	var logged string
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(logsDir, e.Name()))
		logged += string(b)
	}
	if !strings.Contains(logged, "EVENT:pub.polis.emit.suppressed") || !strings.Contains(logged, "reason=ds_off") {
		t.Errorf("the server's log has no suppression record; it holds:\n%s", logged)
	}
}
