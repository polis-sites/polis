# polis Go CLI

Go implementation of the polis CLI. It leads: the bash CLI is a maintained subset of the Go CLI, and the Go CLI has
commands the bash one does not (listed in [implementation-parity.md](../docs/cli/implementation-parity.md)).
Its packages are importable, and the webapp is built on them.

## Building

**Prerequisites:** Go 1.26+ (the `go` line in `go.mod`; with `GOTOOLCHAIN=local` an older Go refuses to build)

```bash
# Build, stamped with this version (without -ldflags it reports "dev", and so does every file it signs)
go build -ldflags "-X main.Version=$(cat version.txt)" -o polis ./cmd/polis
./polis version
```

Run `polis init` in a folder of its own, never here: it writes a site, with its private key, into the current
directory.

## Distribution Builds

```bash
# Linux (amd64)
V=$(cat version.txt)
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w -X main.Version=$V" -o polis-linux-amd64 ./cmd/polis

# macOS (Apple Silicon)
GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w -X main.Version=$V" -o polis-darwin-arm64 ./cmd/polis

# macOS (Intel)
GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w -X main.Version=$V" -o polis-darwin-amd64 ./cmd/polis

# Windows
GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -X main.Version=$V" -o polis-windows-amd64.exe ./cmd/polis
```

## The packages

What each package in `pkg/` holds, and the rules for importing them, are in
[packages.md](../docs/cli/developer/packages.md).

## `pkg/` is an implementation detail, not a supported library surface

These packages exist so the webapp can import them instead of shelling out to
the CLI, which is what they were extracted from `webapp/internal/` to do. They
are shared between this module's binaries and the webapp, and nothing more:
**there is no API stability promise, no semantic versioning of the package
surface, and signatures change whenever the CLI needs them to.**

You are welcome to import them, and the examples below are accurate as of this
version — but pin a commit, because a minor release may change a signature
without saying so in the changelog. If you depend on behaviour here, the stable
contracts are the **data formats** (documented under `docs/`) and the **CLI
commands**, not the Go functions.

```go
import (
    "github.com/polis-sites/polis/cli-go/pkg/render"
    "github.com/polis-sites/polis/cli-go/pkg/storage"
    "github.com/polis-sites/polis/cli-go/pkg/publish"
)

// A site handle: where the site is, and what it is stored on.
site := storage.At("/path/to/site")

// Render all pages
renderer, _ := render.NewPageRenderer(render.PageConfig{
    Site:          site,
    CLIThemesDir:  "/path/to/themes",
    BaseURL:       "https://example.com",
    RenderMarkers: false,
})
stats, _ := renderer.RenderAll(true)

// Publish a post. This calls the package directly, so it does not render,
// run hooks or log the write the way `polis post` and /v1 do (those go
// through the action layer, cli-go/pkg/ops).
result, _ := publish.PublishPost(site, content, filename, privateKey)
```

## Commands

The Go CLI has every polis command (`init`, `post`, `comment`, `render`, `blessing`, `follow`, `clone`, `branch` and the rest). See the [CLI Command Reference](../docs/cli/user/command-reference.md) for the full list.

## Testing

```bash
# Run all tests
go test ./...

# Run tests with verbose output
go test -v ./...

# Run specific package tests
go test -v ./pkg/render/...
```

## Centralized Documentation

For comprehensive CLI documentation, see [`docs/cli/`](../docs/cli/README.md):

- [Command Reference](../docs/cli/user/command-reference.md) — every command, and installing a release
- [JSON Mode](../docs/cli/user/json-mode.md) — Machine-readable output format
- [Templating](../docs/cli/user/templating.md) — Template syntax, variables and snippets
- [Package Structure](../docs/cli/developer/packages.md) — Import rules and version propagation
