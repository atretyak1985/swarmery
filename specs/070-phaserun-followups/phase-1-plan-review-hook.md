# Phase 1 — Рев'ю плану після ручного та landpoll-тику
Status: Done
**Covers:** SC-1, SC-2, SC-5, SC-6
**Verify:** normal
**Review:** on

Repo: `/Volumes/Work/swarmery` (module `tools/swarmery`) · Branch: `feat/phaserun-followups-1` (від `main`) · Depends on: — · Estimate: 90m-4h

## Goal

Рев'ю всієї гілки плану стартує і тоді, коли останню фазу закриває ручний тик у Criteria-табі або `[LAND]`-тик landpoll, а не лише `stamp` headless-рану. Той самий single-flight, той самий ключ набору гілок.

## Files to Create / Files to Modify

- `internal/phaserun/plan_review.go`: `func (s *Service) MaybePlanReview(phaseID int64, docPath string)` (експортована обгортка над `maybePlanReview`).
- `internal/api/epics.go` `patchPlanDoc`: після успішного запису тиків — якщо в документі не лишилось відкритих критеріїв (`wsingest.CountCheckboxes`/`UntickedCheckboxes`), викликати `h.PlanReview.MaybePlanReview(phaseID, docPath)`; `Handler` отримує поле `PlanReview PlanReviewHook` (інтерфейс з одним методом) і `server.go` його інжектить з `phaserun.Service`.
- `internal/repoprovider/landpoll/landpoll.go` `tickLand`: після тику, що закрив останній критерій, той самий виклик через інтерфейс, переданий у `Poller`.
- Тести: `internal/api/epics_planreview_test.go` (фейковий хук записує виклик; тик, що НЕ закриває останній критерій, не викликає), `internal/repoprovider/landpoll/landpoll_test.go` (нова таблична справа).

## Implementation Details

1. Інтерфейс `PlanReviewHook { MaybePlanReview(phaseID int64, docPath string) }` живе в `internal/api` і в `landpoll` окремо (без спільного пакета), `phaserun.Service` задовольняє обидва.
2. «Останній відкритий критерій» = після запису `UntickedCheckboxes(doc)` порожній; `[LAND]`/`[MANUAL]` рахуються як закриті лише коли тикнуті.
3. Нічого не змінювати у `planBranchReview`, `claimPlanReview`, `planComplete`.
4. Не викликати хук, коли `Review == nil` — `maybePlanReview` уже це робить.

## Copy-paste Agent Prompt

```
Repo /Volumes/Work/swarmery, module tools/swarmery. Create branch feat/phaserun-followups-1 from origin/main (git fetch first). Read first: internal/phaserun/plan_review.go (maybePlanReview, planComplete, claimPlanReview), internal/api/epics.go patchPlanDoc (~line 1272) and how Handler is built in internal/api/server.go, internal/repoprovider/landpoll/landpoll.go tickLand (~line 339) and its test, internal/wsingest/epics.go CountCheckboxes/UntickedCheckboxes. Then this phase doc's Implementation Details.
Tasks: (1) export MaybePlanReview on phaserun.Service; (2) PlanReviewHook interface + field on api.Handler, wired in server.go; call it from patchPlanDoc when the write leaves no open criterion; (3) same for landpoll.tickLand via a hook field on Poller; (4) tests for both paths incl. the negative case; (5) go vet + go test for phaserun, api, landpoll, then make test.
Verify (file-backed, from tools/swarmery): go test ./internal/... -count=1 (the packages you touched, then all); make test; bash /Volumes/Work/swarmery/scripts/scan-flavor.sh.
TICK CONTRACT: the platform renders this doc's status and checkboxes live. At phase start flip Status: to In progress. The moment a task's verification passes, edit THIS phase doc at the path the execution contract gave you and flip every Acceptance Criteria checkbox that task satisfies, immediately, never batched. Before your first edit add a kind: posterior forecast block under ## Forecast. When the LAST checkbox is ticked fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).
Report back: files touched, test names, verification output.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `go test ./internal/api/ -run PlanReview -count=1` зелений: тик, що закриває останній критерій, викликає хук один раз; тик, що не закриває, — нуль викликів (SC-1).
- [x] `go test ./internal/repoprovider/landpoll/ -count=1` зелений з новою справою про `[LAND]`-тик (SC-2).
- [x] `make test` зелений; `grep -n 'MaybePlanReview' internal/api/epics.go internal/repoprovider/landpoll/landpoll.go` → по одному виклику (SC-5).

## Notes

- Executor ticks only the lent copy of this doc inside its root; the controller carries the ticks over.

## Forecast

```yaml
kind: prior
written_at: 2026-10-10T09:30:00Z
areas: ["internal/phaserun", "internal/api", "internal/repoprovider/landpoll"]
files: ["internal/phaserun/plan_review.go", "internal/api/epics.go", "internal/api/server.go", "internal/repoprovider/landpoll/landpoll.go"]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["patchPlanDoc has no phase id handy \u2014 derive from the doc path", "landpoll test fixture needs a hook stub"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-10T14:05:00Z
areas: ["internal/phaserun", "internal/api", "internal/repoprovider/landpoll", "cmd/swarmery"]
files: ["internal/phaserun/plan_review.go", "internal/api/epics.go", "internal/api/handlers.go", "internal/api/server.go", "internal/api/phase_landing_refresh.go", "internal/repoprovider/landpoll/landpoll.go", "cmd/swarmery/landpoll.go", "cmd/swarmery/main.go", "internal/api/epics_planreview_test.go", "internal/repoprovider/landpoll/landpoll_land_test.go"]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["patchPlanDoc resolves the doc through EvalSymlinks while epic_phases.doc_path is stored unresolved (macOS /var -> /private/var) — phase lookup must match both", "a nil *phaserun.Service stored in the interface field would be a non-nil interface and panic — inject only when attached", "the landing refresh endpoint builds its own Poller (api/phase_landing_refresh.go) and must carry the hook too, or a refresh-observed merge skips the review", "make test is load-flaky on four named tests (known) — re-run those alone if they fail"]
confidence: 0.75
```

## Completion Report

**Shipped.** The plan branch review now also starts when a Criteria-tab tick (`PATCH …/docs {line, done}`) or landpoll's `[LAND]` tick on merge closes a phase doc's last open criterion. Both go through `phaserun.Service.MaybePlanReview` (new exported wrapper over `maybePlanReview`), so they share the stamp's single-flight and branch-set key. `planBranchReview`, `claimPlanReview` and `planComplete` are untouched.

**Commit:** `08c4d325` feat(swarmery): start the plan branch review on a hand tick or a landpoll [LAND] tick (10 files, +368/−12)
- `internal/phaserun/plan_review.go`: `MaybePlanReview`.
- `internal/api/handlers.go`: `Handler.PlanReview` + `PlanReviewHook` interface. `server.go` injects `phaserunSvc` (nil-guarded, so the interface never holds a nil pointer).
- `internal/api/epics.go`: `patchPlanDoc` → `planReviewOnTick` → `phaseOfDoc`. The phase row is matched on `doc_path` directly, or through `EvalSymlinks`, because `resolvePlanDoc` resolves the plan dir while wsingest stores it unresolved. The hook gets the stored `doc_path`, the same path stamp passes.
- `internal/repoprovider/landpoll/landpoll.go`: its own `PlanReviewHook` twin, `Poller.PlanReview`, and `tickLand` → `planReviewIfClosed` (only when the tick ticked ≥1 line). Wired in `cmd/swarmery/landpoll.go` and `main.go` (daemon poller) and in `internal/api/phase_landing_refresh.go` (refresh-endpoint poller).
- Tests: `internal/api/epics_planreview_test.go` adds `TestPatchPlanDocPlanReviewOnClosingTick` (close → 1 call; re-tick → 0; untick → 0; re-close → 1) and `TestPatchPlanDocPlanReviewNotTriggered` (open [LAND], open [MANUAL], README, untick, class mark). `landpoll_land_test.go` adds `TestRunOnceMergedLandTickStartsPlanReview` (5 table cases, including a RefreshOne re-read that never triggers again).

**Verification** (from `tools/swarmery`):
- `go test ./internal/api/ -run PlanReview -count=1` → `ok …/internal/api 1.270s`
- `go test ./internal/repoprovider/landpoll/ -count=1` → `ok …/repoprovider/landpoll 5.828s`
- Mutation checks:
  - Dropping the EvalSymlinks match fails the api test (0 calls on macOS `/var`→`/private/var`).
  - Dropping the landpoll call fails the "closes the last criterion" case.
- `make test` → `go vet` clean. 105 packages `ok`, including api, phaserun, landpoll and cmd/swarmery. **1 FAIL**: `internal/dispatch` `TestRunPlaybook_ResolvesTheProjectsAccountAndEstate` (`Resolution account = "work" (pin(parent))`).
  - It passes alone and in the `-run TestRunPlaybook` subset, and fails in a full-package run.
  - `go list -deps -test ./internal/dispatch` contains none of the touched packages, so its test binary is identical before and after this commit. It is an order-dependent test in a package this phase doesn't touch. Ticked under the "re-run alone" convention for local flakes.
- `grep -n MaybePlanReview internal/api/epics.go internal/repoprovider/landpoll/landpoll.go` → `epics.go:1366` call; `landpoll.go:90` is the interface method declaration (not a call), `landpoll.go:383` is the call. One call per file.
- `bash scripts/scan-flavor.sh` → `✓ clean`.

**Deviations:**
- Committed on the worktree branch (`swarm/phase-36856`, per the execution contract), not `feat/phaserun-followups-1`.
- The landpoll case lives in `landpoll_land_test.go`, beside the existing [LAND]-tick tests, not in `landpoll_test.go`.
- The "no open criterion" check is `phasediag.CriteriaMet(wsingest.CountCheckboxes(doc))`, the predicate `planComplete` uses. It is slightly stricter than `UntickedCheckboxes`, which drops empty-label boxes. It is gated on the request having flipped an open line.
- `newLandPoller` (cmd) gained a `review` parameter.
- `make test` and the phaserun runs used `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY -u CLAUDE_EFFORT`. The daemon's env leaks into headless runs: with it set, the four phaserun `TestStart_*Model*/*Effort*` tests fail (haiku/low picked by complexity routing).

**Blocked calls:** none. **Delegation cost:** none (no subagents).

**Found:**
- The phaserun model/effort tests aren't hermetic against `SWARMERY_ROUTE_*`; `t.Setenv(…, "")` would fix them.
- The dispatch test above is order-dependent.
- gofmt drift already exists in `internal/api/handlers.go` (a `sessionDTO` block) and 17 other files.
- A hand tick on a phase whose own run is still `running` can start a plan review (`planComplete` checks running only for siblings). The run's own stamp re-reviews under a new key, so the cost is one extra review, not wrong data. Left as is, per Implementation Details #3.

**What would have made this cheaper:** a phase doc noting that the refresh endpoint builds a second `Poller`, and that the phase-run env leaks the daemon's routing knobs into `go test`.

**Where reality diverged:** size and duration as forecast (M, inside 90m-4h). The two extra wiring sites (the refresh poller, cmd's `newLandPoller`) and the symlink-aware phase lookup were the posterior's risks, not surprises. The `make test` red came from env leakage and an order-dependent dispatch test, neither of them predicted.
