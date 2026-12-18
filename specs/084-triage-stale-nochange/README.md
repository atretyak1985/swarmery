# Inbox triage follow-up — stale errors and no-change card close

**Started:** 2026-10-25 · **Status:** archived

**Objective.** Close two gaps found on 2026-10-25, when three triage-created fix cards (T-exfh4o, T-k07s4v, T-056zam) needed no fix on main (2f955fae) and could only be archived with an unticked "committed" box:

1. **Triage files fix cards for errors that no longer reproduce.** Before a fixable friction verdict becomes a fix card, triage must check deterministically (in Go, not on the judge's word) whether the error's source still exists, and down-rank stale errors to a plain tracked recommendation with the reason recorded.
2. **A card cannot close as "already fixed / not a defect".** The card micro-plan's criterion 1 can only pass with a commit, and nothing ticks a card micro-plan doc at all. Give the card flow a legitimate, evidence-backed no-commit close path that leaves the micro-plan Done.

## Architecture decisions (grounded)

- **Where cards come from.** `tools/swarmery/internal/api/triage_friction.go` `frictionSource.Apply` — a `fixable` verdict files a T1 recommendation (`fileTriageRec`) and, when the item has a project, a `triage.ClassCard` `fix-card` follow-up suggestion. That follow-up is the card. The down-rank therefore lives in `Apply`: a stale group keeps its T1 recommendation but its follow becomes `ClassPlain` / `track` (no card), and the stale reason is appended to the recommendation detail. `Prepare` also adds the staleness facts to the judge's evidence so the judge may choose `noise`.
- **Staleness signals** (measured against the three real cases in the live DB, recommendations 184/186/187):
  - *Missing ephemeral path* — an absolute path in `errGroup.Example` (≤160 runes, may be cut) that does not exist on disk and lies outside the project's primary repo root or under a worktree container (`/.claude/worktrees/`, `/worktrees/`, a sibling `<repo>-wt/` dir, OS temp dirs). Rec 187: `/Volumes/Work/swarmery/.claude/worktrees/agent-a8e13fa27ab02c5ee`. Rec 186: `/Volumes/Work/swarmery-wt/canvas-v3-plans/...` (outside `/Volumes/Work/swarmery/`).
  - *Transient branch* — every sample session (`sessions.git_branch`, `sessions.cwd`) ran on a branch other than the repo's default (`archmap.DefaultBranch`), and for each that branch ref no longer exists or its cwd is gone. Rec 184: sessions on `swarm/plan-566` (cwd a removed daemon worktree) and `fix/planner-turn-budget` — both refs deleted.
  - A group is stale only when every referenced absolute path is missing-ephemeral, or the transient-branch signal holds. A path that exists, or a sample on the default branch, keeps the group live. Errors on probe (no repo, git failure) never mark stale — fail open to today's behaviour.
- **Card micro-plan** is minted by `tools/swarmery/internal/taskdir/taskdir.go` `phaseDoc`. Criterion 1 is reworded to a disjunction: committed with the trailer, **or** closed as no change needed (already fixed / not a defect / duplicate) with the evidence written in the `## Completion Report`.
- **Ticking.** `tools/swarmery/internal/wsingest/tick.go` `TickPhaseChecklist` resolves only `epic_phases.activated_board_task_id`, so a card's own micro-plan (`tasks.workspace_dir` + `/plan/phase-1-task.md`) is never ticked by the done paths (`dispatch.finishDone`, `api.applyTerminalColumnEffects`). It gains a micro-plan fallback that ticks only when the doc's Completion Report has content — evidence first, then the boxes.
- **Evidence on the sentinel path.** `dispatch.finishDone` (sentinel `PREMISE STALE` / `NO-OP` / `DUPLICATE`) writes the sentinel line into an empty micro-plan Completion Report before ticking, so the existing agent no-op path closes honestly.
- **Operator path.** A new `POST /api/board/tasks/{id}/close-no-change` (`{reason: already_fixed|not_a_defect|duplicate, evidence: string}`, evidence required) beside `land`/`discard` in `tools/swarmery/internal/api/tasks_review.go`: writes the Completion Report, sets `result_note`, moves the card to done via the shared terminal effects. Phase 3 adds the button in `web/src/workspace/task/TaskActions.tsx`.

## Phase sequencing

| # | Phase | Doc | Depends on | Parallelizable |
|---|---|---|---|---|
| 1 | Stale-error probe in friction triage | `phase-1-stale-error-probe.md` | — | yes (with 2) |
| 2 | Evidence-backed no-change card close (Go) | `phase-2-no-change-close.md` | — | yes (with 1) |
| 3 | Close-no-change action in the card UI | `phase-3-close-action-ui.md` | 2 | no |

Critical path: 2 → 3. Phase 1 runs alongside 2. All three land on one branch `feat/triage-stale-nochange-close` and one PR.

## Risks

- **Over-suppression.** A real bug first seen on a since-merged feature branch could be down-ranked. Mitigation: down-rank, not drop — the T1 recommendation is still filed and visible, only the card is withheld, with the reason recorded.
- **Truncated example paths.** `Example` is cut at 160 runes. A cut path does not exist either. Mitigation: only paths whose nearest existing ancestor is outside the repo root or under a worktree container count, and the transient-branch signal is independent.
- **Shared checkout.** Other sessions commit to `/Volumes/Work/swarmery`. Every executor runs with `isolation: worktree` and commits immediately (the worktree janitor deletes uncommitted worktrees).
- **No daemon install.** `make install` and merge are the operator's calls.

## Definition of Done

- All phase criteria ticked. `go build ./... && go vet ./...` clean. Tests green for `internal/api`, `internal/taskdir`, `internal/wsingest`, `internal/dispatch` (load-flaky failures re-run on their own). `web` `npm run build && npm test` green.
- Regression tests: a stale-path / transient-branch error yields no fix-card follow and records the reason; a card closes without a commit when evidence is present, its micro-plan ends fully ticked with a Completion Report, and is refused without evidence.
- core:code-reviewer verdict recorded; PR open with the template filled with real gate output; not merged.
