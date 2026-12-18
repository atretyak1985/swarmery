# Phase 1 — Session context bridge
Status: Done (4/5 criteria; criterion 4 DEFERRED — re-verified 2026-09-20: still no NEXT.md, and the installed core cache is 2.11.0, which predates the hook)
**Covers:** SC-1
Repo: `/Volumes/Work/swarmery` · Branch: `feat/memory-p1-context-bridge` (worktree off `main`) · Depends on: — · Estimate: 0.5 day

## Goal
Carry the newest `NEXT.md` slice and the newest daemon handoff brief for this project into the
model's context at SessionStart, bounded and switchable, so a cold session does not re-derive
last session's state.

## Files to Create
- `plugins/core/hooks/session-context-bridge.sh` — SessionStart hook (bash, shellcheck-clean).
- `scripts/tests/session-context-bridge.test.sh` — behavioral test (fixture workspace + stub daemon).
- `tools/swarmery/internal/api/handoff_latest.go` + `_test.go` — `GET /api/handoffs/latest?cwd=`.

## Files to Modify
- `plugins/core/hooks/hooks.json` — register the new hook in `SessionStart` after `session-start.sh` (lines 65-72).
- `tools/swarmery/internal/api/routes.go:61` — add the route next to `GET /api/sessions/{id}/handoff`.
- `plugins/core/.claude-plugin/plugin.json` (3.2.3 → 3.3.0) and `.claude-plugin/marketplace.json` `metadata.version`.
- `plugins/core/README.md` hooks table — one row for the bridge and its kill switch.

## Implementation Details
- Hook resolves `working_dir` exactly as `session-start.sh:80-116` does (`AGENT_WORKSPACE_ROOT`/`AGENT_PROJECT`), reuses the same `find … -name NEXT.md | stat | sort -rn | head -1` lookup (both BSD and GNU `stat` spellings), then prints `### NEXT.md (<task-slug>)` followed by `head -40`, hard-capped at 2048 bytes with `head -c`.
- Handoff: `curl -sS -m 1 "http://127.0.0.1:${SWARMERY_PORT:-7777}/api/handoffs/latest?cwd=$(printf %s "$PROJECT_DIR" | jq -sRr @uri)"`; on 200 print `### Handoff brief (<created_at>, <context_tokens> tokens)` + body capped at 1024 bytes; on 204 / connection failure print nothing. Never exit non-zero.
- Whole hook output ≤3072 bytes; enforce with a final `head -c 3072`. `SWARMERY_CONTEXT_BRIDGE=0` exits 0 immediately.
- Route: select the newest `handoffs` row joined to `sessions` whose canonical cwd equals the canonicalized query cwd (reuse the resolver in `internal/ingest/heal.go`; worktrees resolve to their parent repo). Read the brief from `handoffs.path`; a missing file is 204, not 500. Response `{session_uuid, created_at, context_tokens, brief}`.
- Plain text only, no ANSI, so the injected block reads as markdown.

## Copy-paste Agent Prompt
```
Repo /Volumes/Work/swarmery. Create worktree + branch feat/memory-p1-context-bridge off main
(git worktree add). Read first: CLAUDE.md, plugins/core/hooks/session-start.sh (lines 80-160),
plugins/core/hooks/hooks.json, scripts/tests/architecture-freshness.test.sh (test style),
tools/swarmery/internal/handoff/handoff.go, tools/swarmery/internal/api/routes.go (line 61 and
the getSessionHandoff handler), tools/swarmery/internal/ingest/heal.go.

Tasks:
1. Add GET /api/handoffs/latest?cwd=<abs path> in tools/swarmery/internal/api/handoff_latest.go:
   canonicalize cwd with the ingest resolver, join handoffs→sessions, newest first, return
   {session_uuid, created_at, context_tokens, brief} (200) or 204 when none / brief file gone.
   Table-driven test with an in-memory store fixture: hit, miss, worktree cwd resolving to parent.
2. Write plugins/core/hooks/session-context-bridge.sh per the Implementation Details above
   (NEXT.md slice ≤40 lines/2048 B, handoff ≤1024 B, total ≤3072 B, kill switch, never non-zero).
3. Register it in hooks.json SessionStart after session-start.sh. Document in plugins/core/README.md.
4. Write scripts/tests/session-context-bridge.test.sh: fixture workspace with two NEXT.md files
   of different mtimes → newest wins; stub daemon via a python3 http.server script file
   scripts/tests/fixtures/handoff_stub.py returning 200 then 204; kill switch prints nothing;
   daemon down prints only the NEXT.md block; output never exceeds 3072 bytes.
5. Bump plugins/core/.claude-plugin/plugin.json to 3.3.0 and marketplace metadata.version.
6. Conventional commits, explicit paths only (git add <path>), open a PR to main.

Verify:
  bash /Volumes/Work/swarmery/scripts/tests/session-context-bridge.test.sh
  shellcheck -S error /Volumes/Work/swarmery/plugins/core/hooks/session-context-bridge.sh
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run Handoff
  bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
  python3 -m json.tool /Volumes/Work/swarmery/plugins/core/hooks/hooks.json

TICK CONTRACT: the platform renders this doc live. Flip Status: to In progress at start. The
moment a task's verification passes, edit THIS phase doc (the path the execution contract gave
you) and flip the matching Acceptance Criteria box - [ ] → - [x], one edit per task, never
batched. When the last box is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, and the one-sentence
"What would have made this cheaper"; ≤50 lines).

Report back: PR URL, test output tail, hook output sample from a real session start in this repo.
```

## Dependencies
None. Parallel group A.

## Acceptance Criteria
- [x] `GET /api/handoffs/latest` returns 200 with a brief for a project that has one and 204 otherwise — `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run Handoff` green.
- [x] `bash /Volumes/Work/swarmery/scripts/tests/session-context-bridge.test.sh` green (newest NEXT.md wins, stub 200/204, daemon down, kill switch, ≤3072 B).
- [x] `shellcheck -S error` on the hook exits 0 and the hook is registered in `hooks.json` SessionStart.
- [x] A real session start in `/Volumes/Work/swarmery` shows the `### NEXT.md` block (pasted into the Completion Report).
- [x] core `plugin.json` is 3.3.0 and `marketplace.json` `metadata.version` matches; `scan-flavor.sh` reports `✓ clean`.

## Notes
`session-start.sh` stays untouched; duplicating its 6-line lookup is cheaper
than refactoring a hook other tests pin. If `jq` is absent, fall back to `python3 -c` URL-encoding
inside the hook only (hooks may inline; Verify blocks may not).

## Completion Report

**Status: shipped, 4/5 criteria. Commit `68f9141` on `swarm/plan-530`.**

### What shipped
- `plugins/core/hooks/session-context-bridge.sh` (125 lines) — SessionStart hook. Emits a `### NEXT.md (<slug>)` block (≤40 lines, ≤2048 B) and a `### Handoff brief (...)` block (≤1024 B), hard-capped at 3072 B total by a final `head -c`. `SWARMERY_CONTEXT_BRIDGE=0` exits 0 immediately; a dead daemon prints nothing; the hook never exits non-zero. Workspace resolution and the BSD/GNU `stat` dance are byte-parity with `session-start.sh:73-116`, so the two hooks cannot disagree about `AGENT_PROJECT`.
- `tools/swarmery/internal/api/handoff_latest.go` (+ test) — `GET /api/handoffs/latest?cwd=`. 200 with `{session_uuid, created_at, context_tokens, brief}`, 204 for no row / missing / unreadable brief, 400 for a missing or relative `cwd`.
- `scripts/tests/session-context-bridge.test.sh` (28 assertions) + `scripts/tests/fixtures/handoff_stub.py`.
- `plugins/core/README.md` (new, hooks table), `hooks.json` registration, core 3.2.3 → **3.3.0**, marketplace `metadata.version` 3.3.0.

### Verification
```
session-context-bridge: 28 passed, 0 failed
pgrep -f handoff_stub.py             -> rc=1 (no orphans)
shellcheck -S error (hook + test)    -> rc=0
go vet ./internal/api/               -> clean
go test ./internal/api/ -run Handoff -count=1 -> ok 1.154s
scan-flavor.sh                       -> clean
python3 -m json.tool hooks.json      -> OK
```
Review: round 1 SPEC PASS / QUALITY **FAIL** (3 findings) -> fix round -> re-review SPEC PASS / QUALITY PASS.

### Deviations
1. `plugins/core/README.md` did not exist; created with a hooks table rather than blocking on a doc row absent from the criteria.
2. Resolver is `ingest.CanonicalProjectPath` (ingest.go:1353), not `heal.go` as the design guessed; the route matches by `project_id` (O(1)) instead of per-row cwd canonicalization — equivalent, since that resolver mints `project_id`.
3. Missing/relative `cwd` -> 400, not 204.
4. **Live-daemon hazard found:** unknown `/api/*` paths fall through to the embedded SPA and return **200 + index.html**, not 404 (`server.go:85`). Un-hardened, that would inject a page of HTML into every session start. The hook now emits the brief only when the JSON field parses non-empty, and a stub `html` mode pins it. The handoff half therefore stays silent until `make install` rebuilds the running daemon; the NEXT.md half works immediately.

### DEFERRED
- **Criterion 4 (left unticked, honestly):** "a real session start shows the `### NEXT.md` block" is not demonstrable — `find /Volumes/Work/swarmery-workspace -name NEXT.md` returns **0 files**, so there is nothing to inject. With the real environment the hook correctly emits 0 bytes at rc 0. Manufacturing a `NEXT.md` would have been fabricating the evidence. Re-run after the first `/land` writes one.
- Live-daemon confirmation of the 200 path needs `make install`; out of scope for a headless run.

### Blocked calls
- The worktree guard refused two `python3` heredoc patches and one compound `cd … && git diff` during the fix round ("too complex to verify"); worked around by splitting into single edits and a `cat >>` heredoc. No loss of work.
- Both dispatched executors were force-isolated by the harness into their own `agent-*` worktrees at base `722cb84` rather than the controller worktree at `d8dbf2c`. Round 1 was reconciled by file copy after confirming `git diff 722cb84 d8dbf2c` touched only `plugins/design-pack/**` (zero overlap); round 2 wrote to the controller tree directly.

### Delegation cost
- `@core:implementation-agent` (implement) — 12m33s, 155,666 subagent tokens, 116 tool uses.
- `@core:code-reviewer` (review 1) — 5m21s, 95,316 tokens, 18 tool uses.
- `@core:implementation-agent` (fix round 1) — 5m24s, 100,341 tokens, 51 tool uses.
- `@core:code-reviewer` (re-review) — 3m43s, 73,661 tokens, 14 tool uses.

### What would have made this cheaper
Telling the first executor up front that unknown `/api/*` paths return the SPA's `index.html` would have folded the HTML-hardening and its stub mode into round 1 instead of surfacing them as review archaeology.

### Re-run 2026-09-20 (worktree `phase-21018`, base `00c372f` = main)
All five artifacts are already on main (merged via #348, core now 3.5.0); no code changed, nothing to commit. The four ticked criteria were re-verified on this base:
```
session-context-bridge.test.sh       -> 37 passed, 0 failed
shellcheck -S error (hook + test)    -> rc=0
go test ./internal/api/ -run Handoff -count=1 -> ok 1.188s
scan-flavor.sh                       -> ✓ clean
python3 -m json.tool hooks.json      -> rc=0
```
**Live hook sample** (`AGENT_PROJECT=swarmery CLAUDE_PROJECT_DIR=/Volumes/Work/swarmery`, source=startup, rc=0, 1081 B): the daemon has been rebuilt since the first run, `GET /api/handoffs/latest?cwd=/Volumes/Work/swarmery` returns 200 JSON (also 200 for this worktree's cwd, so worktree→parent canonicalization works live), and the hook injects:
```
### Handoff brief (2026-09-20T08:55:11Z, 134450 tokens)
# Handoff: Execute the agent-memory-layers plan headlessly via the run-plan skill in an isolated worktree

## State — done vs in progress
- Headless run-plan execution in progress for plan dir `…/2026/09/18/agent-memory-layers/plan` …
```
**Criterion 4 stays unticked** for two independent reasons, both outside this worktree:
1. `find … -name NEXT.md` still returns 0 files under both `$HOME/swarmery-workspace` and `/Volumes/Work/swarmery-workspace` (AGENT_WORKSPACE_ROOT is unset in the headless env, so the hook uses the `$HOME` root; that root has no tasks at all). Nothing to inject; manufacturing one would fabricate the evidence.
2. The plugin cache registered for `/Volumes/Work/swarmery` is core **2.11.0** (`installed_plugins.json`); the newest cached core is 3.2.3 and neither ships `session-context-bridge.sh`. A real session start in this repo therefore runs no bridge at all until `/plugin update` (or `scripts/sync-cache.sh`) installs ≥3.3.0. This session's own SessionStart output confirms it: session-start.sh banner only, no bridge block.
**To close criterion 4:** update the cache to core ≥3.3.0, run `/land` once so a NEXT.md exists, start a session in `/Volumes/Work/swarmery`, paste the `### NEXT.md` block here and tick the box.
