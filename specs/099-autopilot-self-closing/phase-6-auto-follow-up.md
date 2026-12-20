# Phase 6 — Autopilot opens the follow-up for a phase merged with a failing verdict
Status: In progress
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

- [x] First commit holds only `autofollowup_test.go`, and `cd tools/swarmery && go test ./internal/phaserun -run 'TestUnmetCriteria|TestAutoFollowUpSweep'` fails on it
- [x] `go test ./internal/phaserun -run TestUnmetCriteria` passes: the plan-097 fixture string above yields exactly the index of executable criterion 5; `Criteria 2–3: not met` yields 2 and 3; `SC-4 not met` yields the criteria mentioning `SC-4`; an unparseable detail yields every executable criterion and no `[LAND]`/`[MANUAL]` one
- [x] `go test ./internal/phaserun -run TestAutoFollowUpSweep` passes: an autopilot plan with one merged phase at verdict `fail` gets one new phase doc whose reason line starts `autopilot: `, the source phase's verdict becomes `superseded-by-follow-up`, and one autopilot answer row is recorded; a second sweep creates nothing; the same phase with autopilot off, with verdict `pending`, or with its slot held gets nothing
- [x] `grep -n "AutoFollowUpSweep" tools/swarmery/cmd/swarmery/main.go` shows the call in the sweep ticker block
- [x] `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./cmd/swarmery/...` exit 0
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
  - id: CreateFollowUp
    evidence: tools/swarmery/internal/phaserun/followup.go:66
  - id: ErrFollowUpNoCriteria
    evidence: tools/swarmery/internal/phaserun/followup.go:34
  - id: store.InsertAutopilotAnswer
    evidence: tools/swarmery/internal/store/autopilot.go:45
  - id: store.CountAutopilotAnswers
    evidence: tools/swarmery/internal/store/autopilot.go:55
  - id: autopilot_answers.option_id
    evidence: tools/swarmery/internal/store/migrations/0153_plan_autopilot.sql:28
  - id: verification_runs.target_key
    evidence: tools/swarmery/internal/phaserun/verify_sweep.go:52
  - id: phase_decisions open filter
    evidence: tools/swarmery/internal/phaserun/tdd_sweep.go:49
drift: []
checked_callers:
  - tools/swarmery/internal/api/phase_follow_up.go:60
  - tools/swarmery/cmd/swarmery/main.go:3405
source: daemon
written_at: "2026-12-20T19:05:06Z"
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

```yaml
kind: posterior
written_at: 2026-12-20T19:05:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/phaserun/autofollowup.go, tools/swarmery/internal/phaserun/autofollowup_test.go, tools/swarmery/cmd/swarmery/main.go]
size_band: M
duration_band: 30m-90m
outcome: done
risks: ["verify running lives in verification_runs (status='running', target_key='phase:<id>'), so the candidate SQL needs a NOT EXISTS on it", "verifier text numbers criteria among executable ones; [LAND]/[MANUAL] must be skipped when mapping to ListCriteria indexes"]
confidence: 0.8
```

## Completion Report

**Shipped (SC-7, D-2, AD-6).** On a plan whose autopilot switch is on, the daemon's sweep tick now opens the follow-up phase for a phase whose change request merged and whose verification then failed. It does this through the existing `phaserun.CreateFollowUp`, with the reason `autopilot: the change request merged and verification failed — <first 200 chars of verify_detail>`. It runs at most once per phase and records one `autopilot_answers` row (option `follow-up`, note = the reason).

- `tools/swarmery/internal/phaserun/autofollowup.go` (new):
  - `AutoFollowUpSweep(now)` picks phases where: landing is `merged`; verify mode is not `''`/`off`; the verdict is `fail`; no `verification_runs` row is `running`; `plan_autopilot.enabled=1`; the plan is not archived; no decision is open; and no earlier autopilot `follow-up` answer exists.
  - It skips a phase whose slot is held and acts on one phase per tick, like `TDDSweep`.
  - A refusal is logged once through `logSweepRefusal("follow-up", …)`. Each follow-up it opens calls `s.notify(taskID)`.
- `unmetCriteria(verifyDetail, doc)` (pure):
  - Splits the text into clauses on `.`, `;` and newline. A `not met`/`unmet` applies to the last mention before it: `criterion N`, `criteria N–M` (ranges expand) or `SC-N`.
  - N counts 1-based among the executable criteria (`[LAND]`/`[MANUAL]` skipped) and is mapped to `ListCriteria` indexes. `SC-N` maps to the executable criteria whose label mentions it.
  - When nothing parses, a number is out of range, or an `SC-N` matches no criterion, the result is every executable criterion. The result is deduplicated and in doc order.
- `tools/swarmery/cmd/swarmery/main.go:3405` calls `AutoFollowUpSweep` in the tdd-sweep ticker, between `VerifySweep` and `AutopilotAnswerPass`.
- `tools/swarmery/internal/phaserun/autofollowup_test.go` (new): `TestUnmetCriteria` has 10 cases, including the plan-097 fixture (gives index 5 only), `Criteria 2–3` (gives 2,3), `SC-4` (gives the two criteria that mention it) and the fallbacks. `TestAutoFollowUpSweep_OpensTheFollowUpOnce` checks the doc, the reason, `superseded-by-follow-up`, one answer row, the notify call, and that a second tick does nothing. `TestAutoFollowUpSweep_LeavesAlone` covers: autopilot off, pending (verify running), no verdict, slot held, verify off, not merged, archived, and an open decision.

**Commits:** `a5dc7cc3` test-only first commit; it failed to build at that commit (`s.AutoFollowUpSweep undefined`, `undefined: unmetCriteria`). `f99f9b26` adds the implementation and the wiring.

**Verification:** `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./cmd/swarmery/...` exits 0:
```
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun	150.161s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/cmd/swarmery	10.309s
```

**Deviations:**
- The candidate SQL also excludes a phase that already has an autopilot `follow-up` answer. Without that, an operator "Verify again" that re-stamped `fail` on a superseded phase would get a second follow-up, which would break "at most once per phase".
- The parser reads clause by clause, not with the doc's whole-string regexes. The doc's patterns would pin "Criterion 3: met, criterion 5 not met" on 3.
- It also accepts `unmet` and em-dash ranges.
- Whitespace in the verdict text is folded to single spaces in the reason, so it stays one paragraph and one italic note.
- No UI, schema or `CreateFollowUp` change.

**Where reality diverged:** smaller and faster than the prior. The verify-running state lives in `verification_runs` (the prior's first risk), which takes one `NOT EXISTS`. The [LAND] numbering risk is handled by counting executable criteria only.

**Blocked calls:** none.
**Delegation cost:** none — no subagents dispatched.
**What would have made this cheaper:** nothing material; the phase doc named every file and function the work needed.
