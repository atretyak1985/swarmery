# Phase 3: Recover lesson_generations stuck in running after a restart

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `swarm/phase-<id>` (the run's own) · **Depends on:** — · **Effort:** medium · **Estimate:** 30-90m

## Objective

`internal/lessons/generate.go` inserts a `lesson_generations` row with status `running` before calling the model. If the daemon restarts mid-call the row stays `running` for ever, and `ON CONFLICT DO NOTHING` then means that run never gets lessons.

## Design

- On generator start (the constructor or a `Recover()` called from `cmd/swarmery/main.go` where `lessons.NewGenerator` is built), mark every `lesson_generations` row with status `running` and `started_at` older than 10 minutes as `failed` with error `interrupted by restart`.
- Allow one retry of an `interrupted by restart` row (not of a genuinely failed one): the next scoring pass for that run may regenerate. Keep the deliberate no-retry for real model failures.
- Tests in `internal/lessons`: a stale `running` row becomes `failed` and is retried once; a fresh `running` row (under 10 minutes) is left alone; a real `failed` row is not retried.

## Agent prompt

> Implement phase 3 of the plan `2026-09-24-retro-follow-ups` in `/Volumes/Work/swarmery`.
> Read this doc first, then the files it names.
> Implement the Design exactly, then run the commands in the acceptance criteria and
> paste their output into the Completion Report.

> Work only in your worktree (a checkout of `/Volumes/Work/swarmery`). Commit with a
> conventional commit. Do NOT push, open PRs, merge, or run a package install.
> Before your first edit, add a `kind: posterior` block beside the prior in this
> doc's `## Forecast` section. Report back by filling `## Completion Report`,
> including a short "Where reality diverged" paragraph.

## Acceptance criteria

- [x] **3.1** `go test ./internal/lessons -run 'Interrupted|StaleRunning'` passes, with the three cases named in the design.
- [x] **3.2** `cmd/swarmery/main.go` calls the recovery once at startup (show the line).
- [x] **3.3** `go test ./internal/lessons ./cmd/swarmery` is green.

## Forecast

```yaml
kind: prior
written_at: 2026-09-24T13:30:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/cmd/swarmery]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["started_at column name differs", "retry path double-spends tokens"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-09-24T12:45:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/cmd/swarmery]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["column is created_at and state (not started_at/status); no retry-count column, so the one-retry limit must ride on the error text", "a retried row interrupted again must not retry a second time"]
confidence: 0.8
```

## Completion Report

**Shipped** (commit `ccdd9171`, `fix(swarmery): recover lesson generations stuck in running after a restart`):

- `tools/swarmery/internal/lessons/generate.go` — new `(*Generator).Recover() (int64, error)`: every `lesson_generations` row in `state='running'` with `created_at` older than `staleAfter` (10 min, twice `generateTimeout`) becomes `failed`, error `interrupted by restart`. The claim in `Generate` changed from `ON CONFLICT DO NOTHING` to `ON CONFLICT DO UPDATE … WHERE state='failed' AND error='interrupted by restart'`, so the next scoring pass can take such a row over — once. The retry claim tags the row `retrying after restart`; if that retry is itself interrupted, `Recover` writes `interrupted by restart (retry exhausted)`, which is not claimable. Genuine model failures keep their own error text and stay unretried.
- `tools/swarmery/cmd/swarmery/main.go:2125` — called once at startup, right after the generator is built and before any scoring hook is wired:
  ```go
  lessonGen := lessons.NewGenerator(db, lessonCfg)
  if n, err := lessonGen.Recover(); err != nil {
  	log.Printf("warning: lessons: recover interrupted generations: %v", err)
  } else if n > 0 {
  	log.Printf("lessons: %d generation(s) interrupted by a restart marked failed (one retry allowed)", n)
  }
  ```
- `tools/swarmery/internal/lessons/recover_test.go` — 4 tests: stale row → failed → retried once to `done`; interrupted retry → `retry exhausted`, not retried again; fresh (9 min) `running` row left alone and not taken over; real `failed` row not retried.

**Verification**

```
$ go test ./internal/lessons -run 'Interrupted|StaleRunning' -v
--- PASS: TestRecoverInterruptedRunningIsRetriedOnce (0.08s)
--- PASS: TestRecoverInterruptedRetryIsNotRetriedAgain (0.07s)
--- PASS: TestStaleRunningLeavesFreshRunning (0.08s)
--- PASS: TestInterruptedRetryNotForRealFailure (0.07s)
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/lessons	0.786s

$ go test ./internal/lessons ./cmd/swarmery
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/lessons	4.321s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/cmd/swarmery	2.184s
```
`go vet ./internal/lessons` and `gofmt -l` were clean.

### Where reality diverged

The schema calls the columns `state` and `created_at`, not `status` and `started_at` as the design put it; the prior listed that as a risk. The table has no retry counter, and I didn't want a migration for a one-bit flag, so the "retry once" limit lives in the `error` text (`interrupted by restart` → `retrying after restart` → `interrupted by restart (retry exhausted)`). I added a fourth test for the interrupted-retry case, because "retried once" is only proven if a second interruption doesn't retry again. Two tests were named to match the acceptance regex `Interrupted|StaleRunning`.

**Deferrals / notes:** a retry happens only if the run gets another scoring pass (`AfterScore`) after the restart. If both scoring passes finished before the restart, the row stays `failed / interrupted by restart` until something scores the run again. The design says "may regenerate", so I did not add a proactive re-drive. The comment in migration `0084` ("A failed generation stays failed") is now slightly stale, but applied migrations are immutable, so I left it; the new rule is documented at the claim in `generate.go`.

