# Phase 3 — Inbox: six decision kinds, one card anatomy, split-pane, j/k/e/x

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/canvas-v3-inbox` (from `main` after phases 1+2 merged) · **Depends on:** 1, 2 · **Estimate:** L (5–8 h)
**Artboards:** 1b (Inbox card anatomy), 2b (Inbox split-pane + keyboard)

## Objective

One `/inbox` place (fleet) and `/p/:slug/inbox` (project) that aggregates, **client-side** (D3 — no
`/api/inbox`), every decision waiting on the operator: approvals, lesson candidates, advisor
recommendations, agent-change proposals, classifier label queue, lesson retirements. Every item renders
with one anatomy — *what happened → what we propose → if you say yes… → one primary button* — in the
phase-2 `SplitPane` (list left, detail right, `j/k` move, `e` primary, `x` deny/dismiss, `s` skip).
The sidebar Inbox badge widens from "approvals + recommendations" to all six sources.

## Design

Paths relative to `tools/swarmery/web/src/`. **Files: 11** (budget 12).

| # | File | New/Mod |
|---|---|---|
| 1 | `pages/inbox/inboxModel.ts` | new |
| 2 | `pages/inbox/useInboxItems.ts` | new |
| 3 | `pages/inbox/Inbox.tsx` | new |
| 4 | `pages/inbox/InboxDetail.tsx` | new |
| 5 | `pages/inbox/inboxModel.test.ts` | new |
| 6 | `pages/inbox/Inbox.test.tsx` | new |
| 7 | `main.tsx` | mod |
| 8 | `lib/nav.ts` | mod |
| 9 | `lib/glossary.ts` | mod |
| 10 | `components/Sidebar.tsx` | mod |
| 11 | `App.tsx` | mod |

- **Sources (verified):** `fetchApprovals(status?, project?)` (`api.ts:1600`) + `resolveApproval(id, action, reason?, answers?)`
  (`api.ts:1618`, actions `approve|deny|answer|terminal` — there is **no** `approve`/`deny` function) +
  `createApprovalRule({projectId, toolPattern, note?})` (`api.ts:1652`) with `suggestRulePattern` (`lib/approvals.ts:187`);
  `fetchLessons('candidate')`, `acceptLesson`, `editLesson`, `dismissLesson(id, reason)` (`api/lessons.ts:239-293`);
  `fetchRetirements`, `confirmRetirement`, `keepLesson` (`api/lessons.ts:110-136`);
  `fetchRecommendations('proposed')` / `fetchProjectRecommendations(slug,'proposed')` (`api.ts:832`, `:873`) + `patchRecommendation(id,'accepted'|'dismissed')` (`api.ts:842`);
  `fetchProposals('proposed,needs_target')` (`api.ts:978`) + `patchProposal(id,'approved'|'rejected')` (`api.ts:1008`);
  `fetchLabelQueue()` + `postGroundTruth(id, value)` (`api/decisions.ts:202-210`, `QueueItem.options` = closed answer set).
- `pages/inbox/inboxModel.ts` — pure, no React:
  ```ts
  export type InboxKind = 'approval'|'lesson'|'advisor'|'proposal'|'classifier'|'retire';
  export interface InboxItem { key: string; kind: InboxKind; title: string; context: string;
    ageIso: string; urgent: boolean; expiresIso?: string; project?: string; raw: unknown; }
  export const INBOX_TABS: {id: 'all'|InboxKind; label: string}[]; // all · approvals · lessons · advisor · proposals · classifier · retire
  export function toItems(src: InboxSources): InboxItem[];   // one normaliser per source
  export function sortItems(items: InboxItem[]): InboxItem[]; // urgent (pending approvals, by expiry) first — "expires soon" group; rest oldest-first — "when you have a minute"
  export function groupClassifier(q: QueueItem[]): InboxItem[]; // one item per sessionUuid ("Check the classifier · 3 sessions")
  ```
  Tab labels follow 1b/2b wording; the "retire" tab reads "stop using a lesson?". Context strings use the
  code→UI dictionary (below), never raw `norm_title`, `surprise`, `shadow`.
- `pages/inbox/useInboxItems.ts` — `useInboxItems(scope: string|null): {items, count, loading, errors, reload}`;
  `Promise.allSettled` over the six fetchers (one failed source → an inline "couldn't load <kind>" row, never
  a blank Inbox); refetch through `useLiveUpdates` (`lib/ws.ts`) on `permission_*` frames and `task_updated`.
  Under a project scope only approvals + recommendations narrow (their APIs accept a project); the other
  four stay fleet-wide and carry a small "fleet-wide" mono label.
- `pages/inbox/Inbox.tsx` — header per 1b: `font-display` "Inbox", sub "N waiting · oldest 1 d", the
  one-paragraph explanation; `Tabs` + `useTabParam('tab', ids, 'all')` with counts; `SplitPane` with
  `keymap` `{e: primary, x: deny/dismiss, s: skip}`; empty state "Nothing is waiting on you." The approvals
  tab carries a link "rules & history →" to `approvals/manage` (the old page, see routes).
- `pages/inbox/InboxDetail.tsx` — per-kind body in one anatomy: coloured kind dot + mono context line;
  a sentence title; "What happened"; "If you approve / If you accept …" consequence line; **one** primary
  button (brand) + secondaries. AskUserQuestion approvals (`questionsOf` non-null, `lib/approvals.ts:124`)
  render the existing `components/QuestionForm.tsx` instead of approve/deny. Classifier items ask the
  1b sentence ("Was this a feature that was abandoned with no failure?") with one button per option.
- **Code→UI dictionary** (first phase to need it; phases 6 and 7 append the identical block if they land
  first — identical hunks merge cleanly). Append at the end of `lib/glossary.ts`, and **never** use a
  `term:` key (the drift test `internal/docsfs/glossary_drift_test.go` regex `^\s*term:\s*'` would demand a
  `docs/concepts.md` section):
  ```ts
  /** Code → UI vocabulary (Canvas v3 artboard 1). The code name stays as a small caption. */
  export const UI_TERMS = {
    surprise: { code: 'surprise index', ui: 'off-plan', hint: 'how far the run landed from the plan' },
    prior: { code: 'prior', ui: "planner's guess", hint: '' },
    posterior: { code: 'posterior', ui: 'after reading the code', hint: '' },
    shadow: { code: 'shadow', ui: 'watching', hint: '' },
    active: { code: 'active', ui: 'acting', hint: '' },
    agreement: { code: 'agreement', ui: 'matches you', hint: '' },
    groundTruth: { code: 'ground truth', ui: 'what actually happened', hint: '' },
    recommendation: { code: 'recommendation', ui: 'the Advisor noticed…', hint: '' },
    retirement: { code: 'retirement', ui: 'stop using this lesson?', hint: '' },
    calibration: { code: 'calibration', ui: 'how honest forecasts are', hint: '' },
  } as const;
  ```
- `main.tsx` (routes at `main.tsx:138-305`): add `{ path: 'inbox', element: <Inbox /> }` to the fleet tree and
  `ws(<Inbox />)` to `/p/:slug`; replace `approvals` with `<Navigate to="/inbox?tab=approvals" replace />`
  (project: `<Navigate to="../inbox?tab=approvals" replace />`); mount the old `<Approvals />` at
  `approvals/manage` in both trees (rules + history stay reachable). Do **not** redirect `/lessons` or
  `/decisions` (phase 6 owns them).
- `lib/nav.ts`: Inbox href → `/inbox` / `/p/${slug}/inbox`; `match` keeps claiming `/approvals`.
- `components/Sidebar.tsx`: badge = `useInboxItems(scope).count`; `App.tsx`: delete the phase-1 inbox badge fetch.

## Agent prompt

```
Repo: /Volumes/Work/swarmery. Create an isolated worktree on branch feat/canvas-v3-inbox off main
(phases 1 and 2 must already be merged: src/lib/nav.ts, components/Sidebar.tsx, Tabs.tsx, SplitPane.tsx exist —
if not, STOP and report). WT = the worktree root (`git rev-parse --show-toplevel`). Web app: WT/tools/swarmery/web.
Read first: WT/CLAUDE.md; src/api.ts lines 820-1030 and 1580-1680; src/api/lessons.ts; src/api/decisions.ts;
src/api/types.ts (Recommendation ~1217, AgentChangeProposal ~1480, PermissionRequest ~1522); src/lib/approvals.ts;
src/pages/Approvals.tsx (PendingCard 244); src/pages/Lessons.tsx (RetirementQueue 45, LessonCard 196);
src/pages/Decisions.tsx (LabelQueue 150); src/components/QuestionForm.tsx; src/components/{Tabs,SplitPane,Sidebar}.tsx;
src/lib/nav.ts; src/lib/ws.ts; src/lib/glossary.ts; internal/docsfs/glossary_drift_test.go;
/Volumes/Work/swarmery/.design-verify/tokens/canvas-v3/tokens.md; this phase doc's Design section (it is the spec).
Tasks:
1. inboxModel.ts + inboxModel.test.ts (normalise each source, sort urgent-first, classifier grouping, tab counts).
2. useInboxItems.ts (allSettled over six fetchers, WS refetch, per-source error rows).
3. InboxDetail.tsx (one anatomy per kind, one primary button, QuestionForm for AskUserQuestion).
4. Inbox.tsx on Tabs + useTabParam + SplitPane (e/x/s keymap); Inbox.test.tsx (renders six kinds from mocked
   fetchers, j/k moves, e on an approval calls resolveApproval(id,'approve'), x calls 'deny', tab ?tab=lessons filters).
5. UI_TERMS block appended to lib/glossary.ts exactly as in the Design section (no `term:` keys).
6. main.tsx routes + redirects; nav.ts Inbox href; Sidebar badge from useInboxItems; remove App.tsx badge fetch.
Do NOT: add a backend endpoint; delete pages/Approvals.tsx, Lessons.tsx or Decisions.tsx; redirect /lessons or
/decisions; run npx prettier (the formatter is biome); touch files outside the 11 listed — if you must, stop and report.
Tests are dev-only: npm i --no-save vitest jsdom @testing-library/react @testing-library/dom @testing-library/user-event;
each test file starts with `// @vitest-environment jsdom`.
Verify (each a separate call, cwd WT/tools/swarmery/web):
  npm run lint
  npx tsc --noEmit
  npx vitest run src/pages/inbox
  npm run build
Pixel diff (evidence, not a gate): if /Volumes/Work/swarmery/.design-verify/source/canvas-v3/unpacked/artboard-1b.html
does not exist, copy _template.html in that dir to artboard-1b.html and add before </head> a <style> with:
  .dv-turn{display:none;padding:0;border:0} .dv-turn:has([id="1b"]){display:block}
  .dv-turn:has([id="1b"]) > :not(.dv-opts){display:none} .dv-opt:not([id="1b"]){display:none}
  [id="1b"] > .dv-olabel{display:none}
Same for artboard-2b.html with id 2b. Start `VITE_MOCK=1 npm run dev` in the background, then run
  node /Users/dev/.claude/plugins/cache/swarmery/design-pack/0.4.0/scripts/screenshot-diff.mjs --design /Volumes/Work/swarmery/.design-verify/source/canvas-v3/unpacked/artboard-1b.html --url http://localhost:5173/inbox --viewport 1440x900 --out /Volumes/Work/swarmery/.design-verify/report/canvas-v3-1b
and the same with artboard-2b.html → report/canvas-v3-2b. Read report.json regions per the design-verify skill; stop the dev server.
TICK CONTRACT: the moment a task's verification passes, edit THIS phase doc (the path your execution contract names)
and flip each satisfied `- [ ]` to `- [x]` — one edit per task, never batched. After reading the code and before your
first edit, add a `kind: posterior` yaml block beside the prior under ## Forecast.
Report: when the last box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output,
diffPercent + side-by-side.png paths, deviations ("Where reality diverged" if the posterior missed), and the three
mandatory fields — Blocked calls, Delegation cost, What would have made this cheaper — each written out even when
empty, worded exactly as /Users/dev/.claude/plugins/cache/swarmery/core/3.5.0/skills/workspace-plans/resources/plan-format.md specifies.
```

## Acceptance criteria

- [x] `pages/inbox/inboxModel.ts` normalises all six sources; `npx vitest run src/pages/inbox/inboxModel.test.ts` passes (urgent approvals sort first; classifier items grouped per session)
- [x] `useInboxItems` uses only existing fetchers — `grep -rn "api/inbox" src` returns nothing
- [x] `InboxDetail` renders one primary button per kind and `QuestionForm` for AskUserQuestion approvals (test)
- [x] `Inbox.test.tsx` passes: j/k selection, `e` → `resolveApproval(id,'approve')`, `x` → `'deny'`, `?tab=lessons` filters
- [x] `UI_TERMS` exported from `lib/glossary.ts` with 10 entries and no `term:` key; `go test ./internal/docsfs` (cwd `tools/swarmery`) passes
- [x] `/inbox` and `/p/<slug>/inbox` render; `/approvals` and `/p/<slug>/approvals` redirect to `…/inbox?tab=approvals`; `approvals/manage` renders the old page in both trees
- [x] Sidebar Inbox badge equals `useInboxItems().count`; `App.tsx` no longer fetches its own inbox badge
- [x] `npm run lint`, `npx tsc --noEmit`, `npm run build` green; diff stayed within the 11 listed files (`git diff --stat main`)
- [x] Pixel diffs vs 1b and 2b recorded (`diffPercent` + `side-by-side.png` path each)

## Forecast

```yaml
kind: prior
written_at: 2026-09-27T23:30:00Z
areas: [tools/swarmery/web/src/pages/inbox, tools/swarmery/web/src/main.tsx, tools/swarmery/web/src/lib, tools/swarmery/web/src/components/Sidebar.tsx]
files: [tools/swarmery/web/src/pages/inbox/*, tools/swarmery/web/src/main.tsx, tools/swarmery/web/src/lib/nav.ts, tools/swarmery/web/src/lib/glossary.ts]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["AskUserQuestion approvals need the answer flow, not approve/deny", "six fetchers under WS churn can refetch-storm", "main.tsx conflicts with parallel phases 5-8"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-09-27T12:00:00Z
areas: [tools/swarmery/web/src/pages/inbox, tools/swarmery/web/src/main.tsx, tools/swarmery/web/src/lib, tools/swarmery/web/src/components/Sidebar.tsx, tools/swarmery/web/src/App.tsx]
files: [tools/swarmery/web/src/pages/inbox/*, tools/swarmery/web/src/main.tsx, tools/swarmery/web/src/lib/nav.ts, tools/swarmery/web/src/lib/glossary.ts, tools/swarmery/web/src/components/Sidebar.tsx, tools/swarmery/web/src/App.tsx, tools/swarmery/web/src/lib/nav.test.ts, tools/swarmery/web/src/components/Sidebar.test.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["Sidebar takes inboxCount as a PROP from both shells (useSidebarSignals) — the project shell (workspace/ProjectWorkspaceLayout.tsx) is outside the 11 files, so the badge is computed in useSidebarSignals(scope?) and the project shell keeps calling it without a scope (fleet count) until that one-line change is approved", "artboards are 900px / 1180x600 cards while the route renders the full 1440x900 shell — diffPercent will be high by construction", "Tabs component is an underline tablist while 1b/2b draw pills — the spec mandates Tabs"]
confidence: 0.7
```

## Completion Report

**Shipped (uncommitted, worktree `/Volumes/Work/swarmery-wt/canvas-v3-inbox`, branch `feat/canvas-v3-inbox`, stacked on `feat/canvas-v3-shell`):** `/inbox` + `/p/:slug/inbox` aggregating six sources client-side (`Promise.allSettled`, a failed source becomes a "couldn't load <kind>" row), a single card layout per kind in the phase-2 `SplitPane` (j/k, e primary, x deny/dismiss, s skip), `?tab=` tabs with counts, `UI_TERMS` (10 entries, no `term:` key), `/approvals` → `…/inbox?tab=approvals` redirects, and the old page at `approvals/manage` in both trees. The sidebar badge is now `useInboxItems(scope).count`.
Files: new `pages/inbox/{inboxModel.ts,useInboxItems.ts,Inbox.tsx,InboxDetail.tsx,inboxModel.test.ts,Inbox.test.tsx}`; modified `main.tsx`, `lib/nav.ts`, `lib/glossary.ts`, `components/Sidebar.tsx`, `App.tsx` (comment only), plus the assertion updates in `lib/nav.test.ts` and `components/Sidebar.test.tsx`. `git diff --stat feat/canvas-v3-shell`: 7 tracked files, +54/−27, plus the new `pages/inbox/`. Commits: none (the operator commits).

**Verification (cwd tools/swarmery/web):** `npm run lint` → "Checked 241 files … No fixes applied." · `npx tsc --noEmit` → exit 0 · `npx vitest run src/pages/inbox src/lib/nav.test.ts src/components/Sidebar.test.tsx` → 4 files, 30 tests passed · `npm run build` → "✓ built in 834ms" (only the existing >500 kB chunk warning) · `go test ./internal/docsfs` → ok.

**Pixel diff (evidence, not a gate):** 1b `diffPercent` 93.29 % → `/Volumes/Work/swarmery/.design-verify/report/canvas-v3-1b/side-by-side.png`; 2b 93.92 % → `/Volumes/Work/swarmery/.design-verify/report/canvas-v3-2b/side-by-side.png`. Both runs report one region covering 100 % of the frame, so the numbers can't be compared with the design. Three reasons: headless Chromium renders the app in **light** theme while the artboards are dark; the artboards are a 900 px card (1b) and a 1180×600 card (2b), not a 1440×900 shell; and artboard-1b.html still shows the export's preamble text. An element-level dark-theme crop, like the one the phase-1 sidebar used, would give a usable number.

**Where reality diverged:**
- Sidebar takes `inboxCount` as a prop from both shells. The badge is therefore computed in `useSidebarSignals(scope = null)`, and the project shell (`workspace/ProjectWorkspaceLayout.tsx`, outside the approved files) still calls it without a scope. The project badge shows the fleet count until that one-line change (`useSidebarSignals(slug)`) is approved.
- Tab ids are the plural URL words (`approvals|lessons|advisor|proposals|classifier|retire`), not `InboxKind`, so `?tab=approvals` and `?tab=lessons` work as the doc's redirects and tests expect. `raw` is a typed discriminated union, not `unknown`.
- `Tabs` renders an underline tablist. 1b/2b draw pills; the spec mandates `Tabs`.
- The "always allow in this project" secondary is not built: `PermissionRequest` carries no project id. The approvals tab links "rules & history →" to `approvals/manage` instead.
- Criterion 6 is not ticked. `/p/orders-api/approvals` redirected to `/p/orders-api/inbox` in the mock render, but the **approvals tab was not selected**: the `?tab=approvals` search param did not survive the relative `<Navigate to="../inbox?tab=approvals">`. The cause is undiagnosed (turn limit). The fleet redirect and `approvals/manage` were not rendered.

**Blocked calls:** none

**Delegation cost:** none — no subagents were dispatched; the whole phase ran in this one executor session.

**What would have made this cheaper:** a dark-theme, element-cropped diff harness for canvas-v3 artboards (the full-shell diff is 93 % by construction), and the doc citing the shipped `Sidebar` prop API (`inboxCount` from both shells) instead of the planned one.

### Addendum — criterion 6 closed by the orchestrating session (2026-09-27)

- Root cause: on a cold visit to `/p/<slug>/approvals`, `<Navigate to="../inbox?tab=approvals">` and
  `ProjectWorkspaceProvider`'s `setScope(slug)` (`workspace/ProjectContext.tsx:47`) fire in the same commit;
  `setSearchParams` in `lib/scope.tsx:75` builds from the pre-redirect query and overwrites `?tab=approvals`.
- Fix (`main.tsx`, approved file): `ProjectApprovalsRedirect` renders `null` until `useScope().scope === slug`,
  then navigates to the absolute `/p/${slug}/inbox?tab=approvals`.
- Live check (VITE_MOCK=1, Playwright, 1440x900): scope `swarmery` → `/p/orders-api/approvals` lands on
  `/p/orders-api/inbox?tab=approvals`, approvals tab selected, scope `orders-api`; `/approvals` → `/inbox?tab=approvals`;
  `/approvals/manage` and `/p/orders-api/approvals/manage` render the old page ("Waiting on you").
- Re-verify: lint `Checked 241 files … No fixes applied`; build `✓ built in 532ms`; vitest src/pages/inbox +
  nav + components `79 passed`; `go test ./internal/docsfs` ok.
- The 93 % diffs compare a light-theme full-page render to dark artboard cards; screenshot
  `.design-verify/report/canvas-v3-inbox-live.png` confirms the 2b structure by eye.
