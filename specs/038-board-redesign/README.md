# Board Redesign — Inbox + Review Loop

**Started:** 2026-08-10 · **Status:** archived

**Objective.** Turn the Board from a second, unmanaged task tracker into the operational funnel around the Plans flow: a self-cleaning **Inbox** for captured follow-ups, a **Review loop** that actually closes (diff → verify → land/re-run/discard), and honest verification grounded in a persisted start point. Kill the parts nobody uses (5-column kanban ritual, human-picked playbooks) instead of polishing them.

**Evidence base (live DB, 2026-08-10).** 253 board cards: 248 stuck in `triage`, 2 `done` ever, 237 auto-captured from sessions, playbook chosen 1×, labels 0×, dependencies 0×. Meanwhile real work flows through workspace plans (evidence-derived status). The board's unique value — intake + "what is flying right now" — is buried under a dead backlog and a review column with no diff, no merge, no discard.

## Key architecture decisions

1. **Persist the worktree start point; verification measures against it.**
   `internal/dispatch/service.go` `admit()` already holds `acq.StartPoint` (resolved default-branch SHA, `internal/worktree/worktree.go:91`) but never stores it. `internal/verify/service.go:214` calls `DiffFileCount(tk.worktreePath, tk.branch)` — the base **is** the worktree's own HEAD, so the three-dot diff is always 0 files: the `MaxDiffFiles` scope gate is a permanent no-op and `BuildPrompt` (whose third parameter is literally named `startPoint`, `internal/verify/prompt.go:58`) tells the model to judge "the diff vs its own branch". New column `tasks.start_point` (migration 0051) closes both. This also unlocks the Phase 3 diff view.

2. **Captured cards are suggestions with a lifecycle, not tasks.**
   `origin != 'manual'` cards in `triage` get a TTL (auto-archive after 14 days idle, hourly sweeper next to the existing tickers in `cmd/swarmery/main.go`), three one-click exits (**Run** → dispatch, **Plan** → Planning Mode prefilled, **Dismiss** → archive), and a one-time bulk amnesty endpoint to clear the current 248-card graveyard.

3. **Review becomes a real gate with three exits.**
   A card in `in_review` gets a diff view (`start_point...swarm/<T-id>`, computed in the project repo so it survives worktree reclaim), a manual re-verify button (endpoint exists, UI never calls it), **Re-run with feedback** (prompt amendment + back to dispatch), **Discard** (branch delete via the existing `worktree.DeleteBranch` namespace guard + archive), and **Land** (push + `gh pr create`). `done` becomes the consequence of landing/discarding, not a drag.

4. **The board UI collapses to three lanes.**
   Inbox (`triage`) / Working (`todo` shown as a "queued" strip + `in_progress`) / Review (`in_review`), with Done+Archived as a history drawer. The `board_column` enum and the dispatcher trigger (`board_column='todo'`) are **not** changed — this is a presentation collapse, so Phases 1–3 land without touching dispatch semantics.

5. **Playbooks become dispatch policy, not a user choice.**
   `quick-fix` is byte-identical to `standard` — alias it away. `Playbook.Model` is parsed, rendered, and ignored by `runPlaybook` (`internal/dispatch/service.go:751`) — wire it. Auto-select `plan-first` for large/dependent prompts when the card carries no explicit playbook; stamp the choice back on the card so the UI shows what actually ran.

6. **Explicitly out of scope (separate future plan, gated on adoption):** merging the `dispatch` and `phaserun`/`planrun` engines and turning dispatched cards into single-phase micro-plans in the workspace. Phases here are designed to not prejudice that work: the start-point column, the diff endpoint, and the review actions are all reusable by a unified engine.
   Observed while executing this very plan (2026-08-11): there is a **third, unaccounted execution path** — work done by interactive-session subagents (e.g. `/run-plan` dispatching implementers from the operator's Claude Code session). It never registers in `phaserun`/`planrun`, so the plan's sessions panel shows "no sessions ran this plan" while phases are actively being built; the only truth that surfaces is checkbox ticks + `## Completion Report`. The unification plan must cover linking such sessions to the plan (e.g. wsingest matching transcripts that Edit files under the task's `plan/` dir, or an explicit `Swarm-Plan:` marker), not just merging the two daemon engines.

## Phase sequencing

| # | Phase | Doc | Depends on | Repo | Parallelizable |
|---|-------|-----|------------|------|----------------|
| 1 | Verify-truth hardening | `phase-1-verify-truth-hardening.md` | — | swarmery (tools/swarmery) | yes, with 2 |
| 2 | Inbox lifecycle | `phase-2-inbox-lifecycle.md` | — | swarmery (tools/swarmery) | yes, with 1 |
| 3 | Review loop | `phase-3-review-loop.md` | 1 | swarmery (tools/swarmery) | after 1 |
| 4 | Three-lane board | `phase-4-three-lane-board.md` | 2, 3 | swarmery (tools/swarmery) | no |
| 5 | Playbook profiles | `phase-5-playbook-profiles.md` | — | swarmery (tools/swarmery) | yes, anytime |

**Critical path:** 1 → 3 → 4. Phases 2 and 5 can run in parallel lanes at any time.

## Cross-cutting risks

- **Shared checkout, parallel sessions.** Other agents commit in `/Volumes/Work/swarmery` mid-task. Every phase executes in an isolated git worktree on its own branch and stages explicit paths only.
- **`make test` hangs locally** on a pre-existing `planrun` `TestHealStale` issue. Phase prompts mandate targeted package tests (`go test ./internal/dispatch ./internal/verify ...`) plus `go vet ./...`; never block on the full suite.
- **Coverage floor.** `swarmery-ci.yml` gates Go coverage at 70% (excluding `cmd/swarmery`, `web`, `internal/docsfs`). New Go code in `taskcap`, `verify`, `dispatch`, `api` ships with tests in the same commit.
- **Live-data actions.** The Phase 2 amnesty runs against the production board (253 real cards). The endpoint requires an explicit `before` timestamp and supports `dryRun`; the phase's acceptance includes a dry-run count check before the real call.
- **Migrations are append-only.** Current head is `0050_worktree_sweeps.sql`; this plan adds `0051` (phase 1). If another branch lands `0051` first, renumber ours to the next free slot — the executor must check `ls internal/store/migrations | tail` before committing.
- **`gh` availability.** Phase 3's Land action shells out to `gh pr create`; if `gh` is absent or the repo has no `origin`, the endpoint must return a structured error the UI renders as instructions, never a silent failure.

## Definition of Done

- Verifier measures a real diff: `verification_runs` for a task with commits shows a non-zero file count in the scope gate path, and the verifier prompt cites the persisted start point.
- Inbox is self-cleaning: no `origin != 'manual'` card sits in `triage` longer than 14 days; the live board's triage column is under 20 cards after amnesty.
- A dispatched card can be taken from `in_review` to a merged PR (Land), a re-dispatch with feedback, or a deleted branch (Discard) **without leaving the dashboard**.
- Board renders three lanes + history drawer; drag-and-drop is no longer the dispatch mechanism.
- `quick-fix` no longer appears as a separate recipe; a playbook `model:` value is honored by dispatch; cards without an explicit playbook get one stamped at dispatch time.
- Each phase merged to `main` via its own PR with conventional commits; `go vet` + targeted package tests green; `cd web && npm run build` (includes `tsc --noEmit`) green for UI phases.
