# Spec — operational verification gaps

## Problem

A long session is cleared and a fresh one resumes from a handoff that lacks the repo state it
was written against. A headless run starts on an account with no quota left and dies mid-phase.
A model or effort change is accepted on evidence from different work. Two sessions edit the
same file in one checkout and nobody sees it. In each case the model's own account stands in
for a check that could have been run outside it.

## User stories

- As the operator resuming from a handoff, I see the exact HEAD, branch and uncommitted files
  the brief was written against, plus what is out of scope and what is still failing.
- As the operator scheduling night work, runs do not start on an account I know is nearly
  exhausted, and the board tells me when they will.
- As the operator deciding on a model or effort change, I compare the candidate and the
  incumbent on the same fixed tasks with deterministic checks, and see pass count, turns and
  cost side by side.
- As the operator running parallel sessions, I see when two live sessions touch the same file.

## Acceptance criteria

- [ ] **SC-1** — A generated handoff file ends with a recorded (non-model) anchor section carrying HEAD sha, branch and uncommitted paths, or `unknown` when the cwd is not a git repo.
- [ ] **SC-2** — The handoff prompt requires `Non-goals` and `Open risks & failed checks` sections.
- [ ] **SC-3** — dispatch, planrun and phaserun refuse to start a run when the resolved account's fresh headroom is below `SWARMERY_QUOTA_FLOOR`, and the refusal names the window and reset time.
- [ ] **SC-4** — Unknown or stale headroom, or `SWARMERY_QUOTA_FLOOR=0`, never blocks a run.
- [ ] **SC-5** — `evals/bench/` holds ≥5 fixed tasks whose checks pass on the reference patch and fail on the untouched fixture, proved by a stub self-test.
- [ ] **SC-6** — `swarmery modeleval` accepts candidate and baseline bench results and lets them decide pass/fail.
- [ ] **SC-7** — The dashboard shows files touched by ≥2 non-finished sessions inside a time window.
- [ ] **SC-8** — All repo gates are green on every branch and `plan/SUMMARY.md` exists.
