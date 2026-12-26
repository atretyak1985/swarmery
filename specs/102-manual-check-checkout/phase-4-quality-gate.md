# Phase 4 — Quality gate: whole suites, guide, one real check
Status: Pending
**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5, SC-6
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2, 3 · **Estimate:** S
**Verify:** normal
**Review:** off
**TDD:** off — documentation and whole-suite checks, no behaviour changes
**Effort:** medium

## In plain words

Ця фаза перевіряє все разом і описує нову кнопку в посібнику двома мовами. Потім оператор пробує її на одній справжній фазі: натискає кнопку, вставляє команду в термінал і бачить, що вона працює на потрібному коді. Після закриття перевірки тека має зникнути сама. На цьому основна частина плану завершена.

## Goal

The whole suites pass, the guide describes the button, and the operator has used it on one real phase.

## Out of scope

- No new behaviour: a defect found here is fixed in the smallest way or reported.
- Nothing from phase 5.

## Files to Create / Files to Modify

- Modify `tools/swarmery/docs/guides/guide-plans.md` and `tools/swarmery/docs/guides/uk/guide-plans.md`.
- Create `specs/102-manual-check-checkout/SUMMARY.md`.

## Implementation Details

The guide says which code the directory holds, that the dashboard runs nothing, that dependencies are not installed, when the directory disappears, when it stays, and what to do on the two refusals. The routes table gains the two routes. `SUMMARY.md` says that phase 5 is optional and still open.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/102-manual-check-checkout/spec.md — SC-1, SC-2, SC-3, SC-4, SC-5, SC-6; specs/102-manual-check-checkout/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/docs/guides/guide-plans.md, specs/101-plan-critic/SUMMARY.md.
Tasks:
1. The guide in both languages.
2. The whole suites.
3. SUMMARY.md.
Do NOT: perform the [MANUAL] checks, or touch the live daemon.
Verify:
  npm --prefix tools/swarmery/web test -- --maxWorkers=${SWARMERY_TEST_WORKERS:-2}
  go -C tools/swarmery vet ./...
  go -C tools/swarmery test -count=1 ./internal/phaserun ./internal/wtjanitor
  bash scripts/scan-flavor.sh
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc (specs/102-manual-check-checkout/phase-4-quality-gate.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phases 2 and 3.

## Acceptance Criteria

- [ ] `npm --prefix tools/swarmery/web test` exits 0
- [ ] `go -C tools/swarmery vet ./...` and `go -C tools/swarmery test -count=1 ./internal/phaserun ./internal/wtjanitor` exit 0
- [ ] `grep -c check-checkout` prints at least 1 for `docs/guides/guide-plans.md` and for `docs/guides/uk/guide-plans.md` under `tools/swarmery`
- [ ] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [ ] [MANUAL] `make -C tools/swarmery build` and `make -C tools/swarmery test` exit 0 outside the run sandbox
- [ ] [MANUAL] on one real phase with an unmerged branch, the copied command runs from the home directory on the commit the card shows
- [ ] [MANUAL] within 10 minutes after that phase's last `[MANUAL]` box is ticked, the directory is gone
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: documentation only; 0 production callers (sources: rg)
- `make build` and part of `make test` cannot pass inside the run sandbox (plan 101, phase 4, D-2), so they are `[MANUAL]` here.

## Notes

Test globs are not in the guard: this phase writes tests or documentation beside them.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/**/*"
  - "tools/swarmery/internal/store/migrations/*.sql"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-26T17:38:21Z
areas: [tools/swarmery/docs/guides, specs/102-manual-check-checkout]
files: [tools/swarmery/docs/guides/guide-plans.md, tools/swarmery/docs/guides/uk/guide-plans.md]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["an unrelated load-sensitive test may fail in the whole suite"]
confidence: 0.8
```

## Completion Report
