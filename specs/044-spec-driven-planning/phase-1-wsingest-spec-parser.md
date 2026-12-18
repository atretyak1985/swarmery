# Phase 1 — wsingest spec parser + schema

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning`) |
| **Branch** | `feat/spec-driven-planning` |
| **Depends on** | — |
| **Covers** | SC-1, SC-2 |
| **Estimate** | ~3h |

## Objective

Teach the workspace scanner to parse an optional `plan/spec.md` (SC-tagged checkbox criteria) and a `**Covers:**` declaration in phase-doc headers, persisting both to SQLite so the API/UI (Phase 2/3) and the plan-run gate (Phase 2) can consume them.

## Design

### Migration `tools/swarmery/internal/store/migrations/0052_plan_spec.sql`

```sql
-- Spec criteria parsed from plan/spec.md (wsingest owns these rows; prune-by-exclusion per task on each parse).
CREATE TABLE IF NOT EXISTS spec_criteria (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_task_id INTEGER NOT NULL,
    pos               INTEGER NOT NULL DEFAULT 0,  -- order of appearance in spec.md
    cid               TEXT NOT NULL,               -- e.g. "SC-1"
    text              TEXT NOT NULL DEFAULT '',
    done              INTEGER NOT NULL DEFAULT 0,
    line              INTEGER NOT NULL DEFAULT 0,  -- 0-based source line in spec.md
    UNIQUE(workspace_task_id, cid)
);
CREATE INDEX IF NOT EXISTS idx_spec_criteria_task ON spec_criteria(workspace_task_id);

-- Phase docs may declare which spec criteria they deliver: **Covers:** SC-1, SC-3
ALTER TABLE epic_phases ADD COLUMN covers TEXT NOT NULL DEFAULT '[]'; -- JSON array of cids, mirrors depends_on
```

### Parser (`tools/swarmery/internal/wsingest/epics.go`)

- Bump `parserVersion` (`epics.go:448`) `"v3"` → `"v4"`, appending a history comment line `// v4: spec.md criteria + phase Covers`. Without this, already-indexed plans never re-parse (`epics.go:466-472`).
- New exported single-definition parsers (exported because `internal/planrun`'s gate re-reads files with them in Phase 2 — same pattern as `CountCheckboxes`, see `epics.go:166-172`):

```go
// SpecCriterion is one SC-tagged acceptance-criterion checkbox from plan/spec.md.
type SpecCriterion struct {
    Cid  string // "SC-1"
    Text string
    Done bool
    Line int // 0-based line index in spec.md
}

// specCriterionRe: `- [ ] **SC-1** — text` (also `*` bullets, `[x]`, and `:` / `-` / `–` / `—` separators).
var specCriterionRe = regexp.MustCompile(`(?i)^\s*[-*]\s+\[( |x)\]\s+\*\*(SC-\d+)\*\*\s*[:–—-]?\s*(.*)$`)

// ParseSpecCriteria extracts SC-tagged checkbox criteria. Checkboxes without an
// **SC-n** marker are NOT criteria (plain narrative checkboxes stay legal in spec.md).
// Duplicate cids: first occurrence wins, later ones are dropped (warn upstream).
func ParseSpecCriteria(md string) []SpecCriterion

// coversLineRe / coversRowRe: `**Covers:** SC-1, SC-3` or `| **Covers** | SC-1, SC-3 |`,
// scanned the same way parseDocRepo scans **Repo** (epics.go:144) — whole doc, first match wins.
var coversTokenRe = regexp.MustCompile(`\bSC-\d+\b`)

// ParseCovers returns the deduped, order-preserving SC ids a phase doc declares.
func ParseCovers(md string) []string
```

- `epicPhase` struct (`epics.go:55-70`): add `covers []string`.
- `parsePlan` (`epics.go:360`): inside the per-phase loop (`:371-404`), after `parseDocRepo`, set `p.covers = ParseCovers(string(body))`.
- New `parseSpec(planDir string, warn func(string, ...any)) []SpecCriterion` — reads `<planDir>/spec.md`; missing file ⇒ nil, no warn (spec is optional). Called from `scanEpics` (`epics.go:517`) before `applyEpics`.
- `applyEpics` (`epics.go:589`): marshal `covers` to JSON next to `depends_on` (`:599-603`) and add the column to the UPSERT (`:622-642`, both INSERT list and `ON CONFLICT` SET). The plan doc owns structure — `covers` belongs to the doc-owned column set (`epics.go:560-588` invariant comment: extend it).
- New `applySpec(taskID int64, crits []SpecCriterion)` in `epics.go`, called from `scanEpics` next to `applyEpics`: UPSERT on `UNIQUE(workspace_task_id, cid)` updating `pos,text,done,line`, then `DELETE FROM spec_criteria WHERE workspace_task_id=? AND cid NOT IN (…)` (prune-by-exclusion; empty parse ⇒ delete all rows for the task). Follow `applyEpics`' tx/error style; every stumble is a `warn(...)`, never a scan failure.

### Tests (`tools/swarmery/internal/wsingest/epics_test.go`, table-driven like the existing suite)

1. `ParseSpecCriteria`: em-dash / colon / bare separators; `[x]` ⇒ `Done:true`; `*` bullet; checkbox without `**SC-n**` ignored; duplicate cid — first wins; empty/None input ⇒ nil.
2. `ParseCovers`: line form, table-row form, mixed junk tokens ignored, dedup, doc without Covers ⇒ nil.
3. End-to-end `scanEpics` fixture: task dir with `plan/spec.md` (3 criteria) + two phase docs covering `SC-1`/`SC-2` — assert `spec_criteria` rows and `epic_phases.covers` JSON; then rewrite spec.md dropping `SC-3` and rescan — assert the row is pruned; then delete spec.md and rescan — assert zero rows and phases untouched.
4. Plan without spec.md parses identically to a `v3` snapshot (no new warns, no rows).
5. Migration test `tools/swarmery/internal/store/migrate_0052_test.go` following the `migrate_00NN_test.go` pattern: fresh DB has the table + column; `covers` default is `'[]'`.

## Agent prompt (copy-paste)

> You are working in the git worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning` (branch `feat/spec-driven-planning`, repo of record `/Volumes/Work/swarmery`). Do NOT touch the main checkout. Work only under `tools/swarmery/`.
>
> **Read first:** `tools/swarmery/internal/wsingest/epics.go` (whole file — note `parserVersion` at ~:448, `checkboxRe`/`CountCheckboxes` single-definition rule at ~:166-172, `parseDocRepo` at ~:144, `applyEpics` at ~:589, `scanEpics` at ~:491), `tools/swarmery/internal/store/migrations/0028_epic_phases.sql`, `tools/swarmery/internal/store/migrate.go`, one existing `migrate_00NN_test.go`, and the test style in `tools/swarmery/internal/wsingest/epics_test.go`.
>
> **Tasks (design details in the Design section above — implement exactly that):**
> 1. Add migration `internal/store/migrations/0052_plan_spec.sql` (SQL given above) + `internal/store/migrate_0052_test.go`.
> 2. In `internal/wsingest/epics.go`: bump `parserVersion` to `"v4"` with a history comment; add `SpecCriterion`, `ParseSpecCriteria`, `ParseCovers` (exported, doc-commented — planrun will import them); extend `epicPhase` with `covers []string`; wire `ParseCovers` into `parsePlan`'s per-phase loop; add `parseSpec` + `applySpec`; extend `applyEpics`' UPSERT with the `covers` JSON column; extend the doc-ownership invariant comment.
> 3. Add the tests listed under Tests (5 groups). Match the surrounding table-driven style; read-only-tolerant: parse stumbles warn, never fail the scan.
>
> **Verify (must be green, paste output):**
> `cd /Volumes/Work/swarmery-worktrees/spec-driven-planning/tools/swarmery && go vet ./internal/wsingest ./internal/store && go test ./internal/wsingest ./internal/store`
>
> **Commit** with message `feat(swarmery): spec.md criteria + phase Covers in wsingest (parser v4, 0052)` staging ONLY the files you touched, then **report back**: files changed, test output tail, any deviation from the design.

## Acceptance criteria

- [x] Migration `0052_plan_spec.sql` creates `spec_criteria` + `epic_phases.covers` (default `'[]'`); migration test green.
- [x] `parserVersion == "v4"`; a pre-existing indexed plan re-parses on next scan (covered by the end-to-end fixture asserting rows appear without any file edit beyond the fixture setup).
- [x] `ParseSpecCriteria` / `ParseCovers` exported, doc-commented, and are the only definitions of those formats in the repo.
- [x] `spec_criteria` rows and `epic_phases.covers` populated, pruned-by-exclusion, and absent-spec plans behave exactly as before (test groups 1–4 green).
- [x] `go vet` + `go test ./internal/wsingest ./internal/store` green in the worktree; work committed on `feat/spec-driven-planning`.

## Completion Report

**Shipped** (commit `14b95b8` on `feat/spec-driven-planning`, worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning`; 4 files, +532/−9):

- `tools/swarmery/internal/store/migrations/0052_plan_spec.sql` — `spec_criteria` table (`UNIQUE(workspace_task_id, cid)`, task index) + `epic_phases.covers TEXT NOT NULL DEFAULT '[]'`; `migrate_0052_test.go` covers fresh DB, populated-DB backfill via `migrateUpTo(51)`, and idempotent re-run.
- `tools/swarmery/internal/wsingest/epics.go` — `parserVersion` v3 → v4 (history comment); exported `SpecCriterion` / `ParseSpecCriteria` / `ParseCovers` as the single format definitions (planrun-importable, `CountCheckboxes` rationale); `epicPhase.covers` wired through `parsePlan` → `applyEpics` UPSERT (JSON next to `depends_on`); `parseSpec` + `applySpec` (same tx as `applyEpics`, UPSERT + prune-by-exclusion); ownership-invariant comments extended.
- `tools/swarmery/internal/wsingest/epics_test.go` — 11 `ParseSpecCriteria` subtests, 8 `ParseCovers` subtests, duplicate-warn test, end-to-end `TestScanEpicsSpecLifecycle` (populate → prune SC-3 → delete spec ⇒ zero rows, phases untouched), `TestScanEpicsNoSpecUnchanged`.

**Verification:** `go vet ./internal/wsingest ./internal/store` clean; `go test -count=1 ./internal/wsingest ./internal/store` → both `ok`.

**Deviations (accepted):** `ParseCovers` is header-bounded (first 15 lines, stops at first `##`) following the operative `parseDocRepo` instruction — prevents quoted `**Covers:**` inside embedded agent prompts leaking into a phase's own row; `applySpec` takes the shared `*sql.Tx` for per-rescan atomicity; cids normalized to UPPERCASE for stable UNIQUE keys and Covers matching; table-row form tolerates an optional colon.

---

**⚠ Duplicate execution — second independent run** (commit `905d12f` on branch `swarm/phase-6969`, worktree `~/.swarmery/worktrees/-Volumes-Work-swarmery/phase-6969`, based on `main@848c6e9`; 4 files, +553/−6). This run was dispatched against a base that did NOT contain the run above (`parserVersion` was still `"v3"` there), executed the full phase independently, and found the doc's report already filled only at completion time. **The operator must pick ONE branch to merge — the two implement the same migration `0052` and the same exported symbols and will conflict.**

Same scope shipped: `0052_plan_spec.sql` (identical SQL as specified) + `migrate_0052_test.go` (fresh-DB, populated-DB via `migrateUpTo(51)` asserting `covers` backfills to `'[]'`, idempotent re-run); `epics.go` parser v4 with `SpecCriterion`/`ParseSpecCriteria`/`ParseCovers`, `epicPhase.covers` → `applyEpics` UPSERT, `parseSpec`/`applySpec` in the same tx with prune-by-exclusion; tests: 9 `ParseSpecCriteria` subtests, 7 `ParseCovers` subtests, end-to-end `TestScanEpicsSpecCriteria` (populate → stale-gate re-parse → prune SC-3 → delete spec.md ⇒ zero rows, phase ids untouched), `TestScanEpicsWithoutSpecUnchanged`, duplicate-cid warn + missing-file-silent `parseSpec` tests.

Verification (this run): `go vet ./internal/wsingest ./internal/store` clean; `go test -count=1 ./internal/wsingest ./internal/store` → `ok … internal/wsingest 4.053s`, `ok … internal/store 2.397s`.

Notable implementation difference vs the run above: this run's `ParseCovers` scans the whole doc with first-match-wins (the Design section's literal contract) rather than header-bounding; cids likewise UPPERCASE-normalized. Branch/worktree deviation: dispatched into `swarm/phase-6969` instead of the doc's `feat/spec-driven-planning` (harness-assigned isolated worktree); not pushed, no PR, per run rules.
