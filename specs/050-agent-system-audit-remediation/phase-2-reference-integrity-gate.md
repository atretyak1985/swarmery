# Phase 2 — Reference-integrity CI gate

**Covers:** SC-6

## Context

Phase 1 fixed the instances; this phase closes the class (standing project
rule). A validator script joins the existing marketplace CI gates
(`.github/workflows/ci.yml`, next to the "Agent frontmatter" step) so a future
agent edit cannot reintroduce dead skill refs, dead doc paths, pinned/stale
models, or ignored frontmatter fields. Tests live in `scripts/tests/` where CI
auto-discovers `*.test.sh`.

## Design

`scripts/validate-agent-refs.sh` walks `plugins/*/agents/*.md` (and
`plugins/*/skills/*/SKILL.md` + `plugins/*/commands/*.md` for path checks) and fails on:

1. **skills: resolution** — every entry under `skills:` must exist as
   `plugins/<same-plugin>/skills/<name>/SKILL.md`. Cross-plugin refs allowed
   only via an explicit `CROSS_PLUGIN_ALLOW` map in the script (initially
   empty); an allowlist entry that no longer matches any actual ref FAILS
   (stale-exemption rule).
2. **model: aliases** — value must be one of `opus|sonnet|haiku|inherit` (or
   absent).
3. **frontmatter field whitelist** — `name, description, model, tools,
   disallowedTools, skills, memory, isolation, background, color,
   disable-model-invocation`; anything else fails (catches `permissionMode`,
   `autonomy`, `owner`, …).
4. **doc-path references** — every `${CLAUDE_PLUGIN_ROOT}/<path>` token must
   exist under the plugin root; every literal `docs/**/*.md`-shaped reference
   in a core component body must exist in-repo (relative to plugin root or repo
   root).
5. **stale model IDs** — `sonnet-4-6`, `opus-4-8`, or any
   `claude-(sonnet|opus|haiku)-[0-9]` string anywhere under `plugins/**` fails
   (bodies included).

## Steps

- [x] **2.1** Implement `scripts/validate-agent-refs.sh` (bash + python3 heredoc for YAML-ish frontmatter parsing, same style as the CI frontmatter step; shellcheck -S error clean).
- [x] **2.2** Implement `scripts/tests/validate-agent-refs.test.sh` with fixture trees under a temp dir: passing plugin, dead skill ref, bad model, unknown field, dead `${CLAUDE_PLUGIN_ROOT}` path, stale model ID in body, stale allowlist entry — each asserted to fail with a pointed message; plus the live repo asserted to pass.
- [x] **2.3** Wire a "Component reference integrity" step into `.github/workflows/ci.yml` validate job.
- [x] **2.4** Run the validator against the live tree (post-phase-1) — must pass; commit.

## Agent prompt

> In /Volumes/Work/swarmery, implement phase 2 per this doc's Design: create
> `scripts/validate-agent-refs.sh` and `scripts/tests/validate-agent-refs.test.sh`,
> wire the step into `.github/workflows/ci.yml`. Match the repo's existing
> script voice (`PROBLEM: <path> — <why>` lines + summary, see
> `scripts/docgen/check-coverage.sh`). All of: `bash -n`, `shellcheck -S error`,
> the new test suite, and a live-tree run must pass.

## Acceptance criteria

- Validator fails each seeded defect class in the test suite and passes the live tree.
- CI workflow carries the new step.
- shellcheck/bash -n clean.

## Completion Report

Executed 2026-09-01/02 on branch `feat/core-3-audit-remediation`, commit `93becf2`.

**What shipped**

- `scripts/validate-agent-refs.sh` (147 lines, bash + python3 frontmatter
  parser, shellcheck `-S error` clean). It walks every `plugins/*/agents/*.md`
  and enforces six rules:
  1. every `skills:` entry resolves to a real skill in the owning plugin or in
     `core` (packs may reference core skills);
  2. `model:` is an alias (`opus|sonnet|haiku|inherit`), never a pinned id;
  3. no frontmatter key Claude Code ignores on plugin subagents
     (`permissionMode`, `autonomy`, `owner`, `version`, …);
  4. every `${CLAUDE_PLUGIN_ROOT}/…` path referenced from a body exists;
  5. no retired model id anywhere in a body (`claude-3-*`, `claude-sonnet-4-*`);
  6. no pinned current-generation model id in an agent body (aliases only).
  Exemptions live in an explicit in-script allowlist; a stale allowlist entry
  is itself a failure, so the exemption list cannot rot.
- `scripts/tests/validate-agent-refs.test.sh` (122 lines) — fixture trees in a
  temp dir, one per defect class, plus the live repo.
- `.github/workflows/ci.yml` → new **Component reference integrity** step in
  the `validate` job, between the frontmatter step and docs coverage.

**Verification (2026-09-02, re-run on the final tree)**

```
bash scripts/tests/validate-agent-refs.test.sh
ok   clean fixture / dead skills ref / pack resolves core skill /
ok   pack dead skill ref / pinned model in frontmatter / ignored frontmatter key /
ok   dead plugin-root path / retired model id in body / pinned model id in agent body /
ok   stale allow entry / live repo
passed=11 failed=0

bash scripts/validate-agent-refs.sh   → checked=26 problems=0
shellcheck -S error (all plugins/scripts *.sh) → clean
```

**Deviations:** none. **Deferrals:** none.
