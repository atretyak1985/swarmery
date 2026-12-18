# Phase 5 — New-Task modal (replaces QuickEntry) + capture badges on the Board

**Repo:** /Volumes/Work/swarmery
**Branch:** `feat/board-new-task-modal` (off `dev`, after phase 1 merges; independent of 2–4)
**Depends on:** phase 1 (API `agent` field, `origin` in DTO)
**Estimate:** 1 day

## Objective

Replace the inline `QuickEntry` input entirely with a "+ New task" button opening a creation modal (title, prompt, **agent picker**, model, priority, playbook, file scope, dependencies, target column), and render capture provenance on the board: a "from session" badge on captured cards plus a source-session link in the TaskDrawer.

## Design

### New component `web/src/workspace/NewTaskModal.tsx`

- Follow the established modal pattern — read `web/src/components/AttachModal.tsx` and `ImproveModal.tsx` for overlay/focus/Escape conventions and `components/ui.tsx` primitives. Dark/light theme via existing tokens.
- Fields:
  - **Title** (required, autofocus) and **Prompt** (textarea; empty → defaults to title, same as QuickEntry did).
  - **Agent**: select fed by `fetchAgentRoster(projectId)` (`web/src/api/agentHub.ts` l.24, `GET /api/agents/hub`). Show `@name` + scope chip (global/project); "none" default. Send `agent` in `CreateBoardTaskInput`.
  - **Model**: reuse the exact option list TaskDrawer hardcodes (`web/src/workspace/TaskDrawer.tsx` l.19: `default/fable/opus/sonnet/haiku`) — extract that list into a shared constant in `web/src/workspace/boardModel.ts` and import it in both places (DRY).
  - **Priority** (`urgent/high/normal/low`), **Playbook** (`usePlaybooks(projectId)` from `workspace/PlaybookPicker.tsx`), **File scope** (chips) and **Dependencies** (T-id chips) — mirror TaskDrawer's editors; extract chip editors to shared components if a straight reuse isn't possible.
  - **Column**: `triage` (default) or `todo` ("start immediately" — dispatcher picks it up).
- Submit → `createBoardTask` → `addTask` from `useBoard` (`web/src/workspace/useBoard.ts`) → close. Error → inline message, modal stays open.
- Accessibility: focus trap, `Esc` closes, `Enter` in title submits, labeled controls (existing a11y bar in this repo).

### Board wiring — `web/src/pages/Board.tsx`

- Remove the `QuickEntry` mount (l.165–167); render a "+ New task" button in the same Triage-column slot (and keep it visible when Triage is empty).
- **`?compose=` deep-link:** Board currently passes compose text into QuickEntry (Agent Hub RunNow → `/p/{slug}/board?compose=@<agent>:`). Preserve the contract: on mount with `compose` present, open the modal prefilled — parse a leading `@<name>:` into the agent picker selection (validate against the loaded roster; unknown → leave in prompt text), remainder into title. Update `web/src/pages/agent-hub/RunNow.tsx` only if its comment/copy references "quick entry".
- Delete `web/src/workspace/QuickEntry.tsx` once nothing imports it (`grep -r QuickEntry web/src`).

### Badges + drawer link

- `web/src/workspace/TaskCard.tsx`: when `task.origin === 'session'` (or `'llm'`), render a compact badge ("from session" / "suggested") alongside the existing priority/model chips.
- `web/src/workspace/TaskDrawer.tsx`: show read-only **Agent** (editable select, same roster source — it's PATCH-mutable per phase 1) and, for captured cards, a "Source session" link to `/sessions/{originSessionId}` (verify the exact detail route in `web/src/App`/router before hardcoding; SessionDetail is the target page).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Create branch feat/board-new-task-modal off dev (phase 1 merged — BoardTask has agent/origin/originSessionId; createBoardTask accepts agent). Work only under tools/swarmery/web/.

Read first:
- web/src/pages/Board.tsx (QuickEntry mount l.165–167, compose handling)
- web/src/workspace/QuickEntry.tsx, TaskDrawer.tsx (model list l.19, chip editors, PlaybookSelect), TaskCard.tsx, useBoard.ts (addTask), boardModel.ts
- web/src/components/AttachModal.tsx and ImproveModal.tsx (modal conventions), components/ui.tsx
- web/src/api/agentHub.ts (fetchAgentRoster), web/src/api.ts (createBoardTask l.698, CreateBoardTaskInput l.684)
- web/src/pages/agent-hub/RunNow.tsx (compose deep-link producer)
- The app router (find the SessionDetail route path).

Tasks:
1. Extract the TaskDrawer model option list into a shared constant in boardModel.ts; import from both TaskDrawer and the new modal.
2. Build workspace/NewTaskModal.tsx per the phase doc (fields, roster-fed agent select, validation, a11y, error handling, addTask on success).
3. Replace QuickEntry in Board.tsx with a '+ New task' button opening the modal; implement ?compose= prefill incl. '@<name>:' → agent-picker parsing; delete QuickEntry.tsx after confirming zero imports.
4. TaskCard: 'from session' badge for origin !== 'manual'. TaskDrawer: agent select (PATCH agent) + 'Source session' link for captured cards.
5. Strict typing throughout (no any); reuse existing hooks/components; match surrounding Tailwind idiom in both themes.

Verify:
- cd tools/swarmery/web && npm run build   (tsc --noEmit + vite)
- Manual smoke against the live daemon (make dev or the running :7777): open Board → '+ New task' → create with agent+model → card appears without refresh; ?compose=@tech-lead: pre-selects the agent; grep -r QuickEntry web/src returns nothing.
- git status in your worktree before finishing; conventional commit (feat(swarmery): ...).

Report back: files added/changed, the SessionDetail route used, and screenshots/notes from the manual smoke.
```

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] "+ New task" opens the modal; creating with title/prompt/agent/model/priority/playbook/fileScope/deps/column lands the card in the chosen column live (WS or optimistic add, no refresh).
- [x] Agent picker is fed by `GET /api/agents/hub` and the created task round-trips `agent` (visible in TaskDrawer, editable there).
- [x] `QuickEntry.tsx` is deleted; `grep -r QuickEntry web/src` is empty; the `?compose=@<agent>:` deep-link opens the modal with the agent pre-selected.
- [x] Captured cards (`origin !== 'manual'`) show the "from session" badge on the card and a working "Source session" link in the drawer.
- [x] Model options come from one shared constant used by both the modal and TaskDrawer.
- [x] Keyboard: Esc closes, Enter-in-title submits, focus is trapped; both themes render correctly.
- [x] `npm run build` green (tsc strict + vite).

## Completion Report

**Status:** shipped — all 7 acceptance criteria ticked and verified.
**Commit:** `1103c55` *feat(swarmery): New-task modal replaces QuickEntry, capture badges on the board* (branch `swarm/phase-428`, worktree `~/.swarmery/worktrees/-Volumes-Work-swarmery/phase-428`; not pushed, no PR).

### What shipped

| File | Change |
| --- | --- |
| `web/src/workspace/NewTaskModal.tsx` | **new** — the creation form: title (autofocus, Enter submits), prompt (empty → falls back to the title), agent, model, priority, playbook, file scope, dependencies, target column (Triage default / Todo = "start immediately"). Esc closes, focus trapped, inline error keeps the modal open on a failed POST, success goes through `useBoard.addTask`. Exports the pure `parseCompose()` used for the deep-link. |
| `web/src/workspace/AgentPicker.tsx` | **new** — `useAgentRoster` (GET `/api/agents/hub`) + `AgentSelect` + `AgentHint`. Client-side scope filter mirrors `resolveAgentName` in `internal/api/tasks_board.go` (global OR this project), folding same-named rows to one option so the picker can't offer a name the POST would 400 on. |
| `web/src/workspace/TaskFields.tsx` | **new** — `FieldLabel` + `ChipEditor` extracted verbatim from TaskDrawer, now shared with the modal. |
| `web/src/workspace/boardModel.ts` | `TASK_MODELS` (`default/fable/opus/sonnet/haiku`) and `TASK_PRIORITIES` — one list, imported by TaskDrawer and NewTaskModal. |
| `web/src/pages/Board.tsx` | QuickEntry mount → "+ New task" button in the Triage slot (visible when Triage is empty); `?compose=` now opens the modal prefilled instead of seeding an input. |
| `web/src/workspace/TaskCard.tsx` | `OriginBadge` — "⟲ from session" (`origin='session'`) / "⟲ suggested" (`'llm'`); manual cards unchanged. |
| `web/src/workspace/TaskDrawer.tsx` | Agent `<select>` (PATCH-mutable, in the dirty check and the Save payload), "❯ source session →" `<Link to="/sessions/{originSessionId}">` for captured cards, local ChipEditor/FieldLabel/MODELS/PRIORITIES replaced by the shared ones. |
| `web/src/workspace/QuickEntry.tsx` | **deleted**. |
| `PlaybookPicker.tsx`, `useBoard.ts`, `api.ts`, `pages/agent-hub/RunNow.tsx` | Doc-comment updates so `grep -r QuickEntry web/src` is empty; `PlaybookSelect` lost its `compact` variant (QuickEntry was its only user). |

**SessionDetail route used:** `/sessions/:id` (`main.tsx` l.148 fleet mount / l.256 project mount). `fetchSession` takes the param as a string and the page accepts a numeric session id as well as a uuid — same form `pages/Approvals.tsx` l.468 already links with.

### Verification

- `cd tools/swarmery/web && npm run build` → `tsc --noEmit` clean, `vite build ✓ built in 248ms` (strict TS: `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`; no `any` added).
- `grep -rn QuickEntry tools/swarmery/web/src` → `(no matches)`.
- **Live smoke** — the installed daemon on `:7777` predates phase 1 (its board DTO has no `agent`/`origin`), so the smoke ran against a **throwaway copy** of the DB: `swarmery backup --out /tmp/phase428-smoke.db`, then a binary built from this worktree served it on `:7788` with `SWARMERY_DISPATCH=off SWARMERY_AUTOVERIFY=off SWARMERY_HANDOFF=off`, with `SWARMERY_PORT=7788 vite` on `:5200`. The production daemon and its DB were never touched; both processes, the copy and the binary were removed afterwards.
  - "+ New task" → filled title/prompt/`@core:tech-lead`/opus/high/quick-fix/**Todo** → card appeared in Todo with no refresh: `TODO | 1 | Phase 5 smoke — new task modal | T-qw3zvi | opus | ▤ quick-fix`.
  - API round-trip: `{"ext":"T-qw3zvi","agent":"core:tech-lead","model":"opus","playbook":"quick-fix","priority":"high","col":"todo","origin":"manual"}`.
  - Drawer: agent select showed `core:tech-lead` with 52 options; changing it to `core:debugger` + Save → `agent after PATCH: core:debugger`.
  - Capture provenance (row flipped to `origin='session', origin_session_id=930` in the copy DB): card rendered `⟲ from session`; drawer link `❯ source session → /sessions/930` navigated to the live SessionDetail page.
  - Deep link `?compose=@core:tech-lead: rebuild the index` → modal open, `agent="core:tech-lead"`, `title="rebuild the index"`, focus on title (the colon-bearing plugin name parses correctly). Unknown name `?compose=@no-such-agent: …` → agent `""`, full text left in the title.
  - Keyboard: Esc closed the modal; Tab from the last control wrapped to "close" and Shift+Tab back to "create task", both inside the dialog; Enter in the title created `T-q0iybg` into Triage.
  - Themes: dialog tokens flip correctly — dark `panelBg rgb(19,21,25)` / brand `rgb(232,161,58)`, light `panelBg rgb(255,255,255)` / brand `rgb(147,89,12)`. The light-mode screenshot appeared to show the playbook verify-chip overlapping its description; measured in the DOM it does not — chip `[361,452]`, description `[458,839]` (PNG text-rendering artifact, no defect).

### Deviations / notes

- **Base branch.** The doc assumes phase 1 is merged to `dev`; it is not — phases 1–4 live on the run's integration branch `swarm/plan-67`. Rather than block, this worktree fast-forwarded onto `swarm/plan-67` (`22888a3..07ddd1f`) and the phase-5 commit sits on top. Merging `swarm/phase-428` back into `swarm/plan-67` is therefore a clean fast-forward; **do not** merge this branch straight into `dev` without phases 1–4.
- Extracted `TASK_PRIORITIES` alongside `TASK_MODELS` (doc only asked for models) — same duplication, same fix.
- Removed `PlaybookSelect`'s `compact` prop: QuickEntry was its only caller, so it became dead code.
- Chip editors were reused via extraction (`TaskFields.tsx`), which the doc allowed as the fallback; no behaviour change to the drawer's editors.
- No web unit tests added: this package has no test runner wired (`package.json` has no `test` script and `tsconfig` excludes `*.test.ts*`); `parseCompose` and `selectableAgents` are exported as pure functions so they are ready for one when it lands.
- The agent picker fetches the roster per mount (modal and drawer each); acceptable at this size (~50 rows), and it mirrors `usePlaybooks`. A shared cache is the obvious follow-up if the Board ever renders many drawers.
