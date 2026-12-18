# Phase 2 — Per-rule enforcement and two new shape rules

**Covers:** SC-3
**Depends on:** Phase 1 (the counter and the decision document must exist)
**Blocks:** —

## Why

Two separate problems with the shipped guard.

**Enforcement is global when it should be per-rule.** `BLOCK_EXIT` is a single
variable governing all three rules. That couples them: the operator either
blocks everything or nothing. If `multi-mutation` turns out noisy while
`heredoc` is clean, the only available moves are to keep the clean rule
toothless or to switch the noisy one on. The guard's own header names this as
the thing that gets guards disabled.

**The largest measured error group has no rule.** The retro's biggest single
group is 47 occurrences of *"this agent is isolated in the worktree
/volumes/work/swarmery/.claude/wor…"* — an agent reaching for a path outside its
worktree root. `dispatch.contractTemplate` already warns about this in prose
("An absolute path pointing outside this root will be refused by the sandbox, so
reaching for one costs you the turn"), and it still happened 47 times. Prose in
a contract is not a gate. Similarly, the retro asks for `git -C` or absolute
paths; a bare relative-path `git` invocation from an ambiguous working directory
is the shape behind a share of the classifier refusals.

**What this phase deliberately does not do.** The retro asked to forbid `&&`,
`;` and `cd` outright. See AD-3 in the plan README: `cd tools/swarmery && make
test` is canonical in this repo's own `CLAUDE.md`, and the shipped guard already
strips a leading `cd` and counts only mutating segments for exactly that reason.
A blanket ban would refuse documented commands on day one and get the guard
switched off. This phase implements the narrow, evidence-backed version of the
request instead.

## Copy-paste agent prompt

> You are extending `plugins/core/hooks/bash-shape-guard.sh` in the swarmery
> repo at `/Volumes/Work/swarmery`. Phase 1 added a per-rule decision log and a
> flip-decision document — read both, plus the hook in full, before you start.
>
> Read also `tools/swarmery/internal/dispatch/prompt.go`, specifically
> `contractTemplate`, so the refusal text you write for the worktree rule agrees
> with the contract the agent was given. The contract says the worktree is the
> agent's one root and that everything needed has been placed inside it; your
> refusal should point at that, not contradict it.
>
> Deliver:
>
> 1. **Per-rule enforcement.** Replace the single `BLOCK_EXIT` with a per-rule
>    mechanism so each rule id is independently `warn` or `block`. Keep it
>    boring and greppable — a small mapping near the top of the file that an
>    operator can read and edit without understanding the rest. `refuse()`
>    already receives the rule id, so it can resolve its own exit code. All
>    existing rules stay in warn mode in this phase; you are building the
>    switch, not throwing it. Preserve the log format from Phase 1 — the
>    `decision` field must now reflect the per-rule setting.
>
> 2. **New rule `worktree-escape`.** Refuse a command containing an absolute
>    path that leaves the agent's worktree root. Determine the root at runtime,
>    not from a constant: prefer the hook payload's cwd if present, else
>    `${CLAUDE_PROJECT_DIR}`. Be conservative — this rule must not fire when the
>    root cannot be determined, and must not fire on paths that are merely
>    unusual. Read-only access to system paths that every toolchain needs
>    (`/usr`, `/bin`, `/opt`, `/etc`, `/tmp`, `/var/folders`, the Nix or Homebrew
>    prefixes) must not be refused — the failure this targets is reaching into
>    *another project or worktree*, not touching the OS. The refusal must name
>    the offending path, name the worktree root, and state that what the agent
>    needs has been lent inside the root.
>
> 3. **New rule `ambiguous-git`.** Refuse a `git` invocation that operates on a
>    repository by relying on an ambiguous working directory, and give the
>    `git -C <path> …` replacement in the refusal, with the path filled in from
>    what the command implies. Do not refuse `git` commands that are already
>    unambiguous (`git -C` present, or the command is clearly rooted). Do not
>    refuse read-only informational commands where the working directory is
>    harmless.
>
> 4. **Both new rules start in warn mode** and log through the Phase 1 counter,
>    and get their own rows in the flip-decision document with `not yet counted`
>    markers. This is the point of per-rule enforcement: new rules burn in
>    without touching the older ones.
>
> 5. **Tests.** For each new rule: a positive case that fires, and at least
>    three negative cases that must not fire — for `worktree-escape` include a
>    toolchain read under a system prefix, a relative path, and a path inside the
>    root; for `ambiguous-git` include an already-`-C` command and a read-only
>    query. Add a test asserting that setting one rule to block leaves the other
>    rules' decisions unchanged. Assert decisions, not exit codes.
>
> False positives are the primary risk here. When you are unsure whether a shape
> should fire, do not make it fire — a rule that is too quiet costs one retro
> line, a rule that is too loud costs the whole guard.
>
> Constraints:
> - `bash -n` and `shellcheck -S error` on everything you touch.
> - `bash scripts/scan-flavor.sh` must report `✓ clean`. Note this rule works
>   with real paths; make sure no concrete project path is baked into the script
>   or its tests in a way the neutrality scan would catch — derive them.
> - Bump `plugins/core` semver; track marketplace `metadata.version`.
> - Do not create git branches.

## Acceptance criteria

- [x] Each rule id independently resolves to `warn` or `block` through a single readable mapping near the top of the hook; `refuse()` derives its exit code from the rule id.
- [x] Setting one rule to block provably leaves every other rule's decision unchanged (asserted by test).
- [x] All pre-existing rules remain in warn mode at the end of this phase.
- [x] `worktree-escape` fires on an absolute path pointing outside the resolved worktree root, and its refusal names the path, the root, and the lending contract.
- [x] `worktree-escape` does not fire when the root cannot be resolved, on relative paths, on paths inside the root, or on read-only system/toolchain prefixes — each covered by a negative test.
- [x] `ambiguous-git` fires on a working-directory-dependent `git` invocation and returns a concrete `git -C <path> …` replacement.
- [x] `ambiguous-git` does not fire on commands already using `-C` or on read-only informational queries — each covered by a negative test.
- [x] Both new rules log through the Phase 1 counter and appear in the flip-decision document with `not yet counted` markers.
- [x] `bash -n`, `shellcheck -S error`, and `scripts/scan-flavor.sh` all pass.
- [x] `plugins/core` semver bumped and marketplace `metadata.version` tracks it.

## Completion Report

**Shipped.** Enforcement is per rule, and the two shapes behind the window's
largest error groups now have rules — both in warn mode, burning in on Phase 1's
counter.

- **Per-rule enforcement.** `BLOCK_EXIT` is gone; `rule_mode()` is a `case` with
  one arm per rule printing `warn` or `block`, sitting at the top of the file
  where an operator can edit it without reading the rest. `refuse()` resolves
  its own exit code from the rule id and records the resolved mode in the
  burn-in record, so the log says what actually happened rather than what the
  file used to say globally. All five rules ship `warn`: the switch was built,
  not thrown.
- **`worktree-escape`.** Fires on a literal absolute path that leaves the
  worktree root. The refusal names the offending path, the root, and the lending
  contract, in the same terms `dispatch.contractTemplate` uses ("everything you
  need has been placed inside") so the guard and the contract agree.
- **`ambiguous-git`.** Fires on a *mutating* git subcommand whose working
  directory is set by a **relative** `cd` in the same command, and hands back the
  filled-in `git -C <path> …` replacement. An absolute `cd`, an existing `-C`, a
  read-only query, or a bare `git` with no `cd` are all unambiguous and pass.
- **Both new rules** log through the Phase 1 counter and have `not yet counted`
  rows in `docs/GATE-HARDENING.md`.

**Four deliberate narrowings, each because a loud rule costs the whole guard.**

1. `worktree-escape` only has an opinion **inside an isolated worktree** —
   detected by the `worktrees/` path segment the worktree manager lays every
   isolated tree out under, then confirmed with `git rev-parse --show-toplevel`.
   Without this, the rule fires on an operator session that legitimately reads
   its own workspace repo and sibling checkouts: in this very repo the workspace
   lives at a sibling path one character away from the project root. That is a
   false positive on the operator's normal workflow, and it would have arrived
   with the rule.
2. If the root cannot be resolved exactly (no cwd, git cannot answer), the rule
   says nothing. It never guesses a root.
3. Only literal absolute paths are judged. The leading-context character class
   is what keeps `https://host/path` and `sed 's/a/b/'` out — there the slash
   follows `:` or a letter, not whitespace or a quote.
4. System prefixes are exempt, and the exemption list was **narrowed** during
   testing: a blanket `/var/*` swallowed real escapes, since macOS temp dirs
   (and therefore anything built under `TMPDIR`) live under `/var/folders`. It
   is now `/var/folders`, `/var/tmp`, `/var/log`, `/var/run`, `/var/cache` plus
   the `/private/…` spellings of the same.

One correctness detail worth recording: git reports the toplevel with symlinks
resolved (`/private/var/…` on macOS) while an agent writes the path it was given
(`/var/…`). Judging against one spelling refuses paths that are inside the root.
The rule keeps both — `--show-prefix` turns the cwd back into the root in its
unresolved spelling — and a test covers a subdir cwd reading a root-relative
path.

**Verification.** `scripts/tests/bash-shape-guard.test.sh` is at 77 assertions,
up from 44. New coverage: 2 positive + 8 negative cases for `worktree-escape`
(including a real `git init` worktree fixture, a subdir cwd, a URL, a sed
expression, and the no-resolvable-root case), 3 positive + 6 negative for
`ambiguous-git`, three refusal-text assertions, a test that flipping one rule to
`block` leaves the others at `0`, a test that no rule ships as `block`, and a
test that every `refuse()` rule owns an arm in `rule_mode()` rather than
inheriting the catch-all. `bash -n`, `shellcheck -S error` and
`scripts/scan-flavor.sh` (`✓ clean`) all pass. `plugins/core` 2.18.0 → 2.19.0,
marketplace `metadata.version` tracks it.
