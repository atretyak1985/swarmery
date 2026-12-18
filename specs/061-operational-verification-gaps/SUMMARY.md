# SUMMARY — operational verification gaps

## Objective

Close four gaps found by checking three "Claude's Corner" issues (2026-09-08, 09-27, 09-29) against swarmery. All four articles make the same point: judge a run by checks outside the model, not by the model's own account.

## What shipped

| Phase | What | Branch | Commit(s) | PR |
|---|---|---|---|---|
| 1 | The handoff brief ends with a recorded repo anchor (HEAD, branch, dirty paths); the prompt gains Non-goals and Open risks | `feat/handoff-anchors` | `68a98ffe` | #422 |
| 2 | Quota admission gate: dispatch holds the card with an amber "waiting on quota"; planrun and phaserun return 429 `low_quota`; floor 10%, fails open | `feat/quota-admission-gate` | `71859fa1` | #423 |
| 3 | Frozen bench `evals/bench/`: 5 tasks, deterministic checks, isolated `claude -p`, selftest, compare.py | `feat/frozen-bench` | `17151161` | #424 |
| 4 | `modeleval --bench-candidate/--bench-baseline`; the bench is the primary gate signal | `feat/frozen-bench` | `830f1ca2` | #424 |
| 5 | `GET /api/files/contention` and a Sessions banner for files edited by two or more live sessions | `feat/file-contention` | `f6f58bc1`, `83219192` (site count) | #425 |
| 6 | Quality gate: rebase onto `fe625046`, gates on all branches, PRs opened | — | — | — |

The SHAs are post-rebase. The pre-rebase SHAs in the phase reports differ.

## Verification

- `go vet` is clean on all 4 branches. The web build, biome lint, scan-flavor, validate-agent-refs, check-coverage and apply-counts `--check` pass on all 4. On D, apply-counts passed only after the route count was regenerated.
- `go test ./... -skip TestHealStale` passes on A and C. On B and D the only failure is `internal/toolproc TestProcessExitBecomesFailed`, which times out under full-suite load. Neither branch touches that package, and the test passes when re-run alone. This is pre-existing flakiness.
- `evals/bench/selftest.sh`: OK. The reference stub passes 5/5, the no-op stub 0/5, and the hang, error, missing-binary and 7 edge cases all behave as intended.
- Each phase had an independent `@core:code-reviewer` pass. Phases 2, 3 and 5 needed one fix round each; phases 1 and 4 were clean on the first review.

## Follow-ups

1. **[MANUAL] First real bench baseline:** `evals/bench/run.sh /tmp/opus-high.json claude-opus-5-5 high`. Run b04 with `BENCH_KEEP=1` to confirm that a real `claude -p` writes nothing into the workdir.
2. **Post-merge `make install`** of the daemon. Then check live:
   - two sessions editing one file show up in `/api/files/contention`;
   - with `SWARMERY_QUOTA_FLOOR=99`, a plan run returns 429 and a board card shows the amber wait.
3. `githead.Resolve` cannot read branch-checked-out worktrees, so staleness info is silently dropped in `archmap/freshness.go`, `api/tools_dash.go`, `api/architecture_blast.go` and `provision/actions.go`. Fix: read refs from the `commondir`.
4. `internal/toolproc TestProcessExitBecomesFailed` is flaky under load (seen on 2 of 4 branches in one gate run).
5. `scripts/tests/accounts-preflight.test.sh` failed once in the loop but passes alone.
6. The comment in migration 0077 does not list the `dispatch` engine.
7. Bench hardening:
   - require `--- PASS:` in b01 and b03, to close the `init()`+`os.Exit(0)` route;
   - make b02's jq detection aware of string literals.
