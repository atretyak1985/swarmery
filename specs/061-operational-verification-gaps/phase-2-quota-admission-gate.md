# Phase 2 — Quota admission gate
Status: Done
**Covers:** SC-3, SC-4

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/quota-admission-gate` (worktree off `origin/main`) · **Depends on:** — · **Estimate:** 2–3 h

## Goal

A headless run (board dispatch, plan run, phase run, and routines through them) must not start
when its account's *fresh* quota headroom is below a floor. Unknown headroom never blocks.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/runcore/quota.go` and `quota_test.go`.
- Modify `tools/swarmery/internal/quota/headroom.go`: add `MaxAge(intervalValue string) (time.Duration, bool)`, moved from `acctops`.
- Modify `tools/swarmery/internal/acctops/switch.go:49`: `HeadroomMaxAge` delegates to `quota.MaxAge`, with no behaviour change.
- Modify `tools/swarmery/internal/dispatch/service.go` (admission path around `markActive`, line ~156).
- Modify `tools/swarmery/internal/planrun/service.go` (`Start`, before `TryAcquire`, line ~368).
- Modify `tools/swarmery/internal/phaserun/service.go` (`Start`, before `TryAcquire`, line ~551).
- Modify `tools/swarmery/internal/api/runconflict.go` (and `planrun.go` / `phaserun.go` if they map errors) so that `ErrLowQuota` gives 429.
- Tests next to each touched engine.

## Implementation Details

1. **`quota.MaxAge`**: move the body of `acctops.HeadroomMaxAge` (`3 × ParseInterval(v)`, or `3 × DefaultInterval` with `polling=false` when off) into `internal/quota/headroom.go`. `acctops.HeadroomMaxAge` becomes a one-line call. The existing acctops tests must stay green unchanged.
2. **`runcore/quota.go`**:
   ```go
   var ErrLowQuota = errors.New("account quota below floor")
   type LowQuotaError struct{ Account, Window, Label, ResetsAt string; PercentLeft, Floor float64 }
   func (e *LowQuotaError) Error() string // "account <a>: <label> at <p>% left (floor <f>%), resets <r>"
   func (e *LowQuotaError) Is(t error) bool { return t == ErrLowQuota }
   func QuotaFloorFromEnv() float64        // SWARMERY_QUOTA_FLOOR; default 10; invalid → default + one log line; 0 disables
   func CheckQuota(db *sql.DB, res claudeacct.Resolution, now time.Time) error
   ```
   `CheckQuota`:
   - floor ≤ 0 → nil.
   - Account key = `res.Account`. When it is `""` or the default profile, use the key the poller writes for the default account. Confirm it by reading where `quota.Poller.Accounts` is built in `cmd/swarmery/main.go` (grep `quota.Poller{`); do not guess.
   - `maxAge, _ := quota.MaxAge(os.Getenv("SWARMERY_QUOTA_INTERVAL"))`. Confirm the env name the poller actually reads (grep `ParseInterval(` in `cmd/swarmery`).
   - `h, ok := quota.Headroom(db, key, now, maxAge)`. `!ok` → nil (fail open: SC-4).
   - `h.PercentLeft < floor` → `&LowQuotaError{…}`. Otherwise nil.
   - Make the check injectable for engine tests: a package var `var checkQuota = CheckQuota`, or a `QuotaCheck func(...) error` field on each Service defaulting to `runcore.CheckQuota`. Prefer the Service field, to match how engines already inject `Slots` and `UUID`.
3. **dispatch**: in the admission loop, resolve the task's `claudeacct.Resolution` (dispatch already resolves once per task; reuse that value) and call the check BEFORE `markActive`. On `ErrLowQuota`, leave the task in Todo exactly as `ErrNoSlot` does, and record at most one run event per task per reset window: `runcore.RecordRunEvent(db, Engine, id, "", "quota_wait", 0, err.Error(), ts)`. The board then shows why the task is waiting. No new board column.
4. **planrun / phaserun `Start`**: after repo resolution and before `TryAcquire`, call the check with `runcore.AccountFor(projectPath)` (or the resolution already in scope). Return the `*LowQuotaError` unwrapped. It is an admission verdict, like `ErrNoSlot`: nothing is stamped.
5. **API**: wherever `runconflict.go` maps `NoSlotError` / `ErrNoSlot`, add `errors.Is(err, runcore.ErrLowQuota)` → HTTP 429 with body `{"error":"low_quota","account":…,"window":…,"percentLeft":…,"floor":…,"resetsAt":…}`.
6. **Tests**:
   - `quota_test.go` is table-driven over an in-memory store with rows written through `store.PutAccountQuota`: fresh 5% below floor 10 refuses; fresh 50% passes; a stale row passes (unknown); no rows passes; floor 0 passes; the tightest window wins.
   - dispatch test: a stub check returning `ErrLowQuota` leaves the task in Todo, spawns nothing and records one `quota_wait` event.
   - planrun and phaserun tests: `Start` returns an error that `errors.Is(err, runcore.ErrLowQuota)` and holds no slot afterwards.
   - API test: 429 plus the JSON fields.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery. Create a worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-quota-gate -b feat/quota-admission-gate origin/main
Work ONLY in that worktree; the main checkout has unrelated uncommitted work.

Read first for conventions:
  tools/swarmery/internal/quota/headroom.go, internal/quota/poller.go
  tools/swarmery/internal/acctops/switch.go (lines 40-60, 225-260)
  tools/swarmery/internal/runcore/slots.go (NoSlotError pattern) and runcore/events.go
  tools/swarmery/internal/claudeacct/resolve.go (Resolution, line ~114)
  tools/swarmery/internal/dispatch/service.go (markActive ~156 and the admission loop that calls it)
  tools/swarmery/internal/planrun/service.go (~330-380), internal/phaserun/service.go (~530-560)
  tools/swarmery/internal/api/runconflict.go
  cmd/swarmery/main.go — grep `quota.Poller{` and `ParseInterval(` to learn the default-account key and the interval env name

Tasks (see phase doc Implementation Details for exact shapes):
 1. Move HeadroomMaxAge's body to quota.MaxAge; acctops delegates (§1).
 2. Create runcore/quota.go with ErrLowQuota, LowQuotaError, QuotaFloorFromEnv, CheckQuota (§2). Fail open on unknown.
 3. Gate dispatch admission before markActive; ErrLowQuota behaves like ErrNoSlot + one quota_wait run event (§3).
 4. Gate planrun.Start and phaserun.Start before TryAcquire (§4).
 5. Map ErrLowQuota to 429 JSON in the API (§5).
 6. Tests for all of the above (§6).

Verify (all must pass):
  go -C /Volumes/Work/swarmery-quota-gate/tools/swarmery vet ./...
  go -C /Volumes/Work/swarmery-quota-gate/tools/swarmery test ./internal/quota/ ./internal/runcore/ ./internal/acctops/ ./internal/dispatch/ ./internal/phaserun/ ./internal/api/ -count=1
  go -C /Volumes/Work/swarmery-quota-gate/tools/swarmery test ./internal/planrun/ -count=1 -skip TestHealStale

Commit on feat/quota-admission-gate: feat(swarmery): refuse headless runs when account quota is below the floor.
Stage explicit paths. Do NOT push, do NOT open a PR.

TICK CONTRACT: at phase start set this doc's `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc (the path the execution contract gave you) and flip
each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]` — one edit per task,
immediately. When the last box is ticked, fill `## Completion Report` (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper; ≤50 lines).

Report back: commit sha, the default-account key and interval env name you confirmed, test output tails.
```

## Dependencies

None. It relies on migration `0089_account_quota.sql` (already live) and the poller running.

## Acceptance Criteria

- [x] `quota.MaxAge` exists and `go -C …/tools/swarmery test ./internal/acctops/ -count=1` passes unchanged.
- [x] `go -C …/tools/swarmery test ./internal/runcore/ -run Quota -count=1` passes all six table cases (below floor, above, stale, none, floor 0, tightest window).
- [x] The dispatch test proves a low-quota task stays in Todo, spawns nothing and records exactly one `quota_wait` event.
- [x] The planrun and phaserun tests prove `Start` returns `ErrLowQuota` and releases or never takes the slot.
- [x] The API test proves a 429 with `low_quota` and `resetsAt`.
- [x] `go vet ./...` is clean, and one commit sits on `feat/quota-admission-gate`, not pushed.

## Notes

The default floor of 10% is the operator's choice from 2026-09-29.
The gate reads the DB only and never calls the usage API inline, so admission stays fast.
Verify runs (`internal/verify`) are intentionally NOT gated: they are short and grade work already paid for.

## Forecast

```yaml
kind: prior
written_at: 2026-09-29T07:00:00Z
areas: [tools/swarmery/internal/runcore, tools/swarmery/internal/quota, tools/swarmery/internal/dispatch, tools/swarmery/internal/planrun, tools/swarmery/internal/phaserun, tools/swarmery/internal/api]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["default-account quota key differs from Resolution.Account", "dispatch admission loop has several exits to mirror", "planrun TestHealStale hang"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-09-29T09:17:41Z
areas: [tools/swarmery/internal/runcore, tools/swarmery/internal/quota, tools/swarmery/internal/acctops, tools/swarmery/internal/dispatch, tools/swarmery/internal/planrun, tools/swarmery/internal/phaserun, tools/swarmery/internal/api]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["dispatch resolves the account in the run goroutine, not at admission", "run_events has no quota dedupe key", "429 body shape diverges from the 409 {error, code} convention", "planrun TestHealStale hang"]
confidence: 0.75
```

## Completion Report

**Shipped.** `runcore.CheckQuota` reads the resolved account's fresh headroom through `quota.LiveHeadroom`, using the tightest window. It refuses a run below `SWARMERY_QUOTA_FLOOR` (default 10, and `0` disables the gate).

It fails open when:
- the reading is unknown or stale;
- the reset time has already passed;
- the floor is set to 0.

The default account key is `"default"` (`ingest.DefaultAccount`). The interval comes from `SWARMERY_QUOTA_INTERVAL`, and `quota.MaxAge` replaces `acctops.HeadroomMaxAge`, which now delegates to it.

On a refusal, each engine behaves as follows:
- **Dispatch** keeps the card in Todo and retries on the next pass. It records one `quota_wait` run event per account, window and reset (per UTC hour when the reset is unknown). It also stamps `dispatch_error = "waiting on quota: …"`, which the board renders as a warn-tone wait and leaves out of "needs me". Admission clears the stamp, and a dependency block may replace it.
- **planrun and phaserun** refuse in `Start`, before taking a slot. The API answers `429 {error,code:"low_quota",message,account,window,percentLeft,floor,resetsAt}`.

**Commit.** `10a15b20` on `feat/quota-admission-gate` (base `a2163494`), not pushed. 18 files, +1140/−57.

**Verification** (re-run by the controller after its own last edit):
- `go vet ./...` produced no output.
- `go test` on quota, runcore, acctops, dispatch, phaserun and api returned all `ok` (api took 80.6 s).
- planrun with `-skip TestHealStale` → `ok`.
- The web build (tsc) succeeded, and `lint` reported "274 files, no fixes".
- The executor ran vitest on `boardModel.test.ts`: 101/101.

**Review.**
- Round 1: QUALITY PASS, SPEC FAIL. A dispatch quota wait was written only to `run_events`, which the board never reads for dispatch, so the card waited silently.
- Fix round: the prefixed `dispatch_error` stamp, dedupe on account and window, a reset that has already passed counting as unknown, and the warn-tone web arm.
- Round 2: SPEC PASS, QUALITY PASS.
- The controller then applied the reviewer's one-line minor fix: `recordDepBlock` may overwrite a quota stamp, so a stale quota message cannot hide a dependency block.

**Deviations.**
- The engines compare against `time.Now()`, not `s.clock()`. phaserun's test clock advances on every read, which broke `TestRouteOffGolden`, and `fetched_at` is wall time anyway.
- Dispatch now resolves the account once, at `admit()`, and passes it to `runPlaybook` (its only caller). The run uses the account the gate checked.
- The 429 body adds `code` and `message`.
- Dispatch fails open on non-quota check errors.
- `quota/poller.go`'s package doc was updated.
- `needsMe` excludes quota waits (the controller's decision), unlike dependency blocks.

**Deferred / found.**
- The engine comment in migration 0077 still lists only phaserun and planrun; `dispatch` is now a third value. It is not edited, because the migration is already applied.
- If `RunEvents` fails to read, dedupe fails open and writes one event per pass during a database fault.
- Live check after `make install`: set `SWARMERY_QUOTA_FLOOR=99`, start a plan run and expect a 429; queue a board card and expect the amber "waiting on quota" signal.

**Where reality diverged.** It took two rounds instead of one. The spec line "the board shows why" had no read path behind it, and the executor found that during the work.

**Blocked calls.**
- The executor's `git -C <wt>` calls were refused by the isolation guard.
- A combined heredoc-and-copy command was refused as too complex.
- A debug test in the executor's own worktree was denied as a shared-resource change; the executor ran the comparison in the quota-gate worktree and deleted the file.

**Delegation cost.**
- `@core:implementation-agent`: 968 s + 331 s + 463 s (two fix rounds), about 239k + 40k + 33k tokens.
- `@core:code-reviewer`: 79 s + 61 s, 85k + 116k tokens.

**What would have made this cheaper.** Had the phase doc named the API that reads dispatch `run_events` (there is none), the board-visibility design would have been settled before the first dispatch.
