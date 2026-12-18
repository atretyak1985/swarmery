# Token-cost optimization — Implementation Plan

**Started:** 2026-07-27 · **Status:** archived

Task-id: 2026-07-27-token-cost-optimization
Spec: analysis in session 2026-07-27 (attribution audit of `~/.swarmery/swarmery.db`); durable summary in auto-memory `fat-session-cost-controls.md`
Repo: `/Volumes/Work/swarmery` — code changes under `tools/swarmery/` (Go daemon + React SPA) and `plugins/core/` (marketplace plugin)
Branch: `dev` directly — the checkout carries live uncommitted work; do **NOT** create worktrees for this plan
Machine-local changes (Phase 2): `~/.claude/settings.json`, `~/.claude/projects/-Volumes-Work-swarmery/memory/MEMORY.md` — not repo commits

## Objective

Cut the daily token bill where the money actually goes. Measured baseline (2026-07-27,
`turns` table): **$506.73 / 290 sessions**, of which interactive fable-5 marathon
sessions = **$451** (session #521 alone: 301 turns, 9.4 h, avg 206k context, $121)
and the System headless fleet = **$8.63 / 259 runs**. Cost dominance is cache-read
(340M tokens/day): every token that enters a session's context on turn N is re-read
on each of the remaining turns, so `cost ≈ avg_ctx × turns`. The program attacks
both factors:

1. **Phase 1** — slim the headless runners (`--setting-sources project,local`): stop
   loading the user-level plugin stack (superpowers, figma, atlassian, …) into every
   daemon-spawned `claude -p` run.
2. **Phase 2** — shrink the static per-session floor (~15k tokens): compress
   MEMORY.md (9.5 KB content-dump → ≤2.5 KB index), disable rarely-used global
   plugins, trim `plugins/core` skill/agent descriptions (17 KB always-in-context).
3. **Phase 3** — daemon-generated session handoff: when a session crosses 150k
   context, the daemon generates a `handoff.md` from its own DB (turns + file_changes)
   via a cheap pinned-model run and surfaces it in the UI, so the user can `/clear`
   and continue in a fresh cheap session instead of paying 200k+ cache-read per turn.
4. **Phase 4** — per-tool context attribution: an on-demand endpoint that parses the
   session transcript and shows which tool calls inflated the context ("context
   hogs"), turning R9's "this session is fat" into "THIS is what made it fat".
5. **Phase 5** — symbol-first navigation & graph contour repair. Measured: Read is
   the #1 context hog (4,390 calls / 8.5 MB payload ≈ 2.1M tokens last week) while
   the graph tooling meant to replace grep→read-whole-file navigation is dead
   weight — Serena has **0 tool calls ever**, Graphify **0 invocations** with a
   5-day-stale graph whose staleness hook spams a ~50-token nudge after every Bash
   call (10k/week). Fix the hook (once per session), encode the empirically-backed
   routing rule (graphs for rename/usages/impact/refactor, plain grep for quick
   lookups — ManoMano/RepoGraph/LocAgent evidence) into the three heavy agents,
   refresh the graph, and move lsp-pack to per-project (with Phase 2).

## Key architecture decisions (grounded)

- **Headless slimming = `--setting-sources project,local`, not `--bare`.** `--bare`
  disables OAuth/keychain auth (strictly `ANTHROPIC_API_KEY`) — the daemon runs on
  the user's subscription, so `--bare` would break every runner. `--setting-sources`
  drops only the user-level settings (where the fat global plugins are enabled) while
  keeping project-level `enabledPlugins` (e.g. `core@swarmery` in
  `/Volumes/Work/swarmery/.claude/settings.json`) and normal auth. Applied to the
  five delegated runners: `internal/trajjudge/trajjudge.go:219`,
  `internal/improve/runner.go:55`, `internal/verify/runner.go:77`,
  `internal/dispatch/runner.go:55`, `internal/routines/runner.go:54`. NOT applied to
  `internal/planning/runner.go`, `internal/api/session_message.go` (user-facing
  quality) or `internal/provision` (needs user-level marketplaces to install plugins).
  A spike gate validates plugin-drop + auth before the rollout.
- **Handoff is generated from the daemon's DB, not the raw transcript.** Feeding a
  400k-context transcript to a generator would itself be expensive. `turns.text`
  (assistant/user text per turn), `file_changes` (per-session file edits with
  additions/deletions), and `sessions` (title, cwd, git_branch) already contain the
  digest material — the generator prompt is ~10–20k tokens on a pinned cheap model.
  Runner mirrors the `internal/improve.ClaudeRunner` twin pattern (cwd
  `~/.swarmery` → System attribution, prompt on stdin).
- **Handoff trigger mirrors the advisor/trajjudge loop in `cmd/swarmery/main.go`**
  (startup + ticker, cooldown gate — cf. `trajjudge.JudgedWithin` wiring at
  main.go:889). New table `handoffs` (migration `0039`), surfacing via existing
  `sessionDTO` plumbing (`internal/api/handlers.go:125-130` `ContextTokens`
  precedent: sessionSelect + `ws_test.go` sessionKeys) — no new WS frame types,
  refresh rides `NoteSessionUpdated`.
- **Context-hogs endpoint parses on demand, no schema change.** Transcript located
  by uuid glob (pattern of `internal/ingest/heal.go:123`); tool_use→tool_result
  pairing gives per-tool byte estimates; `usage` on assistant records gives the
  per-turn growth curve. Compute-on-request keeps ingest untouched.
- **Core plugin trim is a normal marketplace change**: semver bump (2.7.0 → 2.8.0),
  `scripts/scan-flavor.sh` must stay clean, `scripts/sync-cache.sh` after commit
  (installed sessions run from cache, not the checkout).

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Slim headless runners (`--setting-sources`) | `phase-1-headless-setting-sources.md` | — |
| 2 | Static floor trim (MEMORY.md, global plugins, core descriptions) | `phase-2-static-floor-trim.md` | — |
| 3 | Daemon-generated session handoff | `phase-3-session-handoff.md` | — |
| 4 | Context-hogs attribution panel | `phase-4-context-hogs.md` | 3 (soft: same session-detail rail — land after 3 to avoid UI conflicts) |
| 5 | Symbol-first navigation & graph contour repair | `phase-5-symbol-first-navigation.md` | 2 (core version-bump ordering; lsp-pack toggle lives in Phase 2 Task 2) |

Critical path: 3 → 4. Phases 1 and 2 are independent quick wins (~1–1.5 h each) and
can run in parallel with 3; Phase 5 follows 2. Phase 3 is the largest single saving:
halving the average context of the two marathon sessions would have saved ~$130–150
on the measured day. Phase 5 attacks the per-turn inflow instead (Read/Bash payload
≈ 15 MB/week entering contexts) and stops a measured nudge-spam tax.

## Cross-cutting risks

- **Uncommitted live state on `dev`** — the checkout has ~50 modified files from
  parallel work. Executors work in the checkout directly, commit only their own
  files, and must not `git add -A` / stash / reset.
- **`--setting-sources` semantics unvalidated** — Phase 1 opens with a spike gate
  and an explicit fallback (`--settings '{"enabledPlugins":{}}'`); if neither cuts
  the plugin load, the phase stops with a report instead of shipping a no-op flag.
- **`make install` kills in-flight provision jobs** (known lesson) — deploy steps
  say when to run it; avoid while a provision/dispatch run is active.
- **Handoff quality** — generated from DB digests, `turns.text` can be sparse
  (session 521: 309 assistant turns, only 20 KB text). The template forces
  structure (Goal/State/Files/Decisions/Next step) so even sparse input yields a
  usable file; acceptance includes a live-run review.
- **Model pins** — headless generators pin explicit models (house rule: full IDs,
  cf. memory `model-lineup-and-headless-pins`); no defaults inherited from the
  user's interactive `/model` choice.

## Definition of Done

- [ ] All four phase docs' acceptance criteria ticked in-file (TICK CONTRACT).
- [ ] `cd tools/swarmery && make test` green; `cd tools/swarmery/web && npm run build` green (includes `tsc --noEmit`).
- [ ] `bash scripts/scan-flavor.sh` reports "✓ clean" after the core trim.
- [ ] Daemon redeployed via `make install`; a fat session (context ≥150k) gets a handoff file under `~/.swarmery/handoffs/` and shows the Handoff chip + rail section in the dashboard.
- [ ] Headless runs spawn with the slim flag (verify: `ps aux | grep 'claude -p'` during a trajjudge tick shows `--setting-sources`).
- [ ] Next-day attribution query (same query as the audit) shows System cache-write per run reduced vs 2026-07-27 baseline (~5k/run).

## Deliberately NOT in scope (evidence-based)

- **Graphiti/Zep-style graph memory for the orchestrator** — Mem0's own benchmark
  shows the graph variant rarely pays (68.44 vs 66.88 overall, 3× slower recall,
  2× token cost); graphs win only on multi-hop/temporal questions. Swarmery already
  keeps flat SQLite facts (task_retros, trajectory_findings, insights) — add a graph
  layer only if real multi-hop queries over session history appear.
- **Dropping Serena outright** — despite 0 historical usage, the ManoMano deep-modification
  result (built-in LSP: $28.63/1 h/9 failing tests vs Serena: $27.30/45 min/green)
  says the problem is routing, not the tool. Phase 5 fixes routing; if serena usage
  is still 0 a week later, THEN drop lsp-pack (Phase 5's measurement section).

## Operational follow-ups (not code phases)

- **Jira-QA routine on a cheap model**: the two "move SCRUM-N to QA" sessions cost
  $37 on fable-5; the existing routines infra already takes a per-routine model —
  create a routine pinned to a sonnet-class model for that playbook.
- **ProjectD / ProjectA CLAUDE.md diets** (3.6k / 2.6k tokens) — waiting on user
  approval, external repos.
- **Session discipline**: `/clear` between unrelated tasks; prefer new sessions over
  resuming after multi-hour gaps (TTL cache rewrite of the full context).
