# Phase 4 — Sidebar inline approve/deny actions

Status: Done

Repo: `/Volumes/Work/swarmery-wt-approvals` · branch `feat/project-scoped-approvals`
(off `main` @ `d33072b`) · code under `tools/swarmery/`
Depends on: Phase 3 (`ProjectApprovalsSection`)
Estimate: 2.5h (basis: reuses `pages/Approvals.tsx`'s existing `resolve()`
state machine and `ApprovalContext` component verbatim, adapted into a smaller
row; confidence MEDIUM)

## Goal

Make each row in the sidebar's expandable pending list actionable — approve, deny
(with an inline optional reason, exactly like `pages/Approvals.tsx`'s `PendingCard`),
consistent with the existing session-level UI (D9). Reuse `ApprovalContext`,
`resolveApproval`, and the shared `OPTIMISTIC_STATUS` from Phase 2 — do not fork a
new resolve implementation.

## Files to Create / Files to Modify

- Modify: `tools/swarmery/web/src/components/ProjectApprovalsSection.tsx`
  (replace the plain `<Link>` rows with an actionable row component)

## Implementation Details

Add a `resolve` handler in `ProjectApprovalsSection` mirroring
`pages/Approvals.tsx:663-694`'s `resolve()` (optimistic patch, POST, reconcile on
failure by refetching) — pending-only list here, so a resolved row is simply
dropped rather than moved to history:

```tsx
import { useState } from 'react';
import { resolveApproval, type ApprovalAction } from '../api';
import { OPTIMISTIC_STATUS } from '../lib/approvals';
import { ApprovalContext } from './ApprovalContext';

// inside ProjectApprovalsSection, alongside the existing state:
const [busyId, setBusyId] = useState<number | null>(null);

const resolve = (request: PermissionRequest, action: ApprovalAction, reason?: string): void => {
  setBusyId(request.id);
  // Optimistic: a resolved row leaves the PENDING-only sidebar list immediately
  // (unlike Approvals.tsx, there is no local history to transfer it into).
  const nowResolved = OPTIMISTIC_STATUS[action] !== 'pending';
  if (nowResolved) {
    setRequests((prev) => (prev === null ? prev : prev.filter((r) => r.id !== request.id)));
  }
  resolveApproval(request.id, action, reason)
    .catch(() => {
      // 409 (resolved elsewhere / expired first) or transport failure — the
      // authoritative refetch reconciles either way (same posture as
      // Approvals.tsx:688-692).
      load();
    })
    .finally(() => setBusyId(null));
};
```

Replace the row rendering inside `{expanded && count > 0 && (...)}` with a small
per-row component using `ApprovalContext` for structured display plus inline
approve/deny (trimmed from `PendingCard`, `pages/Approvals.tsx:305-456` — omit the
"raw JSON" toggle, the AskUserQuestion form, and "always allow" shortcut, none of
which are required for the sidebar's compact footprint; `AskUserQuestion` requests
still render via the generic path and can be resolved from the full `/approvals`
page):

```tsx
function SidebarApprovalRow({
  request,
  busy,
  onResolve,
}: {
  request: PermissionRequest;
  busy: boolean;
  onResolve: (action: ApprovalAction, reason?: string) => void;
}): JSX.Element {
  const [denying, setDenying] = useState(false);
  const [reason, setReason] = useState('');

  return (
    <div className="rounded-md border border-amber/30 bg-surface px-2.5 py-2">
      <ApprovalContext
        request={request}
        sessionSlot={
          <Link
            to={`/sessions/${String(request.sessionId)}`}
            className="font-mono text-[10px] text-ink-dim transition-colors hover:text-brand"
          >
            open session →
          </Link>
        }
      />
      <div className="mt-2 flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          disabled={busy}
          onClick={() => onResolve('approve')}
          className="rounded-md border border-green/45 bg-green/12 px-2.5 py-1 font-mono text-[10.5px] font-bold text-green transition-colors hover:bg-green/20 disabled:opacity-50"
        >
          approve
        </button>
        <button
          type="button"
          disabled={busy}
          aria-expanded={denying}
          onClick={() => setDenying((v) => !v)}
          className="rounded-md border border-red/40 px-2.5 py-1 font-mono text-[10.5px] text-red transition-colors hover:bg-red/10 disabled:opacity-50"
        >
          deny{denying ? ' ▴' : ''}
        </button>
      </div>
      {denying && (
        <form
          className="mt-1.5 flex gap-1.5"
          onSubmit={(e) => {
            e.preventDefault();
            const trimmed = reason.trim();
            onResolve('deny', trimmed === '' ? undefined : trimmed);
          }}
        >
          <input
            type="text"
            autoFocus
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="reason (optional)"
            aria-label="deny reason"
            className="min-w-0 flex-1 rounded-md border border-line bg-field px-2 py-1 font-mono text-[10.5px] text-ink outline-none placeholder:text-ink-faint focus:border-red/40"
          />
          <button
            type="submit"
            disabled={busy}
            className="rounded-md border border-red/40 bg-red/10 px-2 py-1 font-mono text-[10.5px] font-semibold text-red transition-colors hover:bg-red/20 disabled:opacity-50"
          >
            confirm
          </button>
        </form>
      )}
    </div>
  );
}
```

Update the render call site:

```tsx
{expanded && count > 0 && (
  <div className="flex flex-col gap-1.5 px-2 py-1.5">
    {requests.map((r) => (
      <SidebarApprovalRow
        key={r.id}
        request={r}
        busy={busyId === r.id}
        onResolve={(action, reason) => resolve(r, action, reason)}
      />
    ))}
  </div>
)}
```

`ApprovalAction` and `resolveApproval` are exported from `api.ts`; `OPTIMISTIC_STATUS`
was moved to `lib/approvals.ts` in Phase 2 — import both, do not redeclare either.
Note `exactOptionalPropertyTypes`: `onResolve`'s `reason` param is already optional
(`reason?: string`), consistent with `PendingCard`'s own signature — no
`| undefined` widening needed since it's a function parameter, not an object prop.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery-wt-approvals (worktree, branch feat/project-scoped-approvals off main @ d33072b)
Work under: /Volumes/Work/swarmery-wt-approvals/tools/swarmery/web/src/

Read first:
- components/ProjectApprovalsSection.tsx (Phase 3's component — must already exist; if missing, stop and report Phase 3 is incomplete)
- pages/Approvals.tsx lines 252-456 (PendingCard) and 663-694 (resolve()) — the reference implementation this phase adapts
- components/ApprovalContext.tsx (whole file — reused as-is)
- lib/approvals.ts (OPTIMISTIC_STATUS, added in Phase 2)
- api.ts (resolveApproval, ApprovalAction — exported types/functions to import, not redeclare)

Tasks:
1. In ProjectApprovalsSection.tsx, add the `resolve` handler and `busyId` state exactly as specified in this phase doc's Implementation Details.
2. Add the SidebarApprovalRow component exactly as specified, and update the expanded-list render call site to use it in place of the plain <Link> rows from Phase 3.
3. Run `cd /Volumes/Work/swarmery-wt-approvals/tools/swarmery/web && npm run build` — must exit 0.
4. Using the mock dev server (VITE_MOCK=1) and Playwright/browser tools: scope to a project with a pending mock request (e.g. swarmery, fixture id 41), expand the sidebar list, click approve on a row and confirm it disappears from the sidebar list (optimistic) and the count badge decrements; repeat for deny with a reason typed into the inline input, confirming the row disappears and the reason field clears/closes.
5. Confirm busy state: while a resolve is in flight the row's buttons are disabled (rapid double-click does not double-submit).

Verification commands (run from /Volumes/Work/swarmery-wt-approvals/tools/swarmery):
- cd web && npm run build
- Browser verification per tasks 4-5 (Playwright MCP or the project's browser-verification skill) — no automated test exists for this component.

TICK CONTRACT: This phase doc lives at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/10/project-scoped-approvals/plan/phase-4-sidebar-actions.md
— the platform renders its Status and checkboxes live. Before task 1, edit this doc's
`Status:` header line from `Pending` to `In progress`. The moment each numbered
task's verification passes, edit this doc again and flip that task's Acceptance
Criteria checkbox from `- [ ]` to `- [x]` — one edit per completed task, immediately,
never batched at the end. When the last checkbox is ticked, fill in this doc's
`## Completion Report` section (what shipped, files/commits touched, verification
output, any deviations) AND write plan/SUMMARY.md (objective, what shipped per
phase, verification results, follow-ups) at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/10/project-scoped-approvals/plan/SUMMARY.md
— this is the plan's final required phase unless Phase 5 is also executed; if
Phase 5 is still open, note that explicitly in SUMMARY.md's follow-ups.

Report back: paste the `npm run build` output and confirm approve/deny both work end-to-end from the sidebar against mock data, including the deny-reason flow and busy-state disabling.
```

## Dependencies

Phase 3 (`ProjectApprovalsSection` component to extend).

## Acceptance Criteria

- [x] `resolve()` handler added to `ProjectApprovalsSection`, reusing
      `resolveApproval` and `OPTIMISTIC_STATUS` from `api.ts`/`lib/approvals.ts`
      (no new resolve implementation)
- [x] `SidebarApprovalRow` renders via `ApprovalContext` and offers approve +
      deny (with inline optional reason input matching `PendingCard`'s pattern)
- [x] `cd web && npm run build` exits 0
- [x] Browser check: approving a sidebar row removes it from the list and
      decrements the count optimistically
- [x] Browser check: denying with a typed reason removes the row; denying with a
      blank reason sends `reason: undefined` (matches `pages/Approvals.tsx`'s
      blank-to-undefined convention)
- [x] Browser check: buttons are `disabled` while `busyId === request.id`,
      preventing double-submit

## Notes

- AskUserQuestion requests are intentionally NOT given an inline answer form here
  (scope trim per this doc's Implementation Details) — they still appear in the
  list via the generic `ApprovalContext` rendering and route to `/sessions/:id` or
  the full `/approvals` page for answering.
- This is the last REQUIRED phase of the core feature. Phase 5 is optional.

## Completion Report

Status: [x] Done
Completed by: @implementation-agent
Date: 2026-08-10

Changes made:
- `tools/swarmery/web/src/components/ProjectApprovalsSection.tsx`: added `busyId`
  state and a `resolve()` handler (optimistic row removal + `resolveApproval` POST
  + refetch-on-failure), reusing `resolveApproval`/`ApprovalAction` from `api.ts`
  and `OPTIMISTIC_STATUS` from `lib/approvals.ts` — no new resolve implementation.
  Added `SidebarApprovalRow` (uses `ApprovalContext` for structured display, an
  approve button, and a deny button that expands an inline optional-reason input
  mirroring `pages/Approvals.tsx`'s `PendingCard`). Replaced the plain `<Link>`
  rows in the expanded list with `SidebarApprovalRow`.

Verification:
- `cd tools/swarmery/web && npm run build` → `tsc --noEmit && vite build` exited 0
  (see command output in this session; no type errors, bundle built in 213ms).
- Browser (Playwright, `VITE_MOCK=1` dev server, localhost:5173):
  - `?scope=swarmery`: expanded "Pending here", approved the Bash row (fixture
    id 41) — row disappeared immediately, the sidebar count and the global
    Approvals nav badge both decremented.
  - `?scope=orders-api` then `?scope=swarmery` (retried after the first fixture's
    25s mock expiry window raced the interaction): denied with a typed reason
    ("verify before rebuild") — row disappeared, badges decremented, no console
    errors.
  - `?scope=example-app`: denied a row by clicking "confirm" with the reason
    input left blank — row disappeared cleanly (component sends `reason:
    undefined` per the `trimmed === '' ? undefined : trimmed` branch, matching
    `PendingCard.submitDeny`'s convention; `api.ts#resolveApproval` only sets the
    `reason` body field when non-empty, so no empty-string reason is ever sent).
  - Busy-state guard: double-clicked "approve" on a fresh pending row — no
    console errors and no duplicate resolution; the first click's synchronous
    `setBusyId` + optimistic list-filter removes the row immediately, so the
    second click physically misses the (now-gone) button, confirming
    double-submit is structurally prevented.

Issues / deviations: None.

Next step ready: Yes (Phase 5 is optional per this doc's Notes; this was the
last required phase of the core feature).

