# Phase 1 — The daemon prepares a check checkout
Status: Pending
**Covers:** SC-1, SC-2, SC-3
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high

## In plain words

Щоб перевірити фазу руками, оператор мусить сам знайти потрібну гілку і розкласти її в окрему теку. Після цієї фази це вміє демон: він дізнається про останні зміни, вибирає правильний код і готує теку. Якщо фазу вже влито, він бере основну гілку, інакше гілку фази. Повторний запит оновлює теку, але тільки якщо в ній немає роботи оператора. Кнопки в дашборді ще немає, вона з'явиться пізніше.

## Goal

`POST /api/epics/{taskId}/phases/{phaseId}/check-checkout` creates or updates the phase's check checkout, and `GET` on the same path describes it without changing anything.

## Out of scope

- No dashboard change except the API types (phase 3).
- No removal of a checkout (phase 2).
- No write to the operator's checkout, to any branch, or to a plan document.
- No migration.
- No change to `internal/wtjanitor` or `internal/wtcleanup`.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/phaserun/checkcheckout.go` and `tools/swarmery/internal/phaserun/checkcheckout_test.go` — `PrepareCheckCheckout`, `CheckCheckout`.
- Create `tools/swarmery/internal/api/phase_check_checkout.go` and `tools/swarmery/internal/api/phase_check_checkout_test.go` — the two handlers.
- Modify `tools/swarmery/internal/api/routes.go` — two routes behind `requireDashboardSession`, next to `worktree/resolve`.
- Modify `tools/swarmery/internal/api/runconflict.go` — codes `check-checkout-dirty` and `check-checkout-moved`.
- Modify `tools/swarmery/web/src/api/types.ts` — the response and the two codes.

## Implementation Details

Path: `Path(projectSlug, "check-<phaseId>")` of the worktree manager. Repository: `s.runRoot(info)`, so a multi-repo phase resolves its own repository.

`PrepareCheckCheckout(phaseID)`, under a per-phase mutex:
1. Fetch the remote's default branch (`refreshDefault` shows the pattern) and the run branch. A run branch missing on the remote is not an error. If the remote cannot be reached, continue and set `fetched: false`. A repository without a remote also continues, with `fetched: false`.
2. Choose the commit (AD-2). For a run branch that exists both locally and on the remote: the one that contains the other; if they diverged, the remote one, because that is what the PR merges. Without a remote default branch use the repository's current branch tip.
3. No checkout yet: `git worktree prune`, `git worktree add --detach <path> <sha>`, `git worktree lock --reason "swarmery manual check" <path>`, then `git update-ref refs/swarmery/check/phase-<id> <sha>`. If a step after `add` fails, remove the new checkout and return the error. A directory at the path that is not a worktree of this repository is an error and is left alone.
4. Checkout exists: refuse with `check-checkout-moved` when its HEAD is not the recorded commit, and with `check-checkout-dirty` plus `files` (at most 20) when `git status --porcelain --untracked-files=all` is not empty. Otherwise `git checkout --detach <sha>` there and update the ref.

Response of both routes: `{"exists","path","repoRoot","ref","refKind":"run-branch"|"default-branch","commit","subject","fetched","dirtyFiles"}`. `GET` never fetches; with no checkout it answers `{"exists":false}`. Status codes: 404 unknown phase, 409 for the two refusals and for no project path or repository, 503 when phase runs are not attached.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/102-manual-check-checkout/spec.md — SC-1, SC-2, SC-3; specs/102-manual-check-checkout/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/internal/phaserun/staleworktree.go, tools/swarmery/internal/phaserun/base.go, tools/swarmery/internal/api/phase_worktree_resolve.go, tools/swarmery/internal/worktree/worktree.go, tools/swarmery/internal/phaserun/staleworktree_test.go (real git repositories in t.TempDir()).
Tasks:
1. Failing tests, tagged SC-1, SC-2 or SC-3 in a comment.
2. The service functions.
3. The handlers, routes, codes and types.
Do NOT: write to the project's own checkout, create a branch, or add a migration.
Verify:
  go -C tools/swarmery vet ./...
  go -C tools/swarmery test -count=1 ./internal/phaserun ./internal/worktree
  go -C tools/swarmery test -count=1 -timeout 30m ./internal/api
  npm --prefix tools/swarmery/web run build
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new or changed test files, and they fail (TDD on). Tick each box in THIS doc (specs/102-manual-check-checkout/phase-1-prepare-checkout.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report.
Report back: the verify output and the Completion Report.
```

## Dependencies

None.

## Acceptance Criteria

- [ ] First commit holds only test files, and `go -C tools/swarmery test ./internal/phaserun -run TestCheckCheckout` fails on it
- [ ] `go test ./internal/phaserun -run TestCheckCheckout/ref` passes for 6 cases: unmerged run branch, merged by `landing_state`, squash-merged but not recorded, no run branch, local branch ahead of the remote, diverged branches
- [ ] `go test ./internal/phaserun -run TestCheckCheckout/operator_untouched` passes: HEAD, branch name and `git status --porcelain` of a dirty project checkout are identical before and after
- [ ] `go test ./internal/phaserun -run TestCheckCheckout/offline` passes: an unreachable remote yields `fetched: false` and the last known commit
- [ ] `go test ./internal/phaserun -run TestCheckCheckout/update` passes: a clean checkout moves to the new tip; an edited file, an untracked file and a commit made there each refuse and leave HEAD and the files unchanged
- [ ] `go test ./internal/phaserun -run TestCheckCheckout/janitor` passes: `wtjanitor.Classify` answers `skip` for the prepared checkout
- [ ] `go test ./internal/api -run TestPhaseCheckCheckout` passes: 200 for POST and GET, 404, 409 for both codes, and 403 for a link-signed call
- [ ] `go -C tools/swarmery vet ./...` and `npm --prefix tools/swarmery/web run build` exit 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: 0 existing callers — the service functions, handlers and routes are new; `routes.go` and `runconflict.go` only gain lines (sources: rg)
- A run may commit to its branch while the checkout is prepared. The checkout is a snapshot of one commit, and the answer names it.
- `git worktree add` can be slow on a large repository; use the git seam's checkout timeout.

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
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/api, tools/swarmery/web/src/api]
files: [tools/swarmery/internal/phaserun/checkcheckout.go, tools/swarmery/internal/api/phase_check_checkout.go, tools/swarmery/internal/api/routes.go, tools/swarmery/internal/api/runconflict.go, tools/swarmery/web/src/api/types.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the git seam may merge stderr into output and need care when parsing", "importing wtjanitor in a phaserun test may form an import cycle"]
confidence: 0.7
```

## Completion Report
