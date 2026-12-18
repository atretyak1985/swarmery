# Production-deploy PreToolUse ask — Summary

**Task-id:** `2026-10-06-prod-deploy-pretooluse-ask` · **Closed:** 2026-10-06 (release PR pending merge) · **Sibling:** `../../needs-you-queue/plan/` (daemon `prod-deploy` class, #471)

## Objective

The daemon's prod-deploy class (#471) only sees calls that raise a permission prompt. A deploy command allowed in `settings.json`, or run in bypass/auto mode, never prompts — it shipped with no confirmation. Close that gap with a core-plugin `PreToolUse` hook that returns `ask` for production-deploy commands, sharing one pattern list with the daemon.

## What shipped

| # | Phase | PR | Merge commit |
|---|---|---|---|
| 1 | Spike: does `ask` force a prompt per mode — probe + measured matrix | #480 | `667e07d1` |
| 2 | Core hook `prod-deploy-guard.sh`, canonical list, 95 behavioural tests | #483 | `90d84a61` |
| 3 | Go parity test (list + matcher) and swarmery-ci path filters | #485 | `a50f0441` |
| 4 | Release: core 3.11.0, CHANGELOG, GATE-HARDENING section, README row | (this phase's PR) | — |

## Measured behaviour (claude 2.1.291, headless `-p`)

`ask` is honoured over allow rules, `bypassPermissions` and `auto`; in `-p` it resolves to a denial. Headless is detectable (`CLAUDE_CODE_ENTRYPOINT=sdk-cli`, `CLAUDE_CODE_SESSION_ATTENDED=0`). Live smoke with `--plugin-dir`: bypass mode — `echo hello-control` 0 denials, `echo deploy --prod` 1 denial. Interactive legs and the interactive dialog: **not measured** in the phase-1 run (operator).

**Post-release verification (2026-10-07, installed core 3.11.0, no `--plugin-dir`):**
- Headless `-p`, `bypassPermissions`, Haiku: `echo deploy --prod` denied in swarmery, ProjectA/scripts and project-e (`~/.claude-work`); control `echo hello-control` ran (0 denials).
- Interactive (real TUI driven by `expect` in `/Volumes/Work/swarmery`, CC 2.1.292): the native dialog "Hook PreToolUse:Bash requires confirmation … Production deploy (matched Bash(*deploy*prod*)) — confirm it here … Do you want to proceed?" appeared in **default** (Haiku), **`--dangerously-skip-permissions`** (status line "bypass permissions on") and **`--permission-mode auto`** (Sonnet). Each was cancelled with Esc; nothing ran.
- End to end with the daemon: each of those prompts also reached the swarmery PermissionRequest shim, was classed `prod-deploy`, handed to the terminal, and appeared in `GET /api/needs-you` as `prod_deploy_local`.
- Hook latency (installed copy, 20 calls each): **~71 ms** per non-matching Bash call, **~96 ms** on a match; `bash-shape-guard.sh` ~50 ms on the same matcher.

## Verification (release tree on main a50f0441 + phase 4 diff)

- `go test ./internal/approvals -run ProdDeploy -v` — `TestProdDeployDefaultsMatchHookList`, `TestProdDeployDefaultsParse`, `TestProdDeployCasesParity`, `TestOpenProdDeployHandsOffToTerminal`, `TestOpenProdDeployIgnoresApproveRules`, `TestDecideProdDeployRefusesApprove` — all PASS.
- `scripts/tests/prod-deploy-guard.test.sh` — 95 passed, 0 failed.
- `apply-counts.sh --check` exit 0; `check-coverage.sh` 111/111; `validate-agent-refs.sh` 26/0; both manifests valid at 3.11.0.
- `scan-flavor.sh` "clean" — **placeholder patterns only**: no `.flavor-tokens*` exist on this machine.
- Reviews: every phase reviewed; P1s found and fixed in phase 2 (no-jq path let anchored defaults pass) and phase 3 (CI path filter missed the hook's files).

## Operator decisions applied

D1 bare `--prod`/`--production` dropped (both lists) · D2 `project.json` only per-project channel · D3 Bash only · D4 deny in non-interactive contexts — realised as `ask` (which denies in `-p`); `deny-fallback` wired in warn, never fires.

## Follow-ups

1. ~~Interactive dialog check~~ — done 2026-10-07 for default, bypass and auto (above). The probe's fixture-hook `i-*` legs in `matrix.json` stay `pending-manual`; the measurement used the real core hook instead.
2. Pattern-list gaps shared with the daemon: `env TF_LOG=… terraform apply`, `cd infra && terraform apply` (no "prod"), `./prod-deploy.sh`, reversed word order.
3. Hook latency measured: ~71 ms per Bash call (~96 ms on a match) on top of bash-shape-guard's ~50 ms. Most of it is per-pattern `trim`/`lower` subshells — worth batching.
4. First read of the GATE-HARDENING `ask` row: 2026-11-06.
5. Neutrality scan has no real token files on this machine — every "clean" today is placeholder-only.
6. `docs/PLUGINS.md:59` hand-typed counts ("36 skills … 18 hooks") are stale (37 / 21) and not covered by `apply-counts`.
7. The daemon's phase runner cuts branches from the primary checkout's HEAD (another session's branch), not `origin/main` — phase 1 had to be cherry-picked.
8. Headless plan/phase/dispatch runs can no longer run matching deploy commands and there is no kill switch (called out in CHANGELOG).
9. **`prod_deploy_local` items outlive their session.** The three interactive test sessions were cancelled (Esc, Ctrl-C) and ended, yet stayed in `/api/needs-you` as "confirm locally" (blocked 2–8 min and counting); the rule drops them only on later transcript activity or after 24 h. They should also drop when the session's process is dead or the request was answered/cancelled in the terminal.
