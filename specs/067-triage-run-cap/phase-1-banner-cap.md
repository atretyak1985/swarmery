# Phase 1 — The Inbox banner sends kinds + cap
Status: Done
**Covers:** SC-1, SC-2, SC-4, SC-5
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/triage-cap-p1-banner` off `main` · **Depends on:** — · **Estimate:** 0.5 day

## Goal

A click on the Inbox banner starts a run over exactly the items the banner counts: the request carries the four Inbox kinds and a cap equal to the shown count, so the engine's default of 50 items never decides what the click does.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/api/triage.ts` (`startTriageRun`, `:237-246`) + `web/src/api/triage.test.ts`
- Modify `tools/swarmery/web/src/pages/inbox/useTriage.ts` (`start`, `:134-166`; `TriageState.start`, `:36`) + `useTriage.test.ts`
- Modify `tools/swarmery/web/src/pages/inbox/Inbox.tsx` (`onStart`, `:221-225`) + `Inbox.test.tsx`
- Modify `tools/swarmery/web/src/pages/inbox/inboxModel.ts` (export `TRIAGE_INBOX_KINDS` beside `AGENT_KINDS`, `:304`)
- Modify `tools/swarmery/internal/api/triage_test.go` (one test: request body → `StartReq`)
- Modify `docs/TOUR.md` (`:91`, the banner paragraph) and `docs/WORKFLOW.md` (the triage paragraph)

## Implementation Details

`api/triage.ts`:
```ts
export interface StartTriageOptions {
  /** Kinds the run visits; the server's registry order applies. Omitted = every registered kind. */
  kinds?: readonly string[];
  /** Most items the run takes, across its kinds; omitted = the server's DefaultCap (50); the server clamps to MaxCap (1000). */
  cap?: number;
}
export async function startTriageRun(project: string | null, opts: StartTriageOptions = {}): Promise<{ id: number }>
```
Body: `{ project?, kinds?, cap? }` — a field is present only when given; `cap` is sent only when it is a positive integer (`Number.isInteger(cap) && cap > 0`). The 409 → `TriageBusyError` path is unchanged.

`inboxModel.ts`: `export const TRIAGE_INBOX_KINDS: readonly string[] = [...AGENT_KINDS]` with the sort order of `kindOrder` (`internal/triage/policy.go:45`): `['classifier', 'advisor', 'lesson', 'retire']`. The banner's count and the run's kinds come from the same set, so they cannot drift apart.

`useTriage.ts`: `start(opts?: StartTriageOptions)`; it passes `opts` to `startTriageRun(scope, opts)` and changes nothing else.

`Inbox.tsx`: `onStart` becomes
```ts
onStart={() => {
  setAcceptResult(null);
  setDismissedError(null);
  void triage.start({ kinds: TRIAGE_INBOX_KINDS, cap: offer.agent });
}}
```
where `offer = agentOffer(items, now)` is computed once per render (it is already computed inline for the banner — lift it to a `const`). `offer.agent` is at least 1 whenever the offer is shown (`agentOffer`, `inboxModel.ts:470-474`); the retry button in the error line calls the same `onStart`.

`internal/api/triage_test.go` — `TestTriageAPIStartBodyReachesStartReq`: using the fake-source server (`serverWithTriage`), `POST /api/triage/runs` with `{"kinds":["classifier","advisor"],"cap":3}` and read the run back: `kinds` equal `["classifier","advisor"]` (the record stores the request's kinds), `total` ≤ 3 with more than 3 items offered; then `{"cap":5000}` → the run's `total` ≤ `triage.MaxCap`; then `{}` → `total` ≤ `triage.DefaultCap` with more than 50 items offered. If `serverWithTriage`'s fake source cannot offer that many items, add a second fake with a configurable item count in the test file — no production change.

Docs — `docs/TOUR.md:91` and the matching sentence in `docs/WORKFLOW.md`: "**run triage** starts a run over exactly the items the strip counts — the classifier's guesses, advisor findings, lesson candidates and retirements — and never over Health's friction groups or agents; a run visits at most 1000 items." The glossary drift test reads `docs/concepts.md`, which this phase does not touch.

## Copy-paste Agent Prompt

```
You are implementing phase 1 of the triage-run-cap plan in the swarmery repo (tools/swarmery, Go + React 19 / TypeScript strict / Vite / Tailwind 4).

SAFETY CHECK FIRST: run `git rev-parse --show-toplevel` as its own Bash call. If it prints exactly /Volumes/Work/swarmery you are in the shared primary checkout — STOP, change nothing, report it. Continue only in an isolated worktree.
STEP 0 (each its own Bash call): git checkout --detach <base sha given by the controller>; npm --prefix tools/swarmery/web ci

READ FIRST: tools/swarmery/web/src/api/triage.ts (startTriageRun, TriageBusyError); web/src/pages/inbox/useTriage.ts (start);
web/src/pages/inbox/Inbox.tsx (onStart, agentOffer call); web/src/pages/inbox/inboxModel.ts (AGENT_KINDS, agentOffer);
tools/swarmery/internal/api/triage.go lines 40-80 (the start body) and internal/api/triage_test.go (serverWithTriage, TestTriageAPIRunLifecycle);
tools/swarmery/internal/triage/service.go lines 14-24 and 109-120 (DefaultCap, MaxCap, Start); docs/TOUR.md line 91.

TASKS
1. api/triage.ts: StartTriageOptions {kinds?, cap?}; startTriageRun(project, opts = {}) sends project/kinds/cap only when given, cap only when a positive integer. Test in api/triage.test.ts: the body for (null, {}) is {}; for ('shop', {kinds:[…], cap: 7}) it is {project:'shop', kinds:[…], cap: 7}; cap 0 and cap 2.5 are not sent.
2. inboxModel.ts: export TRIAGE_INBOX_KINDS = ['classifier','advisor','lesson','retire'] built from AGENT_KINDS; a unit test asserts the two agree.
3. useTriage.ts: start(opts?) forwards opts to startTriageRun; useTriage.test.ts asserts startTriageRun was called with (scope, opts) and that the busy / fast-run / failed-active paths are unchanged (existing tests stay green).
4. Inbox.tsx: onStart passes {kinds: TRIAGE_INBOX_KINDS, cap: offer.agent}. Inbox.test.tsx: the existing "offers a run … starts it unscoped" and "… with the project slug" tests now assert startTriageRun was called with (null | 'shop', {kinds: TRIAGE_INBOX_KINDS, cap: N}) where N is the fixture's agent-eligible count; the retry button sends the same body.
5. internal/api/triage_test.go: TestTriageAPIStartBodyReachesStartReq as described in the phase doc (kinds recorded; cap honoured; cap above MaxCap clamped; no cap → DefaultCap).
6. docs/TOUR.md and docs/WORKFLOW.md: the banner sentence as in the phase doc.

RULES: biome only — NEVER npx prettier. No new dependency. Do not change the engine, the API handler or DefaultCap/MaxCap. Do not commit, push or edit plan documents. One operation per Bash call (no &&, ;, ||).

VERIFY (each its own Bash call):
  npm --prefix tools/swarmery/web run lint
  npm --prefix tools/swarmery/web run build
  npm --prefix tools/swarmery/web test
  go -C tools/swarmery test ./internal/api -run 'TriageAPI' -count=1
  go -C tools/swarmery test ./internal/docsfs -count=1

REPORT BACK: git status --short; the result line of each verify command with test counts; the exact request body the Inbox test asserts; any deviation with its reason; any refused or failed tool call.
```

## Dependencies

None in this plan. The parent plan's phases 5 and 6 are merged on `main` (d4f5ba24 or later).

## Acceptance Criteria

- [x] `startTriageRun` sends `kinds` and `cap` only when given, `cap` only when a positive integer (`npm test -- api/triage`).
- [x] `TRIAGE_INBOX_KINDS` equals the `AGENT_KINDS` set in `kindOrder` order (`npm test -- inboxModel`).
- [x] `useTriage.start(opts)` forwards the options and its existing start paths pass unchanged (`npm test -- useTriage`).
- [x] The banner's click and its retry send `{ kinds: TRIAGE_INBOX_KINDS, cap: <the shown count> }`, unscoped on `/inbox` and with the slug under `/p/:slug/inbox` (`npm test -- Inbox`).
- [x] At the API boundary a request's `kinds` are recorded and its `cap` is honoured; a cap above `MaxCap` is clamped; a request without a cap takes `DefaultCap` (`go test ./internal/api -run TriageAPIStartBodyReachesStartReq`).
- [x] `docs/TOUR.md` and `docs/WORKFLOW.md` say what the banner starts and the 1000-item ceiling; `go test ./internal/docsfs` passes.
- [x] `npm run lint`, `npm run build`, `npm test` exit 0 in `tools/swarmery/web`; `make -C tools/swarmery test` exits 0 in the phase worktree.

## Notes

`TestRunCapCountsOnlyUnblockedItems` (`internal/triage`) already proves blocked items do not consume the cap, so a cap equal to the banner's count is enough even when some counted items are blocked by a recent skip. Nothing in this phase makes the banner show the `MaxCap` clamp; the result line after the run is the truth, and the guides name the ceiling.

## Forecast

```yaml
kind: prior
written_at: 2026-10-07T06:00:00Z
areas: [web/src/api, web/src/pages/inbox, internal/api, docs]
files: [web/src/api/triage.ts, web/src/pages/inbox/useTriage.ts, web/src/pages/inbox/Inbox.tsx, web/src/pages/inbox/inboxModel.ts, internal/api/triage_test.go, docs/TOUR.md, docs/WORKFLOW.md]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["serverWithTriage's fake source offers too few items for the cap assertions", "the Inbox fixture's agent-eligible count is not obvious from the test file"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-07T06:10:00Z
areas: [web/src/api, web/src/pages/inbox, internal/api, docs]
files: [web/src/api/triage.ts, web/src/api/triage.test.ts, web/src/pages/inbox/useTriage.ts, web/src/pages/inbox/useTriage.test.ts, web/src/pages/inbox/Inbox.tsx, web/src/pages/inbox/Inbox.test.tsx, web/src/pages/inbox/inboxModel.ts, web/src/pages/inbox/inboxModel.test.ts, internal/api/triage_test.go, docs/TOUR.md, docs/WORKFLOW.md]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["the phase worktree was cut from a pre-triage commit and had to be moved to origin/main first", "the fake source is 'friction', not an Inbox kind — the Go test needs its own configurable fake kind (no production change)", "make test is load-flaky on four known tests"]
confidence: 0.85
```

## Completion Report

**Shipped.** A click on the Inbox banner (and its retry) now sends `{ kinds: TRIAGE_INBOX_KINDS, cap: offer.agent }` to `POST /api/triage/runs`. The run covers exactly the items the strip counts, and the engine's `DefaultCap` of 50 no longer decides what a click covers. No engine, handler or cap constant was changed.

- `web/src/api/triage.ts` — `StartTriageOptions { kinds?, cap? }`; `startTriageRun(project, opts = {})` sends `project`/`kinds`/`cap` only when given, and `cap` only when `Number.isInteger(cap) && cap > 0`. The 409 → `TriageBusyError` path is unchanged.
- `web/src/pages/inbox/inboxModel.ts` — `TRIAGE_INBOX_KINDS = [...AGENT_KINDS]`, which gives `['classifier','advisor','lesson','retire']` because the Set's insertion order already follows `kindOrder`.
- `web/src/pages/inbox/useTriage.ts` — `start(opts?)` forwards `opts` to `startTriageRun(scope, opts)`. Nothing else changed.
- `web/src/pages/inbox/Inbox.tsx` — `const offer = agentOffer(items, now)` is lifted out of the JSX; `onStart` calls `triage.start({ kinds: TRIAGE_INBOX_KINDS, cap: offer.agent })`.
- `internal/api/triage_test.go` — `TestTriageAPIStartBodyReachesStartReq` with three subtests, each on a fresh `serverWithTriage`, plus a test-only `apiCountSource` that offers N items of one kind:
  - `{"kinds":["classifier","advisor"],"cap":3}` with 12 items offered → `kinds` recorded and `total == 3`.
  - `{"cap":5000}` with 1001 items → `total == MaxCap`.
  - `{}` with 60 items → `total == DefaultCap`.
- `docs/TOUR.md` and `docs/WORKFLOW.md` — the banner sentence from the phase doc, including the 1000-item ceiling.
- Tests:
  - `api/triage.test.ts`: the bodies for `{}`, `{kinds, cap: 7}` with `'shop'`, `cap: 0` and `cap: 2.5`.
  - `inboxModel.test.ts`: the order and the set equal `AGENT_KINDS`.
  - `useTriage.test.ts`: `start(opts)` → `startTriageRun('web', opts)`, and `start()` → `('web', undefined)`.
  - `Inbox.test.tsx`: the unscoped click asserts `(null, { kinds: TRIAGE_INBOX_KINDS, cap: 4 })` and the banner text `4 can be handled by an agent · 3 need you`; `/p/shop/inbox` asserts `('shop', { kinds: TRIAGE_INBOX_KINDS, cap: 3 })`; the retry test asserts that both calls send the same body.

**Commits** (branch `swarm/phase-32988`):
- `d3287033` feat(swarmery): the Inbox banner's run sends its kinds and the shown count as cap
- `11544513` docs: say what the Inbox's run triage covers and its 1000-item ceiling

**Verification**
- `npm run lint` → `Checked 299 files … No fixes applied.`
- `npm run build` → `tsc --noEmit` clean, `✓ built in 474ms` (only the usual chunk-size warning).
- `npm test` → `Test Files 60 passed (60) · Tests 764 passed (764)`.
- `go test ./internal/api -run TriageAPI -count=1 -v` → all PASS, including `TestTriageAPIStartBodyReachesStartReq` and its 3 subtests.
- `go test ./internal/docsfs -count=1` → `ok`.
- `make -C tools/swarmery test` → the first run failed in `internal/toolproc` (`TestProcessExitBecomesFailed`, "timed out waiting for state=failed"). That package is untouched by this phase and the test is known to be flaky under load. Run alone `-count=3` it passed, and a second full `make test` passed with no failures.

**Where reality diverged**
- The phase worktree had been cut from `e9082325`, an articles commit from before the triage code existed (no `internal/triage`, no `api/triage.ts`). That commit is also on `feat/article-writing-skills`, so nothing was lost when I hard-reset `swarm/phase-32988` to `origin/main` (`a65a88c9`, which contains `d4f5ba24`) before starting. The work is on the harness branch `swarm/phase-32988`, not on `feat/triage-cap-p1-banner`.
- The web `node_modules` had not been lent into the worktree (only the root one was). I symlinked `tools/swarmery/web/node_modules` to the main checkout's copy, the same way the harness lends the root one. No install was run.
- Under `/p/shop/inbox` the banner shows 3, not 4: the scoped page reads `fetchProjectRecommendations`, which the test leaves unmocked, so the advisor finding is missing. The scoped test therefore asserts `cap: 3` and the banner's `3 can be handled` text. The point is still the same: the cap equals the shown count.
- The Go test uses a new test-only fake (`apiCountSource`), because `serverWithTriage`'s fake is the non-Inbox `friction` kind and offers only one item. Its three subtests each start a fresh server, so verdicts from one run cannot block the items of the next.
- `biome format` could not be run on single files: the worktree root has its own `biome.json`, which clashes with the web one. `biome lint src`, the CI gate, is clean.

**Deferred.** Nothing in this phase's scope. As the Notes say, the banner still does not show the `MaxCap` clamp.
