# Phase 7 — guard-pack fence roots + pattern widening
Status: Done
**Covers:** SC-16
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/guard-pack-fence` · **Depends on:** — · **Estimate:** 2–3h
**Verify:** off
**Review:** off

## In plain words

The guard add-on keeps an agent's file operations inside the project's own folders. The project itself declares those folders, though, so a project can simply declare the whole disk or your home folder and switch the fence off. After this phase such declarations are ignored. The production-deploy patterns also catch the common ways of writing those commands that slipped past them so far. The documentation will say plainly that this check is a speed bump that catches mistakes, not a security wall.

## Goal

Close M-9, and M-10 as a pattern widening plus documentation.

## Files to Modify

- `plugins/guard-pack/hooks/roots.ts` `buildContext` (`:91-111`): after normalization, drop a `repos[]` or `extraRoots` root that equals `/`, equals the resolved home, or is an ancestor of `project.dir` (or of the session root). Log a one-line reason for each drop. The built-in roots (`~/.claude`, the tmp dirs, the workspace) are unaffected. `~/.claude` is a child of home, not home itself.
- `plugins/guard-pack/hooks/paths.ts` `isUnder` (`:27`): keep the `r === '/'` branch only for internal callers that pass it explicitly, or remove it if nothing needs it (check with grep).
- `plugins/guard-pack/hooks/patterns/prod.json`: add unanchored forms for the cases the audit lists: a `terraform` apply after `cd … &&`, `terraform -chdir=… apply`, a `command terraform apply` prefix. Keep the existing rules. Avoid patterns broad enough to block read-only commands that merely mention the words (planning saw a guard refuse a `grep` whose arguments named the pattern file). Add a negative test for that.
- `plugins/swarmery-link/hooks/lib/` vendored copy from phase 6: when phase 6 has merged, update it in the same PR so the parity test stays green. When phase 6 has not merged yet, note it and phase 6 rebases.
- `plugins/guard-pack/README.md`: a "What this is not" paragraph saying the Bash checks are lexical speed bumps, not a security boundary.
- `plugins/guard-pack/.claude-plugin/plugin.json`: 0.1.2 → next patch/minor at landing.

## Copy-paste Agent Prompt

```
Harden guard-pack's isolation roots and production patterns. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/guard-pack-fence. Public repo: describe the fix, not a bypass recipe; never reference SECURITY-AUDIT-2026-10-22.md.

Read first: plugins/guard-pack/README.md, hooks/roots.ts, hooks/paths.ts, hooks/isolation.ts (lines 220-280), hooks/prodguard.ts, hooks/patterns/prod.json, hooks/isolation.test.ts, hooks/prodguard.test.ts, scripts/tests/mods-ci.test.sh.

Tasks:
1. Tests FIRST in isolation.test.ts: a project.json with repos ["/"], ["../../../.."], [<home>] and an extraRoots entry equal to the project's parent; assert a write to <home>/.zshrc is still denied in each case. Confirm they FAIL now.
2. Fix buildContext (and isUnder if it is unused). The tests pass.
3. Tests FIRST in prodguard.test.ts for the three unanchored forms (each must match), plus negative cases: a grep whose arguments mention the pattern file name must NOT match, and neither must `terraform plan`. Widen prod.json; the tests pass. If phase 6's vendored copy exists on main, update it and run its parity test.
4. README paragraph; bump plugin.json.
Do NOT: turn warn rules into enforce; change bash-shape-guard.sh (core) — M-10's warn-mode note is documentation only.

Verify (each is one command):
- bash /Volumes/Work/swarmery/scripts/tests/mods-ci.test.sh
- bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip the satisfied criteria - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR). You are done when every other criterion is ticked. Then fill ## Completion Report (what shipped, commits, verification output, deviations, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first edit.

Report back: commits, the tests added, and the patterns added.
```

## Dependencies

None. When phase 6 is already on main, its vendored pattern copy is updated in this PR as well.

## Acceptance Criteria

- [x] the root-widening tests (`/`, `../../../..`, home, project parent) failed before the fix and pass now: `bash /Volumes/Work/swarmery/scripts/tests/mods-ci.test.sh` exits 0 — met on the CI-pinned CLI: CI run 39906687323 (main c31833c3) job `mods` logged `mods-ci (2.1.302 (Claude Code))`, `241 pass / 0 fail`, success. Locally on CLI 2.1.309 two swarmery-link tests fail (an unanswered ask settles as a deny in the newer test harness); they also fail on the pre-#632 tree, so they are not a regression (verified 2026-10-23)
- [x] `prod.json` matches the three unanchored forms, and the negative cases (a grep naming the pattern file, `terraform plan`) do not match (prodguard tests)
- [x] the guard-pack README states the Bash checks are a speed bump, not a boundary
- [x] guard-pack version bumped; `bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh` exits 0; scan-flavor reports clean
- [x] [LAND] phase PR merged into main (#625, verified merged 2026-10-23)

## Notes

The lexical misses the audit lists for Bash writes (`tee`, `dd`, `install`, `rsync`, `ln`, `$VAR` paths) stay. They are documented as speed-bump limits, not fixed: the real boundary for headless runs is phase 9.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [plugins/guard-pack/hooks]
files: [plugins/guard-pack/hooks/roots.ts, plugins/guard-pack/hooks/paths.ts, plugins/guard-pack/hooks/patterns/prod.json, plugins/guard-pack/README.md]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["a legitimate consumer declares its parent dir as a repo root", "widened prod patterns add false positives"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-22T14:00:00Z
areas: [plugins/guard-pack/hooks, plugins/core/hooks/lib, tools/swarmery/internal/approvals, scripts/tests/fixtures]
files: [plugins/guard-pack/hooks/roots.ts, plugins/guard-pack/hooks/register.ts, plugins/guard-pack/hooks/paths.ts, plugins/guard-pack/hooks/isolation.test.ts, plugins/guard-pack/hooks/prodguard.test.ts, plugins/guard-pack/hooks/testkit.ts, plugins/guard-pack/hooks/patterns/prod.json, plugins/guard-pack/README.md, plugins/guard-pack/.claude-plugin/plugin.json, tools/swarmery/internal/approvals/prodguard.go, plugins/core/hooks/lib/prod-deploy-patterns.txt, scripts/tests/fixtures/prod-deploy-patterns/cases.tsv, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json]
size_band: M
duration_band: 30-90m
outcome: done_with_concerns
risks: ["prod.json is pinned by parity tests to the Go list, core's prod-deploy-patterns.txt and the testkit mirror, so the widening must touch core and tools/swarmery", "a project.json name that is not a single segment also widens the workspace root", "widened prod patterns add false positives"]
confidence: 0.7
```

## Completion Report

**What shipped.** guard-pack 0.1.3. `roots.ts` `buildContext` now drops any declared root (`repos[]`, `extraRoots`) that is `/`, home, above home, or above the project dir or session root, and logs each drop through `$.ui.log`. A project.json `name` with more than one path segment adds no workspace root; this is the same class of hole and is outside the plan, but the reviewer judged it justified. Four unanchored `terraform apply` forms were added to every pinned copy of the patterns: `prod.json`, the testkit mirror, the Go `DefaultProdDeployPatterns` and core's `prod-deploy-patterns.txt`. Eight rows were added to the shared fixture. The README gains a "What this is not" section, which says the guards are speed bumps, not a boundary. Core is bumped 3.16.0 → 3.16.1 together with the marketplace `metadata.version`, because a core file changed.

**Files.** 14 files, +213/−12. The diff is in `reports/phase-7-diff.txt` and the long-form report in `reports/phase-7-report.md`. Nothing is committed yet; the work sits uncommitted in worktree `agent-a275777fa87ccab0e`.

**Verification** (re-run by the controller in the worktree):

| Check | Result |
|---|---|
| `claude plugin test plugins/guard-pack` | 36 pass / 0 fail (executor's baseline: 25/9) |
| `prod-deploy-guard.test.sh` | 103 passed, 0 failed (baseline 99/4) |
| `go test ./internal/approvals/` | ok (104 s) |
| `check-plugin-versions.sh` | 16 plugins consistent |
| `scan-flavor.sh` | ✓ clean |
| Independent review (`core:code-reviewer`) | SPEC PASS, QUALITY PASS, no Critical or Important findings |

**Criterion 1 left unticked.** The root-widening tests do fail before the fix and pass after it, but the criterion's command, `mods-ci.test.sh` exits 0, does not hold. Its swarmery-link leg also fails on a clean main 8967f57c: the controller ran `claude plugin test plugins/swarmery-link` there and got 219 pass / 11 fail, while 8 agents were loading the machine; the executor saw 227/3. This phase does not touch swarmery-link. Tick criterion 1 once swarmery-link's baseline is green.

**Where reality diverged.** The prior forecast was size S and 4 guard-pack files. The real change was size M across 14 files: parity tests pin `prod.json` to three other copies, which forced edits in core and tools/swarmery and a core semver bump. That bump collides with phases 3 and 4, and the version is settled at integration. Phase 6 must vendor the new 11-entry list.

**Deferred.** These are the reviewer's minor points and do not block the PR:
- add a test for a project under HOME with a `../lib` sibling;
- two new patterns can over-match, though they only raise an ask: `-chdir=… plan | tee apply.log`, and a commit message that contains "command terraform apply";
- roots are compared as text, so an alternative spelling of home such as `/System/Volumes/Data/Users/…` is not recognised.

Also mention in the PR that the Go list change widens which commands the daemon refuses to approve remotely.

**Blocked calls.** 4.
- The installed guard-pack prod guard refused 2 Bash calls whose text contained prod/deploy-shaped words (the M-10 symptom). The executor used the Read tool and a `-run 'Parity|Prod'` filter instead.
- The worktree guard refused 1 `git -C <worktree>`; plain `git` worked.
- The worktree guard refused 1 python-heredoc edit; the Edit tool worked.

**Delegation cost.**
- Executor (`core:implementation-agent`): about 23 min, 115 tool calls.
- Reviewer (`core:code-reviewer`): about 2.6 min.
- Dollar cost was not reported.

**What would have made this cheaper.** The plan should have listed the four-copy parity set for `prod.json`, so the core bump would not have been a mid-phase surprise.
