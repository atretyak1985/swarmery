# Phase 6 — Nightly routine + `swarmery triage run`
Status: Done
**Covers:** SC-18, SC-25
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/inbox-triage-p6-nightly` off `main` (after phase 3 merged) · **Depends on:** 3 · **Estimate:** 0.5 day

## Goal

The classifier queue is labelled every night without the operator: a routine shipped as a seed file calls a new CLI subcommand, which starts a classifier-only, capped triage run on the running daemon and waits for it.

## Files to Create / Files to Modify

- Create `tools/swarmery/cmd/swarmery/triage_cli.go`, `triage_cli_test.go`
- Create `tools/swarmery/config/routines/inbox-triage.json`
- Modify `tools/swarmery/cmd/swarmery/main.go` (subcommand switch at `:114`, usage text)
- Modify `tools/swarmery/internal/routines/seed_test.go` (or a new test beside it): the shipped seed file loads and validates
- Modify `tools/swarmery/README.md` (the routines / CLI section): how to seed and how to turn it off

## Implementation Details

`swarmery triage run` talks to the daemon over HTTP, like `cmdStatus` (`cmd/swarmery/console.go:22-48`, `consoleTarget` for `--url` / `--port`). A request with no `Origin` header passes `requireLocalOrigin` (`internal/api/origin.go:226`); the Host must be `127.0.0.1:<port>`, which `consoleTarget` already produces.

```go
// triageRun starts a triage run on the daemon and, with --wait, follows it to the end.
// Exit codes: 0 the run ended ok, or another run was already active (nothing to do);
//             1 the run ended failed, or the wait timed out; 2 usage, or the daemon is unreachable.
func triageRun(ctx context.Context, args []string, stdout, stderr io.Writer, client *http.Client) int
```
Flags:

| Flag | Default | Meaning |
|---|---|---|
| `--kinds` | all registered | comma-separated kinds, e.g. `classifier` |
| `--project` | fleet | project slug |
| `--cap` | server default | most items this run may take |
| `--trigger` | `operator` | `operator` or `schedule` |
| `--wait` | off | poll `GET /api/triage/runs/{id}` every 5 s until it leaves `running` |
| `--wait-timeout` | `50m` | give up waiting (the run itself keeps going) |
| `--url`, `--port` | as `status` | daemon address |

- `POST /api/triage/runs` with `{"kinds","project","cap","trigger"}`; 202 → print `triage run <id> started`; 409 → print `triage run <activeRunId> is already active` and exit 0, because for a schedule a live run means the work is being done.
- On completion print one line: `triage run <id>: ok · applied 41 · suggested 0 · skipped 6 · failed 2 · $0.83`.
- Dispatch: `case "triage":` in `main()` with the verbs `run` and `check`; anything else prints usage and exits 2.

`swarmery triage check [--run <id>] [--strict-leftovers] [--db <path>]` is the read-only audit phase 9 uses for SC-25. It opens the database with `store.OpenNoMigrate` (as `decide eval` does) and never writes:
```go
// triageCheck compares one run's record with the rows it left. Default run: the newest
// fleet-wide run started by the operator. Exit 0 when everything matches, 1 on any mismatch, 2 on usage/db error.
func triageCheck(args []string, stdout, stderr io.Writer) int
```
It prints and checks:
1. the run's status is `ok`;
2. `applied` = verdicts of the run in `applied` or `undone`; `suggested` = those in `suggested`, `sample`, `accepted`, `audited` or `stale`; `skipped`, `failed`, `rejected` = their own states;
3. classifier leftovers (amended after review, 2026-10-06 — the first wording, "no verdict from this run → must be zero", failed healthy runs): every ingested session still in `decide.LabelQueue` **in the run's own scope** (its project, or the fleet; System excluded) goes into the first bucket that applies, every probe being per queued decision (the classifier's part ref is the decision id) — **covered by this run** (a `sample`, `skipped`, `failed`, `rejected`, `suggested`, `undone` or `undoing` verdict from it on a queued decision; `applied` does not count, an applied label takes the question out of the queue, while `undone` means the operator took the label back), **held by an earlier run** (`triage.BlockedBefore` is true for a queued decision: the engine's own blocking rule — one SQL statement shared with `partBlocked` — over the runs with a lower id, its 7-day windows counted back from this run's start; the engine skips such a session and writes no row), **arrived after the run started**, or **unexplained** (listed by session). The check must never re-derive the blocking rule on its own: three review rounds failed on exactly that. Unexplained sessions fail the check only with `--strict-leftovers`; without the flag they are informational, because a run that stopped at its cap leaves them too. A run whose kinds exclude `classifier` skips this rule;
4. informational, never a failure: queue decisions with no session, or with a session that was not ingested (out of the classifier source's reach), counted and listed.

Use `--strict-leftovers` only on a run with no cap (phase 9's full run); the nightly routine (cap 60) is audited without it.

`config/routines/inbox-triage.json` (fields as `routines.SeedFile`, `internal/routines/seed.go:15`; `catchUp` is `run_one|skip`, `store.go:26`):
```json
{
  "name": "inbox-triage-nightly",
  "cron": "30 3 * * *",
  "enabled": true,
  "catchUp": "run_one",
  "timeoutSec": 3600,
  "steps": [
    {
      "type": "command",
      "name": "label the classifier queue",
      "command": "swarmery triage run --kinds classifier --cap 60 --trigger schedule --wait",
      "timeoutSec": 3300
    }
  ]
}
```
- `run_one`, not `skip`: a machine asleep at 03:30 runs once when it wakes instead of never.
- A `command` step runs `sh -c` in the daemon's cwd with the daemon's environment (`internal/routines/executor.go:178`); the existing seed `config/routines/model-upgrade.json` calls `swarmery recost` the same way, so the binary is on that PATH.
- `--cap 60` is the per-night ceiling SC-18 asks for; with System sessions out of the queue (phase 1) the inflow is well under it.
- Seeding is an explicit step, `swarmery routine seed --from config/routines/inbox-triage.json` (`cmd/swarmery/main.go:704-730`), idempotent by name. It is run once in phase 9.

Kill-switches, all existing behaviour, stated in the README section:
- Disable the routine on the Routines page (`enabled=false`) → the scheduler never fires it.
- `SWARMERY_ROUTINES=0` → the ticker admits nothing (`internal/routines/scheduler.go:116`).
- A manual "run now" on the Routines page still works with the switch off (`Trigger` does not check it) — say so, it is deliberate.

## Copy-paste Agent Prompt

```
You are implementing phase 6 of the inbox-triage-agent plan in /Volumes/Work/swarmery (tools/swarmery).
Phase 3 is merged on main: POST /api/triage/runs accepts {kinds, project, cap, trigger} and the classifier source
is registered.
Fresh worktree: git worktree add /Volumes/Work/swarmery-triage-p6 -b feat/inbox-triage-p6-nightly main

READ FIRST: tools/swarmery/cmd/swarmery/console.go (consoleTarget, cmdStatus), decide_cli.go (a subcommand with
injected stdout/stderr and its test decide_cli_test.go), main.go lines 100-200 (the subcommand switch) and
700-740 (cmdRoutine seed); tools/swarmery/internal/routines/seed.go, seed_test.go, executor.go lines 100-210;
tools/swarmery/config/routines/model-upgrade.json; tools/swarmery/internal/api/triage.go. Design: this phase doc.

TASKS
1. triage_cli.go + tests against an httptest server: 202 then running→ok prints the summary line and exits 0;
   409 exits 0 with the already-active line; a run that ends failed exits 1; --wait-timeout elapsing exits 1;
   an unreachable daemon exits 2; --kinds/--cap/--project/--trigger reach the request body; the request carries
   no Origin header.
2. `triage check` + tests on a seeded temp DB: a consistent run exits 0; a counter that disagrees with its rows
   exits 1 and names the counter; a queued session with no verdict exits 1 and prints its uuid; decisions with no
   session are listed and do not fail the check; the command never writes (open the DB read-only in the test and
   assert it still passes).
   Then register the `triage` subcommand (both verbs) and its usage lines in main.go.
3. config/routines/inbox-triage.json + a test that loads it with routines.LoadSeedFile and asserts: one command
   step, the command contains "--kinds classifier" and "--cap", catchUp is run_one.
4. README section: what the nightly routine does, the seed command, the two ways to stop it.

DO NOT: seed the routine into any database from a test or from this phase; make the daemon seed it at startup;
let `triage run` open the database (only `triage check` does, read-only); add kinds other than classifier to the seed file.

VERIFY:
  go -C /Volumes/Work/swarmery-triage-p6/tools/swarmery build ./...
  go -C /Volumes/Work/swarmery-triage-p6/tools/swarmery test ./cmd/swarmery ./internal/routines
  python3 -m json.tool /Volumes/Work/swarmery-triage-p6/tools/swarmery/config/routines/inbox-triage.json
  make -C /Volumes/Work/swarmery-triage-p6/tools/swarmery test

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, the CLI's output lines from the tests, test counts. No push/PR unless told.
```

## Dependencies

Phase 3 merged (the run endpoint with a registered classifier source).

## Acceptance Criteria

- [x] `swarmery triage run` starts a run, follows it with `--wait`, prints the summary line, and exits 0 / 1 / 2 as specified, including exit 0 on an already-active run (`go test ./cmd/swarmery -run TriageRun`).
- [x] `swarmery triage check` exits 0 on a run whose record matches its rows and 1 with a named mismatch otherwise, without writing to the database (`go test ./cmd/swarmery -run TriageCheck`).
- [x] The shipped seed file passes `routines.LoadSeedFile`, has exactly one command step limited to the classifier with a cap, and `python3 -m json.tool` accepts it (`go test ./internal/routines -run InboxTriageSeed`).
- [x] `grep -n '"triage"' tools/swarmery/cmd/swarmery/main.go` shows the subcommand dispatch, and `tools/swarmery/README.md` documents the seed command and both off switches.
- [x] `make -C tools/swarmery test` exits 0 in the phase worktree.

## Notes

`cmd/swarmery` is excluded from the gated coverage floor, but the CLI is still tested here: an untested exit code in a scheduled command is exactly the failure nobody sees.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [cmd/swarmery, config/routines, internal/routines]
files: [cmd/swarmery/triage_cli.go, cmd/swarmery/triage_cli_test.go, config/routines/inbox-triage.json, cmd/swarmery/main.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["swarmery not on the daemon's PATH under launchd", "routine step timeout shorter than a 60-session run"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-06T18:40:00Z
note: written by the controller at close — the executors were told not to edit plan docs
files: [cmd/swarmery/triage_cli.go, cmd/swarmery/triage_cli_test.go, cmd/swarmery/main.go, config/routines/inbox-triage.json, internal/routines/inbox_triage_seed_test.go, internal/triage/store.go, internal/triage/engine_test.go, README.md]
size_band: M
duration_band: 4h-8h
outcome: done
```

## Completion Report

**What shipped.** Two subcommands and a routine. `swarmery triage run [--kinds] [--project] [--cap] [--trigger] [--wait] [--wait-timeout]` starts a triage run on the running daemon and, with `--wait`, follows it and prints one summary line (exit 0 ok or another run already active · 1 failed, gone, timed out or cancelled · 2 usage or daemon unreachable). `swarmery triage check [--run <id>] [--strict-leftovers] [--db <path>]` is a read-only audit of one run (`store.OpenNoMigrate` + `PRAGMA query_only`): status ok, counters equal to verdict rows, and every ingested classifier session still queued in the run's own scope put into one of four buckets — covered by this run, held by an earlier run, arrived after the run started, unexplained. Unexplained sessions fail the check only with `--strict-leftovers`. `config/routines/inbox-triage.json` ships `inbox-triage-nightly` (03:30, `catchUp: run_one`, classifier only, cap 60); the daemon never seeds it by itself. The README section "Nightly inbox triage" documents the seed command, both off switches and both subcommands.

**Files (branch `feat/inbox-triage-p6-nightly`, worktree `/Volumes/Work/swarmery-triage-p6`; 8 paths; commit ba59dfbe after the rebase onto main 448c5ff1; PR #491).** New: `cmd/swarmery/triage_cli.go` (+test), `config/routines/inbox-triage.json`, `internal/routines/inbox_triage_seed_test.go`. Modified: `cmd/swarmery/main.go`, `README.md`, `internal/triage/store.go` (`blocked`, `BlockedBefore`), `internal/triage/engine_test.go`. Diff: `reports/phase-6-diff.txt`.

**Verification (2026-10-06, on the reconciled tree).** `make -C tools/swarmery test` → exit 0, 96 packages ok, no `FAIL` line; `go vet ./cmd/swarmery ./internal/triage` clean; `python3 -m json.tool config/routines/inbox-triage.json` ok; `grep -n '"triage"' cmd/swarmery/main.go` → line 188; `apply-counts.sh --check` clean. Review: rounds 1–3 failed, round 4 SPEC PASS / QUALITY PASS.

**Deviations.**
- Rule 3 of `triage check` was rewritten three times. Final contract (Implementation Details amended): probes are per queued decision; "held by an earlier run" is `triage.BlockedBefore`, the engine's own blocking rule — one SQL statement shared with `partBlocked` — over the runs with a lower id, windows counted back from the run's start; a run's own `undone` / `undoing` verdict covers its session; unexplained fails only with `--strict-leftovers`; a run without the classifier kind skips rules 3 and 4.
- This phase therefore touches `internal/triage/store.go` (phase 2 code): `partBlocked` now delegates to `blocked`; its behaviour is unchanged (`TestPartBlockedRules` still passes).
- An unparsable `triage_runs.started_at` is a database error (exit 2).

**Where reality diverged.** Forecast S, 30–90 min; reality M with four review rounds. The plan asked the check to restate the engine's skip rule in its own words; each restatement missed a case.

**Known limits (not fixed).**
1. A decision that existed before the run while its session was ingested only after the run started is "unexplained" under `--strict-leftovers` although the run could not reach it (`sessions` has no ingest time). In phase 9: if the strict check lists such sessions, start another run and check that one.
2. The audit counts the 7-day windows from the run's start; the engine counts them from the moment it collects the kind, which can be later in a multi-kind run (10-minute-wide edge).
3. The engine counts an item with no parts as `skipped` without writing a row; rule 2 would report that. No source produces such an item — worth a separate small fix in the engine.
4. `PRAGMA query_only` is set on the pooled connection, not in the DSN.

**Blocked calls.** none.

**Delegation cost.** One implementer, two fix executors (rounds 1 and 2), four reviews (round 3: 86k tokens, round 4: 74k); fix round 3 was done by the controller after the operator's "one more narrow round".

**What would have made this cheaper.** Giving the check the engine's blocking predicate to call from the first draft, instead of a prose description of it to re-implement.
