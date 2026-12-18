# Phase 3 — Account circuit breaker with pre-flight probe

Status: Done
**Repo:** /Volumes/Work/swarmery · **Branch:** the run branch the daemon mints off `main` after phase 1 is merged (manual run: `feat/inbox-triage-3-account-breaker`) · **Depends on:** 1 · **Estimate:** 2 days
**Covers:** SC-8, SC-9, SC-10

## Goal

Stop spending runs on an account that cannot run. One auth or quota failure
opens a per-account breaker that every engine's admission respects; a
single-flight probe before the first run after a quiet period catches the
failure before a volley starts; the operator sees an alert and can resume.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/store/migrations/NNNN_account_breaker.sql` (next free number — `main` tops out at `0089`) and `internal/store/account_breaker.go` + test.
- Create `tools/swarmery/internal/runcore/breaker.go` + `breaker_test.go`.
- Modify `internal/claudeprobe/probe.go` — `ProbeRun` (the ping stage).
- Modify `internal/runtruth/runtruth.go` — a negative verdict opens the breaker.
- Modify `internal/ingest/limits.go` — fresh auth/quota API-error records open it.
- Modify `internal/phaserun/runner.go`, `internal/planrun/runner.go` — `AccountVerdict` hook, stdout tail; `cmd/swarmery/main.go` wiring (beside lines 1972 and 2012).
- Modify `internal/dispatch/service.go:760`, `internal/phaserun/service.go:554`, `internal/planrun/service.go:368` — the gate.
- Modify `internal/api/runconflict.go`, `phaserun.go`, `planrun.go`, `accounts.go`, `routes.go`; create `internal/api/alerts.go`.
- Modify `web/src/pages/inbox/{inboxModel.ts,useInboxItems.ts,InboxDetail.tsx}`, `web/src/api.ts` (+ types).

## Implementation Details

**State.** Table `account_breaker` (no foreign keys, as 0083 explains):
`account TEXT PRIMARY KEY`, `state TEXT CHECK(state IN ('open','closed'))`,
`kind TEXT` (`auth`|`quota`), `reason TEXT` (fixed vocabulary — a
`claudeprobe.Reason*` constant, never CLI output), `opened_at`, `resets_at`
(nullable), `source` (`run`|`probe`|`transcript`), `closed_at`, `closed_by`
(`reset`|`probe`|`login`|`operator`). The pre-flight TTL reads the existing
`account_runnable.checked_at` (migration 0054); a probe writes it with
`source='preflight'`.

**Gate** (`runcore/breaker.go`), called right after `CheckQuotaWith` at the
three admission sites, before any slot or worktree is taken:

```go
var ErrAccountBreaker = errors.New("account breaker open")
type AccountBreakerError struct{ Account, Kind, Reason, OpenedAt, ResetsAt string }
type AccountCheckFunc func(ctx context.Context, db *sql.DB, res claudeacct.Resolution, now time.Time) error
func CheckAccount(ctx context.Context, db *sql.DB, res claudeacct.Resolution, now time.Time) error
```

1. Open breaker: `quota` with `resets_at` in the past → close (`reset`) and
   continue; anything else → `*AccountBreakerError`.
2. Pre-flight: verdict older than `SWARMERY_PREFLIGHT_TTL` (default `15m`,
   `0` disables) → probe through a per-account single-flight (mutex + in-flight
   map; no new module dependency). Waiters share the one result.
3. Probe = `claudeprobe.Probe` (`auth status`); if ready, `claudeprobe.ProbeRun`
   — a minimal `claude -p` ping ("Reply with exactly: OK", cheapest model,
   spawned through `internal/systemspawn` like other utility runs) whose output
   is matched with `FailureKind` regardless of exit code: the expected output is
   fixed, so prose cannot fake a marker. `SWARMERY_PREFLIGHT_PING=off` skips
   stage 2.
4. Negative result → open the breaker and return the error. Unknown (timeout,
   no binary) → fail open, log once per account per TTL.

Account key: `runcore.QuotaAccountKey(res)`. A quota trip takes `resets_at`
from the freshest `account_quota` window when one exists, else now + 1 h.

**Trips.** (a) `runtruth.Recorder.Record`: `no-login` → open `auth`; `limited` →
open `quota`. On a NON-ZERO exit its callers also pass
`claudeprobe.FailureKindOfTail` of the output tail, so an org-disabled run opens
`auth`; a zero exit never trips from output (the rule `ClassifyExit` already
keeps). Only `auth` and `quota` trip — `api-error` never does. (b) `ingest`: an
`isApiErrorMessage` record whose text is `auth` or `quota` and whose timestamp
is within 10 minutes of now opens the breaker — the recency bound keeps a
backfill or re-tail from tripping it. (c) `phaserun` and `planrun` runners gain
the same `AccountVerdict` field dispatch and verify have and set
`StdoutTailBytes` (4 KiB) so there is output to classify.

**Surfacing.** Open → `findings.Upsert(db, "account:<key>", "account_breaker_open", "error", <fixed sentence>)`;
close → `findings.Resolve`. `GET /api/alerts` lists unresolved findings whose
rule is in an exported `AlertRules` slice. `POST /api/accounts/{account}/breaker/resume`
(`requireLocalOrigin`) probes both stages: ready → close (`probe`), else 409
with the reason. The existing probe and login-complete handlers close an `auth`
breaker on success. Refusals: phase/plan run → HTTP 409
`{"error":"account-breaker","account","kind","reason","resetsAt"}`; dispatch
leaves the card in Todo with a `dispatch_error` prefix and one run event per
opening, mirroring `recordQuotaWait`. Inbox: a seventh source, kind `alert`,
with a "Probe & resume" button.

## Copy-paste Agent Prompt

```
You are executing phase 3 of the plan "inbox-triage-fixes" in the swarmery repo
(control plane: tools/swarmery, Go + React). Phase 1 must be on your base:
`grep -n "func FailureKind" tools/swarmery/internal/claudeprobe/classify.go`
must hit; if not, stop and report a stale base.

Read first: internal/runcore/quota.go (the gate this mirrors) and spawner.go;
internal/runtruth/runtruth.go; internal/claudeprobe/probe.go and classify.go;
internal/ingest/limits.go; internal/store/account_runnable.go and
account_quota.go; internal/findings/findings.go; internal/dispatch/runner.go
(AccountVerdict, reportVerdict) and service.go:733-770;
internal/phaserun/service.go:477-560 and runner.go; internal/planrun/service.go:350-380;
internal/api/runconflict.go (writeLowQuota), phaserun.go:120-200, accounts.go;
docs/claude-cli-credential-behaviour.md; web/src/pages/inbox/*.

Safety: ~/.swarmery/swarmery.db is READ-ONLY. Do not run the daemon from your
root against it. Do not probe real accounts in tests — use the resolveBin seam
and a stub binary.

Tasks
1. Migration (next free number; check `ls internal/store/migrations | tail -3`)
   + store helpers (open, close, get, list) with tests.
2. runcore/breaker.go per this doc, with seams for the probe and the clock.
3. claudeprobe.ProbeRun + tests with a stub `claude` that prints each auth and
   quota shape from FailureKind's table, and one that prints "OK".
4. Trips: runtruth, ingest (recency bound), AccountVerdict in phaserun and
   planrun runners, wiring in cmd/swarmery/main.go.
5. Gate at the three admission sites; API refusal mapping; dispatch card text.
6. Alerts: findings rule, GET /api/alerts, resume endpoint, close-on-probe and
   close-on-login.
7. Web: Inbox `alert` kind with "Probe & resume"; keep `npm run build` green.
8. Tests: TestBreakerBlocksSameAccount, TestBreakerAdmitsOtherAccount,
   TestPreflightSingleFlight (5 goroutines, 1 probe call, 0 admitted on a
   negative result), TestPreflightUnknownFailsOpen, TestQuotaBreakerAutoCloses,
   TestAuthBreakerNeedsReadyProbe, TestStaleTranscriptDoesNotTrip,
   TestPhaseRunRefusedOnOpenBreaker, TestPlanRunRefusedOnOpenBreaker,
   TestDispatchLeavesCardInTodo, TestAlertsListsOpenBreaker, TestResumeEndpoint.

Verify (from <root>/tools/swarmery)
  go vet ./...
  go test ./internal/runcore/... ./internal/runtruth/... ./internal/claudeprobe/... ./internal/ingest/... ./internal/store/... ./internal/dispatch/... ./internal/phaserun/... ./internal/api/...
  go test ./internal/planrun -run 'TestPlanRunRefusedOnOpenBreaker'
  make build
planrun's TestHealStale hangs on this machine (pre-existing): run the named
planrun test only and report the hang, do not fix it.

TICK CONTRACT — the platform renders this doc live. At phase start flip
`Status:` to `In progress`. Before your first code edit add a `kind: posterior`
yaml block beside the prior in `## Forecast`. The moment a task's verification
passes, edit THIS phase doc by the path your execution contract gave you (never
an absolute path outside your root) and flip each criterion it satisfies
`- [ ]` → `- [x]`, one edit per task, never batched, never for an unmet
criterion. When the last box is ticked fill `## Completion Report` (≤ 50 lines):
what shipped, commits, verification output, deviations, then **Blocked calls**,
**Delegation cost**, **What would have made this cheaper** (one sentence) — each
written out even when "none".

Report back: commits, the migration number you took, test output, and what
`claude auth status` can and cannot see per the credential-behaviour doc. Do not
push, open a PR or merge unless your run contract says so.
```

## Dependencies

Phase 1 merged into the base (`FailureKind`). Phases 4 and 5 wait for this one.

## Acceptance Criteria

- [x] **3.1** `go test ./internal/runcore -run 'TestBreakerBlocksSameAccount|TestBreakerAdmitsOtherAccount'` passes.
- [x] **3.2** `go test ./internal/runcore -run 'TestPreflightSingleFlight|TestPreflightUnknownFailsOpen'` passes: five concurrent admissions make exactly one probe call and a negative result admits none.
- [x] **3.3** `go test ./internal/runcore -run 'TestQuotaBreakerAutoCloses|TestAuthBreakerNeedsReadyProbe'` passes.
- [x] **3.4** `go test ./internal/claudeprobe -run TestProbeRun` passes for every auth and quota shape and for the healthy `OK` stub.
- [x] **3.5** `go test ./internal/phaserun -run TestPhaseRunRefusedOnOpenBreaker`, `go test ./internal/planrun -run TestPlanRunRefusedOnOpenBreaker` and `go test ./internal/dispatch -run TestDispatchLeavesCardInTodo` pass.
- [x] **3.6** `go test ./internal/ingest -run TestStaleTranscriptDoesNotTrip` passes.
- [x] **3.7** `go test ./internal/api -run 'TestAlertsListsOpenBreaker|TestResumeEndpoint'` passes and `cd web && npm run build` succeeds with the Inbox `alert` kind.
- [x] **3.8** `go vet ./...` and `make build` succeed; the gated coverage stays ≥ 70%.

## Notes

- Verify runs have no quota gate today (`grep CheckQuotaWith` finds three sites). Leave verify ungated; it still reports verdicts and so still trips the breaker.
- The ping creates a session transcript. It must land outside any consumer project's attribution (use the same cwd convention as the other `systemspawn` callers); phase 2's one-shot rule labels it.
- The org-disabled state cannot be reproduced on demand; criterion 3.4's stub is the only available evidence. Say so in the report.

## Forecast

```yaml
kind: prior
written_at: 2026-09-30T12:45:00Z
areas: [tools/swarmery/internal/runcore, tools/swarmery/internal/store, tools/swarmery/internal/claudeprobe, tools/swarmery/internal/runtruth, tools/swarmery/internal/ingest, tools/swarmery/internal/phaserun, tools/swarmery/internal/planrun, tools/swarmery/internal/dispatch, tools/swarmery/internal/api, tools/swarmery/web/src/pages/inbox]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["migration slot collision with an open PR", "the ping's exit code and output channel are unmeasured", "a false trip would pause a healthy account", "single-flight under a slow probe delays admission up to the probe timeout"]
confidence: 0.5
```

```yaml
kind: posterior
written_at: 2026-09-30T14:10:00Z
areas: [tools/swarmery/internal/runcore, tools/swarmery/internal/store, tools/swarmery/internal/claudeprobe, tools/swarmery/internal/runtruth, tools/swarmery/internal/ingest, tools/swarmery/internal/findings, tools/swarmery/internal/phaserun, tools/swarmery/internal/planrun, tools/swarmery/internal/dispatch, tools/swarmery/internal/verify, tools/swarmery/internal/api, tools/swarmery/cmd/swarmery, tools/swarmery/web/src/pages/inbox, tools/swarmery/web/src/api]
files: 38
size_band: L
duration_band: "2-4h"
outcome: done
risks: ["claudeprobe cannot import systemspawn (ingest -> claudeprobe cycle), so ProbeRun takes the attach step as a parameter", "a default-on pre-flight would spawn the real CLI from every existing engine test, so the probe must be wired explicitly by cmd/swarmery", "ingest writes inside its tail transaction, so findings.Upsert/Resolve must accept a *sql.Tx as well as a *sql.DB", "the ping argv must stay outside the spawn-site censuses (no --setting-sources/--output-format) or those pinned tests need editing", "web unit suites are dev-only (vitest is not installed), so the Inbox alert kind is proven by tsc + vite build only"]
confidence: 0.6
```

## Completion Report

**Shipped** (headless plan run, 2026-09-30; commits `8837a9b7` + review fix `f89bb13a` on `swarm/plan-566`, not pushed). 43 files, +4576/−58, then 13 files in the fix round.
- **State:** `account_breaker` table — migration **`0090_account_breaker.sql`** — with `store` open/close/get/list helpers.
- **Gate:** `runcore.CheckAccount` (seam `AccountCheckFunc`) right after `CheckQuotaWith` at `dispatch/service.go`, `phaserun/service.go`, `planrun/service.go`, before any slot or worktree. Quota breakers auto-close after `resets_at`; auth closes only on a ready probe or login; only `auth`/`quota` trip; every gate DB error fails open.
- **Pre-flight:** verdict older than `SWARMERY_PREFLIGHT_TTL` (15m; `0` off) → one single-flight probe per account: `auth status`, then `claudeprobe.ProbeRun` (a `claude -p` ping matched with `FailureKind`; `SWARMERY_PREFLIGHT_PING=off` skips it). Unknown → fail open. Installed by `cmd/swarmery` via `runcore.SetPreflightProbe`.
- **Trips:** `runtruth` verdicts (incl. `FailureKindOfTail` on a non-zero exit via `claudeprobe.ClassifyRun`), fresh (≤ 10 min) auth/quota API-error records in `ingest`, and the phase-run / plan-run runners now report an account verdict with a 4 KiB stdout tail.
- **Surfacing:** finding `account_breaker_open`; `GET /api/alerts` (`AlertRules`); `POST /api/accounts/{account}/breaker/resume` (local origin only); 409 `account-breaker` for phase/plan runs; dispatch leaves the card in Todo; Inbox kind `alert` with "Probe & resume".

**Verification** (controller, on the plan tree):
```
go vet ./...                                         → clean
runcore  TestBreakerBlocksSameAccount|AdmitsOtherAccount|TestPreflightSingleFlight|UnknownFailsOpen|TestQuotaBreakerAutoCloses|TestAuthBreakerNeedsReadyProbe → PASS
claudeprobe TestProbeRun (+7 variants)               → PASS
phaserun/planrun/dispatch/ingest refusal + stale-transcript tests → PASS
api TestAlertsListsOpenBreaker|TestResumeEndpoint    → PASS;  web: tsc --noEmit + vite build → ✓
go test -skip TestHealStale -coverprofile ./...      → 92 packages ok, 0 FAIL; gated coverage 83.6% (CI formula)
after the fix: runcore, claudeprobe, store, systemspawn, ingest, runtruth suites ok; api/dispatch/phaserun/planrun breaker tests ok
```
`make build` was run as `copy-docs` + web build + `build-go` (its `npm ci` is forbidden in this run).

**Review.** Round 1: @code-reviewer SPEC PASS / QUALITY FAIL, @security-auditor PASS_WITH_NOTES — the pre-flight probed `~/.claude` for an unbound project instead of the daemon's inherited `CLAUDE_CONFIG_DIR`, and the ping's env differed from a run's. Fixed in `f89bb13a`: both probe stages and resume run under `claudeacct.SpawnEnvResolved`; plus deferred single-flight cleanup (a panicking probe fails open), `QuotaResetHint` by tripped scope, a deterministic single-flight test. Round 2: SPEC PASS / QUALITY PASS.

**Deviations.** `ProbeRun` takes its env and cwd as parameters (import cycle `claudeprobe` ↔ `systemspawn`) and no longer splices `--settings`. The run verdict is folded into the existing `Result` (`ClassifyRun`), so an org-disabled run also stores `account_runnable = no-login`. Touched outside the doc's list: `findings` (Upsert/Resolve take an interface), `dispatch/runner.go`, `verify/runner.go`, `systemspawn` (`Dir()`), and the newest-migration assertion in `migrate_account_quota_test.go`.

**Not evidenced / open.**
- The org-disabled, limited and expired states are evidenced **only by the stub binary**; the real CLI's exit code, stream and wording for the ping were never observed. `claude auth status` sees a missing/expired login, not a quota or an org-disabled subscription.
- Follow-ups from review, not fixed: unbound and explicitly-`default` projects share the key `default` (inherited from the quota gate's keying); resume has no cooldown; a forged fresh transcript line can open a breaker (local write access needed); the plain probe endpoint closes an auth breaker on `auth status` alone; no `CHECK` on `kind`/`source`/`closed_by`; the ping has no `--setting-sources`; no guide documents the breaker or its two env knobs.
- Web unit tests (`Inbox.test.tsx`, `inboxModel.test.ts`, `Today.test.tsx`) were edited but not run: vitest is not in the lent `node_modules`.
- DEFERRED: seeing the Inbox alert in a browser; the pre-flight end to end in a running daemon.

**Where reality diverged.** Size and areas matched the prior (L, >4h band compressed to ~53 min + a 20 min fix); unforecast: the probe-environment parity defect and the import cycle that reshaped `ProbeRun`.

**Blocked calls:** executor — one `git -C …` and one python edit script refused by the isolation guard, both redone another way. Controller — none.

**Delegation cost:** @implementation-agent 52 min 40 s (590k tokens, 300 tool calls) + fix round 19 min 35 s (72 tool calls); @code-reviewer 4 min 28 s (194k) + re-review 2 min 44 s (151k); @security-auditor 3 min 0 s (162k). Dollar cost not reported by the platform.

**What would have made this cheaper:** Stating in the phase doc that a probe must run under the exact environment of the run it vouches for would have saved the fix round and both re-reads.
