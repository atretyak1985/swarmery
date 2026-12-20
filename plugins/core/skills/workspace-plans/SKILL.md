---
name: workspace-plans
version: "1.4.0"
owner: "swarmery-core"
description: "Use this skill when writing, revising, or executing a workspace plan — the plan/README.md + phase-N-<slug>.md format the dashboard ingests. Don't use it for ad-hoc todo lists or in-repo design docs."
color: cyan
docs:
  status: draft
  updated: 2026-10-21
---

# Purpose

The plan format is a contract: the control plane parses it
to render plan progress, phase summaries, and spec coverage. A plan that
deviates from the format ships work the operator cannot see.

# The contract (never violate)

- New plans live at `<plans repo>/specs/NNN-<slug>/` — flat, no `plan/`
  subdir, `NNN` the next free number (the planning wizard issues it; never
  change it), the slug without a date — and `README.md` opens with the
  `**Started:** YYYY-MM-DD · **Status:** active` row under its H1. The old
  `<workspace>/<project>/workspace/working/{YYYY}/{MM}/{DD}/{slug}/plan/` tree
  is frozen: still read, never added to (`swarmery migrate-plans` carries it
  over). Service data — task dirs, sessions, logs, metrics — lives in the
  project's gitignored `.swarmery/workspace/`, never in `specs/`. See
  `resources/plan-format.md` ("Location and identity").
- A plan is `local` (only on this machine), `pr-open` (under review on
  `plan/NNN-<slug>`; its phases do not start) or `merged` (in the default
  branch). A merged plan's phase running in the plans repository edits its
  doc in its own worktree (`branch` mode — commit it with the work); any other
  phase gets a lent copy (`lend` mode). Edits to a merged plan made outside a
  run go through its record branch `plan/NNN-<slug>-record` and one PR, never
  straight into the default branch. See `resources/plan-format.md` ("Plan
  states, document modes and the record branch").
- `plan/README.md` — an `## In plain words` section under the H1, objective,
  architecture decisions with real file paths, the sequencing table with
  exactly these header cells: `| # | Phase | Doc | Depends on |`, risks,
  Definition of Done.
- `plan/phase-N-<slug>.md` per phase (flat; `step-NN-*.md` is legacy
  read-compat only) — each opening with an `## In plain words` section (after
  the header rows, before `## Goal`), with a self-contained copy-paste executor prompt
  whose Verify block is file-backed (a repo script or test by absolute path;
  no heredoc, `python3 -` or `node -e` — see `resources/plan-format.md`),
  `- [ ]` acceptance criteria checkable by command or boolean inspection, and
  an empty `## Completion Report` section as the LAST section.
- A `## Forecast` section in each phase doc, immediately before that stub,
  holding one `kind: prior` yaml block (see `resources/plan-format.md`).
  It is a prediction, not a limit: do whatever the phase actually needs.
- Operator work is classed in the plan, not discovered by a stopped run: a
  criterion needing operator-only inputs (production or console access,
  credentials, a paid run, operator-supplied files, a device, a visual check)
  is `[MANUAL]` or sits in its own all-`[MANUAL]` operator phase; push / pull
  request / CI-on-the-PR / merge criteria are `[LAND]`
  (`criterion_operator_unmarked`); the `## Guard` never protects a file the
  phase itself creates or modifies (`guard_protects_own_files`); the final
  phase may write `plan/SUMMARY.md` from a daemon run — see
  `resources/plan-format.md` ("Criterion classes", "`## Guard`").
- `plan/manifest.json` — machine-readable phase DAG (must pass
  `python3 -m json.tool`).
- Optional `plan/spec.md` with `- [ ] **SC-n** — <criterion>` lines; then
  every phase doc carries a `**Covers:** SC-…` header line (coverage is
  linted). `FR-n` is a requirement, `SC-n` the criterion phases cover and tests
  trace (`### US-n (P1)` stories, `- **FR-n** —` requirements,
  `(FR-n)` on each criterion); the technical plan stays in `README.md`.
- Staged plans (`SWARMERY_PLANNING_STAGES`, on by default in the dashboard's
  wizard) are written in three reviewed stages, each touching only its own
  files: `spec` — `research.md` (findings, one `## Decision D-n` block per
  decision with `**Alternatives considered:**`, resolved unknowns, not
  verified), `spec.md`, `checklists/requirements.md`; `plan` — `README.md`
  plus `## Constitution check` and `## Artifacts` (`written` or
  `not needed — <reason>` for `data-model.md`, `contracts/`, `quickstart.md`);
  `phases` — the phase docs and `manifest.json`. At each stop the operator
  approves the stage, fixes a file in place, or returns it with a remark
  quoting its lines, and the same stage is rewritten. Details:
  `resources/plan-format.md` → "Three stages".
- Every phase doc has an `## Out of scope` section (what it must not touch,
  one line each), and every acceptance criterion names its check — a command,
  file, number or exact string. At quality `standard` and above the daemon
  lints `out_of_scope_missing` and `criterion_vague` (advice, never a refusal).
- Quality level: the optional `**Quality:**` header row (off | standard |
  strict | auto, then ` — <reason>`) overrides the project's `quality.level`
  for one phase; an explicit project `standard`/`strict` is a floor a row never
  lowers, and `off — operator` is the operator's word only. No row and no
  `quality` block means `off` — the phase runs exactly as before. At
  `standard` and above: frozen criteria (an executor ticks, never rewords,
  adds or deletes), the `hollow`/`churn` test checks, SC ↔ test traceability
  (a test file tagged `SC-n`), and the report's **Decisions not in the doc**
  field; at `strict` with `**TDD:** on`, an independent test-writer commits
  the failing tests before the executor starts. Details:
  `resources/plan-format.md` → "Header rows".
- Completeness: every row of the sequencing table has its doc on disk, and
  every spec criterion is covered by a doc that exists. The "run plan" button
  refuses a plan that breaks this. Work that does not fit goes under
  `## Next waves` in the README, outside the table. A writer checks with
  `swarmery plan-check <plan-dir>` (exit 0 = complete) before calling the
  plan done.

Criteria closed by a push, PR or merge start with `[LAND]` and name no branch
(`- [ ] [LAND] phase PR merged into main`) — the header's `**Branch:**` is
informational and the daemon lands only the run branch `swarm/phase-<id>`.
Criteria only a human can perform (production, a console, a manual check)
start with `[MANUAL]`. Neither is the executor's to tick or perform: the
daemon settles a run against the rest, refuses to start a `[MANUAL]`-only
phase and lists it in Needs you, lists a phase with only `[LAND]` left as
awaiting merge, and ticks `[LAND]` itself when the pull request for the run
branch merges — whether landed through the Review tab or opened outside the
platform and found by the landing poll or "Find PR". When the PR comes from
any other branch, its `[LAND]` criteria are ticked by hand. The header rows
`**Verify:**` (off | normal | strict), `**Review:**` (on | off), the required `**Effort:**` (low | medium | high | xhigh)
and the optional `**Quality:**` sit directly after `**Repo:** …`; L/XL phases default to `normal` / `on`. Details: `resources/plan-format.md` → "Criterion classes"
and "Header rows".

Criteria that lean on the engine follow five rules in `resources/plan-format.md`:
spike a guarantee under every permission mode, live-check engine-boundary phases
before `[LAND]`, append live-check evidence immediately, cite
`resources/config-channels.md` for any settings-file criterion, and number
migrations at landing.

# Resources

- `resources/plan-format.md` — the full field-by-field format, examples, the
  manifest schema, and the engine-facing criterion rules.
- `resources/blast-radius.md` — the planner's blast-radius step: who calls
  what a phase changes, and the `Blast radius:` line its `## Risks` opens with.
- `resources/config-channels.md` — which settings tier Claude Code reads for
  `pluginConfigs`, plugin `env` and `${VAR}`, with the CLI version measured.
- `templates/spike-matrix.md` (plugin root) — the permission mode × surface
  matrix for a spike.

# Executor duties

After reading the code the phase touches and before your first edit, add a
`kind: posterior` block beside the prior in `## Forecast` — the
prediction-not-a-limit rule above applies unchanged — and if the work then
diverges from it, say how and why in a short "Where reality diverged"
paragraph of the Completion Report.

Tick each satisfied criterion `- [ ]` → `- [x]` immediately after verifying
it — progress is derived only from these checkboxes. When a phase's last
EXECUTABLE criterion is ticked (every one that is not `[LAND]`/`[MANUAL]` —
those close later, without an executor), fill that doc's `## Completion Report` (what shipped,
files/commits, verification output, deviations, plus three mandatory fields —
**Blocked calls**, **Delegation cost**, and the one-sentence **What would have
made this cheaper**; ≤50 lines) — the dashboard renders exactly that heading.
Each of the three is written out even when empty ("none" / "Nothing, it was
already minimal"); `resources/plan-format.md` carries their exact wording and
is the source of truth. Never tick unsatisfied criteria; never archive
with unmet criteria or a missing SUMMARY.md.

Full field-by-field format, examples, and the manifest schema:
`resources/plan-format.md`.

# How to use

## What it does

Carries the exact workspace-plan format the dashboard ingests: README sequencing table, phase docs with file-backed-verification executor prompts and checkbox criteria, manifest DAG, optional spec with SC coverage, and the tick/Completion Report duties for executors — including the report's Blocked calls, Delegation cost and "what would have made this cheaper" fields.

## When to use it

Load it whenever you write a new plan, revise one, or execute one — any time the files of a plan dir `specs/NNN-<slug>/` are created or updated.

## How to invoke

The `planner` skill names it throughout its own body, and `@core:implementation-agent` lists it in its `skills:`; load it manually with `/workspace-plans` context or by reading `resources/plan-format.md` when editing plan files by hand.

## Worked example

A planner writing `plan/phase-2-api.md` includes: `**Covers:** SC-3`, a prompt an executor can run cold whose Verify block names `scripts/check-api.sh` rather than inlining a heredoc, three `- [ ]` criteria each with a check command, and ends the doc with an empty `## Completion Report` section. The executor later ticks the boxes one by one and fills the report — Blocked calls, Delegation cost and the one-sentence cheaper field included — and the dashboard's phase Summary tab shows exactly that section.
