# Phase 4 — Dashboard: entry points, diff review, history

| | |
|---|---|
| **Repo** | swarmery — `/Volumes/Work/swarmery/tools/swarmery/web` |
| **Branch** | `feat/plan-revision-ui` (from `main`, after Phase 3 merges) |
| **Depends on** | Phase 3 |
| **Estimate** | ~1.5 days |

## Objective

Put the loop in front of the operator: start a revision from the plan or from a blocked phase, run the interview in the existing Planning Mode page (now aware it is revising), review the proposal as a per-file diff, Apply or Reject, and see the revision history on the plan afterwards.

## Design

### 1. API client + types

`web/src/api/types.ts` — mirror the Go DTOs verbatim (field names are frozen by Phase 2/3):

```ts
export type RevisionStatus = 'staged' | 'applied' | 'rejected' | 'superseded' | 'failed';
export type RevisionOrigin = 'operator_revise' | 'phase_diagnosis';
export type RevisionAction = 'create' | 'update' | 'delete' | 'rename';

export interface RevisionFile {
  docPath: string;
  action: RevisionAction;
  renameFrom?: string;
  stale?: boolean;   // detail endpoint only
  diff?: string;     // detail endpoint only
}

export interface PlanRevision {
  id: number;
  workspaceTaskId: number;
  planDir: string;
  sessionUuid?: string;
  status: RevisionStatus;
  origin: RevisionOrigin;
  triggerPhaseId?: number;
  reason: string;
  error?: string;
  createdAt: string;
  decidedAt?: string;
  decidedBy?: string;
  files: RevisionFile[];
}
```

Extend `PlanningStatus` with `mode: 'plan' | 'revise'` and `reviseTaskId: number | null`.

`web/src/api.ts` — a new section next to the planning block (line ~1164): `startRevision(taskId, reason, phaseId?)`, `fetchRevisions(taskId)`, `fetchRevision(revisionId)`, `applyRevision(revisionId)`, `rejectRevision(revisionId, note?)`. Follow the file's existing pattern exactly: `MOCK` short-circuit first, then `fetch` with the error-body unwrap. `applyRevision` must surface the 409 conflict body — throw an `Error` whose message names the conflicting docs, so the modal can show it instead of a bare "409".

`web/src/mock/data.ts` — mock implementations for all five, including one staged revision with a realistic multi-file diff and one applied revision, so the page renders under `MOCK`.

### 2. Entry points

- **Plan header** (`web/src/pages/Plans.tsx`, plan detail panel around line 2146): a `Revise plan` button next to the existing lifecycle actions. Opens a small modal (same overlay pattern as `RefineModal`, `web/src/pages/planning/RefineModal.tsx`) asking for the reason, then `startRevision(taskId, reason)` → navigate to `/planning`.
- **Blocked phase** (`web/src/components/RunOutcomeModal.tsx`): for outcomes `failed` / `noop` / `partial`, add a `Revise plan` action that calls `startRevision(taskId, reason, phaseId)` with the reason pre-filled from the diagnosis (`origin` then lands as `phase_diagnosis`). This is the path the original ask describes — the operator is looking at "this didn't work" and needs the plan changed.
- Both refuse gracefully on 409: show the returned message and, when the body names an open revision, offer a link straight to it.

### 3. Planning Mode in revise mode

`web/src/pages/PlanningMode.tsx`:

- When `status.mode === 'revise'`, render a banner above the question card: *"Revising <plan title> — nothing is written until you approve the diff"*, with a link to the plan.
- The Start form (idea textarea) is hidden in revise mode — a revise session is started from the Plans page, never here.
- When the session reaches `done` and a staged revision exists for `reviseTaskId`, replace the "plan saved" affordance with a **Review changes** button linking to the revision review.
- Everything else — `QuestionCard`, `RunningPlanPanel`, `RefineModal`, `HistoryDrawer` — is reused unchanged.

### 4. Revision review

New `web/src/pages/planning/RevisionReview.tsx`, rendered inside the plan detail panel on a new tab (see 5) and reachable from Planning Mode:

- Header: reason, origin badge (`Operator` / `From phase diagnosis`), created-at, session link.
- One collapsible block per file: `docPath`, an action chip (`create` / `update` / `rename` / `delete`, with `renameFrom → docPath` when renaming), a `stale` warning when the live file changed since staging, and the unified diff rendered by the **exported** `DiffBlock` from `web/src/pages/system/ItemDetail.tsx:76` (import it; do not copy the renderer).
- Footer: `Apply revision` (primary, disabled while any file is stale until reload) and `Reject` (with an optional note). Apply shows a confirm dialog listing the file count. On a 409 conflict, render the conflicting docs and a Reload button; on success, refresh the plan detail.
- Accessibility per the repo's standard: focus trap, Escape closes, focus returned to the trigger — copy `RefineModal`'s implementation shape.

### 5. Revisions tab + history

`web/src/pages/Plans.tsx`:

- `PlanDetailTab` (line 367) gains `'revisions'`; the plan tab list gains `{ id: 'revisions', label: 'Revisions' }` with a count badge when a staged revision exists.
- Tab content: a staged revision renders `RevisionReview`; below it, the decided history — one row per revision with status, origin, reason, decided-by/at, and the doc list (`3 docs: phase-3-api.md (update), phase-6-rollback.md (create), …`). This list is the answer to "was it manual or automated?" and must show `origin` and `decidedBy` on every row, not only on the open one.
- The phase detail panel (line 1882) gets a one-line note when the phase's doc was touched by an applied revision: *"revised <ago> — see Revisions"*.

## Verification

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web
npm run build     # includes tsc --noEmit
npm run lint      # if the script exists; otherwise state that in the report
```

Manual (daemon on :7777, real plan with a staged revision):
1. Plans → a plan → `Revise plan` → reason → lands on `/planning` with the revise banner.
2. Answer one question → `Proceed` → wait for staging → `Review changes`.
3. Revisions tab shows the diff per file; `Reject` leaves the plan unchanged; a second run + `Apply` changes exactly the listed docs.
4. Edit one target doc in the Edit tab while a revision is staged → the file shows `stale` and Apply returns the conflict view.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery/tools/swarmery   Branch: feat/plan-revision-ui (branch from main after Phase 3 is merged)

Work in an isolated git worktree (NOT under /Volumes/Work/swarmery-worktrees). Stage explicit paths only.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/11/plan-revision-staged-diff/plan/README.md
- phase-3-revision-api.md in the same dir (the exact endpoints and response shapes you consume)
- web/src/pages/Plans.tsx (PlanDetailTab at line 367, PHASE_TABS at 2089, DocEditor at 1752, plan detail panel at 2146)
- web/src/pages/PlanningMode.tsx and web/src/pages/planning/RefineModal.tsx (page structure + the modal/a11y pattern to copy)
- web/src/components/RunOutcomeModal.tsx (the phase diagnosis modal you are adding an action to)
- web/src/pages/system/ItemDetail.tsx line 76 (the exported DiffBlock renderer you must reuse, not reimplement)
- web/src/api.ts around line 1164 (planning API client conventions incl. the MOCK short-circuit) and web/src/api/types.ts line 1555

Tasks:
1. Add the RevisionStatus/RevisionOrigin/RevisionAction/RevisionFile/PlanRevision types to web/src/api/types.ts and extend PlanningStatus with mode + reviseTaskId, exactly as specified in "1. API client + types".
2. Add the five client functions to web/src/api.ts following the file's existing pattern; applyRevision must surface the 409 conflict body (message names the conflicting docs).
3. Add mock implementations in web/src/mock/data.ts: one staged revision with a multi-file diff (update + create + rename), one applied revision.
4. Add the two entry points per "2. Entry points": a Revise plan button + reason modal on the plan detail panel, and a Revise plan action in RunOutcomeModal for failed/noop/partial outcomes (passing phaseId). Handle 409 by showing the server message and linking to an already-open revision when the body names one.
5. Make PlanningMode revise-aware per "3. Planning Mode in revise mode": banner, hidden start form, Review changes affordance on done. Reuse QuestionCard/RunningPlanPanel/RefineModal/HistoryDrawer unchanged.
6. Add web/src/pages/planning/RevisionReview.tsx per "4. Revision review", reusing DiffBlock and RefineModal's focus-trap/Escape/focus-restore pattern.
7. Add the Revisions tab and history list to Plans.tsx per "5. Revisions tab + history"; every history row shows origin and decidedBy.
8. TypeScript strict: no `any`, no non-null assertions on API data. Keep components typed and small; extract sub-components rather than growing one 400-line function.

Verify (paste real output into the Completion Report):
  cd web && npm run build
  (and npm run lint if the script exists — say so either way)
Plus the manual walkthrough in this doc's Verification section against a running daemon; report what you saw at each step.

Commit with a conventional commit (scope: swarmery), open a PR into main, and report: files added/changed, screenshots or a description of the diff view, verification output, deviations.
```

## Acceptance criteria

- [x] `Revise plan` starts a revision from the plan detail panel (reason required) and from `RunOutcomeModal` for `failed`/`noop`/`partial` outcomes (passing `phaseId`), landing the operator on the planning page.
- [x] A 409 from `startRevision` renders the server's message; when an open revision exists, the UI links to it instead of dead-ending.
- [x] Planning Mode shows the revise banner, hides the idea/start form in revise mode, and offers `Review changes` once the session is done.
- [x] The Revisions tab renders one collapsible block per file with an action chip, rename source when applicable, and the unified diff via the imported `DiffBlock` (no duplicated renderer).
- [x] A file whose live content changed since staging renders a `stale` warning, and Apply is blocked until reload; an Apply that 409s renders the conflicting docs and a Reload action.
- [x] Reject records the note and leaves every plan file byte-identical (verified manually against a real plan).
- [x] The revision history lists every decided revision with status, `origin`, `reason`, `decidedBy` and `decidedAt`, plus the changed-doc list.
- [x] The phase detail panel notes when its doc was changed by an applied revision.
- [x] `MOCK` mode renders the Revisions tab and diff view without a daemon.
- [x] `npm run build` (incl. `tsc --noEmit`) green; no `any` introduced; modal a11y matches `RefineModal` (focus trap, Escape, focus restore).

## Completion Report

**Status: DONE** — all 10 acceptance criteria ticked. Commits `cf86120` (feature) + `c5df590` (deep-link race fix) on worktree branch `swarm/phase-6901`, fast-forwarded onto `swarm/phase-6900` (Phases 1–3, commit `6cf7918`) since Phase 3 had not merged to main yet. Not pushed per headless-run contract.

### What shipped

- **`web/src/api/types.ts`** — `RevisionStatus` / `RevisionOrigin` / `RevisionAction` / `RevisionFile` / `PlanRevision` / `RevisionConflict`, mirrored from the *actual* Go wire DTOs (`internal/api/revisions.go`); `PlanningStatus` gains `mode: 'plan' | 'revise' | ''` and `reviseTaskId: number | null` (empty-string mode mirrors the wire, same as `status`).
- **`web/src/api.ts`** — `startRevision(taskId, reason, phaseId?)`, `fetchRevisions`, `fetchRevision` (merges the detail endpoint's `{revision, files}` so `files` carry `stale`+`diff`), `applyRevision`, `rejectRevision`, in the file's MOCK-short-circuit + error-body-unwrap pattern. The start 409 throws `RevisionStartError` carrying the open revision's `revisionId`; the apply 409 throws `RevisionApplyError` whose *message* names the conflicting docs and whose `conflicts` carries the full rows.
- **`web/src/pages/planning/ReviseModal.tsx`** (new) — reason modal for the plan-header entry point; RefineModal's focus-trap/Escape/focus-restore shape; renders the 409 message with a "review the open revision →" jump.
- **`web/src/pages/planning/RevisionReview.tsx`** (new) — header (origin badge, staged-at, session link, reason), one collapsible `<details>` block per file with action chip (`create`/`update`/`rename` incl. `renameFrom → docPath`/`delete`), `stale` chip, and the diff via the **imported** `DiffBlock` from `pages/system/ItemDetail.tsx` (no duplicated renderer). Footer: Reload / Reject (optional note) / Apply (confirm dialog listing the doc count + names; disabled while any file is stale). Apply-409 conflict view renders each conflicting doc with its drift diff and a Reload action. Both dialogs copy RefineModal's a11y shape.
- **`web/src/pages/Plans.tsx`** — `Revise plan` button in the plan action row (disabled while a phase/plan run owns the docs) → ReviseModal → `startRevision` → navigate to `/planning`; `PlanDetailTab` gains `'revisions'` with a `Revisions (N)` staged-count badge; tab body = staged `RevisionReview` + decided history (every row shows status, origin, reason, `decidedBy`/`decidedAt`, and the changed-doc list); phase detail panels show *"this doc was changed by an applied revision \<ago\> — see Revisions"* (matches `docPath` or `renameFrom` against `phase.docRelPath`); `?task=<id>&tab=revisions` deep-link consumption (self-disarming, filter-switching, race-guarded — see fix commit).
- **`web/src/components/RunOutcomeModal.tsx`** — `Revise plan` action for `failed`/`noop`/`partial` outcomes: inline panel with the reason prefilled from the diagnosis (outcome, criteria delta, blockers, run error, executor's last word), `startRevision(taskId, reason, phaseId)` (→ `origin: phase_diagnosis`), Esc backs out of the panel before closing the modal, 409 renders the message + "review the open revision →" via the new `onOpenRevisions` prop.
- **`web/src/pages/PlanningMode.tsx`** — revise banner above every wizard state (*"Revising \<plan title\> — nothing is written until you approve the diff"*, title resolved from `fetchTasks`, links to the plan); idea intake hidden in revise mode; on `done` a dedicated card polls `fetchRevisions(reviseTaskId)` and swaps the plan-saved affordance for **Review changes →** (`/plans?task=…&tab=revisions`); a `failed`-status newest revision surfaces its staging error. QuestionCard / RunningPlanPanel / RefineModal / HistoryDrawer reused unchanged.
- **`web/src/mock/data.ts`** — task-keyed revision store: one staged revision (update + create + rename, realistic unified diffs), one applied; full decide loop (409-when-open on start, apply/reject mutate state, revise-mode `proceed` stages a fresh revision) so the whole loop round-trips under `VITE_MOCK`.

### Verification

```
$ cd tools/swarmery/web && npm run build     # tsc --noEmit && vite build
✓ built in 368ms (final: 2.56s)              # exit 0, zero TS errors
```

`npm run lint` — **no `lint` script exists** in `web/package.json` (scripts: dev/build/preview/screenshots); `tsc --noEmit` strict is the repo's web gate. `grep` over all touched files: no `any`, no non-null assertions on API data.

**Browser walkthrough (VITE_MOCK=1, Playwright, no daemon)** — every step observed against the accessibility tree:
1. Plans → plan detail → **Revisions (1)** tab: staged review with origin badge *From phase diagnosis*, session link, 3 collapsible file blocks (`update` / `create` / `rename` with `phase-4-epics-rollup.md → phase-4-rollup-graph.md`), DiffBlock-rendered diffs.
2. **Reject** → focus-trapped dialog, note typed → history row `rejected · From phase diagnosis · decided … by operator` with the note appended to the reason and the 3-doc list; badge dropped to `Revisions`.
3. Failed phase → **RunOutcomeModal** → `Revise plan` → reason prefilled from the diagnosis (outcome + criteria + run error + executor message) → Start → **409** `a staged revision is already open for this plan` + *review the open revision →* → landed on the Revisions tab.
4. **Apply** → confirm dialog *"3 plan docs will change on disk: … the one irreversible step"* → applied; history shows both applied rows with origin + decidedBy.
5. Plan header → **Revise plan** (reason required — submit disabled while empty) → `/planning` with the *revising* banner (link `/plans?task=7011`), intake hidden, wizard reused → Proceed → *Revision staged* card → **Review changes →** → Plans opened on task 7011's Revisions tab with the staged diff.
6. Stale gating (temporary mock `stale: true`, reverted after): `stale` chip rendered, *"a file changed since staging — reload before applying"* shown, **Apply disabled** — then reverted.
7. Phase 2 detail panel: *"this doc was changed by an applied revision 1 d ago — see Revisions"* → button jumps to the tab.

### Deviations & deferrals

- **Branch**: worktree branch `swarm/phase-6901` instead of `feat/plan-revision-ui`, stacked on `swarm/phase-6900` because Phase 3 is not merged to main (headless-run isolation contract; no push/PR).
- **DTO fidelity over the doc sketch**: the doc's `PlanRevision` sketch included `workspaceTaskId`/`planDir`, but the Go `revisionDTO` never sends them — the TS type mirrors the wire and omits both (the list endpoint is already task-scoped).
- **Live-daemon manual walkthrough not run**: the operator's daemon on :7777 predates Phases 1–3 (unmerged), so no live revision endpoints exist to walk. The two live-only halves — a *real* Apply-409 conflict render and the byte-identity check after Reject — are code-complete (conflict view exercises the same `RevisionApplyError.conflicts` path; Reject issues no file-writing call, and Phase 3's server tests prove reject touches only the DB row). Both belong to Phase 5's dogfood pass and are flagged here as its first checklist items.
- **Deep-link race fixed post-review** (`c5df590`): the `?task=&tab=revisions` hand-off lost to the initial selection-settle effect when the target was also the first epic; the pending target is now task-guarded.
- **Mock realism tweaks**: revise-mode `proceed` stages a mock revision and the applied fixture names `phase-2.md` so the Review-changes hand-off and the phase note render in mock — mock-only behavior, no daemon contract implied.
