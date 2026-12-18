# Phase 10 — Epic Rollups + Dependency Graph

**Repo:** `/Volumes/Work/swarmery` (daemon + web)
**Branch:** `feat/epics-graph` (from fresh `main`)
**Depends on:** Phase 1 (tasks/deps), Phase 4 (workspace IA + Board)
**Estimate:** 1.5 d

## Objective

Our answer to Fusion's Mission hierarchy without the 5-level machinery: **a workspace plan IS the epic** (plan README phases = groups, step/phase docs = task sources, acceptance checkboxes = progress). Plus the task dependency graph view on the Board. "See what's being built and how" — from strategy to running sessions in two clicks.

## Design

### Migration `internal/store/migrations/0028_epic_phases.sql`

```sql
CREATE TABLE epic_phases (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  workspace_task_id TEXT NOT NULL,   -- FK tasks.id (source='workspace' rows)
  seq INTEGER NOT NULL,
  name TEXT NOT NULL,
  doc_path TEXT NOT NULL,
  depends_on TEXT NOT NULL DEFAULT '[]',  -- JSON of seq numbers, parsed from the phase table
  checkboxes_total INTEGER NOT NULL DEFAULT 0,
  checkboxes_done INTEGER NOT NULL DEFAULT 0,
  activated_at TEXT,
  UNIQUE(workspace_task_id, doc_path)
);
```

### Daemon

| File | Responsibility |
|---|---|
| `internal/wsingest/epics.go` (new, extends the artifact scan) | For each workspace task dir containing `plan/`: parse `plan/README.md` phase-sequencing table (rows → seq, name, doc, depends-on) and each `plan/phase-*.md` / `step-*.md` for `- [ ]` / `- [x]` acceptance counts. Upsert `epic_phases` behind the existing content-hash gate (`task_artifacts` kind `plan`). Tolerant parser: missing table → one phase per doc file, seq by filename sort. |
| `internal/api/epics.go` | `GET /api/epics?projectId=` → workspace tasks having phases, each with phases + rollup `{done, total, pct}`. `POST /api/epics/{taskId}/phases/{phaseId}/activate` → reads the doc file, creates one board task: title = first `# ` heading (fallback: phase name), `prompt` = full doc content, `file_scope` = parsed from a `**Files:**`/file-table section when present else `[]`, `dependencies` = board-task ids of previously-activated phases this one depends on; stamps `activated_at`; idempotent (second call 409 with the existing task ids). |

### Web

| Component | Content |
|---|---|
| `web/src/pages/Plans.tsx` (fills the Phase 4 placeholder, route `/p/:slug/plans`) | Epic list (title, started date, progress bar from rollup) → epic detail: phase timeline (seq order, depends-on arrows as simple indents/badges, per-phase progress `done/total`, Activate button per phase — disabled with tooltip when depends-on phases have unfinished board tasks), links to plan docs and to created board tasks. |
| Plan-doc editor (in the epic detail drawer) | Open any plan doc (README/phase/step) as **editable markdown** — same editor component + versioned-backup PUT idiom as the Phase 12 Memory page, via `GET/PUT /api/epics/{taskId}/docs?path=` (path confined to that task dir under the workspace root — EvalSymlinks + prefix check). Checkbox toggles in preview mode PATCH the file directly (flip `- [ ]`↔`- [x]` by line index) so progress can be driven from the UI; wsingest picks the change up on the next content-hash rescan. **Product goal: the workspace folder becomes invisible infrastructure — plans are created (Phase 8), read, edited, activated and tracked entirely from the platform; files + git remain the storage medium underneath.** |
| Board graph toggle (`web/src/pages/Board.tsx` + `web/src/workspace/TaskGraph.tsx`) | `[Board ⇄ Graph]` toggle in the board header. Graph: `@xyflow/react` read-only — nodes = tasks (color by column, verdict badge), edges = `dependencies`; click → TaskDrawer. Layout: simple layered left-to-right by dependency depth (compute in a pure helper, unit-tested). |

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/epics-graph off fresh main (Phases 1+4 merged). Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-10-epics-graph.md in …/2026/07/24/fusion-inspired-orchestration/plan/.
- tools/swarmery/internal/wsingest/ (artifact scan + content-hash gate to extend), internal/api/tasks.go (CreateTask), web/src/pages/Board.tsx + TaskDrawer (Phase 4).
- A real plan dir as parser fixture: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/24/fusion-inspired-orchestration/plan/ (this very plan — README table + phase docs). Copy 2-3 docs into testdata fixtures.

Tasks:
1. Migration 0028 + store helpers (upsert phases, rollup query, activate stamp).
2. wsingest epics.go parser (table rows, checkbox counts, tolerant fallback) — table-driven tests on the fixtures incl. a README without a table and a doc with zero checkboxes.
3. API endpoints per spec; activate idempotency (unique doc_path + activated_at guard) tested.
4. Plans.tsx + TaskGraph.tsx (npm i @xyflow/react); layered-layout helper with unit test (diamond dep shape → 3 layers); mocks for demo mode.
4b. Plan-doc editor: GET/PUT /api/epics/{taskId}/docs?path= (path confinement tests: ../ and symlink escape → 400; backup created on write — mirror the System write-surface idiom) + checkbox-toggle PATCH (line-index flip, test on a fixture doc); wire the editor component (reuse System/Memory editor) into the epic drawer.
5. cd tools/swarmery && make test race-clean; cd web && npm run build; bash scripts/scan-flavor.sh ✓ clean.

Report back: parser test matrix, activate flow proof (curl transcript), bundle-size delta from @xyflow/react, deviations.
```

## Acceptance criteria

- [ ] This very plan dir, when scanned in the dogfooding workspace, appears as an epic with 15 phases and correct checkbox rollups.
- [ ] Activate on a phase creates a board task with title/prompt/file_scope/dependencies per spec; re-activate → 409 + existing ids; dependent phase's Activate stays disabled until prior phase's board tasks are done.
- [ ] Graph toggle renders the dependency DAG; diamond-shaped deps lay out in layers; node click opens the drawer.
- [ ] Progress bars update after checking a box in a plan doc (next wsingest rescan ≤90s).
- [ ] Plan docs are editable from the epic drawer (save → file changed on disk + backup exists); toggling a checkbox in the UI flips the exact `- [ ]` line and the rollup follows; traversal attempts → 400.
- [ ] `make test` + `npm run build` green; scan-flavor ✓ clean.
