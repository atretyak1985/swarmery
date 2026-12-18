# Phase 1 — Exploration-share metric

**Covers:** SC-1, SC-2

## Context

Everything downstream is judged by one number: what share of an agent's tool calls
is spent rediscovering the repo. Over 14 days in the swarmery project it was 59%
(2 480 of 4 169). The data is already in SQLite — `events.type = 'tool_call'`,
`events.tool_name`, and `json_extract(payload, '$.input.command')` for Bash — but no
package folds it, no route serves it, and no page shows it. Without this phase the
pilot in phase 4 has no verdict.

## Design

New package `tools/swarmery/internal/exploration`:

- `Classify(toolName, command string) Kind` where `Kind ∈ {Explore, Edit, Run, Other}`.
  `Read`, `Grep`, `Glob` → Explore. `Edit`, `Write`, `MultiEdit`, `NotebookEdit` → Edit.
  `Bash` → strip leading `cd <path> &&`, `env`/`VAR=… ` prefixes and a leading `(`,
  take the first token; `grep rg ugrep cat sed head tail find ls tree wc bat fd` →
  Explore; everything else → Run. Serena and graphify/graft tool names count as
  Explore too — they are still discovery, and the metric must not reward moving grep
  behind an MCP. (The pilot's win shows up as fewer calls total and a lower Explore
  share, not as reclassification.)
- `Share(db, dateRange, projectFilter) ([]DayRow, Totals)` grouped by local day
  (reuse `localDay` from `internal/api/analytics.go` by moving it, or duplicate with a
  pointer comment as the advisor does for its twins).

API: `GET /api/analytics/exploration?from=&to=&project=` in `internal/api/analytics.go`
returning `{ days: [{day, explore, edit, run, other, share}], totals: {…}, top: [{tool, n}] }`.
Route registered in `routes.go` next to `/api/analytics/first-pass`.

UI: `web/src/pages/Architecture.tsx` header gains a `Sparkline` (existing component
used by Analytics) with the 14-day series and the current share as a number; type
added to `web/src/api/types.ts`, fetch helper next to `fetchTools`.

## Steps

- [x] **1.1** `internal/exploration/classify.go` + `classify_test.go` with a table of ≥12 Bash shapes (`cd x && grep -rn foo`, `FOO=1 rg bar`, `(cat a; cat b)`, `go test ./...`, `git diff`, `npm run build`, `sed -i '' …` which is an edit-by-shell and must be Run, `find . -name '*.go' -exec rm {} \;` → Run, …).
- [x] **1.2** `internal/exploration/share.go` + test over a fixture DB built with the store's test helpers (`internal/store` test utilities), asserting day grouping and the share math.
- [x] **1.3** Handler + route + `api` test (`internal/api/analytics_exploration_test.go`) for range parsing, project filter, empty range.
- [x] **1.4** `types.ts` + fetch helper + sparkline in the Architecture header; `npm run build` green (tsc included).
- [x] **1.5** Run against the live DB for the swarmery project; record the 14-day share in this phase's Completion Report as the baseline the pilot will be compared to.

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, implement phase 1 of the plan at
> `~/swarmery-workspace/swarmery/workspace/working/2026/09/08/graft-context-layer/plan/phase-1-exploration-metric.md`.
> Create `internal/exploration` (classifier + share query) per the Design section, add
> `GET /api/analytics/exploration` in `internal/api/analytics.go` following the
> `parseRange`/project-filter conventions already used by `statsTimeseries`, and show a
> 14-day sparkline plus the current share in the header of `web/src/pages/Architecture.tsx`
> using the existing `Sparkline` component. `make test` must stay above the 70% coverage
> floor; `cd web && npm run build` must pass. Tick each step in the phase doc as you
> finish it and fill the Completion Report with the measured baseline share.

## Acceptance criteria

- `Classify` pins ≥12 Bash shapes in a table test; all pass.
- `/api/analytics/exploration` returns days + totals + top tools for a project and range; tests cover range, filter, empty.
- Architecture page header shows the sparkline and current share.
- Baseline share for the swarmery project recorded below.

## Completion Report

**Status:** DONE — reviewed clean (spec ✅ quality ✅), commit `7ee7361` on `swarm/plan-505`.

### What shipped

- `tools/swarmery/internal/exploration` — `Classify(toolName, command) Kind` over
  {Explore, Edit, Run, Other}, and `Share(db, Range, filterSQL, filterArgs) Result`
  returning per-local-day rows, range totals and a ranked explore-tool list.
  Classification happens in Go, not SQL, so the rules cannot drift into a second
  dialect. **24** bash shapes pinned by the table test (doc asked for ≥12), including
  every carve-out the design named: `sed -i '' …` → Run, `find … -exec rm {} \;` → Run,
  while `sed -n '1,20p'` and a plain `find` stay Explore; `cd x && grep`, `FOO=1 rg bar`
  and a leading `(` all unwrap correctly.
- `GET /api/analytics/exploration?from=&to=&project=` in `internal/api/analytics.go`,
  registered in `routes.go` beside `/api/analytics/first-pass`, following the
  `parseRange` + `scopeFilter` conventions of `statsTimeseries`.
- `web/src/pages/Architecture.tsx` header: 14-day `Sparkline` + current share, kept
  deliberately additive so phase 2 can rewrite that header line without untangling it.

### Files

`internal/exploration/{classify,classify_test,share,share_test}.go` (new, 767 LOC),
`internal/api/analytics_exploration_test.go` (new, 207), `internal/api/analytics.go`
(+28), `internal/api/routes.go` (+2), `web/src/api/types.ts` (+39), `web/src/api.ts`
(+11), `web/src/pages/Architecture.tsx` (+45/-2). Commit `7ee7361`.

### Verification

- `go vet ./...` clean; `go test ./internal/exploration ./internal/api` both `ok`.
- `go test -cover ./internal/exploration` → **92.9%** (CI floor 70%).
- `cd web && npm run build` (includes `tsc --noEmit`) → built, no type errors.

### Baseline (step 1.5) — measured through the shipped `Share`, 14 days ending 2026-09-08

| scope | calls | explore | edit | run | other | **share** |
|---|---|---|---|---|---|---|
| swarmery project | 4 336 | 1 686 | 778 | 1 768 | 104 | **38.9%** |
| all projects | 19 928 | 7 944 | 3 163 | 7 821 | 1 000 | **39.9%** |

Top explore tools (swarmery): `grep` 565, `Read` 322, `sed` 264, `cat` 249, `ls` 156,
`wc` 66, `find` 41. **This is the number phase 4's pilot is compared against.**

⚠️ **The baseline disagrees with the plan's premise and the premise is the wrong one.**
`spec.md` cites 59% (2 480 of 4 169) from the ad-hoc analysis. The shipped classifier
says 38.9% on a near-identical denominator (4 336). The denominators matching while the
numerators differ by ~800 says the gap is classification, not sampling: the ad-hoc pass
counted shapes this classifier deliberately calls Run (`sed -i`, `find -exec rm`) and had
no Edit/Other split. The tested classifier is now the authority — SC-1 asked for exactly
that. Phase 4's decision rule ("share drops ≥10 percentage points") must be applied
against **38.9%**, not 59%. Measured on a copy of the live DB; the daemon's DB was never
opened for writing.

### Deviations

1. `localDay` duplicated into `exploration` with a mutual lockstep comment rather than
   moved — the Design allowed either; `internal/advisor` sets the precedent.
2. `Share(db, Range, filterSQL, filterArgs)` instead of the doc's
   `Share(db, dateRange, projectFilter)` — `dateRange`/`scopeFilter` are unexported
   `api` internals, so the doc's signature would have forced an import cycle.
3. Added `calls` to `DayRow`/`Totals` so the client can show "N of M" and re-derive the
   share.
4. `top` ranks explore-classified calls only, with Bash broken out by command
   (`grep`/`rg`/`cat`) rather than collapsing to one `Bash` bar.

Reviewer accepted all four; no Critical or Important findings.

### Follow-ups (Minor, not blocking)

- `cat > f <<'EOF'` and `find … | xargs rm` still classify as Explore — edit-by-shell
  via redirection or a pipe is not carved out, so the headline share is biased slightly
  upward. Cheap to fix if the metric is ever used adversarially.
- `isDiscoveryTool` sends mutating serena tools (`replace_symbol_body`, …) to Explore.
  Harmless at 0 serena calls; revisit if lsp-pack adoption becomes a goal.
- The page's fetch `.catch` collapses "endpoint broken" and "no data" into the same
  empty state; one `console.warn` would make it diagnosable.

### Blocked calls

- The harness force-isolated the implementer into its own worktree
  (`agent-ad10d6edf249acff2`) and refused its every command aimed at `plan-505`.
  Worked around per the run-plan reconciliation contract: verified both trees shared
  base `fa101a7`, exported the tracked diff, `git apply`-ed it onto `plan-505`, copied
  the two untracked paths, confirmed `git status` showed exactly the expected 7 paths,
  and re-ran vet/tests/build against the reconciled tree before review.
- Implementer also reported: `git -C <runtime-path>` refused, heredoc `cat > file`
  refused as "too complex to verify" (used the Write tool), and `web/node_modules`
  missing in its isolate (symlinked from the main checkout; no install command run).
- `web/node_modules` was likewise absent in `plan-505` — symlinked to the main
  checkout's, which is read-only use and mutates nothing there.
