# Phase 4 — Project-Workspace IA + Board UI + Status Bar

**Repo:** `/Volumes/Work/swarmery` (all work in `tools/swarmery/web/`)
**Branch:** `feat/project-workspace-ia` (from fresh `main`; needs Phase 1 API merged; live dispatch states light up after Phase 3)
**Depends on:** Phase 1 (tasks API/WS); Phase 3 for live states (UI degrades gracefully without it)
**Estimate:** 2 d

## Objective

Fusion's strongest UX decision, adapted: a two-level IA. Global fleet level stays as-is; picking a project enters a **project workspace** (`/p/{slug}/…`) where the sidebar rescopes to that project. Inside it: a kanban Board driven by the Phase 1/3 API, quick-entry in the Triage column, a task detail drawer, and a persistent status bar (`Waiting n · Running n · Blocked n`).

## Design

### Routing (`web/src/main.tsx`)

Add a nested route tree; all existing global routes unchanged:

```tsx
<Route path="/p/:slug" element={<ProjectWorkspaceLayout/>}>
  <Route index element={<ProjectOverview/>} />        // existing ProjectDetail content, rehomed
  <Route path="board" element={<Board/>} />           // NEW
  <Route path="sessions" element={<Sessions scoped/>} />
  <Route path="plans" element={<PlansPlaceholder/>} />  // filled by Phase 10
  <Route path="architecture" element={<Architecture scoped/>} />
  <Route path="serena" element={<Serena scoped/>} />
  <Route path="graphify" element={<Graphify scoped/>} />
  <Route path="retro" element={<Retro scoped/>} />
  <Route path="analytics" element={<Analytics scoped/>} />
  <Route path="settings" element={<ProjectSettings/>} /> // plugins toggles + detach (from ProjectDetail)
</Route>
```

`scoped` = the existing pages already accept a project filter (query param / prop); the layout provides `projectId` via context (`web/src/workspace/ProjectContext.tsx`). Do NOT fork page components — wrap them.

### New components (`web/src/workspace/`, `web/src/pages/Board.tsx`)

| Component | Content |
|---|---|
| `ProjectWorkspaceLayout` | Left sidebar (Overview, Board, Sessions, Plans, Architecture, Serena\*, Graphify\*, Retro, Analytics, Settings; \*only when the tool is provisioned — reuse `/api/tools` feed), `ProjectSwitcher` on top, `StatusBar` bottom, `<Outlet/>`. |
| `ProjectSwitcher` | Dropdown: search input + project list (from existing projects store/API) + "All projects →" link back to global `/projects`. Fusion pattern from screenshot. |
| `StatusBar` | Fixed bottom strip: `● Waiting {n} · ● Running {n} · ● Blocked {n}` for the current project + dispatcher state chip (`paused`/`active`, from `GET /api/dispatch`) + daemon version. Data: derive counts from board tasks (`todo`+`triage` = waiting, `in_progress` = running, `paused|user_paused|BLOCKED` = blocked) — computed client-side from the board query + `task_updated` WS. |
| `Board` | Six columns (Triage, Todo, In Progress, In Review, Done, Archived — Done sorted by `column_moved_at` desc; Archived lazy: loads on first expand). Native HTML5 drag&drop (Fusion's choice — no dnd lib): dragstart serializes task id, column drop → `PATCH /api/tasks/{id} {boardColumn}` optimistic with revert on 4xx. |
| `TaskCard` | Title, id chip, priority dot, model chip (if set), verdict badge (pass=green/fail=red/inconclusive=amber, Phase 6), `dispatch_error` warning icon w/ tooltip, session link (→ `/sessions/{id}`) when linked, cost (from linked session rollup if available), paused badge. |
| `QuickEntry` | Inline input at the top of Triage: title → Enter creates (`POST /api/tasks`, prompt=title for now) — no modal (Fusion pattern). "Open full editor" link → drawer in create mode. |
| `TaskDrawer` | Right-side drawer (reuse the detail-rail pattern from SessionDetail): editable title/prompt/priority/model (select: default/fable/opus/sonnet/haiku → PATCH `model`)/file scope (chips)/dependencies (task picker); actions: Move to Todo, Pause/Resume (`user_paused`), Archive; read-only: branch, worktree path, dispatch error, verdict + detail, linked session link. |

### Live updates

Subscribe to `task_updated` in the existing WS client (`web/src` ws hook) → patch the board query cache by task id (no refetch storms). Falls back to refetch-on-focus.

### Mock data

Extend `web/src/mock/data.ts` with board tasks in every column incl. one with verdict/fail and one paused — the SPA must demo without a daemon (existing convention).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/project-workspace-ia off fresh main (Phase 1 merged). Work only inside tools/swarmery/web/.

Read first:
- web/src/main.tsx (route table), the WS client hook (grep "task_updated" won't exist yet — find where session_updated is handled), web/src/pages/ProjectDetail.tsx (content to rehome into Overview/Settings), web/src/pages/Serena.tsx (scoped-page prop pattern), web/src/api/types.ts, web/src/mock/data.ts.
- Phase doc phase-4-board-ui.md in …/2026/07/24/fusion-inspired-orchestration/plan/ — component table is normative.

Tasks:
1. Types: add Task DTO (all Phase 1 fields, camelCase) + api client calls (listBoardTasks, createTask, patchTask, getDispatchStatus) in web/src/api/.
2. ProjectContext + ProjectWorkspaceLayout + ProjectSwitcher + StatusBar under web/src/workspace/; nested /p/:slug routes per the phase doc; sidebar tool entries gated by the /api/tools feed exactly like the current global sidebar does.
3. Board page + TaskCard + QuickEntry + TaskDrawer per the component table. Native HTML5 DnD, optimistic column moves with revert on error toast. Done column sorted by columnMovedAt desc; Archived lazy-loaded.
4. WS: handle task_updated → update board cache in place.
5. Mocks for demo mode; keep typecheck strict.
6. Link the global Projects page rows to /p/{slug} (row click) — keep the existing detail route working with a redirect to /p/{slug}.
7. Verify: cd tools/swarmery/web && npm run build (includes tsc --noEmit) green. Manual smoke vs live daemon: create task via QuickEntry, drag to Todo, watch it dispatch (if Phase 3 deployed), status bar counts move.

Report back: routes added, components created, how ProjectDetail was rehomed, build output, smoke results.
```

## Acceptance criteria

- [ ] `/p/{slug}/board` renders six columns; QuickEntry creates a Triage task in one keystroke flow; drag Triage→Todo issues the PATCH (optimistic, reverts on error).
- [ ] Project switcher searches and switches projects without leaving workspace mode; global pages remain untouched at their old routes.
- [ ] Status bar shows live waiting/running/blocked for the current project and the dispatcher pause chip; counts update via WS without refresh.
- [ ] TaskDrawer edits title/prompt/priority/model/fileScope/dependencies; Pause/Resume toggles `user_paused`; card shows verdict badge + dispatch error tooltip when present.
- [ ] Serena/Graphify/Architecture entries appear in the sidebar only for provisioned projects.
- [ ] `npm run build` green (strict TS); demo mode (mocks) renders the full board.
