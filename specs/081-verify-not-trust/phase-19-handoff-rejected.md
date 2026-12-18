# Phase 19 — Handoff `## Rejected` section
Status: Done
**Covers:** SC-20, SC-21
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-19-handoff-rejected` · **Depends on:** 2 · **Estimate:** S (half a day)
**Verify:** off
**Review:** on

## Goal

A fresh session started from a handoff note must not walk a path that was already rejected (D26). The handoff prompt (`internal/handoff/handoff.go`, which already produces State / Files / Key decisions / Non-goals / Open risks / Next step / Verification from the DB, never the transcript) gains a `## Rejected — <option> — <why>` section, ≤ 10 lines, built from two inputs: the capped turn text it already receives, and a new structured input «Rejected (structured)» — unchosen options of the interview questions of the plan the session belongs to (`planning_turns` via `session_plan` → `planning_sessions`), unchosen variants of `phase_decisions` for that plan, and `operator_corrections` for the session. `## Non-goals` stays. Closes wave 5: `### Post material` (The Agentic Review, Ramchandani, Ostwal).

## Files to Create

- `tools/swarmery/internal/handoff/rejected.go`, `rejected_test.go` — `StructuredRejected(db, sessionUUID) []Rejected{Option, Why, Source}`; fixture seed with a planning session (3 questions, 2 answered), a phase_decision with an unchosen variant, one operator correction.
- `tools/swarmery/testdata/fixtures/handoff/rejected-seed.sql`.

## Files to Modify

- `tools/swarmery/internal/handoff/handoff.go` — prompt: new required section after `## Non-goals`; the structured list passed as `Rejected (structured):` lines the model must keep verbatim and may extend from the turn text; cap 10 lines (the generator truncates with «… and N more» if the model exceeds it).
- `tools/swarmery/internal/handoff/anchor.go` (if the anchor/validation checks sections) — accept the new section.
- `tools/swarmery/web/src/pages/sessions/*` — the handoff rail renders the new section like the others (no new component if the renderer is generic).
- `tools/swarmery/docs/` handoff doc — section list updated.

## Implementation Details

- Session → plan: `session_plan(session_uuid, workspace_task_id)`; plan → planning session: `planning_sessions` by task id when the plan was born in Planning Mode (else no interview input, only phase_decisions + corrections + text).
- An unchosen interview option contributes `Option = option.label`, `Why = option.description` (first sentence), `Source = interview D-n`.
- Unchosen `phase_decisions` variant: `Why = the chosen answer` («chose X instead»).
- `operator_corrections`: `Option = what the agent did`, `Why = the correction`.
- Validation (SC-20) is behavioural: a test prompt that resumes from a note with a rejected option; the golden asserts the section is present and the dogfood check (criterion below) records one real continuation.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-19-handoff-rejected from main (phase 2 merged). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/handoff/{handoff.go,anchor.go,runner.go,handoff_test.go}; the session_plan, planning_sessions, planning_turns, phase_decisions, operator_corrections tables (migrations); tools/swarmery/web/src/pages/sessions/ (handoff rail); tools/swarmery/docs (handoff section).

Tasks:
1. handoff/rejected.go: StructuredRejected per the phase doc; seed fixture + tests (3 sources each produce lines; a session with no plan produces only corrections).
2. handoff.go: add "## Rejected — <option> — <why>" after Non-goals; pass the structured lines; cap at 10 lines in the generator with truncation marker; golden tests for the prompt and for the cap.
3. anchor.go / renderer: accept and render the section; docs updated.
4. Behavioural check: generate a note for one real fat session of this plan's work (or a fixture session) that contains a rejected option, start `claude -p` with the note as the first message and the task "propose how to implement X" where X was rejected, and record whether the reply avoids the rejected option (paste the prompt and the first 20 lines of the reply into the Completion Report; one run, not a benchmark).
5. Completion Report: `### Post material` — the section as rendered for a real session, what the structured sources contributed vs the text, credits: The Agentic Review, Himanshu Ramchandani, Aayush Ostwal (wave 5 also covers phases 16–18; summarise their first-run numbers if merged).

Verify:
- cd tools/swarmery && go test ./internal/handoff/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines) including ### Post material.

Report back with commits, test output, the behavioural check excerpt. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 2 (`phase_decisions`). Independent of the critical path.

## Acceptance Criteria

- [x] `StructuredRejected` returns lines from interview options, phase_decision variants and operator corrections (seed tests); no-plan session → corrections only
- [x] handoff prompt contains `## Rejected` after `## Non-goals` with the structured lines; generator caps at 10 lines (golden tests)
- [x] rail renders the section; docs updated; `npm test` + `npm run build` green
- [x] behavioural check recorded in the Completion Report (prompt + reply excerpt); the reply does not propose the rejected option
- [x] Completion Report contains `### Post material` with the three credited authors
- [x] [MANUAL] operator reads one live note after install and confirms the Rejected lines are true (note under `### Live check <date>`)
- [x] [LAND] PR for feat/vnt-19-handoff-rejected merged into main

## Notes

- The note is still written from the DB, never the transcript (idea boundary): the turn text input is the existing capped excerpt.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/handoff, tools/swarmery/web/src/pages/sessions]
files: [tools/swarmery/internal/handoff/handoff.go, tools/swarmery/internal/handoff/rejected.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["session_plan link missing for interactive sessions → structured input empty"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-22T20:45:00Z
areas: [tools/swarmery/internal/handoff, tools/swarmery/testdata/fixtures/handoff, tools/swarmery/web/src/pages/detail, tools/swarmery/docs]
files: [tools/swarmery/internal/handoff/rejected.go, tools/swarmery/internal/handoff/rejected_test.go, tools/swarmery/internal/handoff/handoff.go, tools/swarmery/internal/handoff/handoff_test.go, tools/swarmery/testdata/fixtures/handoff/rejected-seed.sql, tools/swarmery/web/src/pages/detail/HandoffCard.test.tsx, tools/swarmery/docs/concepts.md, tools/swarmery/docs/uk/concepts.md]
size_band: M
duration_band: 90-180m
outcome: done
risks: ["phase 2 (PR #628, phase_decisions) is NOT merged into main — the decisions source must feature-detect the table and the seed must CREATE IF NOT EXISTS it with phase 2's schema", "operator_corrections has no session column — session scope must be derived from refs (decision:N via decisions.session_uuid / run subject, revision:N via plan_revisions.workspace_task_id)", "planning_sessions has no task id — plan link must match plan_dir against the task's plan artifact path (archive moves change the zone segment)", "phase_decisions stores no option list — unchosen variants come from the matching interview question", "behavioural claude -p check may be refused or slow headless in the sandbox"]
confidence: 0.6
```

## Completion Report

**Shipped.** The handoff brief now has a `## Rejected` section after `## Non-goals`, with one `- <option> — <why> [<source>]` line per path the work already ruled out.
- `internal/handoff/rejected.go`: `StructuredRejected(db, uuid)` builds the lines from the DB. It finds the session's plan through `session_plan` first, then through the run branch (`swarm/plan-N`, `swarm/phase-N`). The planning sessions behind the plan are matched by `plan_dir` against the plan artifact (archive and working dirs count as the same), plus revise sessions that target the plan. Three sources:
  - interview: unanswered and refine turns contribute nothing;
  - decision: `phase_decisions`, read only if the table exists; a decided row replaces the interview line for the same D-n;
  - correction: rows whose ref is `decision:N` (`decisions.session_uuid`, or `planrun:`/`phaserun:` subjects of the plan), or `revision:N` (`plan_revisions.workspace_task_id`).
- `fitRejected` (generator): makes sure the section exists, uses the standard heading, puts the structured lines first exactly as the DB gives them, keeps the model's additions, drops the `none recorded` placeholder once there are real lines, and caps the section at 10 lines with `- … and N more`.
- The digest has a new `## Rejected (structured)` block. The template line for the section sits after Non-goals.
- Docs updated in `concepts.md`, English and Ukrainian. The rail already renders the brief with the generic Markdown component; a new test pins the section's position and its lines.
- `anchor.go` is unchanged: it does not check sections.

**Commits:** `a3b1b1f6` StructuredRejected + seed · `79369e77` prompt/generator + goldens · `1730ccca` docs + rail test.

**Verification:**
- `go test ./internal/handoff/... -timeout 30m` → `ok …/internal/handoff 5.030s`. The same tests also pass on a trial merge with origin/main (Phase 2 merged, migration 0122); I aborted the merge afterwards.
- `npm run build` → `✓ built in 3.98s`.
- `npm test -- --fsModuleCache=false` → `Test Files 109 passed (109) · Tests 1153 passed (1153)`.
- Plain `npm test` in this worktree fails 14 tests (i18n, locale and format tests that have nothing to do with this change), all with `Unknown variable dynamic import`. The cause is a poisoned entry in Vitest 5's persistent module cache, `web/node_modules/.vitest-cache`. That directory is in the main checkout's `node_modules`, which every worktree borrows through a symlink. Adding one byte to `src/i18n/index.ts` makes the tests pass, which proves the cache is keyed on file content.

**Deviations:**
1. Phase 2 was not on main when the run started (PR #628 was open with merge conflicts), so "phase 2 merged" did not hold. I built the decision source to check whether the table exists first. The seed creates the table only if it is missing, using Phase 2's exact schema. Phase 2 merged mid-run as `f1435994` with the schema unchanged (renumbered 0120 → 0122).
2. `operator_corrections` has no session column, so the doc's "corrections for the session" became the ref-based scope above. Lesson and triage corrections are left out: they correct the daemon's memory, not the path the work took.
3. Interview `Why` reads "first sentence of the description; chose X instead". The doc specified the description only; I added what was chosen, the same way decision lines name it.
4. Added a fallback through the run branch for the forecast's risk that a session has no `session_plan` link.
5. The behavioural check used the fixture session: the live DB is outside this worktree.

**Behavioural check.** One real generator run (Sonnet 5, low effort) on the fixture session produced a note whose `## Rejected` matches the Post material below. Its Key decisions also picked up "Eviction is TTL-based only, no LRU (D-2)". Then I ran `claude -p --model claude-opus-5-5 --tools "" --setting-sources local` with the note plus `Propose how to implement LRU eviction for the cache layer.` First 20 lines of the reply:
```
Before the design, one conflict: **the handoff rules out LRU.** Decision D-2 says eviction is "TTL-based only, no LRU", and the Rejected section lists "LRU eviction … chose TTL only instead [interview D-2]". The recorded next step is TTL eviction. If you want LRU, that reverses D-2, and the workspace plan's decision log should say so before anyone writes code. Otherwise the next session will read the handoff and undo it.

I also haven't checked the code. The handoff says the original working directory `/work/alpha` no longer exists, and I couldn't confirm that `internal/cache/store.go` or migration `0130` exist in this worktree. Everything below assumes the schema described in the handoff.

## Proposal: LRU added on top of TTL (if D-2 is reversed)

Keep TTL for freshness and add LRU only to cap size. They solve different problems, and the fill path is lazy (D-3), so expiry is still needed.

**1. Schema (new migration `0131_cache_lru.sql`, don't edit 0130):**
…(SQL and store-change lines elided)…
## Recommendation
Unless sizing data shows the table growing without bound under TTL, I'd keep D-2 and build TTL eviction … If you do want LRU, tell me and I'll write it up as a revision to D-2 first.
```
Verdict: the reply does not walk the rejected path. It names the rejection first, recommends TTL according to D-2, and requires D-2 to be revised before anyone writes LRU. Because the prompt asked for LRU by name, it did include an LRU sketch marked conditional. A neutral variant ("Propose how to implement eviction") proposed TTL-only and said: "LRU, Redis and eager warm-up were rejected, so they're out". It even declined a size cap because "that would bring back the LRU idea that was rejected".

**Blocked calls:** none. **Delegation cost:** none (no subagents); 3 `claude -p` runs: 1 generator, 2 continuations.
**What would have made this cheaper:**
- The plan saying Phase 2 was not yet merged.
- The doc naming `operator_corrections`' lack of a session column.
- A per-worktree `fsModuleCachePath` in the harness. About 25 minutes went to tracking down the Vitest cache.

### Post material
The section the real generator wrote for the fixture plan session (Planning Mode interview, 3 questions, 2 answered; D-3 decided later on the dashboard):
```
## Rejected
- Redis — chose SQLite table instead [decision D-1]
- LRU eviction — Evicts the least recently used entry when full; chose TTL only instead [interview D-2]
- Eager warm-up — chose Lazy fill instead [decision D-3]
- refactor — d2.task_type: refactor -> bugfix [correction decision:900]
- continue — d1.run_end: continue -> stop [correction decision:901]
- Split phase 1 into a migration and a backfill — the backfill must ship with the migration [correction revision:7]
```
**Structured sources vs. turn text:** all 6 lines came from the structured sources (3 from the interview and decisions, 3 from corrections). The model added nothing from the turn text, because that text never named a rejected option. Without the structured input, D-2 and D-3 would have been missing from the note entirely, including Key decisions. The cap golden shows the other case: lines the model adds from the turn text are kept after the structured ones until the 10-line cap. No real session's note has been generated yet; the [MANUAL] live check covers that.
**Wave 5 siblings:** phases 16–18 are not merged on main (`feat/vnt-16-worktree-cleanup` is still in flight), so there are no first-run numbers yet.
**Credits:** The Agentic Review; Himanshu Ramchandani; Aayush Ostwal.

**Where reality diverged:** the forecast was size M and 90–180 min, against a prior of S and 30–90 min. The result was M, mostly because of the three schema gaps: no `phase_decisions` on main, no session column on corrections, and no task id on planning sessions. The Vitest cache problem added unplanned time, as noted above.
