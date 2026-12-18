# Phase 1 — Docs contract, schema & fixtures

Status: Done
Repo: `/Volumes/Work/swarmery` · Branch: `feat/docs-contract`
Depends on: — · Blocks: 2, 5
Estimate: 0.5d · Confidence: HIGH (measured against `tools/swarmery/docs/system-config-format.md`, the sibling spec that `internal/sysscan` parses verbatim)

## Objective

Freeze the machine-validated shape of a usage guide before any code parses it: the
`# How to use` block, its subsections, which are required, and the `docs:`
frontmatter provenance key. Ship the spec plus three hand-written scanner fixtures
that every later phase asserts against, so "documented" has one definition shared by
the Go parser, the linter, the generator and the CI gate.

## Design

### Files to create

**`tools/swarmery/docs/system-docs-format.md`** — sibling of `system-config-format.md`,
which `internal/sysscan/sysscan.go:9` already names as the parsing contract.
Sections: §1 heading level & placement, §2 subsection schema, §3 frontmatter
provenance, §4 `source_sha` computation, §5 parser edge cases, §6 style rules.

The canonical block (H1, matching the corpus — `plugins/core/agents/tech-lead.md`
uses `# Role`/`# Examples`, `plugins/core/skills/testing/SKILL.md` uses
`# Purpose`/`# When to use`):

```markdown
# How to use

## What it does
One short paragraph in plain language. The problem this solves for the reader.

## When to use it
2–4 bullets, each a concrete situation.

## When not to use it
2–4 bullets, each naming what to reach for instead.

## How to invoke
A fenced block with the literal invocation, then one line of prose.

## Inputs
What the caller supplies: name — what it is — required/optional.

## What you get back
Files written, the shape of the final message, side effects.

## Worked example
A fenced block: the real request, what happens, what you end up with.

## Related
Sibling items by name, one clause each on when to prefer them.
```

Required for the coverage gate (4): **What it does**, **When to use it**,
**How to invoke**, **Worked example**. Each must carry ≥ 40 runes of body.
Recommended (lint `info`, never gating): the other four.

Placement: exactly one `# How to use` H1, appended at the **end** of the body so the
generator can rewrite it idempotently. It runs to the next H1 or EOF.

Provenance in frontmatter:

```yaml
docs:
  status: reviewed        # generated | reviewed
  source_sha: a1b2c3d4e5f6
  updated: 2026-08-12
```

`source_sha` = first 12 hex of `sha256` over the markdown body **with the
`# How to use` block removed** and trailing whitespace on each line stripped, so
edits to the guide itself never mark it stale.

Parser edge cases the spec must pin down (all become phase-2 test cases):
fenced regions are skipped (a `# rebuild` comment at column 0 inside a bash fence is
**not** a heading); CRLF tolerated; heading match is case-insensitive on the text
after `# `; a second `# How to use` is a violation, not a merge; a file with no
frontmatter (`isFrontmatterStart` false) is not an item and is out of scope.

### Files to create — fixtures

Under `tools/swarmery/testdata/sysconfig/` (the tree `internal/sysscan/sysscan_test.go:19`
copies into a temp dir):

- `claude/agents/documented-agent.md` — full block, all 8 subsections, `status: reviewed`, correct `source_sha`.
- `claude/agents/stale-docs-agent.md` — block present, only the 4 required subsections, `status: generated`, deliberately wrong `source_sha`.
- `claude/skills/documented-skill/SKILL.md` — block present but **missing** `## Worked example`, and containing a fenced bash block whose first line is `# deploy the thing` (the false-heading trap).

### Gotcha

Adding these files changes the item counts asserted in
`internal/sysscan/sysscan_test.go`. Phase 2 updates those assertions; this phase
leaves them failing only if it also touches Go — it must not, so add the fixtures
**and** run the sysscan suite to record which assertions phase 2 must move.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/docs-contract

This checkout is SHARED with other Claude sessions. Work in an isolated worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-docs-contract -b feat/docs-contract origin/dev
and run everything from /Volumes/Work/swarmery-docs-contract. Stage EXPLICIT paths
only — never `git add -A`.

Read first, for conventions:
  tools/swarmery/docs/system-config-format.md   (the sibling spec's voice and structure)
  tools/swarmery/internal/sysscan/frontmatter.go (how frontmatter is actually parsed)
  tools/swarmery/testdata/sysconfig/claude/agents/global-agent.md (fixture style)
  tools/swarmery/testdata/sysconfig/claude/skills/global-skill/SKILL.md
  plugins/core/agents/tech-lead.md  (corpus heading levels — H1 for top-level sections)
  docs/NEUTRALITY.md                (no brand tokens in any prose you write)

Tasks:
1. Write tools/swarmery/docs/system-docs-format.md with sections §1 heading level &
   placement, §2 subsection schema (the 8 subsections; the 4 required ones named
   explicitly with the 40-rune minimum), §3 frontmatter `docs:` provenance
   (status/source_sha/updated), §4 source_sha computation (sha256 of the body with
   the How-to-use block removed and per-line trailing whitespace stripped, first 12
   hex), §5 parser edge cases (fenced regions skipped, CRLF, case-insensitive
   heading text, duplicate block is a violation, no-frontmatter files are not
   items), §6 style rules (plain language, second person, English only, neutral
   placeholders per docs/NEUTRALITY.md, no TBD).
2. Create tools/swarmery/testdata/sysconfig/claude/agents/documented-agent.md — valid
   frontmatter (name, description, model) plus a `docs:` block with status: reviewed
   and a source_sha you compute by hand per §4; body with a short `# Role` section
   and a complete `# How to use` block (all 8 subsections).
3. Create tools/swarmery/testdata/sysconfig/claude/agents/stale-docs-agent.md — same
   shape but only the 4 required subsections, `status: generated`, and a source_sha
   that deliberately does NOT match the body (use 000000000000).
4. Create tools/swarmery/testdata/sysconfig/claude/skills/documented-skill/SKILL.md —
   frontmatter with a description of at least 60 characters, a `# How to use` block
   that OMITS `## Worked example`, and somewhere in the body a fenced ```bash block
   whose first line is `# deploy the thing` (this is the false-heading trap phase 2
   must not match on).
5. Run `cd tools/swarmery && go test ./internal/sysscan/...` and record, in the
   phase doc's Completion Report, the exact assertions that now fail because the
   fixture counts changed. Do NOT fix them — phase 2 owns that.

Verification commands (run from /Volumes/Work/swarmery-docs-contract):
  test -s tools/swarmery/docs/system-docs-format.md
  test -s tools/swarmery/testdata/sysconfig/claude/agents/documented-agent.md
  test -s tools/swarmery/testdata/sysconfig/claude/agents/stale-docs-agent.md
  test -s tools/swarmery/testdata/sysconfig/claude/skills/documented-skill/SKILL.md
  cd tools/swarmery && go test ./internal/sysscan/... 2>&1 | tail -30
  cd /Volumes/Work/swarmery && bash scripts/scan-flavor.sh
  grep -c '^## ' tools/swarmery/testdata/sysconfig/claude/agents/documented-agent.md   # expect 8
Do NOT run `make test` — it hangs locally on a pre-existing planrun TestHealStale bug.

TICK CONTRACT. The phase doc is
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/system-docs-tab/plan/phase-1-docs-contract.md
At phase start, edit that file and flip its `Status: Pending` header line to
`Status: In progress`. Then, the moment a numbered task's verification passes, edit
that same file and flip every acceptance-criteria checkbox that task satisfies from
`- [ ]` to `- [x]` — one edit per completed task, never batched at the end. When the
phase's LAST checkbox is ticked, fill the doc's `## Completion Report` section (what
shipped, commits, verification output, deviations). If this is the plan's final
phase, also write plan/SUMMARY.md.

Report back: files created, the exact list of sysscan assertions phase 2 must
update, and the source_sha values you computed for each fixture.
```

## Acceptance criteria

- [x] `tools/swarmery/docs/system-docs-format.md` exists with all six numbered sections (`grep -c '^## §' ` ≥ 6 or equivalent heading count)
- [x] The spec names exactly 8 subsections and marks exactly 4 as required, with the 40-rune minimum stated as a number
- [x] The spec defines `source_sha` as sha256-of-body-minus-block, first 12 hex, in one unambiguous paragraph
- [x] `documented-agent.md` has 8 `## ` subsections under one `# How to use` (`grep -c '^## ' ` = 8; `grep -c '^# How to use' ` = 1)
- [x] `stale-docs-agent.md` has exactly 4 `## ` subsections and `status: generated`
- [x] `documented-skill/SKILL.md` contains a fenced bash block whose first line is `# deploy the thing`, and has no `## Worked example`
- [x] All three fixtures start with `---` on line 1 (so `isFrontmatterStart` accepts them): `head -1 <file>` = `---` for each
- [x] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [x] The Completion Report lists the exact `internal/sysscan/sysscan_test.go` assertions that fail on the new fixture counts

## Completion Report

**Shipped.** The docs contract is frozen and the three scanner fixtures exist. No Go file
was touched — phase 2 owns the assertion updates listed below.

**Files created** (4, all new):

| File | LOC |
|---|---|
| `tools/swarmery/docs/system-docs-format.md` | 278 |
| `tools/swarmery/testdata/sysconfig/claude/agents/documented-agent.md` | 64 |
| `tools/swarmery/testdata/sysconfig/claude/agents/stale-docs-agent.md` | 47 |
| `tools/swarmery/testdata/sysconfig/claude/skills/documented-skill/SKILL.md` | 49 |

**Verification** — `grep -c '^## §' docs/system-docs-format.md` = 6 (§1–§6); spec table
marks 4 `**required**` / 4 `recommended`, 40-rune minimum stated as a number;
`documented-agent.md`: `^## ` = 8, `^# How to use` = 1; `stale-docs-agent.md`: `^## ` = 4,
`status: generated`; `documented-skill/SKILL.md`: `^## ` = 7, `^## Worked example` = 0,
` ```bash ` fence at line 33 with `# deploy the thing` at line 34; `head -1` = `---` for
all three; `bash scripts/scan-flavor.sh` → `✓ clean`.

**`internal/sysscan/sysscan_test.go` + `lint_test.go` assertions phase 2 must move**
(baseline before the fixtures: suite green — `ok … 1.473s`):

| Test | Line | Now | Want (current code) |
|---|---|---|---|
| `TestScanCounts` | `sysscan_test.go:94` | `agents counts = global=7 project=2 plugin=1` | `{5 2 1}` → **{7 2 1}** |
| `TestScanCounts` | `sysscan_test.go:98` | `skills counts = global=3 project=0 plugin=1` | `{2 0 1}` → **{3 0 1}** |
| `TestScanCounts` | `sysscan_test.go:112` | `agents rows = 10` | `8` → **10** |
| `TestScanCounts` | `sysscan_test.go:123` | `agent_versions rows = 10` | `8` → **10** |
| `TestRunWatchPicksUpEdit` | `sysscan_test.go:499` | waits for `COUNT = 8`, times out at `:498` | `8` → **10** |
| `TestLintRulesFireOnFixtures/agent_dead` | `lint_test.go:81` (asserted at `:93`, `:96`) | `agent_dead total active = 9` | `7` → **9** (10 live agents, 1 marked alive) |
| `TestLintThresholdEnvOverride` | `lint_test.go:257` (asserted at `:258`) | `skill_short_description with config min=100: 4` | `3` → **4** |

`TestPluginOriginAndCollision`, `TestHooksRows`, `TestVersionOnChangeAndNoopResave`,
`TestParseErrorDoesNotStopScan`, `TestBrokenSettingsJSONKeepsRows`,
`TestDeletedOnVanishAndRestore`, `TestBusNotifications`, `TestLintLifecycle`,
`TestCollisionPrefersInstalledMarketplace` still pass unchanged.

**`source_sha` values computed per §4** (sha256 of the body with the `# How to use` block
removed, CRLF→LF, per-line trailing whitespace stripped, first 12 hex):

- `documented-agent.md` → `bf1f17459cf5` (stored)
- `documented-skill/SKILL.md` → `7031e8347e4e` (stored)
- `stale-docs-agent.md` → true value `ff5722f9923d`; **stored `000000000000`** on purpose

Normalization was proven, not assumed: an edit inside the guide, a CRLF rewrite, and
added per-line trailing whitespace all leave `bf1f17459cf5` unchanged; an edit to the
item body above the guide moves it to `fed62c3ebc1e`.

**Deviations** (3, all deliberate):

1. Worked in the controller-provided isolated worktree, not `feat/docs-contract` — no
   `git worktree add` was run, nothing committed (controller owns commits).
2. Both agent fixtures carry a `# Boundaries` **H1** (not `## `), so the
   `agent_no_boundaries` lint rule stays at 1 finding and the `^## ` counts stay exactly
   8 / 4. Without it phase 2 would also have to move `lint_test.go:74`.
3. §2 of the spec marks `## When to use it` as **required** (the phase-doc Design listed
   4 required titles but its table shape implied 3); the required set is the one the
   Design names: What it does, When to use it, How to invoke, Worked example.
