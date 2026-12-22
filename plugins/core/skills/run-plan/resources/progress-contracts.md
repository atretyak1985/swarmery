# run-plan — durable progress, the two hard gates, invariants, failure modes

## Durable progress

Append one line per event to `<task-dir>/logs/run-ledger.md`:

```
phase 1: dispatched wt=<path> base=<sha7>
phase 1: review clean (spec ✅ quality ✅) head=<sha7>
phase 2: [MANUAL] browser leg DEFERRED — env down
```

On invocation, **read the ledger first**: phases marked reviewed-clean are DONE —
never re-dispatch them. Re-dispatching completed work is the most expensive known
failure after context compaction. Trust the ledger and `git log` over recollection.

## Progress contract (hard gate)

A phase is NOT complete until every satisfied acceptance criterion in its phase
doc is flipped `- [ ]` → `- [x]` (Edit tool, plan doc in the workspace task dir).
Tick immediately after verifying each criterion — never in a batch at the end.
When you accept delegated work from a subagent, YOU tick the boxes as part of
acceptance. The platform derives all plan progress from these checkboxes;
untracked completion is invisible completion. Criteria that were NOT satisfied
stay unticked — never tick to "close out" a phase.

## Summary contract (hard gate)

Ticks say WHICH criteria are met; they never say what was built. The prose account
goes into the phase doc's own `## Completion Report` section — fill the planner's
stub, or append the section at the end of the doc when the plan has no stub.
Contents: what shipped, files and commits (SHAs), verification output, deviations
from the plan's design, anything DEFERRED, and three mandatory fields, in order —
**Blocked calls** (refused or failed tool calls and how you got around them),
**Delegation cost** (every subagent dispatched, with wall-clock and, where the
platform reports it, dollar cost), and **What would have made this cheaper**
(exactly one sentence). Each is written out even when empty — "none", or
"Nothing, it was already minimal"; omitting a field is not the same as having
nothing to report. Their exact wording is in
`workspace-plans/resources/plan-format.md`. Keep it under ~50 lines.

That section is the ONLY per-phase summary the platform surfaces: it parses
`## Completion Report` out of the doc and renders it as the phase's Summary tab. A
report living in `<task-dir>/reports/phase-<N>-report.md`, in the run ledger, or in
a subagent's final message is invisible there — the operator sees "no summary of
the work written" over a phase that shipped. Write both: the `reports/` file is the
long form and the working record, the doc section is the summary. When you accept a
subagent's work, YOU write the doc section as part of acceptance, the same way you
own the ticks. A phase without a Completion Report is not done.

## Forecast contract

After the executor has read the code a phase touches and **before its first
edit**, it adds a `kind: posterior` yaml block to that phase doc's `## Forecast`
section, mirroring the `kind: prior` block the planner left there.

It is a prediction, not a limit: do whatever the phase actually needs.

When the work turns out different, the Completion Report carries a short
"Where reality diverged" paragraph saying how and why.

The forecast is data the platform scores later, never a gate — nothing refuses a
run, a dispatch or a tick for diverging from one, or for having none. A
posterior written after the run's first file change is recorded as post hoc and
dropped from calibration, which is the only consequence of writing it late. The
block's format is in `workspace-plans/resources/plan-format.md`.

## Invariants (all routes)

- ASK gates are the controller's: commits, pushes, MRs, migrations, and deploys
  are surfaced to the user with the plan's own rollback notes. The exception is
  an executor's commits on its own run branch, when the phase doc or the run's
  prompt asks for them (SKILL.md rule 4).
- The plan is authority for WHAT; this skill is authority for HOW-to-run. An
  executor deviating from the plan's design must say so in its report; a plan step
  that turns out wrong goes back to the user (or the planner), never silently
  "fixed".
- Every dispatch carries the 4-field brief — objective, output format plus length
  budget, tools/skills guidance, boundaries — per the delegation contract.
- After the last phase: a final whole-branch review (fresh reviewer, full branch
  diff), then `SUMMARY.md` at the task root (via the `session-closeout` skill or
  inline), then worktree cleanup. Only then report done.

## Landing a stack

A stack is a chain of pull requests where each one is based on the branch of the
one before it. GitHub keeps a stacked PR's base until that base merges and the
retarget lands, so merging the chain in parallel — or top-down — merges a PR into
its feature base and the work never reaches the default branch.

- Merge bottom-up, one at a time. The next merge starts only after GitHub reports
  the previous PR merged (`gh api repos/<owner/name>/pulls/<n> --jq .merged`
  prints `true`).
- Never merge a PR whose base is not the default branch. Check it
  (`gh api repos/<owner/name>/pulls/<n> --jq .base.ref`) and retarget it
  (`gh pr edit <n> --base <default>`) first — or retarget every stacked PR before
  the first merge.
- Generate the sequence; do not hand-write it:

  ```
  ${CLAUDE_PLUGIN_ROOT}/bin/land-stack.sh --repo <owner/name> [--base main] [--retarget] [--merge-flags "<flags>"] <pr> <pr> …
  ```

  PRs go bottom-up. The script only prints: per PR a base check, the merge line
  and a wait-until-merged line; with `--retarget`, a `gh pr edit` for every
  stacked PR before the first merge. `--repo -` asks `gh repo view` for the
  repository; nothing else touches the network.
- Hand the printed sequence to the operator. Merges stay ASK-gated (rule 4 in
  `SKILL.md`); the controller never runs them on its own.

## Failure modes

| Failure | Detection | Recovery |
|---|---|---|
| Implementer BLOCKED / NEEDS_CONTEXT | status in report | Missing context → supply it and re-dispatch; task too large → split; plan wrong → escalate to the user |
| Review loop stuck (>2 fix rounds) | ledger shows a 3rd re-review | Stop; present the disagreement to the user |
| Derived manifest mis-reads the DAG | README table absent or odd | Treat the plan as fully sequential (safe default); note it in the ledger |
| Merge conflict on route P integration | `git merge` fails | Dedicated fix dispatch in the integration worktree; re-run phase verification |
| Context compacted mid-run | ledger has entries you do not remember | Resume from ledger + `git log`; never restart at phase 1 |
| Plan cites files that no longer exist | executor reports drift | Halt the phase; send the plan back for revision (planner or user) |
| Stacked PR merged into its feature base | the PR shows merged but its commits are not on the default branch; its `.base.ref` was a feature branch | Do not force-push. Carry the feature base (now holding the stranded commits) to the default branch through the next open PR of the stack, or a fresh PR from that base; verify per file that nothing was lost; then land the rest with `land-stack.sh` |
| Phase shipped but its Summary tab is empty | dashboard shows "no summary of the work written" | The doc has no `## Completion Report`; write it now from `reports/phase-<N>-report.md` plus the phase's commits — do not leave it for the end of the run |
