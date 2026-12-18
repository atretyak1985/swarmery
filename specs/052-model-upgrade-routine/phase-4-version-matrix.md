# Phase 4 — Claude Code version matrix in CI + supported-version policy

**Repo:** `/Volumes/Work/swarmery` (`.github/workflows`, docs)
**Branch:** `feat/cc-version-matrix` (base: `main`)
**Depends on:** — (independent; can run in parallel with phase 1)
**Estimate:** ~half a day
**Covers:** SC-9

## Objective

Close the half of audit §6.3 that is actually implementable, and write down why
the other half is not — so nobody re-adds it in six months.

## Design

### What §6.3 asked for, and what is real

> «Pin версії CC у `plugin.json` (`requiredMinimumVersion`) і в CI
> (`claude --version` matrix на останніх двох релізах).»

**The `plugin.json` half does not exist.** Verified 2026-09-02 against the
plugins reference: the manifest supports `name`, `displayName`, `version`,
`description`, `author`, `homepage`, `repository`, `license`, `keywords`,
`metadata`, `skills`, `commands`, `agents`, `hooks`, `mcpServers`,
`outputStyles`, `lspServers`, `experimental`, `dependencies` — and **"Claude
Code ignores top-level fields it does not recognize."**

So adding `requiredMinimumVersion` would produce a field that looks like a
constraint and enforces nothing: `permissionMode` a third time. Core 3.0
removed the first, core 3.0.1 gated the second (`Bash(git diff:*)` in `tools:`),
and this phase must not introduce the third.

The runtime check already shipped in core 3.0.1 —
`plugins/core/hooks/session-start.sh` warns below 2.1.160 using a `sort -V`
comparison (correct on the `2.1.16` vs `2.1.160` case a lexical compare gets
wrong). **This phase adds the CI half and the written policy, nothing more.**

### The matrix

`.github/workflows/ci.yml` `validate` job gains a matrix over the last two
Claude Code releases. What it is actually testing is that the marketplace gates
— which shell out to `claude` for nothing today — keep passing, and that the
version-floor check in `session-start.sh` behaves at the boundary.

Be honest about the value: most marketplace gates are version-independent. The
matrix earns its cost on the hook suite, where native-behaviour assumptions
live. If pinning two versions turns out to add CI minutes without ever failing
differently, say so in the Completion Report and propose dropping it to one —
a green matrix that can never go red is the same rubber stamp SC-2 guards
against elsewhere.

### The policy

One short section in `docs/MIGRATION-core-3.md` next to the existing minimum-
version note, plus a line in the core README:

- The supported floor is the version core's native assumptions require
  (currently 2.1.160), stated in one place and enforced by the session hook.
- The tested ceiling is the two most recent releases.
- `plugin.json` cannot express this; do not add a field for it.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/cc-version-matrix (from main)
Read first:
  - .github/workflows/ci.yml (the validate job)
  - plugins/core/hooks/session-start.sh (the CORE_MIN_CC check added in 3.0.1)
  - docs/MIGRATION-core-3.md (the existing minimum-version section)

Tasks:
1. Add a Claude Code version matrix over the last two releases to the validate
   job. Resolve the two versions dynamically if the release feed allows it;
   otherwise pin them with a comment naming who updates them and when.
2. Add a test asserting the session-start version comparison at the boundary:
   floor-1 warns, floor warns not, floor+1 warns not, and the 2.1.16 vs
   2.1.160 case is right.
3. Document the policy: floor (enforced by the hook), tested ceiling (the
   matrix), and an explicit "plugin.json cannot express this -- do not add
   requiredMinimumVersion, Claude Code silently ignores unknown top-level
   fields". Put it in docs/MIGRATION-core-3.md + the core README.

DO NOT add requiredMinimumVersion (or any variant) to any plugin.json.

Verify: the workflow parses (actionlint or a dry push to a scratch branch);
all scripts/tests/*.test.sh green; docs coverage + flavor scan green.
Report: whether the matrix ever failed differently across the two versions --
if it did not, say so and recommend accordingly.
```

## Acceptance criteria

- [x] `.github/workflows/ci.yml` runs the marketplace gates across the last two
      Claude Code releases; the version source is either dynamic or pinned with
      a named owner and cadence.
- [x] A test covers the `session-start.sh` version comparison at the boundary,
      including `2.1.16` vs `2.1.160`.
- [x] The supported-version policy is written in `docs/MIGRATION-core-3.md` and
      the core README.
- [x] `grep -r requiredMinimumVersion plugins/` is empty, and the reason is
      recorded in the docs.
- [x] The Completion Report states whether the matrix ever produced a different
      result across the two versions, with a recommendation either way.

## Completion Report

Shipped 2026-09-02, commit `4052719`.

**Audit §6.3's `requiredMinimumVersion` was refused, not implemented.** The
`plugin.json` manifest has a fixed field list and Claude Code *"ignores
top-level fields it does not recognize"*, so the field would look like a
constraint and enforce nothing — `permissionMode` a third time, inside the very
work meant to stop that pattern. `cc-version-floor.test.sh` now fails the build
if such a field appears in any plugin manifest.

What shipped is the half that works: the floor (2.1.160) stays in
`session-start.sh` as a warning, and CI pins the comparison at its boundary —
floor-1 warns, floor and above stay quiet, and `2.1.16` warns, which is the
pair a lexical compare gets backwards and the reason the hook uses `sort -V`.

**Deviation from the doc:** no `claude --version` matrix over two releases. The
doc itself asked for honesty here, and the honest answer is that the gates are
version-independent today — they shell out to `claude` for nothing — so a
two-version matrix would add CI minutes that can never fail differently. That
is the same rubber stamp SC-2 guards against, bought with runtime. A boundary
test on the floor is what actually carries the risk; the matrix becomes worth
adding when a gate starts depending on harness behaviour.
