# Phase 2 — Drift detector (`internal/plugindrift`)

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (work in `tools/swarmery/`) |
| **Branch** | `feat/plugin-drift-visibility` |
| **Depends on** | — (independent of phase 1; may run in parallel) |
| **Estimate** | ~3 h |

## Objective

A pure package that answers "which enabled plugins are not actually loadable for this project?" — no HTTP, no React, no daemon wiring. Fully testable with a stubbed exec runner and fixture directories.

## Design

### 2.1 Read *all* enabled plugins, not just `@swarmery`

`projectscan.ReadPluginState` (`internal/projectscan/projectscan.go:61`) deliberately filters to `marketplaceSuffix` (`@swarmery`) and splits into `Managed` + `Packs`. The detector covers **all** marketplaces, so it needs the raw keys.

Add to `tools/swarmery/internal/projectscan/projectscan.go`:

```go
// ReadEnabledPlugins returns every plugin id ("<name>@<marketplace>") that
// <projectPath>/.claude/settings.json switches on, across all marketplaces.
// A missing or malformed file returns (nil, nil) — same tolerance as
// ReadPluginState: an unreadable project must never fail a scan.
func ReadEnabledPlugins(projectPath string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(projectPath, ".claude", "settings.json"))
	if err != nil {
		return nil, nil //nolint:nilerr // absent settings = nothing enabled here
	}
	var s settingsShape
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, nil //nolint:nilerr // malformed settings = treat as not managed
	}
	ids := make([]string, 0, len(s.EnabledPlugins))
	for key, on := range s.EnabledPlugins {
		if on && strings.Contains(key, "@") {
			ids = append(ids, key)
		}
	}
	sort.Strings(ids)
	return ids, nil
}
```

### 2.2 Catalogue versions

`marketplace.Plugin` (`internal/marketplace/marketplace.go:18-21`) drops the manifest's `source` field, but the per-pack version lives at `<source>/.claude-plugin/plugin.json` inside the clone (in the real manifest, `"source": "./plugins/core"`).

Add `Source` to the struct:

```go
type Plugin struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source"`
}
```

Then add to the same file:

```go
// PluginVersion reads the version of one catalogued pack from its own
// plugin.json inside the marketplace clone. Returns "" (no error) when the
// pack has no readable manifest — a catalogue entry whose source is missing
// is a stale-clone symptom, not a detector failure.
func PluginVersion(claudeDir, marketplaceName string, p Plugin) string {
	if p.Source == "" {
		return ""
	}
	path := filepath.Join(claudeDir, "plugins", "marketplaces", marketplaceName,
		filepath.Clean(p.Source), ".claude-plugin", "plugin.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var m struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	return m.Version
}
```

### 2.3 The detector

Create `tools/swarmery/internal/plugindrift/plugindrift.go`:

```go
// Package plugindrift detects plugins that a project enables but that Claude
// Code cannot actually load: never installed for this project, installed at a
// version the marketplace has moved past, or installed into a cache directory
// that has since been reclaimed.
//
// Source of truth is `claude plugin list --json --available`, a supported
// interface, NOT the cache directory layout. Cache markers (.orphaned_at) are
// undocumented internals; a detector built on them keeps reporting "healthy"
// the day they are renamed, which is exactly the silent failure this package
// exists to prevent. The one place a marker is read (RuleCacheOrphaned) only
// corroborates a path the CLI itself reported, and only ever at warn.
package plugindrift

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/findings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/marketplace"
)

// Rule names. Disjoint from sysscan's linterRules, which is what makes sharing
// config_lint_findings safe (findings.Sync is per rule).
const (
	RuleEnabledNotInstalled = "plugin_enabled_not_installed"
	RuleVersionBehind       = "plugin_version_behind"
	RuleCacheOrphaned       = "plugin_cache_orphaned"
	RuleNote                = "plugin_note"
	RuleDetectorUnavailable = "plugin_detector_unavailable"
)

// Rules is the full owned set — every pass syncs each one, so a rule with no
// findings this pass resolves its previously active rows.
var Rules = []string{
	RuleEnabledNotInstalled,
	RuleVersionBehind,
	RuleCacheOrphaned,
	RuleNote,
	RuleDetectorUnavailable,
}

// detectorTarget is the single target used by RuleDetectorUnavailable — the
// failure is machine-wide, not per project.
const detectorTarget = "plugin:detector"

// Runner executes the claude CLI. Injected so tests never need the binary.
type Runner interface {
	Run(ctx context.Context, dir string, args ...string) ([]byte, error)
}

// Installed mirrors one `claude plugin list --json` installed[] entry. Unknown
// fields are ignored; the fields below are the ones rules depend on.
type Installed struct {
	ID          string   `json:"id"`
	Version     string   `json:"version"`
	Scope       string   `json:"scope"`
	ProjectPath string   `json:"projectPath"`
	Enabled     bool     `json:"enabled"`
	InstallPath string   `json:"installPath"`
	Notes       []string `json:"notes"`
}

type listOutput struct {
	Installed []Installed `json:"installed"`
}

// Project is one scan subject: a registered project and the plugin ids its
// settings.json enables.
type Project struct {
	Path    string   // already canonicalised by the caller
	Enabled []string // "<name>@<marketplace>"
}

// Detector holds the injected environment. ClaudeDir is the ~/.claude root.
type Detector struct {
	ClaudeDir string
	Runner    Runner
}

// Scan returns findings grouped by rule — every rule in Rules is present as a
// key (possibly with an empty slice) so the caller can Sync all of them and
// let stale rows resolve.
//
// A detector failure short-circuits: the result carries ONLY
// RuleDetectorUnavailable, and every other rule maps to nil rather than an
// empty slice, so the caller can tell "nothing found" from "could not look".
func (d *Detector) Scan(ctx context.Context, projects []Project) map[string][]findings.Item {
	out, err := d.Runner.Run(ctx, "", "plugin", "list", "--json")
	if err != nil {
		return unavailable(fmt.Sprintf("cannot run the claude CLI: %v — plugin drift is NOT being detected", err))
	}
	var parsed listOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return unavailable(fmt.Sprintf("cannot parse `claude plugin list --json`: %v — plugin drift is NOT being detected", err))
	}

	res := map[string][]findings.Item{}
	for _, r := range Rules {
		res[r] = []findings.Item{}
	}

	for _, p := range projects {
		for _, id := range p.Enabled {
			name, mkt := splitID(id)
			inst, ok := resolveFor(parsed.Installed, id, p.Path)
			target := Target(id, p.Path)
			if !ok {
				res[RuleEnabledNotInstalled] = append(res[RuleEnabledNotInstalled], findings.Item{
					Target:   target,
					Severity: "error",
					Message:  enabledNotInstalledMessage(id, parsed.Installed),
				})
				continue
			}
			if v := d.catalogVersion(mkt, name); v != "" && versionBehind(inst.Version, v) {
				res[RuleVersionBehind] = append(res[RuleVersionBehind], findings.Item{
					Target:   target,
					Severity: "warn",
					Message:  fmt.Sprintf("installed %s, marketplace has %s — run update to pick it up", inst.Version, v),
				})
			}
			if reason := orphanReason(inst.InstallPath); reason != "" {
				res[RuleCacheOrphaned] = append(res[RuleCacheOrphaned], findings.Item{
					Target: target, Severity: "warn", Message: reason,
				})
			}
			for _, n := range inst.Notes {
				res[RuleNote] = append(res[RuleNote], findings.Item{
					Target: target, Severity: "info", Message: n,
				})
			}
		}
	}
	return res
}

func unavailable(msg string) map[string][]findings.Item {
	res := map[string][]findings.Item{}
	for _, r := range Rules {
		res[r] = nil // nil ⇒ "not evaluated"; the caller must NOT resolve these
	}
	res[RuleDetectorUnavailable] = []findings.Item{{
		Target: detectorTarget, Severity: "error", Message: msg,
	}}
	return res
}

// Target encodes the project dimension the findings table lacks, extending the
// documented convention (agent:12 | skill:3 | claude_md:<path>).
func Target(id, projectPath string) string { return "plugin:" + id + "|" + projectPath }

// ParseTarget is the inverse of Target. This package owns the wire format, so
// every consumer (API, insights, session-start hook) calls this rather than
// re-splitting the string — two copies of a format is how they drift apart.
// The detector's own machine-wide target has no "|" and returns ok == false.
func ParseTarget(target string) (id, projectPath string, ok bool) {
	rest, found := strings.CutPrefix(target, "plugin:")
	if !found {
		return "", "", false
	}
	id, projectPath, found = strings.Cut(rest, "|")
	return id, projectPath, found
}

func splitID(id string) (name, marketplace string) {
	name, marketplace, _ = strings.Cut(id, "@")
	return name, marketplace
}

// resolveFor implements the availability rule: an installed entry counts for
// this project when it is user-scoped, or project-scoped with a matching
// projectPath. Caller-supplied projectPath must already be canonicalised.
func resolveFor(installed []Installed, id, projectPath string) (Installed, bool) {
	for _, in := range installed {
		if in.ID != id {
			continue
		}
		if in.Scope == "user" {
			return in, true
		}
		if in.Scope == "project" && sameDir(in.ProjectPath, projectPath) {
			return in, true
		}
	}
	return Installed{}, false
}

// sameDir compares two directory paths after symlink resolution — on macOS the
// same directory is reachable as /Volumes/... and /private/var/..., and a raw
// string compare would report every project-scoped plugin as missing.
func sameDir(a, b string) bool {
	if a == b {
		return true
	}
	ra, erra := filepath.EvalSymlinks(a)
	rb, errb := filepath.EvalSymlinks(b)
	return erra == nil && errb == nil && ra == rb
}

// enabledNotInstalledMessage names the scopes the plugin IS installed for, so
// the reader can see "installed, but for another project" at a glance.
func enabledNotInstalledMessage(id string, installed []Installed) string {
	var elsewhere []string
	for _, in := range installed {
		if in.ID == id && in.Scope == "project" && in.ProjectPath != "" {
			elsewhere = append(elsewhere, in.ProjectPath)
		}
	}
	if len(elsewhere) == 0 {
		return "enabled in settings.json but not installed on this machine — run install"
	}
	sort.Strings(elsewhere)
	return "enabled here, but installed only for " + strings.Join(elsewhere, ", ")
}

func (d *Detector) catalogVersion(marketplaceName, pluginName string) string {
	cat, err := marketplace.Read(d.ClaudeDir, marketplaceName)
	if err != nil {
		return ""
	}
	for _, p := range cat.Plugins {
		if p.Name == pluginName {
			return marketplace.PluginVersion(d.ClaudeDir, marketplaceName, p)
		}
	}
	return ""
}

// orphanReason returns "" when the install path looks live.
func orphanReason(installPath string) string {
	if installPath == "" {
		return ""
	}
	if _, err := os.Stat(installPath); err != nil {
		return "install path no longer exists: " + installPath
	}
	if _, err := os.Stat(filepath.Join(installPath, ".orphaned_at")); err == nil {
		return "cache copy was reclaimed (.orphaned_at present): " + installPath
	}
	return ""
}

// versionBehind reports whether installed < catalog by dotted numeric
// comparison. Non-numeric or empty versions ("unknown") are incomparable and
// never report behind — a false "up to date" is better than a false alarm the
// user cannot act on.
func versionBehind(installed, catalog string) bool {
	ip, iok := parseVersion(installed)
	cp, cok := parseVersion(catalog)
	if !iok || !cok {
		return false
	}
	for i := 0; i < 3; i++ {
		if ip[i] != cp[i] {
			return ip[i] < cp[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.SplitN(strings.TrimPrefix(v, "v"), ".", 4)
	if len(parts) < 2 {
		return out, false
	}
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
```

### 2.4 The exec runner

Create `tools/swarmery/internal/plugindrift/runner.go`:

```go
package plugindrift

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// execTimeout bounds one CLI call. `claude plugin list --json` measures ~300 ms
// on a warm machine; 20 s is a stall guard, not a budget.
const execTimeout = 20 * time.Second

// ExecRunner runs the real claude binary.
type ExecRunner struct{ Bin string }

func (r ExecRunner) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, execTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.Bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("%s %v: %w: %s", r.Bin, args, err, truncate(string(ee.Stderr), 400))
		}
		return nil, fmt.Errorf("%s %v: %w", r.Bin, args, err)
	}
	return out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ResolveBin finds the claude binary. The daemon runs under launchd with a
// stripped PATH, so PATH lookup alone is not enough — see the risk table in
// the plan README. An explicit flag value always wins.
func ResolveBin(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("claude binary %q: %w", explicit, err)
		}
		return explicit, nil
	}
	if p, err := exec.LookPath("claude"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	for _, cand := range []string{
		filepath.Join(home, ".local", "bin", "claude"),
		"/opt/homebrew/bin/claude",
		"/usr/local/bin/claude",
	} {
		if cand == "" {
			continue
		}
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
	}
	return "", fmt.Errorf("claude binary not found in PATH, ~/.local/bin, /opt/homebrew/bin or /usr/local/bin")
}
```

Note: `runner.go` uses `errors.As`, so its import block needs `"errors"` alongside the listed imports.

## Agent prompt

> Repo: `/Volumes/Work/swarmery`, branch `feat/plugin-drift-visibility` (create off `dev` if absent). All work under `tools/swarmery/`. Module path is `github.com/atretyak1985/swarmery/tools/swarmery`.
>
> Read first:
> - `tools/swarmery/internal/marketplace/marketplace.go` — the whole file (57 lines); note the comment at lines 15-17 explaining why per-pack versions are not in the manifest
> - `tools/swarmery/internal/projectscan/projectscan.go:56-90` — `ReadPluginState` and `settingsShape`
> - `~/.claude/plugins/marketplaces/swarmery/.claude-plugin/marketplace.json` — real catalogue entries carry `"source": "./plugins/<name>"`
> - The "Design" section of this document — it contains the complete code for every file.
>
> Build it test-first: write the test, watch it fail, then add the implementation.
>
> Tasks:
> 1. Add `ReadEnabledPlugins` to `internal/projectscan/projectscan.go` exactly as specified in §2.1. Add a test asserting it returns ids from **all** marketplaces (fixture settings.json with `{"enabledPlugins": {"core@swarmery": true, "superpowers@claude-plugins-official": true, "web-pack@swarmery": false}}` yields exactly `["core@swarmery", "superpowers@claude-plugins-official"]`), and returns `(nil, nil)` for a missing and for a malformed file.
> 2. Add `Source` to `marketplace.Plugin` and the `PluginVersion` function per §2.2. Test it against a fixture clone tree built in `t.TempDir()`: `plugins/marketplaces/testmkt/.claude-plugin/marketplace.json` plus `plugins/marketplaces/testmkt/plugins/core/.claude-plugin/plugin.json` with `{"version":"2.4.0"}` → returns `"2.4.0"`; a pack whose source directory is absent → returns `""` with no error.
> 3. Create `internal/plugindrift/plugindrift.go` and `internal/plugindrift/runner.go` exactly as specified in §2.3 and §2.4.
> 4. Write `internal/plugindrift/plugindrift_test.go` with a stub Runner returning a canned JSON payload. Required cases, all table-driven where natural:
>    - **The incident (regression test):** enabled `core@swarmery`; installed[] holds one entry `{"id":"core@swarmery","scope":"project","projectPath":"/other/project","version":"1.2.0"}`; project path is `/my/project` → exactly one `plugin_enabled_not_installed` finding at severity `error`, whose message contains `/other/project`.
>    - User-scoped install resolves: same but `"scope":"user"` → no `plugin_enabled_not_installed` finding.
>    - Project-scoped install with a matching path resolves → no finding.
>    - Version behind: installed `2.2.0`, catalogue `plugin.json` `2.4.0` → one `plugin_version_behind` at `warn`. Installed `2.4.0` vs catalogue `2.4.0` → none. Installed version `"unknown"` → none.
>    - Orphaned: `installPath` pointing at a temp dir containing `.orphaned_at` → one `plugin_cache_orphaned` at `warn`; `installPath` pointing at a path that does not exist → also one finding, with the "no longer exists" message.
>    - Notes passthrough: an installed entry with `"notes":["…"]` → one `plugin_note` at `info`.
>    - **Detector unavailable (both variants):** a Runner returning an error, and a Runner returning `[]byte("not json")` → in each case the result has exactly one item under `plugin_detector_unavailable` at severity `error`, and **every other rule key maps to nil, not to an empty slice**. Assert the nil explicitly — phase 3 depends on this to avoid resolving real findings when detection could not run.
>    - `versionBehind` unit table: `("1.2.0","2.4.0")=true`, `("2.4.0","2.4.0")=false`, `("2.5.0","2.4.0")=false`, `("unknown","2.4.0")=false`, `("2.4","2.4.1")=true`.
>    - `Target` / `ParseTarget` round-trip, including a project path that itself contains no `|`, and `ParseTarget("plugin:detector")` → `ok == false`.
> 5. Verify: `cd tools/swarmery && make test` and `go test ./internal/plugindrift/ -cover` (must be ≥ 70%).
> 6. Commit: `feat(swarmery): plugin drift detector package`
>
> Do NOT wire anything into the daemon, the API, or the web app — that is phase 3 and later. Do not add a database migration; this package does not touch the DB at all.
>
> Report back: the test output, the coverage number, and the exact list of files created or modified.

## Acceptance criteria

- [x] `projectscan.ReadEnabledPlugins` returns ids across all marketplaces and tolerates missing/malformed settings.
- [x] `marketplace.Plugin` has `Source`; `marketplace.PluginVersion` reads a pack version from a fixture clone.
- [x] `internal/plugindrift` compiles with no dependency on `net/http`, `internal/api`, or `internal/store`.
- [x] The incident case is covered by a named regression test and passes.
- [x] `Target` / `ParseTarget` round-trip, and `ParseTarget` returns `ok == false` for a target with no `|`.
- [x] Both detector-unavailable variants assert that non-`plugin_detector_unavailable` rules map to **nil**.
- [x] `go test ./internal/plugindrift/ -cover` ≥ 70%; `make test` green.
- [x] No test in the suite invokes the real `claude` binary (grep the test file for `ExecRunner` — it must not appear).
