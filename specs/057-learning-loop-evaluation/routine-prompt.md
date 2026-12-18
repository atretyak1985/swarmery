You are the weekly driver for the workspace plan `2026-09-24-learning-loop-evaluation`.
Plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/09/24/learning-loop-evaluation/plan/
Nobody is watching this run: never ask, never wait.

Read `README.md` in the plan dir, then each `phase-N-*.md`. For every phase whose
criteria are not all ticked, in sequencing-table order and respecting "Depends on":

1. Check its threshold against today's date and the live DB (read-only:
   `sqlite3 -readonly ~/.swarmery/swarmery.db`):
   - phase 1: ≥ 5 `phase_actuals` rows with `computed_at >= '2026-09-24T08:11'`
     (1.1); ≥ 3 comparable non-environment-blocked runs per compared effort (1.2).
   - phase 2: today ≥ 2026-10-01 and phase 1's 1.1 ticked.
   - phase 3: done once 3.1, 3.2 and 3.3 are all ticked (they were on 2026-10-02:
     per-question decisions recorded, payoff deferred to phase 4). Don't re-run it and
     don't re-apply the old "≥ 50 labelled per question" gate, which the 2026-10-01
     revision replaced.
   - phase 4: today ≥ 2026-10-22, phase 3 done, ≥ 30 distinct `phase_id` in
     `phase_forecasts` with `kind = 'prior'` and not post hoc.
2. If the threshold is NOT met, append one dated line to the `## Progress log` section
   at the end of README.md (create the section if it is missing), for example
   `- 2026-10-08 phase 3: 31/50 labelled (d1 12, d2.task_type 19, …)`. Then move on.
3. If it IS met, execute the phase's "Agent prompt" exactly, read-only. Write the
   numbers into that phase doc's `## Completion Report`, and tick only the criteria
   the numbers actually satisfy.

Hard limits:
- Never start phase runs. Never label decisions. Never edit the daemon plist.
- Never change code, push, merge or tag. A proposed code or config change goes into
  the Completion Report as a proposal for the operator.
- If every criterion in all four phases is ticked, run
  `bash /Volumes/Work/swarmery/plugins/core/bin/agent-work.sh complete 2026-09-24-learning-loop-evaluation`
  (the environment already carries `AGENT_WORKSPACE_ROOT` and `AGENT_PROJECT`), and
  add the line `ROUTINE CAN BE DISABLED` to the Progress log first.

End with one line: `LLE: <phases ticked this run> ticked; <phases waiting> waiting`.
