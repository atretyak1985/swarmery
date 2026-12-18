# Phase 3 — Workspace order: naming standard, mandatory-tick contracts, agent-work.sh lifecycle

- **Repo:** `/Volumes/Work/swarmery` — `plugins/core/**`, root `CLAUDE.md`, `evals/**`; plus the user-global `~/.claude/CLAUDE.md` (edit approved by the user in this task)
- **Branch:** `feat/plans-lifecycle` (parallelizable with Phase 1 — no shared files)
- **Depends on:** — (independent of the daemon work)
- **Estimate:** 0.5–1 d · confidence HIGH (markdown + bash only)

## Objective

Standardize the workspace so the platform can rely on it: (1) one naming scheme — top-level docs are **Phases** (`phase-N-<slug>.md`, both planners; a phase's inner **Steps** are its acceptance-criteria checkboxes), leaf task folders are kebab slugs **without** a date prefix; (2) a hard executor contract — a phase is not complete until its checkboxes are ticked in the phase doc (this is what actually fills the Plans page progress); (3) `agent-work.sh` lifecycle parity with the new UI (pause / resume / restore); (4) promptfoo eval cases pinning both contracts.

## Design

### 1. Planner naming — `plugins/core/agents/task-planner.md`, `plugins/core/agents/implementation-planner.md`

- `task-planner.md` (structure section, lines ~23-80): output docs renamed `step-01-*.md` → `phase-1-*.md` … keeping the flat layout; every textual mention of "step doc" for the top-level unit becomes "phase doc"; inside a phase, the acceptance-criteria checkboxes are referred to as its **Steps**. The plan `README.md` requirements gain a mandatory phase-sequencing table in the ingester-parseable shape (header cells the daemon's `phaseTableCols` recognizes — `internal/wsingest/epics.go:74-96`; Doc cell wraps the filename in backticks):

```markdown
| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Types & schema | `phase-1-types-schema.md` | — |
| 2 | Backend logic | `phase-2-backend-logic.md` | 1 |
```

- `implementation-planner.md` (already `phase-N`): add the same explicit table-shape requirement (its current "phase sequencing table" prose does not pin the header cells), and in the workspace-path rule (line ~26) make the leaf rule unambiguous: "leaf folder = lowercase kebab slug **without a date prefix** (the date lives only in the `YYYY/MM/DD` path); the canonical task-id `yyyy-mm-dd-slug` is derived, never encoded in the folder name".
- `manifest.json` conventions in both agents: `"file"` values follow the `phase-N-<slug>.md` pattern.
- Do NOT touch `wsingest` regexes — `phaseDocRe` already accepts both `phase-` and `step-` files, so legacy plans keep rendering.

### 2. Mandatory-tick contract — `plugins/core/agents/implementation-agent.md`, `plugins/core/agents/tech-lead.md`, `plugins/core/skills/run-plan/SKILL.md`

Add the same normative block (adapted to each doc's voice) at the point where each describes completing a step/phase:

```markdown
**Progress contract (hard gate).** A phase is NOT complete until every satisfied
acceptance criterion in its phase doc is flipped `- [ ]` → `- [x]` (Edit tool,
plan doc in the workspace task dir). Tick immediately after verification of each
criterion — not in a batch at the end. When you accept delegated work from a
subagent, YOU tick the boxes as part of acceptance. The platform derives all
plan progress from these checkboxes; untracked completion = invisible completion.
Criteria that were NOT satisfied stay unticked — never tick to "close out" a phase.
```

- `implementation-agent.md`: strengthen the existing tick instruction (lines ~121-124) into this gate; the `STEP NN COMPLETE` ledger line additionally requires the tick to have happened first.
- `tech-lead.md`: add to the phase-acceptance flow (where subagent results are reviewed).
- `run-plan/SKILL.md`: in the per-phase review loop, "review clean" now includes "phase-doc checkboxes ticked" before the ledger line `phase N: review clean …` may be written.

### 3. `agent-work.sh` v5.3 — `plugins/core/bin/agent-work.sh`

New subcommands (mirror `cmd_complete`'s structure, lines 163-213; reuse `_task_dir`/`_latest_task_id` helpers):

- `pause <id|--latest>` — sed the card README status value `active` → `paused` (same in-place edit style `cmd_complete` uses for `active` → `done`); print confirmation.
- `resume <id|--latest>` — `paused` → `active`.
- `restore <id|--latest>` — inverse of `complete`'s move: locate the task under `archive/YYYY/MM/DD/<slug>`, move it back to `working/YYYY/MM/DD/<slug>`, set status → `active`, reset the completion date to `—`, prune empty archive parents, call `cmd_index`.
- `archive` — register as an alias of the existing `complete` (case-statement fallthrough) so UI vocabulary and CLI vocabulary match.
- Bump the version header to 5.3 and extend the usage/help text. Keep `shellcheck -S error` clean (repo floor) and aim for zero default-severity findings.

### 4. Rules docs — root `CLAUDE.md` + `~/.claude/CLAUDE.md` §11

- Root `CLAUDE.md` "Work artifacts (hard rule)" section: replace "leaf folder = kebab slug" with "leaf folder = kebab slug **without a date prefix** (date lives only in the `YYYY/MM/DD` path; `yyyy-mm-dd-slug` is derived)". Add one sentence: "Top-level plan docs are `phase-N-<slug>.md`; a phase's Steps are its acceptance-criteria checkboxes; the plan README must carry the `| # | Phase | Doc | Depends on |` sequencing table."
- `~/.claude/CLAUDE.md` §11: same two clarifications in the Location/Structure bullets (it currently reads "leaf folder = lowercase kebab slug; canonical task-id = yyyy-mm-dd-slug", which agents have been mis-reading as "encode the date in the folder name").

### 5. Evals — `evals/`

Two new promptfoo cases following the existing suite layout (read `evals/` first — reuse whichever config file carries the `tech-lead` golden tests; prefer `contains`/`regex` asserts per repo convention):

- **task-planner naming:** prompt = a small feature planning request; asserts: output references `phase-1-` (regex `phase-\d+-[a-z0-9-]+\.md`), does NOT match `step-\d{2}-` for new docs, and includes the `| # | Phase | Doc | Depends on |` header row.
- **implementation-agent tick contract:** prompt = a step-completion scenario (criteria satisfied, doc path given); asserts: output states flipping `- [ ]` → `- [x]` in the phase doc before/with the `STEP` completion ledger line (regex on `- \[x\]` or an explicit tick statement).

Runs stay manual (`cd evals && npx promptfoo@latest eval` — needs `ANTHROPIC_API_KEY`); CI does not run them.

### 6. Versioning — `plugins/core/.claude-plugin/plugin.json` + `.claude-plugin/marketplace.json`

Minor-bump core's semver (agent/skill contract additions, backward-compatible); mirror it into the marketplace `metadata.version` (tracks core per repo convention).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery (branch feat/plans-lifecycle). Scope: plugins/core/**, CLAUDE.md (repo root), evals/**, plus ONE file outside the repo: ~/.claude/CLAUDE.md (§11 only — the user approved this edit).

Read first:
1. plugins/core/agents/task-planner.md and implementation-planner.md (whole files)
2. plugins/core/agents/implementation-agent.md lines 60-130, tech-lead.md (phase-acceptance flow), plugins/core/skills/run-plan/SKILL.md (review loop + ledger)
3. plugins/core/bin/agent-work.sh (whole file — you extend it; note _task_dir/_latest helpers and cmd_complete)
4. /Volumes/Work/swarmery/tools/swarmery/internal/wsingest/epics.go lines 70-100 (phaseTableCols — the table header cells your README standard must match; do NOT edit this file)
5. CLAUDE.md (repo root) "Work artifacts" section; ~/.claude/CLAUDE.md §11
6. evals/ directory (existing promptfoo suite layout and assert style)
7. The phase doc you were given — the design section is binding, including the exact normative "Progress contract" block.

Tasks (in order):
1. task-planner.md: phase-N naming, Steps=checkboxes vocabulary, mandatory parseable sequencing table (use the design's example verbatim as the doc's example).
2. implementation-planner.md: pin the table header shape; make the leaf-without-date rule explicit.
3. Insert the Progress contract block into implementation-agent.md, tech-lead.md, run-plan/SKILL.md at the completion/acceptance points per design.
4. agent-work.sh: add pause/resume/restore + archive alias, version 5.3, help text; run `bash -n` and `shellcheck -S error` (must be clean), then exercise each new subcommand against a throwaway task created with `AGENT_WORKSPACE_ROOT=$(mktemp -d) AGENT_PROJECT=test bash plugins/core/bin/agent-work.sh init smoke` (init → pause → resume → complete → restore → cleanup the tmpdir).
5. Update both CLAUDE.md files per design (§11 wording; repo Work-artifacts section).
6. Add the two promptfoo cases per design in the existing suite files.
7. Bump plugins/core/.claude-plugin/plugin.json semver (minor) and marketplace metadata.version; validate both with node -e "JSON.parse(require('fs').readFileSync('<file>'))".
8. Run bash scripts/scan-flavor.sh — must report ✓ clean (you touched plugins/**).

Verification:
- bash -n + shellcheck -S error on agent-work.sh: clean
- Subcommand smoke transcript (init/pause/resume/complete/restore in a tmpdir): statuses and dir moves correct
- JSON manifests parse; scan-flavor.sh ✓ clean
- git grep -n "step-01" plugins/core/agents/task-planner.md returns nothing

Report back: files touched, the smoke transcript, shellcheck/scan outputs. Then flip the acceptance-criteria checkboxes below to [x] in THIS phase doc for every criterion you verified.
```

## Acceptance criteria

- [x] `task-planner.md` mandates `phase-N-<slug>.md` docs + the `| # | Phase | Doc | Depends on |` README table; no `step-NN` naming remains for new output
- [x] `implementation-planner.md` pins the same table header and the leaf-without-date rule
- [x] The verbatim Progress-contract block is present in `implementation-agent.md`, `tech-lead.md`, and `run-plan/SKILL.md` at their completion/acceptance points
- [x] `agent-work.sh` 5.3 ships `pause` / `resume` / `restore` / `archive`-alias; `bash -n` + `shellcheck -S error` clean; tmpdir smoke transcript shows correct status edits and zone moves both ways
- [x] Repo `CLAUDE.md` and `~/.claude/CLAUDE.md` §11 both state leaf-without-date + Phase/Step vocabulary + mandatory sequencing table
- [x] Two promptfoo cases (task-planner naming, implementation-agent tick contract) exist in the evals suite with regex/contains asserts
- [x] Core `plugin.json` semver minor-bumped and marketplace `metadata.version` matches; both JSON-parse; `scan-flavor.sh` ✓ clean
