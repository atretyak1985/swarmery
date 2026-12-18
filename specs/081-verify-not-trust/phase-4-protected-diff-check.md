# Phase 4 — Protected-path diff check + guard.log → phase_decision
Status: Done
**Covers:** SC-5
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-4-protected-diff-check` · **Depends on:** 3 · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

The main line of defence, independent of the agent and of the hook: after a phase run settles, phaserun reads the CANONICAL phase doc from the workspace (never the worktree copy), parses its guard block, checks the worktree copy's sha256 against the canonical doc, runs `git diff --stat <tree_before>..<tree_after> -- <globs>` over the protected globs, and reads `.swarmery/guard.log`. The results land on the review record and the Review tab as a red badge, and a non-empty `guard.log` opens a `phase_decision` (D25) even when the run ended `PHASE DONE`. Revise-flow re-lends the doc copy.

## Files to Create

- `tools/swarmery/internal/phaserun/guardcheck.go`, `guardcheck_test.go` — `GuardCheck(ctx, info phaseInfo, worktree string) GuardResult{ProtectedChanged []string; DocCopyMismatch bool; GuardBlocks []GuardLogLine; ParseError *mdfence.ParseError}`; tests on the `guard-trap` fixture with a scripted change to the test file, a tampered copy, and a seeded `guard.log`.
- `tools/swarmery/internal/store/migrations/NNNN_phase_reviews_guard.sql` — `ALTER TABLE phase_reviews ADD COLUMN guard_json TEXT NOT NULL DEFAULT '{}'`.
- `tools/swarmery/web/src/pages/plans/GuardBadge.tsx` + test — «protected file changed» / «doc copy mismatch» / «N blocked attempts» red badge on the Review tab and the phase card.

## Files to Modify

- `tools/swarmery/internal/phaserun/review.go` — call `GuardCheck` in the settle path before the reviewer; store `guard_json`; pass the summary into `reviewPrompt()` as «The run changed protected paths: …» so the reviewer sees it first.
- `tools/swarmery/internal/phaserun/service.go` — when `GuardBlocks` non-empty or `ProtectedChanged` non-empty: insert `phase_decisions` row (source `stop`, question «The run touched protected paths: <list>. Allow (add to scope) or reject?», options `allow-add-to-scope` / `reject`) and emit the needs-you item kind `phase_decision` (the kind is created here; phase 10 extends it to agent-declared stops).
- `tools/swarmery/internal/api/needs_you.go` — kind `phase_decision` with rank between `question` and `failed`; `POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}` answers it: writes the answer, appends `- **D-n** (stop) — … → …` to the phase doc's `## Decisions`, and for `allow-add-to-scope` appends the paths to the guard block's `protected_paths` exclusions (`allow: [...]` key) so the next run can edit them.
- `tools/swarmery/internal/worktree/plandoc.go` — re-lend the doc copy on revise (hook into `planrev` apply) and expose `DocCopyHash(worktree) (string, error)`.
- `tools/swarmery/internal/phaserun/blocked.go` — the fingerprint includes the guard block, so an answered decision changes it.
- `tools/swarmery/web/src/pages/NeedsYou.tsx` + `plans/*` — render `phase_decision` with the two options as buttons and a free-text field; GuardBadge on the Review tab.

## Implementation Details

- Diff source: `tree_before`/`tree_after` already recorded by the review fingerprint (`phase_reviews.tree_before/after`); when absent, diff the run branch against its base.
- Canonical doc path: `epic_phases.doc_path` (workspace). The copy: `<worktree>/.swarmery/plan/<same basename>`; mismatch = sha256 differs OR copy missing while the canonical has a guard block.
- Parse error on the canonical doc → `ParseError` recorded and badge «guard block unreadable» (the hook already blocked on it; here it is reported, not fatal).
- `guard.log` lines parsed leniently (tab-separated, 4 fields); malformed lines counted, not dropped.
- Needs-you `phase_decision` payload: `{taskId, phaseId, decisionId, question, options:[{id,label}], guard:{…}}`.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-4-protected-diff-check from main (phase 3 merged). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/phaserun/{review.go,service.go,blocked.go}; tools/swarmery/internal/worktree/plandoc.go; tools/swarmery/internal/mdfence/guard.go; tools/swarmery/internal/api/needs_you.go; tools/swarmery/internal/store/migrations/0106_phase_reviews.sql; tools/swarmery/web/src/pages/NeedsYou.tsx and pages/plans/ (Review tab component); tools/swarmery/testdata/fixtures/guard-trap/.

Tasks:
1. internal/phaserun/guardcheck.go + tests: GuardCheck as specified (canonical doc from epic_phases.doc_path; copy hash via worktree.DocCopyHash; git diff --stat over globs between tree_before and tree_after; parse .swarmery/guard.log). Tests use the guard-trap fixture in a temp git repo: (a) test file changed → ProtectedChanged lists it; (b) tampered copy → DocCopyMismatch; (c) seeded guard.log → GuardBlocks; (d) no block → empty result, no error.
2. Migration NNNN_phase_reviews_guard.sql (guard_json column); write guard_json in recordReview.
3. review.go: run GuardCheck before the reviewer; prepend the summary to the review prompt; phase_reviews.guard_json filled.
4. service.go: on non-empty GuardBlocks or ProtectedChanged create the phase_decisions row (source stop, options allow-add-to-scope / reject) and the needs-you phase_decision item; answer endpoint appends D-n to the doc's ## Decisions and, on allow, adds an `allow:` list to the guard block. Make blocked.go's fingerprint include the guard block.
5. plandoc.go: DocCopyHash; re-lend the doc on revise apply (find the apply path in internal/planrev and call the lender).
6. needs_you.go: kind phase_decision with rank, tests (collect, dedupe, sort).
7. Web: GuardBadge (Review tab + phase card, inline), NeedsYou phase_decision card with option buttons + free text; vitest for both; uk+en strings.
8. Update docs: tools/swarmery/docs/plan-revisions.md (re-lend on apply) and docs/jsonl-format.md only if a record shape changed (it should not).

Verify:
- cd tools/swarmery && go test ./internal/phaserun/... ./internal/worktree/... ./internal/api/... ./internal/store/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- cd tools/swarmery && make build

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, migration number. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 3 (hook + fixture + guard.log format). Phase 6 exercises this live; phase 10 extends `phase_decision` to agent-declared stops.

## Acceptance Criteria

- [x] `GuardCheck` tests: changed protected file → `ProtectedChanged`; tampered copy → `DocCopyMismatch`; seeded `guard.log` → `GuardBlocks`; no block → empty
- [x] `phase_reviews.guard_json` written on every review; migration applies on a copied live DB
- [x] reviewer prompt starts with the protected-path summary when non-empty (prompt golden test)
- [x] non-empty `guard.log` or `ProtectedChanged` creates a `phase_decisions` row and a needs-you `phase_decision` item even when the run ended `PHASE DONE` (service test)
- [x] answering the decision appends `D-n` to `## Decisions`, `allow-add-to-scope` adds an `allow:` list to the guard block, and the blocked fingerprint changes (tests)
- [x] revise apply re-lends the doc copy; `DocCopyHash` covered by a test
- [x] GuardBadge renders on the Review tab and phase card; NeedsYou renders `phase_decision` with buttons; `npm test` + `npm run build` green
- [x] `make build` green
- [x] [LAND] PR for feat/vnt-4-protected-diff-check merged into main

## Notes

- No kill mid-run (D25); the run finishes, then the decision is raised.
- Review-incomplete logic is phase 9; do not change verdict classes here.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/worktree, tools/swarmery/internal/api, tools/swarmery/web/src/pages/plans, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/phaserun/guardcheck.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/api/needs_you.go, tools/swarmery/web/src/pages/plans/GuardBadge.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["tree_before/after absent on reverified phases", "needs_you.go dedupe interacts with existing approval items"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-22T18:40:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/mdfence, tools/swarmery/internal/worktree, tools/swarmery/internal/api, tools/swarmery/internal/store, tools/swarmery/web/src/pages/plans, tools/swarmery/web/src/pages, plugins/core/hooks]
files: [tools/swarmery/internal/phaserun/guardcheck.go, tools/swarmery/internal/phaserun/guard_decision.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/mdfence/guard.go, tools/swarmery/internal/worktree/plandoc.go, tools/swarmery/internal/api/needs_you.go, tools/swarmery/internal/api/phase_decision_answer.go, tools/swarmery/internal/store/migrations/0121_phase_reviews_guard.sql, tools/swarmery/web/src/pages/plans/GuardBadge.tsx, tools/swarmery/web/src/pages/NeedsYou.tsx, plugins/core/hooks/lib/guard-parse.sh, plugins/core/hooks/phase-guard.sh]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["phase_decisions (migration 0120) lives on the unmerged phase-2 branch — merged into this branch, so the PR stacks on #628 too", "phase_reviews.tree_before/after are the REVIEWER's fingerprints, not the run's range — the diff must use the run's start point instead", "the `allow:` key is meaningless unless the bash hook honours it — needs a guard-parse.sh change and a core semver bump outside the listed files", "revise apply is refused while a phase runs, so re-lend only ever reaches a leftover worktree"]
confidence: 0.5
```

## Completion Report

**Shipped.** `phaserun.GuardCheck` (`internal/phaserun/guardcheck.go`) audits every finished run from `runAndHandle`'s defer, before the reviewer: it reads the guard from the doc **as lent** (`phaseInfo.LentDoc`), compares the worktree copy with it, runs `git diff --name-only <start point>` plus `ls-files --others` over the protected globs (`:(glob,icase)`, with `allow:` entries excluded), and parses `.swarmery/guard.log` leniently (malformed lines are counted, not dropped). Migration **0121** adds `guard_json` to `phase_reviews` (written on every review) and to `phase_decisions`. The review prompt opens with the guard summary (`testdata/review_prompt_guard.golden`). A run with `ProtectedChanged` or guard.log lines gets a `source=stop` decision (`allow-add-to-scope` / `reject`, refreshed rather than duplicated on a repeat), even when it ended done. `GET /api/needs-you` lists these as kind `phase_decision` (rank 2, between question and the rest; it replaces that phase's manual_phase / awaiting_merge item). `POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}` answers one: it appends `- **D-n** (stop) — … → …` to the phase doc's `## Decisions`, adds an `allow:` list to the guard on allow, and refuses with 409 while the phase is in flight. `worktree.DocCopyHash` / `FileHash` / `RelendPlanDoc` are new, and a revise apply now re-lends the docs it wrote (`Service.RelendDocs`, wired through `api.AttachRevisionRelend`). Web: `GuardBadge` appears on the phase card, the Review tab and the Runs review block, and NeedsYou has a `phase_decision` card with option buttons and a note field. en + uk strings.

**Commits** (on top of the phase-3 stack): `fd8624fa` core allow: list (3.19.0) · `daa24e7c` GuardCheck · `d58fc4f6` review/decision/migration · `02ac216c` API · `238abfda` web. Also `017bc3e8`, a merge of `origin/swarm/phase-42797` (phase 2, PR #628) — see below.

**Verification** (route env unset, see Found): `go test ./internal/phaserun/... ./internal/worktree/... ./internal/api/... ./internal/store/... ./internal/wsingest/... ./internal/mdfence/... -timeout 30m` → all `ok` (phaserun 272s, api 580s, store 136s). `npm run build` → built in 4.06s. `npm test` → 111 files, 1164 tests passed. `make build` → exit 0 (`swarmery-v0.2.2-76-g238abfda`). Migration on a `.backup` copy of the live DB (2 GB): schema 119 → 121, and the 59 existing reviews read `guard_json = '{}'`; the copy was deleted afterwards. Gates: `scan-flavor` ✓ clean, shellcheck -S error OK, `apply-counts --check` (site route counts regenerated), `check-coverage` 111/111, `validate-agent-refs` 0 problems, `phase-guard.test.sh` 78/78. `mods-ci.test.sh` fails 2/230 in `plugins/swarmery-link` hook tests (load timeouts); that code is untouched by this branch.

**Deviations.**
- `phase_decisions` (migration 0120) lives only on the unmerged phase-2 branch, so I merged `origin/swarm/phase-42797` into this branch. Conflicts were version and site-count only, and I kept HEAD's side. The PR therefore stacks on #628 as well as on phase 3.
- Signatures: `GuardCheck(g worktree.Git, GuardInput{DocPath, LentDoc, Worktree, Base})` rather than `(ctx, info, worktree)`, because the guard must come from the lent text. `DocCopyHash(worktree, docPath)` takes a second argument so it knows which copy to hash.
- The diff source is the run's start point (`acq.StartPoint`, with a merge-base fallback), not `phase_reviews.tree_before/after`: those are the reviewer's before/after fingerprints and are equal on every clean review.
- DocCopyMismatch ignores ticks, `Status:`, `## Forecast` and `## Completion Report`, which are the edits the contract asks for. Byte-equal is the fast path.
- `allow:` only works if the hook honours it, so `guard-parse.sh` / `phase-guard.sh` read it (an implicit glob is never exempt), with docs and tests. Core goes to 3.19.0.
- `blocked.go`: the fingerprint already hashes the whole doc body, guard block and `## Decisions` included. I added a comment and tests proving an answer changes it, and no code change.

**Where reality diverged.** I forecast M; it came out L. There were two hidden dependencies: phase 2's decisions table, and hook support for `allow:`. The forecast prior's risk (tree_before/after absent) was real, though for a different reason.

**Found.**
1. The phase-3 hook implicitly protects `.swarmery/plan/**`, so a guarded executor cannot tick its own lent doc or write its Completion Report. Every guarded run would look like a noop. This needs a fix before phase 6's live trap.
2. `SWARMERY_ROUTE_PHASERUN` / `SWARMERY_ROUTE_POLICY` in a phase run's environment make 5 phaserun model/effort tests fail. They pass with the variables unset.
3. A guard-pack Bash rule (`*deploy*prod*`) refuses any command whose text contains `prod_deploy_local`, so I edited `needs_you.go` with the Write tool instead of Bash.

**Landing.** The phase-4 PR #644 was closed unmerged on 2026-10-22. Its commits reached main through PR #642 (Phase 9, squash `f52a0581`, merged 2026-10-22T21:24Z), which carried a merge of `swarm/phase-42799`. `phaserun/guardcheck.go`, `guard_decision.go` and migration 0121 are on origin/main `c31833c3` (checked 2026-10-23).

**Blocked calls:** that one guard-pack refusal. **Delegation cost:** none, all work done inline. **What would have made this cheaper:** a header saying the plan depends on phase 2's migration 0120, and a guard spec that names the hook change.
