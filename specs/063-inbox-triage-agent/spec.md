# Spec — Inbox triage agent (2026-10-06)

## Problem

The Inbox holds every decision the system will not take without the operator.
Decisions arrive faster than anyone answers them, so the queue only grows and
the signals behind it stop meaning anything.

Measured 2026-10-06 against the live daemon (`:7777`) and `~/.swarmery/swarmery.db`, read-only:

- **The classifier queue cannot be drained by hand.** Fleet-wide it holds 2,970
  questions over 1,071 sessions and gains 30–40 sessions a day. The project view
  the operator looks at shows 12 of them.
- **80% of that queue is the system judging itself.** 856 of the 1,071 sessions
  belong to the System project: trajectory-judge reviews, handoff writers,
  lesson extractors. Nobody will ever label them.
- **A label has no author.** `decisions.ground_truth` carries no source, and
  `swarmery decide eval` (`internal/decide/eval.go`) treats every labelled row
  as truth. Of 3,359 labels, 1,635 (49%) differ from the local model's answer,
  so who wrote a label decides what the accuracy number says.
- **Advisor findings wait without an owner.** 14 recommendations are open
  fleet-wide, the oldest since 2026-07-25. Some are informational (R9 "fat
  session": the session is over, nothing can be fixed in it); some are fixable
  by an agent (R3 recurring error, R7 stale architecture map, R10 memory index
  over budget) and nobody starts the fix.
- **Health shows signals nobody can act on.** The Friction tab lists 10
  recurring error groups with no state and no action. The Agents tab shows
  agents failing in most runs (`tech-lead` 7 of 7 runs with errors,
  `general-purpose` 73%) with no decision attached. A signal becomes an Inbox
  decision only when one of the advisor rules happens to fire.
- **Two items genuinely need the operator and are buried.** Accounts `workco`
  (since 2026-10-03) and `default` (since 2026-10-05) are paused on a sign-in
  failure. No agent can sign in.

## User stories

- As the operator, when decisions have waited more than a day I am offered one
  click that hands the backlog to an agent, and I am told what is left for me.
- As the operator, I see what the agent closed on its own, why, and I can undo
  any of it.
- As the operator, for decisions the agent may not take I get its verdict and
  reasoning on the item, and I confirm one or all of them.
- As the operator, classifier labels keep arriving at night without me, and I
  can still tell a label I gave from a label the agent gave.
- As the operator, a recurring error on Health is either marked as noise or
  turned into a decision in the Inbox, never left as a number to read.

## Decisions locked by the operator (2026-10-06)

- **D1 — Mixed autonomy.** The agent closes only what is reversible and
  harmless; for the rest it leaves a verdict the operator confirms; approvals,
  agent-change proposals and alerts are never touched.
- **D2 — The agent labels the whole classifier queue**, every label is recorded
  with source `agent`, and up to 5 sessions per run stay in the Inbox as an
  audit sample.
- **D3 — Trigger is a proposal plus a nightly schedule.** A banner offers a full
  run when non-urgent items are older than 24 h; a nightly routine does
  classifier labels only.
- **D4 — Health signals feed the same agent** (friction groups, failing agents);
  there is no second agent and no second place to decide.

## What the agent may do, by kind

| Kind | Agent action | Operator's part |
|---|---|---|
| classifier | Labels on its own, source `agent` | Answers the audit sample (≤ 5 per run) |
| advisor, informational (R9) | Dismisses with a reason | Undo if wrong |
| advisor, fixable by a task (R3, R7, R10) | Verdict + a written fix prompt | One click creates the board card |
| advisor, about an agent or skill (R2, R4, R8, R11) | Verdict "draft a change" or "dismiss" + reasoning | One click starts the existing improve flow |
| advisor, any other rule | Verdict track / dismiss + reasoning | Confirms |
| lesson candidate | Verdict accept / not useful + reasoning | Confirms |
| lesson retirement | Verdict stop / keep + reasoning | Confirms |
| friction error group | Noise → muted with a reason; fixable → files a recommendation with a verdict | Undo a mute; confirm the fix |
| failing agent | Files a recommendation with the verdict "draft a change" | Confirms; the existing improve flow drafts a proposal |
| approval, agent-change proposal, alert | Nothing | Everything |

## Boundaries

- The agent proposes; the daemon applies. The policy above is enforced in Go
  code, not in a prompt: no code path lets a triage run resolve an approval,
  approve a proposal or resume an account.
- Existing `ground_truth` values are never modified, copied or deleted.
- No fix is started, no board card created and no pull request opened without
  an operator click.
- An agent-change proposal stays behind the operator's approval exactly as
  today, including one that a triage verdict led to.
- System-project sessions are hidden from the labelling queue, not deleted, and
  their `decisions` rows are not rewritten.
- A triage run reads session content already stored by the daemon and sends it
  to Claude through the same headless path every daemon runner uses; it adds no
  new network destination.
- Out of scope: the live-session "Needs you" queue
  (`../../needs-you-queue/plan/`), which covers sessions blocked right now.
  This spec covers the slow backlog of decisions. Migration numbers 0094–0097
  are taken by open work there and on `perf/overview-series`.
- `plugins/**` is untouched; `scripts/scan-flavor.sh` stays clean.

## Acceptance criteria

### Less to triage, honest labels

- [x] **SC-1** — A session of the System project never appears in the labelling queue or in any Inbox view; its `decisions` rows are unchanged, and a caller that asks for them explicitly still gets them.
- [x] **SC-2** — Every ground-truth label has a source: `operator`, `agent`, or `observed` (a label the daemon records itself from what a run did — `d1.run_end`). Labels existing before the migration read `observed` for `d1.run_end` and `operator` for every other question, and no existing `ground_truth` value or timestamp changes.
- [x] **SC-3** — `swarmery decide eval` reports agreement per question separately for operator-labelled and agent-labelled rows, and every existing threshold or promotion decision never reads an agent-labelled row.

### The run

- [x] **SC-4** — A triage run can be started for a scope (one project, or the whole fleet), and its record shows when it ran, who started it (operator or schedule), how many items it closed, suggested, skipped and failed, what it cost, and a link to its session.
- [x] **SC-5** — Only one triage run is active at a time; starting a second is refused with HTTP 409, and a run interrupted by a daemon restart is recorded as failed, never left running.
- [x] **SC-6** — A verdict on an approval, an agent-change proposal or an alert is rejected by the daemon and recorded as rejected on the run; the approvals, proposals and account-breaker tables are not written.
- [x] **SC-7** — When the agent's answer cannot be parsed or the call times out, that batch writes nothing, the run records the failure, and the items stay in the Inbox as they were.

### What the agent closes on its own

- [x] **SC-8** — A classifier question the agent answers gets its label written with source `agent` and leaves the queue; an answer outside the question's closed option set is rejected and the question stays.
- [x] **SC-9** — Up to 5 sessions per run stay in the Inbox as an audit sample showing the agent's label; the operator's answer on one is stored as the `operator` label, the agent's answer is kept beside it, and the share of sample answers where both agree is reported.
- [x] **SC-10** — An open recommendation from an informational rule (R9 at launch; the list is closed and lives in code) is dismissed by the run with a reason the operator can read; a recommendation from any other rule is never dismissed by a run.
- [x] **SC-11** — Everything a run applied on its own is listed in the Inbox as "handled by the agent" with its reason, and undo restores the prior state: the label is cleared and the question returns to the queue, the recommendation is open again, the friction group is unmuted.

### What the agent leaves for the operator

- [x] **SC-12** — For a lesson candidate, a lesson retirement and a fixable recommendation, the run stores a verdict and its reasoning, the item stays in the Inbox, and its detail shows both above the buttons.
- [x] **SC-13** — The operator accepts one suggestion with the existing primary key, or all open suggestions with one action; each is applied through the same code path the manual button uses, and a single failure does not stop the rest.
- [x] **SC-14** — Accepting the suggestion on a recommendation fixable by a task creates exactly one board card in the target project carrying the agent's fix prompt and marks the recommendation accepted; no card exists before the click. Accepting "draft a change" marks the recommendation accepted and starts the existing improve flow.
- [x] **SC-15** — A suggestion whose item was resolved or changed after the verdict was written is dropped and never applied.

### When it runs

- [x] **SC-16** — The Inbox shows a banner when at least one item the agent may handle has waited more than 24 h and no run is active; it states how many items the agent can handle and how many need the operator, and one click starts a run over exactly the items that view shows.
- [x] **SC-17** — While a run is active the banner shows its progress; when it ends the banner shows what it closed and what it left as suggestions.
- [x] **SC-18** — A routine shipped with the daemon labels classifier questions every night across the fleet, never more than a configured number of sessions per run, and touches no other kind; disabling it on the Routines page or setting `SWARMERY_ROUTINES=0` stops it.

### Health

- [x] **SC-19** — Every friction error group has a triage state: untriaged, muted as noise (with a reason), tracked by a recommendation, or fix proposed. The Friction tab counts untriaged error groups only (removable tool denials are counted as today).
- [x] **SC-20** — A group the run mutes as noise stays muted for 30 days and then returns as untriaged if it still occurs; the operator can unmute it at any time.
- [x] **SC-21** — For a fixable friction group with no open recommendation, the run files exactly one recommendation carrying its verdict, which appears in the Inbox; running again files no duplicate.
- [x] **SC-22** — For an agent the registry marks improvable, whose behaviour-fixable error rate in the window is above a configured threshold and which has no open recommendation or proposal, the run files exactly one recommendation with the verdict "draft a change"; accepting it starts the existing improve flow, and the resulting proposal waits for the operator's approval like any other.

### Wording and gate

- [x] **SC-23** — The Inbox header no longer claims the system does nothing without the operator: it says what an agent may handle and what always waits for the operator, and the glossary drift test passes.
- [x] **SC-24** — `make test` (Go coverage ≥ 70%) and `npm run build && npm test` in `web/` are green on the final branch.
- [x] **SC-25** — After the first operator-started fleet-wide run on this machine, every classifier item left in the Inbox carries a verdict recorded by that run (audit sample, skipped, or failed), and the run's record matches the counts in the database.
