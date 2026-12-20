# Phase 9 — Docs, the orchestrator skill and the autopilot policy text
Status: In progress
**Covers:** SC-10
**Depends on decisions:** D-1, D-2
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 5, 6, 8 · **Estimate:** S
**Verify:** off
**Review:** off
**TDD:** off — documentation, a code comment and a version bump; no behaviour changes
**Effort:** medium

## In plain words

Після попередніх фаз автопілот поводиться інакше, ніж описано в документації: вона досі каже, що злиття завжди робить людина. Ця фаза оновлює посібник із планів (англійською й українською), опис злиття фаз, коментар із правилами автопілота в коді та інструкцію для оркестратора в основному плагіні. Скрізь має бути сказано одне: на автопілоті демон зливає зелену фазу сам, червону виправляє далі і ніколи не знімає перевірок, а до оператора доходить лише те, що вичерпало ліміт. Оскільки змінюється файл плагіна, його версія піднімається.

## Goal

Every place that tells a reader or an agent who merges under autopilot says the daemon does, when green (SC-10).

## Out of scope

- No behaviour change, no Go logic change (only the comment block at the top of `autopilot.go`).
- No other plugin, agent or skill.
- No rewrite of unrelated guide sections.

## Files to Create / Files to Modify

- Modify `tools/swarmery/docs/guides/guide-plans.md` (~lines 300-330, the autopilot paragraph: "Merging is never the autopilot's: it opens change requests and a human…") and `tools/swarmery/docs/guides/uk/guide-plans.md` (the matching paragraph) — the daemon merges a green phase; what "green" means; it reruns a failed test-first check once, answers `rerun-check`/`repeat` itself, opens the follow-up for a phase merged with a failing verdict, never waives; the 3-answer budget and the one item; a refresh click on an autopilot plan can merge.
- Modify `tools/swarmery/docs/landing.md` — a short "Autopilot merge" section: the gate (AD-7), `--match-head-commit`/`--sha`, the `(auto: merge)` decision line, the `refs/swarmery/wip/…` refs a stopped run leaves.
- Modify `tools/swarmery/internal/phaserun/autopilot.go` — the "What stays the operator's" comment block (lines 12-22): keep every bullet; add that the daemon itself answers `rerun-check` and `repeat` (autoanswer.go) and merges a green phase (landpoll automerge) under the amended C-5, and that waivers stay refused (D-2).
- Modify `plugins/core/skills/run-plan/resources/daemon-orchestration.md` — lines ~9, ~15, ~80-87, ~94-132: under autopilot the daemon merges; the controller still never merges, opens the PR and moves on; without autopilot "Never merge. A human merges." stays.
- Modify `plugins/core/.claude-plugin/plugin.json` — minor semver bump (a behaviour-describing skill change).
- Modify `.claude-plugin/marketplace.json` — `metadata.version` equal to the new core version (C-4).

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) — phases 5, 6 and 8 must be in.
Read first: CLAUDE.md, specs/constitution.md (C-4 and the amended C-5), specs/099-autopilot-self-closing/README.md and spec.md (SC-10), this doc; then the Completion Reports of phases 5, 6, 7 and 8 in this plan dir, so the docs describe what shipped, not what was planned.
Tasks: the Files section. Ukrainian copy in uk/guide-plans.md is a translation of the English change, not a new text.
Do NOT: change Go logic, touch other plugins, or describe behaviour a Completion Report says was not implemented.
Verify:
  bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
  bash /Volumes/Work/swarmery/scripts/validate-agent-refs.sh
  bash /Volumes/Work/swarmery/scripts/docgen/apply-counts.sh --check
  cd /Volumes/Work/swarmery/tools/swarmery && go vet ./internal/phaserun/
  grep -ci "daemon merges" /Volumes/Work/swarmery/tools/swarmery/docs/guides/guide-plans.md
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md. As the plan's last phase you may also write specs/099-autopilot-self-closing/SUMMARY.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phases 5, 6 and 8 (the behaviour the docs describe).

## Acceptance Criteria

- [x] `grep -c "Merging is never the autopilot's" tools/swarmery/docs/guides/guide-plans.md` prints 0, and `grep -ci "daemon merges" tools/swarmery/docs/guides/guide-plans.md` prints ≥ 1
- [x] `tools/swarmery/docs/guides/uk/guide-plans.md` describes the same rule (`grep -ci "автопілот" …` ≥ 1 in the changed paragraph, and no sentence there still says a human always merges)
- [x] `grep -n "Autopilot merge" tools/swarmery/docs/landing.md` prints the new section heading, and the section names `--match-head-commit`, `(auto: merge)` and `refs/swarmery/wip/`
- [x] The comment block of `tools/swarmery/internal/phaserun/autopilot.go` still lists access-error, protected-path, allow-add-to-scope, `accept`, `tdd-off`, `accept-as-is`, raise-quality and doc-conflict, and adds `rerun-check`, `repeat` and the merge (`grep -c` for each ≥ 1); `go vet ./internal/phaserun/` exits 0
- [x] `plugins/core/skills/run-plan/resources/daemon-orchestration.md` contains an autopilot sentence saying the daemon merges a green phase, and still contains `Never merge` for the controller
- [x] `plugins/core/.claude-plugin/plugin.json` version is greater than on `origin/main`, and `.claude-plugin/marketplace.json` `metadata.version` equals it
- [x] `bash scripts/scan-flavor.sh`, `bash scripts/validate-agent-refs.sh` and `bash scripts/docgen/apply-counts.sh --check` exit 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: 0 code callers — docs, one Go comment, one skill resource read by every orchestrated plan run of every consumer after `/plugin update`, and two version fields (sources: rg)
- The skill change reaches consumers only after a `/plugin update`; an older installed skill keeps saying "a human merges", which is harmless (the controller never merges either way).

## Notes

As the final phase it may write `specs/099-autopilot-self-closing/SUMMARY.md`.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "**/*_test.go"
  - "**/*.test.ts"
  - "**/*.test.tsx"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-20T12:00:00Z
areas: [tools/swarmery/docs, plugins/core/skills/run-plan, tools/swarmery/internal/phaserun]
files: [tools/swarmery/docs/guides/guide-plans.md, tools/swarmery/docs/guides/uk/guide-plans.md, tools/swarmery/docs/landing.md, tools/swarmery/internal/phaserun/autopilot.go, plugins/core/skills/run-plan/resources/daemon-orchestration.md, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json]
size_band: S
duration_band: 15m-90m
outcome: done
risks: ["docgen counts may need regenerating after the skill edit"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-12-20T21:30:00Z
areas: [tools/swarmery/docs, plugins/core/skills/run-plan, tools/swarmery/internal/phaserun]
files: [tools/swarmery/docs/guides/guide-plans.md, tools/swarmery/docs/guides/uk/guide-plans.md, tools/swarmery/docs/landing.md, tools/swarmery/internal/phaserun/autopilot.go, plugins/core/skills/run-plan/resources/daemon-orchestration.md, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json]
size_band: S
duration_band: 15m-90m
outcome: done
risks: ["phase 8 answers `repeat-review`, not `repeat` — docs must use the shipped id", "site/README version mirrors may also pin the core version"]
confidence: 0.85
```

## Completion Report

**Shipped (SC-10; describes D-1 and D-2 as shipped by phases 5, 6, 7 and 8).** Every place that tells a reader or an agent who merges under autopilot now says the daemon does, when green; without autopilot a human still merges.
- `tools/swarmery/docs/guides/guide-plans.md`: "Merging is never the autopilot's…" is replaced by a paragraph covering: the daemon merges a green phase; what green means (verify/review/test-first pass or off, open non-draft CR with CI green or absent, no held slot, no open decision, pending never green); the merge happens at the judged head (`--match-head-commit` / `--sha`), never forced or as admin, recorded as `(auto: merge)`; a failed test-first check is re-run once; the daemon answers `rerun-check` / `repeat-review` itself inside the 3-answer budget; the follow-up opens once for a phase merged with a failing verdict; nothing is ever waived; the one item that reaches the operator carries `Autopilot spent its 3 answers on this phase`; and a Refresh click can merge.
- `tools/swarmery/docs/guides/uk/guide-plans.md`: a translation of the same paragraph (the "Оновити" label is taken from `web/src/locales/uk/plans.po`).
- `tools/swarmery/docs/landing.md`: new `## Autopilot merge` section covering the gate (AD-7), the exact `gh … --match-head-commit` / `glab … --sha … --auto-merge=false --yes` commands, the `merge-conflict:` / `merge-blocked:` stamps, the `(auto: merge)` line, and the `refs/swarmery/wip/phase-<id>/<uuid>` refs a stopped run leaves.
- `tools/swarmery/internal/phaserun/autopilot.go`: the comment block keeps every "operator's" bullet and adds what the daemon does itself (rerun-check/repeat-review in autoanswer.go, the merge in landpoll automerge, the follow-up in autofollowup.go). It also states that waivers stay refused (D-2). Comment only; no code changed.
- `plugins/core/skills/run-plan/resources/daemon-orchestration.md`: under autopilot the daemon merges a green phase. The controller still has **Never merge**: it opens the PR and moves on. A daemon-answered decision is not answered again, and a spent budget means **held**.
- core `4.1.0 → 4.2.0`; marketplace `metadata.version` is `4.2.0` (C-4).

**Commits:** `3bffb59a` docs(autopilot): the daemon merges a green phase on an autopilot plan (plus the report commit).

**Verification**
- `bash scripts/scan-flavor.sh` → `✓ clean — no project/domain tokens remain`
- `bash scripts/validate-agent-refs.sh` → `checked=9 problems=0`
- `bash scripts/docgen/apply-counts.sh --check` → `exit=0`
- `go vet ./internal/phaserun/` → exit 0; gofmt clean
- `grep -c "Merging is never the autopilot's"` → 0; `grep -ci "daemon merges"` → 2
- `go test -run 'Doc|Guide' ./internal/api/ ./internal/docsfs/...` → ok, ok

**Deviations**
- The doc says `repeat`. Phase 8 shipped the review option id `repeat-review`, so every text uses `repeat-review` (which still matches the `repeat` grep).
- The prompt's verify commands point at `/Volumes/Work/swarmery/…`, which is outside this worktree, so they ran from the worktree root.

**Where reality diverged:** nothing material. The work was size S, as forecast, and no docgen count needed regenerating.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
The doc could have used the shipped option id `repeat-review` instead of `repeat`, which would have saved a lookup in autoanswer.go.
