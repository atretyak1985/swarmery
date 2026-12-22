# Workspace plan format — full contract

Everything the control plane parses, field by field. When this file and a
planner's habit disagree, this file wins.

## Location and identity

- Plan root: `<plans repo>/specs/NNN-<slug>/` — a flat dir directly under
  the `specs/` dir of the project's plans repository: the project root when it
  is a git repository, otherwise the repository named by `plansRepo` in the
  project's `.claude/project.json` (a path relative to the project root). No
  `plan/` subdir: the files the sections below call `plan/README.md`,
  `plan/spec.md`, … sit at the top of the plan dir.
- `NNN` is zero-padded to at least three digits and one past the largest
  number already taken — under `specs/` on disk, on the default branch, or on
  any unmerged `plan/*` branch. The planning wizard issues it; never change or
  reuse a number. `<slug>` is a lowercase kebab slug; never date-prefix it.
- The plan id IS the dir name. `README.md` carries, directly under its H1, the
  row `**Started:** YYYY-MM-DD · **Status:** active` — the start date and the
  archive flag. Archiving rewrites the row to `archived`; the folder never moves.
- Frozen: the private workspace tree
  (`<service-root>/working/{YYYY}/{MM}/{DD}/{slug}/plan/`, where `<service-root>` is
  what `${CLAUDE_PLUGIN_ROOT}/bin/service-root.sh` prints,
  task-id `yyyy-mm-dd-slug` derived from that path) holds plans written before
  plans moved into `specs/`. It is still read; never add a new plan to it.
  `swarmery migrate-plans --dry-run` lists, and `--apply` performs, the move
  of those plans into `specs/`.
- Service data is not a plan: task dirs, sessions, logs, metrics and the
  record overlays live under `<service-root>` — the project's gitignored
  `.swarmery/workspace/` — never under `specs/`.
- A plan in `specs/NNN-<slug>/` is `local`, `pr-open` or `merged`; that state
  decides where its phase docs are edited and where every other edit goes (see
  "Plan states, document modes and the record branch").
- Flat layout — no phase subdirectories. `step-NN-*.md` files are legacy
  read-compat only; new plans write `phase-N-<slug>.md`.

## plan/README.md (≤ ~150 lines)

Required content: an `## In plain words` section directly under the H1 (see
"`## In plain words`" below); objective; architecture decisions with real file
paths; risks; Definition of Done; and the phase sequencing table with EXACTLY these
header cells (the platform parses this shape; the Doc cell wraps the filename
in backticks):

```markdown
| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Types & schema | `phase-1-types-schema.md` | — |
| 2 | Backend logic | `phase-2-backend-logic.md` | 1 |
```

A plan written by the staged wizard also carries `## Constitution check` and
`## Artifacts` sections (see "`## Constitution check`" and "Optional
artifacts" below), and sits beside `research.md`, `spec.md` and
`checklists/requirements.md` (see "Three stages").

## plan/phase-N-<slug>.md (≤ ~150 lines each)

Section order:

```markdown
# Phase N — {Title}
Status: Pending
**Covers:** SC-…            ← only when plan/spec.md exists
**Repo:** `<repo>` · **Branch:** `<branch>` · **Depends on:** … · **Estimate:** …   ← Branch is informational; the daemon lands swarm/phase-<id>
**Verify:** off             ← off | normal | strict (see "Header rows" below)
**Review:** off             ← on | off
**TDD:** off — <reason>     ← on | off — <reason>; only in a project that declares tdd.suites
**Effort:** medium          ← low | medium | high | xhigh — required (see "Header rows")
**Quality:** standard — <reason>   ← optional: off | standard | strict | auto (see "Header rows")
**Resources:** workers=6 mem=16g   ← optional (see "Header rows")
## In plain words           ← 3–6 jargon-free sentences; see below
## Goal
## Out of scope               ← what this phase must not touch, one line each; see below
## Files to Create / Files to Modify
## Implementation Details
## Copy-paste Agent Prompt   ← Verify block: file-backed commands only
## Dependencies
## Acceptance Criteria
- [ ] {measurable criterion with its verification command}   ← names its check; see below
## Risks                      ← first bullet: the `Blast radius:` line; see "## Risks" below
## Notes
## Guard                      ← the planner's `kind: guard` block; see "## Guard" below
## Attempts                   ← daemon-written on a relaunch, never by hand; see "## Attempts" below
## Forecast                   ← optional; see "## Forecast" below
## Review                     ← appended per review round; see "## Review" below
## Completion Report          ← empty stub, ALWAYS the last section
```

**`## Out of scope`** lists what the phase must not touch, one line each
(`- No change to the importer.`). The daemon copies the section verbatim into
the phase-run prompt under a heading telling the executor to re-read it before
every commit — the rule most often lost when a long run's context is
compacted. A doc without it is linted `out_of_scope_missing` at quality
`standard` and above.

**Acceptance Criteria name their check:** a command, a file, a number or an
exact string. An open, unmarked criterion that uses a vague word (works,
properly, correctly, good, nice, robust, appropriate, as expected,
user-friendly, clean, fast, should; коректно, правильно, добре, зручно,
швидко, як очікується) with no backtick code span and no digit is linted
`criterion_vague` at quality `standard` and above. Both lints are advice: they
never refuse an ingest or a run.

**Frozen criteria** (quality `standard` and above): an executor may tick its
criteria, never edit them. Every copy-back of the lent phase doc compares its
`## Acceptance Criteria` section with the one that was lent: a reworded
criterion gets its lent label back with the executor's tick kept, a deleted one
is restored unticked where it was, and an added one is kept unticked. The undone
edits are recorded as a `criteria_tampered` run event and listed in the
reviewer's brief. Nothing outside that section is touched, and an operator
revision that re-lends the doc mid-run moves the baseline instead of being
reverted. To change a criterion, revise the plan — never in the run.

**The `hollow` check** (quality `standard` and above, with `**TDD:** on`): a
test that cannot fail is not a red commit. Beyond red-then-green, the test-first
check fails a test file that asserts nothing, skips or filters its own tests,
or changes the suite's configuration to run fewer of them. A finding names the
file, the line and the pattern. Fix the test rather than the check; release a
file the check flags for a stated reason with `**TDD allow:**`, and tune the
patterns per suite with `tdd.suites[].hollow` (`assert`, `skip`, `configGlobs`,
`testFunc`) in `.claude/project.json` — an empty list switches that sub-rule off.

**The strict test-writer** (quality `strict` with `**TDD:** on`, in a project
that declares `tdd.suites`, on a run that starts a fresh branch): before the
executor starts, an independent session writes the phase's failing tests in the
run's worktree. Its brief is the phase's intent and promises only —
`## In plain words`, `## Goal`, `## Acceptance Criteria`, `## Out of scope`, the
spec criteria `**Covers:**` names, and the suites — never the implementation
details or the agent prompt. It may write only files the suites' globs match,
commits once, and the daemon checks that commit like any test-first red commit
(tests only, red at the commit, not `hollow`). On success the executor's prompt
says the tests are already committed and frozen; on failure the phase goes to
the operator with cause `test-writer` and the executor never starts. So at
`strict` the doc's Goal and criteria must be enough to write the tests from: a
criterion that names its check is one a test can pin.

The copy-paste agent prompt is one fenced block, self-contained: repo path +
branch, a "read first for conventions" file list, numbered tasks,
verification commands, a TICK CONTRACT paragraph, and report-back
instructions — executable without opening anything else. It names the plan
by its place in the repository, never by an absolute path on one machine:

```
Repo: <repo>, work on your run branch.
Spec (read first): specs/NNN-<slug>/spec.md — SC-1, SC-2; specs/NNN-<slug>/README.md (Decisions).
Read first for conventions: <file>, <file>.
```

**Verification commands are file-backed.** Every command in a Verify block is
either a project script/test invoked by **absolute path**, or a single tool
invocation with its arguments. No `<<EOF` / `<<'PY'` heredoc, no `python3 -`,
no `node -e`. If a check needs more than one line of logic, it is a file in
the repo — `scripts/<name>.sh` or a test — committed with the phase, and the
phase doc names that path.

This removes three failure classes at once: `<stdin>` tracebacks that name no
file, `eval: line N: unexpected EOF` from a delimiter broken by quoting, and
`ERR_MODULE_NOT_FOUND` from a script that resolved its imports against the
wrong root. A file has a path, a stack trace that points at it, and a second
run that behaves the same way.

**Test commands carry limits.** A monorepo-wide or full-suite test command in
a Verify block or an acceptance criterion is written with explicit limits:
turbo `--concurrency=1`, nx `--parallel=1`, Jest/Vitest
`--maxWorkers=${SWARMERY_TEST_WORKERS:-2}`, Playwright `--workers=…`. Split it
so worker flags never reach `typecheck`/`lint`:

```
pnpm turbo run typecheck lint --continue
pnpm turbo run test --concurrency=1 -- --maxWorkers=${SWARMERY_TEST_WORKERS:-2}
```

No inline `--max-old-space-size` unless the project needs it, and then with a
note on the session memory budget (`SWARMERY_SESSION_MEM_MB`): heap × processes
must fit it. The executor runs the phase doc's own command, so an unlimited
command here starts one worker per core in every session that runs it at once.
The core `test-worker-budget.sh` hook rewrites such commands where it is
installed; this rule covers the sessions it does not reach.

**TICK CONTRACT paragraph** (place right before the report-back
instructions): the platform renders this doc's status and checkboxes live. At
phase start flip the `Status:` header to `In progress`. The moment a task's
verification passes, edit THIS phase doc — name it by the path the execution
contract gave you: in the `branch` mode the document's own path in your
working copy (`specs/NNN-<slug>/phase-N-<slug>.md`), committed with your work so
the ticks and the report travel in the phase's PR; in the `lend` mode the lent
copy inside your root, which the daemon copies back (see "Plan states,
document modes and the record branch"); never hard-code an absolute path that
points outside your root. Flip every Acceptance Criteria checkbox that task satisfies
`- [ ]` → `- [x]` — one edit per completed task, immediately, never batched.
Criteria prefixed `[LAND]` or `[MANUAL]` (see "Criterion classes") are not the
executor's: it neither ticks them nor tries to perform them.
When the phase's last EXECUTABLE checkbox is ticked — every criterion that is
not `[LAND]`/`[MANUAL]`; those two classes close later, without an executor —
fill `## Completion Report` — what
shipped, commits, verification output, deviations, and the three mandatory
fields below — blocked calls, delegation cost, and the one-sentence
"what would have made this cheaper" (≤50 lines); the platform
shows exactly that section as the phase summary. When the plan's final phase
lands, also write `plan/SUMMARY.md` (objective, what shipped per phase,
verification results, follow-ups) — the plan-level summary.

**Edits made to a lent doc during a run** (`lend` mode only). An isolated
executor edits a lent copy, and the daemon copies it back after the run and
after each continuation. Below, "the workspace doc" is the plan's own copy the
daemon reads (the plan dir, or for a merged plan the record overlay). If
the workspace doc changed in the meantime (an operator's hand edit, or the
daemon writing a `D-n` line for a decision answered mid-run), the copy-back
merges by `## ` section instead of overwriting. A section changed on one side
only keeps that side's text. In `## Acceptance Criteria`, labels and order come
from the workspace and ticks from the run's copy; a criterion only the run
added is dropped. In the header the `Status:` line comes from the run's copy.
If both sides changed the same section differently, nothing is written: the
run's text is saved, and a `doc-conflict` decision asks the operator to
`take-run` (the run's doc replaces the workspace doc) or `keep-workspace` (the
workspace doc stays, and the run's ticks are applied where labels match). A run
adopted after a daemon restart has no merge base and copies back as before.

Alongside what shipped, commits, verification output and deviations,
`## Completion Report` carries three mandatory fields, in this order:

> **Blocked calls** — which tool calls were refused or failed, and how you got
> around them (or that you did not). One line each. An empty list is written as
> "none" — omitting the field is not the same as having nothing to report.

> **Delegation cost** — every subagent this phase dispatched, with its
> wall-clock and (where the platform reports it) its dollar cost. One line each.
> A phase that dispatched nothing writes "none" — omitting the field is not the
> same as having nothing to report.

> **What would have made this cheaper** — exactly one sentence. Not a retro, not
> a list: the single change that would most have reduced the above. "Nothing, it
> was already minimal" is a legitimate answer and must be written out rather than
> left blank.

At a phase whose effective quality level is `standard` or above (the
`**Quality:**` row or the project's `quality.level`) the report carries a
fourth mandatory field:

> **Decisions not in the doc** — one line per behaviour the document did not
> specify and the executor chose (edge case, error handling, data shape, default
> value, ordering, concurrency, migration choice), written as
> `- <what> — <file>:<line>`. "none" is a legitimate answer and is written out.
> A line without `file:line` is kept but never matches the reviewer's list.

The reviewer never sees the report; it lists what it found independently under
`implicit_decisions:` in its `kind: review` block (see "`## Review`" below).
A filled report without the field gets the advisory lint
`report_decisions_missing`. At `off` nothing asks for the field.

The last two exist because of a measured window in which one task produced 7
successful delegations and another 5 recorded **zero** lessons — because nothing
was reworked, and expense on its own was not treated as a finding. They are what
makes a phase that went well but cost too much still leave a trace. Keep both
after `Blocked calls`, inside the same ≤50-line budget; the one-sentence limit on
the second is load-bearing — an open-ended "lessons learned" section is what
agents skip.

The final phase of a multi-phase plan is always a quality gate
(`kind: quality-gate`).

### Header rows: `**Verify:**`, `**Review:**`, `**TDD:**`, `**Effort:**`, `**Quality:**` and `**Resources:**`

All of them are read from the phase doc's header only — the lines before the first
`## ` section, within the first 15 lines — so a `**Verify:**` line quoted in an
agent prompt further down never counts. Put them on their own lines directly
after the `**Repo:** …` line, with `**Quality:**` and `**Resources:**` directly after
`**Effort:**` so they stay inside the 15-line header.

| Row | Values | Meaning | Default |
|---|---|---|---|
| `**Verify:**` | `off` \| `normal` \| `strict` | After a run ends `done` or `partial`, a read-only verifier grades the ticked criteria at the given strictness. Any value but `off` also makes the phase gate require a passing verdict before the phase counts as complete. A missing or unrecognized value means `off`. | L/XL: `normal`. S/M: `off`, or `normal` when the phase touches data, schemas or migrations. |
| `**Review:**` | `on` \| `off` | The phase asks for a read-only code-review pass over its diff before the verifier runs; a failed review returns the phase once with the findings appended to the doc. A missing value means `off`, and a daemon without the review stage ignores the row. | L/XL: `on`. S/M: `off`. |
| `**TDD:**` | `on` \| `off — <reason>` | The phase claims it is written test-first, and the daemon checks the claim against the run branch's own history once the run ends `done`: the first commit holds only test files, the suites it touches fail at that commit and pass at the branch tip, and those tests are not changed in between. At quality `standard` or `strict` two more checks run: `hollow` (the tests assert something, nothing skips, filters or reconfigures them) and `churn` (tests that existed before the run: a deleted test file or test function, or a file left with fewer assert lines than it had, fails; every other edit to such a test is listed for the reviewer, who must cite the criterion or D-n that requires it or raise a `quality` finding). A failure a new commit can repair sends the phase back to its executor on its own, twice at most; any other failure, or one that survives those rounds, becomes an operator decision — relaunch from a clean branch, accept as is, or turn the check off for this phase (which rewrites the row to `off — operator, D-n`). A suite that never reached its tests — a missing tool, a failed `setup`, a timeout at the first commit — is a check that could not run, held with its reason, never a failure the executor is sent to fix. A phase whose check never ran (a daemon restart mid-check, a run finished by hand, a landed phase) is re-checked by the daemon on its own within ten minutes, or at once with **Check test-first** — turning the check off after the fact is for a check that cannot pass, not for one that never ran. The text after the dash is for the reader. A missing value means `off`. | Only in a project that declares `tdd.suites` in its `.claude/project.json`; elsewhere omit the row — `on` with no suites is linted `tdd_without_suites` and the run stamps `not-applicable`. There: `on` for a phase that changes behaviour a test can pin, `off — <reason>` for docs, configuration, renames and generated files. |
| `**TDD allow:**` | comma-separated repo-relative paths, each optionally followed by ` — <reason>` | First-commit test files this phase may still change afterwards without failing the check, and pre-existing test files it may delete tests from or weaken without failing `churn` (their edits are still listed for the reviewer). Read only when `**TDD:**` is `on`. | Omit. Add a path only when the phase's own design requires rewriting a test it starts with, and say why in the Goal. |
| `**Effort:**` | `low` \| `medium` \| `high` \| `xhigh` | The reasoning depth the phase's run gets (`--effort`), chosen together with the model the phase needs. A value the CLI does not accept fails the run before it starts, naming the doc. Required: a doc without it runs at the daemon's default effort and is linted `phase_effort_missing`. | `low` for mechanical edits and config, `medium` for ordinary implementation, `high` for design-heavy, cross-cutting or hard-to-verify work, `xhigh` only when a phase already failed at `high`. A re-run after a failed check is raised to `high` by the daemon. |
| `**Quality:**` | `off` \| `standard` \| `strict` \| `auto` | How strictly the daemon's gates check this phase — its *effective quality level*, stamped when the run starts. It overrides the project's `quality.level` (`.claude/project.json`) for this one phase. An explicit project `standard` or `strict` is a **floor**: a row may raise a phase above it, never lower it — a lower row is ignored — except `off — operator`, the operator's own word, which the planner never writes. `auto` resolves to `strict` for a phase whose prior `## Forecast` `size_band` is L or XL and to `standard` otherwise. With no row and no `quality` block the level is `off` and the phase runs exactly as it did before quality levels existed. At `standard` and above: the `hollow` and `churn` test checks (see `**TDD:**`), frozen criteria, the `criterion_vague` and `out_of_scope_missing` lints, the Completion Report's **Decisions not in the doc** field and SC ↔ test traceability. At `strict` additionally: the independent test-writer stage when `**TDD:**` is `on`. The daemon-wide `SWARMERY_QUALITY_GATES=off` forces every phase to `off`. The text after the dash (`**Quality:** strict — <reason>`) is the reason. A value that is not a level is treated as absent. | Omit when the project's level fits. With no `quality` block the planner writes rows only after it asked the one quality question (a migration, auth, payments or data deletion), each citing that `D-n` (`**Quality:** strict — D-3 (migration)`); with `auto`, every phase carries a row (`**Quality:** standard — no risk signal`). |
| `**Resources:**` | `workers=<n>` and/or `mem=<n>[m\|g]`, space-separated (`mem` in MB, `g` = GB × 1024) | The share of the pool this phase's run reserves instead of its kind's profile; a key left out takes the profile's value. Outside the daemon's bounds the run is refused before it starts, naming the doc, the value and the range — never reduced to fit. A row that does not parse is linted `phase_resources_invalid`. | Omit — the profile applies; add it only for a phase that runs a repository-wide gate or one that runs no tests. |

### The header's `**Branch:**` is informational

`**Branch:**` in the phase header is a note for people — the branch a person
would use running the phase by hand. Land never pushes the header branch: a
daemon run commits on its run branch `swarm/phase-<id>`, and landing pushes
and opens the pull request for only that branch; the merge happens on the host. Three reasons:

- The header branch may not exist, or may belong to other work — pushing to it
  would write into someone else's branch.
- The run's commits live on `swarm/phase-<id>`; landing them under another name
  would mean a rename or a force-push, and landing never forces or renames.
- The landing poll, pull-request discovery and the dashboard's branch-to-phase
  mapping are all keyed on the run branch.

When the two differ, the Review tab shows a warning; nothing else changes. So
no criterion names a branch — a `[LAND]` criterion says "the phase's PR is
merged into main", never which branch the PR comes from.

### Criterion classes

An acceptance criterion may start with a class marker that says who closes it.
The marker is upper-case, sits right after `- [ ] ` and is followed by a space;
anywhere else in the label — or inside a fenced block — it is ordinary text.
Unmarked criteria belong to the executor.

| Marker | Who closes it | Example |
|---|---|---|
| `[LAND]` | Landing the work: a push, a pull request, a merge. Names no branch (see "The header's `**Branch:**` is informational"). | `- [ ] [LAND] phase PR merged into main` (Ukrainian plan: `- [ ] [LAND] PR фази злито в main`) |
| `[MANUAL]` | A human only: a production check, a console action, a manual look. | `- [ ] [MANUAL] line-item totals checked by hand in the production console` |

Two rules decide the class while the plan is written, because a stop the plan
prevents is the cheapest one:

- **Operator inputs.** A criterion that needs something only the operator has —
  production or console access, credentials, a paid or billable run, files the
  operator supplies, a physical device, a visual check against a private
  design — is `[MANUAL]`, or lives in its own operator phase whose criteria are
  all `[MANUAL]` and which later phases depend on. Never an unmarked criterion:
  the run cannot close it and stops (lint `criterion_operator_unmarked`).
- **Landing words.** Any criterion about a push, a pull request, CI on the pull
  request or a merge is `[LAND]` (lint `criterion_operator_unmarked`).

How the daemon treats them:

- **Effective total at settle.** A phase run is measured against every
  criterion except the open `[LAND]` and `[MANUAL]` ones. The continuation
  message lists only the executable criteria, and the phase prompt tells the
  executor that classed criteria are not its to tick or perform.
- **Done + landing ready.** A run whose only open criteria are `[LAND]` ends
  `done`, with the detail "N [LAND] criteria left for landing", and the phase
  shows `landing: ready`.
- **409 `manual-only`.** Starting a run on a phase whose only open criteria are
  `[MANUAL]` is refused with HTTP 409 code `manual-only`; there is nothing for a
  run to do.
- **Needs you `manual_phase`.** The same phase is listed in Needs you as a
  "Manual check" item that links to its Criteria tab.
- **Needs you `awaiting_merge`.** A phase whose only open criteria are `[LAND]`
  and whose landing is ready, pushed or has a pull request open is listed in
  Needs you as an "awaiting merge" item that links to its Review tab (and to the
  pull request once one is open).
- **Who ticks `[LAND]`.** When a phase is landed through the Review tab, the
  daemon ticks its `[LAND]` criteria the moment the pull request turns merged. A
  pull request for the phase's run branch `swarm/phase-<id>` opened outside the
  platform is found too — by the background landing poll (at most 5 phases per
  10-minute tick, each asked about at most once an hour) or at once by the
  Review tab's "Find PR" / "Find MR" button — and from then on is tracked and
  ticked the same way. A pull request from any other branch is not tracked:
  its `[LAND]` criteria stay for the operator to tick by hand. `[MANUAL]`
  criteria are always ticked by hand.
- **The phase gate is unchanged.** Classed criteria stay in the phase's total,
  so the phase becomes complete only after the merge and the manual check are
  ticked.

The Plans Criteria tab flags unmarked, unticked criteria whose wording looks
like landing or manual work — any whole word of
`push|pull request|pr|merge|gh pr|прод|production|console|вручну|manually|по руках`,
case-insensitive — and offers a one-click "Mark [LAND]" /
"Mark [MANUAL]" that writes the marker into the doc. The flag is a hint and
blocks nothing.

The manifest sets `manual_legs: true` for any phase whose doc carries a
`[MANUAL]` marker.

### Engine guarantees: spike every mode

A spike criterion that promises a person sees something — a permission dialog,
a prompt, a notice — is measured on a matrix, not in one run. Its axes are the
permission mode (default / acceptEdits / plan / auto / dontAsk /
bypassPermissions) × the surface (`-p` / interactive). A guarantee observed in
default mode says nothing about auto mode, where the engine can settle an `ask`
without showing anything. Copy `templates/spike-matrix.md` (project
`.claude/templates/` first, then the plugin's), fill one row per cell with an
observed verdict and an evidence file, and let the plan promise only what the
matrix shows. A cell left `not measured` is named in the plan as a gap.

### Engine-boundary phases: live check before [LAND]

A phase that changes a path crossing a process boundary the engine owns — hooks,
mods, IPC between sessions — carries an **executable** live-check criterion,
ordered before its `[LAND]` criterion. The check runs on an isolated dev
environment (its own port, scratch database and workspace root, plugins loaded
with `--plugin-dir`, options passed with `--settings`), never on the live control
plane or the operator's settings. It is not a post-merge `[MANUAL]` item: unit
tests and review do not see what the engine does to a message between two
sessions, and a bug found after the merge costs a second PR.

```markdown
- [ ] live check on the dev environment: session A sends, session B receives, the pair correlates (evidence under `### Live check <date>`)
- [ ] [LAND] phase PR merged into main
```

### Live-check evidence: tick + append immediately

After each live check, tick its criterion and append the evidence — commands,
observed output, verdict — under `### Live check <date>` in the phase doc,
before starting the next check. Scratch files are a backup, not the record: an
executor that dies between checks leaves evidence only where it already wrote
it. A live-check prompt carries this rule next to its TICK CONTRACT.

### Settings-file criteria cite the read channel

Any criterion that names a settings file — `settings.json`,
`settings.local.json`, `.claude.json`, managed settings, a `--settings` file —
cites `resources/config-channels.md` and the fact it relies on (G1 for
`pluginConfigs`, G2 for `${VAR}` substitution, G3 for an `env` block). The engine
reads plugin options only from user settings and `--settings`; a criterion that
puts them in a project's `settings.json` or `settings.local.json` cannot pass.

### Migrations: number at landing

A plan names a migration `NNNN_<name>.sql` but does not fix `NNNN`. The number is
allocated when the branch is rebased for landing: the next number above the
highest on the default branch at that moment. A number picked at write time
collides with whatever lands first while the branch is open, and every collision
costs a renumber commit.

### New agents and skills: extend first

Before a phase proposes a new agent or a new skill, its doc names the existing
skill the work extends instead — or says in one sentence why none fits. Put it in
`## Implementation Details` as one line, so a grep can find it:

```markdown
**Extends:** workspace-plans — the new check is one more section of the format, not a new skill.
**Extends:** none — no installed skill touches billing exports; closest is pdf-export, which only renders.
```

Pick the candidate from the dashboard's System → Insights → Skill audit: its
weekly report ends with "Before a new agent, extend one of these", and its
similar-description pairs show where two skills already overlap. A roster that
adds before it extends grows back to dozens of agents nobody calls — every new
agent or skill costs trigger recall for all the others. A phase that adds
neither needs no `**Extends:**` line.

## `## In plain words`

Every plan README (directly under the H1) and every phase doc (directly after
the header rows, before `## Goal`) opens with this section. The rest of the doc
is written for the executor; this one is written for a person who did not
write the plan and does not know the codebase — the operator skimming the
Plans page. The dashboard shows it verbatim on its "In plain words" tab, and
generates a retelling with a model only when the section is missing or empty.

- **Phase doc:** what the phase is for and why it is needed (the problem or
  gap it closes), what will be different once it is done — in terms of what a
  user or the team gets — and, when it matters, what it unblocks.
- **README:** what the plan is about and why it exists, what will be different
  when it is all done, how the work is split in one or two sentences, and the
  main risk if there is one.
- 3–6 sentences of prose (a short bullet list is fine). No file paths, code,
  function names, SC ids or phase numbers; explain an unavoidable technical
  term in a few words. Say only what the doc supports.
- Write it in the language the operator wrote the request in. The heading
  itself stays `## In plain words` — the dashboard matches it by name.
- A revision that changes what a phase does rewrites this section too; a
  stale plain-words section misleads exactly the reader it exists for.

## plan/manifest.json

Machine-readable DAG the run-plan skill executes without parsing markdown.
Mirrors the sequencing table exactly — if they disagree, the manifest is
wrong. Must pass `python3 -m json.tool`.

```json
{
  "task": "<slug>",
  "source": "planner",
  "planner": "planner",
  "phases": [
    { "id": 1, "file": "phase-1-<slug>.md", "title": "…",
      "repos": ["<repo>"], "depends_on": [], "parallel_group": null,
      "kind": "implementation", "manual_legs": false }
  ]
}
```

`manual_legs: true` wherever a phase doc contains `[MANUAL]` markers.

## plan/spec.md (optional, recommended for larger work)

The WHAT/WHY: short problem statement, user stories, and an
`## Acceptance criteria` section whose items are shaped exactly
`- [ ] **SC-1** — <criterion>` (stable SC-n ids, one behavior each). When
spec.md exists, every phase doc MUST carry a `**Covers:** SC-…` line; every
SC id must be covered by ≥1 phase and no phase may cover an undeclared id —
the platform lints coverage.

**SC tags — tests that prove a criterion.** A test file mentions the criterion
id it proves — in a comment or a test name, spelled exactly `SC-<n>` (upper
case; `sc-3` in prose is not a tag). At effective quality `standard` and above,
once a phase's run finishes, the daemon traces each id its `**Covers:**` row
names and the Spec tab shows a state per criterion: `verified` — a test in the
run's red commit (the test-first check's first commit) carries the tag and the
check passed; `partial` — a tagged test exists but nothing proved it test-first
(`**TDD:** off`, or a verdict other than pass); `none` — no test carries the
tag. A later phase upgrades a criterion's state and never downgrades it. At
`off` nothing is traced and the Spec tab is unchanged.

## `spec.md` structure: US / FR / SC

The staged wizard (see "Three stages" below) writes spec.md in this shape; a
hand-written spec may use it too. The `## Acceptance criteria` lines above stay
the part the platform parses.

```markdown
# Spec — <title>

## Problem
## User stories
### US-1 (P1) — <title>
**Independent test:** <how this story is checked on its own>
- Given <state>, when <action>, then <outcome>.
## Requirements
- **FR-1** — <requirement, testable>
## Non-goals
## Acceptance criteria
- [ ] **SC-1** — <criterion> (FR-1[, FR-2])
```

`FR-n` is a requirement: what the system must do. `SC-n` is a criterion: the
measurable behavior the phases cover (`**Covers:**`) and the tests trace (SC
tags) — each one names the `FR-n` it proves. Priorities run `P1`, `P2`, `P3`, …;
every story is testable on its own. The spec carries no implementation detail:
the technical plan stays in `README.md`.

`checklists/requirements.md` is the spec's self-check, one checkbox per check —
no implementation detail in the spec; every `FR-n` testable; every `SC-n`
measurable and naming its `FR-n`; every story testable on its own; no
`NEEDS CLARIFICATION` marker left. The planner ticks a box only for a check it
actually made.

## `research.md`

What the planner learned before deciding — the record of the options a plan
did NOT take:

```markdown
# Research — <title>

## Findings
- <fact about the repository> (`<path>`)

## Decision D-1 — <title>
**Decision:** <what was chosen>
**Rationale:** <why>
**Alternatives considered:** <each rejected option, and why it lost>

## Resolved unknowns
- <question> → <answer>

## Not verified
- <what could not be checked, and what would check it>
```

One `## Decision D-n` block per interview decision, numbered like the
README's `## Decisions`.

## Optional artifacts

Written only when the plan needs them; the README's `## Artifacts` section has
one line for each, `written` or `not needed — <reason>`:

```markdown
## Artifacts
- data-model.md — written
- contracts/ — not needed — no external interface changes
- quickstart.md — written
```

- `data-model.md` — entities, their fields, the relations between them and
  their state transitions.
- `contracts/<name>.md` — one file per external interface: a route, a schema,
  a file format.
- `quickstart.md` — the steps that check the result by hand.

## `## Constitution check`

A README section: when the project repo has `specs/constitution.md`, one line
per article — `- <article> — дотримано` (complies) or
`- <article> — відхилення — <обґрунтування>` (a deviation, with its
justification). Without that file the section is the single line
`no constitution`.

## Three stages

With `SWARMERY_PLANNING_STAGES` on (the default) the dashboard's planning
wizard writes a plan in three stages and stops after each one for the operator
to approve it (the next stage starts) or return it with a remark (the same
stage is rewritten). Each stage writes only its own files:

| Stage | Files | Closing line |
|---|---|---|
| `spec` | `research.md`, `spec.md`, `checklists/requirements.md` | `STAGE SAVED: spec <abs dir>` |
| `plan` | `README.md` (with `## Constitution check` and `## Artifacts`), and `data-model.md`, `contracts/`, `quickstart.md` when needed | `STAGE SAVED: plan <abs dir>` |
| `phases` | `phase-N-<slug>.md`, `manifest.json`; in `README.md` only the sequencing table | `PLAN SAVED: <abs dir>` |

A returned stage rewrites only that stage's files; a remark that can only be
met by changing an earlier stage's file changes nothing — the planner says so
and closes the stage with the same line. With the setting off the wizard
writes the whole plan in one turn, as before; a planner asked for the whole
plan at once writes the three stages' files in this order.

At each stop the operator has three moves: approve the stage, fix a file in
place in the wizard's file view and then approve, or return the stage with a
remark that may quote lines of its files — the planner then rewrites that
stage's files around the remark.

## Plan states, document modes and the record branch

With `SWARMERY_PLAN_BRANCH_MODE` on (the default) the daemon tells three plan
states apart, from the host's refs as it last fetched them — never from the
branch the operator's checkout has checked out:

| State | Meaning | Read from | Phases |
|---|---|---|---|
| `local` | Only on this machine: the wizard's draft in the checkout, or a dir git ignores (always local). A repository without an origin keeps every plan local. | the checkout's `specs/NNN-<slug>/` | run, `lend` mode |
| `pr-open` | Sent for review: branch `plan/NNN-<slug>` holds one commit with the plan on top of the default branch, and its PR is open. | that branch's working copy | refused (`plan-unmerged`) |
| `merged` | `specs/NNN-<slug>/README.md` is in the default branch. | the daemon's mirror of the default branch | run, `branch` or `lend` mode |

Approving the wizard's last stage can send a local plan for review; when the
default branch took its number meanwhile, the plan moves to the next free
number and keeps its old id as an alias. A closed PR returns the plan to
`local`.

**Document modes.** A phase run holds its document in one of two modes, chosen
when it starts:

- `branch` — the plan is `merged` and the phase runs in the repository that
  holds it. The document is a tracked file of the run's worktree,
  `specs/NNN-<slug>/phase-N-<slug>.md`; the executor edits it in place, the
  daemon commits whatever the executor left uncommitted, and the dashboard
  reads the run's worktree, then the run's branch, until the phase's PR lands.
  Ticks and the Completion Report are part of the phase's PR.
- `lend` — every other phase: a `local` plan's phase, or a `merged` plan's
  phase that runs in another repository. The document is copied into the
  worktree and copied back after the run (see "Edits made to a lent doc during
  a run"); a merged plan's copy comes back into its record overlay, because
  the mirror is read-only.

**Edits outside a run.** Nobody writes a `merged` plan straight into the
default branch. An edit on the dashboard, an applied revision, a `[LAND]` tick
when the phase's PR merges, and the operator's answer to a phase decision go:

- onto the phase's run branch, as one commit touching the document alone,
  when the edit is a decision answer for a phase whose run branch is in the
  plans repository;
- otherwise into the plan's overlay under `<service-root>/plan-record/<id>/`,
  which the daemon carries into the record branch `plan/NNN-<slug>-record` —
  cut from the default branch, one PR for all of the plan's pending edits —
  a few minutes after the last edit (`SWARMERY_PLAN_RECORD_FLUSH_SECONDS`) or
  at once from the plan header's button. A record branch whose PR closed
  unmerged is not reused (`…-record-2`).

A phase whose document has an edit the default branch does not have yet does
not start (`plan-record-unmerged`): merge the record PR first. A `pr-open`
plan's edits are committed onto its own `plan/NNN-<slug>` branch instead; a
`local` plan's are written in place.

## `## Decisions` (README, whenever the plan rests on answered or open questions)

One line per decision, in the order the questions were asked, numbered `D-1`,
`D-2`, … — the plan's stable decision ids:

```
- **D-3** (expensive, undecided) — Which store backs the cache? → undecided (reason: a data migration to undo)
```

The tuple is `(<cheap|expensive>, <decided|recommended|undecided>)`: the cost of
reversing the decision later, then its state. Answered → `decided` with the
answer; unanswered and cheap → `recommended`, the answer being the planner's pick
followed by `(без відповіді, рекомендований)`; unanswered and expensive →
`undecided`, answer `undecided`. `(reason: …)` is optional. A phase doc that
builds on a decision declares it in its header block —
`**Depends on decisions:** D-1, D-3` — and the platform refuses to start that
phase while a listed decision is undecided and expensive. Plans without the
section are unaffected.

What a listed decision does to the phase:

| State of the listed decision | The phase |
|---|---|
| `decided` | runs; the answer is part of the plan |
| `recommended` (cheap, skipped) | runs on the planner's pick; the run prompt lists it as `D-n (recommended, no operator answer): <question> → <pick>`, so the executor knows it builds on a default |
| `undecided` (expensive, skipped) | is held: the run gate refuses with `decision-undecided: D-n (<question>)`, and the hold links the planning turn that asked it ("decide now") |

A phase doc carries its own `## Decisions` too, written by the platform, never
by the planner: one line per stop the operator answered for that phase (see
"`kind: stop`" below).

## `## Forecast` (optional, in a phase doc, before `## Completion Report`)

A small prediction the platform stores and later scores. It is DATA, never a
gate: no run is refused and no phase is incomplete for diverging from one, or
for lacking one. A block the platform cannot read is a lint on a plan that
still ingests.

````markdown
## Forecast

```yaml
kind: prior            # prior (planner) | posterior (executor)
written_at: 2026-09-23T10:12:00Z
areas: [internal/ingest, internal/cost]                    # REQUIRED
files: [internal/ingest/record.go, config/pricing.json]    # optional, globs ok
size_band: M           # XS <20 lines | S <100 | M <400 | L <1500 | XL
duration_band: 30-90m  # <30m | 30-90m | 90m-4h | >4h
outcome: done          # done | partial | blocked
risks: ["migration touches turns table", "recost path diverges"]
confidence: 0.7        # 0..1, how sure the whole forecast holds
```
````

A doc may carry both a prior and a posterior — two fenced blocks in one
section, told apart by `kind`. The planner writes the prior. The executor
writes the posterior **after it has read the code the phase touches and before
its first edit** — that is the last moment at which it is still a prediction.
It is a prediction, not a limit: do whatever the phase actually needs. When the
work turns out different, the Completion Report carries a short "Where reality
diverged" paragraph saying how and why.

Linted (shown on the phase, never enforced): an unrecognized `kind`,
`size_band`, `duration_band` or `outcome`; a `confidence` that is not a number
in 0..1; a forecast with no `areas`; a posterior with no prior to score
against.

**Post hoc.** A forecast is flagged post hoc when it cannot have been a
prediction, and post-hoc forecasts are excluded from calibration. Two
independent observations set the flag, and the phase shows which one did:

| Reason | Applies to | Evidence |
|---|---|---|
| `report-filled` | prior | The doc's `## Completion Report` was already filled when the prior appeared. |
| `after-first-edit` | posterior | The run's transcript shows the posterior was written to the doc after the run's first change to some other file. |

Neither is a gate. A post-hoc forecast still ingests, still renders, and still
lets its phase run; the only consequence is that the learning loop does not
score it.

## `## Risks` (in every phase doc, written by the planner)

The phase-specific risks, opening with the phase's blast radius — who calls
what the phase changes — as one line:

```markdown
## Risks

- Blast radius: <N> callers in <pkgs> — <file:line, …> (sources: rg, serena)
```

The planner computes it before writing the section, from the phase's Forecast
`files`, with the procedure in `resources/blast-radius.md` (the `/impact`
chain's shell equivalents, Serena when lsp-pack is enabled, a display cap of
20 callers, `Blast radius: not computed — <reason>` when the chain cannot run).
The daemon's reviewer brief repeats the line so the reviewer's `kind: review`
block can list the call sites it read in `checked_callers`.

Linted (shown on the phase, never enforced): `blast_radius_missing` — a
Forecast that lists `files` in a doc with no `Blast radius:` line in its own
text. A line quoted inside a fenced block does not count; a line under another
section (`## Notes`) does.

## `## Guard` (in every phase doc, written by the planner)

What the phase run must not touch, and when it must stop and report instead of
carrying on. One `kind: guard` yaml block; the platform parses it and a later
guard stage enforces it, so — unlike a forecast — a block that exists but cannot
be read is reported as **unparsable**, not as absent.

````markdown
## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "**/*_test.go"
  - "**/*.test.ts"
  - "**/*.test.tsx"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```
````

- **Globs name files, never directories.** `scripts/tests/**/*`, not
  `scripts/tests/**` or `scripts/tests/`; `**` matches zero or more directories.
  A glob that ends in `/` or `/**` still parses, with a warning.
- **Quote every glob.** A yaml value that starts with `*` is an alias, so an
  unquoted `- **/*_test.go` makes the whole block unparsable.
- The defaults above protect CI workflows, hook manifests and tests. A phase
  that must edit a protected file (it writes or fixes tests) removes or narrows
  that glob, lists the files it will edit, and says why in `## Notes`.
- **The guard never protects the phase's own files.** `protected_paths` never
  cover a file the phase lists under Files to Create / Files to Modify or in its
  Forecast `files:` (lint `guard_protects_own_files`). A glob that does stops
  the run on its first planned edit.
- **The final phase may write `plan/SUMMARY.md` from a daemon run: the guard
  lends it.** The executor writes `.swarmery/plan/SUMMARY.md` in its worktree
  with Write or Edit (never Bash), and the daemon copies it into the plan
  directory after the run, keeping any earlier `SUMMARY.md` beside it as
  `SUMMARY.md.bak-<unix>`.
- `stop_if` keeps the four defaults; add phase-specific conditions after them.
  The run prompt lists `stop_if` verbatim. Each default is one stop trigger
  from a closed set — `out-of-scope change` → `out-of-scope`,
  `protected path` → `protected-path`, `access or login error` →
  `access-error`, `criterion impossible` → `criterion-impossible` — and a
  phase-specific condition is raised under the closest of the four. The set
  stays short by design; never add a trigger.
- Both keys are required; an empty list is written `[]`. Unknown keys are
  ignored.
- An `allow:` list is the daemon's, not the planner's: when a run touches a
  protected path, the operator's *allow (add to scope)* answer appends those
  paths under `allow:`, and the next run may edit them. Never write it in a plan.

## `kind: stop` (the executor's final reply, never the plan)

When a `stop_if` condition fires, the executor stops instead of working around
it: its final reply carries one fenced `kind: stop` yaml block and ends
`PHASE BLOCKED: <trigger>`. The platform reads the LAST such block of the
reply and turns it into a decision the operator answers from the dashboard.

````markdown
```yaml
kind: stop
trigger: protected-path      # out-of-scope | protected-path | access-error | criterion-impossible
reason: the fix needs pkg/orders/line_items_test.go, which the guard protects
paths:                       # optional; protected-path only — the files it needs
  - pkg/orders/line_items_test.go
options:                     # exactly two
  - id: allow-add-to-scope
    label: Let me edit the test
    consequence: the test changes with the code it covers
  - id: keep-test
    label: Leave the test alone
    consequence: the line-items criterion stays open
```
````

- **Exactly two options**, each with `id`, `label` and `consequence`. An id is
  a bare token: lower-case letters and digits, then `.`, `_` or `-`, at most
  64 characters. Never offer `other`: the operator can always answer in their
  own words, recorded as option `other` with their text.
- On a `protected-path` stop, the option that lets the run edit `paths` has the
  id `allow-add-to-scope`. The ids `allow-add-to-scope` and `reject` belong to
  the guard: the platform shows its own label and consequence for them,
  whatever the block says.
- **`paths` are vetted, never copied.** An entry survives only as a literal,
  repo-relative FILE: no glob characters (`* ? [ ] { }`, no `+(` `@(` `!(`), no
  `..` segment, no leading `/`, no backslash, no surrounding whitespace, nothing
  unprintable or invisible (control, zero-width or bidi characters), not a
  directory in the worktree and not the parent of another path in play,
  nothing under `.swarmery`, and matched by one of the guard's
  `protected_paths` globs. The same vetting applies to every path the platform
  itself would offer: the names of the protected files the run changed and the
  paths in `.swarmery/guard.log`. The operator is shown the exact list that
  survived, and choosing `allow-add-to-scope` appends that list, and nothing
  else, to the guard block's `allow:` list. A path in `allow:` without glob
  characters releases exactly that one file, never what lies under it.
- A slip is shown, never swallowed. A block can raise six flags, and each one
  still raises the decision with the flag beside it:
  - `stop_trigger_unknown`: a trigger outside the set.
  - `stop_options_count`: other than two options.
  - `stop_reason_missing`: no reason.
  - `stop_option_invalid`: an option with no id, an id that is not a bare
    token, a repeated id, or one of the daemon's ids `other` and
    `access-restored`; it is renamed `option-<n>`.
  - `stop_paths_rejected`: vetting dropped one or more `paths` (or one of the
    run's own changed or refused paths); the dropped entries are never offered.
  - `stop_needs_invalid`: vetting dropped one or more `needs` entries, or the
    block carried `needs` under a trigger other than `access-error`.

  A reply with no block is a plain `PHASE BLOCKED:`.
- When the run's guard check flagged it (it changed a protected file, or the
  guard refused one of its calls), the decision also offers the guard's
  `allow-add-to-scope` and `reject` choices, whatever the trigger.

The answer is appended under the phase doc's `## Decisions`, shaped exactly:

```
- **D-n** (stop: <trigger>) — <reason> → <option id | other: text>
```

A note the operator adds to a chosen option follows its id after ` — `. The
doc then differs from the blocked run's, so the blocked-run cooldown lets
the phase run again, and the re-run's prompt carries
`Decision D-n: <answer>`. The re-run continues on the phase's own branch, so
the stop's partial work survives, except when the guard check flagged the
stopped run. Then it continues only after an `allow-add-to-scope` answer. Any
other answer leaves the protected edits unaccepted, and the branch is refused
as dirty instead of built on.

### `needs:` on an `access-error` stop

A stop for missing access (an expired SSO session, a production database the
sandbox cannot reach, a change in another repository that has not merged) also
lists what a HUMAN has to do before a re-run can get further. The executor never
asks for credentials and never proposes a workaround: the operator acts, and the
next run's prompt says what changed.

````markdown
```yaml
kind: stop
trigger: access-error
reason: the SSO session expired and the orders database is not reachable from the sandbox
needs:                       # access-error only; at most 8
  - kind: login
    label: SSO login for the orders account
    command: <cli> sso login --profile orders   # optional, login only
  - kind: operator-check
    label: Confirm max_connections and the engine version on the orders database
  - kind: external
    label: The client-flags change request must merge first
    ref: https://<code-host>/<owner>/<repo>/pull/114
options:
  - id: wait-for-access
    label: I will restore the access
    consequence: the next run repeats the checks with the access in place
  - id: drop-checks
    label: Skip these checks
    consequence: the four criteria stay open
```
````

- `kind` is one of `login`, `operator-check`, `external`; `label` is required.
  `command` is allowed on `login` only: one line, at most 300 characters,
  nothing unprintable or invisible. `ref` is required on `external` and must be
  an `https://` URL; no other kind carries one. An entry that fails is dropped
  and the block is flagged `stop_needs_invalid`.
- The platform NEVER runs `command`: it is text the operator runs themself.
- While a need is open the phase's state is `access-missing` and its next
  action `restore-access`, listing the needs. The operator marks each one done
  (`POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/needs/{index}`,
  body `{"note": "…"}`); an `operator-check` needs a note saying what they saw.
  An `external` need whose `ref` is a change request on the project's configured
  code host is marked done by the platform once that change request merges.
- The mark that closes the last need answers the stop with the daemon's own id
  `access-restored`, which an executor can never offer:

  ```
  - **D-n** (stop: access-error) — <reason> → access-restored: login «…» done; check «…»: <note>; external «…» merged
  ```

  Nothing starts on its own: retry becomes the phase's next action, and the
  re-run's prompt carries that line as `Decision D-n: …`. The operator can still
  answer the stop with one of its options instead.
- An `access-error` stop without `needs` stays an ordinary decision.

## `## Review` (appended per review round, never by the planner)

Both review engines — the daemon's headless reviewer and `run-plan`'s
orchestrator — record each review round as one `kind: review` block under
`## Review`, immediately before `## Completion Report` (D42: one block per
round, earlier rounds are never rewritten). The reviewer emits the block right
before its `VERDICT:` line; the engine copies it into the doc.

````markdown
## Review

```yaml
kind: review
round: 1                 # 1, 2, … per fix round; plan for the plan-branch review
verdict: FAIL            # PASS | FAIL | INCONCLUSIVE — the same word as VERDICT:
complete: true           # false when the review stopped before covering its scope
scope_left: []           # with complete: false — what was not read
findings:
  - id: R1-1             # R<round>-<n>; stable, a later round's resolves cites it
    type: silent-failure # correctness | silent-failure | contract | plan-conformance | quality | spec
    file: src/lib/export/writer.ts
    line: 84
    criterion: "upload failure is reported"   # the criterion it breaks, if any
    test_caught: false   # an existing test fails because of it
    evidence: "catch {} swallows the putObject error"
    note: "fail the upload in a test: the handler still returns 200"
resolves: []             # ids from earlier rounds this round confirms fixed
ids: []                  # - {id: <symbol/key the change relies on>, evidence: <file:line | missing>}
drift: []                # - {criterion: <ticked but not true>, file: <path>, note: <why>}
checked_callers: []      # call sites read for a changed signature (file:line)
implicit_decisions: []   # quality ≥ standard: - {what: <observable behaviour the doc does not state>, file: <path>, line: <n>}
```
````

`round` and `verdict` are required — without either the block is unparsable.
`complete` defaults to `true`; every list may be `[]`.

`implicit_decisions` is asked for only when the phase's effective quality level
is `standard` or above: every behaviour the change fixes that the phase document
does not state (an edge case, error handling, a data shape, a default value, an
ordering, concurrency, a migration choice), observable by a user or a caller, at
most 10 items, each `{what, file, line}`. They are not findings and never change
the verdict; a malformed item is dropped, never makes the block unparsable. The
daemon matches them against the executor's `**Decisions not in the doc**` lines
(same file, lines at most 10 apart) and shows the unmatched ones as undeclared
on the Review tab and on the phase's land card in Needs you — advice, never a
hold.

A finding's `type` is one of the five lenses or `spec`: the phase document
itself is wrong — a criterion is unfalsifiable, contradicts another criterion or
the Goal, or cannot be met inside the phase's scope. When every finding of a
FAIL is `spec` and the phase's effective quality level is `standard` or above,
the daemon starts no fix round: it hands the phase to the operator, who revises
the doc. A mixed FAIL takes the usual fix round. The reviewer is shown the plan
README's `## Decisions` as decided: a `spec` finding may say a criterion
contradicts a `D-n`, never re-open the `D-n` itself. The latest round is the
highest number, and `plan` sorts after every number. A subagent reviewer that
was resumed after hitting its turn limit records `complete: false` even when
its second turn finished.

**What the reviewer is shown.** Both engines brief the reviewer blind. A
round-1 review, and any repeat the operator asks for, gets the phase document
without its `## Completion Report`, without the executor's `kind: posterior`
forecast and without earlier `## Review` rounds — never the executor's final
message or another reviewer's verdict. The ticks stay: they are the executor's
claims, and checking them is the reviewer's job. Round 2 is the deliberate
exception: it exists to carry round 1's open findings. The absence of those
sections from a brief is not a finding.

## `## Attempts` (daemon-written on a relaunch, never by hand)

When the operator answers a phase decision with a clean relaunch — the
test-first `relaunch`, or `raise-quality` — the daemon discards the run branch
and starts the phase again. Before it deletes anything it archives the branch
tip as the local ref `refs/swarmery/attempts/phase-<id>/<n>` (never pushed) and
appends one entry to the phase doc's `## Attempts` section, created right
before `## Forecast` (or before `## Completion Report` when there is no
Forecast), so `## Completion Report` stays the last section:

```markdown
## Attempts

### Attempt 1 — 2026-12-10T08:00:00Z
- Outcome: test-first fail — check tests-only, class history
- Decision: D-4 answered `relaunch from a clean branch` by operator
- Commits: `refs/swarmery/attempts/phase-7/1` @ 0123456789ab (base ba5eba5eba5e)
- Criteria unticked: 2
- Previous Completion Report:
  > what the attempt's executor wrote, each line quoted
```

`Commits: none (branch already gone)` when there was no branch left to archive.
The attempt's Completion Report moves into its entry and the stub is left
empty for the fresh run. Entries are append-only; earlier ones are never
edited. The section is inert: a `- [x]` line inside it is history, never a
criterion — progress counts, the criteria lists and the phase lints skip it.
A planner never writes it, and an executor leaves it as it is.

## Verification hooks for planners

- `test -s` on README.md, manifest.json, and every phase file.
- `python3 -m json.tool plan/manifest.json` exits 0.
- Final chat message: `Plan written: {path} | {N} phases, {L} total lines`.
