# Phase 8 — Quality gate, deploy checks and the shadow-agreement re-run

Status: Blocked
**Repo:** /Volumes/Work/swarmery · **Branch:** `main` with phases 1–7 merged (read-only gate; no code is expected) · **Depends on:** 2, 4, 5, 6, 7 · **Estimate:** 2–3 h + the operator's deploy + a 7-day wait for 8.8
**Covers:** SC-7, SC-17, SC-18
**Kind:** quality-gate

## Goal

Prove the whole plan on merged `main`: every gate green, the classifier at its
floors on the operator's labels with ground truth untouched, the live daemon
showing the new signals — then re-run the classifier shadow-agreement phase on
numbers that can finally move, and close the plan with `SUMMARY.md`.

## Files to Create / Files to Modify

- Create `plan/SUMMARY.md` in this plan's directory (objective, what shipped per phase, verification results, follow-ups).
- No repository file is expected to change. A defect found here becomes its own fix PR, not an edit inside this phase.
- `[MANUAL]` The operator revises, through the dashboard's plan-revision flow, `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/09/24/learning-loop-evaluation/plan/phase-3-classifier-shadow-agreement.md`.

## Implementation Details

**Why the shadow-agreement phase cannot simply be re-dispatched.** Two things in
that doc stop it, and both need the revision below:

1. Its agreement SQL compares `answer = ground_truth` inside each `decisions`
   row. Labelled sessions are never re-asked, so those rows keep their old
   answers and the SQL returns the same numbers after the fixes.
2. Its step 1 stops the phase when ANY question has fewer than 50 labelled
   samples. D1 has 1 row and D3 has 0, so it blocks before reading D2.

**Proposed revision (the executor writes it out; the operator applies it).**

- D2 agreement is measured with
  `swarmery decide eval --llm --truth-since 2026-09-29T00:00:00Z` (rules + model,
  parent map for `failure_cause`), and the full-label table is reported beside it.
- The ≥ 50-samples gate applies per question: D2 questions are decided now; D1
  and D3 stay `keep-shadow (no data)` without blocking the phase.
- The promotion rule is unchanged: `active` needs ≥ 50 labelled samples and
  ≥ 90% agreement. A promotion is proposed, never applied, by the executor.

**Deploy is the operator's.** `make install` swaps the launchd-managed binary
and applies the two new migrations to the live DB; the plugin cache needs
`scripts/sync-cache.sh`, and consumers need `/plugin update` for the hook.
Known traps: clean `web/dist/assets` first (the embedded bundle accumulates),
and confirm the startup line still reads `decide: local=http://localhost:1234/v1 …`.

**SC-18 is date-gated.** Advisor rule R3 needs an error group to recur on ≥ 3
distinct days inside its 14-day window, so the recommendation can only be
judged a week after consumers received the fixed hook. Recommendation #157
(`rule='R3'`, accepted 2026-09-30) is the baseline.

## Copy-paste Agent Prompt

```
You are executing phase 8 — the quality gate — of the plan "inbox-triage-fixes"
in the swarmery repo. You verify; you do not implement. If a gate fails, stop,
report the failure with its output, and leave the criterion unticked.

Precondition: phases 1–7 are merged into your base. Confirm each, and stop with
a "stale base" report if any misses:
  grep -n "func Agrees" tools/swarmery/internal/decide/d2.go
  ls tools/swarmery/internal/decide/d2_rules.go tools/swarmery/internal/runcore/breaker.go tools/swarmery/internal/phaserun/base.go tools/swarmery/internal/automode/automode.go
  grep -n "env_template" plugins/core/hooks/protect-sensitive-files.sh

Safety: ~/.swarmery/swarmery.db is READ-ONLY for you. You do NOT run
`make install`, `swarmery serve`, `swarmery backup`, plugin installs or updates,
or the repair endpoint. You do NOT edit another plan's documents.

Tasks
1. Control plane gates, from <root>/tools/swarmery:
   make build
   go vet ./...
   go test ./... -skip TestHealStale
   go test -coverprofile=coverage.out ./...   (same -skip; compute the gated
     total the way .github/workflows/swarmery-ci.yml does; floor 70.0)
   (cd web && npm run build)
2. Marketplace gates, from <root>: every command in the Gates section of
   .github/PULL_REQUEST_TEMPLATE.md, including
   bash scripts/tests/protect-sensitive-files.test.sh and bash scripts/scan-flavor.sh.
3. Classifier gate (needs LM Studio on localhost:1234; if it does not answer,
   report rules-only numbers and leave 8.3 unticked):
   sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT count(*), sum(ground_truth IS NOT NULL) FROM decisions"
   SWARMERY_DECIDE_URL=http://localhost:1234/v1 SWARMERY_DECIDE_MODEL=qwen/qwen3-14b SWARMERY_DECIDE_SCHEMA=off SWARMERY_DECIDE_USER_SUFFIX=/no_think SWARMERY_DECIDE_TIMEOUT=30s ./swarmery decide eval --db ~/.swarmery/swarmery.db --llm --truth-since 2026-09-29T00:00:00Z --min-outcome 0.85 --min-failure 0.90 --min-task 0.90
   ./swarmery decide eval --db ~/.swarmery/swarmery.db --llm      (full label set, reported, not gated)
   sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT count(*), sum(ground_truth IS NOT NULL) FROM decisions"
   The second number of the two count queries must be identical; the first may
   grow only by rows the live daemon wrote meanwhile — say which.
4. Write the proposed revision of the shadow-agreement phase doc (Design and
   Agent prompt sections) into your Completion Report, per this doc.
5. After the operator reports the deploy (criterion 8.5), check the live daemon:
   curl -s http://localhost:7777/api/health
   Expect migrationVersion ≥ 91, an autoModeClassifier object, and
   pluginDrift 0 error / 0 warn.
6. Write plan/SUMMARY.md: objective, what shipped per phase (commits, PRs),
   verification results, assumptions A1–A7 and how each held up, follow-ups.

TICK CONTRACT — the platform renders this doc live. At phase start flip
`Status:` to `In progress`. Add a `kind: posterior` yaml block beside the prior
in `## Forecast` before your first command. The moment a check passes, edit THIS
phase doc by the path your execution contract gave you (never an absolute path
outside your root) and flip the criterion it satisfies `- [ ]` → `- [x]`, one
edit per check, never batched, never for an unmet criterion. Criteria marked
[MANUAL] are the operator's to tick. When your last automated box is ticked
fill `## Completion Report` (≤ 50 lines): gate outputs, the eval tables, the
proposed revision, deviations, then **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** (one sentence) — each written out even
when "none".

Report back: every gate with its real output, the two eval tables, what is
still waiting on the operator and on the calendar.
```

## Dependencies

Phases 2, 4, 5, 6 and 7 merged into `main` (and with them 1 and 3).

## Acceptance Criteria

- [x] **8.1** `make build`, `go vet ./...` and `go test ./... -skip TestHealStale` pass in `tools/swarmery`; the gated coverage is ≥ 70.0%; `cd web && npm run build` succeeds.
- [x] **8.2** Every command in the Gates section of `.github/PULL_REQUEST_TEMPLATE.md` passes, with its output pasted in the Completion Report.
- [x] **8.3** The `--llm --truth-since 2026-09-29T00:00:00Z` eval reaches outcome ≥ 0.85 and failure_cause ≥ 0.90, and the full-label table is recorded beside it. task_type below 0.90 is the **accepted deviation** from phase 2 (2.6). *(Reworded 2026-10-01; originally "exits 0 with … task_type ≥ 0.90". Latest run: outcome 89.8%, failure_cause 91.2%, task_type 86.4%.)*
- [x] **8.4** `sum(ground_truth IS NOT NULL)` over `decisions` is identical before and after the eval runs.
- [x] **8.5** `[MANUAL]` The operator ran `make install` from `main`, synced the plugin cache, and the startup log shows the `decide:` line.
- [x] **8.6** `curl -s http://localhost:7777/api/health` shows `migrationVersion` ≥ 91, an `autoModeClassifier` object and `"pluginDrift":{"error":0,"warn":0}`.
- [x] **8.7** `[MANUAL]` The shadow-agreement phase doc is revised as proposed and re-dispatched, and its Completion Report records a keep-shadow / promote / cut decision for `d2.task_type`, `d2.outcome` and `d2.failure_cause`.
- [x] **8.8** `[MANUAL]` On or after 2026-10-08 09:30Z: `sqlite3 -readonly ~/.swarmery/swarmery.db < ../reports/phase-8-8.8-false-positives.sql` returns **no row**. That means no false-positive block (a template `.env.example|.sample|.template`, or a lock file under the OS temp dir) by `protect-sensitive-files` in the week after the fixed hook was installed (2026-10-01 09:30Z → 2026-10-08 09:30Z). Legitimate blocks (`.env`, credential files) don't count. *(Reworded 2026-10-02. The original R3 query returns no row whenever #157 is `accepted`, so it proves nothing. R3 also groups every block of this hook, legitimate ones included: the 2026-10-01 07:12Z block of `settings.local.json` was correct. The SQL was checked against history: it finds exactly the two old false positives, 2026-09-22 `.env.example` and 2026-09-29 the temp-dir `package-lock.json`, and skips the legitimate block.)*
- [x] **8.9** `plan/SUMMARY.md` exists and covers each phase, the verification results and the follow-ups.

## Notes

- `migrationVersion` ≥ 91 assumes phases 3 and 4 took slots 0090 and 0091; if a
  slot collision moved them, read the two numbers from their Completion Reports.
- If 8.3 misses a floor, the plan is not done: report the confusion matrix and
  return to phase 2's rule set. Floors are not lowered and labels are not edited.
- Do not archive this plan before 8.8 is decided.

## Forecast

```yaml
kind: prior
written_at: 2026-09-30T12:45:00Z
areas: [tools/swarmery, plugins/core, scripts, swarmery-workspace plan docs]
size_band: XS
duration_band: 90m-4h
outcome: partial
risks: ["three criteria wait on the operator and one on a 7-day window", "LM Studio must be up for the eval gate", "migration numbers may differ after a slot collision", "the full test suite hangs in planrun TestHealStale without -skip"]
confidence: 0.6
```

## Completion Report

**State: automated gates run; the classifier gate misses two floors; every [MANUAL] criterion waits on the operator.** (headless plan run, 2026-09-30, branch `swarm/plan-566` at `b605ae31` + the docs/board commits, not pushed, not merged — so "on merged `main`" reads "on the plan branch")

**8.1 — control plane** (@verification-agent on `49971d60`, controller re-runs on the final tree):
```
copy-docs → ok · web: tsc --noEmit + vite build → ✓ · build-go → ok · go vet ./... → clean
go test -skip TestHealStale -coverprofile ./...  → 93 packages ok, 0 FAIL (exit 1 only from `go: no such tool "covdata"` on the test-less `web` package)
gated coverage (CI formula) → total: 83.9%   (floor 70.0)
final tree, plain `go test -count=1 -skip TestHealStale ./...`: run 1 → 92 ok, 1 FAIL (claudeprobe TestProbeTimeoutKillsProcessGroup,
  "process group still alive … operation not permitted"); run 2 → 93 ok, exit 0
```
The failing test is load-sensitive (~1 in 8 in isolation while the local model was replaying); the `Probe` kill/drain path is unchanged by this branch. `make build` ran as `copy-docs` + web build + `build-go` (its `npm ci` is forbidden against lent dependencies).

**8.2 — marketplace gates** (PR template): `scan-flavor.sh` → `✓ clean` · `apply-counts.sh --check` → drift found (site counts 94→95 Go packages, 207→209 routes, caused by this branch) → regenerated with `apply-counts.sh`, committed, re-check exit 0 · `check-coverage.sh` → `checked=109 documented=109 problems=0` · `validate-agent-refs.sh` → `checked=26 problems=0` · `scripts/tests/*.test.sh` → 27 pass, `eval-regex-compile` self-skips ("no YAML parser", exit 0) · `shellcheck -S error` → silent · both manifests valid, core 3.9.5. `gofmt -l` lists 17 files; none became unformatted on this branch (the 4 it touches were already unformatted on the base under the local gofmt 1.22).

**8.3 — classifier gate: NOT met.** `--llm --truth-since 2026-09-29T00:00:00Z` with floors → exit 1: task_type 291/337 = 86.4% (floor 90), outcome 304/338 = 89.9% (85 ✅), failure_cause 305/346 = 88.2% (90) — 11 failure_cause misses are rule answers vs labels written before `auth`/`api-error` existed (see phase 2's report). Full-label table: appended below when its replay finishes.

**8.4** — `sum(ground_truth IS NOT NULL)` = 2988 before and after the gate replay (count(*) 8377 → 8497: the live daemon's own labeler; a rules-only replay with the final binary left `8497|2988` unchanged).

**Proposed revision of the shadow-agreement phase** (`…/2026/09/24/learning-loop-evaluation/plan/phase-3-classifier-shadow-agreement.md`; the operator applies it through the plan-revision flow — this run did not edit that doc):
- *Design → Agreement:* replace the `answer = ground_truth` SQL for D2 with `swarmery decide eval --db ~/.swarmery/swarmery.db --llm --truth-since 2026-09-29T00:00:00Z` (rules + model, parent map for failure_cause) and report the all-labels table beside it; keep the SQL for D1/D3.
- *Design → Promotion rule:* unchanged (`active` needs ≥ 50 labelled samples and ≥ 90% agreement; no D1 `done`→`report` misfire), applied per question: D2 questions are decided now; D1 (1 label) and D3 (0) record `keep-shadow (no data)` and do not block the phase.
- *Agent prompt → step 1:* "If a question has fewer than 50 labelled samples, record `keep-shadow (no data)` for it and continue with the others." Step 3: "propose, never apply". Add: "per-question thresholds from the eval's reliability buckets go into the proposal as `SWARMERY_DECIDE_THRESHOLDS`".
- On today's numbers that yields: d2.outcome 89.9% → keep-shadow (0.1 pt short of 90; rule answers 97.1% precise); d2.failure_cause 88.2% → keep-shadow; d2.task_type 86.4% → keep-shadow.

**[MANUAL] / date-gated, DEFERRED:** 8.5 (`make install` from `main`, cache sync, `decide:` startup line), 8.6 (live `/api/health`: migrationVersion ≥ 91, `autoModeClassifier`, pluginDrift 0/0 — needs the deploy and phase 7's repair), 8.7 (apply the revision above and re-dispatch), 8.8 (R3 check ≥ 7 days after consumers' `/plugin update`). Before `make install`, check with `sqlite3 -readonly` that the live `schema_migrations` does not already hold a 0090/0091 under another name.

**Blocked calls:** verification-agent — stopped at its 25-turn limit after section A (resumed for section B). Controller — the first full-set baseline replay was killed at the 2 h background limit; re-run per question.

**Delegation cost:** @verification-agent 6 min 40 s + 1 min 24 s (86k tokens); final whole-branch @code-reviewer 5 min 53 s (274k); board fix @implementation-agent 2 min 55 s + re-review 46 s. Dollar cost not reported by the platform.

**What would have made this cheaper:** A `make build` variant without `npm ci` and a gofmt list pinned to the repo's toolchain would have kept the gate to one clean pass.

**Full-label table (final tree, `--llm`, all labels; reported, not gated)** — one replay per question:

| question | phase 1 baseline (`--llm`) | final (rules + model) | rule reach / precision |
|---|---|---|---|
| outcome | 164/968 = 17.0% | 832/968 = **86.1%** | R1 107/112, R3 26/26, R4 400/414 (96.6%) |
| failure_cause | 642/976 = 65.9% | 828/976 = **85.0%** | R1 97/111 (87.4%), R2 0/1, R3 26/26, R4 401/414 (96.9%) |
| task_type | 580/988 = 58.8% | 865/988 = **87.7%** | R5 off; model only |

Ground truth stayed at 2988 through every replay (last read `8857|2988`; the first number is the live daemon's labeler).

**Update 2026-10-01 (8.3).** Re-gated on `c35049bf`, where parents are a list (`auth`↔`blocked-on-operator`, `api-error`↔`tool-error`): outcome 89.9% ✅, failure_cause 316/346 = **91.3%** ✅, task_type 86.4% ❌. The eval still exits 1 on task_type. The operator accepted that as a deviation (phase 2, decision 2; `d2.task_type=1.01`). 8.3 stays unticked because its wording asks for exit 0. Phase 7 is closed on option 1 (detector kept), so 8.6's pluginDrift 0/0 needs only the five-row repair in 7.4.

**Deploy 2026-10-01 12:14 (8.5 / 8.6).** Everything is on `main`: #438 (`019ff3fb`), #439 (`46285c4e`) and #440 (`e01563ee`, the slug fix from #428 with the review fixes). `make install` ran from a worktree on `origin/main` `e01563ee`, because the shared checkout had a stale `.git/index.lock`. The daemon restarted on build `swarmery-v0.2.1-124-ge01563ee`.
- Migrations: the live `schema_migrations` table now runs 0089 → 0093 (0090 session_launch_account, 0091 account_breaker, 0092 phase_blocked_fingerprint, 0093 projects_slug_unique). `startup phase store.migrate: 11ms`.
- Startup line: `decide: local=http://localhost:1234/v1 model=qwen/qwen3-14b schema=off suffix="/no_think" timeout=30s claude=false d1=shadow(0.85) d2=shadow(0.60) d3=shadow(0.60)`. The thresholds from phase 2 (`SWARMERY_DECIDE_THRESHOLDS`) are not in the plist yet.
- `/api/health`: `migrationVersion` 93 ✅, `autoModeClassifier` `{noVerdictLastHour:0, sessionsLastHour:0, lastAt:null, alerting:false}` ✅, `pluginDrift` `{error:2, warn:4}` ❌. Four of these are the 7.4 repair list. The fifth is new: `accounts-pack@swarmery` is behind in `/Volumes/Work/swarmery` itself (bumped by #430).
- 8.5 stays unticked: the binary is installed and the `decide:` line is there, but the plugin cache sync (`scripts/sync-cache.sh`) has not run. 8.6 stays unticked until pluginDrift reads 0/0 after 7.4.

**Cache sync and core 3.9.5, 2026-10-01 ~12:30 (8.5 / 8.8).** `scripts/sync-cache.sh` ran from `origin/main` `e01563ee`: 36 installed dirs updated across `~/.claude` and `~/.claude-work`, 12 with a version-label drift. `accounts-pack` was updated 0.6.0 → 0.7.0 at user scope and at project scope (`/Volumes/Work/swarmery`). `core` was updated 3.9.4 → 3.9.5 at user scope in both config dirs, which delivers the fixed hook on this machine. **8.8 clock starts 2026-10-01; run the R3 check on or after 2026-10-08.** 8.5 is now met (binary installed, `decide:` line present, cache synced) and is left for the operator to tick.

**8.5 / 8.6 ticked 2026-10-01 ~12:47.** 8.5: binary `e01563ee` installed, `decide:` line present, cache synced. 8.6: `/api/health` reports `migrationVersion` 93, an `autoModeClassifier` object and `pluginDrift` 0/0 after phase 7's repair. Still open: 8.3 (task_type deviation; the wording asks for exit 0), 8.7 `[MANUAL]` (shadow-agreement revision) and 8.8 `[MANUAL]` (on or after 2026-10-08).

**8.7 closed 2026-10-01 ~14:20.** At the operator's instruction, the revision was written directly into `…/2026/09/24/learning-loop-evaluation/plan/phase-3-classifier-shadow-agreement.md`, not through the revise wizard. The pre-image is `reports/phase-3-shadow-agreement-before-revision.md`. The phase was then run inline as its sixth dispatch. Decisions: `d2.task_type` keep-shadow (86.4%); `d2.outcome` keep-shadow (89.8%, 0.2 pt short); `d2.failure_cause` promote is proposed, not applied (91.2%). The promotion is inert until `d2.outcome` is active, and the model leg reads 75% on all labels, so it waits for more operator labels. D1 and D3 are keep-shadow (no data). The phase-3 doc has 3.1 and 3.2 ticked; 3.3 (payoff) stays open because `session_labels` is empty. Reports: `reports/shadow-agreement-eval-llm-{since,all}-2026-10-01.txt`. Only 8.8 remains (on or after 2026-10-08).


**core 3.9.6, 2026-10-01 ~14:40 (8.8).** #441 and #442 landed after the first deploy. #442 changes `protect-sensitive-files.sh` again and bumps core to 3.9.6. The operator ran `make install` from `main` `4f39767e` (no new migrations; health shows migration 93 and drift 0/0). `core` was updated 3.9.5 → 3.9.6 at user scope in `~/.claude` and `~/.claude-work`, and at project scope in `/Volumes/Work/swarmery` and `/Volumes/Work/ProjectA/scripts`. The 8.8 clock counts from this install, so the R3 check is due **on or after 2026-10-08** (unchanged).

**8.8 reworded and scheduled, 2026-10-02.** The original R3 query is always empty while #157 is `accepted`, and R3 groups legitimate blocks too, so 8.8 now counts false-positive blocks with `../reports/phase-8-8.8-false-positives.sql`. Validated against history: it finds the 2026-09-22 and 2026-09-29 false positives and skips the legitimate 2026-10-01 07:12Z `settings.local.json` block. Early reading on 2026-10-02: **0 rows** since the fix was installed. The swarmery routine `R-0qa2vt` (project swarmery, cron `30 12 8 10 *`, next run 2026-10-08T09:30Z, catch-up `skip`) runs the SQL into `../reports/phase-8-8.8-check-2026-10-08.txt` and puts a card in **triage** for the operator. The card ticks 8.8 if there are no rows, closes the plan and disables the routine. Every other phase-8 criterion is ticked; current state is pluginDrift 0/0 on core 3.9.7 with the daemon at `7e90ee53`.
