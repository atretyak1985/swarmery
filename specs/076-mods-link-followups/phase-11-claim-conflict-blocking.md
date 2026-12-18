# Phase 11 — Opt-in claim-conflict blocking in swarmery-link
Status: Done
**Covers:** SC-16
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/claim-conflict-blocking` · **Depends on:** 8, 10 · **Estimate:** M (1 day)
**Verify:** normal
**Review:** on

## Goal

Follow-up 4. Today, when two sessions claim the same file, they only get an
advisory line beneath the answer
(`tools/swarmery/docs/mods-link-protocol.md` §Claims: "Conflicts are advisory").
Add an opt-in option that stops a write tool call on a path another live session
holds:
- `ask` where a person can answer;
- `deny` where nobody can.

## Files to Create / Files to Modify

- `plugins/swarmery-link/.claude-plugin/plugin.json` `userConfig`: add
  `claimConflicts`, a string `off | ask | deny`, default `off`. Describe it as
  "ask in default/acceptEdits/plan, refuse in auto/dontAsk/bypassPermissions".
  Bump the minor version (next above `origin/main`, e.g. 0.7.0).
- `plugins/swarmery-link/hooks/register.ts`: in the `tool.check` path for write
  tools, call `claimPath` (`hooks/lib/swarm.ts:72`) and then `conflictsFor`
  (`lib/swarm.ts:121`) against the live `$.store` entries of other sessions.
  - `off`: nothing changes. The claim still happens after the call, as today.
  - `ask`: a native ask with the reason `swarmery-link: <path> is being edited by
    session <short id>`.
  - `deny`: deny with the same reason.
  - `ask` in `auto`/`dontAsk`/`bypassPermissions`: deny. Learn the mode from the
    `classic.*` events the way guard-pack does
    (`plugins/guard-pack/hooks/prodguard.ts:95-106`, which records
    `permission_mode` per loop). With the mode unknown, ask.
  - Order against the approvals hook (`hooks/approvals.ts`): run the conflict
    check first, so a denied call never opens a dashboard approval.
- Tests in `plugins/swarmery-link/hooks/swarm.test.ts`: off / ask / deny × mode
  (default, auto, unknown), a stale (>30 min) claim that never blocks, and the
  session's own claim that never blocks.
- Docs:
  - `plugins/swarmery-link/README.md` options table;
  - `docs/MODS.md` options (swarmery-link) and `docs/uk/MODS.md`;
  - `mods-link-protocol.md` §Claims: "advisory unless `claimConflicts` is set".

## Implementation Details

- Operator decision O-2 (README) is the location: swarmery-link, not guard-pack.
  guard-pack makes no network or token use, and the registry is swarmery-link's
  `$.store` (`CLAIMS_PREFIX`, `lib/swarm.ts:13`).
- A Bash command cannot be checked for its target path. Only the tools that
  `claimPath` recognises are guarded; state that in the README.

**Live check (pre-[LAND], dev daemon, lesson 4).** Use `:7788` with a scratch DB
and workspace, two sessions with `--plugin-dir plugins/swarmery-link`, and the
option set via `--settings` (`pluginConfigs`, G1). Session A writes `shared.txt`
and holds its turn. Then:
- (1) B in default mode with `claimConflicts:"ask"` gets the native dialog with
  the reason.
- (2) B in auto mode with `"ask"` is refused with the reason, and the file is
  unchanged.
- (3) `"off"` keeps today's advisory line.

Append evidence after each check.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (if isolated, replace this prefix with your worktree root everywhere). Branch: feat/claim-conflict-blocking from origin/main (phases 8 and 10 merged).
Read first: plugins/swarmery-link/hooks/{register.ts,approvals.ts,swarm.test.ts,lib/swarm.ts,lib/approvals.ts}; plugins/swarmery-link/.claude-plugin/plugin.json; plugins/guard-pack/hooks/prodguard.ts (+ test) for the mode logic; tools/swarmery/docs/mods-format.md M3/M5; docs/MODS.md; tools/swarmery/docs/mods-link-protocol.md §Claims.

Tasks (one checkbox each):
1. Option + check + mode handling.  2. Tests.  3. Docs (en+uk) + version bump.  4. Live check (1)-(3), appending evidence after EACH.  5. Verify.

Verify (file-backed):
- bash /Volumes/Work/swarmery/scripts/tests/mods-ci.test.sh
- bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/docsfs

Do NOT: change the default (off); block Bash; touch guard-pack; edit user settings; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc (the path your execution contract gave you). The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: neither tick nor perform them (no push, no PR, no production access); report done once every other criterion is ticked. After reading the code and before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`. When the last executable criterion is ticked, fill `## Completion Report` (≤50 lines) incl. the three mandatory fields Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty (exact wording: workspace-plans/resources/plan-format.md).

Report back: test matrix result, live-check outcomes.
```

## Dependencies

Phase 8 (the same plugin version line) and phase 10 (MODS.md options section).

## Acceptance Criteria

- [x] `claimConflicts` appears in `plugins/swarmery-link/.claude-plugin/plugin.json` with default `off`; `check-plugin-versions.sh` exits 0
- [x] Tests for off/ask/deny × default/auto/unknown, the stale claim and the own claim pass (`bash /Volumes/Work/swarmery/scripts/tests/mods-ci.test.sh` exits 0)
- [x] `grep -n "claimConflicts" /Volumes/Work/swarmery/docs/MODS.md /Volumes/Work/swarmery/docs/uk/MODS.md /Volumes/Work/swarmery/tools/swarmery/docs/mods-link-protocol.md` matches in all three
- [x] Live check (1): default mode + ask → native dialog raised by the mod's ask, with the reason in the engine verdict (`allow -> ask by plugin swarmery-link: <reason>`); evidence appended. *Reworded 2026-10-19 by decision D-11a: Claude Code 2.1.303 never renders a tool.check ask reason in the native dialog, so "with the reason" in the dialog is not achievable from a mod; surfacing it to the person is follow-up F-11a.*
- [x] Live check (2): auto mode + ask → refused, file unchanged; evidence appended
- [x] Live check (3): off → advisory line only; evidence appended
- [x] [LAND] PR for feat/claim-conflict-blocking merged into main — #608 → 571aef14 (landed from feat/claim-conflict-blocking-land; gh api .merged=true 2026-10-20)

## Notes

If the operator rejects O-2, re-plan this phase. Do not move it into guard-pack
silently.

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T16:00:00Z
areas: [plugins/swarmery-link/hooks, docs]
files: [plugins/swarmery-link/hooks/register.ts, plugins/swarmery-link/.claude-plugin/plugin.json, docs/MODS.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["tool.check ordering with approvals hook", "mode unknown before first classic event"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-19T16:45:00Z
areas: [plugins/swarmery-link/hooks, plugins/swarmery-link, docs, tools/swarmery/docs]
files: [plugins/swarmery-link/hooks/register.ts, plugins/swarmery-link/hooks/swarm.ts, plugins/swarmery-link/hooks/lib/swarm.ts, plugins/swarmery-link/hooks/swarm.test.ts, plugins/swarmery-link/.claude-plugin/plugin.json, plugins/swarmery-link/README.md, docs/MODS.md, docs/uk/MODS.md, tools/swarmery/docs/mods-link-protocol.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["a denied call's claim (made in tool.call before the check) would block the holder back: claims must move after the call in ask/deny", "the conflict tool.check must sit beneath approvals' so a deny never reaches the dashboard", "userConfig string `options` must pass validate --strict", "live (1) needs an interactive expect-driven dialog capture; (2) depends on classic events carrying permission_mode in -p auto"]
confidence: 0.55
```

## Completion Report

### Live check 2026-10-19

Setup:
- Dev daemon `0.2.2-36-ge9b1ce6a`, `serve -port 7789`, scratch `dev.db`, projects and wsroot, `SWARMERY_WTJANITOR=0`.
- Sessions ran with `--plugin-dir <wt>/plugins/swarmery-link` (0.7.0). Options were set with `--settings` `pluginConfigs` (`swarm:true`, `claimConflicts` off or ask, `daemonUrl :7789`).
- Holder A (`e6c1fcd9`, `-p` bypassPermissions, off) wrote `proj/shared.txt` = `A-original` and then held its turn on a flag-file wait.
- Evidence files: `/private/tmp/claude-501/-Volumes-Work-swarmery/1b9adc96-ee28-4902-a619-6622e99b3fe3/scratchpad/live/` (`ev-check1-*.txt`, `ev-check2.txt`, `ev-check3.txt`, `dev.db`).

- **(1) ask, interactive (expect PTY).**
  - Default mode: the native dialog "Do you want to overwrite shared.txt?" appeared. Esc gave "User rejected write to shared.txt" and the file stayed `A-original`.
  - acceptEdits run, which isolates the mod's effect. The engine debug log shows `14:42:50.929Z tool.check Write …: allow -> ask by plugin swarmery-link: swarmery-link: …/proj/shared.txt is being edited by session e6c1fcd9`, followed by the same native dialog. The file was unchanged, and no claim row was left behind (only release-all rows 31/55/67).
  - The orchestrator re-grepped the log line in the evidence dir.
  - The reason text is **not** rendered in the dialog: `grep -c "edited\|e6c1fcd9"` on the PTY logs = 0. This is engine behaviour, the same as phase 5's prod-deploy check.
- **(2) ask, `-p --permission-mode auto`** (B `6bb0a48a`): `system/permission_denied` with `decision_reason_type=hook` and `decision_reason="swarmery-link: …/proj/shared.txt is being edited by session e6c1fcd9"`. The tool_result has `is_error=true` with "Permission to use Write denied by plugin swarmery-link: …", and `shared.txt` is still `A-original`. PASS.
- **(3) off, interactive acceptEdits** (B `6b10882f`): the mod registered no tool.check, and the Write went through without a dialog. The advisory line appeared: `⚠ …/proj/shared.txt is also being edited by session e6c1fcd9`. `link_events` show 61 claim, 62 conflict `{"otherSession":"e6c1fcd9-…"}` and 64 release. PASS.

**Decision D-11a (orchestrator, 2026-10-19, under the operator's standing delegation):** live check (1) is reworded to what a mod can achieve: the native dialog is raised by the mod's ask, and the reason reaches the engine verdict. Showing the reason to the person in the dialog is not possible from `tool.check` on CC 2.1.303. **F-11a (follow-up):** surface the reason another way, for example an advisory line beneath the answer when `claimConflicts` asks, and note the limit in the swarmery-link README.

**Shipped:** `e9b1ce6a`, a clean cherry-pick of `9305413e` onto origin/main `f0c8bdac`. swarmery-link goes 0.6.3 → 0.7.0, with the `claimConflicts` option (`off|ask|deny`, default `off`).
- One `tool.check` handles the conflict before approvals, so a refused write never reaches the dashboard.
- `ask` becomes `deny` in auto, dontAsk and bypassPermissions. The mode is read from the classic.* `permission_mode`, and an unknown mode asks.
- With the option on, the claim is made after the call, so a declined write leaves no claim.
- Docs updated: README, `docs/MODS.md` (en and uk), and `mods-link-protocol.md` §Claims.

**Verification:**
- `mods-ci.test.sh` exits 0: swarmery-link 228 pass, including 20 claimConflicts tests, and 4/0 suites.
- `check-plugin-versions.sh` exits 0 (16 plugins).
- `scan-flavor` ✓ clean.
- `go test ./internal/docsfs` ok.
- The claimConflicts grep matches `docs/MODS.md:89`, `docs/uk/MODS.md:89` and `mods-link-protocol.md:870-871`.
- `make build` exits 0.

**Where reality diverged:**
- A bare `sleep` is refused inside a model's Bash call, so the holder waits on a flag file instead.
- Default mode cannot tell the mod's ask from the engine's own ask, so an acceptEdits run was added.
- The ask reason is never rendered in the dialog.

**Found:**
- The first interactive run opened the proposed diff in the operator's running IDE through auto-connect. It was rejected with Esc and nothing was written. Later runs set `CLAUDE_CODE_AUTO_CONNECT_IDE=false`.
- Agent-launched interactive sessions inherit `CLAUDE_CODE_CHILD_SESSION`, so they keep no transcript.

**Blocked calls:** the worktree guard refused `git -C <worktree>`, and plain `git` run from the worktree root worked. The harness refused a bare `sleep 590` in session A.

**Delegation cost:**

| agent | wall-clock | cost |
|---|---|---|
| @implementation-agent (rebase + gates + 3 live checks) | ~13.7 min | not reported |

**What would have made this cheaper:** a standing two-session live-check recipe (flag-file holder, ANSI-tolerant expect, `--debug-file`, IDE auto-connect off), plus the known fact that the engine never renders tool.check ask reasons.
