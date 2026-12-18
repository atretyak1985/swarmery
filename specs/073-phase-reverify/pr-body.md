# What changed

A plan phase that opts into grading and ends `unverified` (no verdict, or `inconclusive`) — or graded `fail` and fixed by hand — can now be graded again without a re-run: **Verify again** («Перевірити ще раз») on the Plans page runs the read-only verifier on the phase's existing run branch, diffed from the run's recorded start point, under the phase's own run slot. No executor, no reviewer, no change to `run_state`, checkboxes or commits. Backed by `POST /api/epics/{taskId}/phases/{phaseId}/verify` (202, or a coded refusal: `verify-off`, `criteria-open`, `no-run-branch`, `already-passed`, `already-running`, `plan-running`, `branch-busy`, `worktree-dirty`) and `canReverify` / `verifyRunning` on the phase JSON. Motivated by the 2026-10-18 incident where raising `SWARMERY_VERIFY_MAX_DIFF_FILES` could not reach two already-refused phases.

Closes #

## Surface

- [ ] `plugins/**` (marketplace) — semver bumped in the pack's `plugin.json`
- [x] `tools/swarmery/**` (control plane)
- [x] `scripts/`, `docs/`, `site/` or CI — `site/index.html`, `site/uk/index.html` (REST route count 241 → 242, via `apply-counts.sh`)
- [ ] `overlays/` (consumer-facing schema — a breaking change here breaks every project)

## Gates

Run on the branch tip (`9847e23d`) on 2026-10-18.

```text
bash scripts/scan-flavor.sh                 → ✓ clean — no project/domain tokens remain
bash scripts/docgen/apply-counts.sh --check → exit 0 (after `apply-counts.sh` wrote site/index.html, site/uk/index.html: REST routes 241 -> 242)
bash scripts/docgen/check-coverage.sh       → checked=111 documented=111 problems=0
bash scripts/validate-agent-refs.sh         → checked=26 problems=0
for t in scripts/tests/*.test.sh; …         → pass=34 fail=0
```

Control-plane changes only — `cd tools/swarmery && make build && make test`:

```text
make build (run as copy-docs copy-probe + `npm run build` + build-go; `npm ci` skipped
            because web/node_modules was lent from another checkout)
  web: lingui compile, tsc --noEmit, vite → ✓ built in 1.60s
  go:  go build -ldflags "-X …version.Build=swarmery-v0.2.1-234-g097feb38" -o swarmery ./cmd/swarmery → exit 0

env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE -u SWARMERY_ROUTE_PHASERUN make test
  go vet ./... → clean
  first run: FAIL internal/runcore TestStart_KillsDescendantTree ("descendant … survived the cancelled run")
             — load-flaky (load avg 20–86), untouched package
  re-run alone: ok internal/runcore 0.540s
  module re-run go test ./... → 108 packages ok, no FAIL
  (an earlier full run on a469733c: 108 ok, EXIT=0)

cd web && npm test
  Test Files 97 passed (97) / Tests 1018 passed (1018)   (run on 097feb38)
  later full runs under load: 1 unrelated, rotating failure (Memory / Health / Plans.deepLink);
  each passes alone (Memory 2/2, Health 29/29, Plans.deepLink 34/34)

coverage (new code): phaserun 87.4%, api 81.3%, worktree 84.8%
```

## Risk notes

- Each press can spend one full verifier run (opus, up to `SWARMERY_VERIFY_TIMEOUT_MIN`). Bounded by: `pass` is not re-gradable, the phase run slot + `verification_runs` single-flight, the tree-hash cache (an unchanged `fail` is free), no automatic retry.
- A crashed run's leftover worktree at the phase path is never graded with uncommitted work and never force-removed: dirty ⇒ `409 worktree-dirty`; clean ⇒ graded and kept. Untracked paths the worktree manager places itself (lent `node_modules`/`.venv`/`vendor` symlinks, copied `.claude` config) do not count as dirty (`worktree.ManagerPlacedPaths`).
- Known limits: `POST …/run/cancel` does not stop a re-verification (it runs to the verifier timeout); a renamed-doc phase (`run_branch ≠ swarm/phase-<id>`) shows the button but is refused `422 no-run-branch`.
- No migration, no new WS event, `verify.Service` unchanged.
- Rollback: revert the five commits; no schema or persisted-state change to undo.

## Screenshots

Not captured in the headless run — the live check (projectc phases 40367/40368 re-verified from the dashboard) follows `make install`.

## Checklist

- [x] Semver bumped for every plugin I touched (and `metadata.version` if `core` moved) — no plugin touched
- [x] No brand or domain tokens added under `plugins/**`
- [x] No new plan, spec or design doc committed under `tools/swarmery/docs/plan/`
- [x] Any routing or output-contract regression fixed here has a case in `evals/` — none fixed here
- [x] Conventional commit subject, one sentence
