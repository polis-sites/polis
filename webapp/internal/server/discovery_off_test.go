// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"os"
	"path/filepath"
	"testing"
)

// DISCOVERY_SERVICE_URL=none switches the discovery service off for the
// webapp as for the CLI: the URL stays empty (every discovery-service step
// checks for that and skips) and the default is not applied over it, whether
// the setting is in the site's .env or the process environment.
func TestDiscoveryServiceNoneIsNotOverriddenByTheDefault(t *testing.T) {
	t.Run("in the site's .env", func(t *testing.T) {
		clearEnvKeys(t)
		t.Chdir(t.TempDir())
		t.Setenv("HOME", t.TempDir())
		s := newTestServer(t)
		if err := os.WriteFile(filepath.Join(s.DataDir, ".env"), []byte("DISCOVERY_SERVICE_URL=none\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s.LoadEnv()
		s.ApplyDiscoveryDefaults()
		if s.DiscoveryURL != "" {
			t.Errorf("DiscoveryURL = %q, want empty (switched off)", s.DiscoveryURL)
		}
	})
	t.Run("in the process environment", func(t *testing.T) {
		clearEnvKeys(t)
		t.Setenv("DISCOVERY_SERVICE_URL", "NONE")
		t.Chdir(t.TempDir())
		t.Setenv("HOME", t.TempDir())
		s := newTestServer(t)
		s.LoadEnv()
		s.ApplyDiscoveryDefaults()
		if s.DiscoveryURL != "" {
			t.Errorf("DiscoveryURL = %q, want empty (switched off)", s.DiscoveryURL)
		}
	})
	t.Run("unset keeps the default", func(t *testing.T) {
		clearEnvKeys(t)
		t.Chdir(t.TempDir())
		t.Setenv("HOME", t.TempDir())
		s := newTestServer(t)
		s.LoadEnv()
		s.ApplyDiscoveryDefaults()
		if s.DiscoveryURL != DefaultDiscoveryServiceURL {
			t.Errorf("DiscoveryURL = %q, want the default %q", s.DiscoveryURL, DefaultDiscoveryServiceURL)
		}
	})
}
