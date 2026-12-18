# Phase 5 — Web Inbox: banner, suggestions, handled-by-agent
Status: Done
**Covers:** SC-9, SC-11, SC-12, SC-13, SC-16, SC-17, SC-23
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/inbox-triage-p5-web-inbox` off `main` (after phases 3 and 4 merged) · **Depends on:** 3, 4 · **Estimate:** 1.5 days

## Goal

The Inbox offers a triage run when decisions have waited a day, shows its progress and result, shows the agent's verdict and reasoning on each item, lets the operator accept one or all, and lists what the agent closed with an undo.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/api/triage.ts`
- Create `tools/swarmery/web/src/pages/inbox/TriageBanner.tsx`, `HandledList.tsx`, `useTriage.ts`, `TriageBanner.test.tsx`
- Modify `tools/swarmery/web/src/pages/inbox/inboxModel.ts` (+ `inboxModel.test.ts`), `useInboxItems.ts`, `InboxDetail.tsx`, `Inbox.tsx` (+ `Inbox.test.tsx`)
- Modify the tracked docs that describe the Inbox: find them with `git grep -n "Inbox" -- docs tools/swarmery/docs tools/swarmery/README.md` (today: `docs/WORKFLOW.md`, `docs/TOUR.md`). Never edit `tools/swarmery/internal/docsfs/content/` — it is an untracked build snapshot of `docs/` (`Makefile`, `DOCS_SRC := ../../docs`)

## Implementation Details

`src/api/triage.ts` — same shape as `src/api/decisions.ts` (imports `MOCK` from `../api`, plain `fetch` on relative paths, a local `jsonOrThrow`, inline `MOCK_*` fixtures):
```ts
export type TriageVerdictState =
  | 'applied' | 'suggested' | 'sample' | 'accepted' | 'audited' | 'stale' | 'undoing' | 'undone' | 'rejected' | 'failed' | 'skipped';
export interface TriageRun {
  id: number; trigger: 'operator' | 'schedule'; project: string | null; kinds: string[];
  status: 'running' | 'ok' | 'failed';
  total: number; done: number; applied: number; suggested: number; skipped: number; failed: number; rejected: number;
  costUsd: number; sessionUuids: string[]; error: string; startedAt: string; finishedAt: string | null;
}
export interface TriageVerdict {
  id: number; runId: number; projectId: number | null; kind: string; class: string; ref: string; itemKey: string; title: string;
  value: string; reason: string; payload: Record<string, unknown>; state: TriageVerdictState;
  createdAt: string; decidedAt: string | null;
}
export interface AcceptAllResult { accepted: number[]; stale: number[]; failed: { id: number; error: string }[] }
export function fetchActiveTriageRun(): Promise<TriageRun | null>;
export function fetchTriageRun(id: number): Promise<TriageRun>;
export function startTriageRun(project: string | null): Promise<{ id: number }>;      // 409 → throws 'busy'
export function fetchTriageVerdicts(states: TriageVerdictState[], project: string | null): Promise<TriageVerdict[]>;
export function acceptTriageVerdict(id: number): Promise<void>;
export function acceptAllTriageVerdicts(project: string | null): Promise<AcceptAllResult>;
export function undoTriageVerdict(id: number): Promise<void>;
export function fetchTriageAudit(): Promise<{ answered: number; agree: number }>;
```
`inboxModel.ts` (pure):
```ts
export interface AgentSuggestion {
  verdictIds: number[]; value: string; reason: string;
  /** Audit sample: the agent's label is shown, the operator still answers. */
  sample: boolean;
  /** classifier only: decision id → the agent's answer. */
  answers?: Record<number, string>;
}
// InboxItemBase gains: suggestion?: AgentSuggestion
export function attachSuggestions(items: readonly InboxItem[], verdicts: readonly TriageVerdict[]): InboxItem[];
export const AGENT_KINDS: ReadonlySet<InboxKind> = new Set(['classifier', 'advisor', 'lesson', 'retire']);
export const AGENT_WAIT_MS = 24 * 3600 * 1000;
export interface AgentOffer { agent: number; you: number; show: boolean }
export function agentOffer(items: readonly InboxItem[], now: number): AgentOffer;
```
- Matching: verdict `kind` + `ref` against the item's source id (`lesson:<id>`, `advisor:<id>`, `retire:<id>`); a classifier verdict's `ref` is a decision id, matched to the group that contains that `QueueItem.id`.
- `agentOffer`: `agent` = items of `AGENT_KINDS` with no suggestion; `you` = approvals + proposals + alerts + items that carry a suggestion; `show` = some `agent` item is older than `AGENT_WAIT_MS`.
- New tab `{ id: 'handled', label: 'handled by agent' }` appended to `INBOX_TABS` with no `kind`; `tabCounts`/`filterTab` treat it separately (its rows are verdicts, not items).

`useTriage.ts`: fetches open verdicts (`suggested`, `sample`), applied verdicts of the last 7 days, and the active run; polls `fetchActiveTriageRun` every 2 s while a run is active and calls the Inbox `reload` when it ends; remembers the last finished run id for the result line. `useInboxItems.ts` merges with `attachSuggestions`.

`TriageBanner.tsx` — styled after `src/components/AccountReadyBanner.tsx` (a `role="status"` strip under the header). States:

| State | Text | Action |
|---|---|---|
| offer (`show`) | `16 can be handled by an agent · 2 need you` | button `run triage` |
| running | `triage running · 42 of 180` | — |
| finished | `agent closed 12 · left 4 suggestions` | `accept all 4` · link to the handled tab |
| failed / busy | the error text, `role="alert"` | `retry` |

`InboxDetail.tsx`:
- A suggestion block above the buttons for every kind: `agent suggests: <value>` and the reason.
- `primaryAction`: when the item has a non-sample suggestion it returns `() => acceptTriageVerdict(id)` (classifier: none — agent labels were applied or are a sample), and the primary button reads `accept suggestion`. The manual buttons stay as secondaries.
- Classifier sample: each question's option buttons mark the agent's answer (`agent says <value>`); the primary "yes" still posts the local model's answer as today. Add the audit line `agent matches you on <agree> of <answered>` from `fetchTriageAudit` when `answered > 0`.
- `fix-card` shows the payload's title and prompt in the existing `Code` block so the operator reads the task before starting it.

`HandledList.tsx` (tab `handled`): one row per applied verdict — kind dot, title, value, reason, age, button `undo` (calls `undoTriageVerdict`, then reload). Errors use the inline dismissable `role="alert"` pattern from `src/pages/Board.tsx:345-360`.

Header copy (`Inbox.tsx:119-122`) becomes:
> Decisions that wait on you. An agent can label the classifier's guesses and close what is only informational; approvals, agent changes and alerts always wait for you.

## Copy-paste Agent Prompt

```
You are implementing phase 5 of the inbox-triage-agent plan in /Volumes/Work/swarmery (tools/swarmery/web).
Phases 3 and 4 are merged on main: /api/triage/runs, /runs/active, /verdicts, /verdicts/{id}/accept,
/verdicts/accept-all, /verdicts/{id}/undo and /audit exist.
Fresh worktree: git worktree add /Volumes/Work/swarmery-triage-p5 -b feat/inbox-triage-p5-web-inbox main

READ FIRST: tools/swarmery/web/src/pages/inbox/{Inbox.tsx,InboxDetail.tsx,inboxModel.ts,useInboxItems.ts,
Inbox.test.tsx,inboxModel.test.ts}; tools/swarmery/web/src/api/decisions.ts (module + mock pattern);
tools/swarmery/web/src/components/AccountReadyBanner.tsx, Tabs.tsx, SplitPane.tsx;
tools/swarmery/web/src/pages/Board.tsx lines 340-362; tools/swarmery/internal/api/triage.go and triage_accept.go
(the JSON you consume). Design: this phase doc, Implementation Details.

TASKS
1. api/triage.ts with MOCK fixtures (one running run, two suggestions, one sample, two applied verdicts).
2. inboxModel: attachSuggestions, agentOffer, the handled tab. Unit tests: matching per kind incl. a classifier
   group; offer counts; show is false when nothing agent-eligible is older than 24 h and true at 24 h + 1 s;
   an item with a suggestion counts under "you".
3. useTriage + useInboxItems merge + polling (stop polling when no run is active; clear the timer on unmount).
4. TriageBanner with tests for the four states; clicking run calls startTriageRun with the route's scope
   (null fleet-wide, the slug under /p/:slug); a 409 shows the busy text.
5. InboxDetail suggestion block, accept-suggestion primary (key e), classifier sample marking, fix-card preview.
   Tests in Inbox.test.tsx: e on a lesson with a suggestion calls acceptTriageVerdict, not acceptLesson;
   x still calls the manual deny; an item without a suggestion behaves exactly as before.
6. HandledList + tab; undo calls undoTriageVerdict and reloads.
7. Header copy; update the paragraphs that describe the Inbox in the tracked docs (docs/WORKFLOW.md, docs/TOUR.md,
   and anything else `git grep -n "Inbox" -- docs tools/swarmery/docs` shows) so they say what an agent may handle.
   Do not edit tools/swarmery/internal/docsfs/content (untracked snapshot).

RULES: biome only — NEVER npx prettier. No new dependency. No new WS message type. Keep every existing Inbox
test green without weakening it; add vi.mock('../../api/triage', …) to Inbox.test.tsx.

VERIFY:
  npm --prefix /Volumes/Work/swarmery-triage-p5/tools/swarmery/web run lint
  npm --prefix /Volumes/Work/swarmery-triage-p5/tools/swarmery/web run build
  npm --prefix /Volumes/Work/swarmery-triage-p5/tools/swarmery/web test
  go -C /Volumes/Work/swarmery-triage-p5/tools/swarmery test ./internal/docsfs

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, test counts, and a screenshot path or a text rendering of the banner in each state
(VITE_MOCK=1). No push/PR unless told.
```

## Dependencies

Phases 3 and 4 merged (their endpoints are this phase's contract).

## Acceptance Criteria

- [x] `src/api/triage.ts` exports the eight functions above with mock branches, and `npm run build` passes its `tsc --noEmit`.
- [x] `attachSuggestions` and `agentOffer` unit tests pass, including the 24 h boundary and the classifier-group match (`npm test -- inboxModel`).
- [x] The banner renders the offer with both counts, starts a run for the current scope on click, shows progress while a run is active and the result when it ends (`npm test -- TriageBanner`).
- [x] An item with a suggestion shows the verdict and its reasoning above the buttons, and `e` accepts the suggestion; an item without one behaves as before (`npm test -- Inbox`).
- [x] A sampled classifier item shows the agent's answer per question, and the audit line appears once the operator has answered a sample (`npm test -- Inbox`).
- [x] The `handled by agent` tab lists applied verdicts with their reasons and `undo` calls the endpoint (`npm test -- Inbox`).
- [x] `grep -n "will not do without you" tools/swarmery/web/src/pages/inbox/Inbox.tsx` returns nothing, and `go test ./internal/docsfs` passes.
- [x] `npm run lint`, `npm run build` and `npm test` exit 0 in `tools/swarmery/web` of the phase worktree.

## Notes

The glossary drift test (`internal/docsfs/glossary_drift_test.go`) compares `CONCEPTS` with `docs/concepts.md`; it does not read `UI_TERMS` or page copy. Add a concept only if the banner needs an `Explain` tooltip — then add the matching `## ` heading to `tools/swarmery/docs/concepts.md` in the same commit.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [web/src/pages/inbox, web/src/api, internal/docsfs]
files: [web/src/api/triage.ts, web/src/pages/inbox/TriageBanner.tsx, web/src/pages/inbox/HandledList.tsx, web/src/pages/inbox/useTriage.ts, web/src/pages/inbox/inboxModel.ts, web/src/pages/inbox/InboxDetail.tsx, web/src/pages/inbox/Inbox.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["handled tab does not fit the SplitPane item model", "polling timer leaks in tests", "existing Inbox tests assume six sources"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-06T17:05:00Z
note: written by the controller at close — the executors were told not to edit plan docs
files: [web/src/api/triage.ts, web/src/pages/inbox/TriageBanner.tsx, web/src/pages/inbox/HandledList.tsx, web/src/pages/inbox/useTriage.ts, web/src/pages/inbox/inboxModel.ts, web/src/pages/inbox/InboxDetail.tsx, web/src/pages/inbox/Inbox.tsx, web/src/pages/inbox/useInboxItems.ts, docs/TOUR.md, docs/WORKFLOW.md]
size_band: L
duration_band: 4h-8h
outcome: done
```

## Completion Report

**What shipped.** The Inbox works with the triage agent. A status strip offers a run when agent-eligible items are older than 24 h, shows progress while a run is active (polled every 2 s, only then), the result of a run this tab saw end, the open suggestions with one "accept N suggestions" control, and a dismissable error line. An item with a suggestion shows the agent's verdict and reasoning; `e` carries out the suggestion and the button names the action ("mark not useful · agent's suggestion"). A sampled classifier item shows the agent's answer per question and the audit line ("agent matched you on 9 of 10"). The `handled by agent` tab lists what the agent closed in the last 7 days with its reasons and an undo. The header sentence now says what the agent may do.

**Files (branch `feat/inbox-triage-p5-web-inbox`, worktree `/Volumes/Work/swarmery-triage-p5`; 16 paths; commit e949648a after the rebase onto main 448c5ff1; PR #490).** New: `web/src/api/triage.ts` (+test), `web/src/pages/inbox/TriageBanner.tsx` (+test), `HandledList.tsx` (+test), `useTriage.ts` (+test). Modified: `Inbox.tsx`, `InboxDetail.tsx`, `inboxModel.ts`, `useInboxItems.ts`, `Inbox.test.tsx`, `inboxModel.test.ts`, `docs/TOUR.md`, `docs/WORKFLOW.md`. Diff: `reports/phase-5-diff.txt`.

**Verification (2026-10-06, on the reconciled tree).** `npm run lint` → "Checked 299 files … No fixes applied"; `npm run build` (`tsc --noEmit` + vite) → built; `npm test` → 60 files, 748 tests passed; `go test ./internal/docsfs` → ok; `grep -c "will not do without you" Inbox.tsx` → 0. Review: three rounds — round 1 FAIL, round 2 SPEC PASS / QUALITY FAIL, round 3 SPEC PASS / QUALITY PASS.

**Deviations.**
- "Accept all" is client-side, one `POST /verdicts/{id}/accept` per suggestion, and never includes `fix-card` suggestions (controller decision after review 1: a bulk accept created board tasks nobody had read). The strip says "N fix task(s) to read first". `acceptAllTriageVerdicts` stays in the API client, unused by the page.
- `useInboxItems(scope, withTriage = false)`: only the Inbox page pays for the triage requests; the badge and Today page do not.
- The error line has an identity (`start:<text>` / `run:<id>`), is hidden while a run is active, and a new start forgets the previous run's result.

**Where reality diverged.** The prior expected one implementer; the phase took two (5a model + API, 5b page) plus two fix rounds, because the first design tied the suggestions line to "a run ended in this tab" — unreachable after an overnight run.

**Follow-ups (Minor, from review 3; not fixed).**
1. If both the "active run" request and the run fetch fail right after a start, the hook reports the run as ended and does not poll (`useTriage.ts`, `start`).
2. The mount-time "is a run active" answer can arrive after `start()` and clear the run (needs a slow first request).
3. When run A ends and run B is already active at the next poll, A's outcome is never fetched.
4. During "accept all" the detail pane's buttons stay enabled and do nothing (`busy` vs `accepting`); the mutual exclusion itself has no test.

**Blocked calls.** none.

**Delegation cost.** Two implementers (5a, 5b), one fix executor (resumed once after its 40-turn limit), three reviews (round 2: 69k tokens, round 3: 43k); fix round 2 was done by the controller.

**What would have made this cheaper.** Stating in the phase doc that every strip line must be derivable from server state alone (not from what this tab happened to observe) would have avoided both fix rounds.
