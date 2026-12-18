# Phase 1 — Extract the findings lifecycle into `internal/findings`

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (work in `tools/swarmery/`) |
| **Branch** | `feat/plugin-drift-visibility` (off `dev`) |
| **Depends on** | — |
| **Estimate** | ~1 h |

## Objective

Make the `config_lint_findings` active/resolved lifecycle reusable by a second writer, **without changing any behaviour**. Pure refactor: `internal/sysscan/lint_test.go` and `internal/sysscan/sysscan_test.go` must pass untouched.

## Design

Two pieces of logic currently live on `*sysscan.Scanner`:

- `upsertFinding(target, rule, severity, message)` — `internal/sysscan/registry.go:337-354`: refresh the single active row in place, or INSERT if none.
- `resolveStaleFindings(rule, keep)` — `internal/sysscan/lint.go:163-193`: close every active row of one rule whose target was not re-detected.

Together they implement the contract documented at `internal/sysscan/lint.go:12-19`. Extract them into a package that owns nothing else.

### Create `tools/swarmery/internal/findings/findings.go`

```go
// Package findings owns the config_lint_findings lifecycle: for one rule, the
// single active row per target is refreshed in place while the rule keeps
// firing; a target that stops firing gets resolved_at; a target that fires
// again after a resolve INSERTs a new row, so history is preserved.
//
// Sync is per rule, so writers with disjoint rule sets never touch each
// other's rows — that is what lets sysscan (registry lint rules) and
// plugindrift (plugin_* rules) share one table.
package findings

import (
	"database/sql"
	"errors"
	"time"
)

// Item is one detected violation, ready for its row.
type Item struct {
	Target   string
	Severity string // info | warn | error
	Message  string
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// Upsert refreshes the active row for (target, rule) or INSERTs one.
func Upsert(db *sql.DB, target, rule, severity, message string) error {
	var id int64
	err := db.QueryRow(
		`SELECT id FROM config_lint_findings WHERE target = ? AND rule = ? AND resolved_at IS NULL`,
		target, rule).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = db.Exec(
			`INSERT INTO config_lint_findings (target, rule, severity, message, detected_at)
			 VALUES (?, ?, ?, ?, ?)`, target, rule, severity, message, now())
		return err
	}
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE config_lint_findings SET severity = ?, message = ? WHERE id = ?`,
		severity, message, id)
	return err
}

// Resolve closes the active row for (target, rule), if any.
func Resolve(db *sql.DB, target, rule string) error {
	_, err := db.Exec(
		`UPDATE config_lint_findings SET resolved_at = ? WHERE target = ? AND rule = ? AND resolved_at IS NULL`,
		now(), target, rule)
	return err
}

// Sync upserts every item of one rule and resolves that rule's active rows
// whose target was not re-detected. An empty items slice therefore resolves
// every active row of the rule. Returns (detected, resolved).
func Sync(db *sql.DB, rule string, items []Item) (int, int, error) {
	keep := make(map[string]bool, len(items))
	for _, it := range items {
		if err := Upsert(db, it.Target, rule, it.Severity, it.Message); err != nil {
			return 0, 0, err
		}
		keep[it.Target] = true
	}
	resolved, err := resolveStale(db, rule, keep)
	if err != nil {
		return len(items), 0, err
	}
	return len(items), resolved, nil
}

func resolveStale(db *sql.DB, rule string, keep map[string]bool) (int, error) {
	rows, err := db.Query(
		`SELECT id, target FROM config_lint_findings WHERE rule = ? AND resolved_at IS NULL`, rule)
	if err != nil {
		return 0, err
	}
	var stale []int64
	for rows.Next() {
		var id int64
		var target string
		if err := rows.Scan(&id, &target); err != nil {
			rows.Close()
			return 0, err
		}
		if !keep[target] {
			stale = append(stale, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	ts := now()
	for _, id := range stale {
		if _, err := db.Exec(
			`UPDATE config_lint_findings SET resolved_at = ? WHERE id = ?`, ts, id); err != nil {
			return 0, err
		}
	}
	return len(stale), nil
}
```

### Rewire `sysscan` as a caller

`internal/sysscan/registry.go:337-354` — replace the body, keep the method so the scanner's `parse_error` path is untouched:

```go
func (s *Scanner) upsertFinding(target, rule, severity, message string) error {
	return findings.Upsert(s.db, target, rule, severity, message)
}
```

`internal/sysscan/registry.go:358-363` — same for `resolveFinding`:

```go
func (s *Scanner) resolveFinding(target, rule string) error {
	return findings.Resolve(s.db, target, rule)
}
```

`internal/sysscan/lint.go:142-157` — the per-rule loop becomes:

```go
	for _, rule := range linterRules {
		lf := byRule[rule]
		items := make([]findings.Item, 0, len(lf))
		for _, f := range lf {
			items = append(items, findings.Item{Target: f.target, Severity: f.severity, Message: f.message})
		}
		detected, resolved, err := findings.Sync(s.db, rule, items)
		if err != nil {
			return st, fmt.Errorf("lint %s: %w", rule, err)
		}
		st.PerRule[rule] = detected
		st.Resolved += resolved
	}
```

Then delete `resolveStaleFindings` from `internal/sysscan/lint.go:163-193` — it has no remaining caller.

`nowRFC3339` at `internal/sysscan/sysscan.go:147` stays: it has other callers in the scanner.

## Agent prompt

> Repo: `/Volumes/Work/swarmery`, branch `feat/plugin-drift-visibility` (create it off `dev` if it does not exist). All work is under `tools/swarmery/`.
>
> Read first:
> - `tools/swarmery/internal/sysscan/lint.go` — especially the package comment (lines 1-19, the lifecycle contract) and `Lint` (lines 119-159)
> - `tools/swarmery/internal/sysscan/registry.go:337-363` — `upsertFinding` / `resolveFinding`
> - `tools/swarmery/internal/store/migrations/0001_init.sql:86-94` — the `config_lint_findings` schema
>
> This is a **pure refactor**. No behaviour may change. The existing `internal/sysscan` tests are the contract.
>
> Tasks:
> 1. Run `cd tools/swarmery && go test ./internal/sysscan/...` and record that it passes — this is your baseline.
> 2. Create `tools/swarmery/internal/findings/findings.go` exactly as specified in the "Design" section of this document (`Item`, `Upsert`, `Resolve`, `Sync`, unexported `resolveStale`).
> 3. Write `tools/swarmery/internal/findings/findings_test.go` covering, against an in-memory SQLite DB migrated with the project's normal test helper (copy the setup style from `internal/sysscan/lint_test.go`): (a) `Upsert` INSERTs when no active row exists; (b) a second `Upsert` for the same (target, rule) updates in place and does NOT create a second row; (c) `Sync` with an item set that omits a previously active target sets `resolved_at` on it; (d) `Sync` with an empty slice resolves every active row of that rule and leaves other rules untouched; (e) after a resolve, `Sync` re-detecting the same target INSERTs a NEW row so history is preserved (two rows total, one resolved, one active).
> 4. Rewire `internal/sysscan/registry.go` and `internal/sysscan/lint.go` to delegate, exactly as shown in the "Design" section. Delete `resolveStaleFindings` from `lint.go`.
> 5. Verify: `cd tools/swarmery && make test`. Every pre-existing `internal/sysscan` test must still pass **without being edited** — if you find yourself editing a sysscan test, stop: the refactor changed behaviour and is wrong.
> 6. Commit: `refactor(swarmery): extract config_lint_findings lifecycle into internal/findings`
>
> Report back: the baseline and final `go test ./internal/sysscan/...` output, the list of files changed, and confirmation that no sysscan test file was modified.

## Acceptance criteria

- [x] `tools/swarmery/internal/findings/findings.go` exists and exports `Item`, `Upsert`, `Resolve`, `Sync`.
- [x] `internal/sysscan/lint.go` no longer contains `resolveStaleFindings`; the per-rule loop calls `findings.Sync`.
- [x] `internal/sysscan/registry.go` `upsertFinding` / `resolveFinding` are one-line delegations.
- [x] `git diff --stat` shows **zero** changes to any `internal/sysscan/*_test.go` file.
- [x] `cd tools/swarmery && make test` passes.
- [x] `go test ./internal/findings/ -cover` reports ≥ 70% statement coverage (80.5%).
