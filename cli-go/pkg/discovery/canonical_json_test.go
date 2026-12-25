// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// awkwardTitle holds what Go escapes and JSON.stringify does not, beside text
// that only looks like an escape and must not be touched.
const awkwardTitle = "one\u2028two\u2029three \\u2028 \\\\u2029 <&> \t \"q\" \xff end\\"

func TestCanonicalJSONWritesSeparatorsRaw(t *testing.T) {
	got, err := marshalCanonical(map[string]string{"title": awkwardTitle})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"title\":\"one\u2028two\u2029three \\\\u2028 \\\\\\\\u2029 <&> \\t \\\"q\\\" \ufffd end\\\\\"}"
	if string(got) != want {
		t.Errorf("\n got: %s\nwant: %s", got, want)
	}
}

// The service's own check accepts such a request: its canonical builder and its
// signature verification, run from a checkout beside this one.
func TestTheDiscoveryServiceVerifiesARequestWithSeparators(t *testing.T) {
	repo := os.Getenv("POLIS_DS_REPO")
	if repo == "" {
		repo = filepath.Join("..", "..", "..", "..", "polis-ds")
	}
	validation, err := filepath.Abs(filepath.Join(repo, "core", "validation.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(validation); err != nil {
		t.Skip("no discovery service checkout (POLIS_DS_REPO)")
	}
	deno, err := exec.LookPath("deno")
	if err != nil {
		t.Skip("deno is not installed")
	}

	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	req, err := NewContentRegistration(priv, "pub.polis.post", "https://a.example/content/pub.polis.core/post/a.md", "sha256:ab", "a.example",
		map[string]interface{}{"title": awkwardTitle}, AgentMarker{})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]interface{}{"request": req, "public_key": string(pub)})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input, script := filepath.Join(dir, "in.json"), filepath.Join(dir, "check.ts")
	if err := os.WriteFile(input, body, 0o600); err != nil {
		t.Fatal(err)
	}
	src := `const v = await import("file://" + Deno.args[0]);
const { request: r, public_key } = JSON.parse(Deno.readTextFileSync(Deno.args[1]));
const base = { type: r.type, url: r.url, version: r.version, author: r.author, metadata: r.metadata };
const text = JSON.stringify(v.contentRegisterCanonical(base, null, r.timestamp));
console.log(await v.verifyEd25519Signature(text, r.signature, public_key));
`
	if err := os.WriteFile(script, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(deno, "run", "--no-check", "--cached-only", "--allow-read", "--config", filepath.Join(repo, "server", "deno.json"), script, validation, input)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Skipf("the service's code could not be run here: %v\n%s", err, out)
	}
	if string(out) != "true\n" {
		t.Errorf("the service refused the signature: %s", out)
	}
}
