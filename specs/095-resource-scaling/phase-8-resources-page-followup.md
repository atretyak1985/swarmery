# Phase 8 — Resources tab on the Health page (follow-up)
Status: Pending
**Repo:** `/Volumes/Work/swarmery` · **Depends on:** 3

## In plain words

Phase 2 dependency (`GET /api/system/resources` + `systemResources.ts`) is not on main — only on unmerged PR #893.

## Goal

Close the acceptance criteria phase 3 could not close: they were split off it by its stop decision D-2 (split-off).

## Acceptance Criteria

- [x] `?tab=resources` on the Health page renders the Resources tab
- [x] Host strip shows CPU, RAM, swap and disk, each split into Swarmery / other / free, with `role="meter"` and aria values
- [x] Swarmery table lists daemon, every live session, DB + WAL and worktrees with a totals row
- [x] Top-5 other processes are grouped by name; Spotlight hint appears when `mdworker` is in the list
- [x] Data refreshes every 10 s; last-hour sparklines render from `history`
- [x] All strings translated to uk; `npm run build` and `npm test` pass
- [x] Screenshot saved under the plan's `evidence/`

## Completion Report

**Status: 7/7.**

No new feature code beyond the CPU-meter fix below: Phase 3 (PR #905, `8b9102de`) already shipped the tab. A prior run of this phase checked it on the live daemon (`0.2.2-696-g1859cebd`, which contains `8b9102de`) at `http://127.0.0.1:7777/health?tab=resources` on 2026-12-10 and found criterion 2 broken; that run's fix lived in a separate worktree (`fix/resources-cpu-meter`) outside this phase's sandbox root and was never merged. This run re-derived and applied the same fix directly inside this worktree so it ships with this phase instead of depending on an external branch.

Evidence:
- 1 — the `?tab=resources` deep link opens the "resources" tab (selected). Note: while the dashboard is locked, `/api/system/resources` returns 401 and the tab stays on "loading resources…" with no error state (pre-existing, not this phase's scope). After `swarmery open`, the data renders.
- 2 — four `role="meter"` elements with `aria-valuenow/min/max`, each with a "swarmery · other · free" line. **Fixed in this run.** Root cause: `resourcesLoaded` passes `swarmery.totals.cpuPct` — a ps-style per-core sum (confirmed from the Go side: `internal/hoststat/sampler.go`'s `sumCPUPct`/`g.TotalCPUPct`, which is never divided by `NumCPU`, unlike `host.cpuBusyPct = sumCPUPct(procs) / NumCPU`) — into `cpuMeter`, which compared it directly against `host.cpuBusyPct` (a whole-machine share, 0–100). On a multi-core, multi-process host this let the swarmery share swallow the entire busy total, driving "other" to 0% regardless of what else was running. Fix: `web/src/pages/health/resourcesModel.ts` `cpuMeter` now divides `swarmeryCpuPct` by `host.numCpu` (guarded against 0) before clamping to `busy`; updated the file-header comment that wrongly claimed `swarmery.*.cpuPct`/`OtherGroup.cpuPct` were already machine-share scaled; updated the 3 existing `resourcesModel.test.ts` cpuMeter cases to pass per-core-sum inputs (consistent with how the table already renders this field) and added 2 new cases (normalizing a 374%-on-10-cores sum, and a numCpu=0 guard). `ResourcesTab.test.tsx`'s CPU-meter assertion (`valuePct`/`aria-valuenow`) was unaffected since it only reads `host.cpuBusyPct`, not the swarmery split.
- 3 — table: `daemon`, 2 live sessions (by uuid), `db + wal + worktrees` (one combined row, 3.4 → 10.2 GB during the check), `total`.
- 4 — "Top processes outside Swarmery": 5 rows grouped by name (Google ×44, git ×2, replayd, WebKit.WebContent ×10, WindowServer). There was no `mdworker` on the live machine, so the Spotlight hint is covered by `ResourcesTab.test.tsx` ("shows the Spotlight hint only when mdworker is present" / "hides …").
- 5 — `performance` resource timings: `/api/system/resources` at t = 0, 10, 20, 30, 40 s. The "Last hour" section draws four sparklines (load1, RAM available, Swarmery CPU, Swarmery RSS).
- 6 — `npm run i18n:check`: uk 0 missing in all 4 catalogs; the tab renders in Ukrainian (see `evidence/phase-8-resources-tab-uk.png`, from the prior run). `npm run build` passes (verified again this run). This run's `vitest run`: 2322/2323 passing (1 pre-existing unrelated failure, see Unverified below). `resourcesModel.test.ts` + `ResourcesTab.test.tsx` alone: 26/26. `biome lint src`: clean (only pre-existing config-migration warnings, unrelated to this change).
- 7 — `evidence/phase-8-resources-tab-en.png`, `evidence/phase-8-resources-tab-uk.png` (top of the tab; the panel scrolls inside itself, so the full-page screenshot does not show the lower sections) — from the prior run; this run had no live daemon access inside the sandbox to retake them, and the CPU-meter fix does not change the tab's visual layout.

Where reality diverged: the prior run's analysis was correct but its fix lived in an unmerged sidecar branch this run's sandbox could not reach. Rather than wait on that branch, this run re-implemented the same `numCpu`-normalization fix directly in this phase's worktree (same root cause, same approach) so criterion 2 ships with this phase's own commit.

Found along the way (not in this phase's scope, carried over from the prior run):
- The live daemon was using 102–264% CPU, and that was the daemon process alone (Phase 1's topic).
- The disk was 98.7% full (11–12 GB free).
- On narrow columns the meter label runs into the value ("CPUload1 9.08 …"): there is no gap between them.
- A locked dashboard shows the tab as endless loading instead of an error.

Unverified: the one `vitest run` failure (`src/pages/Sessions.test.tsx`, "renders the needs-you/working/done/earlier sections") is pre-existing and unrelated to the Resources tab — reproduced identically, alone, with `npx vitest run src/pages/Sessions.test.tsx` on the untouched start-point commit `1859cebd` (this phase's changes set aside via a scoped `git stash`), so it is not a regression from this phase.
