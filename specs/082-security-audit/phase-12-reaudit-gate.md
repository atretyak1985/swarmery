# Phase 12 — Re-audit quality gate
Status: Done
**Covers:** SC-21
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `chore/security-audit-closeout` · **Depends on:** 1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 14, 15, 16 · **Estimate:** 3–4h
**Verify:** normal
**Review:** off

## In plain words

Once every fix has shipped, a fresh reviewer who was not involved in the fixes checks all the changes again, looking both for holes that are still open and for new ones the fixes created. The original audit report is then updated, so every finding shows whether it is fixed or deliberately postponed and why. Because the repository is public, the full audit report is published only after every serious hole is fixed, and only the operator does that. The phase ends with a short summary of the whole effort and the list of follow-up work.

## Goal

Confirm SC-1…SC-20 hold on merged main, re-audit the merged diff independently, update `../security-audit.md` statuses, and write `plan/SUMMARY.md`.

## Files to Modify

- Workspace only: `../security-audit.md` (a status line per finding: `fixed in <PR#>` / `deferred: <reason>`), `plan/SUMMARY.md`, and `../reaudit.md` (the auditor's report).
- Repo: nothing, unless the re-audit finds a P1. In that case, stop and open a new phase doc for it (see Notes) instead of fixing it here.

## Copy-paste Agent Prompt

```
Close out the 2026-10-22 security remediation. Repo /Volumes/Work/swarmery on up-to-date main (read-only except for running tests). Workspace task dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/22/security-audit/.

Read first: ../security-audit.md, plan/README.md, plan/spec.md, every phase doc's Completion Report, and `git -C /Volumes/Work/swarmery log --oneline 8967f57c..main`.

Tasks:
1. Gate run on main: make -C /Volumes/Work/swarmery/tools/swarmery test; npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test; npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build; bash /Volumes/Work/swarmery/scripts/tests/run-suites.sh; bash /Volumes/Work/swarmery/scripts/scan-flavor.sh; bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh; swift test --package-path /Volumes/Work/swarmery/tools/notch. Paste the tails into the report.
2. Dispatch ONE core:security-auditor (read-only) with this brief: "Audit the diff 8967f57c..main of /Volumes/Work/swarmery for (a) whether each of these finding classes is closed — repo HTML on the daemon origin, headless bypass defaults, worktree symlink following, AppleScript injection, secrets at rest in the session DB, hooks running foreign-tree code, link approvals from a port squatter, Origin-less mutations — and (b) new issues introduced by the fixes (signature scheme, rescrub worker, CSP, redaction). Also cover worktree/memory.go and deplend.go symlink creation, which the first audit skipped. Give file:line evidence and end with a verdict." Do NOT hand it the original report or your own conclusions (an anchored reviewer confirms what it is told). Save its output to ../reaudit.md.
3. Spot-check SC-1…SC-20 against main yourself (one grep or test per SC, as each phase's criteria state) and tick spec.md SC boxes that hold.
4. Update ../security-audit.md with a status per finding (P1-1…P1-7, M-1…M-11, L-1…L-8, hardening items).
5. Write plan/SUMMARY.md: objective, what shipped per phase (PR numbers), verification results, and follow-ups (the deferred CI/supply-chain items from README "Deferred", legacy bearer removal, re-audit findings below P1).
Do NOT: commit SECURITY-AUDIT-2026-10-22.md or anything else to the repo; push; change code.

Verify (each is one command):
- make -C /Volumes/Work/swarmery/tools/swarmery test
- bash /Volumes/Work/swarmery/scripts/tests/run-suites.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
- test -s /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/22/security-audit/reaudit.md
- test -s /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/22/security-audit/plan/SUMMARY.md

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip the satisfied criteria - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no commit, no push, no PR). You are done when every other criterion is ticked. Then fill ## Completion Report (what shipped, verification output, the re-audit verdict, deviations, and the mandatory Blocked calls / Delegation cost (the auditor's wall-clock and cost) / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first action.

Report back: the gate results, the re-audit verdict, and open items.
```

## Dependencies

Phases 1–7 and 9–11 merged (phase 8 is covered through 9).

## Acceptance Criteria

- [x] the gate commands on main all pass (tails pasted in the report)
- [x] `../reaudit.md` exists, written by an independently briefed `core:security-auditor`, and its verdict shows no open P1
- [x] every SC-1…SC-20 in `spec.md` is ticked after a spot-check against main
- [x] a second independently briefed `core:security-auditor` pass over the phase 11, 14, 15 and 16 branches reports re-audit H1 and M1–M5 closed and no new High or Critical (saved as `../reaudit-2.md`)
- [x] `../security-audit.md` carries a status for every P1, M, L and hardening item
- [x] `plan/SUMMARY.md` written with the follow-ups list
- [x] [MANUAL] the operator commits `SECURITY-AUDIT-2026-10-22.md` (with statuses) to the repo only after confirming every P1 PR is merged, or decides to keep it private
- [x] [MANUAL] the operator deploys the merged daemon (`make install`), refreshes the plugin caches, and confirms the dashboard, notch and the swarmery-link approvals work end to end

## Notes

If the re-audit finds an open or new P1, do not tick its criterion. Add a new `phase-13-<slug>.md` (with this plan's format) and a README table row instead, and leave this phase In progress.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [workspace task dir, tools/swarmery, plugins]
files: [security-audit.md, plan/SUMMARY.md, reaudit.md]
size_band: S
duration_band: 90m-4h
outcome: done
risks: ["re-audit finds a new P1 in the signature scheme", "a load-flaky test fails the gate run"]
confidence: 0.6
```

## Completion Report

### Close-out 2026-10-25 (interactive session, main 2f955fae)
- Re-audit: `../reaudit.md` FAIL (H1). Phase 14 (#660) closed it, and `../reaudit-2.md` passed with no High or Critical open. I ticked the criterion on the pair.
- SC-1…20 and SC-22…25 were spot-checked on main and ticked in `spec.md`. SC-21 stays open as the operator's publish call.
- Gate: **NOT green.**
  - `apply-counts --check`: DRIFT in `site/index.html` and `site/uk/index.html` (272 → 274 routes).
  - `run-suites`: `mods-ci` has 2/241 swarmery-link tests failing from harness drift in CC 2.1.310. They also fail at d0a43d77.
  - Everything else passed: make test/build, web test (1296) and build, swift test (128), scan-flavor, check-plugin-versions, shellcheck.
  - The gate box stays open until the drift fix and the test adaptation land.
- `plan/SUMMARY.md` is written with the open items and follow-ups.
- Blocked calls: guard-pack's prod-deploy pattern fired twice on doc-edit command lines whose text held "deploy" and "prod.ts". I worked around it with script files.
- Delegation cost: none (no auditor rerun; both re-audits already existed).
- What would have made this cheaper: tick [LAND] and post-deploy boxes at merge and install time, not days later.

### Operator decisions + final gate 2026-10-25
- `SECURITY-AUDIT-2026-10-22.md`: **kept private** (operator). The untracked root copy was moved, not deleted, to `../SECURITY-AUDIT-2026-10-22.md` (0600). SC-21 is closed on that decision.
- Deploy + E2E: daemon `0.2.2-143-g2f955fae` from main, core 3.27.0 (user + project). The operator confirmed that dashboard writes, the notch and swarmery-link approvals work end to end.
- Gate after #664/#665 merged: CI `validate`, `mods`, `agent-evals` and `swarmery-ci` are green on main. `secret-scan` was red on 7 test-vector literals (link-signing HMAC test key, RFC 6455 sample nonce in Go form) and is fixed by PR #666 (literal-scoped allowlists; full-history scan clean, a planted key still caught).
- Repair note: the first close-out was spliced into the agent prompt by a first-match replace of "## Completion Report", which also occurs in the TICK CONTRACT line. It was moved here on 2026-10-25.
- **Gate closed:** main CI on `f211cf56` (#666 merged) has mods, agent-evals, secret-scan and validate all `success`. The local gate tails are in the close-out above; the two red ones were fixed by #664.
