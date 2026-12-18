# Spec — Agent-system audit remediation (swarmery-audit-2026-09)

## WHAT

Remediate the September 2026 external audit of the swarmery agent system
(`/Volumes/Work/swarmery/Temp/swarmery-audit-2026-09.md`), sections 2.1–2.7 and
plan items P0.1–P0.6 and P1.7–P1.12. Scope is the **agent system**
(`plugins/core` + `evals/` + marketplace CI). Control-plane items (audit P2.13–18)
are explicitly out of scope and recorded as follow-ups in the plan README.

## WHY

- Concrete breakage: `permissionMode:` is ignored by Claude Code for plugin
  subagents (42/42 agents carry it); 2 agents pin deprecated
  `claude-sonnet-4-6`; agents reference 4 docs that do not exist and 2 skills
  core does not ship; 0/42 agents restrict `tools:`.
- Systemic drift: 42 agents / ~92k words of 2025-style overconstrained prompts
  (479 `[PE/…]` tags, mandatory ledgers, minimum-query-count rules) against
  Anthropic's July 2026 guidance ("rules → judgment", progressive disclosure).
- No gate catches this class of drift, so it recurs (per standing project rule:
  close the class, not the instance).

## Acceptance criteria

- [x] **SC-1** — No `plugins/core/agents/*.md` carries `permissionMode:` frontmatter; `overlays/example/settings.snippet.json` (and its docs) show the `permissions.allow` replacement path for consumers.
- [x] **SC-2** — Every `model:` in `plugins/core/agents/*.md` is one of `opus` / `sonnet` / `haiku` / `inherit`; no deprecated or pinned model IDs (`sonnet-4-6`, `opus-4-8`, `claude-sonnet-5`, …) remain anywhere in `plugins/core` frontmatter or bodies.
- [x] **SC-3** — No component in `plugins/core` references a nonexistent doc (the 4 dead paths: `model-routing.md`, `DYNAMIC-WORKFLOWS.md`, `AGENT-WORK-DOCUMENTATION.md`, `DEPENDENCY-MAP.md` are removed or their content re-homed under `plugins/core/` and referenced via `${CLAUDE_PLUGIN_ROOT}`).
- [x] **SC-4** — Every entry under an agent's `skills:` resolves to a skill shipped by core; the cross-pack `deployment` refs and nonexistent `nextjs-migration` refs are gone.
- [x] **SC-5** — Read-only-class agents (reviewer / security auditor / researcher) declare restrictive `tools:`; unknown frontmatter fields (`autonomy`, `owner`, `version`, `docs`) are removed from all agents with their rationale preserved in `plugins/core/agents/README.md`.
- [x] **SC-6** — A CI-enforced validator (`scripts/validate-agent-refs.sh` + a test in `scripts/tests/`) fails on: unresolvable `skills:` refs, referenced-but-missing doc paths, non-alias `model:` values, and unknown frontmatter fields — with an explicit exemption list that itself fails when stale.
- [x] **SC-7** — Core roster is ≤14 agents (target roster: 13); each surviving agent's instruction body is ≤500 words (tech-lead ≤600; the `# How to use` doc block excluded from the count); zero `[PE/` tags remain in `plugins/core`.
- [x] **SC-8** — Every removed agent is either absorbed or converted to a skill, with the old→new mapping recorded in `plugins/core/agents/README.md`; no dangling references to removed agents remain in `plugins/**`, `evals/`, `scripts/`, `docs/`, or `tools/swarmery` **prompt-emitting** code (`internal/planning/prompt.go`).
- [x] **SC-9** — `tech-lead` is rewritten to route via native orchestration (small → self/implementer, medium → plan + 2–3 subagents, large → native dynamic workflows), always inserting a read-only review before commit, with no mandatory multi-journal bookkeeping (TRIAGE/MODEL ROUTE/PHASE COMPLETE lines, 7-cell ledger) in the prompt.
- [x] **SC-10** — Core skills use progressive disclosure: every `SKILL.md` ≤500 words (incl. the `# How to use` block) with overflow moved into `resources/*.md` in the same skill dir (repo convention); the 8 command/skill name duplicates (`code-quality`, `deps-check`, `env-check`, `migration-check`, `refactor-plan`, `run-plan`, `security-audit`, `test-coverage`) are collapsed to a single entry each (command file removed, skill remains invocable).
- [x] **SC-11** — `read-before-write.sh` is removed (native since CC v2.1.160); the unmatched PostToolUse pair (`activity-tracker.sh` + `session-budget.sh`) no longer spawns two processes per tool call (merged or matcher-scoped); all hook behavioral tests pass.
- [x] **SC-12** — Eval judge/provider use current model IDs (no `sonnet-4-6`); eval suites cover only agents that still exist and every converted contract (commit-message, guardrail-checker) keeps equivalent coverage against its new form; `scripts/eval-gate.sh` logic tests stay green.
- [x] **SC-13** — `plugins/core/.claude-plugin/plugin.json` bumped to `3.0.0`, marketplace `metadata.version` follows, a migration note for consumers exists, and full marketplace CI is green (JSON, shellcheck, shell tests, agent frontmatter, docs coverage, flavor scan).
- [x] **SC-14** — Before/after numbers (agent count, total agent words, `[PE/` tag count, hooks per untracked tool call, dead refs) are recorded in the phase completion reports.


## Audit of the criteria (2026-09-02, after the 3.0.0 merge)

Ticked 13 of 14. Two carry documented deviations and one genuinely failed.

**SC-5 — ticked with two deviations.** The restrictive `tools:` are in place
(and were tightened further in 3.0.1: `code-reviewer` and `security-auditor`
now scope `Bash` to read-only inspection, since an unscoped `Bash` is a write
channel and made "read-only" untrue). Deviations: (a) `docs:` was **kept**, not
removed — it is the docgen provenance block `scripts/docgen/` and `sysscan`
read, not stray metadata; (b) the rationale lives in `plugins/core/AGENTS.md`
rather than `agents/README.md`, because CI's frontmatter step globs
`plugins/*/agents/*.md` and would scan a README as an agent.

**SC-8 — ticked with the same README→AGENTS.md deviation.**

**SC-9 — ticked 2026-09-02, after core 3.0.2 closed it.** The audit below
records why it was left unticked at 3.0.0 and what closed it.

_Original finding (3.0.0):_ It requires `tech-lead` to
carry "no mandatory multi-journal bookkeeping (TRIAGE/MODEL ROUTE/PHASE
COMPLETE lines, 7-cell ledger)". The TRIAGE / MODEL ROUTE / PHASE COMPLETE
lines are gone, but point 4 of the rewritten prompt still mandates the 7-cell
ledger row verbatim (`agent | phase | verdict | loops | quality(1-5) |
mistakes | artifact` appended to `{task-dir}/logs/agents.md`), plus a
`## Loop N` section in `ORCHESTRATION.md` and a current `checkpoint.json`. The
bookkeeping did not disappear — it concentrated into one point.

The justification is real (the dashboard ingests all three artifacts), but it
is a justification for the *data existing*, not for the *model producing it by
hand*. The right home is a `SubagentStop` hook that derives the ledger row from
the subagent's transcript — verdict, loop count, artifact path are all
mechanically available — leaving only `quality(1-5)` in the prompt, which is
the one cell that is genuinely a judgment. That is tracked as a follow-up, not
retrofitted here: it is a new hook plus its behavioural test, not an edit.

Ticking SC-9 at 3.0.0 would have made the DoD say something untrue about
shipped code.

_Closed in 3.0.2._ The `SubagentStop` hook now appends the ledger row itself,
deriving agent, phase, verdict, loops and artifact from the payload —
`last_assistant_message` carries the subagent's final text, so the `VERDICT:`
line and the reported artifact path are read rather than retyped, and `loops`
is counted from the rows already in the file (which survives a compaction the
model would not). `quality(1-5)` and `mistakes` are left empty on purpose:
those are judgment, and judgment is the only thing worth prompt budget.
`tech-lead` point 4 no longer mandates writing the row.

One defect surfaced while building it, worth recording because it is the same
class the release was about: the first cut keyed the task dir off
`AGENT_TASK_ID`, and **nothing in the fleet exports that variable** —
`task-session-log.sh` has been reading it (and therefore writing nothing) for
some time. The hook would have been dead code. It now falls back to resolving
the task dir from `transcript_path`, the same way `session-summary.sh`
attributes a session to a task, and a test covers that path specifically.

The row shape is pinned from both sides: `scripts/tests/subagent-ledger.test.sh`
(8 cases) asserts what the hook writes, and `TestParseLedgerHookEmittedRow` in
`internal/wsingest/ledger_test.go` asserts the Go parser still reads it.