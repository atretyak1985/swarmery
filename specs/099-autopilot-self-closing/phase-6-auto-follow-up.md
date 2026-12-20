# Phase 6 — Autopilot opens the follow-up for a phase merged with a failing verdict
Status: Pending
**Covers:** SC-7
**Depends on decisions:** D-2
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 3 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high

## In plain words

Якщо запит фази злили, а перевірка потім сказала «не пройдено», фаза застрягає: її робота вже в основній гілці, і єдиний вихід — нова фаза-продовження для незакритих пунктів. Сьогодні її може створити тільки оператор, вибравши пункти і натиснувши кнопку. Ця фаза доручає це демонові, коли план на автопілоті: він бере ті пункти, які перевірка назвала невиконаними, а якщо не може їх розпізнати — усі пункти фази, і створює продовження з поясненням. Так план іде далі, а не чекає людину. Для кожної фази це стається не більше одного разу.

## Goal

A daemon sweep calls `phaserun.CreateFollowUp` for autopilot phases in `merged-before-verdict` with verdict `fail` (SC-7).

## Out of scope

- No follow-up for verdict `pending` (it waits, as today) or for a plan with autopilot off (the operator's button stays).
- No follow-up for a merged phase whose review failed but verify passed (Next waves).
- No change to `CreateFollowUp`'s doc writing.
- No UI change beyond the existing blocker disappearing once the phase is superseded.
- No schema change, no migration.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/phaserun/autofollowup.go` — `func (s *Service) AutoFollowUpSweep(now time.Time) (created []int64, err error)` and the pure `func unmetCriteria(verifyDetail string, doc string) []int`.
- Create `tools/swarmery/internal/phaserun/autofollowup_test.go`.
- Modify `tools/swarmery/cmd/swarmery/main.go` — call `AutoFollowUpSweep` in the same ticker block as `TDDSweep`/`VerifySweep` (~line 3393).

## Implementation Details

Candidates (SQL): `landing_state='merged'`, `verify_mode` not `''`/`off`, `verify_verdict='fail'`, no verify running, `plan_autopilot.enabled=1` for the plan, plan not archived, `verify_verdict` not already `superseded-by-follow-up`, no open decision on the phase. Per candidate: skip when the slot is held; read the doc; `idx := unmetCriteria(verify_detail, doc)`; call `CreateFollowUp(s.DB, id, idx, "autopilot: the change request merged and verification failed — "+<first 200 chars of verify_detail>, now)`; record `store.InsertAutopilotAnswer` (option `follow-up`, note = the reason) so it counts in the plan's autopilot answers; log; `s.notify(taskID)`. One phase per tick, like `TDDSweep`.

`unmetCriteria`: parse `verify_detail` for criterion numbers marked unmet — patterns (case-insensitive) `criterion (\d+)[^.\n]*not met`, `criteria? (\d+)(?:[–-](\d+))?[^.\n]*not met` (ranges expand), `SC-(\d+)[^.\n]*not met` mapped to the doc criteria whose text contains `SC-n`. Numbers are 1-based positions among the doc's executable criteria (`wsingest.ListCriteria`, skipping `[LAND]`/`[MANUAL]`), converted to `ListCriteria` indexes for `CreateFollowUp`. Nothing parsed, or a number out of range → every executable criterion's index. Deduplicate, keep doc order.

Today's evidence string to use as a test fixture: `- Criteria 1–4 and 6: met; every Verify command exits 0.\n- Criterion 5: not met; the pill, footer and header items in the Files section are missing from the app's list column.` → index of executable criterion 5 only.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/099-autopilot-self-closing/README.md (AD-6, AD-7) and spec.md (SC-7), this doc.
Then read: tools/swarmery/internal/phaserun/followup.go (CreateFollowUp, planFollowUp), internal/phaserun/tdd_sweep.go (the sweep shape, logSweepRefusal), internal/phaserun/verify_sweep.go, internal/phasestate/facts.go mergedBeforeVerdict (~210), internal/wsingest criteria listing (ListCriteria, Criterion.Class), internal/store/autopilot.go, cmd/swarmery/main.go ~3380-3410.
Tasks: the Files and Implementation sections. Tests first, committed alone and failing; tag tests SC-7.
Do NOT: create a follow-up when autopilot is off or the verdict is pending; change CreateFollowUp's output format; touch the UI; add a migration.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./cmd/swarmery/...
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new test file and it fails (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 3 (a merged phase starts no fix run, so the follow-up is the only way on).

## Acceptance Criteria

- [ ] First commit holds only `autofollowup_test.go`, and `cd tools/swarmery && go test ./internal/phaserun -run 'TestUnmetCriteria|TestAutoFollowUpSweep'` fails on it
- [ ] `go test ./internal/phaserun -run TestUnmetCriteria` passes: the plan-097 fixture string above yields exactly the index of executable criterion 5; `Criteria 2–3: not met` yields 2 and 3; `SC-4 not met` yields the criteria mentioning `SC-4`; an unparseable detail yields every executable criterion and no `[LAND]`/`[MANUAL]` one
- [ ] `go test ./internal/phaserun -run TestAutoFollowUpSweep` passes: an autopilot plan with one merged phase at verdict `fail` gets one new phase doc whose reason line starts `autopilot: `, the source phase's verdict becomes `superseded-by-follow-up`, and one autopilot answer row is recorded; a second sweep creates nothing; the same phase with autopilot off, with verdict `pending`, or with its slot held gets nothing
- [ ] `grep -n "AutoFollowUpSweep" tools/swarmery/cmd/swarmery/main.go` shows the call in the sweep ticker block
- [ ] `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./cmd/swarmery/...` exit 0
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `CreateFollowUp` has 1 caller today (`internal/api/phase_follow_up.go:60`); the sweep is a new caller; `cmd/swarmery/main.go` sweep block at ~line 3393 gains one call (sources: rg)
- The text parse may pick the wrong criterion on an unusual verifier phrasing; the fallback over-asks, and the follow-up's own verification grades again.
- An OnlyPhase autopilot run ends after its phase, so the new follow-up waits for the next run (Next waves).

## Notes

Test globs are not in the guard: this phase creates a `_test.go` file.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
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
areas: [tools/swarmery/internal/phaserun, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/phaserun/autofollowup.go, tools/swarmery/cmd/swarmery/main.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["verify running state may live outside epic_phases and need a join", "criterion numbering in verifier text may count [LAND] lines"]
confidence: 0.65
```

## Completion Report
