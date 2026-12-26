# Phase 2 — The daemon removes it when the checks are done
Status: Pending
**Covers:** SC-4
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** S
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high

## In plain words

Кожна підготовлена тека займає місце, а оператор про неї швидко забуде. Після цієї фази демон сам прибирає теку, коли в фазі не лишилося відкритих ручних перевірок. Він нічого не видаляє, якщо в теці є незбережені зміни, нові коміти або там ще щось працює. Така тека просто лишається на місці.

## Goal

A periodic sweep removes every check checkout that no open `[MANUAL]` criterion needs and that holds no work.

## Out of scope

- No change to `internal/wtjanitor` or `internal/wtcleanup`.
- No forced removal and no button to discard work.
- No removal of any worktree whose directory is not named `check-<phaseId>`.
- No dashboard change.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/phaserun/checkcheckout_sweep.go` and `tools/swarmery/internal/phaserun/checkcheckout_sweep_test.go` — `CheckCheckoutSweep`.
- Modify `tools/swarmery/internal/phaserun/service.go` — an optional `Busy func(path string) (bool, error)` field.
- Modify `tools/swarmery/cmd/swarmery/main.go` — wire `Busy` to `wtjanitor.ProcLiveness` and call the sweep every 10 minutes, at the ticker that runs `TDDSweep` and `VerifySweep`.

## Implementation Details

Find candidates on disk: `<worktree root>/*/check-<digits>`. Their repository comes from `git rev-parse --git-common-dir` in the directory, so a deleted or re-keyed phase is handled too.

Keep the checkout when any of these holds:
1. its phase exists, its plan is not archived, and `criteria_manual_open > 0`;
2. `git status --porcelain --untracked-files=all` is not empty;
3. HEAD differs from `refs/swarmery/check/phase-<id>`, or that ref is missing;
4. `Busy(path)` is true;
5. any of these questions cannot be answered. An error always means keep.

Otherwise, under the same per-phase mutex as phase 1: `git worktree unlock`, `git worktree remove` without `--force`, then delete the ref. If the removal fails, lock it again. Ignored files (build output) go with the directory. Log each removal, and each kept checkout only when its reason changes.

If the ticker shares a goroutine with other passes, a panic or error here must not stop them. Do not call `s.Go(` directly: it is nil in the daemon and has crashed it before.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/102-manual-check-checkout/spec.md — SC-4; specs/102-manual-check-checkout/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/internal/phaserun/checkcheckout.go (phase 1), tools/swarmery/internal/phaserun/tdd_sweep.go, tools/swarmery/internal/phaserun/merged_checkout.go, tools/swarmery/internal/wtjanitor/liveness.go.
Tasks:
1. Failing tests, tagged SC-4.
2. The sweep.
3. The wiring in main.go.
Do NOT: use --force anywhere, or widen the directory pattern.
Verify:
  go -C tools/swarmery vet ./...
  go -C tools/swarmery test -count=1 ./internal/phaserun ./internal/wtjanitor ./cmd/swarmery
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new or changed test files, and they fail (TDD on). Tick each box in THIS doc (specs/102-manual-check-checkout/phase-2-cleanup-sweep.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 1 (the path, the ref and the mutex).

## Acceptance Criteria

- [ ] First commit holds only test files, and `go -C tools/swarmery test ./internal/phaserun -run TestCheckCheckoutSweep` fails on it
- [ ] `go test ./internal/phaserun -run TestCheckCheckoutSweep/removes` passes for 3 cases: last manual criterion closed, plan archived, phase row gone; the directory, the worktree entry and the ref are all gone
- [ ] `go test ./internal/phaserun -run TestCheckCheckoutSweep/keeps` passes for 6 cases: open manual criterion, edited file, untracked file, own commit, busy path, failing `Busy`; the directory listing and HEAD are unchanged and the worktree is still locked
- [ ] `go test ./internal/phaserun -run TestCheckCheckoutSweep/ignored_files` passes: a checkout holding only git-ignored files is removed
- [ ] `go test ./internal/phaserun -run TestCheckCheckoutSweep/others` passes: `phase-<id>` and `plan-<id>` worktrees beside it are not touched
- [ ] `rg -n 'CheckCheckoutSweep' tools/swarmery/cmd/swarmery/main.go` prints at least 1 line
- [ ] `go -C tools/swarmery vet ./...` exits 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: 0 existing callers — the sweep is new; `cmd/swarmery/main.go` gains the wiring (sources: rg)
- The operator may tick the last box and still want the directory. The button prepares it again in one click.
- The process check is best-effort, so an idle terminal inside a clean checkout may lose its directory. Nothing unsaved is lost.

## Notes

Test globs are not in the guard: this phase writes tests or documentation beside them.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/**/*"
  - "tools/swarmery/internal/store/migrations/*.sql"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-26T17:38:21Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/phaserun/checkcheckout_sweep.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/cmd/swarmery/main.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["git worktree remove may refuse a checkout with submodules"]
confidence: 0.75
```

## Completion Report
