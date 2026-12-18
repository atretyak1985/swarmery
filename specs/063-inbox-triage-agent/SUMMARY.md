# Inbox triage agent — summary

**Task:** 2026-10-06-inbox-triage-agent · **Closed:** 2026-10-07 (local) · **Operator decisions:** D1 mixed autonomy, D2 label the whole queue + ≤ 5 sample sessions, D3 banner after 24 h + nightly routine for classifier labels, D4 Health signals feed the same agent.

## Objective

Decisions piled up in the Inbox ("18 waiting · oldest 2 d") and on Health (14 agents, 10 friction groups, 3 advisor items) with nobody looking. An agent now closes what is reversible or harmless on its own, leaves a suggestion with its reasoning on everything else, and never touches approvals, agent-change proposals or alerts. Everything it does is listed with a reason and can be undone.

## What shipped, per phase

| Phase | PR → main | What |
|---|---|---|
| 1 Label source | #472 → 57b17701 | `decisions.ground_truth_source` (`operator` / `agent` / `observed`); System sessions out of the label queue; `decide eval` reports agent labels separately and never trains on them. Migration 0098. |
| 2 Triage engine | #477 → 6a607117 | `internal/triage`: recorded single-flight runs, a judge behind an interface, a policy table in Go deciding auto / suggest / skip / reject, every decision a `triage_verdicts` row, deny list for approvals / proposals / alerts, undo. `/api/triage/*`. Migration 0100. |
| 3 Classifier source | #481 → f2729d81 | Labels the classifier queue as the agent (source `agent`), rejects answers off the option list, holds ≤ 5 sessions per run as an audit sample, `GET /api/triage/audit`. |
| 4 Decision sources | #482 → 9378c828 | Advisor (R9 dismissed by rule; fix-card / improve / track / dismiss suggested by rule class), lesson and retirement sources (suggest-only). `POST /api/triage/verdicts/{id}/accept` and `/accept-all`: claim-first, same code path as the manual buttons, retryable on failure. |
| 5 Web Inbox | #490 → 23533a32 | Status strip (offer after 24 h, progress, result, suggestions with one accept control, error), suggestion + reasoning in the item detail, `e` carries the suggestion out, audit line, **handled by agent** tab with undo, new header sentence. |
| 6 CLI + routine | #491 → f5eae9e8 | `swarmery triage run` / `swarmery triage check [--strict-leftovers]` (read-only audit sharing the engine's blocking rule), routine `inbox-triage-nightly` (03:30, classifier only, cap 60), README section. |
| 7 Health sources | #492 → ab2db2f6 | Friction groups get a triage state; a run mutes noise for 30 days (undoable, `DELETE /api/retro/friction/mute`) or files one T1 recommendation with a fix-card suggestion; a failing improvable agent gets one T2 recommendation with an improve suggestion, by rule. Migration 0101. |
| 8 Web Health | #494 → d4f5ba24 | State chips on the Friction tab, untriaged first, `not noise`, Inbox links, the tab counts untriaged groups only, the overview never offers a dealt-with group. |
| 9 Quality gate | no code | This document, the live run below. |

## Verification on merged `main` d4f5ba24

`make test` exit 0 (96 packages, no FAIL) · gated coverage 84.2 % (floor 70 %) · web: build ok, lint clean, 60 files / 761 tests · scan-flavor clean · docsfs ok · `store -run Migrate` ok · seed file ok · no "will not do without you" left · every PR green on `swarmery-ci`. SC-1 … SC-25 ticked in `spec.md`; the proving test per SC is in `reports/phase-9-dry-run.md`.

## First live run (2026-10-06, build 0.2.1-176-gd4f5ba24, migration 101)

- **Pilot** (run 1, `--cap 20`): `ok · applied 43 · suggested 15 · skipped 0 · failed 0 · $1.15`, 2 min 12 s, $0.058 per session; the operator checked five labelled sessions and accepted them.
- **Full run** (run 2, `--cap 1000`, all kinds): `ok · applied 628 · suggested 46 · skipped 38 · failed 2 · $14.89`, 31 min, 293 items. Classifier: 585 labels on 196 sessions, 15 sample verdicts on 5 sessions, 1 skipped. Friction: 16 groups muted as noise, 17 T1 recommendations filed with fix-card suggestions, 35 skipped as too generic, 2 failed (one malformed judge payload, one answer without a value). Agents: 4 T2 recommendations (verification-agent 5/6 runs, tech-lead 7/7, ui-developer 8/9, design-implementer 7/9) with improve suggestions. Advisor: 6 informational "fat session" items dismissed by rule, 31 suggestions left (20 fix-card, 6 dismiss, 4 improve, 1 track).
- **Audit:** `swarmery triage check --strict-leftovers` → exit 0; all five counters equal their rows; queued sessions: 6 covered by this run, 5 held by the pilot (its sample), 0 arrived later, **0 unexplained**. The classifier queue went from 659 decisions / 221 sessions to 31 / 11 — the two audit samples and one skipped session.
- **Nightly routine** `inbox-triage-nightly` seeded and enabled (R-u3uz3o, first run 2026-10-07 03:30 local).

## Follow-ups (none blocks the plan)

1. A run with no cap visits `triage.DefaultCap` = 50 items, so the Inbox banner's "run triage" handles at most 50 of the N it offers; the first full run needed `--cap 1000` from the CLI. Decide: raise the default, let the banner pass a cap, or say "50 at a time" in the banner.
2. The judge labels each session alone: three sessions with the same "dispatched to the wrong worktree" story got three different task types (ops / other / planning). Cross-session consistency is a judge-prompt question for the next eval.
3. The engine counts an item with no parts as `skipped` without a verdict row; `triage check` would report it. No source produces such an item today.
4. `--strict-leftovers` lists a session ingested after the run started as unexplained (no ingest time on `sessions`); workaround in the phase 9 doc.
5. Minor, recorded in the phase reports: the friction source's cached groups can be swapped by a concurrent scoped run (evidence only); the agent source inherits the Retro page's bounded `git fetch`; several small web states have no direct test (404 branch of unmute, local-day hint, dimmed row only); the Inbox hook's rare races after a start.
6. Whether launchd's PATH for the daemon resolves `swarmery` for the routine's command step shows at the first nightly run.

## Cost of the plan

Nine phases, eight PRs, about 18 executor dispatches and 22 independent reviews; the live runs cost $16.04 in model calls.
