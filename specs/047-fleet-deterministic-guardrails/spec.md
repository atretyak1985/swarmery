# Spec — Fleet-wide deterministic guardrails (retro window 2026-08-11 → 2026-08-24)

## Problem

The retrospective window 2026-08-11 → 2026-08-24 produced eight recommendations for the
agent fleet. Three of them describe failures that are **deterministic and mechanically
detectable** — they do not need better judgement from a model, they need a gate that
refuses the malformed call before it costs anything:

| Evidence | Count | What actually happened |
| --- | --- | --- |
| `E:error_group: "this bash command contains multiple operations…"` | 39 blocks | Agents issued compound Bash calls; the auto-mode classifier refused them. |
| `E:rec:18` | 91 classifier refusals | Same class, counted at the recommendation level. |
| `E:rec:9` | 18 EOF errors | Inline heredocs in Bash that never terminated correctly. |
| `E:error_group: "permission for this action was denied by the claude code auto mode classi…"` | 420 min waiting | Wall-clock burnt waiting on refusals that were predictable from the command's shape. |
| `E:rec:96` | 56 isolation errors | Executors reached outside their assigned worktree root. |
| `E:agent:implementation-agent` | 81% error rate | The executor agent, dominated by the isolation class above. |
| `E:rec:80` | 4 plan-read refusals | Agents told to read a plan doc by absolute path outside the repo were refused. |
| `E:rec:94` | 3 HANDOFF writes | Work summaries written to scratch files the dashboard never reads. |
| `E:rec:16` + `E:rec:15` | 23 + 5 cases | Edit/Write against a file not read in this session — bare error, no recovery path. |
| `E:rec:52` | top group for `tech-lead` | Same read-before-write class, concentrated in one agent. |

The common shape: **the rule exists only as prose in a prompt**, so compliance is a
model's judgement call and a violation is discovered only after the tool call is
refused. The fix is to move each rule from prompt text to an executable gate with a
binary test.

The remaining five recommendations (search budget, session-length policy, quarantine of
broken agent definitions, reviewer acceptance criteria, architecture-map refresh routine)
are deliberately **out of scope** — they are policies and registry changes without a
binary predicate, and they are better measured against the baseline this plan
establishes. They get their own plan after the next retro window.

## Users and stories

- **As a dispatched executor agent**, when I write a malformed Bash call, I want to be
  refused immediately with the reason and the correct alternative, instead of waiting on
  an auto-mode classifier that will refuse me anyway with no guidance.
- **As a dispatched executor agent**, when I try to edit a file I have not read in this
  session, I want the file's contents handed back to me so my next attempt succeeds,
  instead of a bare error I have to guess my way out of.
- **As a dispatched executor agent**, I want exactly one root directory and everything I
  need — including my plan document — inside it, so that "work only in this worktree" is
  a statement I can actually obey.
- **As the operator**, I want the phase's Completion Report to appear on the dashboard
  even though the agent wrote it inside a worktree, because that section is the only
  summary the Plans page renders.
- **As the operator**, I want the guardrails to never fire on the commands this repo's
  own `CLAUDE.md` documents as canonical, because a guard that cries wolf gets disabled.

## Scope decisions carried from the interview

1. **Guardrails-first.** Only retro items 1 (Bash command shape), 2 (worktree contract)
   and 3 (read-before-write) are in this plan. Items 4-8 are explicitly deferred.
2. **Predicate for the Bash guard — ASSUMPTION.** The interview's second question
   (`bash-shape-predicate`) was not answered before PROCEED. This plan adopts
   **"mirror the classifier"**: block a compound call only when **two or more of its
   segments are mutating operations**, plus the two standalone patterns from the
   evidence (inline heredoc, `sleep` immediately before a read). Read-only pipe chains
   and a `cd <dir> && <single command>` prefix stay allowed, because both are canonical
   in this repo's own `CLAUDE.md` (`cd tools/swarmery && make test`,
   `find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error`) and a
   guard that breaks them will be switched off rather than used. If the operator wants
   the stricter "one operation per call, no exceptions" variant, it is a one-constant
   change in the guard plus new test rows — flag it before Phase 1 is executed.
3. **Warn-mode burn-in follows the existing precedent.** `protect-sensitive-files.sh`
   already documents the house pattern (`WARN-MODE BURN-IN (gate-hardening rule 1)`:
   log + `exit 0` for ~1 week, then flip to `exit 2`). The Bash-shape guard ships the
   same way; the read-before-write guard does not, because it is a *recovery* path, not
   a denial.

## Acceptance criteria

- [x] **SC-1** — An inline heredoc in a Bash command (`<<EOF`, `<<'EOF'`, `<<-EOF`) is refused by the guard with a message naming the Write tool as the alternative.
- [x] **SC-2** — A compound Bash command whose segments contain two or more mutating operations is refused with a message that names the offending segments and states "one operation per call".
- [x] **SC-3** — The commands this repo's `CLAUDE.md` documents as canonical are NOT refused: `cd tools/swarmery && make test`, `find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error`, `git log --oneline | head -20`.
- [x] **SC-4** — A `sleep` used as a prefix before reading a file or log in the same command is refused with a message stating that the read should be a separate call.
- [x] **SC-5** — An `Edit`/`Write` against a file not read in the current session returns the file's current contents on stderr and blocks that single attempt; the immediately following retry against the same file is allowed.
- [x] **SC-6** — The read-before-write guard never shadows `protect-sensitive-files.sh`: a protected path (e.g. `/repo/.env`) is still refused as protected, with the protection reason, not with the read-before-write reason.
- [x] **SC-7** — No prompt builder in `tools/swarmery/internal/**` instructs an agent to edit a document by an absolute path outside its worktree; the plan/phase document is materialized inside the worktree and referenced by a path relative to the worktree root.
- [x] **SC-8** — A Completion Report written into the in-worktree copy of a phase document lands back in the workspace document the dashboard reads, so the Plans page shows the summary rather than "no summary of the work written".
- [x] **SC-9** — A guard test enumerates every prompt-building site in `tools/swarmery/internal/**` and fails if a new or changed site reintroduces an out-of-tree absolute-path document instruction; sites legitimately exempt are listed explicitly with their reason, and a stale exemption fails the test too.
- [x] **SC-10** — `plugins/core/.claude-plugin/plugin.json` `version` is bumped and `.claude-plugin/marketplace.json` `metadata.version` matches it, so consumers adopt both hooks through `/plugin update`.
- [x] **SC-11** — All existing gates stay green: `bash -n` and `shellcheck -S error` over `plugins scripts`, `bash scripts/tests/*.test.sh`, `bash scripts/scan-flavor.sh` reporting `✓ clean`, and `cd tools/swarmery && make test`.
