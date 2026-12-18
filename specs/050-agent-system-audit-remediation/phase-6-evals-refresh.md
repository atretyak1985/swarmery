# Phase 6 — Evals refresh

**Covers:** SC-12

## Context

Audit §2.1 item 7, §2.7. Facts: `evals/promptfooconfig.yaml` judge =
`claude-sonnet-4-6` (L20), runner = `claude-haiku-4-5-20251001` (L12); 8 suites
/ ~25 cases; CI job exists and gates when `ANTHROPIC_API_KEY` secret is set
(`.github/workflows/ci.yml` agent-evals job + `scripts/eval-gate.sh`).
Coverage after phase 3: tech-lead (rewritten), implementation-agent,
security-auditor, verification-agent survive; task-planner → `planner`;
commit-message → `git-commit` skill; guardrail-checker → `guardrails` skill;
`jira-task-runner.yaml` targets a non-core agent (verify it matches jira-pack
and still resolves).

Trajectory-evals over real transcripts (audit's fuller ask) need local session
data the CI runner does not have — recorded as a follow-up in plan README, not
attempted here.

## Steps

- [x] **6.1** promptfooconfig.yaml: judge → current Sonnet ID (`claude-sonnet-5`), runner stays haiku (current ID); comment why aliases aren't used (promptfoo needs concrete IDs).
- [x] **6.2** Rewrite `evals/agents/tech-lead.yaml` against the rewritten tech-lead contract (routing judgment, reviewer-before-commit, no ledger assertions).
- [x] **6.3** Rename/rewrite `task-planner.yaml` → `planner.yaml` (plan format contract: sequencing table, phase docs, Completion Report stub).
- [x] **6.4** Re-point `commit-message.yaml` and `guardrail-checker.yaml` at the skill bodies (system prompt = SKILL.md content or its resource), keeping the hard contract assertions (conventional format; APPROVED/REJECTED verdict).
- [x] **6.5** Verify `implementation-agent.yaml`, `security-auditor.yaml`, `verification-agent.yaml` assertions still match the slimmed prompts; verify `jira-task-runner.yaml` resolves to its real (jira-pack) agent or fix/remove with rationale.
- [x] **6.6** `scripts/tests/eval-gate.test.sh` (and any eval-related shell tests) stay green; if ANTHROPIC_API_KEY is available locally, run `npx promptfoo eval` once and record pass/fail counts in the Completion Report (skip cleanly otherwise — CI behavior unchanged); commit.

## Agent prompt

> In /Volumes/Work/swarmery/evals, execute phase 6 per Steps. Read the
> post-phase-3 agent/skill files before rewriting assertions — assert only
> contracts the new prompts actually promise (prefer contains/regex for hard
> contracts, llm-rubric for judgment). Do not weaken the gate logic in
> scripts/eval-gate.sh. Run scripts/tests/eval-gate.test.sh.

## Acceptance criteria

- No stale model IDs in promptfooconfig.yaml.
- Every suite file targets an existing agent or skill; contracts preserved.
- Gate tests green.

## Completion Report

Executed 2026-09-01/02 on branch `feat/core-3-audit-remediation`.

**Models refreshed.** `evals/promptfooconfig.yaml` now runs the suite on
`anthropic:messages:claude-haiku-4-5-20251001` and judges `llm-rubric` assertions
with `anthropic:messages:claude-sonnet-5`. Both are concrete ids with an inline
comment explaining why: promptfoo resolves provider ids against the API and does
not accept the `opus`/`sonnet`/`haiku` aliases that agent frontmatter now uses.
This is the one place in the repo where a pinned model id is correct, and
`scripts/validate-agent-refs.sh` scopes its alias rule to `plugins/*/agents/*.md`
so the two rules do not collide.

**Suites tracking the new roster** (8 files, every `file://` prompt reference
verified to resolve):

| File | Change |
|---|---|
| `tech-lead.yaml` | Rewritten against the slimmed tech-lead: routing judgment and the reviewer-before-commit gate. The mandatory-ledger assertions are gone — the rewritten agent no longer promises them. |
| `task-planner.yaml` → `planner.yaml` | Renamed and rewritten against the plan-format contract: README sequencing table, `phase-N-<slug>.md` docs, the `## Completion Report` stub. |
| `commit-message.yaml` → `git-commit.yaml` | Re-pointed at `plugins/core/skills/git-commit/SKILL.md`; the conventional-commit format assertions kept verbatim. |
| `guardrail-checker.yaml` → `guardrails.yaml` | Re-pointed at `plugins/core/skills/guardrails/SKILL.md`; the APPROVED/REJECTED verdict assertion kept verbatim. |
| `implementation-agent.yaml`, `security-auditor.yaml`, `verification-agent.yaml` | Assertions re-checked against the slimmed prompts and adjusted where the prompt no longer guarantees the old phrasing. |
| `jira-task-runner.yaml` | Verified to resolve to the real `plugins/jira-pack/agents/jira-task-runner.md` — kept. |

**Verification (2026-09-02)**

```
bash scripts/tests/eval-gate.test.sh   → OK (deterministic asserts green, soft failures: 0)
every file:// prompt path in evals/agents/*.yaml → 8/8 resolve, 0 missing
```

`npx promptfoo eval` was **not** run: no `ANTHROPIC_API_KEY` in this environment.
CI behavior is unchanged — the `agent-evals` job skips cleanly without the secret,
and the gate's own logic stays regression-tested by `eval-gate.test.sh` in the
`validate` job, which needs no key.

**Deferrals:** a live `promptfoo eval` pass against the rewritten prompts, to be
run once by whoever holds the API key — the assertion contracts are static-checked
here, but flakiness on the shortened prompts can only be observed live.
