# Plans and the board

Everything that happens before and around a run lives in one place: **Plans**. It
belongs to a project — under *All projects* the sidebar row opens the project you
visited last — and it has four tabs:

| Tab | What it is for |
|---|---|
| **New plan** | Planning Mode: a short interview that turns an idea into phase documents |
| **Plans** | Every plan in the project, its phases, progress and runs |
| **Board** | Single cards — work small enough not to need a plan — and the dispatcher that runs them |
| **Playbooks** | The recipes a dispatched card runs under |

The tab lives in `?tab=` (`/p/<slug>/plans?tab=board`), so a link lands on a
specific tab. The old `/board`, `/planning` and `/playbooks` addresses still work —
they redirect onto the matching tab.

Some work does not fit on one card. A plan is the shape swarmery gives that work: a
dependency graph over phase documents, and a run engine that executes them and reads
progress back from the documents themselves. Work that *does* fit on one card goes
through the board instead.

```figure plan-dag
```

## From idea to plan

**New plan** is Planning Mode — a durable, database-backed wizard, not a chat you
must not close. Its state lives in the daemon's SQLite tables, so refreshing the
page, losing the tab or restarting your browser does not lose the interview.

A planning session moves through a small closed set of states:

| State | Meaning |
|---|---|
| `generating` | The planner is thinking — producing the next question, or the plan itself |
| `awaiting_answer` | A question is on screen, waiting for you |
| `proceeding` | You ended the interview; a stage of the plan is being written |
| `awaiting_review` | A stage is written and stops for you |
| `done` | The plan is on disk; the session records where |
| `failed` / `cancelled` | The planner errored, or you stopped it |

The interview comes first: multiple-choice questions, one at a time, each answer
narrowing the design. When you end it, the planner writes the plan in **three
stages**, and stops after each one:

1. **`spec`** — `research.md` (what it learned and the decisions it took),
   `spec.md` (what the plan must achieve, as `SC-n` criteria) and
   `checklists/requirements.md` (the spec's self-check).
2. **`plan`** — `README.md` (architecture decisions, the constitution check, risks,
   definition of done) and, when the plan needs them, `data-model.md`,
   `contracts/` and `quickstart.md`.
3. **`phases`** — the phase documents, `manifest.json`, and the sequencing table in
   the README.

At each stop the stage's files are open in the wizard's file view, and you have
three moves: **approve** it (the next stage starts; approving `phases` finishes the
plan), **fix a file** in place and then approve, or **return** it with a remark —
quote the lines you mean straight from the file, and the same stage is rewritten
around your remark. A stage only ever rewrites its own files. With
`SWARMERY_PLANNING_STAGES` off the wizard writes the whole plan in one turn instead.
The planner is instructed to write no code and create no branches — that is an
instruction it follows, though, not a sandbox that constrains it.

### The critic at the `plan` stop

The first time the `plan` stage stops for review, a second session starts on its
own: a critic that did not write the plan and was told nothing about the
interview. It reads every file in the plan dir and the code the plan cites, in the
project's checkout, with read tools only — no Bash, no writes — and answers what is
weakest. Its card, **What is weakest**, sits on the review page beside the files:
at most five points, each with what is wrong, evidence as `file:line`, the cost of
leaving it, the change it proposes and a confidence.

- **It misses things.** A short list is not a clean bill of health. The card ends
  with **Not checked** — what the critic did not look at — and that line is part of
  the answer: silence about an area means nobody read it.
- **It blocks nothing.** Approve, return and editing a file work the same while it
  runs, after it failed, and with it switched off. Approving or returning the
  stage cancels a running critic, since its answer would be about text you have
  already decided on. A failed or timed-out critic is one line on the card, never
  a wizard error and never a "Needs you" item.
- **Sending points back.** Tick the points you agree with and return the stage
  (**Return with N points**), with or without a remark of your own; the server appends exactly the ticked
  points to your remark, and records which ones were taken. A rewritten `plan`
  stage starts no new critic — **Run again** does, whenever you want one.
- **A point about `spec.md`** (or `research.md`, `checklists/requirements.md`) has
  no checkbox: the `plan` stage may not rewrite an earlier stage's file. The point
  links to that file; fix it yourself in the Edit view.
- **Stale.** When the plan's files change after the critic started — a rewrite, or
  your own edit — the card says the critique is about an older text.

`SWARMERY_PLANNING_CRITIC` (on by default, applied without a restart) turns the
automatic start off; **Run again** works either way. The critic runs on the
reviewers' model. Whether it earns its tokens is measured by how many points
operators actually send back:

```bash
sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT count(*), sum(json_array_length(points)), sum(json_array_length(taken)) FROM planning_critiques WHERE status='done'"
```

— finished critiques, the points they named, and the points that were taken.

You do not have to start from a blank page. A board card's **Plan** action opens
Planning Mode with the card's title and prompt already in the box — and the
prefill parameter is consumed as it is used, so a later refresh does not silently
re-seed the form.

When the planner finishes it ends with `PLAN SAVED:` and the absolute path of the
plan directory. The daemon accepts that only if the path is a plan dir under the
project's `specs/`; anything else is treated as an unfinished run rather than a plan.

## Anatomy of a plan

Plans live in your project's repository, in `specs/NNN-<slug>/` — a flat dir directly
under `specs/`. When the project root is not a git repository, `plansRepo` in
`.claude/project.json` names the repository (relative to the project root) whose
`specs/` keeps them:

```
<project>/specs/NNN-<slug>/
├── README.md                  objective, decisions, constitution check, sequencing table, risks, definition of done
├── spec.md                    the WHAT/WHY with SC-n acceptance criteria
├── research.md                what the planner learned, one block per decision
├── checklists/requirements.md the spec's self-check
├── data-model.md · contracts/ · quickstart.md   only when the plan needs them
├── phase-1-<slug>.md
├── phase-2-<slug>.md
├── manifest.json              the phase graph the plan runner executes
└── SUMMARY.md                 written when the last phase lands
```

`NNN` is one past the largest number already taken — on disk, in the default branch,
or on an unmerged `plan/*` branch — and the wizard issues it; the slug carries no
date. The dir name is the plan's id. The start date and the archive flag are the row
`**Started:** YYYY-MM-DD · **Status:** active` directly under the README's H1:
archiving rewrites it to `archived`, and the folder never moves.

What is not a plan stays out of `specs/`: task dirs, sessions, logs, metrics and the
daemon's overlays are service data in the project's gitignored
`.swarmery/workspace/`. Plans written before plans moved into `specs/` are still
read from the old private workspace until you move them (see *Moving old plans*).

A plan dir only *appears* on the Plans tab once at least one phase has been indexed
from it. A dir containing nothing but a README shows up nowhere, which is usually the
explanation when a freshly written plan seems to be missing.

The `README.md` carries the sequencing table, and the daemon really does parse it.
It needs a **Doc** column and a **Phase** (name) column at minimum; a `#` column
sets the order and a `Depends on` column builds the graph from the phase numbers you
list there:

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Schema and migration | `phase-1-schema.md` | — |
| 2 | API endpoints | `phase-2-api.md` | — |
| 3 | UI screen | `phase-3-ui.md` | 1, 2 |

If a plan has no table at all, every `phase-*.md` becomes a phase in filename order —
and legacy `step-NN-*.md` documents are still read, so older plans keep working.

An optional `spec.md` states what the plan must achieve as `- [ ] **SC-n** — …`
checkboxes. When it is present, each phase header declares the criteria it covers in
a `**Covers:** SC-…` line, the plan gains a **Spec** tab, and the dashboard lints the
coverage.

> [!IMPORTANT]
> Every phase document must end with an empty `## Completion Report` section. The
> dashboard parses that exact heading out of the document and renders it as the
> phase's Report. A report written anywhere else — a `reports/` file, a chat
> message, the run log — is invisible there, and the phase shows "no summary of the
> work written" over work that actually shipped.

## Phase documents

A phase document is meant to be executable on its own: a header naming its repo and
dependencies, the design, a self-contained copy-paste agent prompt, and its
acceptance criteria as checkboxes.

Those checkboxes are not decoration. **Progress is derived from them** — the daemon
counts `- [ ]` versus `- [x]` lines in each phase document and rolls the totals up
into the plan's percentage. The markdown is the source of truth; the database is a
cache of what the markdown says.

That has one consequence worth internalising: work that is finished but unticked is
invisible, and a criterion ticked to "close out" a phase is a lie the whole system
then believes. You can tick a box straight from the Plans tab — it writes back to
the document.

Dependencies are enforced on the same evidence. A phase counts as satisfied when its
criteria are all ticked — never because a process happened to exit successfully.
(A legacy phase driven by a board card also counts once that card is done or
archived.)

> [!NOTE]
> The `Depends on` cell is read as a scan for bare numbers, so keep it to phase
> numbers. Prose like `2 (see ticket 11)` is read as depending on phases 2 *and* 11;
> a number matching no phase is discarded, but one that happens to match a real phase
> is not.

### Quality levels

How hard the daemon checks a phase's work is its **quality level**: `off`,
`standard` or `strict`. A project sets its default in `.claude/project.json`:

```json
{ "quality": { "level": "auto" } }
```

`auto` means `strict` for a phase forecast L or XL and `standard` for the rest.
A project with no `quality` block runs at `off` — exactly as it did before
quality levels existed. One phase can be raised with a `**Quality:**` header row
(`**Quality:** strict — D-3 (migration)`); an explicit project `standard` or
`strict` is a floor that a row cannot lower, except the operator's own
`off — operator`.

| At | What the daemon adds |
|---|---|
| `off` | Nothing. |
| `standard` | The test-first check also fails *hollow* tests (no asserts, skipped or filtered tests) and weakened or deleted old tests; criteria are frozen — the executor ticks them but cannot reword, add or delete them; the planning lints `criterion_vague` and `out_of_scope_missing`; the Completion Report must list **Decisions not in the doc**; and each spec criterion gets a test state on the Spec tab — `verified`, `partial` or `none` — from test files tagged `SC-n`. |
| `strict` | All of `standard`, and — for a phase with `**TDD:** on` — an independent test-writer commits the failing tests from the Goal and criteria before the executor starts, so the code's author never writes its own judge. |

When the project has no `quality` block, the planner asks one cheap question
about the level only when the request carries a strong risk signal (a
migration, auth, payments or data deletion). To silence every gate at once
without editing any project, set `SWARMERY_QUALITY_GATES=off` for the daemon.
The full contract is in the core workspace-plans skill's
`resources/plan-format.md` → "Header rows".

## Reading a plan

Opening a plan shows its detail with up to six tabs:

| Tab | Shows |
|---|---|
| **Plan** | The README and the phase list, with each phase's progress and run state |
| **In plain words** | What the plan is about and why, without jargon — the README's own `## In plain words` section. The planner writes it; for a new plan that has none (a board card's plan, one written by hand) the daemon writes it into the README once the plan has been quiet for two minutes. Only an older plan without it falls back to a retelling Claude generates on first open and caches until the README changes |
| **Spec** | `spec.md` and its criteria — only when the plan has one |
| **Summary** | The plan's closing summary, opening with a plain-words retelling of what the plan delivered — only once every phase is complete |
| **Revisions** | Staged proposals to change the plan; the count shows how many wait |
| **Edit** | The raw README markdown |

A phase opens in a drawer over that list, so you never lose your place; ↑ and ↓ step
to the neighbouring phase. The drawer has its own tabs:

| Tab | Shows |
|---|---|
| **Story** | The phase at a glance, and its forecast against what actually happened — expected, happened, why, what follows |
| **In plain words** | What the phase is for, what it changes and what it closes, without jargon — the doc's own `## In plain words` section — written by the planner, or by the daemon into a new plan's doc that has none, as for the README. Only an older doc without it falls back to a retelling generated on first open |
| **Criteria** | The document with its live checkboxes |
| **Runs** | Run state, the model used, the verification verdict, and the run history |
| **Report** | A plain-words retelling of what was done, then the `## Completion Report` section. It always exists, even before anything has shipped — an empty note is a better answer than a missing tab |
| **Edit** | The raw phase markdown |

A plan is revised the same way it is written — in markdown. A revision is a staged
proposal: nothing changes on disk until you apply it on the **Revisions** tab, and
where an applied revision lands follows the plan's state (see *Plan states and
landing*).

## The Files view

The plan page has a second mode beside **Phases**: **files**. It shows the plan's
directory as it is — the open file on the left, under a strip of tabs for every file
you opened, so the spec, its research and the technical plan stay side by side; the
plan dir as a tree in a rail on the right. Every file of the plan is there, including
the ones the phase list never shows: `research.md`, `checklists/requirements.md`,
`data-model.md`, `contracts/`, `quickstart.md`, `manifest.json`.

The open file is in the address — `/p/<slug>/plans/<externalId>/files/<path>` — so a
link lands on that file, and the tabs you opened are remembered per plan. A file can
be read rendered or edited in place; the save goes to the same place any other edit
of that plan goes (see *Plan states and landing*). The planning wizard shows the same
view at each of its stops, with a **quote selection** button: select lines in a file,
quote them, and they go into the remark you return the stage with.

## Links and Back

Everything you select on the Plans tab is in the address bar: the filter, the plan,
the open phase and its drawer tab, the plan-details tab, one revision. So any of
them can be bookmarked, pasted to someone else or opened in a new tab, and the
browser's Back button retraces what you clicked.

| What is open | Address |
|---|---|
| The plan list (Active) | `/p/<slug>/plans` — lands on the first Active plan |
| A filter with nothing selected | `/p/<slug>/plans?status=done` · `?status=archived` |
| One plan | `/p/<slug>/plans/<externalId>` |
| A phase, on Story | `/p/<slug>/plans/<externalId>/phase/<seq>` |
| A phase, on another tab | `/p/<slug>/plans/<externalId>/phase/<seq>/{plain,criteria,runs,report,edit}` |
| A plan-details tab | `/p/<slug>/plans/<externalId>/details/{plan,spec,summary,revisions,edit}` |
| One revision | `/p/<slug>/plans/<externalId>/details/revisions/<revId>` |
| A plan by numeric id | `/p/<slug>/plans?task=<id>` or `?plan=<id>`, optionally `&phase=<seq>` and `&tab=revisions` |

The plans in the list, the filter tabs, the phase names and every tab are real links, so
⌘-click and middle-click open them in a new tab. Any `?scope=` already on the
address rides along on every one of them. The four top tabs keep their own `?tab=`;
a plan address is the **Plans** tab by definition, so it never carries one.

**Every click is a Back step; automatic corrections are not.** Opening a plan, a
phase or a tab adds one history entry, and Back undoes exactly that. When the page
fixes the address for you — `/plans` resolving to the first Active plan, a numeric
link turning into its canonical path, a tab the plan does not have falling back to
the one its panel shows — it replaces the entry instead. That is why Back from a
plan you landed on never bounces you forward again. The one thing that interrupts
Back is an Edit tab with unsaved changes: leaving it asks first, and so does
reloading or closing the page.

**A stale link lands on the nearest level that still exists.** A plan that is gone
(by external id or by numeric id) drops you on the plan list, at its first Active
plan; a phase the plan no longer has drops you on the plan; a revision that is gone
leaves you on the Revisions tab. Each says so in a one-line notice you can dismiss,
naming what was not found — `Plan <externalId> not found — showing the plan list`,
`Plan #<id> not found`, `Phase <seq> not found in <plan>`, `Revision #<revId> not
found`. A mistyped tab name, or a tab the plan does not offer, is simply corrected,
with no notice. In a project that has no plans at all there is nothing to land on, so
the link stays as typed and the empty plan list shows instead.

**`?task=` and `?plan=` are a permanent entry point.** Pages that know a plan only
by its numeric task id — a plan run on the Sessions timeline, the Planning Mode
banner before the plan's details have loaded, an old bookmark — link there, and the
Plans tab swaps the address for the canonical one on arrival. Everything else links
the canonical address directly: board cards, the task modal and the brief all point
at `/p/<slug>/plans/<externalId>`.

Prefer the canonical address when you save a link. The external id is the plan's
own name — its dir name `NNN-<slug>` (a plan still in the old workspace keeps its
`yyyy-mm-dd-slug`) — and a phase is addressed by its sequence number, both read from
the plan documents, so the link survives the daemon rebuilding its database. When a
plan moves — carried into `specs/`, or renumbered because the default branch took its
number while it was under review — its old id stays an alias, so a link minted before
the move still opens it. The numeric id is a database row id, and a rebuild can
renumber it.

## Running a plan

You can run a single phase, or the whole plan. Either way the work happens in an
isolated git worktree on its own branch — `swarm/plan-<task-id>` for a whole-plan
run, `swarm/phase-<phase-id>` for a single phase. The branch survives when the
worktree is reclaimed, so the work is never stranded.

**What a run remembers.** The worktree sits at a different absolute path from the
checkout, and Claude Code names a session's transcript directory after the path the
session runs in — so a run's transcripts land under a directory of their own, one
per worktree. Auto-memory does *not* follow that split: it is resolved from the
canonical project, so a headless run reads the same `MEMORY.md` index an
interactive session in the checkout reads. Project memory is therefore neither
re-learned per run nor forked per worktree: every run of every plan in a repo
*reads* one index. Writing is a separate claim and worth keeping separate — the
probe measured read resolution and the absence of a per-worktree `memory/`, not
write-through sharing. What the daemon writes is canonical by construction
rather than by measurement: `memconsolidate.AutoMemoryDir` keys on the project's
own path, never on the cwd of the run, so a consolidation from any worktree
edits the checkout's index. This is the
tool's behaviour rather than the daemon's, so it is measured rather than assumed —
`scripts/tests/worktree-memory-probe.sh` re-derives it on any machine (free,
read-only, prints `MATCH`, `MISMATCH` or `INCONCLUSIVE`), and
`tools/swarmery/internal/worktree/memory.go` holds a dormant, tested remedy in
case the answer ever changes.

A run's state machine is deliberately small:

```mermaid
stateDiagram-v2
  [*] --> idle
  idle --> running: Start
  running --> done: exit 0
  running --> failed: non-zero exit
  running --> failed: timeout
  running --> failed: cancelled
  failed --> running: Start again
  done --> [*]
```

There is no `review` state — a run either finished, or it did not, and what it
*achieved* is read from the ticked checkboxes rather than from the exit code.

The bounds a run operates under:

```stats
8h | ceiling on a whole-plan run | hot
4h | ceiling on a single phase
1 | run in flight per plan
3 | run modes — auto, subagent-driven, inline
```

The daemon does not sequence phases itself. It hands one session the README plus a
manifest of every phase — sequence, name, document path, criteria counts and
dependencies — and lets the `run-plan` skill triage the route from that graph.
Phases already finished are marked *skip* in the manifest, which is what makes a
re-run resume rather than redo: there is no in-place resume, but a second Start
rebuilds the manifest from current checkbox counts.

Three modes are available when you start a whole-plan run: **auto** lets the skill
choose its route from the DAG, **subagent-driven** forces an executor plus a fresh
reviewer per phase, and **inline** makes the controller do the work itself.

A fourth mode, **orchestrate**, runs no phase itself: the controller starts each
phase as its own daemon run, chains dependents as they finish and opens a change
request per phase. **Autopilot** is orchestrate plus one permission: when a phase
stops on a decision, the controller answers it instead of waiting for you, so the
plan runs from its first phase to its last unattended.

The daemon, not the controller's prompt, decides what an autopilot may answer.
It may pick one of the stop's own options, hand the criteria over or split them
into a new phase, write its own instruction to the next run, repeat a review, or
relaunch a failed test-first run. It may not answer a `protected-path` or
`access-error` stop, widen a guard (`allow-add-to-scope`), waive a gate (`accept`,
`tdd-off`, `accept-as-is`), raise the quality level, settle a doc conflict, or take
an option whose text says it deletes, skips or disables something — that last
check reads the option's words, so treat it as a screen, not a proof. A phase gets
at most three autopilot answers; the next stop is yours. Every answer is written
to the phase doc's `## Decisions` as `autopilot: <reason>`, and the running-plan
line shows **autopilot** with a **turn off** link that takes effect at the next
stop.

On an autopilot plan the daemon merges a green phase itself; without autopilot a
human merges. Green means all of these at once: verification, review and the
test-first check each passed or are off for the phase; the change request is open,
not a draft, and its CI is green or absent; no run holds the phase; and no decision
is open on it. Pending is never green. The daemon merges at the head those gates
judged (`--match-head-commit` on GitHub, `--sha` on GitLab), never forced and never
as an admin, and writes an `(auto: merge)` line under the phase doc's
`## Decisions`. Red work is not waived, it is worked on: a failed test-first check
is re-run once at the same commit before a fix round; a test-first `rerun-check`
or a review `repeat-review` decision is answered by the daemon itself, inside the
same three-answer budget, even when no orchestrator is running; and a phase whose
change request merged with a failing verification verdict gets its follow-up phase
opened by the daemon, once. The daemon never answers `accept`, `tdd-off`,
`accept-as-is` or any other waiver. What reaches you is the one item that exhausted
its budget: its open decision says `Autopilot spent its 3 answers on this phase`.
A **Refresh** click on an autopilot plan's phase reads the change request and can
merge it there and then, when every gate is green.

A phase run outlives the orchestrator that started it. When such a phase stops on
a decision an autopilot may answer and no orchestrator is running, the daemon
starts one for that phase, once per decision. It does not when you cancelled the
plan's last run, or when only you may answer. Steps only you can take, such as a
production change, are handed over as `[MANUAL]` and the rest of the phase goes on.

Autopilot is the mode the run panel opens on. Starting a single phase asks the
same question in a small dialog — **autopilot** (the default) or **plain run**.
On autopilot the daemon starts an orchestration narrowed to that one phase: it
starts the phase with the model and effort you picked, answers the stops it may,
opens the change request, and ends without touching any other phase. A plain run
is the run the button always started, which waits for you at every stop. While a
whole-plan run is in flight the dialog is skipped: its orchestrator already
drives the phases.

> [!WARNING]
> Only one run per plan can be in flight, and starting a whole-plan run is refused
> while any of its phases is running. The reverse is guarded in the interface rather
> than the daemon — the Run-phase button is disabled during a plan run, but the
> endpoint behind it will still accept the call, so avoid driving it by hand mid-run.
> Starting a plan whose phases are all done is refused outright rather than quietly
> re-running finished work.

Runs are long-lived by design, which is why restart behaviour matters:

- A run whose process survives a daemon restart is **adopted**, not killed. Because
  its exit status is no longer recoverable, it is recorded as done with a note
  saying exactly that.
- A run whose process did not survive is marked failed with `daemon restart`, so it
  is visible rather than stuck on "running" forever.

If a run cannot proceed honestly — an approval gate it cannot defer, a destructive
operation, or a phase whose premises contradict the code — the convention is to stop
and say `PLAN BLOCKED at phase <n>` rather than improvise a different design. That
sentinel is a message to *you*; the daemon records the run's outcome from the process
itself.

### A ready checkout for manual checks

A `[MANUAL]` criterion often carries a command — `go test …`, `npm test`. Run in your
own checkout it can fail for reasons that have nothing to do with the phase: the
phase's code is still only on its run branch, or your local default branch lags
behind the remote. While a phase has an open `[MANUAL]` box, its manual criteria
(on the **Criteria** tab and in the manual-check list) show a card with
**Prepare the check**.

- **Which code.** The daemon fetches, then picks the commit itself: the default
  branch when the phase is merged (a squash merge counts) or has no run branch,
  otherwise the run branch `swarm/phase-<id>`. The card shows the branch, the short
  commit and its subject. When the remote cannot be reached, it prepares the last
  known commit and warns that the code may be out of date — press **Update** to try
  again.
- **Where.** A separate, detached directory `check-<phaseId>` under the worktree
  root (`POST /api/epics/{taskId}/phases/{phaseId}/check-checkout`). Your own
  checkout — its branch, HEAD and uncommitted changes — is never touched, and the
  run branch stays free for runs and for cleanup after a merge.
- **The dashboard runs nothing.** Each command gets a copy button once the directory
  exists; the copied text is `(cd '<path>' && <command>)`, a subshell that works from
  any directory and leaves your terminal where it was. You run it, and you tick the
  box.
- **Dependencies are not installed** in it (`node_modules` and the like are not
  lent). A check that needs them installs them there first.
- **When it disappears.** Every 10 minutes the daemon removes the directory once the
  phase has no open `[MANUAL]` box, or its plan is archived or gone.
- **When it stays.** It is never removed while it holds work: a modified tracked
  file, an untracked file that is not ignored, or a commit made there. It also stays
  while a process or a session is inside it. Removal never uses `--force`; the
  janitor skips it because it is locked.

**Update** moves a clean directory to the newest commit. It is refused, and nothing
changes, in two cases:

| Refusal | What to do |
|---|---|
| `check-checkout-dirty` | Commit or remove the files the card lists, then press **Update** again |
| `check-checkout-moved` | Somebody committed in the directory. Keep that commit somewhere else (put it on a branch), return the directory to the prepared commit with `git -C <path> checkout --detach refs/swarmery/check/phase-<id>`, then press **Update** |

**Your own default branch, when it lags.** The project page says when the project's
local default branch is behind its remote — `Local main is 3 commits behind
origin/main` — counted against the last fetch (`GET /api/projects/{id}/checkout` never
fetches). **Update main** appears only when a fast-forward is safe: `main` is checked
out, has no local commits, no tracked file is modified, no local file is one the
incoming commits change, and no merge or rebase is in progress. The click fetches,
checks again, and runs `git merge --ff-only` in the project's own root — never a merge
commit, rebase, stash, reset or branch switch, and never in the other repositories of
a multi-repo project. When sessions are working in that checkout, it asks first. In
any other state the note says what to do and lists the files in the way, and nothing
changes. Nothing on the dashboard updates the branch without your click.

## Plan states and landing

A plan in `specs/` is in one of three states, read from your code host's refs as the
daemon last fetched them — never from whatever branch your checkout happens to have
checked out. The plan's header shows the state:

| State | What it means | Phases |
|---|---|---|
| `local` | Only on this machine: the wizard's draft in your checkout, or a dir git ignores (an ignored plan is always local and never sent anywhere). A repository without an origin keeps every plan local. | run |
| `pr-open` | Sent for review: branch `plan/NNN-<slug>` holds one commit with the plan on top of the default branch, and its PR is open | refused with `plan-unmerged` — merge the plan first: **Merge plan PR** in the plan header, where **Run plan** will be |
| `merged` | The plan's README is in the default branch; the daemon reads it from its own mirror of that branch, which your checkout's state never touches | run |

Approving the wizard's last stage can send the plan for review: the daemon commits the
plan onto `plan/NNN-<slug>`, pushes it, opens the PR and moves the draft out of your
checkout. If the default branch took the plan's number meanwhile, the plan moves to the
next free number and keeps its old id as an alias. A PR closed without merging returns
the plan to `local`.

**How a phase holds its document.** A run works in one of two modes:

- **`branch`** — the plan is `merged` and the phase runs in the repository that holds
  it. The phase document is a tracked file of the run's worktree,
  `specs/NNN-<slug>/phase-N-<slug>.md`: the agent edits it in place, the daemon commits
  what it left uncommitted, and the ticks and the Completion Report reach the default
  branch in the phase's own PR. Until then the dashboard reads the document from the
  run's worktree, then from its branch.
- **`lend`** — everything else: a `local` plan's phase, or a phase that runs in another
  repository. The document is copied into the worktree and copied back when the run
  ends.

**Edits outside a run.** Nobody writes a `merged` plan straight into the default
branch. When you edit it on the dashboard, apply a revision or answer a phase's
decision, or when the daemon ticks a `[LAND]` criterion, the change goes to the phase's
run branch (a decision answer for a phase that has one) or into the plan's
**record**: it shows on the dashboard at once, and the daemon carries it onto the
record branch `plan/NNN-<slug>-record` and one PR for all of the plan's pending
edits — a few minutes after the last edit (`SWARMERY_PLAN_RECORD_FLUSH_SECONDS`), or at
once from the button in the plan's header. A phase whose document has an edit the
default branch does not have yet does not start (`plan-record-unmerged`): merge the
record PR, then run it. A `pr-open` plan's edits are committed onto its own
`plan/NNN-<slug>` branch instead, and a `local` plan's are written in place.

`SWARMERY_PLAN_BRANCH_MODE` (on by default) switches all of this; off, every plan
behaves as `local`.

## Moving old plans

Plans written before plans moved into `specs/` live in the old private workspace
(`<workspace-root>/<project>/workspace/working/{YYYY}/{MM}/{DD}/{slug}/plan/`). The
daemon still reads them, nothing new is written there, and one command carries them
into each project:

```
swarmery migrate-plans --dry-run      # list every move and every skip, change nothing
swarmery migrate-plans --apply        # move them — stop the daemon first
```

`--dry-run` opens the database read-only and runs whether or not the daemon does.
`--apply` refuses while the daemon is writing the database, so stop it first. Each
plan gets the next free `NNN`, its cards and service data move with it, and its old
id stays an alias. A plan with a run, a plan run or a planning session open on it — or
a phase doc still saying `Status: In progress` — stays where it is
(`--include-in-progress` moves those too when the rows are stale); the same command
moves it later. `--project <slug>` narrows the move to one project.

## The Board tab

The board is not a parallel kanban you push cards around by hand. It is a funnel
around the plans flow: a self-cleaning **Inbox** lane of captured proposals, a
**Working** lane that shows the dispatcher's honest queue, and a **Review** lane
with exactly three meaningful exits. Done and archived cards sit in a collapsed
history strip along the bottom. There is no drag and drop — actions move cards,
because each action actually does something.

```figure board-lanes
```

The idea underneath is worth stating plainly: **a captured card is a proposal, not a
commitment.** It has a lifecycle and a shelf life. A card's column is not "wherever
somebody dropped it" — it is a consequence of actions that did real work.

The board can also be read as a dependency graph (`?view=graph`), and narrowed by
state (`?f=` — needs me, running, stale) and by subject (`?label=`).

The defaults that shape the whole funnel:

```stats
9 | admission gates before a card runs | hot
2 | cards running at once
4 | live worktrees
14 | days a captured card keeps its slot
3 | fix attempts before a card is parked
```

### A card's life

```mermaid
flowchart LR
  subgraph SRC[Sources]
    S1[Session TODOs<br/>origin: session]
    S2[LLM extraction<br/>origin: llm]
    S3[Hand or routine<br/>origin: manual]
  end
  SRC --> IN[Inbox · triage]
  IN -- "Run" --> Q[Queued · todo]
  IN -- "Plan → New plan" --> PM[Plans flow]
  IN -- "Dismiss / TTL" --> AR[Archived]
  Q -- "9 admission gates" --> RUN[Running · worktree<br/>swarm/T-id]
  RUN -- "final playbook stage" --> REV[Review · in_review]
  RUN -- "NO-OP / PREMISE STALE" --> DONE[Done]
  RUN -- "BLOCKED" --> Q
  REV -- "verify: fail → new fix card" --> Q
  REV -- "Land · push + PR" --> DONE
  REV -- "Re-run with feedback" --> Q
  REV -- "Discard · branch deleted" --> AR
  V{{Verifier<br/>read-only}} -. verdict .-> REV
  RUN -. after the run .-> V
```

Underneath the three lanes, six columns exist and no more: `triage`, `todo`,
`in_progress`, `in_review`, `done`, `archived`.

### Inbox lane: proposals with a shelf life

Everything captured lands here. Each TODO item from a live session becomes a card
with `origin: session`, LLM extraction produces `origin: llm`, and anything you or
a routine creates by hand (**+ New task**) is `origin: manual`. Every card in triage
gets three buttons and a clock:

| Action | What it actually does |
|---|---|
| **Run** | Moves the card to `todo`. That *is* the instruction to the dispatcher — there is no separate "start" button, because the queue is the lane. |
| **Plan** | Opens **New plan** prefilled with this card's text, for work that is bigger than one card. |
| **Dismiss** | Archives it. An honest "no" instead of permanent debt. |
| **TTL** | An hourly sweeper archives captured cards left in triage longer than `SWARMERY_INBOX_TTL` (14 days by default; `0` turns it off). |

The sweeper is deliberately narrow. It only touches cards whose origin is `session`
or `llm` — **hand-written cards are never swept** — and it skips any card holding a
worktree, whatever its age.

When triage grows past 50 cards and at least one of them is old enough to qualify,
an amnesty banner appears above the board. It always counts before it acts: the dry
run reports exactly how many cards match, and only then do you confirm the bulk
archive. Amnesty uses its own, shorter cutoff — cards idle more than seven days — so
it can clear a backlog well before the 14-day TTL would.

> [!TIP]
> Reach for **Plan** rather than **Run** whenever a card would need more than one
> coherent change. Planning Mode turns it into phase documents, and the plan runs
> with its dependencies already known.

### Working lane: the dispatcher underneath

A card in `todo` is an application, not a running process. Before it becomes one it
passes admission gates, in this order:

```figure dispatch-gates
```

Candidates are considered by priority first (`urgent` before `high`, `normal`,
`low`), then oldest-first. Clear every gate and the card is admitted in a single
guarded write — so two dispatcher passes can never start the same card twice.

The admitted card gets an isolated worktree on branch `swarm/<T-id>`, cut from the
tip of whatever branch your main checkout is currently on — so if that checkout is
sitting on a feature branch, cards branch from there, not from `main`. That commit
is **persisted** on the card as `start_point`, which is what lets verification and
the review diff stand on the same ground the agent started from.

Two failure paths are worth knowing. If the daemon restarts mid-run, cards that
still hold a worktree are healed back to `todo` with `daemon restart` recorded,
rather than left wedged — but an executor process that outlived the restart is
adopted instead, and its card keeps running. And when a card is repeatedly
reclaimed without making progress, the dispatcher parks it paused rather than
burning tokens forever.

**Micro-plans.** Each dispatched card also gets a one-phase plan, so its progress
ticks and its Completion Report show on the Plans tab like any other plan. A card's
micro-plan is service data, not a plan you review: a new one is written into the
project's own service tree, `<project>/.swarmery/workspace/working/…`, never into
`specs/`. A card whose micro-plan was written earlier keeps it where it is, in the
old private workspace the project is mapped to. An existing micro-plan is never rewritten, so a re-run or
a verification fix card keeps the ticks already recorded.
`SWARMERY_MICRO_PLANS=0` turns micro-plans off.

### Playbooks pick themselves

Manual playbook selection failed in practice — roughly one deliberate choice across
hundreds of cards — so it is dispatcher policy now:

| Playbook | Stages | Verification | When it is chosen |
|---|---|---|---|
| `standard` | implement | normal | The default, when nothing else applies |
| `plan-first` | plan → implement | normal | Prompt longer than 1500 characters, **or** the card has dependencies |
| `review-heavy` | implement → self-review | strict | Never automatically — a human opt-in |

`quick-fix` no longer exists as a distinct recipe: it was byte-for-byte `standard`
and survives only as an alias that resolves to it. Whichever playbook runs is
**stamped onto the card**, so the chip always shows what actually executed rather
than what was requested.

The **Playbooks** tab lists every recipe with its source (built-in or project) and
draws its stage chain with each stage's prompt. Built-ins are read-only; **Duplicate
to project** copies one into `<project>/.claude/playbooks/`, where its prompts become
yours to edit. A project playbook with the same name overrides the built-in.

Every dispatched stage gets an execution contract: a `Swarm-Task-Id` trailer on its
commits, no pushing, a file-scope fence, and a sentinel vocabulary that lets the
agent end the card honestly:

| Sentinel | Effect |
|---|---|
| `NO-OP:` / `DUPLICATE:` / `REDUNDANT:` | Closes the card as **done** immediately and stops the playbook chain |
| `PREMISE STALE:` | Same — the task's premise no longer holds |
| `BLOCKED:` | Returns the card to the queue, paused, with the reason recorded |

A sentinel is checked first and wins regardless of the process exit code.

### Verification measures reality

After a run, a read-only verifier judges the work and returns one of three verdicts:

| Verdict | What follows |
|---|---|
| `pass` | Stamped on the card and cached |
| `fail` | Stamped, then a fix card is created — within budget |
| `inconclusive` | Stamped only. Nothing is spawned. |

The distinction is the point: a timeout, an unreadable diff or a garbled response is
`inconclusive`, never `fail`. The system does not manufacture failures out of its
own uncertainty.

Results are memoised on a tree hash, so re-verifying an unchanged tree returns the
cached verdict instead of paying for a second run. Only `pass` and `fail` are
cached — `inconclusive` never is.

A failing card produces at most one open fix card at a time, and the fix budget is
charged on the root card, capped at three. Past that, the card is paused rather than
looping. Verification also refuses to start on a runaway diff: more than
`SWARMERY_VERIFY_MAX_DIFF_FILES` files (40 by default) returns `inconclusive` with a
note telling you to split the work or raise the bound. The bound needs the card's
`start_point` and a readable diff to apply — when either is missing it is skipped
rather than guessed at. Raising `SWARMERY_VERIFY_MAX_DIFF_FILES` applies to new
verifications only: a phase already refused under the old bound keeps its
`inconclusive` until you press **Verify again** on it.

A plan phase whose grade is missing — `unverified`: every criterion ticked and no
verdict, or an `inconclusive` one — or whose verdict is `fail` can be graded again
with **Verify again**, on the phase row, in the phase panel, and on the `unverified`
blocker of the run diagnosis. It reuses the phase's run branch and the start point
recorded when the run began, runs the read-only verifier and no executor, and
changes no checkbox, commit or run state — only the verdict. A `pass` is not offered
again, and the action is refused while a run or a whole-plan run holds the phase.
Because results are cached on the tree hash, pressing it on an unchanged `fail`
returns the cached verdict for free; fix the branch first. Open `[LAND]` and
`[MANUAL]` criteria do not hold the button back: the verifier grades the executor's
work, so a phase whose only unticked criteria are the merge or a manual check is
offered as soon as every other criterion is ticked.
The phase reviewer and the verifier both read the phase doc without the executor's
Completion Report, its posterior forecast and earlier review rounds — the ticked
criteria stay, as claims to check — and are denied reading the doc's own copies.
A phase whose plan was archived or whose doc was renamed keeps its run branch, so it
can still be verified again. A verdict that arrives after such a move follows the
phase to its new row.

### Review lane: three real exits

Start by reading the change: **Diff** shows the work against the card's persisted
`start_point`. That is a read, not an exit. From there the card leaves the lane in
one of exactly three ways:

| Exit | What actually happens |
|---|---|
| **Land** | Pushes the branch and opens a PR. The card becomes `done` **only after** the PR URL exists |
| **Re-run** | Appends your feedback to the prompt, clears the previous verdict, and returns the card to `todo` |
| **Discard** | Reclaims the worktree, deletes the `swarm/` branch, and archives the card |

> [!IMPORTANT]
> Done is a consequence, not a gesture. Nothing in this lane marks a card complete
> because someone clicked it — Land waits on a real PR URL, and a failed
> verification opens a fix card instead of quietly letting the work through.

## Cheat sheet

| Where | What |
|---|---|
| `<project>/specs/NNN-<slug>/` | Where plans live (`plansRepo` when the project root is not a git repository) |
| `README.md` | Objective, sequencing table, risks, definition of done |
| `spec.md` | Acceptance criteria (`SC-n`) the phases declare they cover |
| `phase-N-<slug>.md` | One phase: design, agent prompt, criteria, Completion Report |
| `spec` → `plan` → `phases` | The wizard's three stages; each stops for approve, fix or return |
| `local` · `pr-open` · `merged` | A plan's state; phases of a `pr-open` plan do not start |
| `plan/NNN-<slug>` · `plan/NNN-<slug>-record` | The plan's review branch · the branch carrying a merged plan's later edits |
| `<project>/.swarmery/workspace/` | Service data: task dirs, sessions, logs, metrics, overlays |
| `swarmery migrate-plans --dry-run` / `--apply` | Move plans from the old private workspace into `specs/` |
| Plans → phase drawer → Report | Renders the `## Completion Report` section |
| `/p/<slug>/plans/<externalId>[/phase/<seq>[/<tab>]]` | A plan's (or phase's) permanent address — see *Links and Back* |
| `<project>/.claude/playbooks/` | Project playbooks; a name collision overrides the built-in |

| Environment variable | Default | Effect |
|---|---|---|
| `SWARMERY_PLANRUN_TIMEOUT` | `8h` | Ceiling on a whole-plan run |
| `SWARMERY_PHASERUN_TIMEOUT` | `4h` | Ceiling on a single-phase run |
| `SWARMERY_PLANRUN_AGENT` | `tech-lead` | Default agent for a plan run |
| `SWARMERY_PLANRUN_MODEL` / `SWARMERY_PHASERUN_MODEL` | account default | Model pin for runs |
| `SWARMERY_WORKSPACE_ROOT` | `$HOME/swarmery-workspace` | The old private workspace, still scanned for plans not yet moved into `specs/` — `AGENT_WORKSPACE_ROOT` takes precedence when both are set |
| `SWARMERY_PLANNING_STAGES` | on | The wizard writes a plan in three reviewed stages; off writes it in one turn |
| `SWARMERY_PLAN_BRANCH_MODE` | on | Plan states, the plan's PR, the `branch` document mode and the record branch; off treats every plan as `local` |
| `SWARMERY_PLAN_RECORD_FLUSH_SECONDS` | `300` | Seconds after a merged plan's last edit before the record is sent to its branch and PR; `0` sends it only from the button |
| `SWARMERY_DISPATCH` | on | Global kill switch for the board's dispatcher |
| `SWARMERY_MAX_CONCURRENT` | `2` | Concurrent running cards |
| `SWARMERY_MAX_WORKTREES` | `4` | Live worktrees across all projects |
| `SWARMERY_INBOX_TTL` | `336h` (14 days) | Triage shelf life; `0` disables the sweeper |
| `SWARMERY_DISPATCH_TIMEOUT_MIN` | `45` | Minutes before a card's run is abandoned |
| `SWARMERY_DISPATCH_PERMISSION_MODE` | `bypassPermissions` | Permission mode for dispatched agents; a playbook may override it |
| `SWARMERY_MICRO_PLANS` | on | Write a one-phase plan for every dispatched card; `0` disables it |
| `SWARMERY_AUTOVERIFY` | on | Automatic verification after a run; manual verify still works when off |
| `SWARMERY_VERIFY_MAX_DIFF_FILES` | `40` | Diff-size bound above which verification returns inconclusive |
| `SWARMERY_VERIFY_TIMEOUT_MIN` | `15` | Minutes before a card's verification run is abandoned; the floor of a phase verification's budget |
| `SWARMERY_VERIFY_TIMEOUT_MAX_MIN` | `90` | Ceiling of a phase verification's budget: 1.5 × the test time its Completion Report measured + 10 min, doubled after a timed-out run |
| `SWARMERY_VERIFY_PERMISSION_MODE` | `dontAsk` when the phase doc declares a Verify block, else `bypassPermissions` | Permission mode of the read-only verifier (falls back to `SWARMERY_PERMISSION_MODE`). With a Verify block it may run only the declared commands plus read-only git, and a denied check is graded `inconclusive`; the edit tools stay disallowed in every mode, `off` omits the flag |
| `SWARMERY_REVIEW_PERMISSION_MODE` | `dontAsk` | Permission mode of the phase and plan reviewers; they get Read/Grep/Glob only |
| `SWARMERY_PLANNING_PERMISSION_MODE` | `dontAsk` | Permission mode of the planner, which runs in your primary checkout: it reads anything, runs only `git log`/`git show`, and writes only under the project's `specs/` (a wizard started before plans moved there also gets the old workspace root) |
| `SWARMERY_AGENT_DENY_RULES` | on | `0` drops the deny list (no `git push`, no mutating `gh pr`/`glab mr` subcommands, no daemon API — routines keep the daemon API) that every `bypassPermissions` agent carries |
| `SWARMERY_AGENT_SCRUB_VCS_TOKENS` | on | `0` lets agents keep the daemon's `GH_TOKEN`/`GLAB_TOKEN`-style variables; the daemon's own landing is unaffected either way |
| `SWARMERY_WORKTREE_LEND` | `node_modules`, `.venv`, `vendor` + nested `<dir>/node_modules` | Directories lent into a fresh worktree so builds work immediately; setting it replaces the defaults and turns off nested discovery |
| `SWARMERY_TEST_WORKERS` | `max(1, (CPUs − 2) / SWARMERY_MAX_RUNS)` — 3 on 16 CPUs | Test workers per run; the core hook adds the limit to test commands (`--maxWorkers`, `--workers`, `--concurrency=1`) and the watchdog stops a command that exceeds it; `off` disables it. See *Test worker budget* in `tools/swarmery/README.md` |
| `SWARMERY_SESSION_MEM_MB` | `RAM × 0.75 / SWARMERY_MAX_RUNS` | Memory budget of one run's whole process tree; `off` disables it |
| `SWARMERY_CMD_TIMEOUT` | `30m` | Wall-clock limit of one test or build command in a run; `off` disables it |

> [!NOTE]
> Most of these are read once, when the daemon starts, and changing one means
> restarting the daemon. The three plan-flow switches — `SWARMERY_PLANNING_STAGES`,
> `SWARMERY_PLAN_BRANCH_MODE` and `SWARMERY_PLAN_RECORD_FLUSH_SECONDS` — are read on
> every use and apply without a restart.

| Endpoint | Purpose |
|---|---|
| `GET /api/epics` | List plans with their phases and rollup; `?reportsFor=<externalId,…>` keeps completion reports only for the named plans (empty keeps none) and marks the rest `reportsOmitted` |
| `GET`/`PUT`/`PATCH` `/api/epics/{taskId}/docs` | Read, save, or tick one checkbox in a plan document |
| `POST /api/epics/{taskId}/run` | Run the whole plan (`{agent, mode}`; mode `autopilot`, or `autopilot: true`, starts an orchestrated run that answers its phases' decisions; `phaseId` narrows it to one phase, started with `model` / `effort`) |
| `GET`/`PUT` `/api/epics/{taskId}/autopilot` | Read the plan's autopilot switch, its open decisions with what an autopilot may answer, and the answers given; `PUT {enabled}` turns the switch |
| `POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/autopilot` | The orchestrator's answer to a decision (`{option, note}`); `409` `autopilot-off`, `autopilot-not-running`, `autopilot-refused` or `autopilot-budget` leaves it open |
| `POST /api/epics/{taskId}/phases/{phaseId}/run` | Run one phase |
| `POST /api/epics/{taskId}/run/cancel` | Stop the run |
| `GET /api/epics/{taskId}/phases/{phaseId}/diagnosis` | Derived run outcome and blockers |
| `POST /api/epics/{taskId}/phases/{phaseId}/check-checkout` | Create or update the phase's check checkout (operator only); `409` `check-checkout-dirty` (with `files`) or `check-checkout-moved` changes nothing |
| `GET /api/epics/{taskId}/phases/{phaseId}/check-checkout` | The check checkout as it is, without fetching; `{"exists":false}` when there is none |
| `GET /api/projects/{id}/checkout` | How far the project's local default branch lags the last known remote ref, the files in the way and `canFastForward`/`reason`; never fetches |
| `POST /api/projects/{id}/checkout/fast-forward` | Fetch, check again, then `git merge --ff-only` (operator only); `409` with `reason` (`dirty`, `blocked-by-untracked`, `live-sessions` without `confirmLiveSessions`, …) changes nothing |
| `POST /api/projects/{id}/planning` | Start Planning Mode |
| `POST /api/projects/{id}/planning/stage/approve` · `…/stage/return` | Approve the stage under review, or return it with a remark and/or chosen critique points (`critiquePoints: [n]`) |
| `GET`/`POST` `/api/projects/{id}/planning/critique` | Read the wizard's newest critique (with `stale`); start the critic again ("Run again") |
| `GET /api/epics/{taskId}/files` | The plan dir's files, for the Files view |
| `POST /api/epics/{taskId}/plan-pr` | Send a local plan for review on `plan/NNN-<slug>` |
| `POST /api/epics/{taskId}/plan-pr/merge` | Merge the PR of a plan under review (squash, pinned to the branch head); `422` `plan-pr-merge-failed` when CI is not green, edits are not pushed or the host refuses |
| `GET /api/epics/{taskId}/plan-record`, `POST …/plan-record/flush` | A merged plan's pending edits; send them to the record branch now |
| `GET /api/board/tasks` | List cards; filter with `?projectId=` and `?boardColumn=` |
| `POST /api/board/tasks` | Create a card (manual origin only) |
| `PATCH /api/board/tasks/{id}` | Move or edit a card |
| `POST /api/board/tasks/bulk-archive` | Amnesty; send `dryRun` first to count |
| `GET /api/board/tasks/{id}/diff` | The card's diff against `start_point` |
| `POST /api/board/tasks/{id}/rerun` | Re-run with reviewer feedback |
| `POST /api/board/tasks/{id}/discard` | Discard the branch and archive |
| `POST /api/board/tasks/{id}/land` | Push and open the PR |
| `POST /api/tasks/{id}/verify` | Verify on demand (asynchronous) |
| `GET /api/dispatch`, `POST /api/dispatch/pause` | Inspect and pause the dispatcher |
