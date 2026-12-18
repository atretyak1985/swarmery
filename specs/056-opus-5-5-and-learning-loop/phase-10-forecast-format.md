# Phase 10 — Forecast format + ingest

**Covers:** SC-19, SC-21 (storage side)

## Context

wsingest already parses phase-doc structure: `**Covers:**` and `**Model:**` header lines and the `## Completion Report` body (`internal/wsingest/epics.go:72-90,282-368`). A forecast block is parsed the same way. It must be tiny, machine-checkable, and tolerant: a bad block is a lint, never an ingest error.

Format (inside the phase doc, before `## Completion Report`):

````markdown
## Forecast

```yaml
kind: prior            # prior (planner) | posterior (executor)
written_at: 2026-09-23T10:12:00Z
areas: [internal/ingest, internal/cost]      # directories or module names
files: [internal/ingest/record.go, config/pricing.json]   # optional, globs ok
size_band: M           # XS <20 lines | S <100 | M <400 | L <1500 | XL
duration_band: 30-90m  # <30m | 30-90m | 90m-4h | >4h
outcome: done          # done | partial | blocked
risks: ["migration touches turns table", "recost path diverges"]
confidence: 0.7        # 0..1, how sure the whole forecast holds
```
````

A doc may carry both a prior and a posterior block (two fenced blocks, `kind` distinguishes).

## Steps

- [x] **10.1** Document the format and band definitions in `plugins/core/skills/workspace-plans/resources/plan-format.md` (short; examples above).
- [x] **10.2** wsingest: parse `## Forecast` fenced YAML blocks; migration adding `phase_forecasts(phase_id, kind, written_at, areas_json, files_json, size_band, duration_band, outcome, risks_json, confidence, post_hoc, doc_hash)`.
- [x] **10.3** Lint (same channel as Covers lint): unknown band, confidence outside 0..1, missing `areas`, posterior without prior.
- [x] **10.4** API: forecasts included in the phase DTO; Plans UI shows prior and posterior side by side (read-only).
- [x] **10.5** Tests: fixtures with none / prior / prior+posterior / malformed.

## Agent prompt

> In /Volumes/Work/swarmery, add the phase-doc `## Forecast` block: document it
> in plugins/core/skills/workspace-plans/resources/plan-format.md and parse it in
> tools/swarmery/internal/wsingest following the existing `**Covers:**` /
> Completion Report parsing patterns in epics.go. Implement steps 10.1–10.5. A
> malformed block must never fail ingest. Done means: fixtures tests pass,
> `make test`, `npm run build`, `scan-flavor.sh` clean, core patch-bumped.

## Acceptance criteria

- Four fixture cases parse as specified; malformed shows a lint.
- Plans UI renders prior/posterior for a fixture phase.

## Completion Report

All five steps shipped (10.1–10.5). Base `01a859a`; tree left dirty, nothing committed.

**What shipped**

- `internal/mdfence`: added `Blocks(text) []Block` — the complement of `ForEachLine`, same `marker()`. This resolves the fence tension: the `## Forecast` heading and the `## ` that ends its section are found with `ForEachLine` (so a Forecast quoted inside an agent prompt or a ````markdown example is invisible), and the payload inside is read with `Blocks`. No second fence parser was written.
- `internal/wsingest/forecast.go` (new): `ParseForecasts`, `LintForecasts`, the band vocabularies and lint codes. Values stored VERBATIM (ParseModel's contract); a bad value costs that value, not the block (fields decode into `yaml.Node`); a garbage block still yields a forecast so "broken" and "absent" stay different observations.
- `migrations/0079_phase_forecasts.sql`: exactly the specified column list. No FK (0077's reasoning), indexed `(phase_id, id)` (0073's lesson applied up front).
- `internal/wsingest/epics.go`: `epicPhase.forecasts`/`docHash`, `applyForecasts` (replace-per-scan, doc-owned and retractable), orphan sweep when the phase prune deletes, `parserVersion` v6 → v7.
- `internal/api/epics.go`: `forecasts` + `forecastLints` on the phase DTO, loaded in one query after the phase cursor closes.
- `web`: `PhaseForecast`/`ForecastLint` types, a read-only `ForecastSection` (prior/posterior side by side + amber lints) in the phase-details rail, mock fixtures for offline render.
- `plugins/core/skills/workspace-plans/resources/plan-format.md`: the format, the four bands, the lint list. Core 3.6.1 → 3.6.2; marketplace metadata tracks it. No other contract in that file touched.

**A forecast is data, never a fence** — enforced, not just intended: the lint is computed in the read path (the Covers-lint channel), `applyForecasts` degrades rather than rolling back a plan's ingest, and an API test asserts a malformed forecast leaves `completionState` and `completionBlockers` untouched.

**Verification** (all run, none inferred)

- `go build ./...` clean; `go vet ./...` clean; `go test ./...` — 79/79 packages ok, 0 FAIL.
- Gated coverage 82.4% (floor 70, was 82.3) — not dropped.
- `npm run build` ok; `npx tsc --noEmit` clean; `npx biome lint src` — 212 files, no findings.
- `scripts/validate-agent-refs.sh` → checked=26 problems=0; `scripts/docgen/check-coverage.sh` → 107/107 problems=0; `scripts/scan-flavor.sh` → ✓ clean.
- `internal/systemspawn -run TestRunReportsATimeoutAsSuch -count=3` ok (known flake, not broken).

**Deviations**

- Lint codes are 7, not 4: the doc's four rules plus `unknown-kind` and `unknown-outcome` (the same vocabulary rule applied to two more keys), and `bad-confidence` covers non-numeric as well as out-of-range.
- `post_hoc` is undefined in the plan doc. Defined here as: 1 for a PRIOR in a doc whose `## Completion Report` is already filled — a prediction that cannot have been one. Derived by the scan, never declared.
- No YAML dependency added: `gopkg.in/yaml.v3` is already a direct require (used by `internal/sysscan`).

**Blocked calls** — one: a heredoc `cat >>` was refused by the worktree guard ("too complex to verify"); rewritten as a `Write` of a separate `blocks_test.go`. `web/node_modules` was absent in the isolate; symlinked from the main checkout rather than installing.

**Delegation cost** — none. Leaf executor, no subagents dispatched.

**What would have made this cheaper** — the phase doc defining `post_hoc` and naming which "Covers lint" it meant (the `unknownRefs` DTO rollup, not the scan's `warn()`), since resolving those two took the bulk of the up-front reading.

---

### Controller verification (independent of the executor's report above)

Reconciled from the executor's isolate at base `01a859a`, 16 paths, exact match.
Everything below was re-run by the controller in its own tree.

- `go build ./...` exit 0; `go vet ./...` clean; `go test ./...` every package `ok`.
- `npm run build` ✓; `npx tsc --noEmit` clean; `npx biome lint src` 212 files clean.
- Gated Go coverage **82.3%** vs the 70.0% floor.
- `validate-agent-refs.sh` 26/0; `docgen/check-coverage.sh` 107/107.
- core **3.6.2**, marketplace `metadata.version` tracking it.
- **Acceptance criterion 1** — `TestParsePlanForecastFixtures` PASS with all four
  named subtests: `none`, `prior_only`, `prior_and_posterior`, and
  `malformed_ingests_and_lints`. The last one is the criterion that matters and
  it asserts both halves: the block is still read, and the plan still ingests.
- The `mdfence` tests the controller wrote in phase 8 still pass against the
  package the executor extended (`TestForEachLine`, `TestEndsOpen`,
  `TestEndsOpenAgreesWithForEachLine`), so `Blocks()` did not perturb the fence
  rule the dashboard's progress counting depends on.
- **Acceptance criterion 2** ("Plans UI renders prior/posterior for a fixture
  phase") is satisfied BY CONSTRUCTION, not by observation: the code is there,
  typechecks, lints, builds, and mock fixtures carry a clean pair and a malformed
  one — but no browser was opened. Browser checks are DEFERRED in this headless
  run. `[LOW-CONFIDENCE]` on the visual result.

**Commit:** `ac0b510` on `swarm/plan-546`.

### A conflict the next phase must resolve

The executor defined `post_hoc` on its own, and said so plainly — it is the
judgement call it flagged for review. Its definition: `1` for a *prior* in a doc
whose `## Completion Report` is already filled (a prediction that cannot have
been one).

**Phase 11 step 11.3 defines `post_hoc` differently**, and that definition is the
plan's: the ordering check from the TRANSCRIPT — find the first Edit/Write on the
phase-doc path whose new content contains `kind: posterior`, compare it with the
first `file_change` event on any other path in the same session, and stamp
`post_hoc = 1` when the forecast came later. It is about a *posterior* written
after work began; the executor's is about a *prior* written after work ended.

These are two different signals sharing one column. Phase 11's executor has been
told to reconcile them explicitly rather than silently overwrite — either by
keeping both under distinct names, or by deciding which one calibration actually
scores on. Recorded here so the decision is visible wherever it lands.

### Controller-side cost and notes

**Blocked calls:** none refused.

**Delegation cost:** one implementer, 214,924 tokens / 137 tool calls / ~28 min.
No reviewer dispatched: the phase's acceptance criteria are four fixture cases
plus a lint, all of which the controller ran directly and read the subtest names
of, and the risky part (the fence tension) is pinned by the controller's own
pre-existing `mdfence` tests, which still pass.

**What would have made this cheaper:** the plan defining `post_hoc` once, in
phase 10 where the column is created, instead of leaving it to be invented here
and redefined in phase 11.
