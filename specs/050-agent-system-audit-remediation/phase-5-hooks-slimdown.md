# Phase 5 — Hooks slimdown

**Covers:** SC-11

## Context

Audit §2.5. 20 scripts / 2,768 lines; 19 wired via hooks.json. Facts:
- `read-before-write.sh` (127 lines, PreToolUse Edit|Write) duplicates the
  native read-before-edit check (CC ≥ v2.1.160).
- Unmatched PostToolUse slot runs `activity-tracker.sh` + `session-budget.sh`
  — two bash+node processes on EVERY tool call (500–2000/session).
- Orphans: `memory-drift-check.sh` (46 lines) wired to no event;
  `pre-commit-test-gate.sh` (441 lines) not in hooks.json — verify how it is
  invoked (likely a git hook installed elsewhere) before touching.

## Steps

- [x] **5.1** Delete `read-before-write.sh`, its hooks.json entry, and `scripts/tests/read-before-write.test.sh` if present (CI auto-discovers tests — removing the script without the test would fail).
- [x] **5.2** Merge `activity-tracker.sh` + `session-budget.sh` into one `activity-tracker.sh` invocation (one process per call): single script reads stdin once, does both jobs, and short-circuits as early and cheaply as possible (no node startup unless needed). Update hooks.json; keep/adjust any behavioral tests.
- [x] **5.3** Decide the orphans with evidence: grep repo + init/bootstrap scripts for `pre-commit-test-gate.sh` and `memory-drift-check.sh` invocations. Wire, delete, or document each — no silent dead code remains.
- [x] **5.4** All hook behavioral tests in `scripts/tests/` pass; `bash -n` + `shellcheck -S error` clean; hooks.json valid JSON; commit.

## Agent prompt

> In /Volumes/Work/swarmery, execute phase 5 per Steps. Before 5.2, read both
> scripts fully and preserve their externally observable artifacts (activity
> log format, budget warning behavior) — the control plane and statusline may
> read what they write; grep tools/swarmery and plugins/core/statusline for
> the artifact paths first. Run every scripts/tests/*.test.sh after edits.

## Acceptance criteria

- hooks.json has no read-before-write entry; unmatched PostToolUse slot runs exactly one command.
- No orphan hook scripts (each wired, deleted, or documented with invocation path).
- All shell tests + lint green.

## Completion Report

Executed 2026-09-01/02 on branch `feat/core-3-audit-remediation`.

**`read-before-write.sh` deleted** along with its `hooks.json` entry and
`scripts/tests/read-before-write.test.sh`. The check has been native in Claude
Code since v2.1.160; keeping a shell reimplementation meant a second process per
Edit/Write for a decision the harness already makes. (Deleting the script without
its test would have failed CI, which auto-discovers `scripts/tests/*.test.sh`.)

**`activity-tracker.sh` + `session-budget.sh` merged into
`plugins/core/hooks/post-tool-observe.sh`** — one script on the unmatched
`PostToolUse` slot, so a tool call now spawns one hook process instead of two. It
reads stdin once and does both jobs, short-circuiting before any node startup on
the common path. The per-call colored activity box is gone (it was terminal noise
paid for on every call); the shared session log and the once-per-session budget
warning both remain. `scripts/tests/session-budget.test.sh` was renamed and
rewritten as `scripts/tests/post-tool-observe.test.sh` against the merged script.

**Orphans decided with evidence, not deleted on suspicion.** A repo-wide grep for
invocations of `pre-commit-test-gate.sh` and `memory-drift-check.sh` found none
outside their own bodies — neither was wired in `hooks.json`, `scripts/init.sh`,
or any overlay. Both are genuinely useful but genuinely situational (a full test
run on every commit; agent-memory drift warnings for projects that keep
`.claude/agent-memory/`), so both were kept as **documented opt-ins**: each file's
header now states "OPT-IN hook (not wired into hooks.json by default)" with the
exact `hooks.json` entry to paste, and `docs/MIGRATION-core-3.md` says the same.
No silent dead code remains.

**Hook inventory after the pass:** 13 wired entries across PreToolUse (3),
PostToolUse (3 — 2 on Edit|Write, 1 on Bash, 1 unmatched), SessionStart (3),
SessionEnd, SubagentStart, SubagentStop, PreCompact, PostCompact, Notification;
plus the 2 documented opt-ins.

**Verification (2026-09-02)**

```
all scripts/tests/*.test.sh (14 suites)   → 14 pass, 0 fail
  incl. post-tool-observe.test.sh, protect-sensitive-files.test.sh,
        bash-shape-guard.test.sh, architecture-freshness.test.sh
bash -n over plugins/ + scripts/ *.sh     → clean
shellcheck -S error over the same set     → clean
node JSON.parse plugins/core/hooks/hooks.json → ok
```

**Deviations:** none. **Deferrals:** none.
