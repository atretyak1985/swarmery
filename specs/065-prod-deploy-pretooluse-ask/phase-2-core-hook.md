# Phase 2 — Core hook, canonical pattern list, behavioural tests
Status: Done
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/prod-deploy-ask-p2-core-hook` off `main` · **Depends on:** phase 1 · **Estimate:** 0.5 day

## Goal

`plugins/core/hooks/prod-deploy-guard.sh`, registered on PreToolUse `Bash`, prints a PreToolUse `ask` (or, per phase 1's mode table, `deny`) decision for commands matching the canonical prod-deploy list ∪ the project's `approvals.prodDeployPatterns`, prints nothing for non-matches, and never fails open.

## Files to Create / Files to Modify

- Create `plugins/core/hooks/prod-deploy-guard.sh` (executable)
- Create `plugins/core/hooks/lib/prod-deploy-patterns.txt` (canonical defaults)
- Create `scripts/tests/prod-deploy-guard.test.sh`
- Create `scripts/tests/fixtures/prod-deploy-patterns/cases.tsv` (shared with the Go parity test in phase 3)
- Modify `plugins/core/hooks/hooks.json` — add the hook as a second entry in the existing `"matcher": "Bash"` hooks array, after `bash-shape-guard.sh`

## Implementation Details

**Canonical list** `prod-deploy-patterns.txt` — seeded verbatim from the sibling plan (`../../needs-you-queue/plan/phase-2-prod-deploy-class.md`, `DefaultProdDeployPatterns`), one per line, `#` comments allowed:
```
Bash(*deploy*prod*)
Bash(*release*prod*)
Bash(terraform apply*)
Bash(*terraform*apply*prod*)
Bash(*kubectl*prod*)
Bash(*helm*upgrade*prod*)
Bash(*git push*prod*)
```
Bare `Bash(*--prod*)` / `Bash(*--production*)` are deliberately absent (operator decision 2026-10-06: they match `npm ci --production`). `cases.tsv` MUST carry `npm ci --production` and `yarn install --production` as `no-match` rows, and `acme-cli deploy --prod` as a `match` row.

If `tools/swarmery/internal/approvals/prodguard.go` already exists on `main` and its list differs, copy the Go list instead and say so in the Completion Report.

**Hook** — house style of `plugins/core/hooks/bash-shape-guard.sh` (`set -uo pipefail`, read stdin once, `jq` extraction, per-rule `rule_mode()`, `guard_log_file()` + `log_decision()` that can never change the decision). Output contract (from the hooks reference), exit 0 always:
```json
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask",
 "permissionDecisionReason":"Production deploy (matched Bash(*deploy*prod*)) — confirm it here in this terminal."}}
```
Flow:
1. `tool_name != Bash` or empty command → exit 0, no output.
2. Load defaults from `"$(dirname "$0")/lib/prod-deploy-patterns.txt"`. Missing/unreadable → **fail closed**: emit `ask` with reason "prod-deploy guard misconfigured: default pattern list missing" for every Bash call.
3. Extras: `${CLAUDE_PROJECT_DIR:-<payload .cwd>}/.claude/project.json` → `jq -r '.approvals.prodDeployPatterns[]? | strings'`. jq error (malformed JSON) → one stderr line, defaults only.
4. `jq` not on PATH → arg = the raw stdin payload text (fail-safe substring matching).
5. Match: parse `^([A-Za-z][A-Za-z0-9_-]*)(\((.+)\))?$`; tool must equal `Bash`; bare `Bash` matches all; lower-case inner and arg; escape `\ ? [ ]` in inner so only `*` is a wildcard; anchored `[[ "$arg" == $glob ]]`. Must equal Go `globMatch` (`tools/swarmery/internal/approvals/rules.go`) on every `cases.tsv` row. First match wins.
6. Decision = `decision_for_mode "$permission_mode" "$headless"` — a `case` table encoding phase 1's Completion Report "Mode table" (read `scripts/tests/fixtures/prod-deploy-ask/matrix.json`). Modes resolving to `deny` are rule `deny-fallback`, whose `rule_mode` starts at `warn`: in warn it logs `deny-fallback/warn` and still emits `ask`. Rule `ask` is `block` (enforced) from day one. Unknown mode → `ask`.
7. Log every match to `prod-deploy-guard.jsonl` (override `PROD_DEPLOY_GUARD_LOG`) with the same record shape as `bash-shape-guard.sh` (`ts, rule, decision, session, cwd, cmd` truncated to 200 chars).

**cases.tsv** — `command<TAB>expect` (`ask`|`none`), ≥20 rows: each default pattern hit; `NPM run DEPLOY:PROD` (case); `terraform plan` (none); `git push origin main` (none); `echo deploy && echo prod` (ask — documents breadth); a command containing a literal `?` and `[` (none unless `*` covers it); a two-line command with `prod` on line 2.

**Test** `scripts/tests/prod-deploy-guard.test.sh` — framework-free like `scripts/tests/protect-sensitive-files.test.sh` (`record`/`assert`, tally, non-zero exit on failure), hermetic (`CLAUDE_PROJECT_DIR` + `PROD_DEPLOY_GUARD_LOG` pointed at `mktemp -d`). Cases: every `cases.tsv` row; non-match → stdout empty; match → stdout parses with `jq -e '.hookSpecificOutput.permissionDecision=="ask"'`; project extra `Bash(*ship-it*)` → ask; malformed `project.json` → defaults still ask, extras ignored, exit 0; `approvals.prodDeployPatterns` with a non-string entry → ignored; non-Bash `tool_name` → no output; defaults file missing (copy hook to temp dir without `lib/`) → ask on `ls`; `PATH` without jq → `deploy --prod` still asks; each `permission_mode` row from the mode table → expected decision; log file gains one JSON line per match.

## Copy-paste Agent Prompt

```
You are executing phase 2 of the prod-deploy-pretooluse-ask plan in /Volumes/Work/swarmery.
Worktree: git -C /Volumes/Work/swarmery worktree add ../swarmery-pda-p2 -b feat/prod-deploy-ask-p2-core-hook main

READ FIRST: /Volumes/Work/swarmery/plugins/core/hooks/bash-shape-guard.sh (rule_mode, guard_log_file, log_decision),
/Volumes/Work/swarmery/plugins/core/hooks/hooks.json, /Volumes/Work/swarmery/scripts/tests/protect-sensitive-files.test.sh
(harness), /Volumes/Work/swarmery/tools/swarmery/internal/approvals/rules.go (ParseRulePattern, globMatch),
/Volumes/Work/swarmery/scripts/tests/fixtures/prod-deploy-ask/matrix.json and phase-1's Completion Report "Mode table"
(same plan dir), /Volumes/Work/swarmery/docs/NEUTRALITY.md. Design: this doc, Implementation Details.

TASKS
1. prod-deploy-patterns.txt + cases.tsv.
2. prod-deploy-guard.sh per the flow (steps 1–7). shellcheck clean at default severity.
3. Register in hooks.json under the existing "Bash" matcher, after bash-shape-guard.sh.
4. scripts/tests/prod-deploy-guard.test.sh with every case listed; run it.
5. Live smoke (no marketplace changes): claude --plugin-dir /Volumes/Work/swarmery-pda-p2/plugins/core in a scratch dir,
   ask it to run `echo deploy --prod`; confirm the native dialog appears. Record the result; [MANUAL] if non-interactive.

DO NOT: put brand/vendor/company tokens anywhere under plugins/**; change bash-shape-guard.sh; touch tools/swarmery
(phase 3); emit `allow` ever; let logging failures change the decision; bump plugin.json (phase 4).

VERIFY:
  bash /Volumes/Work/swarmery-pda-p2/scripts/tests/prod-deploy-guard.test.sh
  shellcheck /Volumes/Work/swarmery-pda-p2/plugins/core/hooks/prod-deploy-guard.sh
  python3 -m json.tool /Volumes/Work/swarmery-pda-p2/plugins/core/hooks/hooks.json
  bash /Volumes/Work/swarmery-pda-p2/scripts/tests/bash-shape-guard.test.sh
  bash /Volumes/Work/swarmery-pda-p2/scripts/scan-flavor.sh

TICK CONTRACT: flip `Status:` to `In progress` at start; add a `kind: posterior` block in `## Forecast` before
your first edit; tick each satisfied Acceptance Criteria box in THIS doc immediately after its verification
passes (one edit per task, never batched); when the last box is ticked fill `## Completion Report` (≤50 lines)
incl. "Where reality diverged" if needed and the mandatory **Blocked calls**, **Delegation cost**, **What would
have made this cheaper** fields (exact wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, final pattern list, the encoded mode table, test tally, live-smoke result.
Conventional commits (feat(core): …); no push/PR unless told.
```

## Dependencies

Phase 1 (mode table + headless detectability).

## Acceptance Criteria

- [x] `test -s /Volumes/Work/swarmery/plugins/core/hooks/lib/prod-deploy-patterns.txt` and `test -s /Volumes/Work/swarmery/scripts/tests/fixtures/prod-deploy-patterns/cases.tsv` (≥20 rows: `wc -l`).
- [x] `shellcheck /Volumes/Work/swarmery/plugins/core/hooks/prod-deploy-guard.sh` exits 0.
- [x] `grep -n prod-deploy-guard.sh /Volumes/Work/swarmery/plugins/core/hooks/hooks.json` matches inside the `Bash` matcher block and `python3 -m json.tool` on hooks.json exits 0.
- [x] `bash /Volumes/Work/swarmery/scripts/tests/prod-deploy-guard.test.sh` exits 0, covering: match → ask JSON, non-match → empty stdout, malformed project.json → defaults, missing defaults → ask, no jq → ask, mode table rows.
- [x] `grep -c '"allow"' /Volumes/Work/swarmery/plugins/core/hooks/prod-deploy-guard.sh` prints 0 (the hook can never emit `allow`).
- [x] `bash /Volumes/Work/swarmery/scripts/scan-flavor.sh` reports clean and `bash /Volumes/Work/swarmery/scripts/tests/bash-shape-guard.test.sh` still passes.
- [x] Completion Report records the live `--plugin-dir` smoke result (dialog shown: yes/no, or `[MANUAL] pending`).

## Notes

CI already runs every `scripts/tests/*.test.sh` (`.github/workflows/ci.yml:56`) and shellcheck `-S error` over `plugins/**`, so the new test is gated without workflow edits.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T14:00:00Z
areas: [plugins/core/hooks, scripts/tests]
files: [plugins/core/hooks/prod-deploy-guard.sh, plugins/core/hooks/lib/prod-deploy-patterns.txt, plugins/core/hooks/hooks.json, scripts/tests/prod-deploy-guard.test.sh, scripts/tests/fixtures/prod-deploy-patterns/cases.tsv]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["bash [[ == ]] glob differs from Go globMatch on newlines or escapes", "jq-less fallback over-matches on JSON payload keys"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-06T17:10:00Z
areas: [plugins/core/hooks, scripts/tests]
files: [plugins/core/hooks/prod-deploy-guard.sh, plugins/core/hooks/lib/prod-deploy-patterns.txt, plugins/core/hooks/hooks.json, scripts/tests/prod-deploy-guard.test.sh, scripts/tests/fixtures/prod-deploy-patterns/cases.tsv]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the hook runs under macOS /bin/bash 3.2: no ${x,,}, no mapfile — lower-casing must go through tr", "bash 5 [[ == ]] treats +( @( !( *( as extglob even with escaping of only \\ ? [ ], so a literal port of Go globMatch (split on *, quoted literal parts) is safer than an escaped glob", "/usr/bin/jq ships with macOS, so the no-jq test needs a curated PATH, not just PATH minus homebrew", "deny-fallback has no measured trigger (no mode measured ask-ignored), so its warn path needs a test seam to be exercised at all", "the [MANUAL] live --plugin-dir smoke cannot run headless"]
confidence: 0.75
```

## Completion Report

**Shipped** — core `PreToolUse` hook `plugins/core/hooks/prod-deploy-guard.sh` (second entry under the `Bash` matcher in `hooks.json`, after `bash-shape-guard.sh`), canonical list `plugins/core/hooks/lib/prod-deploy-patterns.txt` (verbatim from `DefaultProdDeployPatterns` in `tools/swarmery/internal/approvals/prodguard.go`), behavioural suite `scripts/tests/prod-deploy-guard.test.sh`, shared fixture `scripts/tests/fixtures/prod-deploy-patterns/cases.tsv` (30 rows incl. D1 rows). Branch `feat/prod-deploy-ask-p2-core-hook` on main `667e07d1` (worktree `/Volumes/Work/swarmery-wt-pda-p2`). No semver bump (phase 4). Commit and PR: pending operator approval.

**Verification** (reconciled tree on main)
- `prod-deploy-guard.test.sh` → 95 passed, 0 failed; `bash-shape-guard.test.sh` → 103/0; `portable-shell.test.sh` → 116/0; shellcheck clean; `hooks.json` valid; `grep -c '"allow"'` → 0; `scan-flavor.sh` clean.
- Executor: `apply-counts --check` no drift, `check-coverage` 111/111, `validate-agent-refs` 26/0; a Go program with a verbatim `globMatch` copy agrees with all 30 `cases.tsv` rows.
- **Live smoke (headless, real CLI, `--plugin-dir`, Haiku):** default mode → `echo deploy --prod` denied by the hook with its reason; `bypassPermissions` → control `echo hello-control` 0 denials, `echo deploy --prod` 1 denial. **Interactive dialog: `[MANUAL] pending`** (operator).
- Review: first pass FAIL (P1 below), re-review PASS.

**Mode table encoded** — headless = `CLAUDE_CODE_SESSION_ATTENDED=0` or `CLAUDE_CODE_ENTRYPOINT=sdk-cli`; every measured mode → `ask` (resolves to a denial in `-p`, reason says so); interactive → `ask` (documented, unmeasured). `deny-fallback` wired in warn and never fires (no measured mode where `ask` fails); rule `ask` is block.

**Deviations**
- Matcher is a port of Go `globMatch` (literal parts quoted), not D3's escaped `[[ == ]]` glob — bash enables extglob inside `[[ ]]`, so escaping only `\ ? [ ]` would mis-handle `+(`; a test pins it.
- JSON output and log lines built in bash (survive a missing jq); hook is sourceable as the test seam; log records carry `pattern`; extra fail-safe cases (unparseable payload → raw match; comment-only defaults → missing; multi-line extras dropped like Go); headless reason text differs.
- **Controller fix (review P1):** without jq the raw payload starts with `{"session_id"…`, so anchored defaults (`Bash(terraform apply*)`) never matched and `terraform apply -auto-approve` passed silently. Raw mode now unanchors every glob (`*<inner>*`); new test "PATH without jq: anchored terraform apply still asks"; pre-fix hook printed nothing for that payload, fixed hook prints ask.

**Deferred / follow-ups**
- Pattern-list gaps (shared with the daemon list, recorded as `none` rows): `env TF_LOG=debug terraform apply`, `cd infra && terraform apply`, `./prod-deploy.sh`, reversed word order.
- Per-call cost ~6 jq, ~8 `tr`, ~30 subshells — unmeasured (the executor's `time` was blocked); likely tens of ms.
- Empty `.tool_input.command` returns silently without a stderr line (no bypass: nothing to execute).

**Blocked calls**
- Executor: `/bin/bash --version`, an inline for-loop over the tests and `time (…)` refused by the worktree guard; latency left unmeasured.
- Controller: `timeout` not on macOS PATH for the smoke run; ran without it.

**Delegation cost**
- implementation-agent: ~10.1 min wall-clock.
- code-reviewer: ~2.0 min; re-review ~0.6 min.

**What would have made this cheaper** — a phase-doc criterion "every fail-safe path matches at least one anchored and one unanchored default" would have caught the no-jq hole in the executor's own run instead of in review.
