# Operational verification gaps — handoff anchors, quota gate, frozen bench, file contention

**Started:** 2026-09-29 · **Status:** archived

## Objective

Close four gaps found by checking three "Claude's Corner" issues (2026-09-08, 2026-09-27,
2026-09-29) against the code on 2026-09-29. Their shared thesis: trust comes from checks
outside the model (preserved inputs, recorded state, deterministic acceptance), not from
model preference. Most of that already exists in swarmery; these four places do not.

1. **Handoff brief loses its anchors.** `tools/swarmery/internal/handoff/handoff.go:328`
   (`promptTemplate`) asks for State / Files / Decisions / Next step / Verification. It has no
   non-goals or open risks/failed checks, and the brief records neither the git HEAD nor the
   uncommitted files. Those are left to the model to retell, or dropped.
2. **Nothing checks quota before starting a run.** `internal/quota/poller.go` stores headroom
   per account and `internal/quota/headroom.go` `Headroom()` reads it. Its only caller is
   `internal/acctops/switch.go:250`. `dispatch`, `planrun`, `phaserun` and `routines` never
   read it, so a night routine or a plan run can start near 0% and die mid-phase.
3. **The model/effort gate is not a controlled comparison.** `internal/modeleval/modeleval.go:83`
   `baseline()` compares a candidate's judged trajectories with a volume-weighted mean over
   *different* live work. `evals/sweep/run.sh` is single-turn and LLM-judged (promptfoo). There
   is no suite that runs on a fixed repo state with a fixed prompt and deterministic checks.
4. **Parallel sessions editing one checkout are invisible.** `file_changes`
   (`internal/store/migrations/0001_init.sql:145`) already records every edit per session, and
   `GET /api/files/sessions` (`internal/api/files.go:30`) does a reverse lookup. Nothing
   surfaces "two live sessions are editing the same file right now".

## Architecture decisions (grounded)

- **D1 — anchors are recorded, not generated.** The handoff anchor (HEAD sha, branch,
  uncommitted paths) is computed in Go and appended verbatim under a fixed heading after the
  model's output. It also goes into the digest, so the model can reason about it, but the file
  never depends on the model copying it correctly. HEAD comes from
  `internal/githead.Resolve(dir)`, which needs the repo ROOT, so walk up from `sessions.cwd`.
  Dirty paths come from `git -C <root> status --porcelain`.
- **D2 — the quota gate fails open.** Unknown headroom (never polled, stale, polling off)
  never blocks: it logs and admits. Only a *fresh* reading below the floor refuses.
  Floor: `SWARMERY_QUOTA_FLOOR` (percent, default `10`, `0` disables). Max age reuses the
  3×poll-interval rule now in `acctops.HeadroomMaxAge`, moved to `quota.MaxAge` so `runcore`
  does not import `acctops`.
- **D3 — one gate, three call sites.** Add `runcore.CheckQuota` (`internal/runcore/quota.go`,
  new). Dispatch treats `ErrLowQuota` like `ErrNoSlot` (task stays Todo and is retried on the
  next pass). `planrun` / `phaserun` `Start` return it, and the API renders it as 429 with
  `resetsAt`, the way `internal/api/runconflict.go` renders a full pool. Routines inherit the
  gate through the engines they call.
- **D4 — the bench lives in `evals/bench/`, next to `evals/sweep/`.** It runs on the
  subscription via `claude -p` (as the sweep does) and has no CI and no DB migration. Each
  task ships `repo/` (fixture), `prompt.md`, `check.sh` (deterministic) and `reference.patch`
  (known-good answer). A stub self-test proves every check passes the reference and fails the
  untouched fixture. That catches a check that cannot tell right from wrong.
- **D5 — the bench is the primary gate signal.** `swarmery modeleval` gains
  `--bench-candidate` / `--bench-baseline`. With both supplied, the bench decides pass/fail, a
  trajectory FAIL still fails, and a trajectory INCONCLUSIVE no longer blocks. The result goes
  into the existing `Detail`, so there is no migration.
- **D6 — contention is a view, not a lock.** New `GET /api/files/contention` shows paths that
  ≥2 non-finished sessions touched inside a window, rendered as a banner on the sessions view.
  No locking: the fleet already isolates headless runs in worktrees (different absolute paths),
  so a same-path hit means one shared checkout.

## Phase sequencing

| # | Phase | Doc | Depends on | Branch |
|---|-------|-----|------------|--------|
| 1 | Handoff anchors, non-goals, open risks | `phase-1-handoff-anchors.md` | — | `feat/handoff-anchors` |
| 2 | Quota admission gate | `phase-2-quota-admission-gate.md` | — | `feat/quota-admission-gate` |
| 3 | Frozen bench suite | `phase-3-frozen-bench-suite.md` | — | `feat/frozen-bench` |
| 4 | modeleval consumes the bench | `phase-4-modeleval-bench-signal.md` | 3 | `feat/frozen-bench` |
| 5 | File contention view | `phase-5-file-contention-view.md` | — | `feat/file-contention` |
| 6 | Quality gate | `phase-6-quality-gate.md` | 1, 2, 4, 5 | (all four) |

Phases 1, 2, 3 and 5 are independent and parallelizable. **Critical path: 3 → 4 → 6.**
Recommended order when run serially: 1 → 2 → 3 → 4 → 5 → 6 (cheapest wins first).

## Cross-cutting risks

- **Shared checkout.** The main checkout at `/Volumes/Work/swarmery` carries uncommitted,
  unrelated wordmark work (`web/src/App.tsx`, `WorkspaceShell.tsx`, `components/Wordmark.tsx`).
  Every phase works in its own worktree off `origin/main` and stages explicit paths only.
- **Local `make test` hangs** in `planrun` `TestHealStale` (pre-existing). Run targeted
  packages, and use `-skip TestHealStale` for full sweeps.
- **The web formatter is biome.** Never run `npx prettier` in `web/`: it breaks the glossary
  drift test.
- **Bench costs tokens.** The phase-3/4 self-tests use a stub instead of `claude`. A real bench
  run is `[MANUAL]` and the operator's call.
- **Quota key for the default account.** Confirm the key the poller writes for the default
  profile (`p.Accounts()` → `a.Key`) before mapping `Resolution.Account == ""` to it (phase 2).
- **`file_changes.file_path`** may be absolute or cwd-relative depending on the ingest path.
  Phase 5 must normalise before grouping.

## Definition of Done

- All phase acceptance criteria are ticked, and each phase has a filled Completion Report.
- `go -C /Volumes/Work/swarmery/tools/swarmery vet ./...` is clean. The touched packages' tests
  pass. `npm --prefix …/web run build` passes. `evals/bench/selftest.sh` exits 0.
- `bash scripts/scan-flavor.sh` reports `✓ clean`. shellcheck is clean on the new `.sh` files.
- One PR per branch, with the PR template filled and gate output pasted (the operator opens the PRs).
- `plan/SUMMARY.md` is written by phase 6.
