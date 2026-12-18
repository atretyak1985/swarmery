# Phase 5 — Harness lint: skill_missing_helper, always_on_budget
Status: Done
**Covers:** SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/h2-5-harness-lint` · **Depends on:** — · **Estimate:** S–M (≤1 day)
**Verify:** off
**Review:** on
**Effort:** medium

## Goal

Harness² discards a whole proposal when a skill calls a helper that did not travel with it, and treats always-on text as a budget. Swarmery's sysscan has `skill_dead`, `skill_short_description`, `claude_md_oversized` and the phase-14 first-request lints, but nothing checks that a SKILL.md's referenced files exist, and nothing turns the measured first-request size into a finding. (Harness²'s third rule — skill name must appear in the system prompt — does not apply: Claude Code triggers skills by description.)

## Files to Modify

- `tools/swarmery/internal/sysscan/lint.go` — `RuleSkillMissingHelper = "skill_missing_helper"` (warn) and `RuleAlwaysOnBudget = "always_on_budget"` (info above threshold 1, warn above threshold 2); both registered in the rule list and synced through `findings.Sync`.
- `tools/swarmery/internal/firstreq` — only a thin call from sysscan; export a threshold helper if needed. No second estimator (D12).
- testdata fixtures: a plugin with one missing and one present helper; a project fixture for the budget rule.

## Implementation Details

- `skill_missing_helper`: for each SKILL.md, extract relative references — markdown links, backticked paths starting with `./`, `scripts/`, `resources/`, `bin/`, `templates/`, and `${CLAUDE_PLUGIN_ROOT}/…` — and report those that do not resolve inside the plugin. Ignore URLs, absolute paths, and placeholders containing `<`, `>`, `{`, `}` (other than `${CLAUDE_PLUGIN_ROOT}`).
- `always_on_budget`: `firstreq.Measure(db, project, since=30d)` against `SWARMERY_ALWAYS_ON_INFO_TOKENS` / `SWARMERY_ALWAYS_ON_WARN_TOKENS` (defaults chosen from the live median and stated in the report); the finding lists the top 5 contributors from `firstreq.Estimate` and links the first-request card; a project without sessions falls back to `Estimate.Total`, labelled "estimate".
- Deterministic, offline, no LLM; do not touch other rules' rows.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/h2-5-harness-lint from main. Go module tools/swarmery.

Read first: CLAUDE.md; tools/swarmery/internal/sysscan/{lint.go,skillaudit.go} and tests; tools/swarmery/internal/findings; tools/swarmery/internal/firstreq/firstreq.go (Measure, Estimate); plugins/core/skills/*/SKILL.md for real reference shapes. Plan README D12 is the contract.

Tasks:
1. skill_missing_helper with path extraction + fixtures (URL, placeholder, ${CLAUDE_PLUGIN_ROOT}, missing, present); resolves when the file is added (test).
2. always_on_budget over firstreq.Measure with env thresholds, top-5 contributors from Estimate, estimate fallback (tests).
3. Run both rules against this repo's own plugins/ and the swarmery project (read-only DB copy); paste the finding counts into the Completion Report and fix or ticket real misses.

Verify:
- cd tools/swarmery && go test ./internal/sysscan/... ./internal/firstreq/... ./internal/findings/... -timeout 30m
- cd tools/swarmery && make test

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

None. The apply-gate warning half of SC-8 lives in phase 3.

## Acceptance Criteria

- [x] `skill_missing_helper` implemented with fixture tests; resolves when the file is added
- [x] `always_on_budget` over `firstreq.Measure` with env thresholds, top-5 from `Estimate`, estimate fallback (tests)
- [x] Both rules show on the existing config lint surface (System hub) without new UI, or with a minimal one
- [x] Findings on this repo's plugins and the swarmery project recorded; real misses fixed or ticketed
- [x] `make test` green, coverage floor held
- [x] [LAND] PR for feat/h2-5-harness-lint merged into main (#707 → 9bd4b520, 2026-11-03)

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: skills.origin
    evidence: tools/swarmery/internal/store/migrations/0008_system.sql:73
  - id: firstreq.Measure
    evidence: tools/swarmery/internal/firstreq/firstreq.go:72
  - id: firstreq.EnabledPlugins
    evidence: tools/swarmery/internal/firstreq/firstreq.go:372
  - id: firstreq.VisibleSkills
    evidence: tools/swarmery/internal/firstreq/firstreq.go:403
  - id: firstreq.ObservedMCPTools
    evidence: tools/swarmery/internal/firstreq/firstreq.go:436
  - id: mcpcfg.ReadConfigured
    evidence: tools/swarmery/internal/mcpcfg/files.go:73
  - id: Scanner.loadProjects
    evidence: tools/swarmery/internal/sysscan/sources.go:60
drift: []
checked_callers:
  - tools/swarmery/internal/sysscan/lint.go:196
  - tools/swarmery/internal/sysscan/lint.go:199
  - tools/swarmery/internal/api/system_insights.go:317
source: daemon
written_at: "2026-11-02T22:40:00Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: Scanner.loadProjects
    evidence: tools/swarmery/internal/sysscan/sources.go:60
  - id: startCostFindings pipe-path resolution
    evidence: tools/swarmery/internal/api/system_insights.go:317
  - id: skill_versions.content join
    evidence: tools/swarmery/internal/sysscan/lint.go:228
  - id: linterRules registration
    evidence: tools/swarmery/internal/sysscan/lint.go:94
drift: []
checked_callers:
  - tools/swarmery/internal/sysscan/lint.go:196
  - tools/swarmery/internal/sysscan/lint.go:199
  - tools/swarmery/internal/api/system_insights.go:294
  - tools/swarmery/internal/sysscan/sources.go:60
source: daemon
written_at: "2026-11-03T07:43:44Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-23T15:00:00Z
areas: [tools/swarmery/internal/sysscan, tools/swarmery/internal/firstreq, tools/swarmery/testdata]
files: [tools/swarmery/internal/sysscan/lint.go, tools/swarmery/internal/sysscan/lint_test.go]
size_band: S
duration_band: 30m-90m
outcome: done
risks: ["SKILL.md files reference paths in many prose shapes and false positives creep in", "sysscan has no DB handle where firstreq.Measure needs one"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-28T20:45:00Z
areas: [tools/swarmery/internal/sysscan, tools/swarmery/internal/firstreq, tools/swarmery/internal/api, tools/swarmery/web/src/pages/system, tools/swarmery/testdata]
files: [tools/swarmery/internal/sysscan/lint.go, tools/swarmery/internal/sysscan/harnesslint.go, tools/swarmery/internal/sysscan/harnesslint_test.go, tools/swarmery/internal/firstreq/firstreq.go, tools/swarmery/internal/firstreq/firstreq_test.go, tools/swarmery/internal/api/system_insights.go, tools/swarmery/web/src/pages/system/InsightsTab.tsx, tools/swarmery/testdata/harnesslint/**]
size_band: M
duration_band: 90m-3h
outcome: done
risks: ["backticked scripts/… paths in core skills name the CONSUMER repo's scripts (e.g. scripts/scan-flavor.sh), not a plugin helper — false positives unless resolution also accepts the plugin root and the self-run is used to tune", "firstreq.Breakdown has no Total and no per-item list — top-5 contributors needs a per-item ranking inside firstreq that shares Estimate's sizing (D12: one estimator)", "Estimate needs the enabled-plugin skill list; the api passes settings overlays (overlaysFor) that sysscan cannot see — the lint uses the repo/user settings layers only", "the live DB is 2.2 GB; the self-run must open it read-only and must not Sync into it"]
confidence: 0.65
```

## Decisions

- **D-3** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)
- **D-9** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

**Shipped (SC-8, lint half):** commit `b065c4e2` on `swarm/phase-45266`, cut from `32c339d4`; origin/main is one commit ahead (#704, lessons package, no overlap).
- `internal/sysscan/harnesslint.go` (new): `skill_missing_helper` (warn, target `skill:<id>`). It extracts markdown links, backticked `./ scripts/ resources/ bin/ templates/` paths and `${CLAUDE_PLUGIN_ROOT}/…` paths. URLs, every scheme (`data:`, `mailto:`), absolute and `~` paths, directory refs ending in `/` and placeholders are ignored. Fenced code blocks contribute only `${CLAUDE_PLUGIN_ROOT}` paths. A reference resolves under the skill dir plus the plugin root (plugin skills) or the project root (project skills) and must not escape them. A loose ref (`./`, `scripts/`, `bin/`) is judged only when the skill dir itself ships that directory.
- `always_on_budget` (target `always_on|<projectPath>`): input is `firstreq.Measure` (30 days, `MedianPromptTokens`). Info above `SWARMERY_ALWAYS_ON_INFO_TOKENS` (default **50000**), warn above `SWARMERY_ALWAYS_ON_WARN_TOKENS` (default **80000**; warn is clamped up to info). The message lists the top 5 from `firstreq.Contributors` and points to the project's First request card. A project with no sessions falls back to `Estimate(...).EstimatedTotal()`, labelled "estimate". Both rules are registered in `linterRules` and synced through `findings.Sync`; Config fields and env are in `sysscan.go`.
- `internal/firstreq/firstreq.go`: `Breakdown.EstimatedTotal`, `Contributors` (per item, MCP pooled per server). The sizing helpers are shared with `Estimate`, so there is still one estimator (D12).
- Surface: skill findings ride the existing per-item lint badges. `always_on_budget` is added to `startCostRules` (`internal/api/system_insights.go`), so it shows in System → Insights "start cost" with a project link. No new UI; only a `types.ts` comment changed.
- Tests: `harnesslint_test.go` (shapes, scopes, lint lifecycle incl. resolves-when-added, budget info/warn/resolved/estimate fallback, env/defaults); firstreq `TestContributorsRankAndShareEstimateSizing`; api `TestSystemInsightsStartCost` extended. Fixtures are in `testdata/harnesslint/`.

**Self-run (read-only `store.OpenReader` on the live DB, no Sync; throwaway probe test deleted):**
- This repo's `plugins/`: 70 skills checked, **1** hit: `infra-pack/helm-chart-expert` names `scripts/check-chart-sync.sh` ("lives in the chart repo") while the skill also ships its own `scripts/`. This is ambiguous for the model too. **Ticketed (follow-up):** reword to `<chart-repo>/scripts/check-chart-sync.sh` plus an infra-pack patch bump. Not done here, to keep plugin semver out of a tools phase.
- Live registry: `skill_missing_helper` **2** (the helm-chart-expert row, and ProjectA `devnext-operations` → `../../sk-docs/cicd/failure-modes.md`, a real broken link in a consumer project outside this repo, **ticketed** for its owner). The first untuned pass gave 6 repo hits and 14 registry hits, all false positives of the shapes now filtered.
- `always_on_budget` **4 info, 0 warn**: ProjectH 56.0k, WorkCo 64.8k, ProjectA 58.3k, swarmery 57.3k (228 sessions). Medians across the 11 measured projects run 34k–65k. CLAUDE.md, MCP and skills explain only ~12–24k of that; the rest is system prompt and built-ins. These numbers set the defaults.

**Verification:**
- `go test ./internal/sysscan/... ./internal/firstreq/... ./internal/findings/... -timeout 30m` → ok / ok / ok.
- Coverage: sysscan 83.9%, firstreq 91.1% (floor 70%).
- `make test`: vet passed and every package passed except `internal/phaserun` (5 `TestStart_*`) and `internal/api` `TestPhaseRun_OptionalBody_StartsRunAsBefore`. Root cause is environmental: this run inherits the daemon's `SWARMERY_ROUTE_PHASERUN=active` + `SWARMERY_ROUTE_POLICY`, which routes to haiku. With those two unset, `go test ./internal/phaserun` → ok (140s) and the api test → ok.

**Deviations:**
- Contributors and `EstimatedTotal` were added to firstreq (allowed by the plan as an "export a helper if needed").
- The budget lint reads plugins from the user and repo settings layers only. The API's daemon-side overlays are invisible to sysscan, so an overlay-only plugin's skills are not counted.
- Decision D-3 (allow protected paths) was not exercised: the guard refused only a read of `.swarmery/plan`, and the doc was edited through the Edit tool.

**Found:** the phaserun/api tests are not isolated from `SWARMERY_ROUTE_*` env. Every daemon-dispatched run will see these failures; the tests should `t.Setenv` them empty.

**Delegation cost:** none (no subagents). **Cheaper next time:** the tool display masks `X = <number>` lines, and copying them back wrote the mask into source once (caught by the build). Write constants without echoing masked lines.

**Continuation run (2026-11-03):** the local branch had been reset to `32c339d4` while `b065c4e2` was still on `origin/swarm/phase-45266`. Restored with `git merge --ff-only b065c4e2`, with no new code. Re-verified: the phase verify command → sysscan/firstreq/findings ok. `make test` with `SWARMERY_ROUTE_PHASERUN`/`SWARMERY_ROUTE_POLICY` unset → vet + every package ok.

**Where reality diverged:** M as forecast. Most of the time went to false-positive tuning against the live self-run, the top risk named in the forecast.
