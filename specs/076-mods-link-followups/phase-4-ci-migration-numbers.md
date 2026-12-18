# Phase 4 — CI migration-number check + CodeQL setup
Status: Done
**Covers:** SC-5, SC-6
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `ci/migration-numbers` · **Depends on:** — · **Estimate:** S (2–3 h)
**Verify:** off
**Review:** off

## Goal

Retro lesson 2 (migration numbers renumbered twice while a stack was open), and
follow-up 9 (advanced CodeQL fails its SARIF upload because default setup is still
on).

## Files to Create / Files to Modify

- Create `tools/swarmery/scripts/check-migration-numbers.sh`:
  `check-migration-numbers.sh [--base <ref>]`, default `origin/main`.
  - Added migration files = `git diff --diff-filter=A --name-only $(git merge-base <base> HEAD) HEAD -- tools/swarmery/internal/store/migrations/`.
  - Base max = the highest `NNNN` in `git ls-tree --name-only <base> tools/swarmery/internal/store/migrations/`.
  - Fail (exit 1, `✗ <file>: number NNNN ≤ main's highest MMMM — renumber when rebasing for landing`)
    for every added number ≤ base max, and for any number that appears twice in
    HEAD's tree. Print `✓ migrations: N added, all above MMMM` otherwise.
  - Exit 2 on a usage error or an unresolvable base. It must work in bash 3.2.
- Create `scripts/tests/check-migration-numbers.test.sh`. It builds temp git repos
  with a `main` branch and covers: an added migration above max passes; equal to
  max fails; below max fails; a duplicate in HEAD fails; no migrations added
  passes. CI's suite runner picks up `scripts/tests/*.test.sh` automatically
  (`scripts/tests/run-suites.sh`).
- `.github/workflows/swarmery-ci.yml`: in job `build`, give the `actions/checkout`
  step `fetch-depth: 0`, and after it add a step, gated
  `if: github.event_name == 'pull_request'`:
  `git fetch --no-tags origin main` then
  `bash scripts/check-migration-numbers.sh --base origin/main` (working dir
  `tools/swarmery` per the workflow defaults). Also add
  `'tools/swarmery/internal/store/migrations/**'` coverage: it is already under
  `tools/swarmery/**`, so the path filters need no change.

## Implementation Details

- Migration names look like `0118_turns_started_at.sql`
  (`internal/store/migrations/`, newest 0118 on 2026-10-19). `store.Migrate`
  already refuses a version collision at runtime (`internal/store/migrate.go`);
  this check moves the failure to PR time.
- It compares against `origin/main` even for PRs into `feat/**` (stacked). That is
  the point of the lesson.
- CodeQL: `.github/workflows/codeql.yml` says "Uploads are rejected while the
  repository's CodeQL default setup is still enabled — switch it off after merging
  this file". Turning it off is a repository-settings change, which belongs to the
  operator.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (if isolated, replace this prefix with your worktree root everywhere). Branch: ci/migration-numbers from origin/main.
Read first: .github/workflows/swarmery-ci.yml; tools/swarmery/scripts/check-landing-gates.sh (style: header comment, set -uo pipefail, path resolution); tools/swarmery/internal/store/migrate.go (collision check); scripts/tests/check-plugin-versions.test.sh (fixture-repo test style); scripts/tests/run-suites.sh.

Tasks:
1. Write tools/swarmery/scripts/check-migration-numbers.sh per this doc.
2. Write scripts/tests/check-migration-numbers.test.sh (5 cases).
3. Wire the CI step (pull_request only, fetch-depth 0, fetch origin main).
4. Run the verify commands; also run the script against your own branch: `bash tools/swarmery/scripts/check-migration-numbers.sh --base origin/main` must print ✓ (no migrations added).

Verify (file-backed):
- bash /Volumes/Work/swarmery/scripts/tests/check-migration-numbers.test.sh
- shellcheck /Volumes/Work/swarmery/tools/swarmery/scripts/check-migration-numbers.sh
- bash /Volumes/Work/swarmery/tools/swarmery/scripts/check-migration-numbers.sh --base origin/main
- actionlint /Volumes/Work/swarmery/.github/workflows/swarmery-ci.yml   (if actionlint is not installed, write "actionlint unavailable" in the report; never substitute an inline interpreter one-liner)

Do NOT: change codeql.yml or repository settings; touch existing migrations; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc (the path your execution contract gave you). The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: neither tick nor perform them (no push, no PR, no production access); report done once every other criterion is ticked. After reading the code and before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`. When the last executable criterion is ticked, fill `## Completion Report` (≤50 lines) incl. the three mandatory fields Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty (exact wording: workspace-plans/resources/plan-format.md).

Report back: test output, the CI diff.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `bash /Volumes/Work/swarmery/scripts/tests/check-migration-numbers.test.sh` exits 0 with all 5 cases reported
- [x] `shellcheck /Volumes/Work/swarmery/tools/swarmery/scripts/check-migration-numbers.sh` is clean
- [x] `grep -n "check-migration-numbers.sh --base origin/main" /Volumes/Work/swarmery/.github/workflows/swarmery-ci.yml` matches inside a `pull_request`-gated step, and the checkout step has `fetch-depth: 0`
- [x] [LAND] PR for ci/migration-numbers merged into main with swarmery-ci green (the new step ran and printed ✓) — #595 → main 9391a967 (2026-10-19T12:50Z); PR swarmery-ci run 39253293521 success, step "Migration numbers above main's" printed `✓ migrations: 0 added, all above 0118`; main swarmery-ci run 39255138695 success.
- [x] [MANUAL] CodeQL default setup disabled for the repo (Settings → Code security → CodeQL → Default → Disable, or `gh api -X PATCH repos/atretyak1985/swarmery/code-scanning/default-setup -f state=not-configured`) — verified 2026-10-19: `gh api repos/atretyak1985/swarmery/code-scanning/default-setup --jq .state` → `not-configured` (already off since the flaky-tests plan).
- [x] [MANUAL] The next `CodeQL` workflow run on main uploads SARIF for all four languages (run green) — CodeQL run 39255138610 on 9391a967: Analyze (actions), (go), (javascript-typescript), (python) all success.

## Notes

The executor writes no SARIF or CodeQL changes.

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T16:00:00Z
areas: [tools/swarmery/scripts, scripts/tests, .github/workflows]
files: [tools/swarmery/scripts/check-migration-numbers.sh, scripts/tests/check-migration-numbers.test.sh, .github/workflows/swarmery-ci.yml]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["shallow clone merge-base", "bash 3.2 portability"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-19T17:10:00Z
areas: [tools/swarmery/scripts, scripts/tests, .github/workflows]
files: [tools/swarmery/scripts/check-migration-numbers.sh, scripts/tests/check-migration-numbers.test.sh, .github/workflows/swarmery-ci.yml]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["pull_request checkout is the merge commit: merge-base must come from full history (fetch-depth 0)", "leading-zero numbers read as octal in bash arithmetic (need 10#)", "fixture repos inheriting global git hooks/signing", "run-suites.sh discovers by glob — no registration needed"]
confidence: 0.85
```

## Completion Report

**Shipped** on branch `ci/migration-numbers` (base origin/main `4e7b23e9`, not pushed):
`70b26d7d` ci(swarmery): check store migration numbers sit above main's highest;
`0cf543b0` ci(swarmery): run the migration-number check on pull requests.

- `tools/swarmery/scripts/check-migration-numbers.sh` (new, +x) — `[--base <ref>]`, default
  `origin/main`. Repo root via `git rev-parse --show-toplevel`, every git call `git -C <root>`, so it
  runs from any cwd in the checkout. Fails (exit 1) on an added `*.sql` numbered ≤ base max, on a
  number appearing twice in HEAD's tree, and on an added `.sql` without an `NNNN_` prefix. Exit 2 on
  usage error, non-git cwd, unresolvable base, or no merge-base. Numbers parsed as `10#NNNN` (no
  octal). Bash 3.2 safe: no mapfile, no associative arrays.
- `scripts/tests/check-migration-numbers.test.sh` (new) — fixture repos (`main` = 0001, 0003; a
  `feature` branch on top), git isolated from global hooks/signing. The 5 required cases plus:
  run from `tools/swarmery` (CI's cwd), unresolvable base → 2, usage error → 2.
  `scripts/tests/run-suites.sh` and ci.yml's "Shell tests" both glob `scripts/tests/*.test.sh`,
  so no registration was needed.
- `.github/workflows/swarmery-ci.yml` job `build`: checkout gets `fetch-depth: 0`; new step
  "Migration numbers above main's" (`if: github.event_name == 'pull_request'`) fetches main and runs
  `bash scripts/check-migration-numbers.sh --base origin/main` (relative to the workflow default
  `working-directory: tools/swarmery`). Path filters unchanged (migrations sit under `tools/swarmery/**`).

**Verification**
- `bash scripts/tests/check-migration-numbers.test.sh` → `8 passed, 0 failed`, exit 0 (bash 5 and with
  only /bin/bash 3.2 on PATH)
- `shellcheck` on the script and on the test → clean, exit 0
- `bash tools/swarmery/scripts/check-migration-numbers.sh --base origin/main` → `✓ migrations: 0 added, all above 0118`
- `bash scripts/tests/run-suites.sh` → `40 passed, 0 failed`; `scan-flavor.sh` → `✓ clean`
- `actionlint` → actionlint unavailable (not installed); the acceptance grep matches line 58 inside the gated step, `fetch-depth: 0` on line 49

**Deviations**
- The fetch uses an explicit refspec (`git fetch --no-tags origin +refs/heads/main:refs/remotes/origin/main`)
  instead of `git fetch --no-tags origin main`, so `origin/main` updates whatever refspec checkout configured.
- The diff uses `--no-renames` with `--diff-filter=A`, so a renumbered (renamed) file is checked as an add.
- Extra failure: an added `.sql` without an `NNNN_` prefix (store.Migrate would refuse it at start).

**Not done (not the executor's):** [LAND] PR + green CI; [MANUAL] CodeQL default setup off and the next CodeQL run green. codeql.yml untouched.

**Blocked calls:** two Bash calls refused by the worktree guard (`bash --version` / `bash -c` with a restricted PATH, to print the bash version); the 3.2 run itself went through.
**Delegation cost:** none — leaf executor, no subagents.
**What would have made this cheaper:** a note in the phase doc that ci.yml and run-suites.sh both discover `scripts/tests/*.test.sh` by glob, which the doc half-said and the dispatch re-asked.

**Landing (orchestrator, 2026-10-19):** re-verified in a clean worktree at `0cf543b0` (test 8/0, shellcheck clean, script ✓, root gates green: 40/40 suites). Pushed `ci/migration-numbers`; PR https://github.com/atretyak1985/swarmery/pull/595 (base main) awaits the operator's merge.

### Landing
Merged by the operator 2026-10-19T12:50Z as #595 → main `9391a967`. Main runs on that commit: swarmery-ci 39255138695 success, CodeQL 39255138610 success on all four languages. CodeQL default setup confirmed `not-configured`. Phase Done.
