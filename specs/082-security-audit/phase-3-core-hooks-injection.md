# Phase 3 — Core hooks: injection fixes
Status: Done
**Covers:** SC-7, SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/core-hooks-injection` · **Depends on:** — · **Estimate:** 4–6h
**Verify:** normal
**Review:** on

## In plain words

The core plugin's small helper scripts run around every agent action. Several of them paste outside text, such as file names, folder names and commit file lists, straight into commands. A file name crafted the right way therefore makes a desktop notification run a hidden command. They also keep a log of every shell command in a shared folder that any user of the machine can read or tamper with. After this phase the scripts treat that text strictly as text, the log moves into a private folder only you can open, and a login token no longer shows up in the system's process list. Users notice nothing except that the log file has moved.

## Goal

Close P1-4, M-5, M-7, M-8, M-11 and L-8, plus the statusline `%b` and protect-sensitive-files JSON-log hardening items. Bump core.

## Files to Modify

- `plugins/core/hooks/notify-completion.sh` (`:14-51`): every `osascript -e "display notification \"…\""` becomes argv. The `notify-send` branch already passes argv; keep it.
- New `plugins/core/hooks/lib/session-file.sh`: `swarmery_run_dir` (= `${SWARMERY_RUN_DIR:-$HOME/.swarmery/run}`, `umask 077; mkdir -p; chmod 700`) and `swarmery_session_file` (honours the existing `SWARMERY_SESSION_FILE` override). It is sourced by `post-tool-observe.sh:43`, `session-start.sh:120`, `subagent-start.sh:29,33,43`, `subagent-stop.sh:47,71`, `pre-compact.sh:11`, `post-compact.sh:11`, `post-model-switch.sh:27`, `notify-completion.sh:16`, `session-summary.sh` (its `SESSION_FILE`), and `plugins/core/statusline/statusline.sh:311`. Grep `claude-session-` and `/tmp/claude-` again so no writer or reader is missed.
- `subagent-start.sh:43` agent-tracking file: `mktemp "$(swarmery_run_dir)/agent.XXXXXX"`. `post_bash_index_check.sh:61`: sanitize the session id (`tr -cd 'A-Za-z0-9_-'`) and put the file in the run dir.
- `pre-commit-test-gate.sh` (`:235-358`): `/tmp/_pcg_*.$$` becomes a single `mktemp -d` work dir removed by `trap`. `:351` becomes `printf '%s\0' … | xargs -0 -I{} shellcheck -- "$REPO/{}"` (no `sh -c`; missing files filtered in bash first).
- `session-start.sh:22,28` and `memory-drift-check.sh:20`: `PJ="$PROJECT_JSON" node -e '…require(process.env.PJ)…'`, the pattern of `architecture-freshness.sh:103`.
- `plugins/core/statusline/fetch-fable-usage.sh:88`: the header goes via stdin (`printf 'Authorization: Bearer %s\n' "$1" | curl … -H @-`, which curl supports since 7.55; check `curl --version` and fall back to `--config -`).
- `plugins/core/hooks/pre-model-switch.sh:128`: URL-encode `to_model`, reusing the python one-liner pattern of `session-context-bridge.sh:114` with argv.
- `plugins/core/statusline/statusline.sh:529-573`: untrusted fields (weather, session name, branch, PWD) are stripped of control chars (`tr -d '\000-\037\177'`) and printed through `%s` slots. Colour codes stay in the format string.
- `plugins/core/hooks/protect-sensitive-files.sh:229`: build the JSON line with `jq -nc --arg …`.
- `post-tool-observe.sh`: cap the logged `cmd` at 500 chars.
- `plugins/core/.claude-plugin/plugin.json` and `.claude-plugin/marketplace.json` `metadata.version`: next core minor above main at landing.

## Copy-paste Agent Prompt

```
Fix injection and temp-file issues in the core plugin's hooks. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/core-hooks-injection. Public repo: PR text says "pass notification text as argv; move the session log to a private dir", with no exploit recipe; never reference SECURITY-AUDIT-2026-10-22.md. Vendor-neutral rules apply (docs/NEUTRALITY.md): no brand tokens in plugins/**.

Read first: CLAUDE.md (Hard rules), plugins/core/hooks/notify-completion.sh, post-tool-observe.sh, session-start.sh, subagent-start.sh, subagent-stop.sh, pre-commit-test-gate.sh (lines 220-360), memory-drift-check.sh, architecture-freshness.sh (lines 95-115, the env-var pattern), pre-model-switch.sh (lines 115-135), session-context-bridge.sh (line 114), plugins/core/statusline/statusline.sh (lines 300-320, 520-575), plugins/core/statusline/fetch-fable-usage.sh, scripts/tests/post-tool-observe.test.sh (test style), and this doc's Files to Modify.

Tasks:
1. Write scripts/tests/notify-completion.test.sh FIRST. Stub osascript with a PATH shim that records its argv to a file; feed a session file whose last .file is `a" & (do shell script "touch PWNED") & ".txt`; assert the recorded script source contains no part of the file name, the name arrives as one argv item, and PWNED is not created. Confirm it FAILS on the current hook.
2. Fix notify-completion.sh with `osascript -e 'on run argv' -e 'display notification (item 1 of argv) with title (item 2 of argv) subtitle (item 3 of argv) sound name (item 4 of argv)' -e 'end run' -- "$text" "$title" "$subtitle" "$sound"`. The test passes.
3. Add hooks/lib/session-file.sh and switch every writer and reader listed above to it; extend post-tool-observe.test.sh to assert the run dir is 0700, the session file 0600, and that a pre-planted /tmp/claude-session-<today>.jsonl is NOT written to.
4. Fix pre-commit-test-gate.sh (mktemp dir + trap, xargs -0 without sh -c). Add scripts/tests/pre-commit-test-gate.test.sh with a staged file named `a';touch PWNED;'.sh` and assert PWNED is not created.
5. Fix the node -e path interpolations (M-7) and add a case to an existing test (or a new scripts/tests/session-start-quote.test.sh) with a project dir containing a single quote.
6. Fix fetch-fable-usage.sh (extend scripts/tests/statusline-fable.test.sh: a curl shim asserts the token is not in argv), pre-model-switch.sh URL encoding (extend scripts/tests/model-switch-hooks.test.sh), the statusline %s/control-char strip (a test that feeds a branch name containing ESC), and the protect-sensitive-files jq log line.
7. Bump the core plugin.json minor plus marketplace metadata.version, and run scripts/check-plugin-versions.sh.
8. Live check (hooks cross the engine boundary): write scripts/tests/live-core-hooks.sh. It makes a scratch project under `mktemp -d`, sets SWARMERY_RUN_DIR to a scratch dir, runs `claude -p "create a file named live.txt containing ok" --plugin-dir <repo>/plugins/core --permission-mode acceptEdits` there, and asserts that the session log exists under the scratch run dir with mode 600 and that nothing new appeared under /tmp/claude-session-*. It must not use the operator's live daemon or edit their settings.
Do NOT: change hook semantics beyond these fixes; touch P1-6 confinement or protect-sensitive-files matching logic (phase 4 owns them).

Verify (each is one command):
- bash /Volumes/Work/swarmery/scripts/tests/notify-completion.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/post-tool-observe.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/pre-commit-test-gate.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/statusline-fable.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/model-switch-hooks.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/session-summary-rotation.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/run-suites.sh
- bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
- bash /Volumes/Work/swarmery/scripts/tests/live-core-hooks.sh
- shellcheck -S error each touched .sh file (one invocation per file, absolute path)

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip each satisfied criterion - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR). You are done when all other criteria are ticked. After the live check, tick it and append the evidence under "### Live check <date>" in this doc right away. Then fill ## Completion Report (what shipped, commits, verification output, deviations, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first edit.

Report back: commits, the test outputs, the new session-log location, and the core version taken.
```

## Dependencies

None. Phase 4 builds on `lib/session-file.sh` and touches the same files, so it runs after this phase.

## Acceptance Criteria

- [x] `notify-completion.test.sh` failed before the fix (output in the report) and `bash /Volumes/Work/swarmery/scripts/tests/notify-completion.test.sh` exits 0 now
- [x] `grep -rn '/tmp/claude-session\|/tmp/claude-agent\|/tmp/claude-hook-payload\|/tmp/_pcg_' /Volumes/Work/swarmery/plugins/core` returns no writer (comments excepted), and `post-tool-observe.test.sh` asserts a 0700 dir and a 0600 file
- [x] `bash /Volumes/Work/swarmery/scripts/tests/pre-commit-test-gate.test.sh` exits 0 (hostile file name, no execution) and `grep -c 'sh -c' /Volumes/Work/swarmery/plugins/core/hooks/pre-commit-test-gate.sh` prints 0
- [x] no `require('$` remains: `grep -rn "require('\\$" /Volumes/Work/swarmery/plugins/core/hooks` returns nothing, and the quote-in-path test passes
- [x] the statusline-fable test asserts the token is absent from curl argv; the model-switch test covers URL encoding; the statusline control-char test passes
- [x] core `plugin.json` and marketplace `metadata.version` bumped; `bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh` exits 0; `bash /Volumes/Work/swarmery/scripts/scan-flavor.sh` reports clean
- [x] `shellcheck -S error` passes on every touched script
- [x] live check with `--plugin-dir` in a scratch project: `bash /Volumes/Work/swarmery/scripts/tests/live-core-hooks.sh` exits 0 (evidence under `### Live check <date>`)
- [x] [LAND] phase PR merged into main (#627, verified merged 2026-10-23)

## Notes

- After merge the operator's cache picks this up via `scripts/sync-cache.sh` (post-commit on main). Any existing `/tmp/claude-session-*.jsonl` files are left for the OS to clean.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [plugins/core/hooks, plugins/core/statusline, scripts/tests]
files: [plugins/core/hooks/notify-completion.sh, plugins/core/hooks/lib/session-file.sh, plugins/core/hooks/pre-commit-test-gate.sh, plugins/core/statusline/statusline.sh, plugins/core/statusline/fetch-fable-usage.sh]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["a reader of the old /tmp path is missed (statusline session count)", "osascript argv form differs across macOS versions", "live check costs a real claude -p run"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-22T08:21:01Z
areas: [plugins/core/hooks, plugins/core/statusline, plugins/core/commands, scripts/tests]
size_band: L
duration_band: 90m-4h
outcome: done_with_concerns
risks: ["statusline-account-chip byte-parity test diffs vs HEAD on the session count while /tmp and run dir disagree", "live claude -p may be refused in this sandbox", "osascript branch on Linux CI needs OSTYPE forcing", "xargs quote processing may mask the old injection; the test name must survive it"]
confidence: 0.65
```

### Live check 2026-10-22

`bash scripts/tests/live-core-hooks.sh` ran a real `claude -p` (CLI 2.1.308) with `--plugin-dir <worktree>/plugins/core`. The run was isolated by `--setting-sources project`, `--strict-mcp-config`, `--no-session-persistence`, model haiku, `--max-budget-usd 1` and `SWARMERY_PORT=1`.

All 9 checks passed, 0 failed:
- claude exited 0 and the session wrote `live.txt`;
- the session log was written to the scratch run dir; that dir is mode 700 and the log is mode 600;
- post-tool-observe logged the write;
- session-start marked the start;
- no new `/tmp/claude-session-*` file was created, and no `/tmp` line names the scratch project.

## Completion Report

**What shipped.**
- **New `plugins/core/hooks/lib/session-file.sh`:** the private run dir `${SWARMERY_RUN_DIR:-$HOME/.swarmery/run}`. It is created 0700 with an owner check, and the session file is created 0600. If HOME is unusable, hooks fail soft to `/dev/null`. The `SWARMERY_SESSION_FILE` override still works.
- **Session-file users:** every writer and reader of the old `/tmp` session file now goes through `session-file.sh`. That covers 12 hooks, the statusline, `/dashboard` and `/land`.
- **notify-completion:** text is passed to `osascript` as argv (`on run argv`) and never as script source.
- **pre-commit-test-gate:**
  - temp files now live in one `mktemp -d` scratch dir with an EXIT trap;
  - `sh -c` is removed;
  - shellcheck runs once through `xargs -0 shellcheck --`.
- **Project-path injection:** `session-start.sh` and `memory-drift-check.sh` pass the path via env (`PJ=… node -e '…process.env.PJ…'`).
- **Token handling:** `fetch-fable-usage.sh` sends the token header over stdin (`-H @-`), falling back to `--config -`.
- **Encoding and sanitising:**
  - `pre-model-switch.sh` URL-encodes the model id (jq `@uri`);
  - the statusline strips control characters from untrusted fields;
  - the protect-sensitive-files log line is built with `jq -nc --arg`;
  - post-tool-observe caps logged commands at 500 characters.
- **Version:** core is bumped to 3.17.0 in `plugin.json` and the marketplace `metadata.version`. This will be reconciled with phase 7 at integration.

**Files.** 27 changed and 6 new, +966/−118. The diff is in `reports/phase-3-diff.txt`.

**Recovery.** While this phase waited for acceptance, the worktree janitor removed its agent worktree `agent-a6c97a722d16ec838`. It first saved the work to branch `salvage/agent-a6c97a722d16ec838-20261022` (`4a471b97`). The controller checked that the salvage content is identical to the reviewed diff, apart from two `.phase-reports` files. The work was then restored onto branch `fix/core-hooks-injection` in `scratchpad/wt-p3`. It is uncommitted.

**Verification** (controller, in the restored tree, with `SWARMERY_RUN_DIR` sandboxed):
- These tests all exit 0: `notify-completion`, `post-tool-observe`, `pre-commit-test-gate`, `session-start-quote`, `statusline-fable`, `model-switch-hooks`, `statusline-control-chars` and `protect-sensitive-files`.
- Greps over `plugins/core` find no `/tmp` writers outside comments, no `sh -c` in the gate, and no `require('$`.
- `check-plugin-versions` is consistent and `scan-flavor` is clean.
- `shellcheck -S error` passes on every touched script.

The executor's before/after counts:

| Suite | Before | After |
|---|---|---|
| notify-completion | 2/4 | 6/0 |
| pre-commit-test-gate | 9/4 | 13/0 |
| session-start-quote | 1/3 | 4/0 |
| statusline-control-chars | 1/6 | 7/0 |

Independent review (`core:code-reviewer`): SPEC PASS and code QUALITY PASS. Its one blocker, report files staged in the index, was caused by the controller's own `git add -N` and is fixed.

**Where reality diverged.**
- The osascript call branches when the subtitle or sound is empty.
- The agent stamp file is named `claude-agent-<type>.XXXXXX`, so the stop hook can pair it with its start.
- One `xargs -0` call replaces the per-file `-I{}` form.
- jq `@uri` is used instead of python.
- The control-character strip is pure bash.
- Extra readers had to move: `dashboard.md`, `land.md`, README and the account-chip test.

**Deferred.**
- Other fixed-name state still lives under `${TMPDIR:-/tmp}`: hook markers, guard logs and statusline caches.
- `/dashboard`, `/land` and `session-summary.sh:672` ignore `SWARMERY_SESSION_FILE`.
- `post-tool-observe` now does a `chmod` on every call; skip it when the dir is already 0700.
- Staged file names that contain `"` or `\` skip shellcheck (this predates the phase).

**Blocked calls.** 3, all from the worktree guard: `git -C`, a `printf | od` probe and a python heredoc. They were redone as plain `git`, a scratch script and the Edit tool.

**Delegation cost.**
- Executor (`core:implementation-agent`): 2 runs, about 57 min, 231 tool calls.
- Reviewer (`core:code-reviewer`): about 5 min.
- Dollar cost was not reported.

**What would have made this cheaper.** Committing each accepted phase right away would have avoided the worktree loss and the salvage restore.
