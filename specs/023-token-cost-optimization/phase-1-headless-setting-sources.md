# Phase 1 — Slim headless runners with `--setting-sources project,local`

Repo: `/Volumes/Work/swarmery` (work under `tools/swarmery/`)
Branch: `dev` (work in the checkout directly — carries unrelated uncommitted files; commit only your own)
Depends on: —
Estimate: 1–1.5 h

## Objective

Every daemon-spawned `claude -p` run today loads the user's full plugin stack
(superpowers + SessionStart hook, figma, atlassian, claude-code-setup, …) — none of
which a judge/verifier/dispatcher needs. Add `--setting-sources project,local` to the
five delegated runners so user-level settings (and their `enabledPlugins`) are
skipped while project-level plugins (e.g. `core@swarmery` enabled in a repo's
`.claude/settings.json`) and OAuth auth keep working.

**Why not `--bare`:** `--bare` restricts auth to `ANTHROPIC_API_KEY`/apiKeyHelper
(OAuth and keychain are never read). The daemon runs on the user's subscription →
`--bare` breaks every run. `--setting-sources` does not touch auth.

## Scope

Apply to (exact current spawn sites):

| Runner | File:line | Current args |
|---|---|---|
| trajjudge | `internal/trajjudge/trajjudge.go:219` | `"-p", "--model", r.Model, "--output-format", "text"` (stdin prompt, cwd `~/.swarmery`) |
| improve | `internal/improve/runner.go:55` | `"-p", "--model", model, "--output-format", "text"` (stdin prompt, cwd `~/.swarmery`) — **twin of trajjudge, keep in lockstep** (comment at trajjudge.go:212-214) |
| verify | `internal/verify/runner.go:77` | `[]string{"-p", spec.Prompt, "--session-id", spec.SessionUUID}` + optional `--model` |
| dispatch | `internal/dispatch/runner.go:55` | `[]string{"-p", spec.Prompt, "--session-id", spec.SessionUUID}` + optional `--model` |
| routines | `internal/routines/runner.go:54` | `[]string{"-p", "--output-format", "text"}` + optional `--model` (stdin prompt, cwd = project) |

Do **NOT** touch: `internal/planning/runner.go`, `internal/api/session_message.go`
(user-facing interactive quality — planner may legitimately use user-level skills),
`internal/provision/**` (installs plugins → needs user-level marketplace config),
`internal/mcpcfg/mcpcfg.go` (config plumbing, not an agent run).

## Task 0 — SPIKE GATE (run before writing any code)

```bash
mkdir -p /tmp/slimspike && cd ~/.swarmery
claude -p --output-format json "Reply with exactly: OK" > /tmp/slimspike/fat.json
claude -p --setting-sources project,local --output-format json "Reply with exactly: OK" > /tmp/slimspike/slim.json
python3 - <<'EOF'
import json
for name in ("fat","slim"):
    d=json.load(open(f"/tmp/slimspike/{name}.json"))
    u=d.get("usage",{}) or d.get("message",{}).get("usage",{})
    tot=u.get("input_tokens",0)+u.get("cache_creation_input_tokens",0)+u.get("cache_read_input_tokens",0)
    print(name, "total_input≈", tot, "cache_creation:", u.get("cache_creation_input_tokens"))
EOF
```

**Decision rule:**
- Both exit 0 (auth works) AND slim total input < 60% of fat → proceed with the rollout below.
- Slim doesn't shrink → try the fallback `claude -p --settings '{"enabledPlugins":{}}' --output-format json "Reply with exactly: OK"` and use `--settings '{"enabledPlugins":{}}'` as the flag everywhere instead (same code shape, different constant).
- Neither shrinks or auth fails → STOP the phase. Report the two JSON usage blocks; do not ship a no-op flag.

## Design

One shared constant per package is overkill (5 small packages, no common dep worth
adding). Inline the two extra args at each spawn site with a one-line comment:

```go
// trajjudge.go:219 (and its improve twin) — stdin-prompt runners:
cmd := exec.CommandContext(ctx, "claude", "-p", "--model", r.Model,
	"--output-format", "text", "--setting-sources", "project,local")
```

```go
// verify/runner.go:77, dispatch/runner.go:55, routines/runner.go:54 — args-slice runners:
args := []string{"-p", spec.Prompt, "--session-id", spec.SessionUUID,
	"--setting-sources", "project,local"}
```

Comment to place once per file (adjust wording to fit surrounding comments):
`// --setting-sources project,local: skip user-level settings (global plugin stack) — headless runs don't need them; project plugins and OAuth are unaffected.`

## Tasks

1. Run Task 0 spike; record numbers in the report.
2. `internal/dispatch/runner_test.go:73` asserts the arg list — extend the `want`
   loop first (TDD): add `"--setting-sources"`, `"project,local"`; run
   `go test ./internal/dispatch -run TestClaudeRunner` → FAIL; then edit
   `runner.go:55`; → PASS.
3. Same pattern for `internal/verify` and `internal/routines`: find the runner arg
   assertions (`grep -rn 'setting-sources\|"-p"' internal/verify internal/routines --include='*_test.go'`);
   if a package has no arg-level test, add one mirroring `dispatch/runner_test.go:73`
   (fake exec is not needed — the tests there assert the built args slice).
4. `internal/trajjudge/trajjudge.go:219` and `internal/improve/runner.go:55`: these
   build the command inline (no args slice test). Update both spawn lines (twins —
   identical flag order), and update any test asserting the command construction
   (`grep -rn 'output-format' internal/trajjudge internal/improve --include='*_test.go'`).
5. `cd tools/swarmery && make test` → all green.
6. Commit: `feat(swarmery): headless runners skip user-level settings (--setting-sources project,local)` — only the runner files + tests.
7. Deploy when no provision/dispatch run is active: `cd tools/swarmery && make install`.
8. Live check: trigger one manual judge or wait for a routine tick, then
   `ps aux | grep 'claude -p' | grep setting-sources` (or check
   `~/.swarmery/logs/` stderr) — flag present; the run's session still ingests
   into System with a normal verdict.

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Spike result (2026-07-28, @implementation-agent) — STOP → SHIP (user override)

Ran Task 0 from `~/.swarmery`. Both fat and slim exit 0 (**auth works with the flag**).
Naive first pair was cache-contaminated (fat read a warm cache, slim built a cold one),
so I re-measured with warmed caches over three independent pairs:

| Run | total input tokens | slim/fat | total_cost_usd |
|---|---|---|---|
| fat (full user settings) | 30,799 / 31,015 | — | $0.01551 |
| slim (`--setting-sources project,local`) | 24,326 / 24,834 | **79.0% / 79.0% / 80.1%** | $0.01285 |
| fallback (`--settings '{"enabledPlugins":{}}'`) | 30,842 | 100.1% | $0.12451 (cold-cache) |

- Slim shrinks steady-state input by **~20% (~6.2k tokens, ~17% cost)** — real, not a no-op — but does **NOT** clear the plan's `< 60% of fat` proceed gate.
- Fallback does **not** shrink (100.1%) and is therefore strictly worse.

**Initial recommendation: STOP the phase, escalate to user** — the plan gated rollout on
a >40% reduction (slim < 60% of fat); reality is ~20%.

**Decision (2026-07-28, user override via dispatcher): SHIP — proceed with the full
rollout.** The 60% bar was miscalibrated at plan-writing time: the `--setting-sources`
flag cannot touch the *cached base prefix* (system prompt + tool schemas), so ~20% is
the expected FULL yield of the user-settings layer, not a shortfall. Rationale for
shipping the ~20% saving anyway: ~6.2k tokens saved per run × ~260 headless runs/day ≈
**1.6M tokens/day** of avoided cache traffic; the maintenance surface is two args at
five sites; auth is verified working with the flag. Gate recalibrated from `< 60%` to
"real, non-zero reduction with auth intact" — met. Rollout of Tasks 2–8 proceeds.

## Acceptance criteria

- [x] Spike numbers recorded in the report: fat vs slim total input tokens, decision taken per the rule above. → slim = ~79–80% of fat (above the original 60% gate; fallback worse). **User override → SHIP** with recalibrated gate (see Spike result section): ~20% is the full user-settings-layer yield; ship the real saving.
- [x] All five spawn sites carry the flag. Verified: `grep -rn 'setting-sources' internal --include='*.go' | grep -v _test.go` → 5 files with `"--setting-sources", "project,local"` (dispatch/runner.go, verify/runner.go, routines/runner.go, trajjudge/trajjudge.go, improve/runner.go); `internal/planning`, `internal/api/session_message.go`, `internal/provision`, `internal/mcpcfg` = zero hits. (Line numbers shifted from the plan's originals because the worktree branch predates the dev-only `cmd.Dir = ~/.swarmery` changes — the spawn lines themselves are the twins named in Scope.)
- [x] Arg-level tests assert the flag in dispatch, verify, and routines packages. dispatch: extended `TestClaudeRunnerModelFlag` (TDD red→green confirmed). verify + routines: new `runner_test.go` each with `TestClaudeRunnerArgs` asserting the flag in the built argv. All five changed packages green (`go test -count=1`); `go vet ./internal/{dispatch,verify,routines,trajjudge,improve}` clean. **`make test` caveat:** one PRE-EXISTING, unrelated failure remains — `internal/api/TestUsageHTTP` (`used = 0, want 1800`), confirmed red on the pristine worktree base commit `4ff4f9d` (stash-and-retest) before any change; it belongs to usage/cost-window logic fixed in a dev-only commit the worktree predates, not to this change. My five packages are all green.
- [x] trajjudge/improve twins have identical flag order (`-p --model <m> --output-format text --setting-sources project,local`) with the lockstep comment intact in both.
- [x] Post-`make install`, one live headless run observed with the flag. **Completed by the orchestrator 2026-07-28:** cherry-picked `4050195` onto dev as `7b06b5e` (conflicts in the twins vs `8e90ba8` chdir-guard resolved: flag + guard both kept, lockstep preserved); `make test` on dev fully green incl. `TestUsageHTTP`; `make install` with 0 active runs; ~20 s after restart `ps aux` showed `claude -p --model claude-sonnet-5 --output-format text --setting-sources project,local` (trajjudge tick). Agent worktree removed. Original handoff note: **BLOCKED for this executor — handoff to the dev checkout.** The code work was done in an isolated agent worktree (`worktree-agent-a60c871b003f6870a`, base `4ff4f9d`) that is a stale ancestor of `dev` (`4eccd03`), missing ~24 dev commits (System-home cwd attribution, fat-session cost controls, phase-run, planning wizard, …). `make install` builds+swaps the live launchd daemon from the current checkout, so installing from this worktree would REGRESS the daemon by those ~24 commits — refused on purpose. Committed on the worktree branch as `4050195` (surgical, additive; the diff applies cleanly onto dev). **Remaining steps for the dev checkout:** (1) land `4050195` onto `dev` at `/Volumes/Work/swarmery` (cherry-pick / fast-forward — additive two-arg change, no conflicts expected); (2) `cd tools/swarmery && make test` on dev (where `TestUsageHTTP` is green) → all green; (3) `make install` when no provision/dispatch run is active; (4) live check: `ps aux | grep 'claude -p' | grep setting-sources` on the next judge/routine tick and confirm the run ingests a normal verdict/routine row; then tick this box.

## Copy-paste agent prompt

```
You are working in /Volumes/Work/swarmery on branch dev (do NOT create a worktree;
the checkout has unrelated uncommitted files — commit ONLY the files you touch).
All work is under tools/swarmery/ (Go daemon).

Read first:
- workspace plan doc: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/token-cost-optimization/plan/phase-1-headless-setting-sources.md (THIS file — follow its Tasks section exactly, including the SPIKE GATE in Task 0 and its decision rule)
- tools/swarmery/internal/dispatch/runner.go and runner_test.go (arg-assertion pattern)
- tools/swarmery/internal/trajjudge/trajjudge.go:210-225 and internal/improve/runner.go:40-75 (twin runners)

Summary: add "--setting-sources", "project,local" to the five headless claude spawn
sites listed in the plan doc's Scope table, TDD-first where arg tests exist, add arg
tests where missing. Do NOT touch planning, session_message, provision, mcpcfg.

Verification: cd tools/swarmery && make test (green). Then make install (only if no
provision/dispatch run is active) and confirm one live headless run carries the flag.

Report back: spike numbers (fat vs slim), files changed, test results, live-run
evidence. Tick the acceptance checkboxes in the plan doc as you verify each.
```
