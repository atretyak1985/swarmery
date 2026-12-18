# Triage run cap — the click starts what it promises

**Started:** 2026-10-07 · **Status:** active

**Task:** 2026-10-07-triage-run-cap · **Repo:** `/Volumes/Work/swarmery` (`tools/swarmery`, Go + React) · **Spec:** `spec.md` (SC-1 … SC-5) · **Parent:** 2026-10-06-inbox-triage-agent, closed 2026-10-07; this is its follow-up 1.

## Objective

Make the Inbox banner's `run triage` start a run over exactly the items the banner counts, and give Health → Friction its own trigger for friction groups and failing agents — so no run depends on the engine's silent default of 50 items.

## Architecture decisions (verified in code)

1. **The cap is decided by the caller that knows the count, not by the engine.** `POST /api/triage/runs` already accepts `kinds` and `cap` (`tools/swarmery/internal/api/triage.go:47-50`, passed straight into `triage.StartReq` at `:76`). The web's `startTriageRun` sends neither (`tools/swarmery/web/src/api/triage.ts:237-246`). The fix is in the web; the engine's `DefaultCap` (50) stays as the guard for bare API and CLI calls, and `MaxCap` (1000) stays the ceiling (`internal/triage/service.go:18-22`, `:116-119`).
2. **One Inbox item is one engine item**, so the banner's count is the right cap. `groupClassifier` makes one Inbox item per session (`inboxModel.ts:237-258`), and the classifier source makes one engine item per session with one part per queued decision (`internal/triage/source_classifier.go:74-86`). Advisor recommendations, lesson candidates and retirements are one item each on both sides. Blocked items (an open sample, a recent skip, an undone label) do not consume the cap (`TestRunCapCountsOnlyUnblockedItems`), so the cap is an upper bound and a run that finds fewer eligible items simply ends early.
3. **The banner's kinds are `AGENT_KINDS`** (`inboxModel.ts:304`: classifier, advisor, lesson, retire). Friction and agent items live on Health, so the banner's run must not visit them — that is what "exactly the items that view shows" means.
4. **Health gets the same hook, not a second one.** `useTriage` (`web/src/pages/inbox/useTriage.ts`) already owns start / poll / `lastRun` / `startError`; phase 2 lifts that part into `useTriageRun(scope, onRunEnd, enabled)` and has `useTriage` compose it, so the Inbox behaviour and its tests stay as they are. Health already keeps the friction data and reloads it after an unmute (`Health.tsx` `reloadFriction`, `Retro.tsx` `loadFriction` / `onFrictionChanged`, phase 8) — the run's end calls the same reload.
5. **The Health cap is an upper bound the client can compute.** Friction: `untriagedErrors(friction).length` (`web/src/pages/health/healthModel.ts`). Agents: the agent source lists only improvable agents over the threshold (`internal/api/triage_agents.go:70-114`), a subset of the rows Health already holds in its `agents` state (`Health.tsx:139`, `fetchRetroAgents`); `agents.agents.length` bounds it. When the agents response has not loaded yet, use 25 (the registry ships 23 agents today); the engine ignores the excess.
6. **No engine or API change.** Both phases are web + docs. A Go test is added only to pin SC-2 at the API boundary.

## Phase sequencing

| # | Phase | Doc | Depends on | Parallel |
|---|---|---|---|---|
| 1 | Inbox banner sends kinds + cap | `phase-1-banner-cap.md` | — | a |
| 2 | Health → Friction trigger (friction + agent) | `phase-2-health-trigger.md` | 1 | — |

Critical path: 1 → 2 (phase 2 reuses the `startTriageRun(project, opts)` signature and the hook extraction order matters: phase 1 changes `useTriage.start`, phase 2 splits the hook). Two PRs, phase 2 rebased on phase 1's merge.

## Defaults this plan sets

- Banner: `kinds = [...AGENT_KINDS]`, `cap = offer.agent`. The strip's copy does not change; the result line already shows what the run closed and left.
- Health: `kinds = ['friction', 'agent']`, `cap = untriaged groups + agent rows (or 25)`; the control is shown on the Friction tab whenever the tab has data, disabled while a run is active.
- `DefaultCap` 50 and `MaxCap` 1000 unchanged.

## Cross-cutting risks

- **A queue above `MaxCap`.** The server clamps `cap` to 1000; the banner would still read "N can be handled". Accepted: the result line shows the truth, and 1000 items is about $50 — a run that size should not be one click anyway. Phase 1 adds the `MaxCap` sentence to the guides; no UI change.
- **Two triggers, one single-flight engine.** A Health run while an Inbox run is active gets `409`; `useTriageRun` already treats that as "follow the active run" (`TriageBusyError`). Phase 2 asserts the Health control shows the active run's progress in that case.
- **The hook split changes Inbox code that is live.** Phase 2 keeps `useTriage`'s public shape and its test file unchanged; the extracted hook gets its own tests for the start paths (busy, fast run, failed "active" request).
- **Load-flaky local Go tests** (`internal/api` accounts, `internal/toolproc`, `internal/usage`): re-run a failing untouched package alone before calling a gate red.

## Definition of Done

- [ ] SC-1 … SC-5 ticked in `spec.md` by their covering phases.
- [ ] Two PRs merged to `main`, each green on `swarmery-ci`.
- [ ] The live daemon rebuilt from merged `main` and one banner click observed to start a run whose `kinds` and `total` match the banner (read from `GET /api/triage/runs/{id}`).
