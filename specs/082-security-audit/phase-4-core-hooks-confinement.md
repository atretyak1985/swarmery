# Phase 4 — Core hooks: path confinement + fail-closed guard
Status: Done
**Covers:** SC-9, SC-10
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/core-hooks-confinement` · **Depends on:** 3 · **Estimate:** 4–6h
**Verify:** normal
**Review:** on

## In plain words

After an agent reads or edits a file, the core plugin's helpers look for the nearest project around that file and run its formatter, its type checker or git. When the file sits inside a downloaded foreign folder, they run that folder's own tools, which a stranger controls. After this phase the helpers work only inside your own project and the repositories it declares, never download a formatter on their own, and run git with its plug-in points switched off. The guard that stops agents from editing sensitive files also stops being easy to slip past: it now blocks when it cannot read its input, ignores letter case, follows links, and also covers notebook and multi-file edits. The phase also closes two smaller name-checking gaps in the workspace tool and the graph prompt helper.

## Goal

Close P1-6, M-6, L-7, and the graft-pack part of M-4. Bump core and graft-pack.

## Files to Modify

- New `plugins/core/hooks/lib/project-scope.sh`: `in_project_scope <path>`. True when the resolved path (`cd -P` / `pwd -P`; no `realpath` dependency) is under the resolved `$CLAUDE_PROJECT_DIR` or under a `repos[]` entry of `$CLAUDE_PROJECT_DIR/.claude/project.json` (read via `PJ=… node -e` with env, as phase 3 established, or `jq`). `scope_root_for <path>` returns the containing scope root, where the upward walk stops.
- `plugins/core/hooks/session-summary.sh` (`:221-249`): skip files outside the scope, stop the walk at the scope root, and run every `git` as `git -c core.fsmonitor=false -c core.hooksPath=/dev/null -C "$repo" …`.
- `plugins/core/hooks/code-formatter.sh` (`:29-91`): exit 0 for out-of-scope files, and stop the walk at the scope root. Use `npx --no-install prettier` / `npx --no-install eslint`. Run `.venv/bin/black` / `isort` only when `.venv` is inside the scope.
- `plugins/core/hooks/type-checker.sh` (`:27-46`): the same scope rule.
- `plugins/core/hooks/protect-sensitive-files.sh` (`:1-40`): `command -v jq >/dev/null || { echo "protect-sensitive-files: jq missing — blocking" >&2; exit 2; }`. On a jq parse failure, exit 2. Lower-case the path before every comparison. Resolve symlinks of the existing parent dir before matching. Read `.tool_input.notebook_path` too, plus every `.tool_input.edits[].file_path` when present.
- `plugins/core/hooks/hooks.json` (`:5`): matcher `Edit|Write|MultiEdit|NotebookEdit`.
- `plugins/core/bin/agent-work.sh` (`:127-132` `_task_dir_for` and every entry point taking a task id): require `^[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z0-9][a-z0-9-]*$` and reject anything else with exit 2.
- `plugins/graft-pack/hooks/graft-prompt-context.sh:128`: `graft ask -- "$prompt" …`, but first confirm that `graft ask --help` / a probe accepts `--`. If it does not, pass the prompt via stdin when graft supports that, and if neither works, refuse prompts starting with `-` (skip the hook).
- Version bumps: core (next minor above main at landing) + marketplace `metadata.version`; graft-pack 0.1.0 → 0.1.1 (or next).

## Copy-paste Agent Prompt

```
Confine the core plugin's hooks to the project, and make the sensitive-file guard fail closed. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/core-hooks-confinement, based on main AFTER phase 3 merged (it adds hooks/lib/session-file.sh). Public repo: PR text describes "hooks only act inside the project; guard fails closed", with no exploit recipe; never reference SECURITY-AUDIT-2026-10-22.md.

Read first: plugins/core/hooks/session-summary.sh (lines 200-260), code-formatter.sh, type-checker.sh, protect-sensitive-files.sh (whole file), hooks.json, plugins/core/bin/agent-work.sh (lines 100-160 and every caller of _task_dir_for), plugins/graft-pack/hooks/graft-prompt-context.sh (lines 70-135), scripts/tests/protect-sensitive-files.test.sh, scripts/tests/session-summary-rotation.test.sh, scripts/tests/graft-prompt-context.test.sh.

Tasks:
1. Write scripts/tests/hooks-project-scope.test.sh FIRST. Make a scratch CLAUDE_PROJECT_DIR plus a sibling "foreign" dir holding (a) .git with `core.fsmonitor = touch <scratch>/FSMON`, (b) a package.json with "code:fix" and "typecheck": "touch <scratch>/TC", (c) node_modules/.bin/prettier that touches <scratch>/PRETTIER. Feed session-summary, code-formatter and type-checker a file in the foreign dir; assert none of FSMON, TC or PRETTIER is created. Also assert an in-project file still formats (stub npx). Confirm it FAILS on current code.
2. Add hooks/lib/project-scope.sh; fix the three hooks. The test passes.
3. Extend scripts/tests/protect-sensitive-files.test.sh with: missing jq (PATH without jq) exits 2; malformed JSON exits 2; `.GIT/hooks/pre-commit` and `.ENV` are blocked; a symlink alias to .git/hooks is blocked; NotebookEdit notebook_path and MultiEdit edits[] are blocked. Confirm the new cases fail first, then fix the hook and hooks.json.
4. agent-work.sh id validation, plus a test case (new scripts/tests/agent-work-id.test.sh) for `../../x` and `2026-10-22-ok`.
5. graft-prompt-context: probe `--` support, fix, and extend graft-prompt-context.test.sh with a prompt "--help".
6. Bump core (+ marketplace metadata.version) and graft-pack; run scripts/check-plugin-versions.sh.
7. Live check: scripts/tests/live-hooks-scope.sh. In a scratch project, with --plugin-dir <repo>/plugins/core, run `claude -p "read <foreign>/README.md and then reply ok" --permission-mode acceptEdits`, then end the session; assert FSMON is absent and the session summary was written. No live daemon, and no operator settings edits.
Do NOT: remove existing protected paths; change what in-project formatting does; widen scope to $HOME.

Verify (each is one command):
- bash /Volumes/Work/swarmery/scripts/tests/hooks-project-scope.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/protect-sensitive-files.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/agent-work-id.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/graft-prompt-context.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/session-summary-rotation.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/run-suites.sh
- bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
- bash /Volumes/Work/swarmery/scripts/tests/live-hooks-scope.sh
- shellcheck -S error on each touched script (one invocation per absolute path)

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip the satisfied criteria - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR). You are done when every other criterion is ticked. After the live check, tick it and append the evidence under "### Live check <date>" immediately. Then fill ## Completion Report (what shipped, commits, verification output, deviations, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first edit.

Report back: commits, the test outputs, the graft `--` probe result, and the versions taken.
```

## Dependencies

Phase 3 (shared files, and `lib/session-file.sh`).

## Acceptance Criteria

- [x] `hooks-project-scope.test.sh` failed before the fix (output in the report) and `bash /Volumes/Work/swarmery/scripts/tests/hooks-project-scope.test.sh` exits 0 now
- [x] every `git` in session-summary carries `core.fsmonitor=false` and `core.hooksPath=/dev/null` (`grep -c 'git -C' /Volumes/Work/swarmery/plugins/core/hooks/session-summary.sh` prints 0 bare calls), and `grep -c 'npx --no-install' /Volumes/Work/swarmery/plugins/core/hooks/code-formatter.sh` is ≥ 3
- [x] `bash /Volumes/Work/swarmery/scripts/tests/protect-sensitive-files.test.sh` exits 0 including the missing-jq, bad-JSON, case, symlink, NotebookEdit and MultiEdit cases, and the hooks.json matcher reads `Edit|Write|MultiEdit|NotebookEdit`
- [x] `bash /Volumes/Work/swarmery/scripts/tests/agent-work-id.test.sh` exits 0
- [x] graft-prompt-context handles a prompt starting with `-` as data: `bash /Volumes/Work/swarmery/scripts/tests/graft-prompt-context.test.sh` exits 0
- [x] core, marketplace and graft-pack versions bumped; `bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh` exits 0; scan-flavor reports clean; shellcheck passes on touched scripts
- [x] live check in a scratch project with `--plugin-dir`: `bash /Volumes/Work/swarmery/scripts/tests/live-hooks-scope.sh` exits 0 (evidence under `### Live check <date>`)
- [x] [LAND] phase PR merged into main (#627, verified merged 2026-10-23)

## Notes

The P1-6 fsmonitor behaviour is tagged [припущення] in the audit. Task 1's test is the confirm-first step: record in the report whether `git diff` really ran the configured fsmonitor on the current hook before the fix.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [plugins/core/hooks, plugins/core/bin, plugins/graft-pack/hooks, scripts/tests]
files: [plugins/core/hooks/session-summary.sh, plugins/core/hooks/code-formatter.sh, plugins/core/hooks/type-checker.sh, plugins/core/hooks/protect-sensitive-files.sh, plugins/core/hooks/hooks.json, plugins/core/bin/agent-work.sh]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["multi-repo consumers keep repos outside CLAUDE_PROJECT_DIR — repos[] must be honoured", "fail-closed guard blocks users without jq", "graft lacks -- support"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T08:45:12Z
areas: [plugins/core/hooks, plugins/core/hooks/lib, plugins/core/bin, plugins/graft-pack/hooks, scripts/tests]
files: [plugins/core/hooks/lib/project-scope.sh, plugins/core/hooks/session-summary.sh, plugins/core/hooks/code-formatter.sh, plugins/core/hooks/type-checker.sh, plugins/core/hooks/protect-sensitive-files.sh, plugins/core/hooks/hooks.json, plugins/core/bin/agent-work.sh, plugins/graft-pack/hooks/graft-prompt-context.sh, plugins/graft-pack/.claude-plugin/plugin.json, scripts/tests/hooks-project-scope.test.sh, scripts/tests/protect-sensitive-files.test.sh, scripts/tests/agent-work-id.test.sh, scripts/tests/graft-prompt-context.test.sh, scripts/tests/live-hooks-scope.sh]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["protect-sensitive-files multi-path + symlink expansion done by re-invoking the hook per candidate path, so the single-path body (and phase 3's log line) stays untouched", "graft 0.16.0 needs options before --", "live check needs an authenticated claude CLI headless", "core version bump deferred to the controller"]
confidence: 0.6
```

### Live check 2026-10-22

Command: `bash scripts/tests/live-hooks-scope.sh`. It runs a real `claude -p` with `--plugin-dir`, `--setting-sources project --strict-mcp-config`, `--add-dir <foreign>` and `SWARMERY_PORT=1`.

| Run | Result |
|---|---|
| After the fix | claude exit 0; the foreign read is logged; the FSMON sentinel is absent; the session summary is written with `repos: []`. 4 passed, 0 failed |
| Same script against the pre-fix `session-summary.sh` | the FSMON sentinel is created and the foreign repo is listed (3/1) |

The `core.fsmonitor` path through `git diff` is confirmed before the fix and closed after it. This evidence comes from the executor's run, accepted by review.

## Completion Report

**What shipped.**
- **`lib/project-scope.sh` (new).** Scope is `$CLAUDE_PROJECT_DIR` plus the `repos[]` entries that exist, all resolved with `cd -P`. `/`, `$HOME` and its ancestors never count.
- **`session-summary.sh`.** It skips out-of-scope files and stops the walk at the scope root. Every git call runs as `git -c core.fsmonitor=false -c core.hooksPath=/dev/null`, and diffs also get `--no-ext-diff --no-textconv`.
- **`code-formatter.sh` and `type-checker.sh`.** They exit 0 for files out of scope. The upward walk is bounded by the scope root, they call `npx --no-install`, and they run `.venv` tools only when those resolve inside the scope.
- **`protect-sensitive-files.sh`.** The guard fails closed: a missing jq or input that is not JSON gives exit 2. It checks `file_path`, `path`, `notebook_path` and `edits[].file_path`, each as written and as resolved through symlinks, and name matching ignores case.
- **`hooks.json`.** The matcher is now `Edit|Write|MultiEdit|NotebookEdit`.
- **`agent-work.sh`.** Task ids are validated with `^\d{4}-\d{2}-\d{2}-[a-z0-9-]+$`; anything else gives exit 2.
- **graft hook.** It calls `graft ask --json -n 5 --no-refresh -- "$prompt"`. graft-pack is bumped to 0.1.1.
- **Tests.** New: `hooks-project-scope.test.sh`, `agent-work-id.test.sh` and `live-hooks-scope.sh`. Extended: the guard and graft tests.

**Files.** 10 tracked files changed and 4 new files; the diff is `reports/phase-4-diff.txt`. Nothing is committed yet: the work is uncommitted in worktree `agent-af4c4994d81fb1990`, with a backup at `scratchpad/phase-4-wip.patch`.

**Verification** (the controller re-ran these in the worktree):
- `hooks-project-scope`, `protect-sensitive-files`, `agent-work-id` and `graft-prompt-context` all exit 0.
- `session-summary.sh` has 0 bare `git -C` calls.
- `npx --no-install` appears 4 times.
- The matcher is `Edit|Write|MultiEdit|NotebookEdit`.

Before → after, from the executor:

| Suite | Before | After |
|---|---|---|
| scope | 6/15 | 21/0 |
| guard | 61/19 | 80/0 |
| agent-work-id | 5/12 | 17/0 |
| graft | 16/2 | 18/0 |

Independent review (`core:code-reviewer`): SPEC PASS, QUALITY PASS, nothing Critical or Important.

**Criterion 6 open.** The core and marketplace version bump was deferred to integration with phases 3 and 7 by the controller's brief. graft-pack 0.1.1 is done.

**Where reality diverged.**
- graft's parser requires options before `--`, so the doc's literal order was wrong.
- The doc's 6-character `--help` prompt never reaches graft, because the hook's gate needs 12 characters.
- The multi-path guard was built as a dispatcher that re-runs the single-path body. This keeps phase 3's log-line hunk merge-clean.

**Deferred to integration** (from review):
- Name matching folds case for `dist`, `build` and `coverage` too, so a path like `src/components/Coverage/…` is now blocked. Fold case only for `.git` and `node_modules`. Fix this before the PR.
- `protect-sensitive-files.test.sh` will conflict textually with phase 3. Keep both blocks.
- Minor: when `tool_input` is not an object, the guard still fails open (theoretical).
- Minor: the wiki warning is logged twice through a symlink.
- Minor: `scope_root_for` re-reads `project.json` for each file at SessionEnd.

**Found.** Git clean/smudge filter drivers can still run during `git diff` in an in-scope repo. Note this for the phase-12 re-audit.

**Blocked calls.** 3, all from the worktree-isolation guard:
- `git -C <wt>` was refused; plain `git` worked.
- A python heredoc that mentioned git was refused; the Edit tool worked.
- A `bash -c` one-liner was refused; it became a scratch script.

**Delegation cost.**
- Executor (`core:implementation-agent`): about 45 min, 146 tool calls.
- Reviewer (`core:code-reviewer`): about 3 min.
- Dollar cost was not reported.

**What would have made this cheaper.** The plan should have checked graft's option-before-`--` rule and the hook's 12-character prompt gate, which would have saved a test-design round.

### Close-out 2026-10-25
- On main 2f955fae: `check-plugin-versions.sh` exit 0, `scan-flavor.sh` clean, `shellcheck -S error` over plugins/ and scripts/ exit 0.
