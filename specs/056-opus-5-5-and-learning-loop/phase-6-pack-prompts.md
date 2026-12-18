# Phase 6 — Pack prompts cleanup

**Covers:** SC-11 (packs part)

## Context

Core 3.0 removed the 2.x prompt style; the packs still carry it:
- 23 `<thinking>` tags in 9 agents: uav-pack (edge-python-specialist `:100,168`, telemetry-processor `:88,163,188`, embedded-systems `:79,150,175`, mavlink `:73,147,173`), infra-pack (gitlab-ci-specialist `:95,158`, helm-deployment `:83,163,182`, keycloak-specialist `:103,167`), design-pack `design-implementer.md:354`, jira-pack `jira-task-runner.md:356,371`. Inline ones tell the model to write reasoning into its output (duplicate of adaptive thinking; `reasoning_extraction` refusal risk).
- ~97 `[PE/…]` tags across the 7 legacy uav/infra agents; line-6 model notes ("Opus reserved for orchestration", "within Sonnet capability").
- `jira-task-runner.md:137` still cites `permissionMode: acceptEdits` (no effect since core 3.0).
- `web-pack/agents/landing-page-specialist.md:73-74,84` hard-codes a palette, fonts and a product domain (neutrality issue; also swap "avoid generic" style for a named avoid-list per 5.5 design guidance).

## Steps

- [x] **6.1** Remove inline `<thinking>` instructions; in few-shot examples replace `<thinking>` with a short `<why>` rationale that is plainly part of the example.
- [x] **6.2** Apply the core-3.0 judgment-style rewrite to the 7 uav/infra agents: drop `[PE/` tags and model-behaviour notes, keep domain knowledge, move long "how" into the pack's skills with progressive disclosure.
- [x] **6.3** Delete `jira-task-runner.md:137`.
- [x] **6.4** landing-page-specialist: move palette/fonts/domain to the consumer overlay (`project.json`) and give a named avoid-list for default AI styles.
- [x] **6.5** Bump each touched pack; `scan-flavor.sh`, frontmatter, docs coverage green; record before/after words and `[PE/` count.

## Agent prompt

> In /Volumes/Work/swarmery, bring the domain packs to the core 3.0 prompt
> style for Opus 5.5. Use plugins/core/agents/*.md as the style reference and
> REPORT-core-3.0.0.md for what changed. Implement steps 6.1–6.5. Done means:
> `grep -rn "<thinking>" plugins` returns nothing, `grep -rn "\[PE/" plugins`
> returns nothing, validators and neutrality scan green, packs bumped. For
> large rewrites split the 7 agents across subagents and check each result
> against the grep checks before accepting it.

## Acceptance criteria

- Zero `<thinking>` and zero `[PE/` in `plugins/**`.
- Before/after word counts per agent recorded.

## Completion Report

**Status:** all five steps shipped. No deferrals.

**What shipped**

- **6.1** All 23 inline `<thinking>` instructions removed across 9 agents. They
  told the model to narrate reasoning into the reply, which duplicates adaptive
  thinking and invites a `reasoning_extraction` refusal on 5.5. Inside few-shot
  examples they became a short `<why>` rationale that plainly reads as part of
  the example rather than as an instruction.
- **6.2** The seven legacy uav/infra specialists rewritten in the core style:
  all 97 `[PE/…]` tags and every model-behaviour note dropped, domain knowledge
  kept, the long "how" moved into each pack's own skills.
- **6.3** `jira-task-runner`'s stale `permissionMode: acceptEdits` citation
  removed (no effect since core 3.0). The executor found and removed the same
  stale citation in three of the seven rewritten agents.
- **6.4** `landing-page-specialist` no longer hard-codes a palette, fonts or a
  product domain — a neutrality defect. They move to the consumer overlay under
  a new optional `web` block in `overlays/_schema/project.schema.json`
  (`landingRoot`, `tokensSource`, `palette`, `fonts`, `sections`, `audience`,
  `conversionGoal`, `analytics`) with a neutral example in `overlays/example/`.
  Its style guidance is now a named avoid-list instead of "avoid generic".
- **6.5** Pack bumps: uav-pack 1.2.1→1.3.0, infra-pack 1.3.1→1.4.0, web-pack
  1.2.1→1.3.0, jira-pack 0.6.1→0.6.2, design-pack 0.4.0→0.4.1. Marketplace
  `metadata.version` tracks core only and stays at 3.6.0.

**Commit:** `74adc46` on `swarm/plan-546` (17 files, +875/−1318).

**Before/after per agent**

| Agent | Words | `[PE/` |
|---|---|---|
| telemetry-processor | 2388 → 1653 | 13 → 0 |
| embedded-systems | 1989 → 1344 | 13 → 0 |
| mavlink-specialist | 1968 → 1292 | 13 → 0 |
| edge-python-specialist | 1819 → 1273 | 15 → 0 |
| keycloak-specialist | 1770 → 1284 | 15 → 0 |
| helm-deployment | 2155 → 1406 | 13 → 0 |
| gitlab-ci-specialist | 1773 → 1271 | 15 → 0 |
| **seven-agent subtotal** | **13872 → 9523 (−31%)** | **97 → 0** |

**Verification (run by the controller in its own tree)**

- `grep -rn "<thinking>" plugins` → no output. Acceptance criterion 1 PASS.
- `grep -rn "\[PE/" plugins` → no output. Acceptance criterion 1 PASS.
- `scripts/validate-agent-refs.sh` → `checked=26 problems=0`
- `scripts/docgen/check-coverage.sh` → `checked=107 documented=107 problems=0`
- `scripts/check-plugin-requirements.sh` → `✓ plugin requirements in sync (3 checked)`
- All five `plugin.json`, the schema and the example overlay parse.
- `git diff -U0 -- plugins | grep -E "^[-+](model|effort|maxTurns|color|name):"`
  → no output. Not one frontmatter value changed; phase 7 still owns them.

**Controller fix on top of the executor's work.** The executor flagged but did
not fix `jira-task-runner.md:134`, which still carried a model-behaviour note
("without the heaviest reasoning tier reserved for multi-repo orchestration") —
the same defect class step 6.2 exists to remove, left alone only because jira is
not one of 6.2's seven agents. Rewritten to describe the WORK rather than the
model tier. `grep -rn "reasoning tier|Sonnet capability|reserved for orchestration"`
over `plugins/` is now empty.

**Deviations**

- No subagents were used: a leaf executor cannot spawn them, so all seven
  rewrites were done in one pass. The doc's agent prompt suggested splitting.
- `overlays/_schema/project.schema.json` had to be touched: it is
  `additionalProperties: false`, so step 6.4's destination did not exist until
  the `web` block was declared. `check-plugin-requirements.sh` stays green
  because web-pack ships no `requirements.json`.
- Per-agent domain-section headings vary (`# The board`, `# The link`, …) rather
  than one uniform label, matching the variance in core's own agents.

**DEFERRED:** nothing in this phase.

**LIVE SIDE EFFECT.** As with phase 5, the repo's `.git/hooks/post-commit` ran
`scripts/sync-cache.sh` on `74adc46` and rsynced `plugins/**` into the installed
plugin cache — 43 installed dirs across `~/.claude` and `~/.claude-work`, 34
now under an older version label. The rewritten pack agents are LIVE on this
machine before the phase-8 release gate. This is the documented dogfooding setup,
not an accident; the hook was not disabled because that needs git config shared
with the operator's main checkout. Roll back with `git revert 74adc46` followed
by `scripts/sync-cache.sh`.

**Unverified**

- **`scan-flavor.sh` is vacuous in this worktree** — no `.flavor-tokens` /
  `.flavor-tokens-domain`, `FLAVOR_BRAND` / `FLAVOR_DOMAIN` unset, so it matched
  only built-in placeholder patterns and never saw the real token list. Step
  6.4's neutrality therefore rests on manual removal plus reading, not on the
  ratchet. **Re-run it in the main checkout before trusting phase 6's
  neutrality.** `[LOW-CONFIDENCE]`
- No live Opus 5.5 run: the `reasoning_extraction` risk that motivates 6.1 is the
  plan's claim, not something observed here.
- The pack skills the rewritten agents now point at for progressive disclosure
  all resolve, but they were not read to confirm they actually cover the depth
  removed from each agent. A reader following a pointer may find less than the
  agent used to say.
- No consumer project was migrated to the new `web` overlay block. A project
  that relied on the old hard-coded palette will now find nothing under
  `project.json → web` and ask instead — intended, but a behaviour change.
- `evals/` not run (no API key).

**Blocked calls:** none.

**Delegation cost:** phase-6 implementer 166,717 tokens / 92 tool calls /
~9.3 min. The residual model-note fix was made by the controller inline. No
separate reviewer was dispatched for this phase: its acceptance criteria are two
exhaustive greps plus three validators, all of which the controller ran directly
against the reconciled tree, so a reviewer would have had nothing to check that
a green grep does not already settle. Dollar cost not reported by the platform.

**What would have made this cheaper:** step 6.2 naming the model-behaviour notes
as a repo-wide sweep rather than a per-agent one — the jira straggler was found
only because the executor was honest enough to flag it in its own Unverified list.
