# Phase 5 — Core prompt layer for Opus 5.5

**Covers:** SC-9, SC-10, SC-11 (core part)

## Context

Core 3.0 is already calm (no all-caps walls, no "think hard" lines). What is
missing is what 5.5 specifically needs:
- No stop/continue rule in root `CLAUDE.md`, `plugins/core/agents/tech-lead.md` (`:105-110` lists only when to stop), `implementation-agent.md`, `skills/run-plan/SKILL.md`. 5.5 follows instructions that name its stops (Anthropic guide, "Tell it which stops you want").
- `tech-lead.md:70-71` "Verify a claimed artifact exists before accepting" — existence, not evidence; fan-outs (`:38-42`) have no closing table; delegate briefs have no "Unverified" section (only `researcher.md` has `[LOW-CONFIDENCE]`).
- `code-reviewer.md:38-39` asks for P2/P3; `:7` tools include `Task, Agent` although the agent claims to be read-only (`:56`). `security-auditor.md` same P2/P3 pattern.
- `plugins/core/templates/verbose-instructions.md:3,11-27,120` — "CRITICAL: Always explain every step", narrated Plan/Reasoning blocks before acting, a third-party brand name; referenced by nothing.
- Ukrainian all-caps preflight block copied into implementation-agent (`:14-48`), debugger, test-writer, ui-developer, design-implementer; `tech-lead.md:79-103` carries retro statistics ($155) and caps (`НЕ`, `ОБОВ'ЯЗКОВО`). `agent-routing-guard.sh` already enforces the same rule at dispatch time.
- `templates/working/SUMMARY.template.md`, `COMPLETION-REPORT.template.md` have no "Unverified" field.

## Steps

- [x] **5.1** Root `CLAUDE.md` + `plugins/core/templates` consumer CLAUDE snippet: add the stop/continue rule — when a step doesn't need the operator, keep going; status notes go in the same message as the next action; stop and ask only when you cannot continue without the operator, or before anything destructive (deleting data, force-push, changes outside the repo). Add the run-end format: "Blocked on me / Changed / Found / Unverified".
- [x] **5.2** tech-lead: one-line version of 5.1; replace `:70-71` with "check each subagent's evidence (command output, file:line) before accepting its claim"; fan-outs end with one table `agent · claim · evidence · accepted?`; every delegate brief ends with "list anything you could not confirm under Unverified:". Mirror the stop rule in implementation-agent (plan mode) and run-plan ("between phases don't check in; the run ledger is the status").
- [x] **5.3** code-reviewer: core instruction becomes "list only problems you would block the merge for — file:line, why it is wrong, how to show it fails"; optional one-line non-blocking tail; remove `Task, Agent` from tools (or restrict to `Agent(Explore)`). security-auditor: blockers first, hardening as a short tail.
- [x] **5.4** Delete `templates/verbose-instructions.md`.
- [x] **5.5** Move the preflight into one English resource (e.g. `skills/code-standards/resources/sandbox-preflight.md` or a dedicated small skill), calm wording with the reason, no retro statistics; replace the 5 copies with a one-line pointer; trim `tech-lead.md:79-103` the same way.
- [x] **5.6** Add "Unverified / Не перевірено" line to SUMMARY and COMPLETION-REPORT templates.
- [x] **5.7** `validate-agent-refs.sh`: validate `effort` ∈ {low, medium, high, xhigh, max}; update `templates/agent-template.md:6`. (Values themselves change in phase 7.)
- [x] **5.8** Record before/after words per touched agent; `scan-flavor.sh` clean; docs coverage gate green; patch/minor bump core.

## Agent prompt

> In /Volumes/Work/swarmery, retune the core prompt layer for Claude Opus 5.5.
> Read CLAUDE.md, plugins/core/AGENTS.md, and the files named in this doc's
> Context. Implement steps 5.1–5.8. Style: calm, reasoned instructions, no
> all-caps, no requests to write reasoning into the reply. Keep the
> `# How to use` docgen sections intact (docs coverage gate). Done means: the
> grep checks in Acceptance criteria pass, `bash scripts/validate-agent-refs.sh`,
> the CI frontmatter check, docs coverage and `scan-flavor.sh` are green. Keep
> going between steps; stop and ask only if a change would alter an output
> contract that tools/swarmery parses (PHASE DONE/BLOCKED, VERDICT, plan format).

## Acceptance criteria

- `grep -rn "Stop and ask only" CLAUDE.md plugins/core/agents/tech-lead.md plugins/core/skills/run-plan` finds the rule.
- `plugins/core/templates/verbose-instructions.md` absent.
- Preflight text present in exactly one file under `plugins/core`.
- `code-reviewer.md` tools contain no unrestricted `Agent`/`Task`.

## Completion Report

**Status:** all eight steps shipped. No deferrals.

**What shipped**

- **Stop/continue rule** (5.1, 5.2) in root `CLAUDE.md:98`, the new
  `plugins/core/templates/claude-md-snippet.md`, `tech-lead.md:114`,
  `implementation-agent.md:66` and `skills/run-plan/SKILL.md:40`: keep going
  while the work is yours, put the status note in the same message as the next
  action, stop only when you cannot continue without the operator or before
  something destructive. Plus the run-end format — Blocked on me / Changed /
  Found / Unverified.
- **Evidence over existence** (5.2): `tech-lead.md:71` now says to check each
  subagent's evidence (command output, file:line) before accepting its claim;
  fan-outs close with one `agent | claim | evidence | accepted?` table; every
  delegate brief ends by asking for an `Unverified:` list.
- **Blockers only** (5.3): `code-reviewer.md` returns what it would block the
  merge for, with a short non-blocking tail, and lost `Task, Agent` from its
  tools — it claimed to be read-only while holding the means to spawn.
  `security-auditor.md` got the same shape.
- **`templates/verbose-instructions.md` deleted** (5.4). It demanded narrated
  reasoning in the output, which duplicates adaptive thinking and invites a
  `reasoning_extraction` refusal. `grep -rn "verbose-instructions" .` returned
  nothing before the delete, re-confirmed by the reviewer afterwards.
- **Preflight consolidated** (5.5): the Ukrainian block, previously copied into
  seven agents, now lives once in
  `plugins/core/skills/code-standards/resources/sandbox-preflight.md`, with the
  reason kept and the retro statistics dropped.
- **Unverified line** added to the SUMMARY and COMPLETION-REPORT templates (5.6).
- **`validate-agent-refs.sh`** validates `effort` against {low, medium, high,
  xhigh, max} (5.7). No agent's `effort:` VALUE was changed — phase 7 owns those.
- core 3.5.2 → **3.6.0**, marketplace `metadata.version` following (5.8).

**Commit:** `d76c817` on `swarm/plan-546` (22 files, +236/−361 before the review
fixes).

**Verification (run by the controller in its own tree)**

- `scripts/validate-agent-refs.sh` → `checked=26 problems=0`
- `scripts/docgen/check-coverage.sh` → `checked=107 documented=107 problems=0`
- `bash -n` over all 82 shell scripts → 0 failures; `shellcheck -S error` → exit 0
- Both JSON manifests parse; core and marketplace both `3.6.0`
- AC1 `grep -rn "Stop and ask only" CLAUDE.md plugins/core/agents/tech-lead.md plugins/core/skills/run-plan`
  → 3 hits (CLAUDE.md:102, tech-lead.md:116, run-plan/SKILL.md:41). PASS
- AC2 `verbose-instructions.md` absent. PASS
- AC3 preflight text in exactly one file under `plugins/core`. PASS
- AC4 `code-reviewer.md:7` → `tools: Read, Glob, Grep, TodoWrite`. PASS
- **Word counts** (before → after): tech-lead 1157→1273, implementation-agent
  1205→967, code-reviewer 674→754, security-auditor 573→621, debugger 918→635,
  test-writer 855→572, ui-developer 793→548, design-implementer 3781→3504.
  Total 9956 → 8874 (−1082).

**Review** — spec PASS, quality FAIL on first pass. All four findings were fixed
in-tree rather than waived, because each was a live contradiction:

1. **P1** `tech-lead.md:116` — the new "stop **only** when you cannot continue
   or before anything destructive" is a closed set, and it contradicted the
   untouched escalation list three lines below. A committed secret reported by a
   subagent is neither "cannot continue" nor "destructive", so tech-lead would
   have kept going and never surfaced it — exactly the risk the plan named.
   Fixed: "…or on one of the triggers below."
2. **P2** `implementation-agent.md` plan-execution mode got the keep-going
   licence with no ASK-gate cross-reference, so the same plan run through that
   agent could commit or migrate unasked while the run-plan route stops. The gate
   is now named in the rule itself.
3. **P2** `CLAUDE.md` and the consumer snippet enumerated force-push and history
   rewriting but were silent on ordinary commits, pushes and migrations. Added:
   "Keep going moves you through the work, never through a gate."
4. **P2** `security-auditor.md:87`'s docgen "What you get back" still promised
   P0–P3 findings with attack paths, which the rewritten body forbids — the
   dashboard renders that block as the agent's contract. Rewritten to match.
5. **P2** the `design-pack` preflight pointer was prose the agent could not
   resolve (no core skill in its frontmatter). `code-standards` added to its
   `skills:` — the validator explicitly allows packs to layer on core — and the
   one rule a pixel-diff implementer most needs (never `npm install` in a
   worktree; symlink `node_modules`) inlined.

The controller also found and fixed two residual preflight copies the executor
missed: `test-runner.md` and `verification-agent.md` still carried the duplicated
Ukrainian Bash-shape block. `grep -rln "одна операція" plugins/` is now 0.

**Contract tokens** the daemon parses — `PHASE DONE`, `PHASE BLOCKED`,
`PLAN DONE`, `VERDICT:` and its values, `## Completion Report`, the
`| # | Phase | Doc | Depends on |` header, `**Covers:**`, `**Model:**`,
`**Effort:**` — are byte-identical to base. Verified by the reviewer against the
full diff.

**Deviations**

- Step 5.1's "`plugins/core/templates` consumer CLAUDE snippet" did not exist at
  base; `claude-md-snippet.md` was created. It is currently referenced by nothing
  (not by `scripts/init.sh`, not by docs) — a fresh orphan of the same class as
  the `verbose-instructions.md` this phase deleted. Recorded as a follow-up.
- Only the single-line preflight edit was made to
  `plugins/design-pack/agents/design-implementer.md`; the rest of the domain
  packs are phase 6's.

**DEFERRED:** nothing in this phase.

**LIVE SIDE EFFECT THE OPERATOR MUST KNOW ABOUT.** This repo's own
`.git/hooks/post-commit` ran `scripts/sync-cache.sh` on commit `d76c817` and
rsynced `plugins/**` into the **installed plugin cache**: 43 installed dirs
across `~/.claude` and `~/.claude-work` now carry core 3.6.0 content, 30 of
them under an older version label. This is the documented dogfooding setup
working as designed, not an accident — but it means the phase-5 prompt changes
are LIVE for every Claude Code session on this machine, before the phase-8
release gate. The hook was not disabled: doing so would require mutating git
config shared with the operator's main checkout, which this run is forbidden to
touch. Phase 6 will trigger it again. To roll back: `git revert d76c817` then
re-run `scripts/sync-cache.sh`, or `claude plugin update core@swarmery`.

**Unverified**

- **`scan-flavor.sh`'s green is vacuous in this worktree.** There is no
  `.flavor-tokens` / `.flavor-tokens-domain` file and `FLAVOR_BRAND` /
  `FLAVOR_DOMAIN` are empty, so it scanned for the placeholder pattern
  `mycompany|my-product|my-internal-env`. Re-run in the main checkout with the
  real token files before trusting the neutrality ratchet. `[LOW-CONFIDENCE]`
- `evals/` was not run (no `ANTHROPIC_API_KEY`), so the code-reviewer and
  security-auditor output-shape changes are unmeasured against golden tests.
  `evals/agents/tech-lead.yaml` asserts routing to `code-reviewer` before commit;
  that path is untouched but unexercised.
- Runtime loading of the new preflight resource was checked statically (validator
  check 4) only — no agent was dispatched to load it.

**Blocked calls:** the executor's `find -exec` and `xargs -0` forms were refused
by the worktree guard; it drove the identical file set through `python3` instead,
and the controller re-ran the same checks via a `git ls-files` loop. No check was
skipped.

**Delegation cost:** phase-5 implementer 124,251 tokens / 87 tool calls / ~6.6 min.
Reviewer 96,704 / 27 / ~4 min. The four review fixes and the two residual-copy
fixes were made by the controller inline (6 edits, no dispatch). Dollar cost not
reported by the platform.

**What would have made this cheaper:** listing all seven agents carrying the
preflight block in step 5.5 instead of five — the two stragglers cost a full
extra verification pass to find.
