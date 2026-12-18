# Phase 3 — Daemon parity test against the canonical list
Status: Done
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/prod-deploy-ask-p3-parity` off `main` · **Depends on:** phase 2, sibling `needs-you-queue` phase 2 (merged on `main`) · **Estimate:** 1–2 h

## Goal

The daemon's `approvals.DefaultProdDeployPatterns` and the hook's `plugins/core/hooks/lib/prod-deploy-patterns.txt` cannot drift, and the Go matcher agrees with the bash matcher on every row of the shared `cases.tsv` — enforced by a Go test that runs in `swarmery-ci`.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/approvals/prodguard_parity_test.go`
- Modify `tools/swarmery/internal/approvals/prodguard.go` only if the lists differ (align Go to the txt file, which is canonical)

## Implementation Details

Precondition (stop and report if false): `git -C /Volumes/Work/swarmery show main:tools/swarmery/internal/approvals/prodguard.go` succeeds and declares `DefaultProdDeployPatterns` and `(*ProdGuard).Match`. If sibling phase 2 has not merged, this phase is **blocked** — do not create `prodguard.go` here.

`prodguard_parity_test.go` (package `approvals`):
- `repoRoot(t)`: from the test's working dir (`tools/swarmery/internal/approvals`) walk up to the dir containing `.claude-plugin/marketplace.json`; `t.Skip` with a clear message only when not found (out-of-tree builds), never silently pass.
- `TestProdDeployDefaultsMatchHookList`: read `plugins/core/hooks/lib/prod-deploy-patterns.txt`, drop blank and `#` lines, trim, compare as ordered slices with `DefaultProdDeployPatterns`; on mismatch print both lists and the instruction "edit both files together".
- `TestProdDeployCasesParity`: read `scripts/tests/fixtures/prod-deploy-patterns/cases.tsv`; for each row build `json.RawMessage` `{"command": <row>}` (via `json.Marshal`), call `NewProdGuard(nil)` then `.Match("", "Bash", in)` with an empty project dir (defaults only); assert `match == (expect == "ask")`, with the row number in the failure.
- Every default pattern parses with `ParseRulePattern` (`rules.go`).

## Copy-paste Agent Prompt

```
You are executing phase 3 of the prod-deploy-pretooluse-ask plan in /Volumes/Work/swarmery (Go module tools/swarmery).
Worktree: git -C /Volumes/Work/swarmery worktree add ../swarmery-pda-p3 -b feat/prod-deploy-ask-p3-parity main

PRECONDITION: git -C /Volumes/Work/swarmery show main:tools/swarmery/internal/approvals/prodguard.go must succeed.
If it fails, STOP: tick nothing, write "blocked: sibling needs-you-queue phase 2 not merged" in the Completion Report.

READ FIRST: /Volumes/Work/swarmery-pda-p3/tools/swarmery/internal/approvals/prodguard.go and prodguard_test.go,
/Volumes/Work/swarmery-pda-p3/tools/swarmery/internal/approvals/rules.go,
/Volumes/Work/swarmery-pda-p3/plugins/core/hooks/lib/prod-deploy-patterns.txt,
/Volumes/Work/swarmery-pda-p3/scripts/tests/fixtures/prod-deploy-patterns/cases.tsv. Design: this doc.

TASKS
1. Write prodguard_parity_test.go with the three checks in Implementation Details.
2. Run it. If the list test fails, align Go DefaultProdDeployPatterns to the txt file (txt is canonical). If a
   cases row disagrees, decide which matcher is wrong against rules.go globMatch semantics; fix the bash hook
   (plugins/core/hooks/prod-deploy-guard.sh) if bash is wrong, and rerun its test too.
3. Prove the drift test bites: temporarily append a line to the txt file, confirm the test fails, revert.

DO NOT: create prodguard.go or reimplement the sibling plan's daemon work; change the pattern grammar; edit
cases.tsv expectations to make a failing row pass without fixing the matcher that is wrong.

VERIFY:
  go -C /Volumes/Work/swarmery-pda-p3/tools/swarmery test ./internal/approvals -run 'ProdDeploy'
  make -C /Volumes/Work/swarmery-pda-p3/tools/swarmery test
  bash /Volumes/Work/swarmery-pda-p3/scripts/tests/prod-deploy-guard.test.sh

TICK CONTRACT: flip `Status:` to `In progress` at start; add a `kind: posterior` block in `## Forecast` before
your first edit; tick each satisfied Acceptance Criteria box in THIS doc immediately after its verification
passes (one edit per task, never batched); when the last box is ticked fill `## Completion Report` (≤50 lines)
incl. "Where reality diverged" if needed and the mandatory **Blocked calls**, **Delegation cost**, **What would
have made this cheaper** fields (exact wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, whether lists or matchers had to be aligned (and which side changed), drift-test proof.
Conventional commits (test(swarmery): …); no push/PR unless told.
```

## Dependencies

Phase 2 (txt list + cases.tsv on `main`) and sibling plan `needs-you-queue` phase 2 merged.

## Acceptance Criteria

- [x] `git -C /Volumes/Work/swarmery show main:tools/swarmery/internal/approvals/prodguard.go` exits 0 (precondition held).
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/approvals -run TestProdDeployDefaultsMatchHookList -v` passes and its output does not contain `SKIP`.
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/approvals -run TestProdDeployCasesParity -v` passes over every `cases.tsv` row.
- [x] Completion Report shows the drift test failing on a temporary extra txt line (pasted output) and passing after revert.
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0 and `bash /Volumes/Work/swarmery/scripts/tests/prod-deploy-guard.test.sh` exits 0.

## Notes

Memory note: `planrun TestHealStale` may hang `make test` locally (pre-existing); if so, run `go test ./internal/approvals ./internal/api` and record the hang as a deviation rather than skipping the gate silently.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T14:00:00Z
areas: [internal/approvals]
files: [tools/swarmery/internal/approvals/prodguard_parity_test.go, tools/swarmery/internal/approvals/prodguard.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["sibling phase 2 not merged yet", "Go and bash disagree on a newline/escape row"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-06T00:00:00Z
areas: [internal/approvals]
files: [tools/swarmery/internal/approvals/prodguard_parity_test.go]
size_band: S
duration_band: 15-30m
outcome: done
risks: ["cases.tsv escape decoding diverges from the bash decode()", "make test flakes in untouched packages on a shared machine"]
confidence: 0.85
notes: "Lists already identical (7 entries, same order) at 90d84a61; prodguard.go needs no edit. bashInput helper already exists in prodguard_test.go and is reused."
```

## Completion Report

**Shipped** — `tools/swarmery/internal/approvals/prodguard_parity_test.go` (+154, tests only): `TestProdDeployDefaultsMatchHookList` (txt list == `DefaultProdDeployPatterns`, same order), `TestProdDeployDefaultsParse`, `TestProdDeployCasesParity` (every `cases.tsv` row through the real `NewProdGuard(nil).Match`). Plus `.github/workflows/swarmery-ci.yml`: the `push` and `pull_request` path filters now include `plugins/core/hooks/lib/prod-deploy-patterns.txt`, `plugins/core/hooks/prod-deploy-guard.sh` and `scripts/tests/fixtures/prod-deploy-patterns/**`. No change to `prodguard.go` or the hook — the lists already agreed (7 entries) and the matchers agree on all 30 rows. Branch `feat/prod-deploy-ask-p3-parity-agent` on main `90d84a61`. Commit and PR: pending operator approval.

**Verification**
- Precondition: `prodguard.go` exists on `origin/main` (local `main` ref is stale in this clone, so the literal `git show main:` fails until it is fast-forwarded).
- `go test ./internal/approvals -run ProdDeploy -v` → all PASS, no SKIP, "checked 30 fixture rows" (executor; controller re-ran `-run ProdDeploy` → ok).
- Drift proof — appended `Bash(*deploy*live*)` to the txt list:
  ```
  --- FAIL: TestProdDeployDefaultsMatchHookList (0.00s)
      prodguard_parity_test.go:116: prod-deploy pattern lists drifted — edit both files together (same content, same order)
        plugins/core/hooks/lib/prod-deploy-patterns.txt: ... Bash(*git push*prod*) / Bash(*deploy*live*)
        approvals.DefaultProdDeployPatterns (prodguard.go): ... Bash(*git push*prod*)
  FAIL	.../internal/approvals	0.334s
  ```
  Reverted → PASS. Also flipped `ls -la	none` → `ask`: `cases.tsv:49: command "ls -la": Go matcher says match=false, fixture expects ask` → FAIL; reverted → PASS.
- `bash scripts/tests/prod-deploy-guard.test.sh` → 95 passed, 0 failed. `make -C tools/swarmery test` → run 1 failed only in untouched load-flaky `toolproc`, `usage`; run 2 exit 0; `go vet` and `gofmt -l` clean.
- Review: first pass FAIL (P1 below), re-review PASS.

**Deviations**
- Extra `cases.tsv` flip check and a loud failure on malformed fixture rows.
- **Controller fix (review P1):** swarmery-ci only triggered on `tools/swarmery/**`, so a PR editing only the txt list or `cases.tsv` would have merged drift green and failed the next unrelated control-plane PR. The workflow file was outside the phase's file list; the goal ("enforced by a Go test that runs in swarmery-ci") cannot hold without it.

**Deferred** — the test `t.Skip`s outside a full repo checkout (no `.claude-plugin/marketplace.json` ancestor); a future sparse checkout would hide drift. swarmery-ci still ignores PRs into `dev` (pre-existing).

**Blocked calls**
- Executor: one `git -C <worktree> checkout` refused by the worktree guard; re-run without `-C`.
- Controller: none.

**Delegation cost**
- implementation-agent: ~5.1 min wall-clock.
- code-reviewer: ~0.7 min; re-review ~0.3 min.

**What would have made this cheaper** — the phase doc should have listed `.github/workflows/swarmery-ci.yml` among the files: a cross-module parity test needs the CI path filter to cover both modules.
