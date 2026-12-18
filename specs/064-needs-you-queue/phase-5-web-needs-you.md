# Phase 5 — Web "Needs you" view + confirm-locally UI
Status: Pending
**Covers:** SC-5, SC-9
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/needs-you-p5-web` off `main` (after phase 3 merged) · **Depends on:** 3 · **Parallel with:** 4, 6 · **Estimate:** 1 day

## Goal

A "Needs you" page lists every blocker from `GET /api/needs-you`, oldest first, live over existing WS frames; awaiting-reply items offer copy-reply; prod-deploy items read "Confirm locally" with no allow button anywhere in the app.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/pages/NeedsYou.tsx`, `tools/swarmery/web/src/pages/NeedsYou.test.tsx`
- Create `tools/swarmery/web/src/lib/needsYou.ts`, `tools/swarmery/web/src/lib/needsYou.test.ts`
- Modify the router (find: `grep -rn "path=\"/sessions\"\|path: '/sessions'" /Volumes/Work/swarmery/tools/swarmery/web/src`) — add `/needs-you`
- Modify `tools/swarmery/web/src/components/Sidebar.tsx` — nav entry with a count badge
- Modify every component that renders an approval Allow/Approve button (find: `grep -rln "action: 'approve'\|\"approve\"" /Volumes/Work/swarmery/tools/swarmery/web/src`) — hide Allow when `riskClass === 'prod-deploy'`
- Modify `tools/swarmery/web/src/components/SessionCard.tsx` and `web/src/pages/SessionDetail.tsx:71` — `awaiting reply · <age>` chip (amber, tone `waiting`)
- Modify `tools/swarmery/web/src/lib/glossary.ts` if it enumerates statuses (the glossary drift test will say so)

## Implementation Details

`lib/needsYou.ts` (pure, unit-tested):
```ts
export function replyPrefix(item: NeedsYouItem): string {
  const q = (item.suggestion?.question || item.question).trim().slice(0, 300);
  return `[${item.sessionName}] Re: ${q}\n\n`;
}
export function kindLabel(k: NeedsYouItem['kind']): string; // approval→'Approval', question→'Question',
//   prod_deploy_local→'Confirm locally', awaiting_reply→'Awaiting your reply', failed→'Failed'
export function dismissKey(item: NeedsYouItem): string; // `${item.kind}:${item.sessionId}:${item.blockingSince}`
```
Page: React Query (or the data hook pattern the Sessions page uses — copy it) fetching `getNeedsYou(project)`; invalidate on WS `session_updated`, `permission_requested`, `permission_resolved` through the existing WS hook (find: `grep -rn "permission_requested" /Volumes/Work/swarmery/tools/swarmery/web/src`). Re-render every 30 s with `useNowMs()` from `lib/sessionState.ts` for live ages. Row per item: kind badge, session name (link to session detail), project, age, preview/question.
- `approval` / `question`: reuse the existing approve/deny/answer controls (do not fork them).
- `prod_deploy_local`: amber "Confirm locally" badge, text "Production deploy — confirm in the session's terminal", optional "Focus terminal" link when `termFocusUrl` is set (reuse the existing focus action — grep `termFocusUrl`). No Allow button, no Deny button.
- `awaiting_reply`: "Copy reply" button → `navigator.clipboard.writeText(replyPrefix(item))` with a toast/inline "Copied"; when `suggestion` is non-null show options as chips that append the option text to the copied prefix; `recommended` gets a "suggested" marker. "Dismiss" stores `dismissKey` in localStorage (wrapped in try/catch); a new `blockingSince` re-surfaces the item.
- `failed`: link to the session.
Accessibility: every button keyboard-reachable with visible focus and an `aria-label`; badge colours meet contrast in light and dark.

## Copy-paste Agent Prompt

```
You are implementing phase 5 of the needs-you-queue plan in /Volumes/Work/swarmery, web app tools/swarmery/web
(React 19 + Vite + Tailwind 4, vitest + jsdom; formatter is BIOME — NEVER run npx prettier, it breaks the glossary drift test).
Phase 3 (GET /api/needs-you, NeedsYouItem types, getNeedsYou client) is merged. Fresh worktree:
git worktree add ../swarmery-p5 -b feat/needs-you-p5-web main

READ FIRST: tools/swarmery/web/src/api/types.ts (NeedsYouItem, PermissionRequest.riskClass, SessionStatus),
tools/swarmery/web/src/pages/Sessions.tsx (data + WS invalidation pattern), tools/swarmery/web/src/components/Sidebar.tsx
and Sidebar.test.tsx, tools/swarmery/web/src/components/SessionCard.tsx, tools/swarmery/web/src/lib/sessionState.ts,
the component(s) that render approval buttons (grep in this doc's Files list), one existing *.test.tsx page test for style.
Design: this phase doc.

TASKS
1. lib/needsYou.ts + tests (replyPrefix incl. suggestion precedence and 300-char clip, kindLabel for all five kinds, dismissKey).
2. NeedsYou page + route + sidebar entry with count badge.
3. Copy reply / option chips / dismiss for awaiting_reply; reuse approval controls for approval/question.
4. Confirm-locally rendering for prod_deploy_local AND hide Allow for riskClass 'prod-deploy' in every existing approval UI.
5. awaiting reply chip on SessionCard and SessionDetail.
6. Page tests (NeedsYou.test.tsx): renders items oldest-first; prod_deploy_local row has no button named /allow|approve/i;
   Copy reply writes the expected string to a mocked navigator.clipboard; dismiss hides the row and survives remount;
   a WS permission_resolved frame triggers a refetch (mock the WS hook the way existing tests do).

DO NOT: call POST /api/sessions/{id}/message or any resume endpoint; add backend code; add npm dependencies.

VERIFY:
  npm --prefix /Volumes/Work/swarmery-p5/tools/swarmery/web run build
  npm --prefix /Volumes/Work/swarmery-p5/tools/swarmery/web test
  make -C /Volumes/Work/swarmery-p5/tools/swarmery build

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, test counts, a screenshot path if you ran the dev server (optional). No push/PR unless told.
```

## Dependencies

Phase 3 merged. Phase 4 is optional at runtime: `suggestion` is null until it lands, and the UI must work either way.

## Acceptance Criteria

- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test -- needsYou` passes (pure helper tests).
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test -- NeedsYou` passes, including the test asserting no allow/approve button on a `prod_deploy_local` row.
- [x] `grep -rn "prod-deploy" /Volumes/Work/swarmery/tools/swarmery/web/src --include=*.tsx` shows the Allow-hiding guard in every approval-button component found by the Files-list grep.
- [x] `grep -rn "sessions/.*message" /Volumes/Work/swarmery/tools/swarmery/web/src/pages/NeedsYou.tsx` prints nothing (no resume delivery).
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` exits 0 and `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test` exits 0.

## Notes

`awaiting_reply` stays `running` in `sessionState()` (tri-state plan, archived 2026-07-21); the chip is a nuance like `waiting_approval`.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T12:00:00Z
areas: [web/src/pages, web/src/lib, web/src/components]
files: [web/src/pages/NeedsYou.tsx, web/src/lib/needsYou.ts, web/src/components/Sidebar.tsx, web/src/components/SessionCard.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["approval buttons rendered in more places than expected", "glossary drift test needs a new entry"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-06T00:00:00Z
areas: [web/src/pages, web/src/lib, web/src/components, web/src/main.tsx]
files: [web/src/lib/needsYou.ts, web/src/lib/needsYou.test.ts, web/src/lib/useNeedsYou.ts, web/src/pages/NeedsYou.tsx, web/src/pages/NeedsYou.test.tsx, web/src/lib/nav.ts, web/src/lib/nav.test.ts, web/src/main.tsx, web/src/components/Sidebar.tsx, web/src/components/Sidebar.test.tsx, web/src/App.tsx, web/src/workspace/ProjectWorkspaceLayout.tsx, web/src/pages/Approvals.tsx, web/src/pages/inbox/InboxDetail.tsx, web/src/pages/today/WaitingOnYou.tsx, web/src/pages/Overview.tsx, web/src/components/SessionCard.tsx, web/src/pages/SessionDetail.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["four approval-button components, not one (Approvals PendingCard, InboxDetail, WaitingOnYou, Overview BlockedCard); the plan's grep finds only two of them", "no React Query in the app — copy the useInboxItems hook pattern", "nav coverage test + Sidebar 'exactly one numeric badge' test must change with a new place", "no existing termFocusUrl focus action to reuse"]
confidence: 0.75
```

## Completion Report

**Shipped** — Needs-you page at `/needs-you` with a sidebar "Needs you" entry and count badge (both shells); `awaiting reply · <age>` chip on SessionCard and SessionDetail; prod-deploy requests are confirm-locally everywhere. Branch `feat/needs-you-p5-web-agent` (base `3f4fc0bc`), 18 files, +1026/−43. New: `pages/NeedsYou.tsx`, `NeedsYou.test.tsx`, `lib/needsYou.ts`, `needsYou.test.ts`, `lib/useNeedsYou.ts`. Commit and PR: pending operator approval.

**Approve/answer hidden for `riskClass === 'prod-deploy'`** (deny kept — the server allows it): Approvals `PendingCard` (approve, always-allow, answer form, answer-in-terminal), Inbox detail (`primaryAction` null — also disarms the `e` key), Today "Waiting on you" (review instead of approve), Overview blocked card ("confirm locally" link). The plan's Files-list grep found only Overview; the rest came from callers of `resolveApproval`. Reviewer audited every caller: no unguarded approve path.

**Page behaviour** — oldest first, ages refresh every 30 s, refetch on `session_updated` / `permission_requested` / `permission_resolved` (400 ms debounce, 60 s reconcile). Copy reply = `[<session>] Re: <question>` + blank line; suggestion chips when `suggestion` is set (recommended marked); Dismiss stored in localStorage (guarded), reappears on a new blocking episode. Prod rows: badge, terminal instruction, Focus terminal link when `termFocusUrl` is set, no buttons. No resume delivery.

**Verification** (tree `/Volumes/Work/swarmery/.claude/worktrees/agent-a45ae5c7c80e7454c`)
- `npm run lint` (biome) → 291 files, no issues.
- `npm run build` (incl. `tsc --noEmit`) → built.
- `npm test` → 56 files, 683 tests passed (after the controller fix).
- Executor: `make -C tools/swarmery build` ok. Review: PASS on spec and quality.

**Deviations**
- Extra files: `lib/nav.ts` + `nav.test.ts` (nav coverage test), `App.tsx` + `ProjectWorkspaceLayout.tsx` (badge count), `Sidebar.test.tsx` (11 entries), shared `lib/useNeedsYou.ts`.
- No React Query in the app — copied the `useInboxItems` hook pattern.
- Focus terminal is a plain link (nothing else uses `termFocusUrl`); `replyPrefix` falls back to the preview text.
- Controller fix (review finding): the debounce timer is now cleared when `reload` changes, so a project switch within 400 ms of a WS frame no longer shows the previous project's items.

**Deferred / unverified**
- `pages/detail/Timeline.tsx:212` still labels a prod-deploy event's link "approve" (it only navigates to the guarded Approvals page; `Event` carries no `riskClass`).
- No tests for the InboxDetail / WaitingOnYou / Overview guards.
- Mobile bottom nav now 11 items (~34 px each at 375 px) — unrendered; badge contrast unmeasured; no screenshots. Phase 7 manual leg.

**Blocked calls**
- Executor: `git -C <worktree> checkout` (re-run as plain `git checkout`), one complex grep regex (simplified), one python edit of the report (redone with Edit) — all refused by the worktree guard.
- Controller: a biome-ignore comment flagged as unused by lint; removed.

**Delegation cost**
- implementation-agent: ~13.2 min wall-clock.
- code-reviewer: ~2.0 min.

**What would have made this cheaper** — a Files-list grep of `resolveApproval` instead of `"approve"` would have pointed the executor straight at the four approval components.
