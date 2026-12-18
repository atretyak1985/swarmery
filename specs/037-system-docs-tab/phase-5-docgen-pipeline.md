# Phase 5 — Generation pipeline (`scripts/docgen/`)

Status: Done
Repo: `/Volumes/Work/swarmery` · Branch: `feat/docgen-pipeline`
Depends on: 1 · Blocks: 6 · Parallel with: 2
Estimate: 1.5d · Confidence: MEDIUM (extractor and coverage checker are measured against `scripts/check-plugin-requirements.sh`; the headless `claude -p` rewrite leg is an analogous-task estimate)

## Objective

A deterministic extractor plus an LLM rewriter that turns any of the 134 items into a
`# How to use` block, idempotently, with machine-readable provenance — so backfilling
100% is a script run plus review, not 134 hand-written docs, and re-running after an
item changes is a no-op unless the item actually changed.

## Design

Three scripts under `scripts/docgen/`, siblings of `scripts/scan-flavor.sh` and
`scripts/check-plugin-requirements.sh` (so the existing CI `bash -n` and
`shellcheck -S error` steps at `.github/workflows/ci.yml:30-46` cover them for free).

### `scripts/docgen/extract.sh <file>` — deterministic, no LLM

Emits one JSON brief on stdout. Fields:

| field | source |
|---|---|
| `path`, `kind` | path shape: `agents/*.md` → agent, `skills/*/SKILL.md` → skill, `commands/*.md` → command |
| `plugin` | second path segment under `plugins/` |
| `name` | frontmatter `name:`, else the file stem (skills: the **directory** stem — `registry.go:145`) |
| `description`, `model`, `allowed-tools` | frontmatter |
| `headings` | every heading outside fenced regions, with level |
| `invocation` | **computed, not guessed**: agent → `@<plugin>:<name>` (composite naming, `registry.go:53`); skill → `Skill(skill: "<plugin>:<name>")`; command → `/<name>` |
| `existing_examples` | the body of an existing `# Examples` / `## Usage` section if present (39/54 agents and 33/60 skills already have one) |
| `existing_block` | the current `# How to use` block, if any |
| `body_sha` | sha256 of the body minus the block, per-line rtrim, first 12 hex — the same computation as `internal/sysscan/docs.go` |
| `fm_docs` | the current `docs:` frontmatter map |

`body_sha` **must** agree with the Go implementation. That is an acceptance criterion
verified by a cross-check, not by inspection.

### `scripts/docgen/generate.sh [--force] [--dry-run] <file>...` — the LLM leg

Per file: run `extract.sh`; if `fm_docs.source_sha == body_sha` and the block is
complete and `--force` is absent, **skip** (this is the idempotency contract). Else
invoke Claude Code headless:

```
claude -p --output-format text \
  --append-system-prompt "$(cat scripts/docgen/style.md)" \
  < prompt built from: the brief JSON, the schema from
    tools/swarmery/docs/system-docs-format.md, and the full item body
```

Rules baked into `scripts/docgen/style.md`:
- Output **only** the `# How to use` block, starting with that exact heading. No prose around it.
- The `## How to invoke` fenced block must contain the `invocation` string from the
  brief **verbatim** — the model may add prose around it but may not alter it.
- Plain language, second person, English. No jargon that is not defined on the spot.
- Neutral placeholders per `docs/NEUTRALITY.md`; never a company, product or internal
  repo name.
- All 8 subsections in schema order; the 4 required ones at least 40 runes each.
- No "TBD", no "see phase N", no "similar to X".

Then splice: strip any existing block, append the new one at the end of the body,
write/refresh the frontmatter `docs:` map with `status: generated`, the freshly
computed `source_sha` and today's `updated`. Writing frontmatter must preserve key
order and the rest of the block untouched — implement it as a line-oriented splice on
the `docs:` key, **not** a YAML round-trip (a round-trip reflows folded scalars and
comments, which `internal/sysscan/frontmatter.go:19-29` explicitly tolerates in the
corpus).

`--dry-run` prints the block to stdout and touches nothing.

### `scripts/docgen/check-coverage.sh` — the gate

Walks `plugins/*/agents/*.md`, `plugins/*/skills/*/SKILL.md`, `plugins/*/commands/*.md`.
For each, checks: exactly one `# How to use` heading outside fences; all four required
`## ` subsections present with ≥ 40 runes of body. Prints one `PROBLEM: <path> — <why>`
line per failure, then `checked=N documented=M problems=K`, mirroring the voice of the
existing "Agent frontmatter" CI step (`ci.yml:47-60`). Exits non-zero when
`problems > DOCS_MAX_PROBLEMS` (env, default `0`) — the ratchet knob phase 7 uses.

Review status is **not** gated here: `status: reviewed` is a human act, tracked by the
`docs_unreviewed` info lint rule (phase 3), never by CI.

### `scripts/tests/docgen.test.sh`

Joins the existing shell-test step (`ci.yml:41-46`). Fixture-driven with a temp tree:
extract emits the right `kind`/`invocation` for all three item kinds; `body_sha` is
stable across a whitespace-only edit inside the block; `generate.sh --dry-run` writes
nothing; a second `generate.sh` run on an unchanged file is a skip;
`check-coverage.sh` flags a file missing `## Worked example` and passes a complete
one; `DOCS_MAX_PROBLEMS=1` tolerates exactly one problem.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/docgen-pipeline (branch off feat/docs-contract)

SHARED CHECKOUT — work in an isolated worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-docgen -b feat/docgen-pipeline feat/docs-contract
Run everything from /Volumes/Work/swarmery-docgen. Stage EXPLICIT paths only.

Read first, for conventions:
  scripts/check-plugin-requirements.sh   (house style: set -euo pipefail, PROBLEM: lines, exit codes)
  scripts/scan-flavor.sh                 (root resolution, token sourcing, summary line style)
  scripts/tests/protect-sensitive-files.test.sh  (shell test harness style)
  tools/swarmery/docs/system-docs-format.md      (the schema you generate against)
  tools/swarmery/internal/sysscan/frontmatter.go (why you must NOT YAML round-trip)
  docs/NEUTRALITY.md                     (what the generated prose may never contain)
  .github/workflows/ci.yml:26-60         (the bash -n / shellcheck / shell-test steps you inherit)

Tasks:
1. Write scripts/docgen/extract.sh <file> emitting the JSON brief described above
   (path, kind, plugin, name, description, model, allowed-tools, headings,
   invocation, existing_examples, existing_block, body_sha, fm_docs). Heading and
   block detection MUST skip fenced regions (``` and ~~~). Skill names come from the
   DIRECTORY stem, not the file stem. Invocation is computed from kind + plugin +
   name — never taken from prose.
2. Write scripts/docgen/style.md — the system prompt fragment carrying the schema,
   the plain-language rules, the neutrality rules, and the hard rule that the
   invocation string from the brief must appear verbatim inside `## How to invoke`.
3. Write scripts/docgen/generate.sh [--force] [--dry-run] <file>... : skip when
   fm_docs.source_sha equals body_sha and the block is complete; otherwise call
   `claude -p` with style.md appended to the system prompt and the brief + item body
   as input; splice the returned block to the end of the body; update the frontmatter
   `docs:` map (status: generated, source_sha, updated) with a LINE-ORIENTED splice —
   do not YAML round-trip the frontmatter. --dry-run prints and writes nothing.
4. Write scripts/docgen/check-coverage.sh walking the three item globs, checking one
   block + four required subsections at >= 40 runes each, printing PROBLEM: lines and
   a `checked=N documented=M problems=K` summary, exiting non-zero when problems
   exceeds ${DOCS_MAX_PROBLEMS:-0}.
5. Write scripts/tests/docgen.test.sh covering: kind+invocation for all three item
   kinds; body_sha stable across a whitespace-only edit inside the block; --dry-run
   writes nothing; a second generate run on an unchanged file skips;
   check-coverage flags a file missing `## Worked example` and passes a complete one;
   DOCS_MAX_PROBLEMS=1 tolerates one problem.
6. Cross-check body_sha against the Go implementation: run
   `cd tools/swarmery && go run ./cmd/swarmery sysscan` is NOT the right tool — instead
   write a tiny throwaway Go program under /tmp that calls
   sysscan.ParseDocs on the same fixture and prints ComputedSHA, and assert it equals
   extract.sh's body_sha for all three phase-1 fixtures. Delete the throwaway after.
   If phase 2 has not landed yet, compute the Go-side value by hand from the spec and
   record the comparison in the Completion Report as a follow-up for phase 7.

Verification commands (from /Volumes/Work/swarmery-docgen):
  bash -n scripts/docgen/extract.sh scripts/docgen/generate.sh scripts/docgen/check-coverage.sh scripts/tests/docgen.test.sh
  shellcheck -S error scripts/docgen/*.sh scripts/tests/docgen.test.sh
  shellcheck scripts/docgen/*.sh            # default severity — the stricter local signal
  bash scripts/tests/docgen.test.sh
  bash scripts/docgen/extract.sh plugins/core/agents/tech-lead.md | python3 -m json.tool
  bash scripts/docgen/generate.sh --dry-run plugins/core/commands/search.md
  git status --porcelain plugins/     # must be EMPTY after the --dry-run
  DOCS_MAX_PROBLEMS=999 bash scripts/docgen/check-coverage.sh   # records today's baseline

TICK CONTRACT. The phase doc is
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/system-docs-tab/plan/phase-5-docgen-pipeline.md
At phase start, edit that file and flip its `Status: Pending` header line to
`Status: In progress`. Then, the moment a numbered task's verification passes, edit
that same file and flip every acceptance-criteria checkbox that task satisfies from
`- [ ]` to `- [x]` — one edit per completed task, never batched at the end. When the
phase's LAST checkbox is ticked, fill the doc's `## Completion Report` section (what
shipped, commits, verification output, deviations).

Report back: the baseline `checked=N documented=M problems=K` line, one full generated
block for plugins/core/commands/search.md, and whether extract.sh's body_sha matched
the Go ComputedSHA.
```

## Acceptance criteria

- [x] `bash -n` passes on all four scripts
- [x] `shellcheck -S error scripts/docgen/*.sh scripts/tests/docgen.test.sh` exits 0
- [x] `bash scripts/tests/docgen.test.sh` exits 0 and reports ≥ 6 named cases
- [x] `extract.sh plugins/core/agents/tech-lead.md | python3 -m json.tool` exits 0 and the output has `kind: "agent"` and `invocation: "@core:tech-lead"`
- [x] `extract.sh plugins/core/skills/testing/SKILL.md` reports `name: "testing"` (directory stem) and `invocation` in `Skill(skill: "core:testing")` form
- [x] `extract.sh` on a file whose fenced bash block starts with `# something` does **not** list that line in `headings`
- [x] `generate.sh --dry-run <file>` leaves `git status --porcelain plugins/` empty
- [x] Running `generate.sh` twice on an unchanged file skips the second time (asserted in `docgen.test.sh`)
- [x] `check-coverage.sh` prints `checked=134` and a `problems=` count; `DOCS_MAX_PROBLEMS=999` exits 0 while the default exits non-zero at today's baseline
- [x] `extract.sh`'s `body_sha` equals `sysscan.ParseDocs(...).ComputedSHA` for all three phase-1 fixtures — result recorded in the Completion Report
- [x] No script hard-codes a project name or path; all resolve the repo root the way `scripts/scan-flavor.sh` does

## Completion Report

Status: 11 of 11 criteria ticked. Criterion 10 was deferred by the executor (phase 2 owned
`internal/`, so `ParseDocs` did not exist in its isolate) and was **closed by the controller**
after phase 2 landed in the same tree: `scripts/docgen/extract.sh` and
`sysscan.ParseDocs(...).ComputedSHA` agree on all three phase-1 fixtures —
`documented-agent.md` → `bf1f17459cf5`, `stale-docs-agent.md` → `ff5722f9923d`,
`documented-skill/SKILL.md` → `7031e8347e4e` — the shell values reproduced live and the Go
values pinned as constants at `internal/sysscan/docs_test.go:20-22`. Two independent
implementations of §4, zero disagreement.
Completed by: @implementation-agent · Date: 2026-08-06 · Not committed — controller owns commits.

**What shipped** (5 new files, ~830 lines, no file outside `scripts/` touched):

- `scripts/docgen/lib.sh` — the contract in one place: fence-aware line scanner (§5.1),
  guide extent (§1.3), `source_sha` (§4), subsection/coverage rules (§2), a tolerant
  line-oriented frontmatter reader, and the registry naming rules. Sourced by the other
  three so `body_sha` and the gate can never drift apart.
- `scripts/docgen/extract.sh <file>` — the deterministic JSON brief. No LLM, no writes.
- `scripts/docgen/style.md` — the system-prompt fragment: schema, plain-language rules,
  neutrality rules, and the hard rule that `invocation` appears verbatim.
- `scripts/docgen/generate.sh [--force] [--dry-run] <file>...` — skip/generate/splice.
- `scripts/tests/docgen.test.sh` — 39 named cases, offline.

Implementation is bash + embedded `node -e`, the house pattern from
`scripts/check-plugin-requirements.sh`: node is the only runtime the CI validate job is
guaranteed to have, and it gives correct JSON escaping and rune counting. No new deps.

**Verification** (all from the worktree root):

- `bash -n` on all five scripts: PASS · `shellcheck -S error`: PASS · `shellcheck` at
  **default** severity: also PASS (0 findings).
- `bash scripts/tests/docgen.test.sh` → `docgen: 39 passed, 0 failed, 0 skipped`.
- `check-coverage.sh` baseline: **`checked=134 documented=0 problems=134`**. No item in
  the corpus carries a guide yet, so the whole corpus is phase 6's backlog.
  `DOCS_MAX_PROBLEMS=999` exits 0; the default (0) exits 1.
- `generate.sh --dry-run plugins/core/commands/search.md` (through the stub seam) printed
  a complete block; `git status --porcelain plugins/` was **empty** afterwards.
- `scripts/scan-flavor.sh` → `✓ clean`.

**`body_sha` cross-check.** Criterion 10 (equality with `sysscan.ParseDocs(...).ComputedSHA`)
is **left unticked**: phase 2 owns `internal/sysscan` and `ParseDocs` does not exist in this
tree yet, so the comparison is not runnable here — the controller verifies it once phase 2
lands. What *is* proven, and pinned as three test cases, is equality with the literal values
phase 1 computed:

| fixture | `extract.sh` `body_sha` | expected |
|---|---|---|
| `agents/documented-agent.md` | `bf1f17459cf5` | `bf1f17459cf5` ✓ |
| `skills/documented-skill/SKILL.md` | `7031e8347e4e` | `7031e8347e4e` ✓ |
| `agents/stale-docs-agent.md` | `ff5722f9923d` | `ff5722f9923d` ✓ (stored value is the deliberate `000000000000`) |

**The LLM seam.** `generate.sh` never hard-calls the model. `run_llm` uses
`$DOCGEN_LLM_CMD` when set (given the style file as its argument, prompt on stdin) and
falls back to the real `claude -p --output-format text --append-system-prompt "$(cat style.md)"`
when unset. The test suite stubs it, so the whole pipeline — skip logic, splice, provenance,
and both rejection paths — runs offline and deterministically with no API cost. `DOCGEN_DATE`
pins `docs.updated` for the same reason.

**Deviations.**

1. A fifth file, `scripts/docgen/lib.sh`, was added beyond the four the phase named. The
   three scripts share the contract implementation; duplicating the scanner three ways was
   the alternative. It is a `scripts/docgen/*.sh` file, so it is already inside the CI
   `bash -n` / `shellcheck` globs.
2. The prompt embeds **§2 and §6 lifted live out of `tools/swarmery/docs/system-docs-format.md`**
   rather than the whole 278-line doc — the contract stays the source of truth and cannot
   drift, and the prompt stays bounded. Absence of the doc is tolerated.
3. `generate.sh` **validates the model's output before it goes near the file**: the block
   must pass the coverage gate and must carry `invocation` verbatim, or the file is left
   untouched and the run exits non-zero. Two test cases cover these rejection paths.
4. `DOCGEN_ROOT` overrides the resolved repo root. This is what lets the suite drive the
   real scripts against a throwaway tree; unset, everything resolves from `BASH_SOURCE`
   exactly as `scripts/scan-flavor.sh` does.

**Follow-ups for phase 6/7.** Set the `DOCS_MAX_PROBLEMS` ratchet to 134 when the gate is
wired into CI, then lower it as the backfill lands. Phase 7 should also add the Go-side
`ParseDocs` cross-check that criterion 10 describes.

---

**Controller addendum (post-review).** Review confirmed the shell side was the
*correct* implementation of §4 on trailing-CR input — Go was the one that drifted, and
Go was changed to match. Two fixes landed on this phase's files:

- `lib.sh` now reads `SWARMERY_LINT_MIN_DOCS_SECTION` (default 40, Go-equivalent strict
  validation) instead of hard-coding the rune floor, so the CI gate and the UI's
  `missing` list cannot disagree under an env override.
- `docgen.test.sh` gained a case for `generate.sh`'s in-place splice branch — a guide
  that is NOT last in the file, followed by an author's `# Appendix`. It asserts
  frontmatter key order survives, the stale `source_sha` is replaced, the block lands
  above the appendix rather than at EOF, the author's tail is byte-identical, and a
  second run SKIPs. That branch had zero coverage before; both prior write cases put
  the block at EOF.

Suite grew 39 → **56 passing cases**, 0 failed, 0 skipped.

Cross-language parity is now enforced from the Go side by
`internal/sysscan/docs_parity_test.go`, which invokes the real `extract.sh` — the
agreement recorded under criterion 10 is a test, not a one-time measurement.

Re-review verdict: spec compliance PASS, code quality PASS. Committed as `5547ed5`
together with phase 2. `shellcheck -S error` clean (and clean at default severity);
`check-coverage.sh` still reports `checked=134 documented=0 problems=134`;
`scan-flavor.sh` `✓ clean`.

**DEFERRED to phase 6/7 (not a defect):** no live model call has ever been made through
`generate.sh`. Every test drives the `DOCGEN_LLM_CMD` stub. The real `claude -p` leg is
exercised for the first time by phase 6's backfill.
