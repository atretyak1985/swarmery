# Phase 3 — Sidebar UI: scoped badge + expandable list (read-only)

Status: Done

Repo: `/Volumes/Work/swarmery-wt-approvals` · branch `feat/project-scoped-approvals`
(off `main` @ `d33072b`) · code under `tools/swarmery/`
Depends on: Phase 2 (`useSessionProjectIndex`, scoped `fetchApprovals`)
Estimate: 3h (basis: one new ~90-line component + App.tsx wiring + browser
verification; analogous to existing sidebar sections; confidence MEDIUM)

## Goal

Render a project-scoped pending-approvals panel in the fleet sidebar
(`web/src/App.tsx`) — visible only when a project is selected, showing a live count
and an expandable list of that project's pending requests, plus a "N more in other
projects →" link so nothing becomes invisible (Overview.tsx:1008 invariant).
Actions (approve/deny) are Phase 4 — this phase is read-only rendering + live count.

## Files to Create / Files to Modify

- New: `tools/swarmery/web/src/components/ProjectApprovalsSection.tsx`
- Modify: `tools/swarmery/web/src/App.tsx` (add `useScope()`, mount the new
  component, lines ~13-34 imports and ~291-325 the desktop `<nav>` body)

## Implementation Details

`App.tsx` currently has **no** `useScope()` call (D1) — add the import and the hook
call inside `AppShell`, then mount the new section as a sibling right after the
`sections.filter().map()` block closes (`:323`), before the `bottomItems` div
(`:325`):

```tsx
// near the top of App.tsx, alongside the existing imports
import { useScope } from './lib/scope';
import { ProjectApprovalsSection } from './components/ProjectApprovalsSection';

// inside AppShell(), near the other hooks (e.g. after `const { health, unreachable } = useHealth();`)
const { scope, scopeProject } = useScope();
```

```tsx
            ))}
          {scope !== null && (
            <ProjectApprovalsSection
              scope={scope}
              scopeSlug={scopeProject?.slug ?? scope}
              totalPending={pendingCount}
            />
          )}
          {/* System / Docs / Settings, pinned to the bottom of the rail. */}
          <div className="mt-auto flex flex-col gap-0.5 pt-3">
```

`pendingCount` already exists in `AppShell` (`const pendingCount = pendingIds.size;`,
line 184) — pass it straight through, no new state needed for the "more in other
projects" count.

**New component** `components/ProjectApprovalsSection.tsx`:

```tsx
// Project-scoped pending-approvals panel for the fleet sidebar — additive to the
// existing global Approvals nav badge in App.tsx, never a replacement. Renders
// only when a project is selected (App.tsx gates on scope !== null), so the
// unscoped behaviour (global badge, all pending visible) is unchanged. Per the
// invariant at pages/Overview.tsx:1008 ("a pending approval must never be
// invisible"), this panel narrows what's SHOWN here; it never hides another
// project's pending rows from the app — the footer link always routes there.

import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import type { PermissionRequest, WSMessage } from '../api/types';
import { fetchApprovals } from '../api';
import { useSessionProjectIndex } from '../lib/sessionProjects';
import { applyPermissionMessage, useLiveUpdates } from '../lib/ws';

/** Minimum gap between unknown-session re-resolution attempts. Approvals are
 * human-gated and rare, so 10s is generous for the legitimate "session started
 * after our last /api/sessions fetch" case while capping the pathological
 * out-of-window case at 2 requests per window instead of 2 per frame. */
const MISS_COOLDOWN_MS = 10_000;

export function ProjectApprovalsSection({
  scope,
  scopeSlug,
  totalPending,
}: {
  /** useScope().scope, passed verbatim to fetchApprovals's ?project= — the
   * server matches slug, id, and kebab name alike (lib/scope.tsx contract). */
  scope: string;
  /** scopeProject?.slug ?? scope — the DB path slug WS rows carry; NEVER compare
   * WS payloads against the raw `scope` value (lib/scope.tsx:33-40). */
  scopeSlug: string;
  /** Fleet-wide pending count — AppShell's existing unscoped badge state. */
  totalPending: number;
}): JSX.Element {
  const [requests, setRequests] = useState<PermissionRequest[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const { bySessionId, refresh: refreshSessions } = useSessionProjectIndex(true);
  /** Guards the unknown-session miss path against a refetch storm (pre-mortem R3). */
  const lastMissRef = useRef(0);

  const load = useCallback((): void => {
    fetchApprovals('pending', scope)
      .then(setRequests)
      .catch(() => setRequests(null)); // endpoint unavailable → hide, not crash
  }, [scope]);
  useEffect(load, [load]);

  const onMessage = useCallback(
    (msg: WSMessage): void => {
      if (msg.type !== 'permission_requested' && msg.type !== 'permission_resolved') return;
      const session = bySessionId.get(msg.payload.sessionId);
      if (session === undefined) {
        // Unknown session: never guess membership — re-resolve from the server.
        //
        // /api/sessions returns the NEWEST 100 sessions (measured) while the DB
        // may hold thousands. A session that just started is at the TOP of that
        // window, so refreshing resolves the common case. A session OLDER than
        // the window can never be resolved by retrying — so without a guard,
        // every frame for it would fire 2 requests forever (tech-lead pre-mortem
        // R3). Rate-limit the miss path to once per MISS_COOLDOWN_MS; the list
        // stays correct regardless because load() is server-authoritative via
        // the Phase 1 ?project= filter.
        const now = Date.now();
        if (now - lastMissRef.current >= MISS_COOLDOWN_MS) {
          lastMissRef.current = now;
          refreshSessions();
          load();
        }
        return;
      }
      if (session.projectSlug !== scopeSlug) return; // belongs to another project
      setRequests((prev) => {
        if (prev === null) return prev;
        if (msg.type === 'permission_resolved') return prev.filter((r) => r.id !== msg.payload.id);
        return applyPermissionMessage(prev, msg); // permission_requested: upsert
      });
    },
    [scopeSlug, bySessionId, refreshSessions, load],
  );
  useLiveUpdates(onMessage, load);

  if (requests === null) return <></>;
  const count = requests.length;
  const others = Math.max(0, totalPending - count);

  return (
    <div className="flex flex-col gap-0.5">
      <div className="mt-4 mb-1 px-3 font-mono text-[10px] font-medium tracking-[0.14em] text-ink-faint uppercase">
        Project approvals
      </div>
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        aria-expanded={expanded}
        disabled={count === 0}
        className="flex h-[38px] items-center gap-3 rounded-[10px] border border-transparent px-3 text-ink-dim transition-colors hover:bg-surface2/50 hover:text-ink disabled:cursor-default disabled:hover:bg-transparent disabled:hover:text-ink-dim"
      >
        <span className="w-[16px] shrink-0 text-center text-[16px] leading-none" aria-hidden="true">
          {expanded ? '▾' : '▸'}
        </span>
        <span className="truncate text-[13.5px] font-medium">Pending here</span>
        {count > 0 && (
          <span className="ml-auto flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-amber px-[5px] font-mono text-[10px] font-bold text-bg">
            {count}
          </span>
        )}
      </button>
      {expanded && count > 0 && (
        <div className="flex flex-col gap-1.5 px-2 py-1.5">
          {requests.map((r) => (
            <Link
              key={r.id}
              to={`/sessions/${String(r.sessionId)}`}
              className="rounded-md border border-amber/30 bg-surface px-2.5 py-1.5 font-mono text-[11px] font-bold text-ink transition-colors hover:bg-surface2"
            >
              {r.toolName}
            </Link>
          ))}
        </div>
      )}
      {others > 0 && (
        <Link
          to="/approvals"
          className="px-3 py-1 font-mono text-[10.5px] text-ink-faint transition-colors hover:text-ink-dim"
        >
          {others} more in other projects →
        </Link>
      )}
    </div>
  );
}
```

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery-wt-approvals (worktree, branch feat/project-scoped-approvals off main @ d33072b)
Work under: /Volumes/Work/swarmery-wt-approvals/tools/swarmery/web/src/

Read first:
- App.tsx whole file (nav structure, pendingCount/pendingIds state, the sections.filter().map() block at lines 291-323, the insertion point before bottomItems at line 325)
- lib/scope.tsx (useScope, scopeProject.slug contract)
- lib/sessionProjects.ts (Phase 2's useSessionProjectIndex — must already exist; if missing, stop and report Phase 2 is incomplete)
- api.ts fetchApprovals (Phase 2's project param — must already exist)
- lib/ws.ts (useLiveUpdates, applyPermissionMessage)
- mock/data.ts mockSessions fixtures (3 projects: swarmery/orders-api/example-app) for manual verification

Tasks:
1. Create web/src/components/ProjectApprovalsSection.tsx exactly as specified in this phase doc's Implementation Details.
2. In App.tsx: import useScope and ProjectApprovalsSection; call `const { scope, scopeProject } = useScope();` inside AppShell; mount `<ProjectApprovalsSection scope={scope} scopeSlug={scopeProject?.slug ?? scope} totalPending={pendingCount} />` guarded by `scope !== null` as a sibling right after the sections map closes and before the bottomItems div, exactly as shown in this phase doc.
3. Run `cd /Volumes/Work/swarmery-wt-approvals/tools/swarmery/web && npm run build` — must exit 0.
4. Start the mock dev server (`VITE_MOCK=1 npm run dev` or the project's existing `run`/browser-verification skill) and use Playwright/browser tools to: select project "swarmery" via the Sessions page's ScopeChip (or ?scope=swarmery in the URL), confirm the new "Project approvals" section appears in the sidebar with count 1 (fixture pending id 41 → session 3 → swarmery), expand it and confirm the Bash row renders, then switch scope to "orders-api" and confirm the count changes to reflect fixture pending id 42 → session 1. Confirm switching scope to "all projects" (scope=null) makes the section disappear entirely (unscoped nav badge unaffected).
5. Confirm the mobile bottom nav (resize viewport <desk breakpoint) shows no change — the section only renders inside the desktop `<nav>`.

Verification commands (run from /Volumes/Work/swarmery-wt-approvals/tools/swarmery):
- cd web && npm run build
- Browser verification per task 4 (Playwright MCP or the project's browser-verification skill) — no automated test exists for App.tsx nav (7 test files, none touch it), so this manual pass is the safety net.

TICK CONTRACT: This phase doc lives at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/10/project-scoped-approvals/plan/phase-3-sidebar-ui.md
— the platform renders its Status and checkboxes live. Before task 1, edit this doc's
`Status:` header line from `Pending` to `In progress`. The moment each numbered
task's verification passes, edit this doc again and flip that task's Acceptance
Criteria checkbox from `- [ ]` to `- [x]` — one edit per completed task, immediately,
never batched at the end. When the last checkbox is ticked, fill in this doc's
`## Completion Report` section (what shipped, files/commits touched, verification
output, any deviations).

Report back: paste the `npm run build` output, a screenshot or description of the expanded panel for at least one scoped project, and confirmation the section is absent when scope is null.
```

## Dependencies

Phase 2 (`useSessionProjectIndex`, `fetchApprovals(status, project)`).

## Acceptance Criteria

- [x] `web/src/components/ProjectApprovalsSection.tsx` exists and exports
      `ProjectApprovalsSection`
- [x] `App.tsx` calls `useScope()` and mounts the component guarded by
      `scope !== null`, in the exact insertion point shown in this doc
- [x] `cd web && npm run build` exits 0
- [x] Browser check: selecting a scoped project shows the correct pending count
      and an expandable list of that project's requests only (verified against
      mock fixtures spanning ≥2 projects)
- [x] Browser check: switching to "all projects" (scope = null) hides the section
      entirely; the existing global Approvals nav badge is unaffected
- [x] Browser check: mobile viewport (<desk breakpoint) shows no visual change
      from this phase

## Notes

- No approve/deny yet — rows are plain links to the session (Phase 4 adds
  inline actions and richer row content).
- If a WS message's `sessionId` is not yet in the local session index, the
  component refreshes both the index and the request list rather than guessing
  membership (R2 in the plan README) — but that miss path is **rate-limited to
  once per `MISS_COOLDOWN_MS`** (tech-lead pre-mortem R3). Rationale: `/api/sessions`
  returns only the newest 100 sessions (measured) out of ~1400, so a *new* session
  is resolved by the refresh, while a session *older* than that window never can
  be — without the guard, every frame for it would fire 2 requests forever.
  Correctness does not depend on the index: `load()` is server-authoritative via
  the Phase 1 `?project=` filter.

## Completion Report

Status: [x] Done
Completed by: @implementation-agent
Date: 2026-08-10
Next step ready: Yes — Phase 4 (approve/deny actions) can build on this panel; the
one orchestrator follow-up is folding commit `2278d8e` from this run's worktree back
into `/Volumes/Work/swarmery-wt-approvals` (see Committed, below).

Changes made:
- `tools/swarmery/web/src/components/ProjectApprovalsSection.tsx` (new): project-scoped
  pending-approvals sidebar panel — server-filtered `fetchApprovals('pending', scope)`,
  WS-driven upserts via `applyPermissionMessage`/`useLiveUpdates`, unknown-session
  re-resolution rate-limited to once per `MISS_COOLDOWN_MS` (10s), expandable list of
  request rows linking to `/sessions/:id`, and a "N more in other projects →" footer
  link so nothing becomes invisible.
- `tools/swarmery/web/src/App.tsx`: added `useScope()` and `ProjectApprovalsSection`
  imports; added `const { scope, scopeProject } = useScope();` inside `AppShell`;
  mounted `<ProjectApprovalsSection scope={scope} scopeSlug={scopeProject?.slug ?? scope}
  totalPending={pendingCount} />` guarded by `scope !== null`, as a sibling right after
  the `sections.filter().map()` block closes and before the `bottomItems` div — exactly
  the insertion point specified in this doc.

Verification output:
- `cd web && npm run build` → exit 0 (`tsc --noEmit` then `vite build`, 880 modules
  transformed, `✓ built in 225ms`).
- Browser (Playwright MCP, `VITE_MOCK=1` dev server, http://localhost:5175):
  - `?scope=swarmery`: sidebar shows "Project approvals → Pending here [1]" +
    "3 more in other projects →" (fixture pending id 41 → session 3 → swarmery);
    expanding shows the "Bash" row linking to `/sessions/3`; global "Approvals [4]"
    nav badge unaffected.
  - `?scope=orders-api`: count updates to "Pending here [1]" (fixture id 42 →
    session 1 → orders-api), "3 more in other projects →".
  - `?scope=` (all projects): the entire "Project approvals" section is absent from
    the sidebar; the global Approvals badge still reads 4.
  - Mobile viewport (390×844, <desk breakpoint): bottom nav renders unchanged (flat
    Overview/Sessions/Projects/Approvals/Routines/Analytics with the existing amber
    alert dot) — no trace of the new section, confirming it only mounts inside the
    desktop `<nav>`.
  - Console: zero errors from app code (one pre-existing, unrelated favicon 404).
  - Observed the mock expiry sweep (`sweepMockExpiry`) live-decrementing the pending
    count via `permission_resolved` WS frames mid-session (unrelated to this change,
    confirms the WS reducer path works) — some of the above screenshots were retaken
    after a fresh navigate to land inside each fixture's short mock expiry window.

Deviations:
- Environment: this execution ran in an isolated worktree
  (`/Volumes/Work/swarmery/.claude/worktrees/agent-a86e974346df72236`) auto-created by
  the dispatching agent's `isolation: worktree`, rather than the pre-existing
  `/Volumes/Work/swarmery-wt-approvals` worktree named in the step brief (the sandbox
  refuses git operations targeting any directory outside the agent's own worktree, so
  work could not be redirected there). The worktree was freshly branched off `main` @
  `d33072b` and lacked the Phase 1/2 commits; fast-forward merged
  `feat/project-scoped-approvals` (`e2a4e45`, `c5d69ee`) into it — a clean
  `git merge --ff-only`, no conflicts, no code changes — before starting Phase 3 work,
  so the implementation builds on the actual landed Phase 1/2 code rather than a fork
  of it. `web/node_modules` (git-excluded symlink) did not exist in the fresh worktree;
  created it pointing at the same shared `node_modules` the sibling worktree uses
  (`/Volumes/Work/swarmery/tools/swarmery/web/node_modules`), mirroring the existing
  convention, so `npm run build` could resolve `tsc`/`vite`.
- No functional deviations from the phase doc's Implementation Details — the component
  and the `App.tsx` edits were applied verbatim as specified.

Deferrals: None — approve/deny actions are explicitly out of scope for this phase
(Phase 4, per the doc's Notes section).

Committed: `2278d8e` "feat(swarmery): project-scoped pending-approvals sidebar panel"
(2 files changed, 142 insertions), explicit paths only (`ProjectApprovalsSection.tsx`,
`App.tsx`), on top of `c5d69ee`/`e2a4e45` in this worktree
(`/Volumes/Work/swarmery/.claude/worktrees/agent-a86e974346df72236`, branch
`worktree-agent-a86e974346df72236`, forked from `main`@`d33072b` then fast-forward
merged onto `feat/project-scoped-approvals`). Working tree clean after commit.
No push, no PR — orchestrator to fold this commit back into `feat/project-scoped-approvals`
(the branch named in the original step brief), since this run could not write there
directly (see Deviations). [VERIFY] As of this report, `/Volumes/Work/swarmery-wt-approvals`
(the worktree path named in the brief) no longer exists on disk (`ls` → "No such file or
directory"; also absent from `git worktree list`) — it was present and on branch
`feat/project-scoped-approvals` @ `c5d69ee` at the start of this run but is gone by the
end, presumably removed by another concurrent process in this shared checkout. The
`feat/project-scoped-approvals` branch ref itself still exists in the shared `.git`
(this agent's worktree fast-forward-merged from it); commit `2278d8e` sits on
`worktree-agent-a86e974346df72236` (this agent's own worktree/branch, `2278d8e` = ff-merge
of `feat/project-scoped-approvals` + this phase's commit). The orchestrator should either
fast-forward `feat/project-scoped-approvals` itself to `2278d8e`, or recreate the
`-wt-approvals` worktree from that branch and cherry-pick/merge `2278d8e` in.

