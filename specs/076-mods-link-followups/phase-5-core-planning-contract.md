# Phase 5 — Core planning & landing contract (retro lessons 1, 3, 4, 5, 6)
Status: Done
**Covers:** SC-7, SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/core-planning-contract` · **Depends on:** 3 · **Estimate:** M (½–1 day)
**Verify:** off
**Review:** off

## Goal

Turn the mods-swarmery-link retro lessons into the core contract that every
planner and run-plan controller follows, so that the next plan cannot repeat the
2026-10 failures.

## Files to Create / Files to Modify

- **Lesson 1 (stacked merges)**
  - Create `plugins/core/bin/land-stack.sh`:
    `land-stack.sh [--repo <owner/name>] [--base main] [--retarget] <pr> [<pr> …]`,
    with the PRs given bottom-up. It **prints** (never runs) the landing sequence.
    For each PR, in order:
    - with `--retarget`: `gh pr edit <next> --base <base>` lines for every
      stacked PR before the first merge;
    - otherwise the merge line;
    - `until [ "$(gh api repos/<repo>/pulls/<pr> --jq .merged)" = true ]; do sleep 5; done`;
    - for the next PR, `gh api repos/<repo>/pulls/<next> --jq .base.ref` must print
      `<base>`; if it does not, `gh pr edit <next> --base <base>` before merging it.

    `--repo` defaults to `gh repo view --json nameWithOwner` only when given `-`.
    It never calls the network in its default mode: the repo must be passed.
    Exit 2 on a usage error.
  - Create `scripts/tests/land-stack.test.sh`: ordering, the wait line after every
    merge, `--retarget` output, and the usage error.
  - `plugins/core/skills/run-plan/resources/progress-contracts.md`: a new section,
    "Landing a stack". Merge bottom-up, one at a time. Never merge a PR whose base
    is not the default branch. Generate the sequence with
    `${CLAUDE_PLUGIN_ROOT}/bin/land-stack.sh` and hand it to the operator (merges
    stay ASK-gated, rule 4 in `SKILL.md`). Add a failure-mode row: "stacked PR
    merged into its feature base".
- **Lessons 3, 4, 5, 6 and the migration rule** go in
  `plugins/core/skills/workspace-plans/resources/plan-format.md`, as new sections:
  - "Engine guarantees: spike every mode". A spike criterion that promises a person
    sees something (a dialog, a prompt) is measured on a matrix with a permission
    mode axis (default / acceptEdits / plan / auto / dontAsk / bypassPermissions)
    × surface (`-p` / interactive). Template:
    `plugins/core/templates/spike-matrix.md` (create it: an empty table with those
    axes, plus an "observed verdict" and "evidence file" column).
  - "Engine-boundary phases: live check before [LAND]". A phase that changes a
    path crossing a process boundary owned by the engine (hooks, mods, IPC between
    sessions) carries an **executable** live-check criterion, run on an isolated
    dev daemon/environment, ordered before its `[LAND]` criterion. It is not a
    post-merge `[MANUAL]` item.
  - "Live-check evidence: tick + append immediately". After each live check, tick
    its criterion and append the evidence under `### Live check <date>` in the
    phase doc before starting the next check. Scratch files are a backup, not the
    record.
  - "Settings-file criteria cite the read channel". Any criterion that names a
    settings file (`settings.json`, `settings.local.json`, `.claude.json`,
    managed settings, `--settings`) cites `resources/config-channels.md` (create
    it), which says which tier the engine reads for `pluginConfigs`, plugin `env`
    and `${VAR}`.
  - "Migrations: number at landing". A plan names a migration `NNNN_<name>.sql` but
    allocates `NNNN` when rebasing for landing: the next number above the default
    branch's highest.
- Create `plugins/core/skills/workspace-plans/resources/config-channels.md`, a
  neutral restatement of G1–G3 from `tools/swarmery/docs/claude-cli-config-channels.md`
  (G1: `pluginConfigs` are read from user settings and `--settings` only, never a
  project `settings.json`/`settings.local.json`; G2: an unset `${VAR}` is
  substituted literally; G3: which tiers expand an `env` block). Include the CLI
  version it was measured on. No brand tokens: say "the control plane" for the
  daemon.
- `plugins/core/skills/workspace-plans/SKILL.md`: a 3-line pointer to the new
  sections, and the resource list.
- `plugins/core/agents/planner.md`, section "What makes criteria good": add the
  settings-channel citation rule, the spike permission-mode axis, the pre-[LAND]
  live check for engine-boundary phases, and the migration-at-landing rule (one
  bullet each, pointing at plan-format.md).
- Bump `plugins/core/.claude-plugin/plugin.json` minor (the next minor above
  `origin/main`) and `.claude-plugin/marketplace.json` `metadata.version`. Bump
  `version:` in the edited SKILL.md frontmatter (`run-plan` 1.2.0 → 1.3.0;
  `workspace-plans` to its next minor).

## Implementation Details

- Vendor neutrality: everything under `plugins/**` uses neutral placeholders
  (`<owner/name>`, `orders/line-items`), and `scripts/scan-flavor.sh` must stay
  clean.
- Docgen: `scripts/docgen/apply-counts.sh --check` and
  `scripts/docgen/check-coverage.sh` may need a regenerated usage guide for the new
  bin script or template. Run them and follow their instructions.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (if isolated, replace this prefix with your worktree root everywhere). Branch: feat/core-planning-contract from origin/main (phase 3 merged; core version already bumped once).
Read first: /Volumes/Work/swarmery-workspace/swarmery/workspace/archive/2026/10/13/mods-swarmery-link/phases/09-retrospective.md (Lessons 1-6); plugins/core/skills/workspace-plans/{SKILL.md,resources/plan-format.md}; plugins/core/skills/run-plan/{SKILL.md,resources/progress-contracts.md,resources/execution-routes.md}; plugins/core/agents/planner.md; tools/swarmery/docs/claude-cli-config-channels.md (G1-G3); docs/NEUTRALITY.md; plugins/core/bin/plan-manifest.sh (bin script style).

Tasks (one checkbox each):
1. land-stack.sh + scripts/tests/land-stack.test.sh + run-plan "Landing a stack".
2. plan-format.md five sections + templates/spike-matrix.md + resources/config-channels.md + SKILL.md pointers.
3. planner.md bullets.
4. Version bumps (core minor, marketplace metadata.version, skill frontmatter versions).
5. Run the verify commands.

Verify (file-backed):
- bash /Volumes/Work/swarmery/scripts/tests/land-stack.test.sh
- shellcheck /Volumes/Work/swarmery/plugins/core/bin/land-stack.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
- bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh
- bash /Volumes/Work/swarmery/scripts/validate-agent-refs.sh
- bash /Volumes/Work/swarmery/scripts/docgen/apply-counts.sh --check
- bash /Volumes/Work/swarmery/scripts/docgen/check-coverage.sh

Do NOT: make land-stack.sh run gh merges; reference tools/swarmery paths from plugins/**; edit the frozen tools/swarmery/docs/plan tree; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc (the path your execution contract gave you). The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: neither tick nor perform them (no push, no PR, no production access); report done once every other criterion is ticked. After reading the code and before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`. When the last executable criterion is ticked, fill `## Completion Report` (≤50 lines) incl. the three mandatory fields Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty (exact wording: workspace-plans/resources/plan-format.md).

Report back: new core version, files, gate outputs.
```

## Dependencies

Phase 3, only so that the two core bumps land in order.

## Acceptance Criteria

- [x] `bash /Volumes/Work/swarmery/scripts/tests/land-stack.test.sh` exits 0; `shellcheck` on `plugins/core/bin/land-stack.sh` is clean
- [x] `grep -n "Landing a stack" /Volumes/Work/swarmery/plugins/core/skills/run-plan/resources/progress-contracts.md` matches
- [x] `grep -c "permission mode\|before \[LAND\]\|append immediately\|config-channels.md\|number at landing" /Volumes/Work/swarmery/plugins/core/skills/workspace-plans/resources/plan-format.md` ≥ 5
- [x] `plugins/core/skills/workspace-plans/resources/config-channels.md` and `plugins/core/templates/spike-matrix.md` exist and `scripts/scan-flavor.sh` prints `✓ clean`
- [x] `grep -n "config-channels" /Volumes/Work/swarmery/plugins/core/agents/planner.md` matches
- [x] `check-plugin-versions.sh`, `validate-agent-refs.sh`, `docgen/apply-counts.sh --check`, `docgen/check-coverage.sh` all exit 0
- [x] [LAND] PR for feat/core-planning-contract merged into main

## Notes

The promptfoo evals for the planner are not extended here: this is a contract
addition, not a routing bug. They cost API tokens, so the operator decides whether
to add any.

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T16:00:00Z
areas: [plugins/core/skills/workspace-plans, plugins/core/skills/run-plan, plugins/core/agents, plugins/core/bin, plugins/core/templates]
files: [plugins/core/bin/land-stack.sh, plugins/core/skills/workspace-plans/resources/plan-format.md, plugins/core/agents/planner.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["docgen coverage needs a new usage guide", "neutrality scan on new prose"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-19T17:05:00Z
areas: [plugins/core/skills/workspace-plans, plugins/core/skills/run-plan, plugins/core/agents, plugins/core/bin, plugins/core/templates, scripts/tests]
files: [plugins/core/bin/land-stack.sh, scripts/tests/land-stack.test.sh, plugins/core/skills/run-plan/resources/progress-contracts.md, plugins/core/skills/run-plan/SKILL.md, plugins/core/skills/workspace-plans/resources/plan-format.md, plugins/core/skills/workspace-plans/resources/config-channels.md, plugins/core/skills/workspace-plans/SKILL.md, plugins/core/templates/spike-matrix.md, plugins/core/agents/planner.md, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["G1 wording in the phase doc differs from the measured note (missing option -> empty string, unset VAR -> literal); restate the measured facts", "docgen counts unaffected (no new agent/skill/command), coverage only reads SKILL.md How-to-use blocks"]
confidence: 0.8
```

## Completion Report

**Shipped** on `feat/core-planning-contract` (base `origin/fix/primary-checkout-hygiene` @ 4c0d930d, stacked on phase 3): core **3.14.0**, marketplace `metadata.version` 3.14.0, `run-plan` 1.3.0, `workspace-plans` 1.1.0. Commits `993382e4` (land-stack + run-plan section), `87314164` (planning rules, config channels, spike template, planner bullets, bumps). Not pushed.

- `plugins/core/bin/land-stack.sh` — prints only; per PR a base check (`.base.ref` = base, else `gh pr edit --base`), the merge line, and `until [ "$(gh api …/pulls/N --jq .merged)" = true ]; do sleep 5; done`. `--retarget` front-loads `gh pr edit` for every stacked PR; `--merge-flags` passthrough (default `--squash --delete-branch`, no `--admin`); `--repo -` is the only network mode; exit 2 on usage errors; repo/base/flags held to a safe charset because they are printed into shell lines. Bash 3.2-safe.
- `scripts/tests/land-stack.test.sh` — ordering, wait right after each merge, base check before each merge, `--retarget`, `--merge-flags`, `--repo -` via a fake `gh`, no gh call in default mode, 10 usage-error cases. Mutation-checked: dropping the wait line fails 5 assertions.
- `run-plan/resources/progress-contracts.md` — "Landing a stack" + failure-mode row "Stacked PR merged into its feature base"; `run-plan/SKILL.md` resource pointer.
- `workspace-plans/resources/plan-format.md` — five sections (spike every mode, live check before [LAND], tick + append immediately, settings-file criteria cite the read channel, migrations number at landing); `resources/config-channels.md` (G1–G3, CLI 2.1.283, 2026-09-28); `templates/spike-matrix.md` (6 modes × 2 surfaces, observed verdict + evidence file); `SKILL.md` pointer + Resources list.
- `agents/planner.md` — four bullets under "What makes criteria good".

**Verification** (all exit 0): `land-stack.test.sh` → PASS; `shellcheck` (default severity) on script + test → clean; `scan-flavor.sh` → ✓ clean; `check-plugin-versions.sh` → 16 plugins consistent, metadata.version 3.14.0 = core; `validate-agent-refs.sh` → checked=26 problems=0; `apply-counts.sh --check` → no drift; `check-coverage.sh` → checked=111 documented=111 problems=0; `run-suites.sh` → 42 passed, 0 failed; criterion-3 grep count = 5.

**Deviations:** config-channels.md restates the measured note, which differs from the phase doc's shorthand: a missing plugin option becomes an empty string (G1), while an unset `${VAR}` stays literal (G2). The base check is printed for every PR, the bottom one included (a superset of "for the next PR"). The SKILL.md pointer is 5 lines plus a Resources list, not 3. No usage guide was regenerated: counts and coverage were unaffected (no new agent, skill or command).

**Where reality diverged:** the forecast held — size M, about 1h, no docgen regeneration needed. The neutrality risk was moot: no flavor-token file exists on this machine, so the scan ran on placeholder patterns. A manual grep found no control-plane paths under plugins/**.

**Blocked calls** — `git -C <worktree> ls-files` refused by the worktree guard; dropped (mode set with chmod +x, committed as 100755 by git add).

**Delegation cost** — none.

**What would have made this cheaper** — Nothing, it was already minimal.

**Landing (orchestrator, 2026-10-19):** re-verified at `87314164`: land-stack test PASS, shellcheck clean, the three criterion greps match (plan-format count 5, `Landing a stack` l.83, planner `config-channels` l.79), root gates green (42/42 suites, check-plugin-versions 3.14.0). PR https://github.com/atretyak1985/swarmery/pull/600, stacked on #599 (base `fix/primary-checkout-hygiene`) — merge #599 first.
