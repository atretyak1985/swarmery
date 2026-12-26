# Summary: a critic with fresh eyes in the planning wizard

When the wizard's `plan` stage stops for review for the first time, a new read-only session that knows nothing about the interview reads the plan and the code and names what is weakest: at most five points, each with evidence, a cost, a change and a confidence, plus what it did not check. The operator ticks the points worth taking and returns the stage with them; the daemon records which were taken.

- **Phase 1:** `internal/plancritic` — the prompt, the reply parser, the `planning_critiques` table and the read-only run, with staleness from a hash of the plan dir.
- **Phase 2:** the wizard starts the critic on the first close of `plan`, approve/return/cancel stop it, `stage/return` takes `critiquePoints`, and `SWARMERY_PLANNING_CRITIC` turns the automatic start off without a restart.
- **Phase 3:** the "What is weakest" card on the review page, in all six states and both languages; Approve is never gated, and a point about a `spec`-stage file links to that file instead of offering a checkbox.
- **Phase 4:** the plans guide (en + uk) describes the critic, its limits, the switch and the routes; a `prompteval`-tagged test runs the real critic on a tiny repository with a false premise, or on any plan named by `CRITIC_EVAL_PLAN` / `CRITIC_EVAL_ROOT`.

The critic blocks nothing and repairs nothing: a failed or unreadable reply is one line on the card.

Still open: the operator's runs — the prompt eval on their machine, the same eval on a copy of `specs/098-leftover-worktree-modal/` without its phase docs, and one real new plan whose rewritten README shows a chosen point. After ten plans, the count below decides whether the critic stays:

```bash
sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT count(*), sum(json_array_length(points)), sum(json_array_length(taken)) FROM planning_critiques WHERE status='done'"
```
