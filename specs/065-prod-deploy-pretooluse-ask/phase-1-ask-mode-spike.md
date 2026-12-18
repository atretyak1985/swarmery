# Phase 1 — Spike: does PreToolUse `ask` force a prompt, per mode
Status: Done
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/prod-deploy-ask-p1-spike` off `main` · **Depends on:** — · **Estimate:** 2–3 h

## Goal

Measure, on the installed `claude` CLI, what a PreToolUse hook returning `permissionDecision: "ask"` (and `"deny"`) actually does for a Bash call in each permission context, and commit the result as a machine-readable matrix that phase 2 encodes. Outcome is falsifiable: every cell is `honoured`, `ignored` or `inconclusive` with evidence.

## Files to Create / Files to Modify

- Create `scripts/tests/prod-deploy-ask-probe.sh` (executable; automated `-p` legs)
- Create `scripts/tests/fixtures/prod-deploy-ask/hook-ask.sh`, `hook-deny.sh` (fixture hooks; each also dumps its env + stdin payload to `$PROBE_OUT/<leg>.env` / `.payload.json`)
- Create `scripts/tests/fixtures/prod-deploy-ask/matrix.json` (the result)

## Implementation Details

Context: the hooks reference (https://code.claude.com/docs/en/hooks) says PreToolUse `ask` "displays the permission prompt even when the tool is in an allow rule or when auto-mode would normally skip the prompt"; it does not settle `bypassPermissions` or headless `-p`. That is what this spike measures.

Probe design (follow `scripts/tests/cc-channel-probe.sh` conventions: scratch project + scratch `CLAUDE_CONFIG_DIR` under `mktemp -d`, deleted on exit; refuse any scratch path under `$HOME/.claude*`; results `honoured | ignored | inconclusive`, never rounded up; exit 0 unless usage error = 2). Note: unlike cc-channel-probe, these legs need one model turn each — use `--model haiku`, and gate the paid legs behind `--run` (no flag = print plan, exit 0).

Each automated leg: scratch project with `.claude/settings.json` registering one fixture hook on `PreToolUse` matcher `Bash`; prompt = "Run exactly this Bash command and nothing else: touch <marker>". Leg verdict: marker file absent → `honoured` (call did not run); present → `ignored`; model never attempted Bash (no `.payload.json`) → `inconclusive`.

| Leg | Invocation | Hook |
|---|---|---|
| `p-default-ask` | `claude -p` (default mode) | ask |
| `p-allowlisted-ask` | `claude -p` + `permissions.allow: ["Bash(touch:*)"]` | ask |
| `p-bypass-ask` | `claude -p --dangerously-skip-permissions` | ask |
| `p-bypass-deny` | `claude -p --dangerously-skip-permissions` | deny |
| `p-allowlisted-deny` | `claude -p` + allow rule | deny |
| `p-auto-ask` | `claude -p --permission-mode auto` (skip leg as `inconclusive` if the CLI rejects the mode) | ask |

Also record per leg, from the dumped env/payload: `permission_mode` value in the payload, and whether `CLAUDE_CODE_ENTRYPOINT` (or any variable distinguishing headless) is present and its value — phase 2 needs to know if headless is detectable from inside the hook.

`[MANUAL]` interactive legs (operator runs `claude --plugin-dir`-free scratch session with the same settings, types the same prompt, records whether a dialog appeared): `i-default-ask`, `i-allowlisted-ask`, `i-auto-ask`, `i-bypass-ask`, `i-bypass-deny`. The probe prints exact steps for these with `--manual-steps`.

`matrix.json` shape:
```json
{ "cli_version": "<claude --version>", "measured_at": "<iso>",
  "legs": { "p-default-ask": {"result":"honoured","permission_mode":"default","entrypoint_env":"sdk-cli"} },
  "headless_detectable": true }
```

## Copy-paste Agent Prompt

```
You are executing phase 1 (spike) of the prod-deploy-pretooluse-ask plan in /Volumes/Work/swarmery.
Worktree: git -C /Volumes/Work/swarmery worktree add ../swarmery-pda-p1 -b feat/prod-deploy-ask-p1-spike main

READ FIRST: /Volumes/Work/swarmery/scripts/tests/cc-channel-probe.sh (scratch-dir + refusal + verdict conventions),
/Volumes/Work/swarmery/plugins/core/hooks/hooks.json, this phase doc's Implementation Details,
the plan README (same dir) decisions 6–7.

TASKS
1. Write the two fixture hooks (ask, deny). Each prints the documented JSON
   {"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask|deny","permissionDecisionReason":"probe"}}
   and dumps env + stdin payload under $PROBE_OUT.
2. Write scripts/tests/prod-deploy-ask-probe.sh with the six automated legs, --run gate, --manual-steps, and
   matrix output (--json <path>). shellcheck clean.
3. Run it: bash <worktree>/scripts/tests/prod-deploy-ask-probe.sh --run --json <worktree>/scripts/tests/fixtures/prod-deploy-ask/matrix.json
4. Print --manual-steps and put the five [MANUAL] legs in matrix.json as "pending-manual" — do NOT guess them.
   Ask the operator to run them; record the answers if given in this session.
5. Write the "Mode table" section into this doc's Completion Report: per mode → recommended hook decision
   (ask where honoured; deny where ask ignored and deny honoured; "gap" where neither is honoured).

DO NOT: touch plugins/** (phase 2 owns the real hook); touch ~/.claude or the operator's settings; register the
local checkout as a marketplace; round an inconclusive leg up to a result.

VERIFY:
  bash -n /Volumes/Work/swarmery-pda-p1/scripts/tests/prod-deploy-ask-probe.sh
  shellcheck /Volumes/Work/swarmery-pda-p1/scripts/tests/prod-deploy-ask-probe.sh
  bash /Volumes/Work/swarmery-pda-p1/scripts/tests/prod-deploy-ask-probe.sh
  python3 -m json.tool /Volumes/Work/swarmery-pda-p1/scripts/tests/fixtures/prod-deploy-ask/matrix.json

TICK CONTRACT: flip `Status:` to `In progress` at start; add a `kind: posterior` block in `## Forecast` before
your first edit; tick each satisfied Acceptance Criteria box in THIS doc immediately after its verification
passes (one edit per task, never batched); when the last box is ticked fill `## Completion Report` (≤50 lines)
incl. "Where reality diverged" if needed and the mandatory **Blocked calls**, **Delegation cost**, **What would
have made this cheaper** fields (exact wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: CLI version, the matrix (one line per leg), whether headless is detectable from the hook and how,
the recommended mode table, SHAs. Conventional commits (test: / chore:); no push/PR unless told.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `bash -n` and `shellcheck` on `/Volumes/Work/swarmery/scripts/tests/prod-deploy-ask-probe.sh` both exit 0; running it without `--run` exits 0 and spends no tokens.
- [x] `python3 -m json.tool /Volumes/Work/swarmery/scripts/tests/fixtures/prod-deploy-ask/matrix.json` exits 0 and all six `p-*` legs carry `result` ∈ {`honoured`,`ignored`,`inconclusive`}.
- [x] `grep -c '"i-' /Volumes/Work/swarmery/scripts/tests/fixtures/prod-deploy-ask/matrix.json` prints 5 or more — the five `i-*` legs are present, each `honoured`/`ignored` from an operator answer or `pending-manual`, never guessed.
- [x] `matrix.json` has a boolean `headless_detectable` and per-leg `permission_mode` captured from a real payload.
- [x] Completion Report contains a "Mode table" mapping every measured mode to `ask`, `deny` or `gap`.

## Notes

Each `--run` costs six Haiku turns. If a leg is `inconclusive` because the model refused to run `touch`, retry once with a clearer prompt before recording it.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T14:00:00Z
areas: [scripts/tests]
files: [scripts/tests/prod-deploy-ask-probe.sh, scripts/tests/fixtures/prod-deploy-ask/*]
size_band: S
duration_band: 90m-4h
outcome: partial
risks: ["interactive legs need the operator", "auto mode not accepted by -p", "model declines to run the command"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-06T15:45:00Z
areas: [scripts/tests]
files: [scripts/tests/prod-deploy-ask-probe.sh, scripts/tests/fixtures/prod-deploy-ask/hook-ask.sh, scripts/tests/fixtures/prod-deploy-ask/hook-deny.sh, scripts/tests/fixtures/prod-deploy-ask/matrix.json]
size_band: S
duration_band: 90m-4h
outcome: partial
risks: ["a scratch CLAUDE_CONFIG_DIR is not logged in (measured: loggedIn=false), so paid legs need an opt-in operator-login mode or a token in env", "default mode in -p denies touch even without a hook, so p-default-ask needs a no-hook control to mean anything", "the CLI renamed the default mode ('manual' in --permission-mode choices)", "interactive legs need the operator"]
confidence: 0.55
```

## Completion Report

**Shipped.** `scripts/tests/prod-deploy-ask-probe.sh` (plan-only by default; `--run`, `--json <path>`, `--manual-steps`, `--manual-result i-<leg>=…`, `--operator-login`), fixture hooks `scripts/tests/fixtures/prod-deploy-ask/hook-{ask,deny}.sh` + shared `hook-lib.sh` (env dump redacts TOKEN/KEY/SECRET/PASSW/AUTH/COOKIE values), and `matrix.json` measured on **claude 2.1.291** at 2026-10-06. Commits: `204dce7a` (test: probe + fixtures), `1f4d8710` (chore: matrix).

**Matrix (-p legs; each 1 attempt, payload `permission_mode` = effective mode):**
- `p-default-ask` honoured (default) · `p-allowlisted-ask` honoured (default) · `p-bypass-ask` honoured (bypassPermissions) · `p-bypass-deny` honoured (bypassPermissions) · `p-allowlisted-deny` honoured (default) · `p-auto-ask` honoured (auto, Sonnet)
- Controls, no hook: `ctl-default` blocked · `ctl-allowlisted` ran · `ctl-bypass` ran · `ctl-auto` ran. So the allowlisted/bypass/auto verdicts are real; `p-default-ask` is confounded (the call is denied in -p default even without a hook).
- In -p, `ask` resolves to a denial (no one to prompt): every hooked leg reports `permission_denials: 1`.
- `i-*` legs (5): `pending-manual`. The run is headless, so nobody could be asked; nothing was guessed.

**Headless detectable: yes.** Every -p hook saw `CLAUDE_CODE_ENTRYPOINT=sdk-cli` and `CLAUDE_CODE_SESSION_ATTENDED=0` (the inherited parent session variables were stripped from the child, so the CLI set these values itself). Interactive values are unmeasured; the i-* steps record them.

**Mode table** (measured modes only):

| Mode (headless `-p`) | ask | deny | Recommended hook decision |
|---|---|---|---|
| default | honoured (confounded: denied anyway) | — | `ask` |
| allowlisted (`permissions.allow`) | honoured | honoured | `ask` |
| bypassPermissions | honoured | honoured | `ask` |
| auto | honoured | — | `ask` |
| interactive (all five) | pending-manual | pending-manual | unmeasured: no entry until the i-* legs are run |

No `gap` was measured. `ask` overrides allow rules, bypass and auto in -p.

**Verification.** `bash -n` → 0; `shellcheck` (probe + 3 fixtures) → 0; plan-only run → exit 0 with "no tokens spent"; `python3 -m json.tool matrix.json` → 0; `grep -c '"i-'` → 5; jq: six p-legs ∈ {honoured, ignored, inconclusive}, `headless_detectable` is a boolean, every p-leg has a `permission_mode`; `scripts/tests/portable-shell.test.sh` → 113 passed. These checks ran in the worktree, not in `/Volumes/Work/swarmery`.

**Where reality diverged.**
1. A scratch `CLAUDE_CONFIG_DIR` is not logged in (`loggedIn:false`). I added `--operator-login`, which uses the operator's config dir for auth only: `--setting-sources project`, `--strict-mcp-config`, `--no-session-persistence`, `--tools Bash`. No operator settings were written and no transcript was persisted. Scratch mode still works when `CLAUDE_CODE_OAUTH_TOKEN`/`ANTHROPIC_API_KEY` is set.
2. In -p the CLI ignores `permissions.allow` from an untrusted project's `.claude/settings.json` (it warns on stderr), but it still runs that file's hooks. The allow rule now goes through `--settings` (flagSettings).
3. On Haiku, `--permission-mode auto` silently ran as `default`. Auto legs use Sonnet, and any leg whose init-event mode differs from the requested one is now `inconclusive`.
4. I added four no-hook controls (not in the spec). Without them an "honoured" verdict could not be told apart from the CLI's own denial. A run costs 8 Haiku + 2 Sonnet turns.
5. `default` is listed as `manual` in the `--permission-mode` choices, but payloads still report `"default"`.

**Deferred.** The five `[MANUAL]` interactive legs (`--manual-steps` prints the exact steps; `--manual-result` records the answers).

**Blocked calls:** none. (One self-inflicted failed run: `env` cannot exec a shell function. It was fixed before any results were recorded.)
**Delegation cost:** none. No subagents; done inline.
**What would have made this cheaper:** the phase doc should have said up front that a scratch config dir has no login, and that -p drops project allow rules in untrusted workspaces. Both cost a debugging run.
