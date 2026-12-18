# Phase 2 — Triage core: runs, verdicts, policy, judge
Status: Done
**Covers:** SC-4, SC-5, SC-6, SC-7, SC-11
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/inbox-triage-p2-core` off `main` · **Depends on:** — · **Estimate:** 1.5 days

## Goal

A triage run exists as a recorded, single-flight background job whose every write passes a policy check in Go. No real kind is registered yet: this phase ships the engine, the store, the headless judge and the read/undo API, proven with a fake source and a stub judge.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/triage/`: `doc.go`, `types.go`, `policy.go`, `store.go`, `service.go`, `judge.go`, and `policy_test.go`, `service_test.go`, `store_test.go`, `judge_test.go`
- Create `tools/swarmery/internal/store/migrations/0099_triage.sql`
- Create `tools/swarmery/internal/api/triage.go`, `triage_test.go`
- Modify `tools/swarmery/internal/api/routes.go` (beside the routines block, `:347-357`)
- Modify `tools/swarmery/cmd/swarmery/main.go` (construct + heal + attach, beside routines at `:2131-2137`)

## Implementation Details

`0099_triage.sql`:
```sql
CREATE TABLE triage_runs (
  id INTEGER PRIMARY KEY,
  trigger TEXT NOT NULL CHECK (trigger IN ('operator','schedule')),
  scope_project_id INTEGER,                      -- NULL = whole fleet
  kinds TEXT NOT NULL DEFAULT '[]',
  status TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running','ok','failed')),
  total INTEGER NOT NULL DEFAULT 0, done INTEGER NOT NULL DEFAULT 0,
  applied INTEGER NOT NULL DEFAULT 0, suggested INTEGER NOT NULL DEFAULT 0,
  skipped INTEGER NOT NULL DEFAULT 0, failed INTEGER NOT NULL DEFAULT 0, rejected INTEGER NOT NULL DEFAULT 0,
  cost_usd REAL NOT NULL DEFAULT 0, session_uuids TEXT NOT NULL DEFAULT '[]',
  error TEXT NOT NULL DEFAULT '', started_at TEXT NOT NULL, finished_at TEXT
);
CREATE TABLE triage_verdicts (
  id INTEGER PRIMARY KEY,
  run_id INTEGER NOT NULL REFERENCES triage_runs(id),
  kind TEXT NOT NULL, class TEXT NOT NULL DEFAULT '',
  ref TEXT NOT NULL, item_key TEXT NOT NULL DEFAULT '', title TEXT NOT NULL DEFAULT '',
  value TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '',
  payload TEXT NOT NULL DEFAULT '{}', prior TEXT NOT NULL DEFAULT '{}',
  state TEXT NOT NULL CHECK (state IN
    ('applied','suggested','sample','accepted','audited','stale','undone','rejected','failed','skipped')),
  created_at TEXT NOT NULL, decided_at TEXT
);
CREATE INDEX idx_triage_verdicts_ref ON triage_verdicts(kind, ref, state);
CREATE INDEX idx_triage_verdicts_run ON triage_verdicts(run_id);
CREATE INDEX idx_triage_verdicts_state ON triage_verdicts(state, created_at);
```
`types.go`:
```go
type Scope struct{ ProjectID int64 } // 0 = whole fleet
type Part struct{ Ref, Label string; Allowed []string }
type Item struct {
	Kind, Class, Key string // Key groups parts for the UI (classifier: session uuid)
	ProjectID        int64
	Title, WaitingSince string
	Instruction, Evidence string // what the judge is asked and shown
	Parts            []Part
}
type Answer struct {
	Values  map[string]string // Part.Ref → value
	Reason  string; Payload json.RawMessage
	SessionUUID string; CostUSD float64
}
type Suggestion struct{ Kind, Class, Ref, ItemKey, Title, Value, Reason string; Payload json.RawMessage }
type Applied struct{ Prior json.RawMessage; Follow []Suggestion }
type Source interface {
	Kind() string
	Collect(ctx context.Context, sc Scope, limit int) ([]Item, error)
	Apply(ctx context.Context, it Item, p Part, value, reason string, payload json.RawMessage) (Applied, error)
	Undo(ctx context.Context, v Verdict) error
	Open(ctx context.Context, ref string) (bool, error) // does ref still wait as it did?
}
type Decider interface{ Decide(it Item) (Answer, bool) } // optional: a rule decides, no model call
type Judge interface{ Judge(ctx context.Context, it Item) (Answer, error) }
```
`policy.go` — the whole of what a run may do:
```go
const ValueSkip = "skip" // always legal; stored as state 'skipped', nothing applied
var deniedKinds = map[string]bool{"approval": true, "proposal": true, "alert": true}
type Rule struct{ Auto, Suggest []string; SampleMax int } // Auto "*" = any value in Part.Allowed
var policy = map[string]Rule{ // key = Kind or Kind + "/" + Class
	"classifier":            {Auto: []string{"*"}, SampleMax: 5},
	"advisor/informational": {Auto: []string{"dismiss"}},
	"advisor/card":          {Suggest: []string{"fix-card", "dismiss"}},
	"advisor/improve":       {Suggest: []string{"improve", "dismiss"}},
	"advisor/plain":         {Suggest: []string{"track", "dismiss"}},
	"lesson":                {Suggest: []string{"accept", "not-useful"}},
	"retire":                {Suggest: []string{"stop", "keep"}},
	"friction":              {Auto: []string{"noise", "fixable"}},
	"agent":                 {Auto: []string{"file"}},
}
// decide returns "auto" | "suggest" | "skip" | "reject" for one part's value.
func decide(kind, class string, p Part, value string) string
```
A value must be in `p.Allowed` (or `skip`) **and** in the rule; a denied or unknown kind is always `reject`. `SWARMERY_TRIAGE_SAMPLE` overrides `SampleMax` for the classifier.

`service.go` — `NewService(db *sql.DB, j Judge) *Service`, seams `now`, `Go`, `perm func(n int) []int`; `Register(Source)`; `Start(StartReq{Scope, Kinds, Trigger, Cap}) (int64, error)` returns `ErrBusy` while a run is active (mutex + `status='running'` row); `HealStale()` marks `running` rows `failed` with `error='interrupted by daemon restart'` (copy of `routines` `store.go:374`). The run loop, per requested ∩ registered kind in the fixed order of the policy table:
1. `Collect(scope, remaining cap)`; drop an item when any part has a verdict in `suggested`/`sample`, or in `skipped` younger than 7 days.
2. Pick `SampleMax` items by `perm`; add to `total`.
3. Per item: `Decide` if the source is a `Decider`, else `Judge` under a 120 s timeout. Error or unparsable answer → every part gets state `failed`, nothing applied.
4. Per part: `decide(...)` → `reject` (state `rejected`), `skip`, `suggest` (state `suggested`), sample item (state `sample`, no Apply), `auto` → `Source.Apply` → state `applied` with `prior`, then store each `Follow` suggestion after its own policy check.
5. Counters and `done` are written after every item (the banner polls them); one count per part, with `sample` parts counted under `suggested` (they are left for the operator); cost is summed and session uuids appended (max 50). Run ends `ok` even with failed items; a `Collect` error ends it `failed`.

`Undo(ctx, id)`: only state `applied` → `Source.Undo` → `undone`; anything else is `ErrNotUndoable`. `SweepOpen(ctx)`: for `suggested`/`sample` verdicts whose `Source.Open(ref)` is false → `stale` / `audited`.

`judge.go` — `ClaudeJudge{Run func(ctx, prompt string) (string, error); Model string}` following `internal/decide/claude.go:73-82`, but `--output-format json`. Before writing a parser, `grep -rn "total_cost_usd" tools/swarmery/internal` and reuse an existing envelope parser if there is one; the envelope carries `result`, `session_id`, `total_cost_usd`. The prompt is `Item.Instruction` + evidence + the parts with their allowed values, and demands one JSON object `{"values":{"<ref>":"<value>"},"reason":"…","payload":{…}}`. Model: `SWARMERY_TRIAGE_MODEL`, else `routines.DefaultModel`.

API (`internal/api/triage.go`, package var + `AttachTriage(*triage.Service)` like `routines.go:31-34`; every route answers 503 when unattached):
- `POST /api/triage/runs` (`requireLocalOrigin`) body `{"project"?, "kinds"?, "trigger"?, "cap"?}` → 202 `{"id"}`; busy → 409 `{"error","activeRunId"}` via `writeJSONStatus`; unknown project → 404 (resolve as `decisionsQueue` does, `decisions.go:117-127`).
- `GET /api/triage/runs?limit=`, `GET /api/triage/runs/{id}`, `GET /api/triage/runs/active` (the run, or JSON `null`).
- `GET /api/triage/verdicts?state=a,b&kind=&run=&project=&limit=` (runs `SweepOpen` first).
- `POST /api/triage/verdicts/{id}/undo` (`requireLocalOrigin`) → 200 verdict; not undoable → 409.

### Amendments after the first review (2026-10-06) — these supersede the text above

- **Schema:** `triage_verdicts.project_id INTEGER` (the item's project; NULL for fleet-wide kinds) with an index `(project_id, state)`; `Suggestion` carries `ProjectID`. `?project=` on the verdict list means `project_id = <id> OR project_id IS NULL`, whatever the run's scope was.
- **Collect is a cheap listing.** The engine calls `Collect(ctx, scope, 0)` (0 = every candidate), filters blocked items, takes at most the remaining cap, then calls the optional `Preparer.Prepare(ctx, *Item)` to fill `Instruction`/`Evidence` only for items it will judge. A `Prepare` error fails that item.
- **What blocks re-judging a part:** a `suggested` or `sample` verdict; `skipped` younger than 7 days; `undone` (permanently — the operator took the action back); or three `failed`/`rejected` verdicts within 7 days. An item is blocked when any part is.
- **A missing value for one part is a `skip`** for that part (Judge and Decider alike); the item's other parts proceed. No usable ref at all, or an unparsable answer → every part `failed`.
- **Kind check:** an item whose `Kind` differs from its source's `Kind()` is never judged or applied; its parts are stored `rejected`.
- **A run always ends its row:** a panic marks it `failed`; `Start` heals a `running` row that no goroutine in the process owns. Cost and session ids of failed judge calls are recorded.
- **Undo** claims the row first (`state='applied'` guard), calls `Source.Undo` outside the service mutex, and restores `applied` if it fails. **SweepOpen** pages through all open verdicts and runs at most once every 10 s from the list handler.
- **Judge prompt:** evidence sits inside an explicit `<evidence>` data block; the answer parser tries each `{`.
- **Second review (2026-10-06):** `Prepare` may fill only `Instruction` and `Evidence` — the engine runs it on a copy and copies back those two fields, so a source cannot change kind, class or parts after the checks. Undo goes `applied → undoing → undone`; `HealStale` returns an `undoing` row to `applied`, and `Source.Undo` must be idempotent. A verdict row that cannot be recorded after a successful `Apply` is retried once, then compensated with `Source.Undo` and the run ends `failed`. Items with no parts are skipped unjudged. State transitions carry the expected current state. `Cap` is clamped to `MaxCap = 1000`. Single-flight holds within one daemon process.
- **Payload is untrusted:** the judge's `payload` reaches `Apply` and the accept handlers unchecked by the policy. Sources and handlers validate it (lengths, types) and never take an id from it — a project comes from the verdict's `project_id`.

## Copy-paste Agent Prompt

```
You are implementing phase 2 of the inbox-triage-agent plan in /Volumes/Work/swarmery (tools/swarmery).
Fresh worktree: git worktree add /Volumes/Work/swarmery-triage-p2 -b feat/inbox-triage-p2-core main

READ FIRST: tools/swarmery/internal/routines/doc.go, scheduler.go (Service, seams, tryAcquire), store.go (HealStale),
runner.go (ClaudeRunner, DefaultModel); tools/swarmery/internal/decide/claude.go (headless spawn);
tools/swarmery/internal/api/routines.go (Attach pattern, handlers, tests in routines_test.go), origin.go
(requireLocalOrigin), decisions.go (project resolution), system_write.go (writeJSONStatus);
tools/swarmery/cmd/swarmery/main.go lines 2120-2140. Design: this phase doc, Implementation Details.

TASKS
1. Migration 0099 (re-check the number is free on main and on every open origin branch; take the next free one).
2. internal/triage types + policy with a table-driven test: every (kind, class, value) in the policy table,
   'skip', a value outside Part.Allowed, an unknown kind, and the three denied kinds.
3. Store + Service with a fake Source and a stub Judge. Tests: a run records trigger, scope, counters, cost and
   session uuids; second Start while active returns ErrBusy; HealStale fails a running row; a judge error or an
   unparsable answer leaves the item untouched and counts as failed; an item with an open verdict is not judged
   again; SampleMax items get state 'sample' and Apply is never called for them; a verdict for kind approval,
   proposal or alert is stored 'rejected' and Apply is never called; Follow suggestions pass the policy check;
   Undo restores through Source.Undo exactly once; SweepOpen marks stale/audited.
4. ClaudeJudge: prompt builder + answer parser with tests on canned stdout (valid, prose around JSON, missing
   ref, extra ref, is_error envelope). No test may spawn claude.
5. API routes + tests (httptest): 202 on start, 409 while active, 404 unknown project, active = null when idle,
   verdict list filters, undo 200 then 409.
6. Wire in main.go: construct, HealStale, AttachTriage. No source is registered in this phase.

DO NOT: register a real source; write to decisions, recommendations, lessons or approvals tables; add a WS event
type; add an accept endpoint (phase 4); touch web/.

VERIFY:
  go -C /Volumes/Work/swarmery-triage-p2/tools/swarmery build ./...
  go -C /Volumes/Work/swarmery-triage-p2/tools/swarmery test ./internal/triage ./internal/store ./internal/api
  make -C /Volumes/Work/swarmery-triage-p2/tools/swarmery test

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, migration number used, the CLI envelope fields you parsed and where you confirmed
them, test counts. No push/PR unless told.
```

## Dependencies

None. Runs beside phase 1.

## Acceptance Criteria

- [x] Migration applies and `triage_runs` / `triage_verdicts` exist with the CHECK constraints above (`go test ./internal/store`).
- [x] The policy table test passes, including: denied kinds always reject, a value outside `Part.Allowed` rejects, `skip` never applies (`go test ./internal/triage -run Policy`).
- [x] Run lifecycle tests pass: recorded counters/cost/sessions, `ErrBusy`, `HealStale`, failed judge writes nothing, open-verdict items skipped, sample items never applied (`go test ./internal/triage -run Run`).
- [x] A stub judge returning verdicts for `approval`, `proposal` and `alert` produces `rejected` rows and zero `Apply` calls (`go test ./internal/triage -run Denied`).
- [x] `ClaudeJudge` parses canned CLI output into values, reason, session id and cost without spawning a process (`go test ./internal/triage -run Judge`).
- [x] `grep -n '/api/triage' tools/swarmery/internal/api/routes.go` shows the six routes, and the handler tests pass (`go test ./internal/api -run Triage`).
- [x] `make -C tools/swarmery test` exits 0 in the phase worktree.

## Notes

After this phase a `POST /api/triage/runs` on a live daemon completes with zero items — correct, because no source is registered. SC-11's undo is generic here; each later source supplies its own `Undo`.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [internal/triage, internal/api, internal/store, cmd/swarmery]
files: [internal/triage/service.go, internal/triage/policy.go, internal/triage/judge.go, internal/api/triage.go, internal/store/migrations/0099_triage.sql]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["CLI json envelope field names differ from the assumed ones", "run goroutine races with counter writes under the single-writer store", "coverage floor on a new package"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-06T09:00:00Z
areas: [internal/triage, internal/api, internal/store, cmd/swarmery]
files: [internal/triage/types.go, internal/triage/policy.go, internal/triage/store.go, internal/triage/service.go, internal/triage/judge.go, internal/api/triage.go, internal/api/routes.go, cmd/swarmery/main.go, internal/store/migrations/0099_triage.sql]
size_band: L
duration_band: 90m-4h
outcome: done_with_concerns
risks: ["single executor token budget (~100k) may not cover all six steps", "CLI json envelope field names unconfirmed if no existing parser", "coverage floor on the new package"]
confidence: 0.55
```

## Completion Report

**What shipped.** `internal/triage`: recorded, single-flight triage runs whose every write passes a policy check in Go. A judge (headless `claude -p` behind an interface) or a rule returns a value per part; the policy table decides auto / suggest / skip / reject; only auto reaches `Source.Apply`; every decision is a row in `triage_verdicts`. Kinds `approval`, `proposal`, `alert` are denied. Read/undo API under `/api/triage` (six routes), wired in `main.go`. No source is registered — a live run completes with zero items.

**Commit.** `1299777a` on `feat/inbox-triage-p2-core` (worktree `/Volumes/Work/swarmery-triage-p2`), based on `main` `3f4fc0bc` (which already holds phase 1), 24 files, +3,686 / −2; plus `e40ecefd` (`site/index.html`, counts regenerated by `scripts/docgen/apply-counts.sh`: Go packages 96 → 97, REST routes 209 → 216). Pushed; PR #477 (https://github.com/atretyak1985/swarmery/pull/477) open against `main`, not merged. Migration `0099_triage.sql`.

**Verification.**
- `make -C tools/swarmery test` on the committed tree: exit 0, 95 packages `ok`, no `FAIL` line; `internal/triage` coverage 90.3%, `-race` clean.
- Guard tests that failed on the first version now pass: `internal/claudeflags` (spawn site: stdout-only, effort `low`) and `internal/runcore` (setting-sources census, total 12 → 13).
- Independent review, five rounds; the last two: round 4 confirmed the copy invariant at every hook with no regressions, the narrow round 5 on the final change returned PASS with no findings.
- Mutation check on the last fix: `TestIsolationKindIsReadOnceAtRegistration` fails when `triageItem` reads `src.Kind()` again.

**Where reality diverged.**
- The plan's engine design was too thin; review added contract the plan lacked (all recorded under "Amendments" above): per-item `project_id` on verdicts, `Collect` as a cheap listing with `Preparer`, the blocking rules (incl. `undone` permanent, three failures in 7 days), missing part = `skip`, the `undoing` state, compensation when a verdict cannot be recorded, `MaxCap`.
- Four review rounds found the same class of defect one hook at a time — the engine re-reading source-controlled state after checking it (item kind, `Prepare`, `Decide`/`Apply` slices, `Kind()`). It converged only when the fix was stated as an invariant instead of a patch per hook.
- One file outside the list: `internal/api/session_pending.go` (+1 exemption for `triage_runs.session_uuids`, required by an existing guard test); plus three guard-test files.
- `triage.DefaultModel` is a literal mirroring `routines.DefaultModel`, because sibling spawn sites pin literals for the defaults guard test.

**Deferred / known.** CLI envelope field names (`result`, `session_id`, `total_cost_usd`, `is_error`) are unconfirmed against a live run — phase 9's pilot confirms them. Single-flight holds within one daemon process. A row stuck in `undoing` returns to `applied` at the next start (`Source.Undo` must be idempotent). The comment on the `sources` field still says "registered by Kind()" — cosmetic, for the next phase that edits the file.

**Blocked calls** — the first fix executor could not write into another agent's worktree (the harness isolates each executor) and stopped; later executors seeded their own worktree from a patch. One executor's `cat >> … <<EOF` append was refused by the isolation guard and redone with Edit. Two full `make test` runs exited 2 on load-flaky tests in untouched code (`internal/dispatch`, `internal/api` accounts cache), both green alone.

**Delegation cost** — executors: implementation 1,375 s (~157k tokens incl. two resumes), blocked attempt 153 s (~109k), F1 436 s (~120k), F2 511 s (~139k), round 2 587 s (~121k), round 3 450 s (~122k); reviewers: 173 s (~77k), 196 s (~90k), 117 s (~65k), 171 s (~53k), 38 s (~45k). About 1.1M subagent tokens in total. Dollar cost not reported by the platform.

**What would have made this cheaper** — Writing "the engine never passes its own state to source code and reads a source's answers once" into the plan as an invariant with a test per hook would have replaced four review rounds with one.
