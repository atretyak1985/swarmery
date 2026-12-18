# Phase 4 — Weekly memory-review routine
Status: Done
**Covers:** SC-7
Repo: `/Volumes/Work/swarmery` · Branch: `feat/memory-review-routine` (branched from `feat/memory-stale-lint`) · Depends on: 1 · Estimate: S (<30m)

## Goal

Seed a weekly routine that runs the stale-fact lint and a consolidate dry-run over every project, so the
"read it every Friday" ritual exists as a dated record in `routine_runs`.

## Files to Create
- `tools/swarmery/config/routines/memory-review.json`.
- `tools/swarmery/internal/routines/memory_review_seed_test.go` — loads the file with `LoadSeedFile` (mirrors `inbox_triage_seed_test.go`).

## Files to Modify
- `tools/swarmery/cmd/swarmery/main.go` — `cmdMemoryConsolidate` gains `--all` (dry-run only: `--all` with `--yes` is refused), iterating non-archived project paths read-only from the DB exactly like phase 1's `memory lint --all`.
- `tools/swarmery/README.md` — a "memory-review-weekly" paragraph beside the `inbox-triage-nightly` one (line ~399) with the seed command.

## Implementation Details

```json
{
  "name": "memory-review-weekly",
  "cron": "0 9 * * 5",
  "enabled": true,
  "catchUp": "run_one",
  "timeoutSec": 600,
  "steps": [
    { "type": "command", "name": "stale facts across projects", "command": "swarmery memory lint --all", "timeoutSec": 300, "continueOnFailure": true },
    { "type": "command", "name": "consolidation dry-run across projects", "command": "swarmery memory consolidate --all", "timeoutSec": 300 }
  ]
}
```

Both commands print a per-project block; `StepResult.Output` keeps a bounded tail (≤8 KB total detail),
which is enough for a weekly glance. The lint exits 0 with findings (a report, not a gate), so
`continueOnFailure` only covers a crash. R13 (phase 1) is what puts a stale fact in the Inbox; this
routine is the dated record the operator opens on Friday.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — work ONLY in a fresh worktree branched from phase 1's branch:
  git worktree add /Volumes/Work/swarmery-wt/memory-review-routine -b feat/memory-review-routine feat/memory-stale-lint
Phase doc (tick it as you go): /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/07/memory-engineering-gaps/plan/phase-4-weekly-memory-review.md
Read first: tools/swarmery/config/routines/inbox-triage.json, tools/swarmery/internal/routines/inbox_triage_seed_test.go,
tools/swarmery/internal/routines/seed.go, tools/swarmery/cmd/swarmery/main.go (cmdMemoryConsolidate and phase 1's cmdMemoryLint), README.md lines 390-420.
Tasks:
1. Write the posterior forecast block into the phase doc before your first edit.
2. Add --all to `memory consolidate` (dry-run only; refuse with --yes), sharing the project-list helper phase 1 added.
3. Create config/routines/memory-review.json exactly as in the phase doc; add the seed test.
4. Document in README.md.
Verify (file-backed):
  go test -C /Volumes/Work/swarmery-wt/memory-review-routine/tools/swarmery ./internal/routines/ -run Seed
  go build -C /Volumes/Work/swarmery-wt/memory-review-routine/tools/swarmery ./cmd/swarmery/
  /Volumes/Work/swarmery-wt/memory-review-routine/tools/swarmery/swarmery memory consolidate --all
TICK CONTRACT: flip Status: to In progress at start; tick each checkbox the moment its verification passes
(one edit per task); when the last is ticked fill ## Completion Report (≤50 lines, with Blocked calls,
Delegation cost, What would have made this cheaper).
Report back: commit on the branch (no push, no PR); list files changed and command output tails.
```

## Dependencies
Phase 1 (`memory lint --all` and the shared project-list helper).

## Acceptance Criteria
- [x] `memory-review.json` loads and validates via `LoadSeedFile` with two command steps — `go test -C /Volumes/Work/swarmery-wt/memory-review-routine/tools/swarmery ./internal/routines/ -run Seed`.
- [x] `swarmery memory consolidate --all` prints one dry-run block per non-archived project and `--all --yes` is refused — command output pasted in the report.
- [x] README documents `memory-review-weekly` with its seed command; `go build ./cmd/swarmery/` clean.

## Notes
Seeding the live daemon (`swarmery routine seed --from config/routines/memory-review.json`) is an operator
step after merge + `make install`, recorded in the quality gate, not here.

## Forecast

```yaml
kind: prior
written_at: 2026-10-07T10:30:00Z
areas: [tools/swarmery/config/routines, tools/swarmery/cmd/swarmery, tools/swarmery/internal/routines]
files: [tools/swarmery/config/routines/memory-review.json, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/README.md]
size_band: S
duration_band: <30m
outcome: done
risks: ["cron shape must match the scheduler's parser (5 fields, as inbox-triage.json)"]
confidence: 0.85
```

```yaml
kind: posterior
written_at: 2026-10-07T12:00:00Z
areas: [tools/swarmery/config/routines, tools/swarmery/cmd/swarmery, tools/swarmery/internal/routines]
files: [tools/swarmery/config/routines/memory-review.json, tools/swarmery/internal/routines/memory_review_seed_test.go, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/README.md]
size_band: S
duration_band: <30m
outcome: done
risks: ["--all must stay dry-run only: --yes and --project are refused, not ignored", "the read-only store open (OpenNoMigrate + query_only) is copied from lint --all, not re-derived"]
confidence: 0.9
```

## Completion Report

**Shipped** (branch `feat/memory-review-routine`, on top of phase 1's `64b4b389`):
- `swarmery memory consolidate --all` — dry-run only, one plan block per non-archived project. Reuses phase 1's `nonArchivedProjects(db)` and the same read-only open (`store.OpenNoMigrate` + `PRAGMA query_only = ON`). `--all --yes` → `error: … --all is dry-run only and refuses --yes — apply one project at a time with --project <path> --yes` (exit 1). `--all --project` → `--all and --project are mutually exclusive` (exit 1). Projects without an index print `memory consolidate <path>  (no auto-memory at <dir>)` like `lint --all`. Usage text updated; `memoryConsolidateUsage` constant shared by `cmdMemory`.
- `config/routines/memory-review.json` — `memory-review-weekly`, cron `0 9 * * 5`, `catchUp: run_one`, 600 s, two command steps (lint `--all` with `continueOnFailure`, consolidate `--all`), exactly as the Implementation Details block.
- `internal/routines/memory_review_seed_test.go` — `TestMemoryReviewSeedFile`: LoadSeedFile ok, name/cron exact, cron parses, run_one, exactly two command steps with the exact commands, no `--yes`, step timeouts below the routine's, step 0 has continueOnFailure.
- `README.md` — new `## Weekly memory review` section right after `## Nightly inbox triage`, with the seed command `swarmery routine seed --from config/routines/memory-review.json`.

**Files:** `tools/swarmery/cmd/swarmery/main.go`, `tools/swarmery/config/routines/memory-review.json`, `tools/swarmery/internal/routines/memory_review_seed_test.go`, `tools/swarmery/README.md`.

**Verification:**
- `go test ./internal/routines/ -run Seed -v` → PASS TestInboxTriageSeedFile, TestMemoryReviewSeedFile, TestSeedIsIdempotentByName (`ok … 0.987s`).
- `go vet ./cmd/swarmery/` clean; `go build ./cmd/swarmery/` clean; `gofmt -l` empty.
- `swarmery memory consolidate --all` on the live DB → 11 blocks (ProjectC, ProjectD, ProjectA, projectb, swarmery, WorkCo, project-e with plans; ProjectF, ProjectG, Fusion, ~/.swarmery as `(no auto-memory at …)`); e.g. swarmery: `consolidate 4 → …/memory/closed`, `held back 14`, `nothing was written — re-run with --project /Volumes/Work/swarmery --yes to move these 4`.
- `swarmery memory consolidate --all --yes` → refused, exit 1 (text above).

**Deviations:** README section appended after the inbox-triage table (the triage section runs to EOF, so "beside" = next sibling section). Fixed a doubled `usage: usage:` prefix in `cmdMemory`'s bare-call error that the shared constant would otherwise have produced. The seed test asserts the exact commands rather than `strings.Contains` fragments — the routine's safety rests on `--yes` never appearing.

**Blocked calls:** none — phase-doc edits in the workspace were allowed this run. `git -C <worktree>` was refused twice by the worktree guard; plain cwd-relative git worked.

**Delegation cost:** single executor, no subagents; ~25 tool calls, under 30 min.

**What would have made this cheaper:** the phase doc's prompt still pointed at `cmdMemoryLint` living in `main.go` (it is `memory_lint_cli.go`) — the orchestrator's note fixed that up front; the README line reference (~399) was right.
