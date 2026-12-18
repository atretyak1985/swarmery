# Spec — fleet hardening from the 2026-08-11 → 2026-08-24 retrospective

## Problem statement

The retrospective window produced seven improvement directions for the agent
fleet. Research into the repository before planning found that **most of the
detection is already built, and almost none of it binds anything**:

| Retro item | What already exists | What is missing |
|---|---|---|
| 1 — Bash command shape | `plugins/core/hooks/bash-shape-guard.sh` (commit `24faf05`), registered `PreToolUse`/`Bash` in `plugins/core/hooks/hooks.json` | It runs with `BLOCK_EXIT=0` — pure warn mode until `ENFORCE_FROM="2026-08-31"`. Warn hits go to stderr and **nowhere countable**, so the flip is scheduled by a date in a comment rather than decided by data. No rule covers the largest error group (worktree-isolation ×47) or path shape. |
| 2 — Self-contained delegation brief | `dispatch.contractTemplate` inlines the stage body; `worktree.LendPlanDoc` lends the phase doc *into* the worktree (commit `22d9e18`); `contractData.TaskDoc` is deliberately worktree-relative | Unverified whether the deny-directory group (×19) is actually closed, and cards **without** a plan doc still get no report destination. |
| 3 — Read before write | `plugins/core/hooks/read-before-write.sh` (commit `190f4ce`) — a recovery hook that hands the file back on stderr and lets the retry through; matcher `Edit\|Write` already covers every editing role | The protocol step does not exist in the agent templates themselves, so the behaviour is invisible to an agent reading its own role doc, and nothing fails if the hook is removed. |
| 4 — Session boundary | `advisor.r9FatSessions` detects fat sessions against `R9ContextTokens` / `R9CostUSD` and its own detail text already recommends "move recurring monitoring to a routine" | Detection only. Nothing enforces a session budget, and the recurring monitoring it names still runs inside long sessions. |
| 5 — Verification layer | `verify.ParseVerdict` handles `PASS`/`FAIL`/`INCONCLUSIVE` with an explicit bias-to-reject; `verify.Service.stampInconclusive` is the fail-safe for every infra failure | An `INCONCLUSIVE` verdict does not stop a phase from being treated as finished, and the reason `verification-agent` (p95 47s) and `test-writer` (p95 1s at $0.00) exit in seconds is unknown. |
| 6 — Architecture maps | `advisor.r7StaleArchitectureMap` computes map age against HEAD and already tells the operator to re-run `/architecture-map` | Detection only. Freshness gates nothing, and the two stale projects (15 and 28 days) are still stale. |
| 7 — Completion Report | `wsingest.parseCompletionReport` parses the section; `dispatch.contractTemplate` and `phaserun` both instruct the agent to fill it | Nothing refuses to close a phase whose report is empty, so churn was measurable for only two tasks in the whole window. |

The through-line: **the fleet can already see these problems and cannot act on
any of them.** This plan makes the existing detection bind, and only then widens
what is detected.

A second, load-bearing consequence: because items 1, 2 and 3 shipped inside the
measurement window, every count quoted in the retro (multi-op ×20 and ×19, 77
classifier refusals, the deny-directory ×19) describes the fleet *before* those
hooks existed. Those numbers cannot be used as a baseline for judging this
plan's effect, and re-deriving a baseline is itself work this plan must do.

## User stories

- **As the operator**, I want the shape guard's flip into blocking mode to be a
  decision I make from counted per-rule hits, not a date someone typed into a
  comment, so a false-positive-heavy rule cannot silently start blocking real
  work on 2026-08-31.
- **As the operator**, I want a phase that could not be verified to stay open,
  so a verifier that dies in one second cannot mark work as done.
- **As the operator**, I want each finished phase to leave a Completion Report
  and a lesson behind, so the next retrospective window has more than two tasks
  to reason about and can actually judge whether this plan worked.
- **As an executing agent**, I want the largest error groups (worktree isolation,
  denied directories) refused *before* I spend a turn on them, with the correct
  single-command replacement in the refusal.
- **As an executing agent**, I want my role doc to state the read-before-write
  protocol, so the behaviour is legible to me and not only enforced by a hook I
  cannot see.
- **As the operator**, I want recurring monitoring to run on a schedule with a
  small fresh context instead of accumulating inside a session that reaches
  874k tokens and $661.

## Acceptance criteria

- [x] **SC-1** — Every `bash-shape-guard.sh` warn decision is recorded to a durable per-rule counter (rule id, timestamp, session, verdict), so hits per rule over a window can be counted without reading transcripts.
- [x] **SC-2** — The decision to set `BLOCK_EXIT=2` is recorded in the repo alongside the counted per-rule hit totals and false-positive review for each of `heredoc`, `multi-mutation`, `sleep-before-read`; a rule with an unreviewed false positive stays in warn mode independently of the others.
- [x] **SC-3** — The guard refuses, with a single-command replacement in the refusal text, both the worktree-isolation shape (a path escaping the agent's worktree root) and a relative-path `git` invocation that a `git -C` form would make unambiguous.
- [x] **SC-4** — Every editing role doc (`implementation-agent`, `tech-lead`, `design-implementer`) states the read-before-write protocol step as a numbered protocol item, and a test fails if an editing role doc omits it.
- [x] **SC-5** — A dispatched card **without** a plan doc is told an in-worktree destination for its report, and the deny-directory error group is re-measured against the current code with the result written down.
- [x] **SC-6** — A phase whose verification returned no structured verdict, or returned `INCONCLUSIVE`, is not recorded as complete; the operator sees it as unverified rather than done.
- [x] **SC-7** — The cause of `verification-agent` and `test-writer` runs finishing in seconds (p95 47s and 1s at $0.00) is identified in writing with the failing step named, and the failure is made visible at the point it happens.
- [x] **SC-8** — A session crossing a configured context threshold produces an explicit close-and-handoff instruction to the orchestrator rather than continuing to grow.
- [x] **SC-9** — At least one recurring monitoring activity that previously ran inside a long session runs as a `routines` entry with its own fresh context.
- [x] **SC-10** — Architecture-map freshness is a precondition for a research-style run: a stale map either blocks the run or triggers its refresh first, and the two projects flagged at 15 and 28 days have current maps.
- [x] **SC-11** — Closing a phase with an empty `## Completion Report` is refused **for a phase the daemon ran** (the contract demanding a report is the dispatcher's; a hand-executed phase was never handed it), and the count of tasks carrying a filled report is queryable for a window (`advisor.Closure`, `GET /api/retro/tasks` → `closure`).
- [x] **SC-12** — *(amended)* A recorded lesson is surfaced beside the finished work and is measurable, and re-dispatch rate becomes computable across more than two tasks. The original wording made a lesson a **condition of closing a phase**; that half was reversed after it marked 79 of 80 live plans unfinished, and because a retrospective is written after the work it can never be satisfied in sequence. Delivered: an advisory `no-lesson` blocker, the `advisor.Closure` metric, and re-dispatch computed across 22 tasks (live) instead of two.
