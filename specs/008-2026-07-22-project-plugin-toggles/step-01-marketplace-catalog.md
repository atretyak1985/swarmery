# Step 01 — Marketplace catalog reader (`internal/marketplace`)

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/project-plugin-toggles` · **Depends on:** — · **Estimate:** 30 min

## Objective

A tested Go package that parses the marketplace clone Claude Code keeps under `<claudeDir>/plugins/marketplaces/<name>/.claude-plugin/marketplace.json` and returns the plugin catalog (name + description) plus the marketplace version.

## Design

**Files:**
- Create: `tools/swarmery/internal/marketplace/marketplace.go`
- Create: `tools/swarmery/internal/marketplace/marketplace_test.go`

Manifest shape (verified against `/Volumes/Work/swarmery/.claude-plugin/marketplace.json` and the live clone at `~/.claude/plugins/marketplaces/swarmery/`):

```json
{
  "name": "swarmery",
  "owner": {"name": "…", "email": "…"},
  "metadata": {"description": "…", "version": "1.13.0"},
  "plugins": [{"name": "core", "source": "./plugins/core", "description": "…"}]
}
```

`marketplace.go`:

```go
// Package marketplace reads the plugin catalog from the marketplace clone
// Claude Code keeps under <claudeDir>/plugins/marketplaces/<name>/.claude-plugin/
// marketplace.json. The clone is refreshed by Claude Code itself on marketplace
// update, so the catalog matches what is actually installable on this machine —
// unlike the plugin cache, which only holds packs already installed.
package marketplace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Plugin is one catalog entry. The manifest carries no per-plugin version —
// pack versions live in each pack's own plugin.json — so the catalog exposes
// only what the manifest guarantees.
type Plugin struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Catalog is the parsed marketplace manifest.
type Catalog struct {
	// Version is metadata.version (tracks the core plugin's version).
	Version string
	// Plugins preserves manifest order (core first by convention).
	Plugins []Plugin
}

type manifest struct {
	Metadata struct {
		Version string `json:"version"`
	} `json:"metadata"`
	Plugins []Plugin `json:"plugins"`
}

// Read parses the marketplace manifest for the named marketplace. A missing
// clone surfaces as fs.ErrNotExist (unwrapped ReadFile error) so callers can
// distinguish "marketplace not installed" from a parse failure.
func Read(claudeDir, name string) (*Catalog, error) {
	path := filepath.Join(claudeDir, "plugins", "marketplaces", name, ".claude-plugin", "marketplace.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &Catalog{Version: m.Metadata.Version, Plugins: m.Plugins}, nil
}
```

`marketplace_test.go`:

```go
package marketplace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func writeManifest(t *testing.T, claudeDir, name, body string) {
	t.Helper()
	dir := filepath.Join(claudeDir, "plugins", "marketplaces", name, ".claude-plugin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "marketplace.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadHappyPath(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, "swarmery", `{
		"name": "swarmery",
		"metadata": {"version": "1.13.0"},
		"plugins": [
			{"name": "core", "source": "./plugins/core", "description": "the core"},
			{"name": "lsp-pack", "source": "./plugins/lsp-pack", "description": "Serena LSP"}
		]
	}`)
	cat, err := Read(dir, "swarmery")
	if err != nil {
		t.Fatal(err)
	}
	if cat.Version != "1.13.0" {
		t.Errorf("version = %q, want 1.13.0", cat.Version)
	}
	if len(cat.Plugins) != 2 || cat.Plugins[0].Name != "core" || cat.Plugins[1].Name != "lsp-pack" {
		t.Errorf("plugins = %+v", cat.Plugins)
	}
	if cat.Plugins[1].Description != "Serena LSP" {
		t.Errorf("description = %q", cat.Plugins[1].Description)
	}
}

func TestReadMissingClone(t *testing.T) {
	_, err := Read(t.TempDir(), "swarmery")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want fs.ErrNotExist", err)
	}
}

func TestReadMalformedManifest(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, "swarmery", `{not json`)
	if _, err := Read(dir, "swarmery"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want parse error", err)
	}
}
```

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/project-plugin-toggles (create from
fresh main if absent: git checkout main && git pull && git checkout -b feat/project-plugin-toggles).

Read first:
- tools/swarmery/internal/projectscan/projectscan.go (package doc style)
- /Volumes/Work/swarmery/.claude-plugin/marketplace.json (manifest shape)

Tasks (TDD):
1. Create tools/swarmery/internal/marketplace/marketplace_test.go with the three
   tests from step-01-marketplace-catalog.md (happy path, missing clone,
   malformed manifest). Run:
     cd tools/swarmery && go test ./internal/marketplace/
   Expected: FAIL (package does not exist / does not compile).
2. Create tools/swarmery/internal/marketplace/marketplace.go exactly as designed
   in the step doc.
3. Run: cd tools/swarmery && go test ./internal/marketplace/ — expected PASS.
4. Run: cd tools/swarmery && make test — expected all green.
5. Commit:
     git add tools/swarmery/internal/marketplace/
     git commit -m "feat(swarmery): marketplace catalog reader for plugin toggles"

Report back: test output for step 3 and the commit hash.
```

## Acceptance criteria

- [ ] `go test ./internal/marketplace/` passes with the three cases above.
- [ ] Missing clone returns an error satisfying `errors.Is(err, fs.ErrNotExist)`.
- [ ] Malformed JSON returns a parse error naming the file path.
- [ ] `make test` (vet + full suite) green; committed with the conventional message.
