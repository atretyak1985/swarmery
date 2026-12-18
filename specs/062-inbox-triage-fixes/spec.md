# Spec — Inbox triage fixes (2026-09-30)

## Problem

A manual pass over the Inbox (295 items: 294 "Check the classifier" + 1 advisor)
produced operator ground truth for 267 sessions and exposed systemic defects in
four places:

- **The D2 classifier is confidently wrong.** Against the operator's labels
  written 2026-09-30: `failure_cause` 220/267, `outcome` 73/268, `task_type`
  198/268. The dominant miss is `abandoned → shipped` (208 cases, mean
  confidence 0.98): the daemon's own one-shot utility sessions ("# How to use"
  generation, trajectory-judge reviews, handoff files) have no commits, so the
  ship-evidence block reads them as abandoned. Synthetic error endings
  (`<synthetic>` model: login expired, spend limit, org-disabled subscription,
  API errors) are labelled `refusal` / `context-exhausted` / `tool-error` / `none`.
- **Run engines are blind to account failures.** On 2026-09-02 ten phase runs
  failed on "organization has disabled Claude subscription access" — two volleys
  of five, each started within one minute. No admission path reads the stored
  account verdict, and phase/plan runs never report one.
- **Phases start on stale trees.** A phase worktree always branches from the
  repo's current branch tip, while a dependency counts as satisfied by ticked
  criteria, not by merge. Dependents start without their dependency's commits
  and block; the same blocked phase was re-dispatched three times in one day
  with identical state.
- **Guardrail and visibility gaps.** The sensitive-files hook blocks
  `.env.example` and lock files in scratchpad worktrees; the server-side auto
  mode classifier's outage (17 events in two weeks, 16 on 2026-09-28) is
  invisible; plugin drift shows 2 errors / 3 warnings and appears to under-count.

## User stories

- As the operator, I want classifier labels I can trust, so the Inbox asks me
  only about decisions that are genuinely uncertain.
- As the operator, I want a measurement I can re-run on my existing labels, so a
  classifier change is judged by numbers instead of another manual triage.
- As the operator, I want runs on a broken account to stop after the first
  failure — or before it — and to be told, so ten phases do not burn on one cause.
- As the operator, I want a dependent phase to see its dependency's work, and a
  blocked phase not to be re-run while nothing changed.
- As an agent, I want to edit `.env.example` and a scratchpad lock file without
  tripping a guardrail meant for secrets and real lock files.

## Boundaries

- Existing ground-truth labels are never modified, copied or deleted.
- Classifier changes are rules + evaluation; historical decisions are not rewritten.
- New `failure_cause` options stay backward compatible with labels written
  before them.
- The daemon never merges branches and never repairs another project's plugin
  installs without the operator's explicit action.

## Acceptance criteria

- [ ] **SC-1** — `auth`, `quota` and `api-error` are valid `failure_cause` answers and ground-truth values; a legacy label `other` counts as agreement with any of the three, and no existing `ground_truth` value changes.
- [ ] **SC-2** — A session with zero turns never gets a `decisions` row and never appears in the labelling queue.
- [ ] **SC-3** — `swarmery decide eval` replays the classifier over the latest label per (subject, question) and reports agreement per question without writing to the database it reads.
- [ ] **SC-4** — Every recorded synthetic error text (org-disabled subscription, session / weekly / spend limits, OAuth expired, login expired, not logged in, `API Error: …` incl. 529 and ENOTFOUND, request timed out) maps by rule to `outcome=failed` and the expected `auth` / `quota` / `api-error` cause.
- [ ] **SC-5** — A one-shot session whose last assistant turn ended `end_turn`, with no file edits, no commits and no API error, is labelled `shipped` / `none` by rule (`backend=rules`).
- [ ] **SC-6** — A phase or whole-plan run is never labelled `planning`, and a phase run that finished with every criterion ticked is never labelled `blocked-on-operator`.
- [ ] **SC-7** — On the operator's triage labels (written on or after 2026-09-29) the eval reports outcome ≥ 85% and failure_cause ≥ 90%. task_type ≥ 90% is not met (86.4%); it is an accepted deviation (2026-10-01), held safe by `d2.task_type=1.01`.
- [ ] **SC-8** — After an auth or quota failure on an account, no engine (dispatch, phase run, plan run) admits another run on that account, while runs on other accounts are still admitted.
- [ ] **SC-9** — Concurrent admissions on an account whose verdict is older than the TTL trigger exactly one pre-flight probe, and a negative probe admits none of them.
- [ ] **SC-10** — A quota-opened breaker closes by itself after the limit's reset time; an auth-opened breaker closes only after a successful probe or login; an open breaker is an Inbox alert with a "Probe & resume" action.
- [ ] **SC-11** — A phase whose unmerged dependencies are all contained in one branch tip starts in a worktree that contains those commits, and its verification diff shows only its own commits.
- [ ] **SC-12** — A phase whose unmerged dependencies sit on divergent branches is refused at admission with the list of branches to merge first.
- [ ] **SC-13** — Re-running a blocked phase whose state has not changed is refused unless the request forces it.
- [ ] **SC-14** — `/api/health` exposes `autoModeClassifier` (no-verdict count in the last hour, time of the last one, sessions affected), and a burst inside ten minutes raises exactly one Inbox alert.
- [ ] **SC-15** — The sensitive-files hook allows `.env.example`, `.env.sample`, `.env.template` and lock files under the OS temp dir, and still blocks `.env`, `.env.production`, lock files in a repo, and `.env` / `*.pem` under the temp dir.
- [ ] **SC-16** — Plugin drift detection judges the install Claude Code actually loads for a project — the first applicable record in list order, the loader's own rule (amended 2026-10-01, phase 7 option 1) — and `/api/health` reports `pluginDrift` 0 error / 0 warn after the operator's repair.
- [ ] **SC-17** — The classifier shadow-agreement phase is re-run on eval numbers and records a keep-shadow / promote / cut decision for each D2 question.
- [ ] **SC-18** — In the week after the hook fix reaches this machine (2026-10-01 → 2026-10-08), `protect-sensitive-files` blocks no template `.env*` file and no lock file under the OS temp dir. Legitimate blocks don't count. *(Reworded 2026-10-02: R3 groups every block of the hook, so "no recurring error group" cannot tell a fix from a hook doing its job.)*
