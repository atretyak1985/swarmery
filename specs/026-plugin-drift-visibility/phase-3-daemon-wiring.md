# Phase 3 — Daemon wiring: ticker, `--claude-bin`, persistence

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (work in `tools/swarmery/`) |
| **Branch** | `feat/plugin-drift-visibility` |
| **Depends on** | Phase 1 (`internal/findings`), Phase 2 (`internal/plugindrift`) |
| **Estimate** | ~2 h |

## Objective

Run the detector on a schedule and persist its output through the shared lifecycle, so every later surface is a plain read of `config_lint_findings`.

## Design

### 3.1 The nil-versus-empty contract

Phase 2 makes `Scan` return `nil` for rules it could not evaluate and `[]findings.Item{}` for rules it evaluated and found clean. The persistence step **must** honour that:

- `nil` → skip the rule entirely. Existing active rows stay active.
- `[]` → `findings.Sync(db, rule, nil)` → every active row of that rule resolves.

Getting this backwards would resolve every real drift finding the moment the `claude` binary goes missing — the dashboard would flip to green precisely when the detector went blind.

### 3.2 Create `tools/swarmery/internal/plugindrift/ticker.go`

```go
package plugindrift

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/findings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/projectscan"
)

// DefaultInterval is the drift-scan period. Drift changes only when a
// marketplace is pulled or a cache GC runs, so minutes are plenty.
const DefaultInterval = 5 * time.Minute

// Ticker runs periodic drift passes. OnNewError fires once per newly INSERTed
// error-severity finding — the hook the webhook event hangs off in phase 6.
type Ticker struct {
	DB        *sql.DB
	Detector  *Detector
	Interval  time.Duration
	OnNewError func(target, rule, message string)
}

// Run scans once immediately, then on every tick, until ctx is cancelled.
func (t *Ticker) Run(ctx context.Context) {
	iv := t.Interval
	if iv <= 0 {
		iv = DefaultInterval
	}
	t.Once(ctx)
	tick := time.NewTicker(iv)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			t.Once(ctx)
		}
	}
}

// Once runs a single pass: enumerate projects, scan, persist.
func (t *Ticker) Once(ctx context.Context) {
	projects, err := loadProjects(t.DB)
	if err != nil {
		log.Printf("plugindrift: load projects: %v", err)
		return
	}
	byRule := t.Detector.Scan(ctx, projects)
	for _, rule := range Rules {
		items, evaluated := byRule[rule]
		if !evaluated || items == nil {
			continue // detector could not evaluate this rule — leave rows alone
		}
		before := t.activeTargets(rule)
		if _, _, err := findings.Sync(t.DB, rule, items); err != nil {
			log.Printf("plugindrift: sync %s: %v", rule, err)
			continue
		}
		if t.OnNewError != nil {
			for _, it := range items {
				if it.Severity == "error" && !before[it.Target] {
					t.OnNewError(it.Target, rule, it.Message)
				}
			}
		}
	}
}

// activeTargets snapshots the rule's open targets before the sync, so a
// refreshed-in-place row is not mistaken for a new one.
func (t *Ticker) activeTargets(rule string) map[string]bool {
	out := map[string]bool{}
	rows, err := t.DB.Query(
		`SELECT target FROM config_lint_findings WHERE rule = ? AND resolved_at IS NULL`, rule)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err == nil {
			out[target] = true
		}
	}
	return out
}

// loadProjects reads every registered project and the plugin ids its
// settings.json enables. Projects that enable nothing are skipped.
func loadProjects(db *sql.DB) ([]Project, error) {
	rows, err := db.Query(`SELECT path FROM projects WHERE path <> '' ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		ids, _ := projectscan.ReadEnabledPlugins(path)
		if len(ids) == 0 {
			continue
		}
		out = append(out, Project{Path: path, Enabled: ids})
	}
	return out, rows.Err()
}
```

Project paths in the `projects` table are already the canonical ones — `ingest.CanonicalProjectPath` (`internal/ingest/ingest.go:1211`) is applied at attribution time, so rows hold registered project roots. The remaining `/Volumes` vs `/private` mismatch against `installed[].projectPath` is handled inside `sameDir` (phase 2).

### 3.3 Wire into `cmd/swarmery/main.go`

Next to the other serve flags (the `--notify-*` block is around line 732):

```go
	claudeBin := fs.String("claude-bin", envOr("SWARMERY_CLAUDE_BIN", ""),
		"path to the claude CLI used for plugin drift detection (default: PATH, then ~/.local/bin, /opt/homebrew/bin, /usr/local/bin)")
	driftInterval := fs.Duration("plugin-drift-interval", plugindrift.DefaultInterval,
		"plugin drift scan interval (0 disables the scanner)")
```

And after the procwatch ticker block (`cmd/swarmery/main.go:864-875`):

```go
	// plugin drift — enabled-but-not-installed / version-behind / orphaned
	// plugins, persisted into config_lint_findings under the plugin_* rules.
	if *driftInterval > 0 {
		bin, berr := plugindrift.ResolveBin(*claudeBin)
		dt := &plugindrift.Ticker{
			DB:       db,
			Detector: &plugindrift.Detector{ClaudeDir: sysCfg.ClaudeDir, Runner: plugindrift.ExecRunner{Bin: bin}},
			Interval: *driftInterval,
		}
		if berr != nil {
			// Record the blindness instead of scanning with a broken binary:
			// a silent no-op here would render as "no drift" in every surface.
			plugindrift.RecordUnavailable(db, berr)
			log.Printf("swarmery plugin-drift scanner DISABLED: %v", berr)
		} else {
			go dt.Run(context.Background())
			log.Printf("swarmery plugin-drift scanner started (interval %s, claude %s)", *driftInterval, bin)
		}
	}
```

Add to `internal/plugindrift/ticker.go`:

```go
// RecordUnavailable writes the detector-unavailable finding directly, for the
// startup path where no Detector could be constructed at all.
func RecordUnavailable(db *sql.DB, cause error) {
	msg := "plugin drift detection is not running: " + cause.Error()
	if err := findings.Upsert(db, detectorTarget, RuleDetectorUnavailable, "error", msg); err != nil {
		log.Printf("plugindrift: record unavailable: %v", err)
	}
}
```

`sysCfg.ClaudeDir` is the already-resolved `~/.claude` used by the system scanner (`cmd/swarmery/main.go:474`), so drift detection and the registry scanner always agree on which Claude install they are describing.

## Agent prompt

> Repo: `/Volumes/Work/swarmery`, branch `feat/plugin-drift-visibility`. Work under `tools/swarmery/`.
>
> Phases 1 and 2 must already be merged into this branch — confirm `internal/findings/findings.go` and `internal/plugindrift/plugindrift.go` exist before starting.
>
> Read first:
> - `tools/swarmery/internal/plugindrift/plugindrift.go` — in particular the doc comment on `Scan` about nil-versus-empty
> - `tools/swarmery/cmd/swarmery/main.go:860-880` — the procwatch ticker, the wiring pattern to copy
> - `tools/swarmery/cmd/swarmery/main.go:725-745` — the serve flag block, for flag style and `envOr`
> - `tools/swarmery/cmd/swarmery/main.go:472-480` — `sysscanFlags`, source of `sysCfg.ClaudeDir`
>
> Tasks:
> 1. Create `internal/plugindrift/ticker.go` exactly as specified in §3.2 and §3.3 of this document (`Ticker`, `Run`, `Once`, `activeTargets`, `loadProjects`, `RecordUnavailable`).
> 2. Write `internal/plugindrift/ticker_test.go` against an in-memory migrated DB (copy the DB setup style from `internal/sysscan/lint_test.go`), with a stub Runner. Required cases:
>    - A pass over a project whose settings enable a plugin that resolves to nothing INSERTs one active `plugin_enabled_not_installed` row.
>    - A second identical pass leaves exactly **one** row (refresh in place, not a duplicate) and does **not** fire `OnNewError` a second time.
>    - A pass where the plugin now resolves sets `resolved_at` on that row.
>    - **The blindness test:** seed one active `plugin_enabled_not_installed` row, then run a pass with a Runner that returns an error. Assert the seeded row is **still active** (`resolved_at IS NULL`) and that a new active `plugin_detector_unavailable` row exists. This is the single most important test in the phase.
>    - Recovery: after the blindness pass, a healthy pass resolves the `plugin_detector_unavailable` row.
>    - `OnNewError` fires exactly once per newly inserted error finding, with the target, rule and message.
>    - `loadProjects` skips projects whose settings.json enables nothing.
> 3. Add the `--claude-bin` and `--plugin-drift-interval` flags and the ticker wiring to `cmd/swarmery/main.go` per §3.3.
> 4. Add a `ResolveBin` test: an explicit path that exists is returned as-is; an explicit path that does not exist returns an error mentioning the path.
> 5. Verify: `cd tools/swarmery && make test`, then `make build`, then run `./swarmery serve --help` and confirm both new flags appear with their help text.
> 6. Manual check on this machine — start the daemon and confirm the log line `swarmery plugin-drift scanner started`, then:
>    `sqlite3 <db> "SELECT rule, severity, target, message FROM config_lint_findings WHERE rule LIKE 'plugin\_%' ESCAPE '\' AND resolved_at IS NULL;"`
>    A row for `plugin:core@swarmery|/Volumes/Work/swarmery` at severity `error` is the expected real-world result — this machine currently has that exact drift. Paste the output in your report.
> 7. Commit: `feat(swarmery): periodic plugin drift scan persisted to config_lint_findings`
>
> Do not touch the API handlers, the web app, or `internal/notify` — those are phases 4-6. `OnNewError` stays unset in main.go for now; phase 6 fills it in.
>
> Report back: test output, `serve --help` excerpt showing the flags, and the sqlite3 query result.

## Acceptance criteria

- [x] `internal/plugindrift/ticker.go` exists with `Ticker.Run`, `Ticker.Once`, `RecordUnavailable`.
- [x] The blindness test passes: a failing Runner leaves pre-existing findings active and adds `plugin_detector_unavailable`.
- [x] Recovery test passes: a healthy pass resolves `plugin_detector_unavailable`.
- [x] `OnNewError` fires once per new error finding and not on refresh.
- [x] `./swarmery serve --help` lists `-claude-bin` and `-plugin-drift-interval`.
- [x] On this machine the daemon logs `plugin-drift scanner started` and the sqlite3 query returns an active `error` row for `plugin:core@swarmery|/Volumes/Work/swarmery`.
- [x] `make test` green; `go test ./internal/plugindrift/ -cover` = 82.4%.
