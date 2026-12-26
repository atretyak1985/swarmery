# Summary: a ready checkout for manual checks

An open `[MANUAL]` criterion now runs on the right code from the dashboard, whatever the operator's own checkout holds. A click on **Prepare the check** makes the daemon fetch and put the phase's code into a separate, detached, locked directory `check-<phaseId>` under the worktree root: the run branch while the phase is unmerged, the default branch once it is merged (a squash merge counts) or when it has no run branch. Each command of a manual criterion gets a copy button whose text is `(cd '<path>' && <command>)`. The dashboard runs nothing and ticks nothing, and the operator's checkout is never touched.

- **Phase 1:** `POST`/`GET /api/epics/{taskId}/phases/{phaseId}/check-checkout` (operator only, behind `requireDashboardSession`). The prepared commit is recorded in `refs/swarmery/check/phase-<id>` (no migration), the directory is under `git worktree lock` so the janitor skips it, and an update of a directory holding work is refused with `check-checkout-dirty` (with `files`) or `check-checkout-moved`, changing nothing.
- **Phase 2:** `CheckCheckoutSweep` on the 10-minute tick removes a check directory once its phase has no open `[MANUAL]` box or its plan is archived or gone. It keeps a directory with a modified tracked file, an untracked non-ignored file, a HEAD other than the recorded commit, or a process or session inside, and never uses `--force`.
- **Phase 3:** the check card on the Criteria tab and in the manual-check list, in five states (none, preparing, ready, offline, refused) and both languages, with what to do placed before the refusal's files.
- **Phase 4:** the plans guide (en + uk) describes which code the directory holds, that the dashboard runs nothing, that dependencies are not installed, when the directory disappears and when it stays, the two refusals, and the two routes. The whole web suite, `go vet` and the `phaserun`/`wtjanitor` suites pass.

Still open:

- Phase 4's `[MANUAL]` checks: `make -C tools/swarmery build` and `make -C tools/swarmery test` outside the run sandbox; one real phase with an unmerged branch whose copied command runs from the home directory on the commit the card shows; and that phase's directory gone within 10 minutes after its last `[MANUAL]` box is ticked.
- **Phase 5 is optional and still open:** a separate button that fast-forwards the local default branch on a clean checkout (D-2, AD-8, SC-7). The plan's goal is met without it.
