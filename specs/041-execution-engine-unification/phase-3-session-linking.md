# Phase 3 — Session linking + capture fix

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `feat/run-session-linking`
**Depends on:** Phases 1, 2
**Estimate:** 1.5 days

## Objective

Every run's session attaches to the plan it served: phase/plan runs write `task_sessions` like dispatch always has; interactive sessions (the third, unaccounted path) get inferred links from the files they edit; and the live self-capture defect dies — phase/plan runs stop minting captured board cards from their own work.

## Design

### 3.1 `runcore.LinkSession` — generalize the one that exists

`dispatch.linkSession` (`internal/dispatch/service.go:1072-1093`) moves to `runcore.LinkSession(db, taskID int64, sessionUUID string)`: resolve the `sessions` row by uuid (it may not exist yet — ingest lag; keep dispatch's park-and-reconcile shape), upsert `task_sessions(link_source='explicit', confidence=1.0)` with the never-downgrade rule `wsingest.upsertLink` already implements (`internal/wsingest/wsingest.go:811-822` — reuse, don't reimplement).

Call sites added:
- `phaserun`: after stamping `run_session_uuid` (`epic_phases`, migration 0034/0043), link the session to **`epic_phases.workspace_task_id`** — the epic's own `tasks` row (`source='workspace'`).
- `planrun`: same against `plan_runs.workspace_task_id`.
Both re-invoke on run end (the reconcile arm) so a session ingested late still links.

### 3.2 Kill the self-capture defect

`ingest.hasExplicitDispatchLink` (`internal/ingest/capture.go:413-429`) currently exempts a session from TodoWrite capture only if it is dispatch-linked. Extend the predicate (rename to `isEngineRun`) to also match:

```sql
EXISTS(SELECT 1 FROM epic_phases WHERE run_session_uuid = ?)
 OR EXISTS(SELECT 1 FROM plan_runs  WHERE run_session_uuid = ?)
```

Test: a session row wearing a phase run's uuid produces zero captured cards from its TodoWrite items; same for plan runs; a plain interactive session still captures. (After 3.1's `task_sessions` writes land this also becomes true via the explicit-link branch — keep BOTH checks: the columns are authoritative even when linking raced.)

### 3.3 Inferred links for interactive sessions

New scan in `wsingest` (it owns task-dir knowledge): for sessions whose `file_changes` rows (ingest already records edited paths) include a path under a workspace task's `plan/` dir, upsert `task_sessions(link_source='heuristic', confidence=0.9)`. Implementation notes:
- The existing heuristic writer (`wsingest.go:588-628`, cwd-under-`code_path` + time overlap) is the pattern; this adds a second signal, not a new mechanism. Reuse `upsertLink` — explicit never downgrades.
- Match on the task dir's absolute `plan/` prefix; both `working/` and `archive/` locations (a session may keep editing after archive).
- Run it in the same reconcile pass that computes the cwd heuristic; no new ticker.
- This is D3's "read-only inferred linking": no daemon registration of interactive runs, no slot accounting for them.

### 3.4 Surface it — Plans page sessions panel

`internal/api/epics.go` epic DTO today deep-links only `run_session_uuid` (`:250`, `:292`; `web/src/pages/Plans.tsx:1225-1227, 1449-1451, 1971` via `sessionHref`). Add a `linkedSessions` list to the epic DTO — join `task_sessions` → `sessions` for the workspace task: `{sessionUuid, linkSource, confidence, costUsd, startedAt, endedAt}`. `Plans.tsx` sessions panel renders the union (run sessions first, then linked, with a source badge: `run` / `linked` / `inferred` for heuristic). The board-redesign run's "no sessions ran this plan" screen becomes structurally impossible for any future run of any path.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch feat/run-session-linking cut from origin/main (Phases 1–2 merged — verify internal/runcore/slots.go exists; if not, STOP). Worktree NOT under /Volumes/Work/swarmery-worktrees. Stage explicit paths only.

Read first:
- tools/swarmery/internal/dispatch/service.go:1060-1100 (linkSession — the code you are generalizing)
- tools/swarmery/internal/wsingest/wsingest.go:560-630 (sessions.md explicit refs + cwd heuristic + upsertLink 811-822)
- tools/swarmery/internal/ingest/capture.go:380-430 (computeCaptureSkip + hasExplicitDispatchLink)
- tools/swarmery/internal/store/migrations/0006_workspaces.sql:29-35 (task_sessions shape), 0034/0040/0043 (run_session_uuid columns)
- tools/swarmery/internal/api/epics.go (epic + planRun DTOs ~240-300), web/src/pages/Plans.tsx (sessionHref call sites 1225, 1449, 1971)
- The design in this doc (sections 3.1–3.4) — follow it exactly.

Tasks, in order:
1. TDD runcore.LinkSession extracted from dispatch.linkSession; dispatch delegates to it (its own tests stay green); phaserun and planrun call it against workspace_task_id at run start-stamp and re-invoke at run end. Tests: link lands when the sessions row exists; parked/reconciled when it does not; explicit never downgraded.
2. TDD the capture exemption (section 3.2): extend hasExplicitDispatchLink → isEngineRun with the two EXISTS arms; three tests (phase-run session, plan-run session, plain session).
3. TDD the inferred scan (section 3.3) in wsingest: file_changes path under <task>/plan/ → heuristic/0.9 upsert; explicit link wins; archive/ dirs matched too.
4. DTO + UI (section 3.4): linkedSessions on the epic DTO (test the JSON shape), Plans.tsx union with source badges. cd web && npm run build.
5. Verify: cd tools/swarmery && go vet ./... && go test ./internal/runcore ./internal/dispatch ./internal/phaserun ./internal/planrun ./internal/ingest ./internal/wsingest ./internal/api -count=1.
6. Commit conventionally, push, open PR to main titled "feat(swarmery): every run's session links to its plan — engine, dispatch, and inferred interactive".

Report back: test names, the exact capture-exemption predicate, and whether any linking path required schema changes (none are expected — say so explicitly if true).
```

## Acceptance criteria

- [x] `runcore.LinkSession` exists; dispatch delegates to it with unchanged behavior; phaserun and planrun link their sessions to the workspace task at start and reconcile at end; covered by tests for the present/absent sessions-row paths.
- [x] A session carrying a phase-run or plan-run uuid can no longer mint captured board cards from its own TodoWrite items; a plain interactive session still captures; three tests.
- [x] Sessions that edit files under a task's `plan/` dir (working or archive) get a heuristic 0.9 `task_sessions` link; explicit links are never downgraded; covered by tests.
- [x] The Plans page sessions panel shows run sessions ∪ linked sessions with source badges; the epic DTO exposes `linkedSessions`; `npm run build` green.
- [x] `go vet` + seven targeted suites green; PR to `main` opened.

## Completion Report

**Shipped 2026-08-17** — PR [#240](https://github.com/atretyak1985/swarmery/pull/240), branch `feat/run-session-linking`, 3 commits. Stacked on Phase 2's [#239](https://github.com/atretyak1985/swarmery/pull/239) (itself on [#238](https://github.com/atretyak1985/swarmery/pull/238)); the STOP gate ("verify internal/runcore/slots.go exists") is satisfied by the parent branch.

### What landed

**Linking (3.1).** `runcore.LinkSession` + `runcore.UpsertLink` + `runcore.StampPrimarySession`. dispatch delegates; phaserun and planrun call LinkSession against `epic_phases.workspace_task_id` / `plan_runs.workspace_task_id` at start AND at exit. `wsingest.upsertLink` delegates to the shared statement, so "explicit always wins" has one implementation instead of two.

Two deliberate scope calls:
- **`tasks.session_id` stays dispatch-only.** A board card has ONE session; an epic row accumulates a plan run, several phase runs and any number of interactive sessions, so putting whichever linked first into a field the UI presents as authoritative would be a lie. For workspace rows `task_sessions` is the whole truth. Hence `LinkSession` and `StampPrimarySession` are separate functions rather than one.
- **dispatch's link changed from INSERT-OR-IGNORE to the shared upsert**, so an explicit link now UPGRADES a pre-existing heuristic one instead of being dropped. That is the rule the column was designed around; dispatch was the one writer not following it.

**Capture (3.2).** The exact predicate now in `internal/ingest/capture.go`:

```sql
SELECT 1 FROM tasks        WHERE dispatch_session_uuid = ?
UNION ALL SELECT 1 FROM epic_phases  WHERE run_session_uuid = ?
UNION ALL SELECT 1 FROM plan_runs    WHERE run_session_uuid = ?
UNION ALL SELECT 1 FROM task_sessions WHERE session_id = ? AND link_source = 'explicit'
LIMIT 1
```

Renamed `hasExplicitDispatchLink` → `isEngineRun` (three call sites: `computeCaptureSkip`, `CaptureSkipReason`, `CaptureSessionCard`). The run_session_uuid arms are kept ALONGSIDE the task_sessions arm, not replaced by it, even though 3.1 now writes those links: a column is authoritative the moment the run starts while a link can be missing for as long as ingest lags, and a predicate that guards the board must not depend on a race. The new tests write no `task_sessions` row at all, so they fail if the column arms are removed.

**Inferred links (3.3).** `wsingest.linkPlanDirEditors` — a session whose `file_changes` include a path under `<task>/plan/` gets heuristic/0.9. Both zones (the caller iterates every card, working and archive alike, because a session may keep editing after archive). D3 honoured exactly: read-only inference, no daemon registration, no slot accounting, nothing about how interactive sessions run changes.

**Surface (3.4).** `linkedSessions` on the epic DTO (uuid, linkSource, confidence, costUsd, startedAt, endedAt), and the Plans panel renders the union deduped by uuid, badging the extra rows `linked` / `inferred` with a dashed border. Restricted to `source='workspace'` tasks so board dispatch links never land in a plan's panel.

### Deviation: one arm added beyond the design

**`wsingest.linkRunSessions`** (~30 lines, same reconcile pass, no new ticker). The design's start+end calls leave the criterion true only when ingest happens to be caught up at one of two instants: at start the transcript does not exist yet, and at exit ingest may still be behind. The uuid is on the run row either way, so the scan finishes the job — which is what turns "the panel lists every run of this plan" from a race into a property. Reported rather than silently added because it is code the doc did not ask for.

### Test names

`internal/runcore`: `TestLinkSession_LinksWhenTheSessionIsIngested`, `..._ParksWhenTheSessionIsNotIngestedYet` (and re-links once ingest catches up), `..._IsIdempotent`, `..._IgnoresEmptyInputs`, `TestUpsertLink_ExplicitNeverDowngrades`, `TestStampPrimarySession_SetsOnceOnly`.

`internal/phaserun` / `internal/planrun`: `TestStart_LinksTheRunSessionToThePlan`, plus `TestStart_UningestedSessionLeavesNoLink`.

`internal/ingest`: `TestCaptureTodosSkipsEngineRunSessions` with three sub-cases — phase run, plan run, and the control ("a plain interactive session still captures"), which is what stops the two arms passing by capture being broken outright.

`internal/wsingest`: `TestScanInfersLinksFromPlanDirEdits`, `TestScanDoesNotInferLinksFromUnrelatedEdits`, `TestScanPlanDirInferenceNeverDowngradesExplicit`, `TestScanLinksRunSessionsFromTheirUUIDs`, `TestScanRunSessionLinkSkipsUningestedUUIDs`.

`internal/api`: `TestListEpics_LinkedSessions`, `..._LinkedSessionsEmptyIsAList`, `..._LinkedSessionsExcludesBoardTasks`.

### A real bug the tests caught before it shipped

Both new scans initially upserted **while iterating an open `Rows`**. The store runs on a single connection (`store.SetMaxOpenConns(1)`), so the write waits for the connection the read holds — forever. The wsingest test suite hung, which is how it was found; in production the symptom would have been "the workspace scan stopped running", with no error logged anywhere, from the first scan that saw a plan-dir edit. Both scans now collect and then write, with the reason in a comment. Every other scan in that file already had this shape — worth naming rather than silently copying, because the failure mode is a hang, not an error.

Also worth recording: the plan-dir match uses `LIKE ... ESCAPE '\'` with `%`/`_`/`\` escaped out of the path prefix. An unescaped `_` in a slug matches a SIBLING slug, i.e. a wrong link, which is worse than a missing one.

### No schema change

Stated explicitly because the phase prompt asked: none was needed. `task_sessions` (0006), the `run_session_uuid` columns (0034/0040/0043) and `file_changes` (0001) all already existed.

### Verification

- `go vet ./...` clean.
- `go test ./internal/{runcore,dispatch,phaserun,planrun,ingest,wsingest,api} -count=1` — all seven green.
- `make test` green.
- `cd web && npm run build` green (tsc --noEmit + vite). The two mock epics gained `linkedSessions` so the mock UI shows the union too.

### Hand-off to Phases 4 and 5

Both remaining phases can now run in parallel (4 depends on 2+3, 5 on 2 alone). For Phase 4: nothing in Go writes workspace task dirs yet — `taskcap` is storage-only, and wsingest's single write is still the checkbox tick — so the micro-plan writer really is greenfield, with `api/epics.go:writePlanDocFile` and `api/epic_lifecycle.go`'s card README contract as the two style guides. `runcore.LinkSession` is available for a micro-plan's own dispatched session. For Phase 5: `runcore.WorktreeManager` and the branch minters are in place, and `verify` already spawns through runcore.
