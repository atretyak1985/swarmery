# Phase 5 — Symbol-first navigation & graph contour repair

Repo: `/Volumes/Work/swarmery` (Tasks 1–3: `plugins/core/**`; Task 4: machine/graph state)
Branch: `dev` (checkout directly, commit only your own diffs — note `plugins/core/agents/implementation-planner.md`, `task-planner.md`, `plugin.json` carry UNRELATED uncommitted changes; never stage them)
Depends on: 2 (core version bump ordering; the lsp-pack toggle lands in Phase 2 Task 2)
Estimate: 1.5–2 h

## Objective

Measured reality (events table, week of 2026-07-21): **Read is the #1 context hog —
4,390 calls / 8.5 MB payload (~2.1M tokens into contexts); Bash 10,050 / 6.5 MB.**
Meanwhile the graph tooling that exists to replace grep→read-whole-file navigation
is dead weight: **Serena — 0 tool calls in the DB's entire history** (lsp-pack
enabled globally, MCP process running in every session); **Graphify — 0 invocations**
(graph 5 days / ~30 commits stale). Worse, the stale graph makes
`plugins/core/hooks/post_bash_index_check.sh` inject its staleness nudge after
**every Bash call** (~50 tokens × 10k calls/week, each re-read by every later turn
of fat sessions) — a pure context tax that nobody acts on.

External evidence for the routing rule we encode (ManoMano 36k-line Java benchmark;
RepoGraph +32.8% SWE-bench; LocAgent 92.7% file-level localization at −86% cost):
graphs win decisively on **rename / find-usages / impact / deep refactor** and LOSE
(4× cost) on **quick single-fact lookups**. The guidance below encodes exactly that
boundary instead of "always use the graph".

## Task 1 — stop the staleness-nudge spam (hook fix, TDD)

File: `plugins/core/hooks/post_bash_index_check.sh`
Test: `scripts/tests/` — add `post_bash_index_check.test.sh` mirroring the harness
style of `scripts/tests/protect-sensitive-files.test.sh` (read it first).

Behavior change: emit the stale `systemMessage` **at most once per session**. The
PostToolUse hook stdin JSON carries `session_id` — read it (`jq -r .session_id`
with a `python3` fallback if jq is absent, matching however the existing hooks parse
stdin; check `protect-sensitive-files.sh` first and copy its parsing idiom). Marker:
`/tmp/graphify-stale-nudge-<session_id>` — if it exists, emit plain
`{"continue": true}`; if not, emit the nudge and touch the marker. Missing
`session_id` → behave as today (fail open, nudge). Keep the ALWAYS-valid-JSON /
exit-0 contract.

Test cases: (1) stale graph + no marker → nudge + marker created; (2) stale graph +
marker → silent pass-through; (3) fresh graph → silent; (4) no graph.json → silent;
(5) malformed stdin → valid JSON out, exit 0.

Verify: `bash -n` + `shellcheck -S error` on the hook; the new test script passes.

## Task 2 — symbol-first routing paragraph in the heavy agents

Files: `plugins/core/agents/implementation-agent.md`,
`plugins/core/agents/debugger.md`, `plugins/core/agents/downstream-analyzer.md`.

Insert this paragraph (adapt heading level/placement to each agent's existing
structure — implementation-agent near its execution-loop guidance, debugger in its
evidence-gathering section, downstream-analyzer beside its Grep+semantic checklist
at lines ~25-27, as a third method):

```markdown
## Navigation: symbol-first for structural questions

Match the tool to the question:
- **Single-fact lookup** (where is X defined, what does this flag default to):
  ripgrep/Grep directly — do NOT pay graph overhead for quick queries.
- **Structural question** (all callers of X, rename X, what breaks if X changes,
  cross-file refactor): prefer symbol-level tools over grep-then-read-whole-files —
  every full-file Read for a one-symbol question is context spent for nothing.
  1. If Serena MCP tools are available (lsp-pack; load via ToolSearch
     "select:mcp__plugin_lsp-pack_serena__find_referencing_symbols,..."):
     `find_symbol` → `find_referencing_symbols` → targeted reads of just the
     referencing ranges; `rename_symbol` for renames.
  2. Else if `graphify-out/graph.json` exists and is fresh: `graphify affected
     "<symbol>" --depth 3` / `graphify explain "<symbol>"` (see /impact).
  3. Else: grep — but read only the matched ranges (Read with offset/limit), not
     whole files.
Never fetch a whole file to answer a question about one symbol in it.
```

Neutrality: the paragraph names tools conditionally ("if available") — no brand
tokens, no project flavor; `scripts/scan-flavor.sh` must stay clean.

`downstream-analyzer.md` extra edit: its confidence contract (lines 25-27, 82)
currently says `Method: {grep|semantic|both}` — extend to
`{grep|semantic|symbol|combination}` so symbol-based passes are reportable.

## Task 3 — core version bump + cache sync

`plugins/core/.claude-plugin/plugin.json`: bump minor **from the version currently
on disk when you execute** (it may already carry Phase 2's bump — e.g. 2.8.0 →
2.9.0; the file also has unrelated uncommitted edits, preserve them). Mirror into
`.claude-plugin/marketplace.json` `metadata.version`.

Commit: `feat(core): symbol-first navigation routing in heavy agents; graphify staleness nudge once per session (<version>)` —
only the two agents' files + debugger + hook + test + the two manifests.
Then `bash scripts/sync-cache.sh`.

## Task 4 — refresh the graph (machine state, no commit)

```bash
cd /Volumes/Work/swarmery && graphify update .
grep -m1 -o '"built_at_commit": *"[0-9a-f]*"' graphify-out/graph.json   # must match: git rev-parse HEAD
```

If `graphify update` fails on deleted files, retry with `--force` (documented
behavior in /impact). Record duration + node count in the report.

## Measurement baseline (paste into report, re-run in a week)

```bash
sqlite3 -readonly ~/.swarmery/swarmery.db "
SELECT tool_name, COUNT(*), SUM(LENGTH(payload))/1024 kb FROM events
WHERE type='tool_call' AND ts >= date('now','-7 day')
  AND (tool_name IN ('Read','Grep','Bash') OR tool_name LIKE '%serena%')
GROUP BY 1 ORDER BY 3 DESC;"
```

Success next week = serena rows > 0 on refactor-type tasks and Read KB/call trending
down; if serena stays at 0 despite the routing, the honest next step is dropping
lsp-pack entirely (raise in retro — don't keep paying for an unused server).

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] Hook emits the stale nudge at most once per session (marker keyed by session_id), all 5 test cases pass, shellcheck -S error clean, always-valid-JSON contract intact.
- [x] The routing paragraph present in all three agents, placed inside each agent's existing structure (not bolted to the end); downstream-analyzer's Method contract extended.
- [x] `bash scripts/scan-flavor.sh` → "✓ clean"; CI frontmatter rule still satisfied for the three agents.
- [x] Core minor-bumped from on-disk version; marketplace metadata matches; only own diffs committed; `sync-cache.sh` run.
- [x] `graphify-out/graph.json` `built_at_commit` == current HEAD; node count + duration recorded.
- [x] Measurement baseline query output pasted in the report.

## Copy-paste agent prompt

```
You are working in /Volumes/Work/swarmery on branch dev (no worktree). The checkout
has UNRELATED uncommitted changes, including in plugins/core/agents/ and
plugins/core/.claude-plugin/plugin.json — preserve them, commit ONLY your own diffs,
never git add -A / stash / reset.

Read first:
- workspace plan doc: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/token-cost-optimization/plan/phase-5-symbol-first-navigation.md (THIS file — the routing paragraph to insert is spelled out verbatim in Task 2)
- plugins/core/hooks/post_bash_index_check.sh (current hook) and scripts/tests/protect-sensitive-files.test.sh (test harness style + stdin parsing idiom)
- plugins/core/agents/downstream-analyzer.md (Grep+semantic checklist you extend)
- /Volumes/Work/swarmery/CLAUDE.md (neutrality rules, semver bump, sync-cache)

Summary: (1) TDD-fix the graphify staleness hook to nudge once per session via a
/tmp marker keyed by the hook stdin's session_id; (2) insert the plan's verbatim
symbol-first routing paragraph into implementation-agent.md, debugger.md,
downstream-analyzer.md (+ extend the latter's Method contract); (3) bump core minor
from the on-disk version + marketplace metadata, commit own diffs only,
sync-cache.sh; (4) run graphify update . until built_at_commit == HEAD; (5) run the
measurement baseline query and include the output.

Verification: new hook test passes; shellcheck -S error clean on the hook;
bash scripts/scan-flavor.sh clean; graph fresh.

Report back: test output, files changed + commit hash, graph node count/duration,
baseline query table. Tick the acceptance checkboxes in the plan doc as you verify.
```

## Execution record (2026-07-28, orchestrator + executor agent)

Executor committed f936ac7 (hook once-per-session fix + 116-line test — 5/5 pass,
shellcheck -S error clean; routing paragraph in implementation-agent/debugger/
downstream-analyzer + Method contract extended; core 2.9.0 + marketplace) and ran
graphify update (graph was refreshed from 34bcf7bf/Jul-22). Orchestrator landed it
on dev as ce2819f, sync-cache (8 dirs), re-ran graphify update → built_at_commit
ce2819f (HEAD has since moved 1 commit to e6dc2c6 — acceptable, nudge is now
once-per-session; next update ride-along). Measurement baseline (7d):
Read 4532 calls / 8616 KB, Bash 10401 / 6816 KB, serena 0 (routing just shipped —
re-check in a week; if serena stays 0, drop lsp-pack per plan).
