# Phase 4 — Three-lane board

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `feat/board-three-lanes`
**Depends on:** Phase 2 (quick actions), Phase 3 (review exits)
**Estimate:** 1 day

## Objective

Collapse the five-column kanban into three lanes that mirror how the board is actually used — **Inbox** (triage), **Working** (queued + running), **Review** — with Done/Archived as a history drawer. Remove drag-and-drop as the dispatch mechanism: actions move cards, not gestures. **No backend changes**: the `board_column` enum, the PATCH contract, and the dispatcher trigger (`board_column='todo'`) stay exactly as they are — this phase is a pure presentation collapse, which keeps it revertable and keeps Phases 1–3 independent of it.

## Design

### 4.1 Lane model — `web/src/workspace/boardModel.ts`

Add alongside the existing `BoardColumn` plumbing (do not remove the enum — the API still speaks it):

```ts
export type BoardLane = 'inbox' | 'working' | 'review';

export const LANE_OF: Record<Exclude<BoardColumn, 'done' | 'archived'>, BoardLane> = {
  triage: 'inbox',
  todo: 'working',
  in_progress: 'working',
  in_review: 'review',
};

export const LANE_TITLES: Record<BoardLane, string> = {
  inbox: 'Inbox',
  working: 'Working',
  review: 'Review',
};
```

`done` + `archived` render in the history drawer, not a lane.

### 4.2 Board page — `web/src/pages/Board.tsx`

- Three lane columns from `LANE_OF`. Inside **Working**, `todo` cards render under a muted "Queued — waiting for a dispatch slot" group header above `in_progress` cards; the queue group is ordered the way the dispatcher orders candidates (priority, then createdAt) so the display matches reality.
- **Remove the HTML5 drag-and-drop handlers** (`onDragStart`/`onDragOver`/`onDrop` and the `useBoard.ts` optimistic-move path they call). Movement happens through actions only:
  - Inbox: Run / Plan / Dismiss (Phase 2).
  - Working (queued): "Move back to Inbox", Pause/Resume, Edit.
  - Working (running): Pause, Open terminal (existing).
  - Review: Land / Re-run / Discard / Re-verify (Phase 3), plus a plain "Mark done" override (the existing PATCH).
  - Keep the per-card "move to" `<select>` in `TaskModal` as the keyboard-accessible escape hatch for any legal transition — it already exists and covers the odd manual case.
    > **Corrected during execution (2026-08-11):** the select never lived in `TaskModal` — it is `ColumnMenu` on the card (`TaskCard.tsx`). It was kept there, verified keyboard-accessible with all six columns.
- **History drawer**: a collapsed footer strip showing `done` count + `archived` count; expanding fetches archived lazily exactly as the current Archived column does (`?boardColumn=archived` fetch in `useBoard.ts` — keep that code path, re-point its trigger).
- The label filter (`?label=`), StatusBar, and Graph toggle are untouched.

### 4.3 State — `web/src/workspace/useBoard.ts`

Delete only the drag-specific optimistic-move helpers; the PATCH-based `moveTask(id, column)` stays (actions and the select call it). WS `task_updated` in-place patching is column-based and continues to work — lanes are derived at render time.

> **Premise found false during execution (2026-08-11, confirmed by review):** `useBoard.ts` never held drag-specific helpers — drag state (`draggingId`, `dropCol`) lived in `Board.tsx`, and `moveTask` was always shared with the card select. Nothing was deleted here; the drag handlers were removed from `Board.tsx`/`TaskCard.tsx` where they actually lived.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch feat/board-three-lanes cut from origin/main (Phases 2 and 3 must already be merged — verify TaskCard has the Run/Plan/Dismiss actions and TaskModal has the Review exits before starting; if not, STOP and report). Stage explicit paths only. This phase touches ONLY web/src — no Go changes.

Read first:
- tools/swarmery/web/src/pages/Board.tsx (current 5-column render + DnD handlers)
- tools/swarmery/web/src/workspace/useBoard.ts (optimistic move, WS patching, lazy archived fetch)
- tools/swarmery/web/src/workspace/boardModel.ts (columns, counts), TaskCard.tsx, TaskModal.tsx, StatusBar.tsx
- The design in this doc (sections 4.1–4.3) — follow it exactly.

Tasks, in order:
1. Add the lane model to boardModel.ts (section 4.1) with a unit test if the web test setup exists for boardModel (check for *.test.ts near it; if none exists, the tsc build is the bar — do not introduce a test framework in this phase).
2. Rework Board.tsx to three lanes + history drawer (section 4.2): queued group inside Working ordered by priority then createdAt; remove all drag handlers and their DOM attributes.
3. Prune useBoard.ts of drag-only helpers (section 4.3); keep moveTask and the lazy archived fetch (re-pointed to the drawer).
4. Wire the per-lane card actions listed in 4.2 — all of these already exist from Phases 2–3; this phase only places them.
5. Verify: cd tools/swarmery/web && npm run build. Then a manual smoke against the live daemon if it is running on :7777 (npm run dev): three lanes render, a triage card's Run moves it to the Working queued group, history drawer expands with archived cards. If the daemon is not running, note it and rely on the build.
6. Commit conventionally (feat(swarmery): …), push, open PR to main titled "feat(swarmery): three-lane board — inbox/working/review, actions replace drag".

Report back: what was deleted from useBoard.ts, smoke result or why it was skipped, any deviation with reason.
```

## Acceptance criteria

- [x] Board renders exactly three lanes (Inbox / Working / Review) plus a collapsed history drawer with done/archived counts; archived stays lazily fetched.
- [x] `todo` cards appear as a "Queued" group inside Working, ordered by priority then createdAt — matching dispatcher candidate order.
- [x] No drag-and-drop handlers remain in `Board.tsx`/`TaskCard.tsx`; all movement goes through card actions or the TaskModal select.
- [x] Every action listed in section 4.2 is present in its lane; no dead buttons.
- [x] Label filter, StatusBar counts, and Graph toggle behave as before.
- [x] `npm run build` (tsc + vite) green; no Go files touched; PR to `main` opened.

## Completion Report

**Status: DONE** — implemented 2026-08-11, independent review SPEC APPROVED / QUALITY APPROVED (no Critical/Important findings), PR [#219](https://github.com/atretyak1985/swarmery/pull/219) (`feat/board-three-lanes`) open against `main` with phases 1+2+3 merged in, so the PR diff is pure phase-4.

**What shipped** (6 files, all `web/src`, zero Go)
- Lane model in `boardModel.ts`: `splitLanes` + `compareDispatchOrder`, the Queued ordering verified byte-for-byte against the dispatcher's candidate query (priority asc → createdAt asc → id asc) and the server's priority scale — 16 new tests (boardModel suite 36/36).
- `Board.tsx`: three lanes + history drawer (done/archived counts, archived stays lazily fetched, re-pointed trigger); all HTML5 drag handlers removed (grep-clean across web/src).
- `TaskCard.tsx`: per-lane action rows — Inbox: Run/Plan/Dismiss · Queued: back-to-Inbox/Pause/Edit · Running: Pause/Terminal · Review: Review…/Mark done — sharing one button vocabulary; `ColumnMenu` kept as the keyboard escape hatch with all six columns.
- Label filter, StatusBar, Graph toggle untouched (empty diffs verified by review).

**Verification:** `npm run build` green; vitest 8 files / 112 tests pass; **live smoke on the running dashboard** — a11y snapshot showed exactly the three lane regions + history on `/p/swarmery/board`, real Done cards in the drawer on `/p/projectf/board`, 0 console errors.

**Deviations (all accepted by review):** nothing deleted from `useBoard.ts` — §4.3's premise was false (corrected in the doc above); `setActionError` exported for Pause/Resume error surfacing; the move-to select kept on the card where it actually lives (§4.2 corrected); a cosmetic `Running` group header added.

**Deferred / follow-ups:**
1. `PRIORITY_RANK` mirrors the server's priority scale without a drift test.
2. Pre-existing: an open history drawer shows stale counts after a bulk amnesty until re-toggled (3-line refetch follow-up).
