# Spec — autopilot closes a phase itself

## Why

The operator runs plans on autopilot to be asked as little as possible. On 2026-12-20 one phase of plan 097 needed them four times: the PR had to be merged by hand (nothing merges under autopilot), a fix run started after that merge and its uncommitted work was discarded by the run's own teardown, the stored error showed unrelated CLI warnings instead of "stopped by a signal", the merged-with-a-failing-verdict phase had no automatic way on, and a flaky test opened a decision whose allowed answer (`rerun-check`) nobody but the operator gave.

## What

Under autopilot the daemon merges a phase's change request when all of its gates are green, refuses to fix what is already merged and opens the follow-up instead, reruns a failed test-first check once before asking, and answers the decisions whose answer is unambiguous. It never waives a gate. A run that is stopped says so and keeps its uncommitted work. Every automatic loop is bounded, and a spent bound reaches the operator as one item.

## Acceptance criteria

- [ ] **SC-1** — `specs/constitution.md` C-5 and `CLAUDE.md` "Working rhythm" state the autopilot landing exception (autopilot-on plans, the phase run branch `swarm/phase-<id>` only, after verify, review, test-first and CI are green) and that every other gate and every destructive action stays the operator's.
- [ ] **SC-2** — A phase run that exits non-zero stores an error that names how it ended: `stopped by the daemon: <why>` for a daemon-initiated stop, `stopped by signal <name> (exit <n>)` for a signal, otherwise the last stderr lines with `Plugin "…" is enabled … isn't installed` warnings removed.
- [ ] **SC-3** — When a phase run's checkout holds uncommitted tracked edits or untracked files at teardown, they are kept in `refs/swarmery/wip/phase-<id>/<run-uuid>` before the worktree is removed; the run branch's tip is unchanged; the ref is named in the log and in the run's stored detail.
- [ ] **SC-4** — No review-fix or test-first-fix run starts on a phase whose `landing_state` is `merged` (`StartWith` refuses with `ErrPhaseMerged`), and the review stage of such a phase records its verdict without starting a fix.
- [ ] **SC-5** — `repoprovider.Provider` has `Merge`; the GitHub and GitLab providers merge a change request only at the given head SHA (`--match-head-commit` / `--sha`), never with a force or admin flag, and return a typed error for a draft, closed, conflicting or head-moved change request.
- [ ] **SC-6** — On a plan whose autopilot switch is on, the landing poller merges a `pr_open` phase only when verify, review and test-first are each pass or off, the PR is open, not draft and its CI is success or none, no run holds the phase's slot and no decision is open; otherwise it does nothing; a merge appends an `(auto: merge)` decision line to the phase doc.
- [ ] **SC-7** — On a plan whose autopilot switch is on, a phase in `merged-before-verdict` with verdict `fail` gets a follow-up phase created by the daemon from the criteria the verdict text names as not met (every executable criterion when none parse), with a reason starting `autopilot: `, at most once per phase.
- [ ] **SC-8** — A test-first check that fails or errors is rerun once automatically at the same branch tip before a test-first decision is opened; a pass on the rerun opens no decision.
- [ ] **SC-9** — On a plan whose autopilot switch is on, the daemon answers an open test-first decision with `rerun-check` and an open review decision with `repeat` without an orchestrator, within `runcore.AutopilotMaxAnswersPerPhase` answers per phase; it never answers `accept`, `tdd-off`, `accept-as-is`, `allow-add-to-scope` or `raise-quality`; once a phase's budget is spent its one open decision says so and nothing else is opened for it.
- [ ] **SC-10** — `tools/swarmery/docs/guides/guide-plans.md` (and its `uk/` copy), `tools/swarmery/docs/landing.md`, the autopilot policy comment in `internal/phaserun/autopilot.go`, `internal/planrun/prompt.go`'s `AutopilotNote` and `plugins/core/skills/run-plan/resources/daemon-orchestration.md` describe the daemon merging under autopilot and no longer say a human merges every autopilot phase; `plugins/core` semver is bumped.
