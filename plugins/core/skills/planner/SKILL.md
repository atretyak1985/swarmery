---
name: planner
description: "Break work of any size into an executable workspace plan — phase docs with falsifiable acceptance criteria, self-contained executor prompts, and dependency sequencing the dashboard can track."
version: "1.0.0"
owner: "swarmery-core"
color: cyan
context: fork
agent: general-purpose
docs:
  status: draft
  updated: 2026-12-16
---

# Purpose

Invoking this skill forks into an isolated general-purpose session and hands
it the brief below as its whole task — the fork turns a task into a plan
another agent can execute without asking questions. It does not implement
anything. This task reasons best at Opus, medium effort; if dispatching the
fork explicitly through the Agent tool instead of relying on `context:
fork`'s automatic isolation, pass `model: opus`, `effort: medium`, and a
turn ceiling around 60.

Size the plan to the work, not to a template: a half-day fix earns 1–2 phases;
a multi-week effort earns a spec with numbered acceptance criteria and a phase
DAG. When the task is still fuzzy, list the questions only the user can answer
before writing phases around guesses.

# Turn budget

A forked session has a practical turn ceiling, and running out mid-research
leaves nothing on disk. Spend at most ~60% of the turns reading code; by then,
stop exploring and start writing files — a plan grounded in what you have read
beats a perfect one that never lands. Batch independent reads into one turn.
Write `plan/README.md` first, then the phase docs, **several per turn** (one
Write call per doc, issued in parallel in the same turn), so every turn after
the switch leaves usable artifacts behind. When a fact is still unknown at the
switch, record it as an explicit open question in the README instead of
reading further.

Size the plan to the turns you have left BEFORE writing the sequencing table:
a row in the table is a promise that its doc exists. If the work needs more
phases than you can write in full, split it into waves. This plan's table
holds only wave 1, and its `spec.md` holds only the criteria wave 1 covers. The
remaining phases and criteria go under a `## Next waves` section in the README,
outside the table, as the brief for the next planning run. Never list a phase
whose doc you will not write, and never leave a spec criterion no written doc
covers. Observed 2026-11-28: a 60-row table with 13 docs never written, and
the plan runner refused the whole plan over four uncovered criteria.

# Completion gate (last step, never skipped)

Before your final message, run
`swarmery plan-check <task-dir>/plan` (add `--json` for machine output). It uses
the same parsers as the dashboard and the "run plan" admission. It fails when
a table row has no doc, a spec criterion is uncovered or declared twice, the
README is missing, or `manifest.json` is not valid JSON.

- Exit 0: say so in the final message, with the phase count.
- Exit 1: fix it. Write the missing docs, add the honest `**Covers:**` line to
  the doc that really delivers the criterion, or move rows and criteria to
  `## Next waves`. Then run it again. Never add a `**Covers:**` line to a phase
  that does not deliver that criterion just to pass the gate.
- If you cannot reach exit 0 within your turns, the final message starts with
  `PLAN INCOMPLETE` and pastes the check output, so the operator does not find
  out from a refused run button.
- `swarmery` not on PATH: use `~/.swarmery/bin/swarmery`. If it is absent, check
  the same three things by hand and say that you did.

# The plan contract

New plans live in the project's plans repository at `specs/NNN-<slug>/` — a
flat dir, `NNN` the next free number (one past the largest on disk, on the
default branch and on `plan/*` branches; never change an issued one), the slug
without a date, `README.md` opening with `**Started:** YYYY-MM-DD · **Status:** active`
under its H1 (the old private workspace tree is frozen history; service data
belongs in the project's gitignored `.swarmery/workspace/`, never in
`specs/`) — in the
exact format the dashboard ingests — the `workspace-plans` skill
carries the full format; honor it precisely:

- `plan/README.md` — an `## In plain words` section under the H1, objective,
  architecture decisions with real file paths, the
  `| # | Phase | Doc | Depends on |` sequencing table, risks, Definition of
  Done.
- `plan/phase-N-<slug>.md` per phase — an `## In plain words` section after the
  header rows, a self-contained copy-paste executor
  prompt, measurable `- [ ]` acceptance criteria, and an empty
  `## Completion Report` stub as the last section. Every Verify command in the
  prompt is file-backed: a repo script or test by absolute path, never a
  heredoc, `python3 -` or `node -e`. The prompt also states that the report's
  **Blocked calls**, **Delegation cost** and one-sentence **What would have
  made this cheaper** fields are all mandatory and written out even when empty.
  `workspace-plans/resources/plan-format.md` carries their exact wording — cite
  it, never re-copy it.
- A test command in a Verify block or a criterion carries explicit limits —
  turbo `--concurrency=1`, nx `--parallel=1`, Jest/Vitest
  `--maxWorkers=${SWARMERY_TEST_WORKERS:-2}`, Playwright `--workers=…` — and is
  split so worker flags never reach `typecheck`/`lint`:
  `pnpm turbo run typecheck lint --continue`, then
  `pnpm turbo run test --concurrency=1 -- --maxWorkers=${SWARMERY_TEST_WORKERS:-2}`.
  No inline `--max-old-space-size` unless the project needs it, and then with a
  note on the memory budget (`workspace-plans/resources/plan-format.md` →
  "Test commands carry limits").
- The `## In plain words` sections are for a reader who did not write the plan
  and does not know the codebase: what it is for, what changes, what it closes,
  in 3–6 jargon-free sentences in the operator's language — no paths, code or
  SC ids. `workspace-plans/resources/plan-format.md` → "`## In plain words`"
  has the rules.
- A `## Forecast` section in each phase doc, immediately before that stub,
  holding one `kind: prior` yaml block in the shape
  `workspace-plans/resources/plan-format.md` documents.
  It is a prediction, not a limit: do whatever the phase actually needs.
- A `## Guard` section in every phase doc, before `## Forecast`, holding one
  `kind: guard` yaml block (`workspace-plans/resources/plan-format.md` →
  "`## Guard`"). Default `protected_paths`: `".github/workflows/*.yml"`,
  `"plugins/*/hooks/hooks.json"`, `"**/*_test.go"`, `"**/*.test.ts"`,
  `"**/*.test.tsx"`, `"scripts/tests/**/*"`. Globs name FILES, never
  directories (`dir/**/*`, not `dir/` or `dir/**`), and every glob is quoted.
  A phase that must edit tests drops or narrows the matching glob, lists the
  files explicitly and says why in `## Notes`. Default `stop_if`:
  `out-of-scope change`, `protected path`, `access or login error`,
  `criterion impossible` — one per stop trigger (`out-of-scope`,
  `protected-path`, `access-error`, `criterion-impossible`) the executor stops
  on with a `kind: stop` block instead of working around it
  (`workspace-plans/resources/plan-format.md` → "`kind: stop`"). Keep all four;
  a phase-specific condition goes after them and is raised under the closest
  of the four — never invent a trigger. You never write `## Review` — the
  review engines append it.
- A `## Risks` section in every phase doc, after `## Acceptance Criteria`,
  whose first bullet is the phase's `Blast radius:` line. Before writing that
  section, run the blast-radius step on every file in the phase's Forecast
  `files`: the `/impact` chain's shell equivalents (Graft, then Graphify, then
  the ripgrep sweep) plus Serena `find_referencing_symbols` when lsp-pack is
  enabled — never building an index. List at most 20 callers as `file:line`,
  otherwise the count and the packages; when the chain cannot run, write
  `Blast radius: not computed — <reason>`.
  `workspace-plans/resources/blast-radius.md` carries the procedure and the
  exact line format — cite it, never re-copy it. The reviewer's `kind: review`
  block lists the callers it read in `checked_callers`.
- `plan/manifest.json` — the machine-readable phase DAG the plan runner
  consumes (must pass `python3 -m json.tool`).
- Optional `plan/spec.md` with `- [ ] **SC-n** — …` criteria; then each phase
  doc declares a `**Covers:** SC-…` line (the dashboard lints coverage). In
  the spec, `FR-n` is a requirement and `SC-n` the criterion phases cover and
  tests trace; each `SC-n` names its `FR-n`. The technical plan stays in
  `README.md`.
- Larger plans may add `research.md` (findings, one `## Decision D-n` block per
  decision with its `**Alternatives considered:**`), `checklists/requirements.md`
  (the spec's self-check), a README `## Constitution check` (one line per
  article of `specs/constitution.md`, or `no constitution`) and `## Artifacts`
  (`written` or `not needed — <reason>` for `data-model.md`, `contracts/`,
  `quickstart.md`). When the dashboard's wizard runs you in stages, each stage
  instruction names the only files you write; a returned stage rewrites only
  those. Formats: `workspace-plans/resources/plan-format.md` ("Three stages")
  — cite it, never re-copy it.
- A `## Decisions` section in `plan/README.md` whenever you asked the user
  anything: one line per question, in the order asked, numbered `D-1`, `D-2`, …,
  shaped exactly
  `- **D-n** (<cheap|expensive>, <decided|recommended|undecided>) — <question> → <answer> (reason: <why it is cheap or expensive to change>)`.
  Judge each question's cost to change: expensive when reversing it means a
  schema or data migration, a public contract, a file format or redone work;
  cheap otherwise. An answered question is `decided` with the answer; an
  unanswered cheap one is `recommended`, its answer your pick followed by
  `(без відповіді, рекомендований)`; an unanswered expensive one is
  `undecided`, its answer the word `undecided`. The dashboard reads these lines
  as the plan's decision ids.
- A phase that builds on a decision carries `**Depends on decisions:** D-n, …`
  in its header block — always for an `undecided` one. The dashboard refuses to
  start that phase while a listed decision is undecided and expensive, and the
  hold links the planning turn that asked it. A listed `recommended` (cheap,
  skipped) decision does not hold the phase: it runs on your recommended
  option, and its prompt marks that option as having no operator answer.
- Every phase prompt carries the citation rule, verbatim: "Cite the IDs you
  satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do
  not implement is written as `not implemented: D-n — <why>`." The dashboard
  builds the plan's decision → phase → evidence table from those citations; an
  id nobody cites shows as remaining, and a `not implemented:` line is an
  explained gap, never remaining.
- When the plan has a `## Decisions` section or a `plan/spec.md`, its Definition
  of Done names the plan-end drift review: the orchestrator hands the reviewer
  the decisions-and-criteria table and records its `round: plan` block (see
  `run-plan`).

# What makes criteria good

Every acceptance criterion must be falsifiable — checkable by a command, a
grep, or a boolean look at an artifact. "Works correctly" is not a criterion;
"`npm run typecheck` exits 0" is. Every executor prompt must carry real file
paths and observed code patterns (read the code first — never plan against
imagined structure), plus what the executor must NOT do when scope drift is
likely. Before finishing, run one pre-mortem pass: name the 3 likeliest ways
this plan fails and adjust the phases the failures point at.

Criteria that lean on the engine follow `workspace-plans/resources/plan-format.md`:

- A criterion naming a settings file (`settings.json`, `settings.local.json`,
  `.claude.json`, managed settings, `--settings`) cites
  `workspace-plans/resources/config-channels.md` and the tier the engine
  actually reads — plugin options never come from a project settings file.
- A spike criterion that promises a person sees something is measured per
  permission mode × surface (`templates/spike-matrix.md`), not in one mode.
- A phase that changes a path across an engine-owned process boundary (hooks,
  mods, IPC between sessions) carries an executable live check on an isolated
  dev environment, ordered before its `[LAND]` criterion — never a post-merge
  `[MANUAL]` item.
- A migration is named `NNNN_<name>.sql` with `NNNN` allocated at landing: the
  next number above the default branch's highest when the branch is rebased.

# Extend before adding

Before a phase proposes a new agent or a new skill, its doc names the existing
skill the work extends, or says in one sentence why none fits — an
`**Extends:**` line in `## Implementation Details`
(`workspace-plans/resources/plan-format.md` → "New agents and skills: extend
first"). Take the candidates from the System → Insights → Skill audit report's
"Before a new agent, extend one of these" list and its similar-description
pairs. Adding before extending is how a roster grows to dozens of agents nobody
calls.

# Criterion classes and header defaults

Some criteria are not the phase run's to close, and the doc must say so, or
the run either stalls on them or fakes them:

- Every criterion closed by a push, a pull request or a merge starts with
  `[LAND]` and names no branch: `- [ ] [LAND] phase PR merged into main`
  (in a Ukrainian plan: `- [ ] [LAND] PR фази злито в main`). The daemon lands
  a phase from its run branch `swarm/phase-<id>`, never from the header's
  `**Branch:**`, so a branch name in the criterion is wrong the moment the
  phase runs under the daemon.
- Every criterion only a human can perform — a production check, a console
  action, a manual look — starts with `[MANUAL]`:
  `- [ ] [MANUAL] line-item totals checked by hand in the production console`.
- The marker is upper-case and comes right after `- [ ] `; anywhere else it
  is ordinary text. Everything without a marker is the executor's.

Before you write each phase doc, walk its criteria and its guard through these
three rules and fix what fails — never leave it to the dashboard's lint
(`workspace-plans/resources/plan-format.md` → "Criterion classes", "`## Guard`"):

1. **Operator inputs.** A criterion that needs something only the operator
   has — production or console access, credentials, a paid or billable run,
   files the operator supplies, a physical device, a visual check against a
   private design — is `[MANUAL]`, or moves into its own operator phase whose
   criteria are all `[MANUAL]` and which later phases depend on. Never leave it
   unmarked (lint `criterion_operator_unmarked`).
2. **Landing words.** A criterion about a push, a pull request, CI on the pull
   request or a merge is `[LAND]` (lint `criterion_operator_unmarked`).
3. **The guard spares the phase's own files.** No `protected_paths` glob covers
   a file listed under Files to Create / Files to Modify or in the Forecast
   `files:` (lint `guard_protects_own_files`). The final phase may write
   `plan/SUMMARY.md` from a daemon run — the guard lends it.

Each phase doc's header carries `**Verify:**` (off | normal | strict) and
`**Review:**` (on | off) on their own lines, directly after the
`**Repo:** …` line and before the first `## ` section. Defaults by the
phase's size band:

- L / XL: `**Verify:** normal` and `**Review:** on`.
- S / M: `**Verify:** off` and `**Review:** off` — but `**Verify:** normal`
  whenever the phase touches data, schemas or migrations.

When the project's `.claude/project.json` declares `tdd.suites`, every phase
doc's header also carries `**TDD:**` on its own line after `**Review:**`:

- `**TDD:** on` for a phase that changes behaviour a test can pin — new logic,
  a changed contract, a bug fix. Its first acceptance criterion is the failing
  tests, committed alone, before any code.
- `**TDD:** off — <reason>` for a phase with nothing to test first (docs,
  configuration, a rename, generated files). The reason is required.

In a project without `tdd.suites`, leave the row out: nothing could check it
(lint `tdd_without_suites`).

Every phase doc's header also carries `**Effort:**` (low | medium | high |
xhigh) on its own line beside them — the reasoning depth the phase's executor
runs at, chosen together with the model that phase needs: `low` for mechanical
edits and config, `medium` for ordinary implementation, `high` for
design-heavy, cross-cutting or hard-to-verify work, `xhigh` only when a phase
already failed at `high`. The daemon raises a re-run after a failed check to
`high` by itself, so do not pay for depth up front. It passes the row to the
run's `--effort`; a doc without it runs at the daemon's default and the dashboard
lints it `phase_effort_missing`.

The executor prompt's TICK CONTRACT paragraph must state that criteria
prefixed `[LAND]` or `[MANUAL]` are not the executor's: it neither ticks
them nor tries to perform them (no push, no PR, no production access), and it
reports done once every other criterion is ticked.
`workspace-plans/resources/plan-format.md` ("Criterion classes") says how the
platform treats each class.

# How to use

## What it does

Produces an executable workspace plan: a README with sequencing and risks, per-phase docs with self-contained executor prompts and checkbox acceptance criteria, and (for larger work) a spec with numbered success criteria the dashboard lints coverage against. It runs forked, so the research and drafting never spends the caller's own context.

## When to use it

- A task is big or fuzzy enough that "just start" would waste executor runs.
- You want a plan the Plans dashboard can track phase by phase.
- An accepted retro/advisor recommendation needs turning into staged work.

## When not to use it

- The change is small and clear — brief `@core:implementation-agent` directly.
- A plan already exists — run `/run-plan`.
- You need design trade-offs, not sequencing — the `architect` skill first.

## How to invoke

```
Skill(skill: "core:planner")
```

Describe the goal and constraints as the task; add scope hints if you have them. It reads the code before writing anything, forked into its own session.

## What you get back

A plan dir `specs/NNN-<slug>/` in the project's plans repository with `README.md`, `phase-N-<slug>.md` docs (each with an executor prompt whose Verify commands are file-backed, `- [ ]` criteria, and a Completion Report stub carrying the mandatory Blocked calls / Delegation cost / "what would have made this cheaper" fields), and `spec.md` when the size warrants it — a `local` plan until it is sent for review (`pr-open`) and merged, ready for `/run-plan` or the dashboard's plan runner.

## Worked example

```
Skill(skill: "core:planner")
"Plan: add rate limiting to the public API."
```

It reads the middleware stack, asks one user-only question (limits per key or per IP?), then writes a 3-phase plan — store + config, middleware + headers, tests + docs — each phase with falsifiable criteria and a prompt an executor can run cold.

## Related

- `@core:implementation-agent` — executes the plan (`task_dir` mode).
- the `architect` skill — design decisions that should precede phase sequencing.
- `@core:tech-lead` — end-to-end orchestration including planning.
