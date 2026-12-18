# Phase 2 — Health → Friction gets its own trigger (friction + agent)
Status: Done
**Covers:** SC-3, SC-4, SC-5
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/triage-cap-p2-health-trigger` off `main` (after phase 1 merged) · **Depends on:** 1 · **Estimate:** 1 day

## Goal

Friction groups and failing agents get a trigger of their own on Health → Friction: one control starts a run over the `friction` and `agent` kinds only, shows its progress and result in place, and the tab's states and count refresh from the server when the run ends.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/pages/inbox/useTriageRun.ts` + `useTriageRun.test.ts` (the run part lifted out of `useTriage`)
- Modify `tools/swarmery/web/src/pages/inbox/useTriage.ts` (compose `useTriageRun`; public shape unchanged; `useTriage.test.ts` untouched)
- Create `tools/swarmery/web/src/pages/health/FrictionTriageStrip.tsx` + `FrictionTriageStrip.test.tsx`
- Modify `tools/swarmery/web/src/pages/health/Health.tsx` (render the strip on the Friction tab; pass `reloadFriction` as the run-end reload) + `Health.test.tsx`
- Modify `tools/swarmery/web/src/pages/health/healthModel.ts` (`frictionRunCap`) + `healthModel.test.ts`
- Modify `tools/swarmery/web/src/mock/data.ts` only if the Health mock needs an active-run case (it should not)
- Modify `docs/TOUR.md` (the Health / Friction paragraph) and `docs/WORKFLOW.md`

## Implementation Details

**Hook split.** `useTriageRun(scope, onRunEnd?, enabled = true)` returns `{ run, lastRun, start, startError }` and owns: the mount-time `fetchActiveTriageRun`, the 2 s poll while a run is active (`TRIAGE_POLL_MS`), the single `onRunEnd` call, `start(opts)` with the `TriageBusyError` → follow-the-active-run path, the fast-run path and the "run itself decides" path from the parent plan's phase 5. `useTriage` keeps `open`, `handled`, `audit`, `reload` and composes `useTriageRun(scope, () => { reload(); onRunEnd?.(); }, enabled)`, returning the same fields it returns today. `useTriage.test.ts` must pass without edits — that is the proof the behaviour did not move.

**Cap** (`healthModel.ts`):
```ts
/** Upper bound for a friction + agent run: every untriaged group and every agent row Health holds (25 when agents have not loaded). */
export function frictionRunCap(friction: RetroFrictionResp | null, agents: RetroAgentsResp | null): number
```
`= untriagedErrors(friction).length + (agents?.agents.length ?? 25)`, and at least 1. The agent source lists a subset of those rows (`internal/api/triage_agents.go:70-114`), so the bound holds; the engine ignores the excess.

**Strip** (`FrictionTriageStrip.tsx`, props only, after `TriageBanner.tsx`'s pattern, one line):
- idle: `N untriaged groups · agents are checked by rule` + button `run triage` (disabled when `busy`); when `N` is 0 the text reads `no untriaged groups · agents are checked by rule` and the button stays — a failing agent can exist with no friction;
- running: `role="status"` `triage running · done of total` (no button);
- ended this visit: `agent muted X · filed Y · failed Z` with `dismiss` (counts from `lastRun.applied` split is not available — show `applied / suggested / failed` from the run record: `agent closed X · left Y suggestions · Z failed`, the same wording as the Inbox strip);
- error: `role="alert"` with `retry` and `dismiss`, hidden while a run is active (phase 5's rule).

`Health.tsx`: on the Friction tab, above the Retro section, render `<FrictionTriageStrip … />` driven by `useTriageRun(projectSlug ?? null, reloadFriction, tab === 'friction')`; `onStart` calls `start({ kinds: ['friction', 'agent'], cap: frictionRunCap(friction, agents) })`. `reloadFriction` is Health's existing friction loader (phase 8); the Retro section's own copy reloads through `onFrictionChanged` the same way the unmute path does — call both, as the unmute path does.

**409 while an Inbox run is active**: `useTriageRun` follows the active run (`TriageBusyError.activeRunId`), so the strip shows that run's progress; no second run starts. Assert it.

Docs — `docs/TOUR.md` Health paragraph: "On Friction, **run triage** starts a run over the recurring error groups and the agents that fail in most runs — nothing from the Inbox; a group judged noise is muted for 30 days, a fixable one gets a recommendation with a fix task to accept in the Inbox." `docs/WORKFLOW.md`: one sentence that the two triggers split the work and the nightly routine labels the classifier only.

## Copy-paste Agent Prompt

```
You are implementing phase 2 of the triage-run-cap plan in the swarmery repo (tools/swarmery/web, React 19 / TypeScript strict / Vite / Tailwind 4). Phase 1 is merged: startTriageRun(project, {kinds?, cap?}) exists.

SAFETY CHECK FIRST: run `git rev-parse --show-toplevel` as its own Bash call. If it prints exactly /Volumes/Work/swarmery you are in the shared primary checkout — STOP, change nothing, report it. Continue only in an isolated worktree.
STEP 0 (each its own Bash call): git checkout --detach <base sha given by the controller>; npm --prefix tools/swarmery/web ci

READ FIRST: web/src/pages/inbox/useTriage.ts and useTriage.test.ts (what must keep passing); web/src/pages/inbox/TriageBanner.tsx (the strip pattern and copy);
web/src/pages/health/Health.tsx (tabs, friction + agents state, reloadFriction), HealthOverview.tsx, healthModel.ts (untriagedErrors), Health.test.tsx (fixtures, renderAt);
web/src/pages/Retro.tsx around ErrorGroupsPanel's call site (onFrictionChanged); web/src/api/triage.ts (StartTriageOptions, TriageBusyError, fetchActiveTriageRun).

TASKS
1. Extract useTriageRun(scope, onRunEnd?, enabled) from useTriage without changing useTriage's returned fields; useTriage.test.ts passes UNEDITED. New useTriageRun.test.ts: start forwards opts; busy → follows the active run; fast run reports once; a failed "active" request lets the run's own status decide; poll stops and onRunEnd fires once; enabled=false makes no requests.
2. healthModel.ts: frictionRunCap(friction, agents) as in the phase doc; tests for 0 untriaged, agents loaded / not loaded, floor of 1.
3. FrictionTriageStrip.tsx (props only) with the four states in the phase doc; FrictionTriageStrip.test.tsx: each state's text and controls; no run-triage button while running; error hidden while running; accessible names.
4. Health.tsx: render the strip on the Friction tab only, wired to useTriageRun with enabled = (tab === 'friction'); onStart sends {kinds: ['friction','agent'], cap: frictionRunCap(...)}; on run end reload friction in Health AND through Retro's onFrictionChanged path. Health.test.tsx: the click calls startTriageRun('shop' | null, {kinds: ['friction','agent'], cap: N}) with N from the fixture; progress shows while a run is active; fetchRetroFriction is called again after the run ends and the tab count reflects the new data; a 409 (TriageBusyError) shows the active run's progress and starts nothing; the strip is absent on other tabs.
5. docs/TOUR.md and docs/WORKFLOW.md as in the phase doc.

RULES: biome only — NEVER npx prettier. No new dependency. Keep every existing Inbox, Health and Retro test green without editing useTriage.test.ts. Do not commit, push or edit plan documents. One operation per Bash call.

VERIFY (each its own Bash call):
  npm --prefix tools/swarmery/web run lint
  npm --prefix tools/swarmery/web run build
  npm --prefix tools/swarmery/web test
  go -C tools/swarmery test ./internal/docsfs -count=1

REPORT BACK: git status --short; the result line of each verify command with test counts; the request body the Health test asserts (fleet and project); the two resulting strip texts for 0 and N untriaged groups; any deviation with its reason; any refused or failed tool call.
```

## Dependencies

Phase 1 merged (the `startTriageRun(project, opts)` signature). The parent plan's phases 7 and 8 are merged on `main` (friction states, `reloadFriction`, `onFrictionChanged`).

## Acceptance Criteria

- [x] `useTriageRun` owns start / poll / `lastRun` / `startError`; `useTriage` composes it and `useTriage.test.ts` passes without edits (`npm test -- useTriage`).
- [x] `frictionRunCap` = untriaged groups + agent rows (25 when agents are not loaded), at least 1 (`npm test -- healthModel`).
- [x] The strip renders its idle, running, ended and error states with the copy above, offers no run while one is active and hides the error while one is active (`npm test -- FrictionTriageStrip`).
- [x] On the Friction tab the click starts a run with `kinds` `['friction','agent']` and `cap` = `frictionRunCap`, fleet-wide and under `/p/:slug`; when the run ends the friction data is fetched again and the tab count reflects it; a 409 shows the active run's progress and starts nothing; the strip is absent on other tabs (`npm test -- Health`).
- [x] `docs/TOUR.md` and `docs/WORKFLOW.md` say what the Friction trigger starts and that the nightly routine labels the classifier only; `go test ./internal/docsfs` passes.
- [x] `npm run lint`, `npm run build`, `npm test` exit 0 in `tools/swarmery/web`; `make -C tools/swarmery test` exits 0 in the phase worktree.

## Notes

The agent source's threshold (`SWARMERY_TRIAGE_AGENT_ERROR_RATE`) is server-side and unknown to the client; that is why the Health cap counts every agent row rather than the eligible ones. A friction `fixable` verdict files a T1 recommendation whose fix-card suggestion is accepted in the Inbox — the strip's result line says "left Y suggestions" for that reason, and the Inbox's own banner will offer those suggestions as before.

## Forecast

```yaml
kind: prior
written_at: 2026-10-07T06:00:00Z
areas: [web/src/pages/inbox, web/src/pages/health, docs]
files: [web/src/pages/inbox/useTriageRun.ts, web/src/pages/inbox/useTriage.ts, web/src/pages/health/FrictionTriageStrip.tsx, web/src/pages/health/Health.tsx, web/src/pages/health/healthModel.ts, docs/TOUR.md, docs/WORKFLOW.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the hook split moves a timer or a setState and breaks a useTriage timing test", "Health's Friction tab renders Retro lazily and the strip has no place to mount", "the agents state is scoped differently from friction (range vs project)"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-07T06:20:00Z
areas: [web/src/pages/inbox, web/src/pages/health, web/src/pages/Retro.tsx, docs]
files: [web/src/pages/inbox/useTriageRun.ts, web/src/pages/inbox/useTriage.ts, web/src/pages/health/FrictionTriageStrip.tsx, web/src/pages/health/Health.tsx, web/src/pages/health/healthModel.ts, web/src/pages/Retro.tsx, docs/TOUR.md, docs/WORKFLOW.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["Retro's friction copy is private state (its own loadFriction); Health cannot reach it through onFrictionChanged, which flows Retro → Health — a small reload-key prop on Retro is needed", "the hook split moves the reload call order in the poll-end path and a useTriage timing test notices", "Health.test mocks ../../api but not ../../api/triage; the strip's hook needs its own mock or fetch stub"]
confidence: 0.75
```

## Completion Report

**Shipped** — commit `0b1418b0` on `swarm/phase-32989` (stacked on phase 1's `swarm/phase-32988`), not pushed.

- `web/src/pages/inbox/useTriageRun.ts` (new): owns the mount-time `fetchActiveTriageRun`, the 2 s poll (`TRIAGE_POLL_MS`, moved here and re-exported from `useTriage`), the single `onRunEnd`, and `start(opts)` with the busy → follow-the-active-run, fast-run and "run itself decides" paths. `useTriage.ts` now composes `useTriageRun(scope, () => { reload(); onRunEnd?.(); }, enabled)`. Its returned fields are unchanged, and `useTriage.test.ts` passes **unedited**. `useTriageRun.test.ts` adds 7 tests: opts forwarded, busy follows the active run, other errors surface, fast run reports once, failed "active" lets the run decide, poll stops with one `onRunEnd`, enabled=false makes no requests.
- `healthModel.ts`: `frictionRunCap(friction, agents)` = `untriagedErrors(friction).length + (agents?.agents.length ?? 25)`, at least 1 (`AGENT_ROWS_FALLBACK = 25`). 4 new tests: untriaged + agent rows (denials, single-count and triaged groups excluded), 0 untriaged, agents not loaded, floor of 1.
- `health/FrictionTriageStrip.tsx` (new, props only, follows TriageBanner's pattern). It has four states: idle (`N untriaged group(s) · agents are checked by rule` / `no untriaged groups · agents are checked by rule`, with **run triage**), running (`role="status"` `triage running · done of total`, no button), ended (`agent closed X · left Y suggestion(s)[ · Z failed]` + dismiss, the Inbox wording) and error (`role="alert"` + retry + "dismiss error", hidden while running). 10 tests.
- `Health.tsx`: on the Friction tab only, the strip renders above the Retro section, driven by `useTriageRun(projectSlug, onFrictionRunEnd, tab === 'friction')`. `onStart` sends `{ kinds: ['friction','agent'], cap: frictionRunCap(friction, agents) }`. The error identity and dismiss handling mirror `Inbox.tsx`. On run end, Health's `reloadFriction()` runs and a `frictionReloadKey` is bumped so the embedded Retro panel refetches its own copy.
- `Health.test.tsx`: mocks `../../api/triage`, plus 6 tests. Fleet click → `startTriageRun(null, {kinds:['friction','agent'], cap: 2})` (1 untriaged group + 1 agent row), then progress `triage running · 1 of 3` and no button. `/p/shop` → `startTriageRun('shop', {…cap: 2})`. On run end, `fetchRetroFriction` is called exactly twice more (Health + Retro), the tab count drops 2 → 1 and the strip reads `no untriaged groups …`. A 409 (`TriageBusyError(3)`) shows `triage running · 4 of 9`, makes one start call and shows no alert. A run in flight at tab open shows its progress. The strip is absent on Agents/Overview, and no run request is made there.
- Docs: `docs/TOUR.md` Health paragraph has the phase doc's sentence. `docs/WORKFLOW.md` says the Friction trigger covers error groups + failing agents, the two triggers split the work, and the nightly routine labels the classifier's guesses only. I checked that against `internal/routines/inbox_triage_seed_test.go`, which asserts `--kinds classifier`.

**Strip texts**: 0 untriaged → `no untriaged groups · agents are checked by rule`; N=3 → `3 untriaged groups · agents are checked by rule` (N=1 → `1 untriaged group · …`).

**Verification** (in the phase worktree):
- `npm run lint` → `Checked 303 files … No fixes applied.` (exit 0)
- `npm run build` → `✓ built in 494ms` (tsc --noEmit included; only the existing >500 kB chunk warning)
- `npm test` → `Test Files 62 passed (62) · Tests 791 passed (791)`
- `go test ./internal/docsfs -count=1` → `ok … 0.395s`
- `make -C tools/swarmery test` → the first run failed `internal/runcore TestStart_KillsDescendantTree` ("descendant survived the cancelled run"), a process-tree test that is known to be load-flaky. It is unrelated: this phase changes no Go. Alone (`-count=3`) it passed, the `runcore` package passed, and a full `make test` re-run exited 0 (96 packages ok).
- Mutation check: with the Retro reload-key bump commented out, the run-end Health test fails. It was restored.

**Deviations**
1. `web/src/pages/Retro.tsx` was modified, although the file list did not include it. Retro's friction copy is private state (`loadFriction`), and `onFrictionChanged` flows Retro → Health, so Health cannot reach Retro's copy through it. A new optional prop `frictionReloadKey` refetches Retro's friction only when the key changes, not on mount and not on a range change. Standalone `/retro` is unaffected.
2. The tests mock `../../api/triage` in `Health.test.tsx`, because the hook imports from that module and not from `../../api`.
3. Environment: the worktree lent only the repo-root `node_modules`. I symlinked `tools/swarmery/web/node_modules` → the main checkout's web install, with no package install (untracked and ignored, not committed).
4. `mock/data.ts` is untouched, as expected.

**Where reality diverged**: the forecast's main risk did not materialise: the hook split broke no `useTriage` timing test. The real snag was the one the posterior forecast named: Retro's private friction state needed a reload-key prop. Size and duration stayed in band (M, ~1 h).

