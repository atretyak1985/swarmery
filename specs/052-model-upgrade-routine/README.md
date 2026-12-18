# Model-upgrade routine + PreModelSwitch gate

**Started:** 2026-09-02 · **Status:** archived

**Task-id:** 2026-09-02-model-upgrade-routine
**Source:** `Temp/swarmery-audit-2026-09.md` §6 «Як не відставати системно», пункти 1–3;
tracked as **F6** in `../../core-3-followups/README.md`
**Repo:** `/Volumes/Work/swarmery` — `tools/swarmery` (daemon) + `plugins/core` (hooks)

## Objective

Core 3.0 paid off a debt: 42 agents written against 2025-era prompt rules,
`permissionMode` that was never read, model IDs pinned to a retired generation.
Nothing in the system would have caught any of it. This plan builds the process
that does — so the next model generation is a scheduled event, not an audit.

Three mechanisms, in dependency order:

1. **A fact:** "model X has passed our golden set" — recorded, dated, queryable.
2. **A gate:** `PreModelSwitch` refuses to switch to a model without that fact.
3. **A cadence:** a monthly routine that re-derives the fact, diffs the Claude
   Code changelog, and files a board card when something drifts.

## Architecture decisions

1. **The gate reads a fact from the daemon, not a guess.** A new
   `model_validations` table (migration after the current highest in
   `tools/swarmery/internal/store/migrations/`) holds one row per
   `(model, golden_set_version)`: verdict, score, run timestamp, eval run id.
   `PreModelSwitch` asks `GET /api/models/{id}/validation`; **no row, or a
   FAIL row, blocks the switch.** An unreachable daemon **allows** the switch
   with a warning — a laptop with the daemon down must not become unusable
   (`plugins/core/hooks/` house rule: hooks warn, they do not brick).

2. **The golden set is real transcripts, not synthetic cases.** The audit is
   right that 25 promptfoo cases are worth less than the hundreds of sessions
   already in SQLite. The set is a *selection* — a table of session/turn ids
   plus an expected-behaviour rubric — never a copy of the data. It lives in
   `tools/swarmery/testdata/goldenset/manifest.json` and is versioned by a
   `golden_set_version` string so a validation row is meaningless without one.
   Reuses `internal/trajjudge` (rubric scoring) and `internal/runtruth`
   (what actually happened), both of which already exist.

3. **The monthly routine needs no new engine.** `internal/routines` already
   supports exactly the three step kinds §6.1 calls for — `command`
   (`StepCommand`), `ai-prompt` (`StepAIPrompt`) and `create-task`
   (`StepCreateTask`, `internal/routines/step.go:11-13`) — plus cron,
   single-flight, per-step timeouts and durable `routine_runs`. The routine is
   therefore **configuration plus one new CLI subcommand**, not a new
   subsystem. This is the cheapest phase and it is deliberately last on the
   critical path, because it is worthless until the fact and the gate exist.

4. **Recost is triggered, not reimplemented.** `internal/cost.Recost` is
   already idempotent and already resolves date-suffixed model ids through
   `config/pricing.json` `fallback_prefixes`. `PostModelSwitch` records the
   switch; recost runs from the routine and from `swarmery recost`. A model
   absent from `pricing.json` is itself a finding the routine reports — that is
   how a new generation announces itself to the cost layer.

5. **§6.3's `requiredMinimumVersion` in `plugin.json` does not exist — do not
   ship it.** Verified 2026-09-02 against the plugins reference: the manifest
   supports `name`, `displayName`, `version`, `description`, `author`,
   `homepage`, `repository`, `license`, `keywords`, `metadata`, `skills`,
   `commands`, `agents`, `hooks`, `mcpServers`, `outputStyles`, `lspServers`,
   `experimental`, `dependencies` — and **"Claude Code ignores top-level fields
   it does not recognize"**. Adding `requiredMinimumVersion` would be the
   `permissionMode` failure a third time. The runtime check already shipped in
   core 3.0.1 (`plugins/core/hooks/session-start.sh`, floor 2.1.160); this plan
   adds only the CI half — a `claude --version` matrix over the last two
   releases.

6. **Hooks stay warn-only except the one that is meant to block.**
   `PreModelSwitch` is the single hook in core allowed to exit 2, and only on a
   definite negative (a FAIL row). Every other failure mode — no daemon, no
   network, malformed JSON, timeout — allows the switch. Documented in the
   hook header, asserted by tests.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Golden set + `swarmery modeleval` + `model_validations` | `phase-1-golden-set.md` | — |
| 2 | `PreModelSwitch` / `PostModelSwitch` hooks + validation API | `phase-2-model-switch-hooks.md` | 1 |
| 3 | The monthly routine | `phase-3-monthly-routine.md` | 1, 2 |
| 4 | CC version matrix in CI + docs | `phase-4-version-matrix.md` | — |

Critical path: 1 → 2 → 3. Phase 4 is independent and can run at any time,
including in parallel with phase 1.

## Risks

- **A golden set that drifts into a rubber stamp.** If every model passes, the
  gate is theatre. Mitigation: phase 1's acceptance criteria require the set to
  produce a *discriminating* score — it must fail against a deliberately
  degraded prompt fixture, not just pass against the current one.
- **The gate blocking a legitimate upgrade at the worst moment.** A new model
  ships, nobody has run the eval, and every session refuses to switch.
  Mitigation: the block message names the exact command to unblock
  (`swarmery modeleval --model <id>`), and `SWARMERY_ALLOW_UNVALIDATED_MODEL=1`
  is an explicit, logged override. A gate with no escape hatch gets deleted.
- **Golden-set data leaking into the repo.** The manifest holds ids and a
  rubric, never transcript text. Phase 1 asserts this with a test that fails on
  any prompt-like content in the manifest, and `scripts/scan-flavor.sh` keeps
  running over `plugins/**`.
- **Routine cost.** A monthly `ai-prompt` step over a 30-case golden set is a
  real API spend. Mitigation: the routine's eval step runs against the *cached*
  transcripts, not live agents; the only live call is the changelog digest.
- **`trajjudge` / `runtruth` turning out not to fit.** Both exist but neither
  was built for this. Phase 1 starts with a spike step that either confirms the
  fit or records what a thin adapter costs — before the schema is designed
  around them.

## Definition of Done

All SC-1…SC-9 in `spec.md` ticked; a model switch to an unvalidated model is
observably blocked and the block is observably overridable; the monthly routine
has completed at least one real run whose `routine_runs` row is visible on the
dashboard; `make test` green in `tools/swarmery`; marketplace CI green; each
phase doc carries a filled `## Completion Report`.
