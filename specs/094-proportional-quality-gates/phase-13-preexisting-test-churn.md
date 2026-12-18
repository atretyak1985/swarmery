# Phase 13 — Pre-existing test churn: weakened old tests fail, changed old tests need a reason
Status: Done
**Covers:** SC-13
**Repo:** `swarmery` · **Branch:** `feat/tdd-churn` · **Depends on:** 7, 12 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high

## In plain words

Перевірки `frozen` і `hollow` стежать за тестами, які фаза написала сама. Але тести, що існували ДО фази, агент досі може тихо послабити: прибрати перевірку, видалити тест-функцію, змінити очікуване значення, і все стає зеленим. Коли зміна поведінки торкається сотні старих тестів, ніхто не відповідає на питання «чи всі ці зміни були потрібні». Ця фаза додає дешеву перевірку git: видалений тест або прибрана перевірка в старому тесті валить вердикт із підказкою, як виправити. Змінені очікування не валять, але йдуть рецензентові списком, і він має пояснити кожну.

## Goal

At effective quality ≥ standard, a sixth TDD check `churn`, a pure git read between the run base and the tip, over files that match the suites' test globs AND exist at the run base:

1. **deleted** (class `fixable`): a pre-existing test file is deleted, or a test function/case in it disappears (Go `func Test…`, `t.Run("…"`; TS `it(`/`test(`/`describe(`; py `def test_`).
2. **weakened** (class `fixable`): a pre-existing test file loses more assert lines than it gains (suite assert patterns from phase 2's `hollow` config).
3. **changed** (no failure): every other edited hunk in a pre-existing test file is recorded as `churn` detail: file, line, old/new expectation line.

A file listed in `**TDD allow:**` is exempt from 1 and 2 (still reported under 3). Every failure carries `Fix` ("restore `<name>` in `<file>`, or release the file with `**TDD allow:** <file> — <reason>`").

The reviewer brief at ≥ standard carries the `changed` list under a `PRE-EXISTING TESTS CHANGED` heading: for each entry the reviewer either cites the criterion/D-n that requires it or raises a finding of type `quality`.

At `off` the verdict and the reviewer brief are byte-identical to today's.

Source: Addy Osmani, "Comprehension debt" (2026-03-14): when an agent changes behaviour and updates hundreds of tests, the question becomes whether all those test changes were necessary, and tests cannot answer it.

## Out of scope

- No suite runs: `churn` reads git only.
- No judgement of whether a `changed` hunk is right; that is the reviewer's job.
- No change to `frozen` (tests from the red commit) or `hollow`.
- No language beyond Go, TS/JS and Python patterns; other suites skip rules 1–2 and the verdict says so.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/tddcheck/tddcheck.go`: `CheckChurn = "churn"`; `Verdict.Churn []ChurnEntry` (`File`, `Line`, `Kind` deleted|weakened|changed, `Old`, `New`).
- Modify `tools/swarmery/internal/tddcheck/run.go` `Check`: run `churn` after `hollow`, before `green`, only when `req.Quality` ≥ standard.
- Create `tools/swarmery/internal/tddcheck/churn.go` and `churn_test.go` (git fixtures in a temp repo, as `run_test.go` does).
- Modify `tools/swarmery/internal/phaserun/review.go`: the `PRE-EXISTING TESTS CHANGED` block in the round-1 brief.
- Modify `tools/swarmery/internal/api` (phase TDD detail): `tddDetail.churn`.
- Modify `tools/swarmery/web/src/pages/plans/TddVerdict.tsx`: a collapsed "Old tests changed (n)" list; en+uk Lingui, `npm run extract`.
- Modify `plugins/core/skills/workspace-plans/resources/plan-format.md`: `churn` in the TDD check list.

## Implementation Details

- Run base = the commit the run branched from (the same base `tests-only` uses); "pre-existing" = path exists in `git ls-tree` of that base.
- Test-function detection is a per-language regex table next to the `hollow` patterns; per-suite override via the same `tdd.suites[].hollow` object (key `testFunc`).
- A renamed file (`git diff -M`) is compared old-name to new-name, not as delete + add.
- **Extends:** tddcheck: one check; workspace-plans: one list entry.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery + plugins/core). Isolated worktree, run branch.
Read first: the plan README (AD-3, AD-13); phase 2, 7 and 12 Completion Reports;
tools/swarmery/internal/tddcheck/{tddcheck.go,run.go,run_test.go} and the hollow pattern table phase 2 added;
tools/swarmery/internal/phaserun/review.go; web/src/pages/plans/TddVerdict.tsx.
Tasks:
1. TDD: first commit ONLY tests: churn_test.go with temp-repo fixtures — deleted Go test func ⇒ fail fixable churn;
   removed assert lines in an old TS test ⇒ fail; changed expectation ⇒ pass with one churn entry; file in TDD allow ⇒ pass
   with entry; renamed file ⇒ no deleted; quality off ⇒ verdict equals today's. Plus a phaserun test that the round-1 brief
   carries PRE-EXISTING TESTS CHANGED at standard and not at off. Commit.
2. Implement churn.go, wire into Check, Fix text, reviewer brief, API field, web list (Lingui extract, Node ≥ 22.18, never prettier).
3. plan-format.md entry.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/tddcheck/... ./internal/quality/... -count=1
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm test
TICK CONTRACT: Status: In progress at start; tick each criterion in THIS doc (lent copy) right after its check passes;
[LAND] not yours; fill ## Completion Report incl. Decisions not in the doc, Blocked calls, Delegation cost, What would have made this cheaper.
Report back: commits, test tails, deviations.
```

## Dependencies

Phase 7 (edits `Verdict` and `phaserun/tdd.go`), phase 12 (edits `phaserun/review.go`). Phase 2's `hollow` pattern table is reused, and phase 7 already waits on 2.

## Acceptance Criteria

- [x] `go test ./internal/tddcheck/... -count=1` passes with the six `churn` cases (deleted, weakened, changed, allow, rename, off)
- [x] the round-1 reviewer brief contains `PRE-EXISTING TESTS CHANGED` at standard and not at off (`go test ./internal/phaserun/... -count=1 -timeout 30m`)
- [x] the phase API returns `tddDetail.churn` (an `internal/api` test)
- [x] `TddVerdict.tsx` renders the churn list (`npm test`, a component test)
- [x] `go test ./internal/quality/... -count=1` passes: the phase 1 no-change goldens are unchanged
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `tddcheck.Runner.Check` (every TDD-on phase), the TDD verdict API, `TddVerdict.tsx`.
- A legitimate behaviour change deletes an obsolete test and fails `churn`. Mitigation: `**TDD allow:**` with a reason, and the `Fix` line says exactly that.
- Assert counting by regex misfires on helpers that assert internally. The verdict names pattern and line; patterns are per-suite overridable.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-09T22:30:00Z
areas: [internal/tddcheck, internal/phaserun, internal/api, web/src/pages/plans, plugins/core]
files: [tools/swarmery/internal/tddcheck/churn.go, tools/swarmery/internal/tddcheck/run.go, tools/swarmery/internal/phaserun/review.go]
size_band: M
duration_band: 90-180m
outcome: done
risks: ["rename detection", "per-language test-func regexes"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-12-10T16:20:00Z
areas: [internal/tddcheck, internal/phaserun, internal/api, web/src/pages/plans, web/src/api, web/src/locales, plugins/core]
files: [tools/swarmery/internal/tddcheck/churn.go, tools/swarmery/internal/tddcheck/tddcheck.go, tools/swarmery/internal/tddcheck/run.go, tools/swarmery/internal/tddcheck/hollow.go, tools/swarmery/internal/phaserun/tdd.go, tools/swarmery/internal/phaserun/tdd_rounds.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/web/src/pages/plans/TddVerdict.tsx, tools/swarmery/web/src/api/types.ts, plugins/core/skills/workspace-plans/resources/plan-format.md, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json]
size_band: M
duration_band: 90-180m
outcome: done
risks: ["rename detection via git diff -M", "per-language test-func regexes with names (t.Run, describe)", "the API needs no handler change: tdd_detail is passed through raw, so the API criterion rests on phaserun's detail DTO", "hollow's later-patch rules firing on the fixture's old-test edits"]
confidence: 0.75
```

## Completion Report

**Shipped (SC-13).** A sixth TDD check, `churn`, runs at quality ≥ standard right after hollow's git half and before green. It is a pure git read between the run base (`req.Base`, the same base `tests-only` uses) and the tip, over the files a suite matches whose old side exists at the base (`git diff --name-status -M`). The rules:
1. **deleted** (fixable): a pre-existing test file is deleted, or a test it declares is gone. This compares the multiset of declared names, base content against tip content, for Go `func Test…` / `t.Run("…"`, TS `it|test|describe('name')` and py `def test_`.
2. **weakened** (fixable): the file has fewer assert lines at the tip than at the base, using the suite's effective `hollow.assert` patterns.
3. **changed** (never fails): every other hunk that removes or edits lines. A pure addition (a new test in an old file) is not churn.

Other behaviour:
- A file released by `**TDD allow:**` is exempt from rules 1–2 and still listed as `changed`.
- Renames are compared old name to new name.
- Every failure carries Files/Line/Pattern/Commit and the Fix "restore `<name>` in `<file>`, or release the file with `**TDD allow:** <file> — <reason>`".
- `Verdict.Churn []ChurnEntry` (file, line, kind, old, new) is stamped on every verdict reached after the check ran.
- A suite with no test-function or assert patterns skips the missing rule, and the passing verdict's Reason says so.
- At quality off or "" the verdict is byte-identical to today's (`TestChurnOffIsTodaysVerdict` compares with DeepEqual).

The phaserun detail DTO gained `churn,omitempty` (exported `TDDDetailJSON`), and `stampedTDD` reads it back. The round-1 reviewer brief at ≥ standard carries a `PRE-EXISTING TESTS CHANGED` section after the lessons and before the diff: for each entry, cite the criterion/D-n or raise a `quality` finding (capped at 60 entries). The API passes `tdd_detail` through raw, so `tddDetail.churn` reaches `/api/epics` without a handler change. The web block shows a collapsed "Old tests changed (n)" `<details>` on pass and fail, and labels the `churn` check (en + uk).

**Commits** (this run's branch):
- `854bfbff` test: red commit — `tddcheck/churn_test.go` (9 cases), `phaserun/review_churn_test.go`, `api/tdd_churn_test.go`, `web/src/pages/plans/TddVerdict.churn.test.tsx`. At that commit the Go packages failed to compile (undefined `CheckChurn`, `ChurnEntry`, `TDDDetailJSON`) and vitest failed 2 of 3.
- `172ab9df` feat: `tddcheck/churn.go`, `run.go` wiring, `tddcheck.go` (`CheckChurn`, `ChurnEntry`, `Verdict.Churn`), `hollow.go` (`HollowRules.TestFunc`, JSON key `testFunc`, read by churn only), `overlays/_schema/project.schema.json` (`testFunc` key; the object has `additionalProperties: false`).
- `c0860648` feat: `phaserun/{tdd.go,tdd_rounds.go,review.go}`; `wsingest/tdd.go` + test (`**TDD allow:**` accepts `<path> — <reason>`).
- `2289ce66` docs: `plan-format.md` TDD row + `**TDD allow:**` row; core 3.42.2 → 3.42.3 (plugin.json + marketplace.json, L-59).
- `628c4a23` feat(web): `api/types.ts` (`TddChurnEntry`, `PhaseTddCheck` += `hollow`, `churn`), `TddVerdict.tsx`, `locales/{en,uk}/plans.po` (extracted with Node 22.23; uk translated, 0 missing).

The red commit's four test files are unchanged since `854bfbff` (`git diff --stat 854bfbff HEAD -- <files>` is empty).

**Verification**
- `go test ./internal/tddcheck/... ./internal/quality/... ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m` (with `SWARMERY_ROUTE_*` unset): tddcheck ok 36.7s · quality ok 2.5s · phaserun ok 126.8s · api ok 110.4s, exit 0.
- `go test ./internal/tddcheck -run Churn -v`: all 9 PASS (deleted func, deleted file, weakened, changed with one entry, pure addition, allow, rename, off, unknown language).
- `go test ./internal/wsingest/ -count=1`: ok.
- `go vet` on tddcheck/phaserun/api: clean.
- `npm test` (web, `--maxWorkers=2`): Test Files 213 passed, Tests 2323 passed, exit 0.
- `tsc --noEmit`: clean. `biome lint` on the touched files: clean.
- `scripts/scan-flavor.sh`: ✓ clean.
- JSON validity of marketplace.json, plugin.json and project.schema.json: ok.

**Decisions not in the doc**
- Churn shares hollow's level gate (`QualityRunsHollow`) and runs over ALL configured suites, not only the suites the red commit touched: an old web test can be weakened by a Go-only phase.
- "Pre-existing" is read from the base..tip name-status diff, not from `git ls-tree`: an M/R/D path existed at the base by construction, and an A path did not. This saves one git call per file.
- Rename-only and pure-addition hunks are not listed. Only hunks that remove lines are `changed`.
- On a deleted/weakened file, its own hunks are represented by the failing entry rather than also listed as `changed`. The first failing file in diff order decides the verdict, and the full entry list rides on it.
- A whole-file deletion counts as rule 1, so a suite without test-function patterns skips it (as the doc says: "other suites skip rules 1–2").
- `Old`/`New` prefer the first assert-matching line of the hunk, else its first non-blank line, capped at 200 chars.
- `**TDD allow:**` parsing now strips ` — <reason>`. Without this, the Fix line this phase mandates would have produced an entry `<file> — <reason>` that releases nothing. A part with inner whitespace right after a reason is read as the reason's continuation. This also affects `frozen`'s allow list, but only for entries that previously could never match a file.
- The reviewer section rides in the `checkFirst` slot of `reviewPromptAt`, so the off golden (`testdata/review_prompt_off.golden`) is untouched.

**Deviations**
- `hollow.go` gained one exported field (`TestFunc`, JSON `testFunc`), because the doc asks for the per-suite override "via the same `tdd.suites[].hollow` object (key `testFunc`)". Hollow's own behaviour is unchanged; it does not read the field.
- The doc's `npm run extract` does not exist; the script is `npm run i18n:extract`.
- Files outside the doc's list: `overlays/_schema/project.schema.json`, `wsingest/tdd.go`, `phaserun/tdd_rounds.go`, `web/src/api/types.ts`, plugin version files.

**Blocked calls:** none. The swarmery watchdog stopped one `npm test` that ran concurrently with the Go suite (5 workers over the 3-worker budget), and one run produced no test output. Re-running the suite alone with `--maxWorkers=2` passed.

**Delegation cost:** none. No subagents were dispatched.

**What would have made this cheaper:** naming `npm run i18n:extract` in the doc; noting that the API passes `tdd_detail` through raw (no handler change); and noting that `**TDD allow:**` did not accept a reason before this phase.

**Where reality diverged:** the API criterion needed no handler code, only the phaserun DTO. Unplanned work: the allow-list parser fix and the schema key. Size stayed M.

**Found (outside scope, not changed):** `TddVerdict.tsx` has no label for the `hollow` check (it falls to "the test-first check did not pass"). The TS type now lists `hollow`, but the copy was left alone. `gofmt -l` flags `internal/planning/revise_prompt_test.go` and `internal/repoprovider/push_test.go` on the local toolchain; both are untouched and pre-existing.

**Closure evidence, 2026-12-10 (gathered by hand; the dashboard verdicts are still missing).** The run ended `partial` (only [LAND] left), so the daemon never graded it. After #916 merged, neither check is reachable: re-verify refuses a landed phase (`landed`), verify-accept takes only `inconclusive`, and the live daemon (rolled back to `1859cebd`) has no phase-16 TDD sweep. The phase therefore stays `unverified` until the operator decides. The evidence checked by hand:
- TDD: red commit `854bfbff` holds only test files (4: `tddcheck/churn_test.go`, `phaserun/review_churn_test.go`, `api/tdd_churn_test.go`, `web/.../TddVerdict.churn.test.tsx`). At that commit `go vet` fails with `undefined: CheckChurn`, `tddcheck.ChurnEntry`, `TDDDetailJSON`. `git diff --stat 854bfbff 628c4a23 -- <those 4 files>` is empty, so the red tests were never edited afterwards.
- Verify, on main `782fcc43` (contains #916): `go test ./internal/tddcheck/... ./internal/quality/...` ok (20.4s / 2.2s); `go test ./internal/phaserun/ ./internal/api/ -run 'Churn|ReviewPrompt|TDDDetail'` ok (all 4 churn tests matched); `vitest run src/pages/plans/TddVerdict` 3 files, 16 tests passed.
- CI note: #916's own `validate` job failed (`check-plugin-requirements`, the `testFunc` schema key was missing from the pack copy). Later main runs (#917, #918) are green.
