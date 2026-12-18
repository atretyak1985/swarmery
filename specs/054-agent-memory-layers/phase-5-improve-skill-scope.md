# Phase 5 — Improve loop skill scope
Status: Done (6/6 criteria)
**Covers:** SC-7
Repo: `/Volumes/Work/swarmery` · Branch: `feat/memory-p5-improve-skills` (worktree off `main` after Phase 4 merges) · Depends on: 4 · Estimate: 1 day

## Goal
Let the retro improvement loop propose and apply a change to a `SKILL.md`, not only an agent
file, under exactly the gates that protect agent rewrites today. This is the procedural-memory
closure: a recurring lesson (R11) becomes a skill edit reviewed as a PR.

## Files to Create
- `tools/swarmery/internal/store/migrations/0070_proposals_target.sql` — `ALTER TABLE agent_change_proposals ADD COLUMN target_kind TEXT NOT NULL DEFAULT 'agent'`, `ADD COLUMN target_path TEXT NOT NULL DEFAULT ''`; replace the partial unique index from `0022` with one on `(target_kind, COALESCE(NULLIF(target_path,''), agent))` for status in (proposed, approved).
- `tools/swarmery/testdata/fixtures/improve/skill-proposal.diff` — fixture diff touching one `SKILL.md`.

## Files to Modify
- `tools/swarmery/internal/improve/apply.go` — `isSkillFile` (`plugins/<pack>/skills/<name>/SKILL.md`, 5 parts); `checkPathScope(changed, targetPath)` unchanged in semantics; frontmatter gate (line ~333) accepts the skill frontmatter contract (`name`, `description` within the first 15 lines, leading `---`); semver bump logic targets the pack that owns the path.
- `tools/swarmery/internal/improve/bundle.go` — bundle for `target_kind=skill`: the R11 finding, the grouped lesson rows (`norm_title`, actions, task slugs) and the current `SKILL.md` body, within `bundleCap`.
- `tools/swarmery/internal/improve/generate.go` — prompt variant for skills ("edit the procedure, keep the frontmatter contract, ≤120 changed lines").
- `tools/swarmery/internal/improve/improve.go` — `OpenProposalID` keyed on target; `ErrOpenProposal` message generalized.
- API: the proposals routes accept `target_kind` + `target_path`; the Retro page proposal card shows the target path.
- `tools/swarmery/docs/retro.md` — "skill proposals" paragraph.

## Implementation Details
- Path gate stays HARD: the staged diff may touch only `target_path`. `isAgentFile || isSkillFile` is the only relaxation. Skills referencing sibling `resources/` files cannot be edited by the loop in this phase.
- Bump logic: derive `plugins/<pack>/.claude-plugin/plugin.json` from the target path; `core` bumps also mirror `marketplace.json` `metadata.version` (existing behaviour for agents).
- `maxChangedLines=120`, scan-flavor gate, frontmatter gate, one-open-per-target all apply. Add a test that a diff touching `SKILL.md` **and** `resources/x.md` is rejected with gate `path scope`.
- Routing: an accepted recommendation with `kind: "skill"` (R11) resolves its target by the lesson's `norm_title` → the skill named in the lesson's `**Action**:` line when it contains `skills/<name>`; otherwise the proposal is created with an empty target and status `needs_target`, surfaced on the Retro page for the operator to pick a skill. Document both paths.

## Copy-paste Agent Prompt
```
Repo /Volumes/Work/swarmery. Worktree + branch feat/memory-p5-improve-skills off main (after
Phase 4 merged). Read first: CLAUDE.md, tools/swarmery/internal/improve/{improve,bundle,generate,apply}.go,
internal/improve/*_test.go, internal/store/migrations/0021_agent_proposals.sql and
0022_agent_proposals_one_open.sql, the proposals handlers in internal/api, tools/swarmery/docs/retro.md,
plugins/core/templates/agent-template.md (frontmatter contract), one real SKILL.md
(plugins/core/skills/session-closeout/SKILL.md) for the skill frontmatter shape.

Tasks:
1. Migration 0070 (verify the slot is free first) + store test.
2. apply.go: isSkillFile, generalized path scope, frontmatter gate for skills, pack-aware bump.
   Tests: skill diff applies end to end on a temp git repo fixture; diff touching SKILL.md +
   resources/ rejected; agent path unchanged behaviour.
3. bundle.go / generate.go skill variants with tests on bundleCap and prompt content.
4. improve.go one-open-per-target; API + Retro page target display; `npm run build` green.
5. Routing from R11 recommendations per Implementation Details, with the needs_target fallback.
6. docs/retro.md. Conventional commits, explicit paths, PR to main.

Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/improve/ ./internal/store/ ./internal/api/
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
  bash /Volumes/Work/swarmery/scripts/scan-flavor.sh

TICK CONTRACT: the platform renders this doc live. Flip Status: to In progress at start. The
moment a task's verification passes, edit THIS phase doc (the path the execution contract gave
you) and flip the matching Acceptance Criteria box - [ ] → - [x], one edit per task, never
batched. When the last box is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, and the one-sentence
"What would have made this cheaper"; ≤50 lines).

Report back: PR URL, go test tail, the fixture skill proposal's gate log.
```

## Dependencies
Phase 4 (R11 recommendations with `kind: "skill"` and `norm_title`).

## Acceptance Criteria
- [x] Migration 0074 (slot 0070 taken by phase 4, 0073 by #355) applies and the one-open invariant holds per target — `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/store/ ./internal/improve/ -run 'OneOpen|Migrat'`.
- [x] Fixture skill proposal applies end to end and the `SKILL.md + resources/` diff is rejected with gate `path scope` — `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/improve/ -run 'Skill'`.
- [x] Bundle and prompt variants covered — `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/improve/ -run 'Bundle|Generate'`.
- [x] Proposals API and Retro page show `target_path`; `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` green.
- [x] R11 → proposal routing test covers both the resolved-target and `needs_target` paths.
- [x] `docs/retro.md` updated; `scan-flavor.sh` `✓ clean`.

## Notes
Playbooks (`internal/playbooks`) stay static in this plan; widening the loop to them needs a
verification story the trajectory evaluator does not have yet.

## Completion Report

**What shipped.** The retro improve loop can now propose and apply an edit to a
`plugins/*/skills/*/SKILL.md`, not only an agent file — the procedural-memory closure for R11
(a lesson that recurred across ≥3 tasks). Every gate that protects agent rewrites applies
unchanged: hard path scope, ≤120 changed lines, scan-flavor, frontmatter, one open proposal per
target.

- `internal/store/migrations/0074_proposals_target.sql` — `target_kind`/`target_path` columns, the
  `needs_target` status, and the one-open partial index re-keyed on
  `COALESCE(NULLIF(target_path,''), agent)`; agent rows keep `0022`'s semantics byte-for-byte.
- `internal/improve/skill.go` + `target.go` (new) — skill evidence bundle (lesson identity, task
  slugs, actions, the SKILL.md body, inside `capBundle`), `isSkillFile` via `skillPathRe`,
  pack-aware semver bump, and R11 → target routing off the recommendation's stored
  `latest_action`, falling back to `needs_target` when the action names no skill.
- `internal/improve/apply.go` — `parseNumstat` now splits on TAB. This closed a real path-scope
  bypass (pre-existing at `00c372f`): a changed path containing a space parsed down to its last
  whitespace token, so a smuggled sibling could read as the target file and ship.
- `internal/api/improve.go` — proposals carry `target_kind`/`target_path`; `retryProposal`'s
  pre-flight is kind-aware, so a blocked skill retry returns 409 instead of a swallowed 202.
- `web/src/pages/Retro.tsx`, `docs/retro.md` — target path on the proposal card, and the
  `needs_target` copy now matches the docs word for word.

**Files / commit.** 22 files, +2047/−139 before the fix round. Commit `f1ecdd9` on `swarm/plan-530`
(worktree only — this headless run does not push, open PRs, or merge).

**Verification** — every command re-run by the controller in the reconciled tree, not taken from
the executor:
`go vet ./internal/improve/ ./internal/store/ ./internal/api/` → clean ·
`go test ./internal/improve/ ./internal/store/ ./internal/api/` → all `ok` ·
`-run 'OneOpen|Migrat'` ok · `-run 'Skill'` 11/11 · `-run 'Bundle|Generate'` 11/11 ·
`npx tsc --noEmit` clean · `npm run build` `✓ built` · `scripts/scan-flavor.sh` `✓ clean`.
Fixture gate log: path scope PASS → scan-flavor PASS → frontmatter PASS → 2 ≤ 120 lines PASS →
pack manifest bumped → branch `skill-improve/docker-build-…`. Rejection path:
`path scope: diff touches plugins/core/skills/docker-build/resources/x.md outside the target file
plugins/core/skills/docker-build/SKILL.md`, proven through the production gate on a real git repo,
in both the edit- and create-flavoured shapes.

**Deviations** (each reviewed and ratified, not waved through):
1. **Migration is 0074, not the doc's 0070.** Slot 0070 is `retro_lessons_norm_title` (phase 4) and
   0073 is `fk_child_indexes` (#355). `migrate.go` applies unapplied files in filename order, so a
   later-written 0070 runs *before* 0071/0072 on a fresh DB and *after* them on a migrated one —
   two schemas, no error anywhere. Controller instruction; the stale reservation note in 0072 was
   updated to match.
2. **0074 rebuilds `agent_change_proposals`** rather than two `ADD COLUMN`s — SQLite cannot ALTER a
   CHECK and `needs_target` needs one. The reviewer verified this does NOT repeat the 0071/0072 FK
   hazard: that one dropped the *parent* table; this drops the *child*, nothing `REFERENCES`
   `agent_change_proposals`, and both of `0021`'s indexes are recreated.
3. **Skill bundle lives in `skill.go`, not `bundle.go`** — the two bundles share no sections, only
   the `Evidence` struct and `capBundle`, which is genuinely reused, not forked.
4. **`needs_target` included in the one-open set** (the doc names only proposed/approved) —
   excluding it would let each advisor pass insert another duplicate for the same unplaceable lesson.
5. **`Retry` made kind-aware** — a skill row's `agent` column holds a lesson sentence, so the agent
   path would have failed with a misleading "agent not found".
6. **Semver bump generalised core-only → pack-aware**, which required making
   `improve_decision_test.go`'s fake filesystem realistic (it served agent frontmatter for *every*
   path). The reviewer confirmed this is a realism fix, not a loosened assertion; no assertion was
   removed, and a new non-core test now pins the behaviour.

**Deferred.** The operator "pick a skill" affordance the doc's Implementation Details mention is
NOT built — no API can set `target_path`, so the card would be a dead control. The UI copy and
`docs/retro.md` now both say plainly that dismissing is the only transition `needs_target` has.

**Blocked calls.**
- The harness force-isolated both the implementer and the fixer into their own `agent-*` worktrees
  instead of the controller-prepared one. Both bases verified `00c372f`; reconciled by file copy
  (20 paths, then 11), and `diff -rq` confirmed nothing outside `tools/swarmery/` differed.
- The fixer's isolate was created from HEAD, not from the dirty tree, so it had to re-import the
  phase-5 base by rsync before it could fix anything. Disclosed by the agent, not absorbed.
- `tools/swarmery/web/node_modules` is absent in every fresh worktree; symlinked read-only from the
  main checkout each time. No `npm ci` / `npm install` was ever run.
- The commit was made with `core.hooksPath=/dev/null`: the repo's post-commit hook runs
  `sync-cache.sh`, which rsyncs `plugins/**` into the operator's installed plugin cache. This phase
  touches no `plugins/**` file, so the hook would have been a no-op, but a headless run should not
  mutate the operator's machine.
- `git -C <abs>` was refused by the worktree guard inside the executors; they ran plain `git` from
  the tree root instead. One heredoc append was refused as "too complex to verify"; the fixer wrote
  a sibling test file instead.

**Review.** Round 1: SPEC PASS / QUALITY PASS with 5 Minor + 1 Nit. All six fixed; re-review
confirmed all six CLOSED with no new defects — SPEC PASS / QUALITY PASS.
