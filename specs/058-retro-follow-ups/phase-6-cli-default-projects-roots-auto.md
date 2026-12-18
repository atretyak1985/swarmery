# Phase 6: CLI backfill/recost read every account's projects root

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `swarm/phase-<id>` (the run's own) · **Depends on:** — · **Effort:** medium · **Estimate:** 30-90m

## Objective

`swarmery backfill --rebuild-text` run from a shell read only `~/.claude/projects`: `defaultProjectsRoots()` in `cmd/swarmery/main.go` falls back to that single root unless `SWARMERY_PROJECTS_ROOTS=auto` is set, which only the launchd plist sets. On a multi-account machine the replay silently skipped the second account (80 sessions on 2026-09-24).

## Design

- For the CLI subcommands that read transcripts (`backfill`, and any other using `pipelineFlags` outside `serve`), when neither `SWARMERY_PROJECTS_ROOTS` nor `SWARMERY_PROJECTS_ROOT` is set, use the `auto` resolution (`claudeacct.ProjectsRoots()`), falling back to `~/.claude/projects` when auto finds nothing.
- Leave `serve` byte-identical, since its comment promises it.
- Print the roots used at the start of a backfill (`backfill: roots = …`).
- Test: with a fake HOME holding `.claude/projects` and `.claude-acct2/projects`, the CLI default yields both; with `SWARMERY_PROJECTS_ROOTS` set it yields exactly that; `serve`'s default is unchanged.

## Agent prompt

> Implement phase 6 of the plan `2026-09-24-retro-follow-ups` in `/Volumes/Work/swarmery`.
> Read this doc first, then the files it names.
> Implement the Design exactly, then run the commands in the acceptance criteria and
> paste their output into the Completion Report.

> Work only in your worktree (a checkout of `/Volumes/Work/swarmery`). Commit with a
> conventional commit. Do NOT push, open PRs, merge, or run a package install.
> Before your first edit, add a `kind: posterior` block beside the prior in this
> doc's `## Forecast` section. Report back by filling `## Completion Report`,
> including a short "Where reality diverged" paragraph.

## Acceptance criteria

- [x] **6.1** A test with a fake HOME shows the backfill default covers both `~/.claude*/projects` dirs.
- [x] **6.2** `serve`'s default roots are unchanged (test or reasoning shown).
- [x] **6.3** `go test ./cmd/swarmery` is green.

## Forecast

```yaml
kind: prior
written_at: 2026-09-24T13:30:00Z
areas: [tools/swarmery/cmd/swarmery]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["claudeacct.ProjectsRoots reads real HOME", "serve and CLI share pipelineFlags"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-09-24T12:45:00Z
areas: [tools/swarmery/cmd/swarmery]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["only backfill and serve call pipelineFlags; recost reads no transcripts", "serve must keep calling defaultProjectsRoots unchanged"]
confidence: 0.85
```

## Completion Report

**Shipped** (commit `f2e48171` — `fix(swarmery): backfill defaults to every ~/.claude*/projects root`):

- `tools/swarmery/cmd/swarmery/main.go`
  - New `cliDefaultProjectsRoots()`: when neither `SWARMERY_PROJECTS_ROOTS` nor `SWARMERY_PROJECTS_ROOT` is set, it returns `claudeacct.ProjectsRoots()` (the `auto` glob). Otherwise, or when auto finds nothing, it delegates to the existing `defaultProjectsRoots()`, so the fallback is still `~/.claude/projects`.
  - `pipelineFlags(fs)` is now a thin wrapper over the new `pipelineFlagsWithRoots(fs, roots)`. It still passes `defaultProjectsRoots()`, so `serve`'s default is unchanged.
  - `cmdBackfill` uses `pipelineFlagsWithRoots(fs, cliDefaultProjectsRoots())` and prints `backfill: roots = …` right after flag parsing, so the list it prints already reflects any `--projects-root` override.
  - Usage/env help now documents the difference: unset means `serve` reads `~/.claude/projects` only, while `backfill` behaves as `auto`.
- `tools/swarmery/cmd/swarmery/projects_roots_test.go`: 5 new tests, all using a fake HOME via `isolatedHome` plus `.claude/projects` and `.claude-acct2/projects`:
  - `TestCLIDefaultProjectsRootsCoversEveryAccount` (6.1): the CLI default returns both roots.
  - `TestCLIDefaultProjectsRootsHonorsEnv`: with the plural env set, it returns exactly that value; with only the legacy singular set, it returns exactly that value.
  - `TestCLIDefaultProjectsRootsFallsBackToTheStockRoot`: with no config dir, it returns `~/.claude/projects`.
  - `TestServeDefaultProjectsRootsUnchangedOnMultiAccountHome` (6.2): on the same two-account HOME, `pipelineFlags` (serve's path) still yields only `~/.claude/projects`.
  - `TestCLIProjectsRootFlagReplacesAutoDefault`: `--projects-root` still replaces the auto default.

**Verification**

```
$ go vet ./cmd/swarmery && go test ./cmd/swarmery
ok  	github.com/atretyak1985/swarmery/tools/swarmery/cmd/swarmery	2.401s

$ go test ./cmd/swarmery -run ProjectsRoot -v | grep -E '^(---|ok)'
--- PASS: TestDefaultProjectsRootsFallsBackToTheStockRoot
--- PASS: TestDefaultProjectsRootsHonorsLegacySingularEnv
--- PASS: TestDefaultProjectsRootsParsesPluralEnv
--- PASS: TestDefaultProjectsRootsAutoGlobsClaudeConfigDirs
--- PASS: TestDefaultProjectsRootsAutoFallsBackWhenNothingMatches
--- PASS: TestProjectsRootFlagReplacesDefaultThenAppends
--- PASS: TestProjectsRootFlagOmittedKeepsTheDefault
--- PASS: TestCLIDefaultProjectsRootsCoversEveryAccount
--- PASS: TestCLIDefaultProjectsRootsHonorsEnv
--- PASS: TestCLIDefaultProjectsRootsFallsBackToTheStockRoot
--- PASS: TestServeDefaultProjectsRootsUnchangedOnMultiAccountHome
--- PASS: TestCLIProjectsRootFlagReplacesAutoDefault
ok  	github.com/atretyak1985/swarmery/tools/swarmery/cmd/swarmery	0.359s

# live smoke test: fake HOME with two accounts, both root env vars unset, throwaway DB
$ HOME=$T go run ./cmd/swarmery backfill --db $T/s.db
backfill: roots = $T/.claude/projects, $T/.claude-acct2/projects
ingest: backfill of $T/.claude/projects, $T/.claude-acct2/projects done in 1ms — scanned=0 files=0 ...
```

`gofmt -l` is clean.

**Where reality diverged:** only slightly. `backfill` is the only CLI subcommand besides `serve` that calls `pipelineFlags`. `recost` reprices turns already in the DB and reads no transcripts, so it needed no change, even though the objective's title names it. `claudeacct.ProjectsRoots` reads HOME through `os.UserHomeDir`, so the existing `isolatedHome` helper covered the "reads real HOME" risk. The only additions beyond the Design are the updated help text and the flag-override test.

**Deferrals:** none. The launchd plist still sets `SWARMERY_PROJECTS_ROOTS=auto` explicitly, which is harmless and unaffected by this change.

