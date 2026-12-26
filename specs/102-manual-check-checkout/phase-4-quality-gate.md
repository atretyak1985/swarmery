# Phase 4 — Quality gate: whole suites, guide, one real check
Status: In progress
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

- [x] `npm --prefix tools/swarmery/web test` exits 0
- [x] `go -C tools/swarmery vet ./...` and `go -C tools/swarmery test -count=1 ./internal/phaserun ./internal/wtjanitor` exit 0
- [x] `grep -c check-checkout` prints at least 1 for `docs/guides/guide-plans.md` and for `docs/guides/uk/guide-plans.md` under `tools/swarmery`
- [x] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [x] [MANUAL] `make -C tools/swarmery build` and `make -C tools/swarmery test` exit 0 outside the run sandbox
- [x] [MANUAL] on one real phase with an unmerged branch, the copied command runs from the home directory on the commit the card shows
- [x] [MANUAL] within 10 minutes after that phase's last `[MANUAL]` box is ticked, the directory is gone
- [x] [LAND] phase PR merged into main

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

```yaml
kind: posterior
written_at: 2026-12-26T21:45:00Z
areas: [tools/swarmery/docs/guides, specs/102-manual-check-checkout]
files: [tools/swarmery/docs/guides/guide-plans.md, tools/swarmery/docs/guides/uk/guide-plans.md, specs/102-manual-check-checkout/SUMMARY.md]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["the go suites need -p 1 under the run's worker budget", "a guide drift/coverage test may expect an exact routes-table shape"]
confidence: 0.85
```

## Completion Report

**Shipped (SC-1…SC-6 described; AD-1, AD-2, AD-4, AD-5, AD-6, AD-7 documented).** I added a new subsection, "A ready checkout for manual checks" / «Готова тека для ручних перевірок», to `tools/swarmery/docs/guides/guide-plans.md` and `tools/swarmery/docs/guides/uk/guide-plans.md`, just before "Plan states and landing". It covers:
- which commit the daemon picks, and the offline fallback;
- that the directory is separate and detached, and the operator's checkout is untouched;
- that the dashboard runs nothing (the copied text is `(cd '<path>' && <command>)`);
- that dependencies are not installed;
- that the directory disappears within the 10-minute sweep, and when it stays;
- a table of what to do on `check-checkout-dirty` and `check-checkout-moved`.

The routes table in both languages gains the POST and GET `check-checkout` rows. I also wrote `specs/102-manual-check-checkout/SUMMARY.md`. It covers phases 1–4, lists the open `[MANUAL]` checks, and says phase 5 is optional and still open.

**Commits:** `6c297375` docs(swarmery): describe the manual-check checkout in the plans guide. The daemon commits this doc's ticks and report.

**Verification:**
- `npm --prefix tools/swarmery/web test -- --maxWorkers=2` → exit 0. Test Files 290 passed (290), Tests 2864 passed (2864).
- `go -C tools/swarmery vet ./...` → exit 0.
- `go -C tools/swarmery test -p 1 -count=1 ./internal/phaserun ./internal/wtjanitor` (route env unset) → `ok phaserun 190.7s`, `ok wtjanitor 12.2s`.
- `go test -run 'Doc|Guide' ./internal/api` → ok. This is an extra check, because the docs tab embeds the guides.
- `grep -c check-checkout` → 5 for the en guide and 5 for the uk guide.
- `bash scripts/scan-flavor.sh` → `✓ clean — no project/domain tokens remain`.

**Deviations:**
- I ran the go suites with `-p 1` because of the run's worker budget (see the phase 1 report).
- For `check-checkout-moved`, the guide gives the recovery command `git -C <path> checkout --detach refs/swarmery/check/phase-<id>`. The GET's `commit` field is what the checkout currently holds, so "go back to the commit the card shows" would be wrong advice.

**Deferrals:** the three `[MANUAL]` checks (make build/test outside the sandbox, the real-phase command, removal within 10 minutes) and `[LAND]` belong to the operator. Phase 5 was not touched.

**Where reality diverged:** nowhere. The guide test risk in the posterior did not happen.

**Blocked calls:** one. The phase-guard hook refused `git add` of this phase doc, as it did in phases 1–3. The daemon commits it at run end.
**Delegation cost:** none; no subagents were used.
**What would have made this cheaper:** stating the card's exact button labels and the sweep interval in the phase doc would have saved reading phases 1–3's reports and catalogs.
