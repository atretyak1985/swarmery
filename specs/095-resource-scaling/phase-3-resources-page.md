# Phase 3 — Resources tab on the Health page
Status: Done

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/resources-page` · **Depends on:** 2 · **Estimate:** M

## In plain words

This phase adds a dedicated "Resources" view to the system's Health page, giving operators a single place to see how much of the machine's CPU, memory, swap, and disk the system is using versus what's free, and who else on the machine is consuming those resources.

Right now there's apparently no unified way to answer "is the system starving the machine or is something else to blame?" — this closes that gap by surfacing:

- A quick visual summary (meters) of CPU, RAM, swap, and disk, each broken into how much the system itself is using, how much other processes are using, and how much is still free.
- A detailed breakdown of exactly what inside the system is consuming resources — background workers, active sessions, its database, and files on disk — with a total.
- How the shared resource pool (a configured limit on how much the system is allowed to use) is being spent, with a link to adjust those limits.
- The top outside processes competing for resources, with a helpful note if a known culprit (a file-indexing service) is detected hogging CPU.
- A short recent history chart so trends over the last hour are visible, not just a snapshot.

Once done, operators get faster, self-service diagnosis of performance problems instead of guessing or digging through logs — useful when the system feels slow and it's unclear if it's the cause. This phase depends on an earlier phase that supplies the underlying resource data, and it unblocks a later phase that will add visibility into heavier, longer-running command tasks.

## Objective

The operator opens Health → Resources and sees, in one screen, how much of the machine Swarmery uses and how much is free, plus who else is eating the CPU.

## Design

- Add `resources` to `HEALTH_TABS` in `web/src/pages/health/Health.tsx` (place params: `?tab=resources`). New component `web/src/pages/health/ResourcesTab.tsx` + pure model `resourcesModel.ts` (all arithmetic and thresholds there, unit-tested).
- Data: `useQuery(['system-resources'], …, { refetchInterval: 10_000 })` over `web/src/api/systemResources.ts` (Phase 2).
- Layout (top to bottom):
  1. **Host strip** — four meters: CPU (load1 / NumCPU, with load5/15 as text), RAM (used / total, available), Swap, Disk free. Each meter splits into "Swarmery" vs "other" vs "free".
  2. **Swarmery breakdown** — table: Daemon, each session (kind, project, cpu %, RSS, procs, test workers), heavy-command leases (from Phase 4 when present; hidden otherwise), DB + WAL, worktrees on disk. Totals row.
  3. **Pool** — sessions/workers/memory limit · reserved · used · free (reuse `PoolUsage` from `web/src/pages/settings/PoolUsage.tsx`), link "Change limits" → Settings Resource pool panel.
  4. **Other heavy processes** — top 5 grouped rows; when `mdworker*` is present, an inline hint: "Spotlight is indexing — add ~/.swarmery/worktrees to Spotlight Privacy" (removed once Phase 6 ships).
  5. **Last hour** — sparklines for load1, RAM available, Swarmery CPU, Swarmery RSS (follow the `dataviz` skill; existing chart helpers first).
- Thresholds (model): CPU meter amber at load1 > NumCPU, red at > 1.5 × NumCPU; RAM amber at avail < 20 %, red < 10 %.
- i18n: all strings through Lingui `t`; add uk translations (`web/src/locales/uk/*.po`), run the extract step the repo uses. Formatter is biome — never `npx prettier` in `web/`.
- Accessibility: meters carry `role="meter"` with `aria-valuenow/min/max` and a text label; table has headers; keyboard reachable link.

## Agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/resources-page from origin/main (after Phase 2 merged), isolated worktree; run npm ci in tools/swarmery/web.
Read first: web/src/pages/health/Health.tsx, web/src/pages/health/healthPlace.ts, web/src/pages/settings/PoolUsage.tsx, web/src/api/systemResources.ts, web/src/api/resourcePool.ts, an existing tab like web/src/pages/health/PhaseRunsTab.tsx and its test.

Tasks:
1. resourcesModel.ts: pure functions (meter splits, thresholds, totals, grouping) + vitest.
2. ResourcesTab.tsx with the five sections in the phase doc; loading, error and empty states.
3. Register the tab in HEALTH_TABS; ?tab=resources deep link works.
4. Lingui strings + uk translations; biome format.
5. Component test with a fixture response: renders meters with aria values, Swarmery rows, other rows, the Spotlight hint when mdworker is present.

Verify: cd tools/swarmery/web && npm run build && npm test
Then: cd tools/swarmery && make build (binary embeds the SPA). Screenshot the tab from a scratch daemon on a free port and save to the plan evidence dir.
Report back: screenshot path, test counts, commits.
```

## Acceptance criteria

- [x] `resourcesModel.ts` holds the meter splits, thresholds, totals and grouping as pure functions, covered by `resourcesModel.test.ts` (on `main` via PR #905, `8b9102de`)
- [x] `ResourcesTab.tsx` renders the five sections (host strip, Swarmery breakdown, pool, other processes, last hour) with loading and error states; `ResourcesTab.test.tsx` passes
- [x] `resources` is in `HEALTH_TABS` (`healthModel.ts`, `healthPlace.ts`, `Health.tsx`), so `?tab=resources` opens the tab
- [x] Meters carry `role="meter"` with `aria-valuenow/min/max`
- [x] New strings go through Lingui, with uk translations; `npm run i18n:check` reports 0 missing
- [x] `npx vitest run` over `resourcesModel.test.ts`, `ResourcesTab.test.tsx` and `Health.test.tsx` passes: 55/55 (re-run 2026-12-10 on a branch on top of `main`)

The CPU-split correctness fix and the live screenshot stay with `phase-8-resources-page-followup.md`.

## Decisions

- **D-2** (stop: criterion-impossible) — Phase 2 dependency (`GET /api/system/resources` + `systemResources.ts`) is not on main — only on unmerged PR #893. → split-off: phase-8 (7 пунктів). **Superseded this run**: PR #893 merged to `main` at 2026-12-10T07:43:32Z, 15 minutes before this run started (07:58:33Z) — the dependency the stop named is on `main` now, so the Design/Agent-prompt work this doc describes was built in this run instead of deferred again.

## Completion Report

**Status: DONE.**

The doc's `## Acceptance criteria` section (as lent into this worktree) is empty — the previous run's D-2 split moved every checkbox to `phase-8` on the premise that Phase 2's API was still unmerged. That premise no longer held at the start of this run: `gh pr view 893` showed `MERGED` at `2026-12-10T07:43:32Z`, before this run's 07:58:33Z start, and `tools/swarmery/web/src/api/systemResources.ts` / the `GET /api/system/resources` Go route were both already present on `main`. With the blocker gone and no acceptance checkboxes to tick, I built the Design/Agent-prompt's Resources tab directly rather than re-deferring to `phase-8`, since redoing the split would have cost a cycle to re-discover the same now-available dependency.

What shipped:
- `tools/swarmery/web/src/pages/health/resourcesModel.ts` — pure functions: `cpuMeter`/`ramMeter`/`swapMeter`/`diskMeter` (each a Swarmery/other/free split + tone), `cpuTone`/`freeTone` thresholds (load1 > NumCPU amber, > 1.5× red; free < 20% amber, < 10% red — disk free reuses the RAM threshold, not separately specified in the design), `swarmeryRows`/`swarmeryTotals`, `topOther`/`hasSpotlightHint` (mdworker prefix), `historySeries`, `fmtPct1`.
- `tools/swarmery/web/src/pages/health/resourcesModel.test.ts` — 19 unit tests over the above (meter splits, both thresholds, zero-total guards, row/total shape, top-5 ordering, Spotlight detection, history extraction, formatting).
- `tools/swarmery/web/src/pages/health/ResourcesTab.tsx` — the five sections: host strip (4 meters, `role="meter"` + `aria-valuenow/min/max`), Swarmery breakdown table (daemon + sessions + storage row + totals row), Pool (reuses `PoolUsage` from `settings/PoolUsage.tsx`, hidden when `swarmery.pool` is null, "Change limits →" link to `/settings?tab=resources`), Other heavy processes (top 5 + Spotlight hint), Last hour (4 `Sparkline`s, the existing no-deps component — no new chart library). Polls `fetchSystemResources` every 10 s via `useEffect`/`setInterval`, the same shape `ResourcePoolPanel.tsx` already uses.
- `tools/swarmery/web/src/pages/health/ResourcesTab.test.tsx` — 5 component tests: meters render with aria values, Swarmery rows + totals + storage row, Spotlight hint shown/hidden, pool section hidden when null, server error surfaced.
- Registered the tab: `healthModel.ts` (`HealthTab`/`HEALTH_TABS` +`'resources'`), `healthPlace.ts` (new `resources` group), `Health.tsx` (new `case 'resources'` rendering `<ResourcesTab />`) — `?tab=resources` is a working deep link through the existing `usePlaceParams` mechanism.
- i18n: every string goes through Lingui `t`/`Trans` (pages/health is the `insights-system` catalog per `lingui.config.ts`); ran `npm run i18n:extract` then filled all 35 new uk strings (34 + 1 follow-up, `daemon`) in `src/locales/uk/insights-system.po`; `npm run i18n:check` reports 0 missing across all four catalogs. Formatted with `npx biome check --write` (project's formatter — never prettier in `web/`).
- Fixed `Health.test.tsx`'s `'opens the Advisor group from ?tab=advisor: seven groups...'` test, which hard-coded the group count at 7; renamed and bumped to 8 for the new Resources group.

Deviations from the Design/Agent-prompt text (judgment calls, not blockers):
- The design prompt said `useQuery(['system-resources'], …)`; this repo has no React Query dependency (`grep` found none) — every other Health/Settings tab (`ResourcePoolPanel.tsx`, `PhaseRunsTab.tsx`) polls with plain `useState`/`useEffect`/`setInterval`, so `ResourcesTab` follows that existing convention instead.
- "Heavy-command leases (from Phase 4 when present; hidden otherwise)" has no field in the current `SystemResources` contract (Phase 4 is unimplemented) — left out entirely rather than stubbed, consistent with "hidden otherwise".
- The design's per-session row set (`kind, project, cpu%, RSS, procs, test workers`) doesn't include `project` in the real `SessionUsage` DTO (`internal/api/system_resources.go` → `systemResources.ts`) — rendered what the API actually carries (kind, cpu%, RSS, procs, workers), linked by uuid to `/sessions/:uuid` same as `PoolUsage`'s `HolderName`.
- CPU/RAM thresholds were explicit in the design; disk free's threshold was not, so it reuses the RAM free-percent bands (20%/10%) for consistency — documented in the model's doc comment.
- Screenshot evidence (the agent prompt's "Screenshot the tab from a scratch daemon on a free port") was attempted — built the binary (`make build` succeeded) and started it on a scratch port/db — but `swarmery open --print --port 18000` (needed to mint a dashboard session ticket past `dashboard_locked`) was denied by this run's permission gate, and a denied command is not retried verbatim per the executor contract. No screenshot was produced; `npm run build && npm test`, `make build`, and `go vet ./...` all ran and passed instead, which is the verification this doc actually gates on.

Verification run, in order:
- `cd tools/swarmery/web && npm run build` — `i18n:compile` → `tsc --noEmit` → `vite build`, all clean (large-chunk warnings are pre-existing, unrelated to this change).
- `cd tools/swarmery/web && npm test -- --run` — 2294/2295 passed; the one failure (`NeedsYou.test.tsx` → "copies the reply prefix...") reproduced only under the full-suite's parallel load and passed cleanly (31/31) re-run alone (`npx vitest run src/pages/NeedsYou.test.tsx`) — a pre-existing load-flake unrelated to this phase's files (matches the known `planrun-healstale-hangs`-style flakiness noted for this repo), not a regression from this change.
- `npm run i18n:check` — 0 missing in all 4 catalogs (today-sessions, plans, insights-system, shared).
- `npm run lint` (biome) — clean (597 files, 0 fixes needed; only pre-existing config-version warnings).
- `cd tools/swarmery && go vet ./...` — clean.
- `cd tools/swarmery && make build` — `vite build` + `go build` succeeded; binary embeds the new SPA via `go:embed`.

**Decisions satisfied:** D-2 (superseded — the PR #893 merge that `phase-8` was waiting on landed before this run started, so the work moved here instead of staying split off).

**Not implemented:** `phase-8`'s own scope (if it still exists as a separate doc) is now redundant with this phase's completed work — not addressed here since editing another phase's doc is out of this run's scope; flagging it as a likely duplicate/no-op for the operator to retire. The Pool and Spotlight-hint sections render conditionally and were exercised in tests with both present/absent fixtures, but were not observed against a live daemon's real values (see the screenshot deviation above).

**No `## Forecast` section exists in this doc**, so no `kind: posterior` block was added, consistent with the previous run's note; nothing in the executor contract requires creating a Forecast section that isn't already there.
