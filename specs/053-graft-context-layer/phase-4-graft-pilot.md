# Phase 4 — Graft pilot on one project, two weeks, go/no-go

**Covers:** SC-6, SC-9

## Context

The three mechanics worth adopting from Graft — a tree-sitter structural graph
refreshed before every query, per-prompt injection with a relevance gate, and a
post-edit blast radius — only pay off if agents actually stop grepping. Serena proves
availability is not adoption (0 calls in 14 days). So before wrapping Graft in a pack,
run it as-is on one project and let phase 1's metric decide.

## Design

- **Project:** the most active non-swarmery project of the last 14 days by session
  count (query `sessions` grouped by project). swarmery itself is excluded so that
  work on this plan does not contaminate the measurement.
- **Install:** `npm install -g @nanonets/graft` then `graft init` in the project root,
  selecting only Claude Code wiring. Graft writes `.claude/skills/graft/SKILL.md`,
  `.claude/helpers/graft-{hooks,statusline}.cjs`, hook entries in
  `.claude/settings.json`, and adds `/graft/` to `.gitignore` plus a root `.ignore`
  re-admitting the cards to ripgrep. Commit the `.claude/` wiring and the ignore files
  in the pilot project on a branch; do **not** run `graft build --deep` (no LLM pass —
  graphify already covers that layer, and the pilot tests the structural layer alone).
- **Statusline conflict:** the project's statusline is swarmery's; do not let
  `graft init` replace it. Decline the statusline in the picker (or restore
  `statusLine` in settings after init) and note it.
- **Window:** 14 days of normal work. No prompting agents to use graft beyond what
  `SKILL.md` and Graft's own hooks do — the pilot measures the product, not operator
  nagging.
- **Read-out:** `GET /api/analytics/exploration?project=<slug>` for the 14 days before
  `graft init` and the 14 days after. Record: share, total tool calls, sessions, edits,
  graft-tool calls (bash commands starting with `graft` — phase 1's `top` list shows
  them), and p95 `UserPromptSubmit` hook latency from `~/.swarmery/hook.log` if
  present, else from a sample of five prompts timed by hand.
- **Decision rule:** go if the exploration share drops by ≥ 10 percentage points with
  session count within ±30% of the prior window, and no hook timeout is observed.
  Otherwise no-go, and phases 4–5 close per SC-9.

## Steps

- [x] **4.1** Pick the pilot project by the session query; record slug, sessions and the baseline share here.
- [x] **4.2** Install Graft, run `graft init` (Claude Code only, statusline declined), commit wiring on a branch in the pilot project, verify `graft ask "<question>" --source` answers in under a second.
- [x] **4.3** Confirm swarmery's statusline and hooks still run in a fresh session of the pilot project (session-start digest present, statusline intact).
- [x] **4.4** After 14 days: pull both windows from phase 1's endpoint; fill the table in the Completion Report.
- [x] **4.5** Write the go/no-go decision with the rule applied; update `plan/README.md` and the spec checkboxes accordingly. On a no-go, close phases 4–5 as "not pursued" with the measured numbers in their Completion Reports (SC-9).

## Agent prompt

> Run phase 4 of the plan at
> `~/swarmery-workspace/swarmery/workspace/working/2026/09/08/graft-context-layer/plan/phase-4-graft-pilot.md`.
> Choose the most active non-swarmery project of the last 14 days from the daemon DB,
> install Graft (`npm i -g @nanonets/graft`, `graft init` with Claude Code wiring only,
> statusline declined, no `--deep`), commit its `.claude/` wiring and ignore files on a
> branch in that project, and verify swarmery's own statusline and session-start hooks
> still work there. Record the baseline exploration share from
> `GET /api/analytics/exploration`. Do not touch the pilot for 14 days; then read both
> windows, fill the Completion Report table, apply the decision rule, and update the
> plan README.

## Acceptance criteria

- Pilot project chosen by data, recorded with its baseline.
- Graft wired without displacing swarmery's statusline or hooks.
- Both 14-day windows measured with the same endpoint and recorded.
- Go/no-go written with the rule applied.

## Completion Report

**Status:** **PILOT RUNNING — 3 of 5 steps done (4.1–4.3); read-out due 2026-09-22.** Step 4.1 was automatable and is
complete; steps 4.2–4.5 cannot run in this session and are NOT closed as "not pursued".
This is a deferral, **not** an SC-9 no-go — no pilot has run, so no decision exists.

### 4.1 — Pilot project chosen by data ✅

Sessions per project over the 14 days ending 2026-09-08, with each candidate's baseline
exploration share computed by phase 1's shipped `Share()` (read-only, on a COPY of the
live DB):

| slug | name | sessions | tool calls | explore | **share** |
|---|---|---|---|---|---|
| `-Users-dev-.swarmery` | System | 218 | 39 | 7 | 17.9% |
| `-Volumes-Work-project-e` | **project-e** | **79** | **13 176** | **5 292** | **40.2%** |
| `-Volumes-Work-swarmery` | swarmery | 35 | 4 857 | 1 925 | 39.6% |
| `-Volumes-Work-WorkCo` | WorkCo | 10 | 375 | 150 | 40.0% |
| `-Volumes-Work-ProjectA` | ProjectA | 9 | 2 449 | 973 | 39.7% |

**Pilot project: `project-e`** (`-Volumes-Work-project-e`).
**Baseline: 40.2% exploration share, 79 sessions, 13 176 tool calls, 5 292 explore.**

Selection rationale: swarmery is excluded by the phase's own design (work on this plan
would contaminate the measurement). *System* leads on raw session count but is the
daemon's own bookkeeping project — 218 sessions carrying just 39 tool calls, i.e. not
development work, so it cannot show an exploration effect. project-e is the most
active real project on both session count and tool calls, by a wide margin.

Note: swarmery's numbers here (4 857 calls / 39.6%) differ slightly from phase 1's
recorded baseline (4 336 / 38.9%) because several hours of this run's own sessions
landed in the DB between the two measurements. Phase 1's figure remains the pinned
baseline; this table is a same-instant comparison across projects.

### 4.2–4.5 — DEFERRED, with reasons

Not attempted. Each is blocked by a hard constraint of this headless run, not by a
technical unknown:

| step | blocker |
|---|---|
| 4.2 install + `graft init` + commit wiring | Requires `npm install -g @nanonets/graft` (a global machine mutation; this run forbids package-install commands) **and** committing inside a *different* project's checkout (`/Volumes/Work/project-e`). This run is confined to its own worktree and must not touch other checkouts. |
| 4.3 verify statusline/hooks in a fresh session | Requires launching an interactive Claude Code session in the pilot project and observing the statusline — no operator, no interactive session. |
| 4.4 read both 14-day windows | The "during" window does not exist yet. The pilot has not started; the earliest read-out is **2026-09-22**, 14 days after `graft init`. Wall-clock, not effort. |
| 4.5 go/no-go decision | Strictly downstream of 4.4. Writing a decision now would be fabricating the number the whole phase exists to measure. |

**Explicitly NOT done:** phases 4–5 are *not* closed under SC-9. SC-9 is the no-go
branch, which requires a *measured* no-go. Nothing has been measured, so both phases
stay open.

### What the operator needs to do to resume

1. `npm install -g @nanonets/graft`.
2. In `/Volumes/Work/project-e`: `graft init`, Claude Code wiring only,
   **decline the statusline** (swarmery's must survive — restore `statusLine` in
   `.claude/settings.json` afterwards if the picker overwrote it). Do **not** run
   `graft build --deep`.
3. Commit the `.claude/` wiring + ignore files on a branch there; `graft/` stays
   gitignored.
4. Confirm a fresh session still shows swarmery's session-start digest and statusline.
5. Leave it alone for 14 days, then read
   `GET /api/analytics/exploration?project=-Volumes-Work-project-e` for both
   windows and apply the decision rule.

### ⚠️ The decision rule's threshold must be restated

The rule reads "go if the exploration share drops by ≥ 10 percentage points". The plan's
`spec.md` framed the problem as a **59%** share; phase 1's tested classifier measures the
real figure at **~40%** (38.9% for swarmery, 40.2% for project-e) — see phase 1's
Completion Report for why the premise was wrong rather than the measurement. Apply the
≥10-point drop against **40.2%**, i.e. **go requires ≤ 30.2%**. Against the stale 59%
premise the bar would have been ~49%, which the project already clears without Graft
installed — that comparison would have manufactured a false "go".

### Blocked calls

- `npm install -g @nanonets/graft` — **not attempted**; the run forbids package installs,
  and this one mutates global machine state outside any worktree.
- Writes/commits in `/Volumes/Work/project-e` — **not attempted**; out of worktree.
- Live DB read for 4.1 was done on a **copy** (`cp` then open `mode=ro`); the daemon's
  `swarmery.db` was never opened for writing. `swarmery backup` was deliberately avoided
  because it migrates the source DB in place.

### 4.2 / 4.3 — Pilot started 2026-09-08 (operator session)

| item | value |
|---|---|
| project | `project-e` (`/Volumes/Work/project-e`, slug `-Volumes-Work-project-e`) |
| baseline window | 2026-08-25 → 2026-09-08 · **40.2%** exploration share · 79 sessions · 13 176 tool calls (from 4.1) |
| pilot window | 2026-09-08 → 2026-09-22 · read both windows from `GET /api/analytics/exploration?project=-Volumes-Work-project-e` |
| decision threshold | share ≤ **30.2%** with sessions within ±30% of 79 (55–103) and no hook timeout |
| Graft | `@nanonets/graft` 0.16.0, `graft init --agents claude --no-statusline --no-global` (no `--deep`) |
| graph | 1 743 nodes · 4 016 edges, structural only; `graft ask … --source` answers in 0.17 s |
| wiring committed | branch `chore/graft-pilot` off `dev`, commit `2c2452c`: `.claude/settings.json` (hooks: SessionStart, UserPromptSubmit, PostToolUse ×2, Stop), `.claude/helpers/graft-{hooks,statusline}.cjs`, `.claude/skills/graft/SKILL.md`, `.mcp.json`, `/graft/` in `.gitignore`, `.ignore` re-admitting the cards to ripgrep. The settings rewrite also carried one pre-existing uncommitted permission line (`Bash(node dist/cli.js:*)`). |
| statusline | swarmery's `statusline.sh` left in place — Graft printed "Existing statusLine left untouched" and the script still renders |
| swarmery hooks | core `session-start.sh` banner renders for project-e; Graft's SessionStart hook adds its orientation block alongside it |
| prompt hook | a realistic prompt ("where is the lesson scheduling logic…") returned three `file:line` locators in 0.46 s wall time — inside the 8 s hook budget |

Nothing else changes in the pilot project for 14 days. On 2026-09-22 run 4.4 and 4.5.

### Interim check — 2026-09-20 (day 12 of 14). NOT the read-out, NOT a decision.

Steps 4.4 and 4.5 remain **unticked**. The pilot window closes 2026-09-22; reading it
today would be reading a short window. What follows is an interim observation taken
from the live daemon (`GET /api/analytics/exploration`, build `0.2.0-541-g00c372f`),
recorded now because one part of it is **actionable before the read-out**.

| window | sessions | tool calls | explore | share |
|---|---|---|---|---|
| baseline · 2026-08-25 → 09-08 | 82 | 14 778 | 5 859 | **39.6%** |
| pilot to date · 2026-09-09 → 09-20 | **12** | 3 076 | 1 188 | **38.6%** |

(The baseline row is the same query 4.1 ran, re-executed today: 82/14 778/39.6% now
against 79/13 176/40.2% then, because ingest has since caught up on that fortnight.
The pinned baseline for the decision remains **40.2%**, as 4.1 recorded it.)

#### The decision rule's session-count guard is already violated, and 2 days cannot fix it

The rule is: *go if the share drops by ≥ 10 points **with session count within ±30% of
the prior window** and no hook timeout.* Against 82 baseline sessions the admissible
band is **57–107**. The pilot window has **12** — an 85% drop. Closing that gap by
2026-09-22 would need ~45 more sessions in two days, against 12 in the preceding
twelve.

So the 2026-09-22 read-out, as the rule is written, produces neither a go nor a clean
no-go: the workload precondition fails, and the observed ~1-point share movement
(39.6% → 38.6%) is measured on a fifth of the baseline's traffic. **That is a
conclusion about the experiment, not about Graft.** The pilot project went quiet after
2026-09-08; the plan's own "pilot contamination" risk ("the pilot project's workload
may shift between the two windows") is exactly what happened.

#### What the operator should decide before 2026-09-22

This is a plan premise change and was **not** made unilaterally. Options, in the order
this run would rank them:

- **(a) Extend the pilot window** until the post-enablement window carries a session
  count inside the ±30% band, then apply the rule unchanged. Costs wall-clock, keeps
  the rule honest, keeps SC-6/SC-9 meaningful.
- **(b) Re-baseline against a comparable-traffic window** rather than the calendar
  fortnight — i.e. compare the first N sessions before enablement with the first N
  after, N = 12. Cheap, available on 09-22, but changes the rule the phase committed
  to; it would have to be written down as a rule change, not slipped in.
- **(c) Move the pilot to a project that is actually busy.** ProjectC ran 17 723
  tool calls in the last 14 days at a 50.9% share with `graft-pack` not yet enabled —
  a clean baseline and a real workload. This is the same recommendation phase 5's 5.7
  read-out arrives at independently, from the other direction.

Reading the window on 2026-09-22 and declaring a no-go under SC-9 on a 12-session
denominator would be the one option this run recommends against: it would close the
plan on a number the plan's own guard says is inadmissible.

#### Blocked calls (this interim check)

- Reading the 4.4 windows as the final read-out — **not attempted**; the window is not
  closed (day 12 of 14). Deliberate.
- Writing the 4.5 go/no-go — **not attempted**; strictly downstream of 4.4, and the
  guard problem above means the decision needs an operator, not a controller.
- Enabling graft on another project / re-designating the pilot — **not attempted**;
  out of worktree and an operator decision.
- Live DB was **not** opened; all numbers came from the daemon's HTTP API.

---

### Run 4 read-out — 2026-09-20, headless. The pilot measured a treatment that was never delivered.

Runs 2 and 3 framed the block as "the denominator is inadmissible, pick a new
measurement design". That framing was incomplete. This run measured the **dose** —
how often graft's context actually reached a prompt — and the answer invalidates the
pilot for a different and more fundamental reason.

#### Dose: 11 injections over ~1 800 post-enablement prompts (≈0.6%)

Counted directly in the pilot project's transcripts
(`~/.claude/projects/-Volumes-Work-project-e/*.jsonl`), matching the hook's own
output strings:

| session (start) | prompts | injected context | weak-match nudges |
|---|---|---|---|
| 2026-09-10 `6cee2b52` | 477 | **10** | 2 |
| 2026-09-10 `c06d377f` | 250 | **1** | 2 |
| 2026-09-10 `578b6934` | 290 | 0 | 0 |
| 2026-09-10 `bd447d69` | 354 | 0 | 0 |
| 2026-09-14 `e6cb2a85` | 16 | 0 | 2 |
| 2026-09-18 `4215a17f` | 70 | 0 | 2 |
| 2026-09-18 `5fa7578b` | 39 | 0 | 2 |
| 2026-09-18 `f17ab623` | 123 | 0 | 2 |

**Total: 11 injections, 12 nudges, across the entire 12-day window.** One session
carries 10 of the 11 injections, at 10/477 prompts = 2.1% of its own prompts. Every
session from 09-14 on shows the same signature: `nudge=2, inject=0` — the hook runs,
finds coverage too weak to inject, emits its two capped nudges, and is silent for the
rest of the session.

#### Two compounding causes, both mechanical

1. **The index was built once and never refreshed.**
   `/Volumes/Work/project-e/graft/.graph/wiring.json` is dated **2026-09-10
   09:22** and has not moved since — 10 days of drift on an actively-developed repo.
   The hook calls `graft ask … --no-refresh` (deliberately, to keep the interactive
   path fast, see phase 5 §3), so the index never self-heals. Coverage decays with
   every commit and nothing pulls it back up.
2. **The coverage gate turns weak coverage into session-long silence.**
   `graft-prompt-context.sh` injects only when `coverageStrong ≥ 0.1` or
   `coverage ≥ 0.5`; otherwise it emits a nudge, capped at 2 per session. Against a
   stale index almost every prompt fails the gate, so the pack's actual behaviour in
   steady state is "two nudges, then nothing".

#### What this does to the numbers

Four of the twelve "post" sessions in Run 2/3's comparison started **before** the pack
was installed (`installed_plugins.json` 2026-09-09T20:50:36Z; those sessions start
11:26, 16:04 and 20:15×2). Recomputing with the true install cut, using phase 1's own
classifier over a read-only DB snapshot:

| framing | before | after | delta |
|---|---|---|---|
| calendar windows (Run 2/3) | 39.6% (14 778 calls) | 38.6% (3 076 calls) | −1.0 pp |
| equal-N, N=12, cut at local 09-09 | 39.33% (5 426) | 39.22% (2 134) | −0.11 pp |
| equal-N, N=8, cut at true install ts | 38.57% (5 561) | 40.90% (1 802) | **+2.33 pp** |

Every framing lands at or slightly worse than baseline, and none of them is a finding
about graft: a treatment delivered to 0.6% of prompts cannot move a population metric,
so the null is the expected result of the dose, not evidence about the tool.

#### Consequence for the decision

**None of Run 2's three routes fixes this.** Extending the clock (a), re-baselining on
equal N (b), and moving to ProjectC (c) all re-run the same ~0% dose and produce
another uninterpretable null — (c) would merely produce it faster and on a larger
denominator. Re-designating the second project for 5.7 has the same defect.

A fourth route is the only one that can yield a real go/no-go:

**(d) Fix the dose, then re-measure.** Concretely, before any new pilot clock starts:
   - make the index refresh (a scheduled `graft build`, or drop `--no-refresh` behind
     a staleness check) so coverage is not measured against a 10-day-old graph;
   - instrument the hook's own fire/inject/nudge counts so dose is visible *during* a
     pilot instead of being reconstructed from transcripts afterwards — this run had
     to grep JSONL to learn the feature was not running;
   - re-tune `SWARMERY_GRAFT_STRONG_FLOOR` / `SWARMERY_GRAFT_HIGH_FLOOR` (or the
     2-nudge cap) against the re-freshed index until injection reaches a
     deliberately-chosen share of prompts.

This is a design change to a shipped pack and is **not** authorized by this plan, so
it is recorded, not executed. SC-6 and SC-9 stay open: there is still no measured
no-go, and on this evidence the 2026-09-22 read-out cannot produce one either.

#### Blocked calls (run 4)

- Ticking 4.4 / 4.5 — **not done**, deliberately. The window is measurable but the
  measurement is void; ticking would record a decision that the evidence does not support.
- Re-tuning the hook gate or scheduling a `graft build` — **not attempted**; a design
  change to a shipped pack, outside this plan's authority and outside the worktree.
- Live daemon DB — **not** queried directly. Copied read-only via
  `sqlite3 'file:…?mode=ro' .backup` to `/tmp`, analysed with phase 1's own
  `exploration.Classify`, snapshot deleted afterwards. The daemon was not disturbed.
- Temporary Go program under `tools/swarmery/cmd/equaln-tmp` — created to reuse the
  shipped classifier, **removed**; `git status` is empty and nothing was committed.
