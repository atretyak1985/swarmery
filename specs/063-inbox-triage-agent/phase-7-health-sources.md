# Phase 7 — Health sources: friction groups, failing agents
Status: Done
**Covers:** SC-11, SC-19, SC-20, SC-21, SC-22
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/inbox-triage-p7-health` off `main` (after phase 4 merged) · **Depends on:** 4 · **Estimate:** 1.5 days

## Goal

Health's signals stop being read-only. A triage run mutes a recurring error group that is noise, or files a recommendation with a fix verdict for one that is fixable; it files a recommendation for an improvable agent that fails in most runs. Every error group in `GET /api/retro/friction` carries a triage state.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/store/migrations/0101_friction_mutes.sql`
- Create `tools/swarmery/internal/triage/mutes.go` (+ test): the mute store
- Create `tools/swarmery/internal/api/triage_friction.go`, `triage_agents.go` (+ tests)
- Modify `tools/swarmery/internal/api/retro.go`: `frictionErrGroupDTO` (`:582`), `buildRetroFriction` (`:644`); `routes.go`; `server.go` (register both sources beside the advisor source)
- Modify `tools/swarmery/internal/advisor/advisor.go`: `metricValue` (`:884`) and `perDayRule` (`:852`) learn `T1` and `T2`

## Implementation Details

`0101_friction_mutes.sql`:
```sql
CREATE TABLE friction_mutes (
  key         TEXT PRIMARY KEY,      -- normalizeErrKey output (internal/api/errors.go:57)
  reason      TEXT NOT NULL,
  verdict_id  INTEGER,               -- the triage verdict that muted it; NULL never happens today
  muted_at    TEXT NOT NULL,
  muted_until TEXT NOT NULL
);
```
`triage/mutes.go`: `const MuteDays = 30`; `Mute(db, key, reason string, verdictID int64, now time.Time) error` (upsert), `Unmute(db, key string) error`, `ActiveMutes(db, now) (map[string]MuteRow, error)` (rows with `muted_until > now`). An expired row is simply ignored — the group reads as untriaged again if it still occurs (SC-20).

Friction state — derived in `buildRetroFriction`, stored nowhere else:
```go
type frictionTriageDTO struct {
	State            string `json:"state"`            // untriaged | muted | tracked | fix_proposed
	Reason           string `json:"reason,omitempty"`
	MutedUntil       string `json:"mutedUntil,omitempty"`
	RecommendationID int64  `json:"recommendationId,omitempty"`
}
// frictionErrGroupDTO gains: Triage frictionTriageDTO `json:"triage"`
```
Precedence: an active mute → `muted`; else an open recommendation (`status IN ('proposed','accepted','adopted')`, `target_kind='error_group'`, `target = key`) → `fix_proposed` when it is `accepted` or has a `suggested` verdict of value `fix-card`, otherwise `tracked`; else `untriaged`. Muted groups stay in the response (the UI shows and unmutes them); `frictionTopN` is unchanged.

`DELETE /api/retro/friction/mute?key=<key>` (`requireLocalOrigin`) → 204; unknown key → 404. Also marks the muting verdict `undone` when one exists, so the handled list and the mute never disagree.

`frictionSource{h}` (kind `friction`, class `""`):
- `Collect`: `h.errorGroups` over the last 14 days (the advisor's `WindowDays`), narrowed by the scope's project filter the way `retroFriction` builds `pf`/`pargs` (`retro.go:625-643`); keep groups with `Count >= 2` whose state is `untriaged`; most frequent first.
- One `Part`, `Ref` = key, `Allowed` = `noise`, `fixable`. `ProjectID` = the project of the newest sample session (`errGroup.Samples`, `errors.go:127-133`).
- Evidence: key, example, count, last seen, the sample sessions' titles and projects. Instruction: "`noise` when no change to code, prompts or settings would stop it: a network blip, a provider outage, an expected refusal. `fixable` when a concrete change would stop it; payload `{\"title\": ≤80 chars, \"prompt\": a self-contained task …}`. `skip` when the example is too generic to tell (\"Bash error\", \"Exit code 1\")."
- `Apply`:
  - `noise` → `triage.Mute(...)`, prior `{}`.
  - `fixable` → insert one recommendation: `rule='T1'`, `target_kind='error_group'`, `target=key`, title `Recurring error: <example cut to 80 runes>`, `detail` = the judge's reason, `evidence` = `{count, last_ts, sessions, example}`, `status='proposed'`, `dedup_key` following the advisor's scheme (`T1:<key>`, or `T1:<key>:<n+1>` when earlier rows for the pair are `verified`/`resolved`, as `upsert` does at `advisor.go:339-350`). Return `Follow` = one `Suggestion{Kind: "advisor", Class: "card", Ref: <new id>, ProjectID: <item's project>, Value: "fix-card", Payload: {title, prompt}}` — the project travels in `Suggestion.ProjectID` (stored as the verdict's `project_id`), never in the payload *(amended 2026-10-06)*. Prior = `{"recommendationId": id}`.
- `Undo`: `noise` → `Unmute`; `fixable` → set the filed recommendation `dismissed` if it is still `proposed`, and mark its follow suggestion `stale`.
- `Open(key)`: true while the group has no active mute and no open recommendation.

`agentSource{h}` (kind `agent`, a `triage.Decider` — no model call):
- `Collect`: rows of `h.buildRetroAgents` for the same 14-day window and scope where `Improvable`, `Runs >= 5`, `ErrorRate >= threshold` (`SWARMERY_TRIAGE_AGENT_ERROR_RATE`, default `0.5`; `ErrorRate` is already the behaviour-failed-run share, `retro.go:79`), no open recommendation with `target_kind='agent'` and that target, and `h.Improve.OpenProposalID(agent) == 0`.
- `Decide`: value `file`, reason `"<agent> failed in <n> of <runs> runs in 14 days (<pct>% behaviour-fixable)"`.
- `Apply` `file`: insert a recommendation `rule='T2'`, `target_kind='agent'`, `target=<agent>`, title `Agent fails in most runs: <agent>`, evidence = the row's numbers; `Follow` = `Suggestion{Kind: "advisor", Class: "improve", Ref: <new id>, Value: "improve"}`. `Undo`: dismiss the recommendation if still `proposed`.

Advisor: `metricValue` gets `case "T1"` (same query as `R3`, `:919`) and `case "T2"` (same as `R2`, `:903`); `perDayRule` returns true for `T1`. Without this `BaselineFor` snapshots an empty metric when the operator accepts a T-rule recommendation. Do not add T1/T2 to the rules the advisor evaluates: its sweep skips rules it did not run (`advisor.go:270`), which is what keeps these rows open.

## Copy-paste Agent Prompt

```
You are implementing phase 7 of the inbox-triage-agent plan in /Volumes/Work/swarmery (tools/swarmery).
Phase 4 is merged on main: triage sources for advisor/lesson/retire, AdvisorClass (T1 = card, T2 = improve),
Follow suggestions in the engine, and POST /api/triage/verdicts/{id}/accept.
Fresh worktree: git worktree add /Volumes/Work/swarmery-triage-p7 -b feat/inbox-triage-p7-health main

READ FIRST: tools/swarmery/internal/api/retro.go lines 70-110, 160-300, 455-540 (agents) and 575-750 (friction),
errors.go (errGroup, errorGroups, normalizeErrKey), triage_advisor.go and triage_accept.go from phase 4;
tools/swarmery/internal/advisor/advisor.go lines 290-360 (upsert, dedup keys) and 850-1000 (metricValue),
rules.go lines 110-140 and 540-600 (R3 and its key); tools/swarmery/internal/improve/generate.go lines 15-60.
Design: this phase doc, Implementation Details.

TASKS
1. Migration 0101 (0100 is the triage tables; re-check the number is free on main and every open origin branch) + triage/mutes.go with
   tests: mute, read active, expiry after 30 days, unmute.
2. Friction state in buildRetroFriction + the DELETE mute route. Tests: untriaged by default; muted with reason
   and mutedUntil; tracked when an R3 row is open for the key; fix_proposed when that row is accepted or carries
   a fix-card suggestion; an expired mute reads untriaged; unmute returns 204 and marks the verdict undone.
3. frictionSource. Tests with a stub judge: noise mutes and the group leaves Collect; fixable files exactly one
   T1 recommendation and one fix-card suggestion on it; a second run files nothing; a group that already has an
   open R3 recommendation is not collected; undo of noise unmutes; undo of fixable dismisses the row.
4. agentSource. Tests: an improvable agent over the threshold with 5+ runs gets one T2 recommendation and an
   improve suggestion, with no judge call; below threshold, under 5 runs, not improvable, an open recommendation
   or an open proposal each prevent it; a second run files nothing.
5. advisor metricValue/perDayRule for T1 and T2; test that accepting a T1 and a T2 recommendation stores a
   baseline with a non-empty metric, and that an advisor pass does not resolve an open T1/T2 row.
6. Register both sources in NewServer beside the advisor source.

DO NOT: add T1/T2 to the advisor's evaluated rules; create a card or start improve from a run; change
normalizeErrKey or frictionTopN; touch web/; call claude in a test.

VERIFY:
  go -C /Volumes/Work/swarmery-triage-p7/tools/swarmery build ./...
  go -C /Volumes/Work/swarmery-triage-p7/tools/swarmery test ./internal/triage ./internal/api ./internal/advisor ./internal/store
  make -C /Volumes/Work/swarmery-triage-p7/tools/swarmery test

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, migration number used, an example friction JSON group with its triage block,
test counts. No push/PR unless told.
```

## Dependencies

Phase 4 merged (advisor classes, Follow suggestions, accept handlers).

## Acceptance Criteria

- [x] Mute store tests pass: a mute lasts 30 days, an expired mute is inactive, unmute removes it (`go test ./internal/triage -run Mute`).
- [x] Every error group in `GET /api/retro/friction` carries `triage.state` with the precedence above, and `DELETE /api/retro/friction/mute` unmutes (`go test ./internal/api -run 'FrictionTriage|FrictionMute'`).
- [x] A run mutes a noise group with a reason, and undo unmutes it (`go test ./internal/api -run TriageFrictionNoise`).
- [x] A run files exactly one `T1` recommendation with a `fix-card` suggestion for a fixable group with no open recommendation, and a second run files none (`go test ./internal/api -run TriageFrictionFixable`).
- [x] A run files exactly one `T2` recommendation with an `improve` suggestion for an improvable agent over the threshold, without a judge call, and none when any exclusion applies (`go test ./internal/api -run TriageAgent`).
- [x] Accepting a `T1` / `T2` recommendation stores a baseline with a metric, and an advisor pass leaves open `T1` / `T2` rows open (`go test ./internal/advisor ./internal/api -run 'TRule|Baseline'`).
- [x] `make -C tools/swarmery test` exits 0 in the phase worktree.

## Notes

R3 already turns a group into a recommendation once it recurs on three distinct days, and R2 does the same for an agent against the fleet median. T1 and T2 cover what those thresholds miss; the "no open recommendation for this target" check is what keeps the two from double-filing. **Amended after review (2026-10-06):** an open recommendation is not the only thing that holds a target back — a recommendation of ANY rule (R2, R3, T1, T2, …) that the operator dismissed inside `advisor.DismissSuppressDays` (30 days) does too, in `Collect` and again inside the filing transaction; the first wording let a run file T1/T2 right after the operator dismissed R3/R2 for the same target. Also amended: a noise verdict's `Undo` lifts the mute only while it is the newest applied noise verdict on the group, and the DELETE mute route answers 404 for a mute that already expired without touching any verdict. `normalizeErrKey` exists twice (`internal/api/errors.go:57`, `internal/advisor/rules.go:117`, "keep in lockstep") — use the API copy for T1 so the friction key and the recommendation target match byte for byte.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [internal/api, internal/triage, internal/advisor, internal/store]
files: [internal/api/triage_friction.go, internal/api/triage_agents.go, internal/api/retro.go, internal/triage/mutes.go, internal/advisor/advisor.go, internal/store/migrations/0101_friction_mutes.sql]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["buildRetroAgents and errorGroups take request-shaped arguments that are awkward to call from a source", "dedup_key collision with an advisor row for the same target", "project scope filter differs between friction and agents"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-06T17:40:00Z
note: written by the controller at close — the executors were told not to edit plan docs
files: [internal/api/triage_friction.go, internal/api/triage_agents.go, internal/api/friction_triage.go, internal/api/retro.go, internal/api/routes.go, internal/api/server.go, internal/triage/mutes.go, internal/triage/store.go, internal/advisor/advisor.go, internal/store/migrations/0101_friction_mutes.sql, site/index.html]
size_band: L
duration_band: 4h-8h
outcome: done
```

## Completion Report

**What shipped.** Health signals feed the triage agent. Every error group in `GET /api/retro/friction` carries a derived `triage` state — `untriaged`, `muted`, `tracked` or `fix_proposed` (mute > open recommendation > untriaged; a constant number of queries). A triage run judges untriaged groups seen at least twice: `noise` mutes the group for 30 days with the judge's reason; `fixable` files ONE recommendation of rule `T1` plus a suggested `fix-card` (or `track` when the group has no project). An improvable agent with ≥ 5 runs whose behaviour-failed share is at or over 0.5 (`SWARMERY_TRIAGE_AGENT_ERROR_RATE`) gets ONE recommendation of rule `T2` plus a suggested `improve` — by rule, with no model call. `DELETE /api/retro/friction/mute?key=` lets the operator lift a mute and records the muting verdict as undone, so the agent does not mute the group again. Both sources register in `NewServer`. `T1` / `T2` share R3's / R2's verification metric; an advisor pass leaves open T-rows alone.

**Files (branch `feat/inbox-triage-p7-health-sources`, worktree `/Volumes/Work/swarmery-triage-p7`; 18 paths; commit 1fb0bb31 after the rebase onto main a50f0441 once #482 merged; PR #492. The first push, `feat/inbox-triage-p7-health` at a079d89f, is stale).** New: `internal/store/migrations/0101_friction_mutes.sql` (+test), `internal/triage/mutes.go` (+test), `internal/api/friction_triage.go` (+test), `internal/api/triage_friction.go` (+test), `internal/api/triage_agents.go` (+test), `internal/advisor/triage_rules_test.go`. Modified: `internal/triage/store.go` (`MarkUndone`, `LatestApplied`, `AppliedAfter`), `internal/api/retro.go`, `routes.go`, `server.go`, `triage_test.go`, `internal/advisor/advisor.go`, `site/index.html` (REST routes 219 → 220 after the rebase). Diff: `reports/phase-7-diff.txt`.

**Verification (2026-10-06, on the reconciled tree).** `make -C tools/swarmery test` → exit 0, 96 packages ok, no `FAIL` line (the first run failed on three load-flaky tests in untouched code — `TestAccountsListBindingDiscoveryIsCached`, `TestProcessExitBecomesFailed`, `TestLogTailCap` — each passes alone). `bash scripts/docgen/apply-counts.sh --check` → clean. Review: round 1 SPEC PASS / QUALITY FAIL, round 2 SPEC PASS / QUALITY PASS. Test names behind the criteria: `TestMute*`, `TestFrictionTriage*`, `TestFrictionUnmute*` (the criterion's `FrictionMute` pattern does not match these — run `-run 'FrictionTriage|FrictionUnmute'`), `TestTriageFrictionNoise*`, `TestTriageFrictionFixable*`, `TestTriageAgentSource*`, `TestBaselineForT1MatchesR3`, `TestBaselineForT2MatchesR2`, `TestAdvisorRunLeavesTriageRulesOpen`.

**Deviations.**
- A run does not file on a target that carries a recommendation of ANY rule dismissed inside `advisor.DismissSuppressDays` — checked in both `Collect`s and again in the filing transaction (review 1: a dismissed R3 / R2 did not stop T1 / T2). The plan's "no open recommendation" wording was not enough; the Notes section is amended.
- A mute written by the source carries no verdict id (the verdict row does not exist yet), so the unmute route links it through `LatestApplied(kind, ref, value)`; a noise `Undo` lifts the mute only while no newer applied noise verdict exists; an expired mute is 404 on DELETE.
- Undoing a `fixable` verdict dismisses the T1 row but does not mark its follow-up suggestion `stale` itself: the Inbox sweep and the accept-time `VerdictOpen` check do.
- The test helper `serverWithTriage` registers its fake `friction` source after `NewServer`, which now registers the real one; the kind constant is `agentTriageKind` (`agentKind` existed).
- Migration is `0101` (phase 2 landed as `0100`).

**Where reality diverged.** Two implementers (7a store + state, 7b sources) instead of one; the dismissal rule had to be widened after review.

**Follow-ups (not fixed).** The friction source caches the last `Collect`'s groups, so a concurrent scoped run can swap the evidence a fleet run prepares (nothing wrong is written). The agent source's `Collect` goes through the Retro agent listing, which does a bounded `git fetch`. A DELETE or Undo landing during an in-flight noise `Apply` can pick the previous verdict (narrow race).

**Blocked calls.** none.

**Delegation cost.** Two implementers (7a, 7b), two reviews (round 1: 114k tokens incl. one resume after its 30-turn limit; round 2: 72k); the fix round was done by the controller.

**What would have made this cheaper.** Writing "open OR recently dismissed, of any rule" into the phase doc where it said "no open recommendation" would have saved the fix round.
