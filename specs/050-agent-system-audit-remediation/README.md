# Agent-system audit remediation (September 2026)

**Started:** 2026-09-01 · **Status:** archived

**Task-id:** 2026-09-01-agent-system-audit-remediation
**Source:** `/Volumes/Work/swarmery/Temp/swarmery-audit-2026-09.md` (external audit, sections 2.1–2.7, P0+P1)
**Repo:** `/Volumes/Work/swarmery` (marketplace + `plugins/core`; control plane touched only where it emits agent names in prompts)

## Objective

Fix everything the audit found broken in the agent system this week (P0) and
execute the P1 slimdown in the same effort: shrink `plugins/core` from 42
overconstrained agents (~92k words) to ≤14 judgment-style agents, move "how"
knowledge into progressively-disclosed skills, retire hook and command
duplication with native Claude Code features, refresh evals, and ship it as
core 3.0.0 with a CI gate that makes the dead-reference bug class impossible
to reintroduce.

## Architecture decisions

1. **Reference integrity becomes a CI gate, not a cleanup.** New
   `scripts/validate-agent-refs.sh` (tested by `scripts/tests/validate-agent-refs.test.sh`,
   wired into `.github/workflows/ci.yml` next to the existing frontmatter step)
   validates: `skills:` refs resolve within the owning plugin, doc paths
   referenced from component bodies exist, `model:` ∈ {opus, sonnet, haiku,
   inherit}, no `permissionMode`/unknown frontmatter fields. Exemptions live in
   an explicit allowlist inside the script; a stale exemption fails the run.
2. **Consolidation, not deletion.** 42 → 13 agents. Every removed agent maps to
   an absorber agent or a skill; the mapping table ships in
   `plugins/core/agents/README.md` (also the new home for owner/version/rationale
   metadata evicted from frontmatter).
   Roster: `tech-lead`, `implementation-agent`, `debugger`, `code-reviewer` (new,
   read-only), `security-auditor` (read-only), `verification-agent`,
   `test-writer`, `test-runner`, `researcher` (new, read-only), `planner` (new),
   `architect` (new), `ui-developer` (new), `system-improver` (kept — the
   improve-engine loop's writer).
3. **Load-bearing control-plane contracts survive.** `tech-lead` name is kept
   (planrun fallback agent, `tools/swarmery/internal/planrun/runner.go:89`);
   the workspace plan format (README + phase docs + Completion Report) moves
   into a `plan-format` skill reference so `planner` still emits what
   `wsingest` reads; `verification-agent` keeps its PASS/FAIL verdict block
   contract. `tools/swarmery/internal/planning/prompt.go:42` is updated from
   `@task-planner`/`@implementation-planner` to `@planner`.
4. **Skills carry the "how".** SKILL.md ≤500 words; overflow →
   `resources/*.md` (progressive disclosure, existing repo convention). The 8
   duplicated `commands/*.md` are deleted in favor of the same-named skills.
   Converted agents (commit-message, guardrail-checker, pr-generator,
   summary/documentation/retro closing set, sprint-review,
   founder-reality-check, sre-orchestrator) land as skills. The docs-coverage
   gate (`# How to use` + 4 subsections) continues to apply to every survivor.
5. **Hooks defer to native.** `read-before-write.sh` deleted (native check
   since CC v2.1.160); `activity-tracker.sh` + `session-budget.sh` merged into
   one script on the unmatched PostToolUse slot (one process per call instead
   of two). Everything else keeps its current matcher.
6. **Evals track the new roster.** promptfoo judge → current Sonnet ID;
   suites for removed agents are rewritten against their skill/absorber form;
   the existing CI eval job (gated on `ANTHROPIC_API_KEY`) stays the gate.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | P0 frontmatter + dead-reference fixes | `phase-1-p0-fixes.md` | — |
| 2 | Reference-integrity CI gate | `phase-2-reference-integrity-gate.md` | 1 |
| 3 | Agent consolidation 42 → 12 (incl. tech-lead rewrite) | `phase-3-agent-consolidation.md` | 2 |
| 4 | Skills progressive disclosure + command merge | `phase-4-skills-progressive-disclosure.md` | 3 |
| 5 | Hooks slimdown | `phase-5-hooks-slimdown.md` | 1 |
| 6 | Evals refresh | `phase-6-evals-refresh.md` | 3 |
| 7 | Release core 3.0.0 | `phase-7-release-core-3.md` | 1–6 |

Critical path: 1 → 2 → 3 → 4 → 7. Phases 5 and 6 can run parallel to 4.

## Risks

- **Hidden consumers of deleted agents.** Consumer projects may invoke
  `@migration-helper` etc. Mitigation: migration note in 3.0.0 release +
  old→new table in agents/README.md; name collisions resolve project-local
  first, so consumers can pin the old agent locally if needed.
- **Docs-coverage ratchet regressions.** Every rewritten/created item must keep
  `# How to use` with the 4 required ≥40-rune subsections, or CI fails.
- **wsingest legacy artifacts.** tech-lead's rewrite drops mandatory ledgers;
  `wsingest` keeps read-compat for old artifacts (no Go change needed) — verify
  `make test` in `tools/swarmery` stays green after `planning/prompt.go` edit.
- **Eval flakiness on rewritten prompts.** Shorter prompts may shift eval
  outputs; suites are updated in phase 6 against the new contracts, and the CI
  job skips without API key, so a red local eval blocks release, not CI wiring.
- **Neutrality ratchet.** All new/edited prose must stay vendor-neutral;
  run `bash scripts/scan-flavor.sh` before every commit.

## Out of scope (follow-ups, from audit P2 / §3)

- Subagent-transcript ingest for exact per-agent cost (P2.13).
- `claude agents --json` as a Sessions source; dispatcher via Agent SDK;
  verifier via `ultrareview --json` (P2.14).
- `docs/NATIVE-OVERLAP.md` + package retirement in `tools/swarmery` (P2.15).
- Hook-shim shared token + longer approvals window (P2.16).
- License decision (P2.17) — operator decision, not code.
- README repositioning (P2.18).
- Monthly model-upgrade routine + `PreModelSwitch` gate (audit §6) — needs a
  control-plane routine, follow-up task.

## Definition of Done

All SC-1…SC-14 checkboxes in `spec.md` ticked; marketplace CI green on the PR;
core 3.0.0 merged to `main`; before/after numbers recorded in each phase's
Completion Report; this plan's phase docs each carry a filled Completion Report.
