# What changed

A phase verdict and «Verify again» now survive a phase re-key: an archived plan or a renamed phase doc. Before this change there were two problems. A verdict that landed after the re-key stamped the vanished row id and was lost. A re-keyed row, whose carried `run_branch` is `swarm/phase-<old id>`, could never be re-verified (`422 no-run-branch`).

- **Stamp fallback.** `VerifyPhase` now stamps through `stampPhaseVerdict`. It stamps by id first. When that row is gone, it stamps the single row of the same `workspace_task_id` that carries the graded run branch. It stamps nothing and logs a warning when there are zero matches, two matches, or no branch.
- **Re-verify admission.** `AdmitReverify` now derives the worktree task name from `run_branch` (`runcore.PhaseTaskNameFromBranch`, `swarm/phase-<digits>` only) instead of from the current id. It refuses with `409 branch-busy` when another row claims the same branch. The run slot stays keyed on the current phase id. A branch-keyed in-flight claim was added next to it. Without it, if a re-key happened while a re-verification was grading, a second «Verify again» on the successor would be admitted onto the same checkout, and the first run would remove that checkout under the second.
- **Docs.** The en and uk guides each gain one sentence.

This is a follow-up to #554 / #566. It fixes the 2026-10-18 incident, in which archived phases 40634/40635 kept `inconclusive` and refused «Verify again».

Closes #

## Surface

- [ ] `plugins/**` (marketplace) — semver bumped in the pack's `plugin.json`
- [x] `tools/swarmery/**` (control plane)
- [ ] `scripts/`, `docs/`, `site/` or CI
- [ ] `overlays/` (consumer-facing schema — a breaking change here breaks every project)

## Gates

Paste the real output. "Should pass" is not output. See
[CONTRIBUTING.md](../blob/main/CONTRIBUTING.md) for the full list and the commands.

```text
bash scripts/scan-flavor.sh                 → ✓ clean — no project/domain tokens remain (exit 0)
bash scripts/docgen/apply-counts.sh --check → (no output) exit 0
bash scripts/docgen/check-coverage.sh       → checked=111 documented=111 problems=0 (exit 0)
bash scripts/validate-agent-refs.sh         → checked=26 problems=0 (exit 0)
for t in scripts/tests/*.test.sh; …         → pass=34 fail=1 (accounts-preflight.test.sh, under host load ~76);
                                              re-run alone: "accounts-preflight: 35 passed, 0 failed"
```

Control-plane changes only — `cd tools/swarmery && make build && make test`:

```text
make build  (copy-docs + copy-probe + `npm run build` [tsc + vite] + build-go; npm ci skipped — headless run, no installs)
  go build … -o swarmery ./cmd/swarmery  → ./swarmery version: 0.2.1-245-gfcd157da

make test (env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE -u SWARMERY_ROUTE_PHASERUN)
  go vet ./...  → clean
  go test ./... → 102 ok; 7 FAIL under host load avg ~76:
    api, dispatch, ingest, phaserun, planning, store → "panic: test timed out after 10m0s" (default go test timeout)
    sysscan → mods_test.go timing assertions (TestScanNeverWaitsOnModsPass "Scan took 4.1s … want < 1s", …)
  re-run of the 7 alone (go test -p 2 -count=1 -timeout 30m), load ~24:
    ok internal/api        568.244s
    ok internal/dispatch    96.429s
    ok internal/ingest      78.108s
    ok internal/phaserun   228.963s
    ok internal/planning    46.347s
    ok internal/store       68.067s
    ok internal/sysscan     19.453s

after the race-fix commit 84cb8c37 (phaserun + api re-run):
  gofmt -l → empty; go vet ./internal/phaserun/... → clean
  ok internal/phaserun 1069.966s   (load ~40)
  ok internal/api        43.236s   (-run Reverify)
  red check: with the branch claim disabled, TestReverifyRefusesTheSuccessorOfARowReKeyedDuringGrading
    FAILs ("a re-verification of the re-keyed successor was admitted while the first one still graded its branch")
```

## Risk notes

- **Base.** The branch was cut from `ff76d199`, which predates #566, #569 and #570 on `main`. Rebase it (or merge `main` into it) before landing.
  - #566's `reverify.go` hunks (Eligibility LandOpen/ManualOpen) do not overlap this diff.
  - #569 gofmt'd three phaserun test files that this base still flags.
  - Re-run `make test` after the rebase.
- **Ownership check scope.** The ownership check (`409 branch-busy`) looks at every task, not one `workspace_task_id`. An orphaned duplicate row that still carries a phase's branch would block re-verifying that phase until it is removed. On the live DB, 40634 and 40635 each have 0 other owners.
- **Stamp writes.** The stamp fallback writes only when exactly one same-task row carries the graded branch, so it never writes outside a phase's lineage.
- **Rollback.** Revert the two commits. There is no migration and no schema change.
- **Follow-up.** `phase_reviews` is keyed by `phase_id` and is not in `runDerivedPhaseTables`, so a re-key still orphans a review recorded under the old id.

## Screenshots

None. There is no UI change: `canReverify` was already true for these rows, and only the admission and stamp paths changed.

## Checklist

- [x] Semver bumped for every plugin I touched (and `metadata.version` if `core` moved). No plugin was touched.
- [x] No brand or domain tokens added under `plugins/**`
- [x] No new plan, spec or design doc committed under `tools/swarmery/docs/plan/`
- [x] Any routing or output-contract regression fixed here has a case in `evals/`. Not applicable: this is not an agent routing or output-contract change.
- [x] Conventional commit subject, one sentence
