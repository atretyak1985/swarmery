# Phase 3: Background readers on the read pool

- **Repo:** `/Volumes/Work/swarmery` → the same worktree `/Volumes/Work/swarmery-wt/sqlite-read-pool`
- **Branch:** `feat/store-read-pool` (continues Phase 2)
- **Depends on:** Phase 2
- **Estimate:** S–M (2–4 h)

## Objective

Long background reads stop holding the write connection. Then the permission hooks (`POST` approvals, which write) and ingest stop waiting behind the labeler. Phase 2 moves the API; this phase moves the background readers that caused the 2026-10-19 freeze.

## Design

### D2 labeler (`internal/decide`)

`decide.Engine` (`internal/decide/decide.go`, built by `decide.New(db, decideCfg)` at `cmd/swarmery/main.go:2655`) gets a `ReadDB *sql.DB` field and a method:

```go
// readDB is the handle the labeler's evidence reads go through: the daemon's
// read pool when attached, the writer otherwise (tests, `swarmery decide`).
func (e *Engine) readDB() *sql.DB {
	if e.ReadDB != nil {
		return e.ReadDB
	}
	return e.DB
}
```

Move to `e.readDB()`:
- `Labeler.Run` → the candidate query `e.DB.QueryContext(ctx, d2CandidatesQuery(...))` (`internal/decide/d2.go:156`)
- `loadD2Facts(db, uuid)` / `d2FactsFor` (`internal/decide/d2_rules.go:336`, `:530`): pass `e.readDB()` from the caller
- `gitActivityQuery` and the other evidence queries in `d2_evidence.go`, through the same `db` parameter

Writes stay on `e.DB`: decision inserts (`decide.go:363`), `UPDATE decisions SET acted=1` (`decide.go:383`), `d2.go:383`.

**Consistency:** the candidate query reads `decisions` through the read pool, and the labeler then writes decisions through the writer. The next candidate query runs in a new read transaction, so it sees the committed writes (WAL snapshot per statement or transaction). Check that `Labeler.Run` doesn't hold an open `rows` cursor on the read pool while writing. With two pools that is no longer a deadlock, but the snapshot would be stale. Collect the candidates first (as now), then process them.

`cmdServe`: after `decideEng := decide.New(db, decideCfg)`, set `decideEng.ReadDB = ro` (the `ro` from Phase 2; nil if the pool didn't open).

### Other background readers: audit only

Find the long read-only passes that run on a ticker: `internal/sysscan`, the retro aggregates (`internal/api/retro.go` around `:813`, called from the triage sources), `internal/advisor`. For each: does it read through `db` without writing on the same path? Record it in a table (component | file:line | reads only? | estimated time on the live store). **Don't move anything in this phase except the labeler.** The table goes into the report as the basis for a follow-up.

## Agent prompt

```text
Repo: /Volumes/Work/swarmery, worktree /Volumes/Work/swarmery-wt/sqlite-read-pool (branch feat/store-read-pool, already holds the Phase 2 commit). Check `git -C <wt> log --oneline -3` and `git -C <wt> status` first. If the worktree is missing or someone else's changes are in it, stop and report.
One git or exploration command per Bash call.

Read first:
- internal/decide/decide.go (Engine, New), d2.go (Labeler.Run, d2CandidatesQuery), d2_rules.go (loadD2Facts, d2FactsFor), d2_evidence.go
- cmd/swarmery/main.go: decide.New (~2655), the labeler goroutine (~2744), where ro is opened (Phase 2)
- The phase doc: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/19/sqlite-planner-stats-read-pool/plan/phase-3-background-readers.md

Tasks:
1. Engine.ReadDB + readDB(); move the candidate query and every loadD2Facts/evidence read to readDB(); writes stay on e.DB.
2. Make sure Labeler.Run collects all candidates and closes the rows before the first write.
3. Test TestLabelerReadsThroughReadPool in internal/decide: a temp store, Open + store.OpenReader, Engine{DB: w, ReadDB: r}; seed a session as the existing labeler tests do; hold the writer in an open transaction for 2 s in a goroutine, and meanwhile call loadD2Facts(e.readDB(), uuid): it must return within 1 s. Then Labeler.Run labels the session (the existing assertions from TestLabelerRetriesAPartialSessionAndGivesUpOnAPoisonedOne as a reference).
4. All the existing tests in internal/decide pass unchanged (they leave ReadDB nil).
5. cmdServe: decideEng.ReadDB = ro.
6. Audit the other background readers (doc section "Other background readers"): a table in the report. Don't change anything.
7. gofmt -l (empty), go vet ./..., go test ./internal/decide/ ./internal/store/, make build && make test.
8. Commit (conventional: "feat(decide): read the D2 labeler's evidence through the read pool so a pass stops holding the writer"). Do NOT push or open a PR.

Report back: the diff summary; the outputs of tests 3–4; the audit table; the make tail; the SHA.
```

## Forecast

(No `kind: prior` block was present in the doc; the posterior below follows the standard shape.)

```yaml
kind: posterior
areas: [tools/swarmery/internal/decide, tools/swarmery/cmd/swarmery]
size_band: S          # code already on feat/store-read-pool (cf27419e); this run verifies + audits
duration_band: "<1h"
outcome: done
risks:
  - make test load-flakes in internal/api (known; re-run the named test alone)
  - the audit's time estimates are code-reading estimates, not live-store measurements
confidence: 0.85
```

## Acceptance criteria

- [x] `decide.Engine.ReadDB` + `readDB()` exist; the candidate query, `loadD2Facts` and the evidence queries read through `readDB()`; every `Exec` in `internal/decide` stays on `e.DB`
- [x] `Labeler.Run` closes the candidate cursor before the first write (file:line in the report)
- [x] `TestLabelerReadsThroughReadPool` passes; the existing `internal/decide` tests pass unchanged
- [x] `cmdServe` sets `decideEng.ReadDB = ro`
- [x] The background-reader audit table (sysscan, retro aggregates, advisor) is in the Completion Report; no code changed outside `internal/decide` and `cmd/swarmery`
- [x] `make build` and `make test` exit 0 (tail in the report)
- [x] A local commit on `feat/store-read-pool`; nothing pushed

## Completion Report

**What shipped.** The D2 labeler's reads go through the daemon's read-only pool, so a labeler pass no longer holds the single writer. The code was already on `feat/store-read-pool` as `cf27419e` when this run started: an earlier run committed it but never ticked this doc. This run fast-forwarded `swarm/phase-41013` from `4e7b23e9` to `cf27419e` (Phase 2's `10e1fefe` and `9370b971`, plus Phase 3's `cf27419e`). It then checked every criterion against the code, ran the verification and did the audit. No new code commit was needed.

**Files (commit `cf27419e`, 4 files, +105/−4):**
- `tools/swarmery/internal/decide/decide.go:153-158`: `Engine.ReadDB` field. `decide.go:198-207`: `readDB()` (func at `:201`), which uses `ReadDB` when set and falls back to `DB`.
- `tools/swarmery/internal/decide/d2.go:156`: the candidate query reads through `e.readDB()`. `d2.go:361-363`: `answeredD2` and `d2Questions` read through `e.readDB()`. That covers `d2FactsFor` → `loadD2Facts` (`d2_rules.go:336`), `gitActivity` (`d2_evidence.go:99`), `shipEvidence` and `phaseRunLine` (`d2_evidence.go:27`, `:248`), because they all take that `db` parameter.
- `tools/swarmery/internal/decide/read_pool_test.go`: `TestLabelerReadsThroughReadPool`.
- `tools/swarmery/cmd/swarmery/main.go:2668`: `decideEng.ReadDB = ro`.

**Writes stay on the writer.** `Decide` inserts at `decide.go:378`, `MarkActed` at `decide.go:398`, and the `session_labels` upsert at `d2.go:386` all use `e.DB`. `RecordGroundTruth` at `d1.go:177` is called with `t.e.DB`. `SetMode` and `ClearGroundTruth` take their `db` from callers outside the labeler.

**Cursor closed before the first write.** `Labeler.Run` scans every candidate row into `todo` and calls `rows.Close()` at `d2.go:169` (and on scan error at `d2.go:165`). Only then does the `for _, s := range todo` loop start (`d2.go:174`), where the first write happens through `l.label`.

**Verification:**
- `gofmt -l ./internal ./cmd`: empty. `go vet ./...`: clean.
- `go test ./internal/decide/ ./internal/store/`: `ok decide 108.6s`, `ok store 191.3s`.
- `go test -run TestLabeler -v ./internal/decide/`: TestLabeler_DigestCarriesShipEvidence, TestLabelerRetriesAPartialSessionAndGivesUpOnAPoisonedOne, TestLabelerSkipsZeroTurn, TestLabeler and **TestLabelerReadsThroughReadPool** all PASS. The existing tests are unchanged and leave `ReadDB` nil.
- `make build`: exit 0 (`go build … version.Build=swarmery-v0.2.2-26-gcf27419e`).
- `make test` with `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY`: `go vet ./...`, then `go test -timeout 30m ./...`, then **make test exit 0** (`ok internal/api 251.9s`, `ok internal/phaserun 135.4s`, `ok internal/decide`, `ok internal/store`).

**Deviation: `make test` env leak.** A plain `make test` first failed in `internal/phaserun` with five model/effort tests, among them `TestStart_EnvModelPassedVerbatim` (`RunSpec.Model = "claude-haiku-4-5-20251001"`) and `TestStart_UnpickedRunStillCarriesAnEffort`. The cause is this headless run's own environment: the daemon exports `SWARMERY_ROUTE_PHASERUN=active` and `SWARMERY_ROUTE_POLICY=…/route-policy.phaserun.json`, and the tests pick those up. With the two vars unset, `phaserun` passes on its own (89.5s) and in the full suite. This phase didn't cause it. It would be worth a follow-up so the phaserun tests clear the routing env themselves (`t.Setenv`).

**Test shape vs. the agent prompt.** The prompt asked for the writer to be held in a goroutine for 2 s. The test instead takes a dedicated writer connection, runs `BEGIN IMMEDIATE` on it, and keeps it held while `d2Questions(e.readDB(), …)` runs (it covers `loadD2Facts` plus the evidence reads). That call must return within 1 s. It then rolls back and runs a full pass, which labels the session. A second pass makes no backend calls, which shows the pool sees the writer's committed answers. It checks the same thing with less timing slack.

### Background-reader audit (no code changed)

Time estimates come from reading the code, not from measuring the live store.

| Component | file:line | Schedule | Reads only? | Estimated time on the live store | Move to `ro`? |
|---|---|---|---|---|---|
| sysscan (`Scanner.Scan`) | `internal/sysscan/sysscan.go:174`. Ticker at `:346`. Started at `cmd/swarmery/main.go:1947` | every 30 s (`DefaultRescanInterval`, `sysscan.go:50`), plus fsnotify | **No.** Mostly a disk walk. The DB access is the `loadProjects` read plus converging upserts and soft-deletes (`registry.go:103-379`, a tx at `registry.go:515`; `mods.go:159`, `:204`) | Short per DB statement (small registry tables). The cost is the filesystem walk, done outside SQLite | Low value. Only `loadProjects` could move. The pass is write-shaped |
| advisor (`advisor.Run`) | `internal/advisor/advisor.go:133`. Goroutine at `cmd/swarmery/main.go:2061-2087` | at startup, then every 24 h | **No.** Rule queries read aggregates, then insert or update `recommendations` (`advisor.go:280`, `:319`, `:334`, `:361`, `:421`, `:630`, `:655`, `:830`) | Seconds. R1–R6 aggregate over sessions, tool calls and retro scores across the window. It runs only once a day | Candidate: split the rule-evaluation reads (`ro`) from the recommendation writes (writer) |
| trajeval (`trajeval.Compute`), same goroutine | `internal/trajeval/trajeval.go:172` | before each advisor run (startup + 24 h) | **No.** `db.Exec` at `:179`; tx delete+insert per session at `:266-282` | Up to tens of seconds on a large store (scores every unscored session's trajectory) | Candidate: read trajectories through `ro` and write scores in short writer transactions |
| trajjudge (`trajjudge.Score`), same goroutine | `internal/trajjudge/trajjudge.go:78` | same, gated by the cooldown | **No.** Verdict insert at `:213` | Dominated by the LLM calls, capped at `trajjudgeCap`. The DB reads are small | Low priority |
| retro aggregates (`retroLessons` and friends) | `internal/api/retro.go:829` (doc said `:813`). Scan bound `retroLessonGroupsScanLimit = 5000` at `:823` | **No ticker.** HTTP handlers (GET `/api/retro/*`) | Yes (GET) | Bounded by the 5000-row scan limit. `/api/retro/report` is known to be heavy on a big DB | Already covered by Phase 2's API move if those routes are on the read-pool list; otherwise a follow-up |
| triage sources (`ClassifierSource`, `LessonSource`) | `internal/triage/source_classifier.go:64` (Collect), `source_lesson.go:86`. Run via `Service.Start` at `internal/triage/service.go:109` | **No ticker.** Operator or routine-triggered (`TriggerOperator` / `TriggerSchedule`) | Collect/Prepare read. The run writes `triage_runs`/`triage_verdicts` (`store.go:23-371`, `service.go:130`, `:562`) | Per run, bounded by `DefaultCap` / `MaxCap` items. They don't call the retro aggregates | Candidate: Collect/Prepare reads through `ro` |

Summary: none of the audited passes is read-only end to end the way the labeler was. Each mixes reads and writes on the same path, so moving one means splitting its read phase from its write phase. The best next candidates are trajeval and advisor (24 h, heavy aggregates), then the triage Collect reads. sysscan isn't worth it.

### Where reality diverged
The forecast assumed implementation work. In fact the implementation was already committed on `feat/store-read-pool` (`cf27419e`) before this run started, so the run became fast-forward, verify, audit and report. The only surprise was the routing-env leak into `internal/phaserun` described above.

**Landed (closeout 2026-10-19):** phases 2 and 3 landed together as PR #607 "feat(store): serve hot API reads and the D2 labeler from a read-only pool". It was squash-merged into main as `827f3b53` at 2026-10-19T14:45:29Z; `gh api …/pulls/607 --jq .merged` → `true`. The branch is `feat/store-read-pool-land`: cherry-picks of `10e1fefe`, `9370b971` and `cf27419e` onto origin/main `f0c8bdac`. They applied cleanly, and `dbPoolStats(h.DB.Stats())` stays on the writer.
- **Independent review:** PASS, nothing blocking. One non-blocking note: `internal/decide/read_pool_test.go` stays green if the three `d2.go` reads are reverted, so that test does not pin the routing.
- **Integration gate:** run by @verification-agent on main + #605 + #606 + #607. `make build` and `make test` exited 0 with every package ok. run-suites reported 44 passed, 0 failed. scan-flavor was clean, and the docgen and agent-ref checks passed.
