# A ready checkout for manual checks
**Started:** 2026-12-26 · **Status:** active

## In plain words

Деякі перевірки в плані може зробити лише людина: запустити команду в себе і подивитися на результат. Зараз дашборд показує команду, але не каже, на якому коді її запускати, тому вона падає, коли код фази ще не влито або локальна копія відстала. Після цього плану біля таких перевірок є кнопка, яка готує окрему теку з потрібним кодом, і готова команда для копіювання, що працює з будь-якої теки. Зайві теки Swarmery прибирає сам, але ніколи не чіпає теку з незбереженою роботою. Робоча копія оператора в основній частині плану не змінюється. Остання, необов'язкова частина додає окрему кнопку, яка безпечно підтягує основну гілку. Головний ризик – видалити щось потрібне під час прибирання, тому кожна відмова прибирати має свій тест.

## Objective

An open `[MANUAL]` criterion is runnable from the dashboard on the right code, whatever the operator's own checkout holds.

Observed on 2026-12-26 with plan 101, phase 4: the criterion's command failed with `directory not found`. The local `main` was 20 commits behind `origin/main`, and the test existed only on the unmerged branch `swarm/phase-122080`. A pull would not have helped, and all 4 locally modified files were also changed upstream.

## Decisions

- **D-1** (cheap, decided) — Pull the operator's checkout, or prepare a separate directory? → a separate directory
- **D-2** (cheap, decided) — Where does the safe update of the local default branch go? → the last, optional phase

## Architecture decisions

- **AD-1 — One detached checkout per phase.** `<worktree root>/<project slug>/check-<phaseId>`, the path from `worktree.Manager.Path` (`tools/swarmery/internal/worktree/worktree.go`). Detached, so it never holds `swarm/phase-<id>` checked out and never blocks a run or the branch cleanup after a merge. Created through the `s.Git` seam, not `Acquire`, which always creates a branch.
- **AD-2 — The daemon picks the commit.** After `git fetch`: the default branch when the phase is merged or has no run branch, otherwise the run branch. Merged means `landing_state = 'merged'`, `landed_at` set, or `depStateOf` = `depMerged` (`tools/swarmery/internal/phaserun/base.go`), which also recognises a squash merge. A failed fetch falls back to the last known refs and says so.
- **AD-3 — No migration.** The prepared commit is recorded in `refs/swarmery/check/phase-<id>`, beside the existing `refs/swarmery/{attempts,landed,wip}`. It keeps the commit from being garbage-collected and shows whether somebody committed in the checkout.
- **AD-4 — Locked against the janitor.** The checkout is under `git worktree lock`. `wtjanitor.Classify` and `internal/wtcleanup` already skip locked worktrees, so neither changes. Its own sweep removes it.
- **AD-5 — Work is never lost.** An update or a removal is refused when the checkout has a modified tracked file, an untracked non-ignored file, or a HEAD other than the recorded commit. Removal also waits while a process or a session is inside (`wtjanitor.ProcLiveness`).
- **AD-6 — Operator only.** The routes sit behind `requireDashboardSession`, like `worktree/resolve` (plan 098, D-7). An orchestrator cannot call them.
- **AD-7 — The dashboard never runs the command.** It may spend tokens, and the tick is the operator's. The copied text is `(cd '<path>' && <command>)`: a subshell, so the operator's terminal stays where it was.
- **AD-8 — Updating the default branch is a separate action.** Fast-forward only, on a clean checkout, on a click. Nothing in phases 1–4 writes to the operator's checkout.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | The daemon prepares a check checkout | `phase-1-prepare-checkout.md` | — |
| 2 | The daemon removes it when the checks are done | `phase-2-cleanup-sweep.md` | 1 |
| 3 | The button and the ready command | `phase-3-check-card.md` | 1 |
| 4 | Quality gate: whole suites, guide, one real check | `phase-4-quality-gate.md` | 2, 3 |
| 5 | Optional: update the local default branch safely | `phase-5-fast-forward.md` | 4 |

Critical path: 1 → 3 → 4. Phase 2 can run beside phase 3. Phase 5 is optional: skip it and the plan's goal is still met.

## Risks

- A removal could destroy something the operator wanted. Every refusal in AD-5 has a test that compares the directory before and after.
- The checkout has no installed dependencies (`node_modules` is not lent, because builds write into it). A command that needs them installs them itself; the card says so.
- Each checkout is a full working tree on disk. There is at most one per phase, and phase 2 bounds its life.
- A long fetch or checkout holds the request open. The button shows progress, and a second click for the same phase waits for the first.

## Definition of Done

- Phases 1–4 done; `make -C tools/swarmery build`, `make -C tools/swarmery test` and `npm --prefix tools/swarmery/web test` exit 0.
- On a phase whose code is only on its run branch, the operator copies the command from the dashboard and it runs on that branch without any git step.
- SC-7 belongs to phase 5 and is not required for done.

## Next waves

- A button that discards a check checkout with unsaved work, with confirmation.
- The same button on the Needs you page's manual-check item.

## Constitution check

- C-1 Vendor neutrality — complies: only `tools/swarmery/**` and `specs/` change.
- C-2 Graduation rule — complies: no plugin components.
- C-3 Template resolution — complies: no templates.
- C-4 Plugin semver — complies: no plugin changes, so no bump.
- C-5 Operator gates — complies: the daemon only creates and removes its own checkout; the default branch moves only on the operator's click (AD-8); each phase lands through a PR.
- C-6 Plans in specs/ — complies: `specs/102-manual-check-checkout/`.

## Artifacts

- spec.md — written
- research.md — written
- checklists/requirements.md — written
- data-model.md — not needed — no schema change (AD-3)
- contracts/ — not needed — the routes are specified in phases 1 and 5
- quickstart.md — not needed — phase 4 carries the hand check
