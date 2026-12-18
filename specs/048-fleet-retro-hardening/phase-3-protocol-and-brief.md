# Phase 3 — Read-before-write as protocol, and the delegation brief's remaining gaps

**Covers:** SC-4, SC-5
**Depends on:** —
**Blocks:** —
**Parallel-safe:** yes — touches agent docs and `dispatch`, no overlap with Phases 1/2.

## Why

**SC-4.** `plugins/core/hooks/read-before-write.sh` shipped in commit `190f4ce`
and is registered on the `Edit|Write` matcher, so it already covers every
editing role — `implementation-agent`, `tech-lead`, `design-implementer` and any
future one — without per-agent wiring. That makes the retro's item 3 largely
satisfied at the *enforcement* layer.

What is missing is legibility. The hook is a recovery mechanism: it blocks the
first attempt, hands the file's contents back on stderr, and lets the retry
through. An agent reading its own role doc has no idea this protocol exists; it
discovers the behaviour by tripping over it. And nothing fails if the hook is
ever removed or its matcher changes — the requirement lives in exactly one
place. Writing the protocol step into the role docs makes the contract explicit
to the agent and gives the test something to assert.

**SC-5.** The delegation brief is in better shape than the retro assumed.
`dispatch.BuildStagePromptDoc` inlines the stage body directly into the prompt,
and `worktree.LendPlanDoc` lends the phase doc *into* the worktree (commit
`22d9e18`), with `contractData.TaskDoc` deliberately worktree-relative — its
comment explains that an absolute path outside the root would contradict the
contract's first line. So "text pasted in, not pointed at" and "paths inside the
root" are done.

Two real gaps remain. First, the whole tick-and-report paragraph is inside
`{{if .TaskDoc}}` — a card **without** a plan doc is told nothing about where its
report should go, so its report has no destination and lands in the reply, where
the dashboard cannot see it. Second, the deny-directory group (×19,
*"file is in a directory that is denied by your permission settings"*) was
measured before `LendPlanDoc` existed and has never been re-measured; nobody
knows whether it is closed, partly closed, or untouched.

## Copy-paste agent prompt

> You are working in the swarmery repo at `/Volumes/Work/swarmery`. Two
> independent deliverables; do them in either order.
>
> **Part A — read-before-write as a stated protocol step.**
>
> Read `plugins/core/hooks/read-before-write.sh` in full, including its header,
> which explains that it is a *recovery* hook rather than a denial and why hook
> ordering relative to `protect-sensitive-files.sh` is load-bearing. Then read
> `plugins/core/agents/implementation-agent.md`,
> `plugins/core/agents/tech-lead.md` and
> `plugins/design-pack/agents/design-implementer.md` to learn how each doc
> structures its protocol section — they are not uniform, so match each one's
> local shape instead of pasting identical text.
>
> Add to each of those three role docs a numbered protocol step requiring a
> `Read` of the target before any `Edit`/`Write`, and an explicit prohibition on
> writing a file from memory. State the *reason* — an edit to an unread file is
> refused, and the recovery costs a turn — because a rule without a reason gets
> dropped in the next edit of the doc. Describe the recovery behaviour so the
> agent recognises it when it happens rather than treating it as a random
> failure.
>
> Then add a test that fails when an editing role doc omits the step. Identify
> editing roles by a property of the doc, not a hard-coded filename list — a
> hard-coded list silently stops covering the next agent that gains write
> tools, which is the exact class of gap this criterion exists to close. If the
> frontmatter does not currently express tool access in a way you can key on,
> say so in your Completion Report and use the narrowest reliable signal
> available, listing any deliberate exemptions with reasons in the test itself so
> a stale exemption is visible. CI already checks agent frontmatter for `name:`
> and `description:` — look at `.github/workflows/ci.yml` and put this check
> where that one lives, in the same style.
>
> **Part B — the delegation brief's two gaps.**
>
> Read `tools/swarmery/internal/dispatch/prompt.go` in full, then
> `tools/swarmery/internal/worktree/plandoc.go`, then
> `tools/swarmery/internal/dispatch/prompt_test.go` and
> `microplan_test.go` for the established test style.
>
> 1. A card with **no** plan doc currently gets no report destination, because
>    the entire tick-and-report paragraph is gated behind `{{if .TaskDoc}}`.
>    Give the no-doc branch an in-worktree destination for its report and say,
>    in the same words the doc branch uses, that this is the only summary the
>    operator will see. Keep the path worktree-relative for the reason
>    `contractData.TaskDoc`'s comment already gives. Do not simply render the
>    doc branch's text with an empty path — that reintroduces the "instruction
>    about a file that does not exist" failure the comment warns about.
> 2. Re-measure the deny-directory error group against the current code. Use
>    the daemon's own data: `tools/swarmery/internal/advisor/rules.go` has
>    `r3RecurringErrors` and `normalizeErrKey`, and the store is local SQLite.
>    Determine how many *"file is in a directory that is denied by your
>    permission settings"* errors occurred before commit `22d9e18` versus after
>    it. Write the finding down in your Completion Report with the actual
>    numbers and the window boundaries you used. If the group is not closed,
>    name the remaining cause — do not fix it in this phase, report it.
>
> Constraints:
> - `cd tools/swarmery && make test` must pass (`go vet ./...` plus tests).
> - `bash scripts/scan-flavor.sh` must report `✓ clean` — you are editing files
>   under `plugins/**`, where brand and domain tokens are forbidden.
> - Bump semver for every plugin you touch (`plugins/core`, `plugins/design-pack`)
>   and track marketplace `metadata.version` against core.
> - Do not create git branches.

## Acceptance criteria

- [x] `implementation-agent.md`, `tech-lead.md` and `design-implementer.md` each carry a numbered protocol step mandating `Read` before `Edit`/`Write`, prohibiting writing from memory, stating the reason, and describing the recovery behaviour.
- [x] The step is written in each doc's existing local style rather than pasted identically.
- [x] A CI check fails when an editing role doc omits the step, and it identifies editing roles by a doc property rather than a hard-coded filename list; any deliberate exemption is listed in-test with its reason.
- [x] A dispatched card with no plan doc receives an in-worktree, worktree-relative report destination and is told it is the only summary the operator sees.
- [x] The no-doc branch does not render the doc branch's text with an empty path.
- [x] `prompt_test.go` covers both branches: doc present and doc absent, each asserting a report destination is stated.
- [x] The deny-directory error group is re-measured before/after commit `22d9e18` with actual counts and window boundaries recorded in the Completion Report; if still open, the remaining cause is named.
- [x] `make test` passes in `tools/swarmery`; `scripts/scan-flavor.sh` reports `✓ clean`.
- [x] Semver bumped for `plugins/core` and `plugins/design-pack`; marketplace `metadata.version` tracks core.

## Completion Report

### Part A — read-before-write is now stated, not only enforced

The protocol step is in **26 editing role docs**, not the three the phase named.
That follows from the criterion itself: the check identifies editing roles by a
doc property, and the property that expresses write access is frontmatter
`permissionMode: acceptEdits`. Keying on it and then covering only three docs
would have meant exempting 23 roles that genuinely edit files — the exemption
list would have been the hard-coded list the criterion forbids, wearing a
different hat. So every `acceptEdits` role carries the step.

- **Tailored, in each doc's local shape**, for the three named docs:
  `implementation-agent` gets it folded into its existing numbered
  *Tool-error hygiene* list as item 2 (which already said "Read before write" in
  one line and now states the reason, the prohibition on writing from memory, and
  the recovery); `tech-lead` gets a delegation-flavoured version, since it
  mostly *dispatches* edits and needs to recognise the failure in an executor's
  report; `design-implementer` gets one keyed to its iterate-and-measure loop and
  its approved-file-set vocabulary, including the point that the recovery is not
  a STOP trigger.
- **A shared block** in the remaining 23, placed before each doc's `# Self-check`
  (or `# How to use` where there is none). Four numbered items: read first, why
  (an unread edit is refused and costs the turn), recognise the recovery, and the
  "file modified since read" variant.
- **The check:** `scripts/tests/editing-role-protocol.test.sh`. It derives the
  editing set from frontmatter, keys on *substance* rather than a heading — the
  doc must name `read-before-write` and must prohibit writing "from memory" —
  which is what lets each doc keep its own shape. `ALSO_EDITING` carries
  `tech-lead` with its reason (`permissionMode: default`, but it owns the brief
  every executor's edits are made from); `EXEMPT` is empty by design and the
  check fails on a stale entry in either list — a file that vanished, a role
  that stopped editing, or an "exempt" doc that actually carries the step.
  Verified negatively: stripping the block from one doc turns the check red.

**On placement.** The phase asked for this next to CI's agent-frontmatter check.
It went into `scripts/tests/` instead, because CI's "Shell tests" step now
discovers and runs every `scripts/tests/*.test.sh` (a Phase 1 change), so the
check runs in the same CI job *and* locally on every test run — strictly more
coverage than an inline `ci.yml` step, which only ever runs in CI.

### Part B — the delegation brief

**The no-doc branch now has a destination, and something reads it.** The
contract's `{{if .TaskDoc}}` gained an `{{else}}` naming `worktree.ReportPath`
(`.swarmery/report.md`, worktree-relative, dot-prefixed like `PlanDocDir`), in
the doc branch's own words: the only summary the operator's dashboard shows, and
owed on the blocked path too.

Naming a file would have been dishonest on its own — the plan doc has
`ReturnPlanDoc` to carry it home, and a docless card had nothing. So:
`worktree.CollectReport` reads the file back (8 KB cap with an explicit
`… (truncated)` marker, because `result_note` renders inline on the board), and
`dispatch.collectDoclessReport` writes it onto the card's `result_note` under a
`defer`, for the same reason `ReturnPlanDocLogged` is deferred — the report about
why work stopped is the one most worth not losing. An existing note is kept and
the report appended below it, because that note may hold an honest-exit sentinel
(`NO-OP:`, `PREMISE STALE:`) which says something the report does not.

Tests: both contract branches asserted (destination present in each, no empty
path ever rendered, the "only summary" and blocked-path promises present in the
docless branch); `CollectReport` covered for present / absent / empty /
oversized; and two dispatch-level tests — the report reaching `result_note`
through a real worktree, and a missing report neither erroring nor blanking the
card. Two pre-existing tests asserted `!contains(prompt, "PLAN DOCUMENT")`,
which the new branch's "HAS NO PLAN DOCUMENT" tripped; they were sharpened to
their actual intent (no instruction about a file that does not exist, *and* a
report destination present) rather than loosened.

### Part B — the deny-directory group, re-measured

**Window 2026-08-11T00:00Z → 2026-08-25T00:00Z, boundary commit `22d9e18`
(authored 2026-08-24T16:26:24+03:00 = 13:26Z).** Source: the daemon's own store
(`~/.swarmery/swarmery.db`), `events` where `status='error'` and the payload
matches *"denied by your permission settings"*.

| Era | Hits | Distinct days | First | Last |
|---|---|---|---|---|
| before `22d9e18` | **19** | 8 | 2026-08-12T11:31Z | 2026-08-24T06:50Z |
| after `22d9e18` | **0** | 0 | — | — |

**The "after" number proves nothing and must not be quoted as a win.** The
commit landed roughly two and a half hours before this measurement; the whole
post-commit window holds 514 events and 10 errors of any kind. There is not
enough traffic yet to conclude anything.

**The group is not what the retro thought it was, and `LendPlanDoc` was never
going to close it.** Classifying all 68 occurrences in the store (not just the
window): **57 are `.env*` files**, 10 are `node_modules`/`dist` reads (all July,
before the window), and 1 is a Terraform `secrets/` directory. In the window
itself, 18 of 19 are `.env*` and — the part that matters — nearly all are
`.env.example` / `.env.local.example` / `.env.test.example`: **template files
that contain no secrets**. Tools: 58 `Read`, 9 `Write`, 1 `Edit`.

**Remaining cause, named and not fixed here (per the phase's instruction):** the
deny is a *credential-material* rule catching *credential-template* files.
`plugins/core/hooks/protect-sensitive-files.sh` refuses `.env*` by basename
prefix, which includes `.env.example`, and the harness's own permission layer
denies the same shape. An agent asked to document or scaffold configuration
reads `.env.example` because that is exactly the file meant to be read, and gets
refused. The fix is a narrowing — exempt `*.example` / `*.sample` / `*.template`
from the `.env*` rule (they are committed, secretless, and often the only
declaration of what variables exist) — but it touches a security-relevant
allowlist, so it belongs in its own change with its own review, not tacked onto
this phase. Filed as the phase's one follow-up.

### Verification

`make test` (`go vet ./...` + all packages) passes in `tools/swarmery`; all 12
shell suites pass; `scripts/docgen/check-coverage.sh` 136/136 documented,
0 problems; `scripts/scan-flavor.sh` `✓ clean`;
`scripts/check-plugin-requirements.sh` in sync; every manifest parses. Semver
bumped for all seven touched plugins — core 2.19.0 → 2.20.0 (marketplace
`metadata.version` tracks it), design-pack 0.2.0 → 0.3.0, infra-pack 1.2.0 →
1.3.0, iot-pack 1.1.0 → 1.2.0, jira-pack 0.5.1 → 0.6.0, uav-pack 1.1.0 → 1.2.0,
web-pack 1.1.0 → 1.2.0.
