# Phase 1 — Protocol, prompt & migration

Status: Done

Repo: `/Volumes/Work/swarmery` · Branch: `feat/interactive-planning-v2` (create off `dev`)
Depends on: — · Estimate: 0.5–1 day
Packages touched: `tools/swarmery/internal/planning`, `tools/swarmery/internal/store/migrations`

## Objective

Define the wizard's agent contract (new planner prompt), the Go protocol types +
JSON extraction/repair parser, and the durable schema (migration
`0034_planning_wizard.sql`). Pure library + SQL work — no API or service wiring yet
(phase 2), so everything is unit-testable without a claude binary.

## Design

### 1. Protocol types — new file `internal/planning/protocol.go`

```go
package planning

// PlanningOption is one selectable answer of a wizard question.
type PlanningOption struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Pros        []string `json:"pros,omitempty"`
	Cons        []string `json:"cons,omitempty"`
	IsOther     bool     `json:"isOther,omitempty"`
}

// PlanningSummary is the running plan rebuilt after every answer.
type PlanningSummary struct {
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	ProposedChanges    []string `json:"proposedChanges,omitempty"`
	AcceptanceCriteria []string `json:"acceptanceCriteria,omitempty"`
	SuggestedSize      string   `json:"suggestedSize,omitempty"` // S|M|L
}

// PlanningQuestion is one structured interview question.
type PlanningQuestion struct {
	ID          string           `json:"id"`
	Type        string           `json:"type"` // single_select|multi_select
	Question    string           `json:"question"`
	Description string           `json:"description,omitempty"`
	Options     []PlanningOption `json:"options"`
	RunningPlan *PlanningSummary `json:"runningPlan,omitempty"`
}

// protocolEnvelope is the wire shape the agent must emit.
type protocolEnvelope struct {
	Type string           `json:"type"` // "question"
	Data PlanningQuestion `json:"data"`
}

// ParsedTurn is the parse result for one assistant turn.
type ParsedTurn struct {
	Question  *PlanningQuestion // nil ⇒ contract not met (raw-text fallback)
	Reasoning string            // turn text minus the JSON block, trimmed
}
```

### 2. Parser — `ParseTurn(text string) ParsedTurn` in `protocol.go`

Algorithm (mirrors Fusion's extract-then-repair strategy):

1. Find candidate JSON: last ```json fenced block; if none, the last top-level
   `{…}` span found by brace matching from the last `{"type"` occurrence (fall back
   to last `{`).
2. `json.Unmarshal` into `protocolEnvelope`. On failure, run `repairJSON` and
   retry once:
   - trim trailing non-JSON after the last balanced brace;
   - close unclosed `{`/`[` (count-based, string-aware scanner);
   - strip trailing commas before `}`/`]`.
3. Validate: `Type == "question"`, non-empty `data.id`/`question`,
   `data.type ∈ {single_select, multi_select}`, ≥2 options with non-empty id+label.
   Invalid ⇒ `Question=nil`.
4. `Reasoning` = full text with the extracted block (and its fence) removed,
   `strings.TrimSpace`d.

Table-driven tests in `internal/planning/protocol_test.go` MUST cover: clean fenced
block; bare JSON without fence; prose before + after block; truncated block
(unclosed brace) repaired; trailing comma repaired; reply with no JSON at all
(fallback, reasoning = full text); JSON with wrong `type` field; question with <2
options rejected; multi_select with isOther option; unicode/Ukrainian text intact.

### 3. New prompt — rewrite `internal/planning/prompt.go`

Replace the STEP 1/STEP 2 text-questions contract (current file, lines 29–44) with
the wizard contract. Keep `BuildPrompt(idea string) string` signature and the
`text/template` idiom. New template body (verbatim):

```
You are the swarmery planning assistant, running headlessly to turn a rough idea into a structured, executable plan for THIS project (your current working directory is the project repo).

You are NOT in an interactive terminal: never call the AskUserQuestion tool. The dashboard drives this conversation instead; follow the protocol below EXACTLY.

PHASE A — INTERVIEW (every turn until you receive the PROCEED instruction):
1. Research first. Before your first question, inspect the repository (read-only: list files, read code/docs, git log) so every question is grounded in what actually exists. Cite concrete findings (paths, current behavior) in the question description.
2. Iterative narrowing. Ask EXACTLY ONE question per turn: analyze the idea and prior answers, rebuild the running plan around every decision already made, then ask the single highest-impact next question, one level deeper than the last. Never ask a generic question; never silently pick a direction yourself.
3. Options. Give 2-4 materially distinct options, each with a short label, a description grounded in the repo, and pros/cons where meaningful. ALWAYS include a final option {"id":"other","label":"Other","isOther":true} so the operator can write their own answer.
4. Response format. End EVERY interview turn with exactly one fenced json block and NOTHING after it:

```json
{"type":"question","data":{"id":"kebab-unique-id","type":"single_select","question":"…","description":"…","options":[{"id":"opt-a","label":"…","description":"…","pros":["…"],"cons":["…"]},{"id":"other","label":"Other","isOther":true}],"runningPlan":{"title":"…","description":"…","proposedChanges":["specific change"],"acceptanceCriteria":["observable outcome"],"suggestedSize":"S"}}}
```

   Use "multi_select" when choices are not mutually exclusive. Keep runningPlan present and current on every turn. Text before the block is your visible analysis — keep it brief and concrete. Match the operator's language (the idea below) in question/option prose.

PHASE B — PLAN (only after the operator sends the PROCEED instruction):
- Stop asking questions. Choose the planning agent that fits the scope: @task-planner approach for < ~1 week / <=3 phases, @implementation-planner for larger multi-phase work.
- Write the plan to the PRIVATE WORKSPACE, never into a code repo, following the workspace convention you already know (CLAUDE.md section 11 / core pack): task dir with plan/README.md (objective, real file paths, phase sequencing table, risks, Definition of Done) plus phase-N docs, each with a self-contained copy-paste agent prompt and measurable acceptance criteria. Honor every decision and the final running plan from the interview.
- Do NOT implement anything and do NOT create git branches — planning only.
- Finish your FINAL message with this exact line on its own:
  PLAN SAVED: <absolute path to the plan dir>

The user's idea:
{{.Idea}}
```

Also add exported helpers used by phase 2 (same file):

```go
// BuildAnswerMessage renders the resume message for an operator answer.
func BuildAnswerMessage(q PlanningQuestion, selected []string, otherText string) string
// BuildRefineMessage renders the resume message for refinement instructions.
func BuildRefineMessage(instructions string) string
// BuildProceedMessage renders the terminal PROCEED instruction.
func BuildProceedMessage() string
```

Content contracts (tested in `prompt_test.go`):
- Answer: names the question id, lists each selected option as `id — label`, and, if
  `otherText != ""`, an `Other: <text>` line; ends with "Rebuild the running plan
  around this decision and continue the interview per the protocol (one question,
  fenced json block)."
- Refine: quotes the instructions verbatim inside a fenced block; instructs
  "Rebuild affected plan fields around all accumulated decisions and these
  instructions, then ask exactly one next question in that direction, per the
  protocol."
- Proceed: the literal marker line `PROCEED — write the plan now.` followed by
  "Execute PHASE B of your instructions."

### 4. Migration — `internal/store/migrations/0034_planning_wizard.sql`

Note: numbering skips 0030 (absent upstream); 0034 is the next free slot — verify
`ls internal/store/migrations | tail -1` is `0033_trajectory_judgments.sql` before
creating, bump the filename if the sequence moved.

```sql
-- Planning wizard durable state (interactive planning v2) + phase-run state.

CREATE TABLE planning_sessions (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id       INTEGER NOT NULL,
    session_uuid     TEXT NOT NULL UNIQUE,
    status           TEXT NOT NULL DEFAULT 'generating',
        -- generating|awaiting_answer|proceeding|done|failed|cancelled
    idea             TEXT NOT NULL,
    running_plan     TEXT,   -- JSON PlanningSummary (latest)
    current_question TEXT,   -- JSON PlanningQuestion, NULL when none/parse-failed
    raw_reply        TEXT,   -- latest assistant text when parse failed (fallback UI)
    plan_dir         TEXT,   -- from the PLAN SAVED: line
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);
CREATE INDEX idx_planning_sessions_project ON planning_sessions(project_id, id DESC);

CREATE TABLE planning_turns (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    planning_session_id INTEGER NOT NULL REFERENCES planning_sessions(id) ON DELETE CASCADE,
    seq                 INTEGER NOT NULL,
    question            TEXT NOT NULL,  -- JSON PlanningQuestion
    answer              TEXT,           -- JSON {kind:'answer'|'refine', selectedOptionIds:[], otherText?, instructions?}
    reasoning           TEXT,           -- pre-JSON analysis + thinking blocks
    created_at          TEXT NOT NULL,
    UNIQUE(planning_session_id, seq)
);

-- Phase-run state (plans↔board separation): a phase executes directly, no board task.
ALTER TABLE epic_phases ADD COLUMN run_session_uuid TEXT;
ALTER TABLE epic_phases ADD COLUMN run_state TEXT NOT NULL DEFAULT 'idle';
    -- idle|running|done|failed
ALTER TABLE epic_phases ADD COLUMN run_started_at TEXT;
ALTER TABLE epic_phases ADD COLUMN run_error TEXT;
```

Migration runner picks up files automatically (same as 0031–0033 — verify by
running `make test`, the store tests apply all migrations to a temp DB).

## Copy-paste agent prompt

```
You are implementing Phase 1 of "Interactive Planning v2" in the repo /Volumes/Work/swarmery.
Work on branch feat/interactive-planning-v2 (create it off dev if absent). All code lives under tools/swarmery/.

READ FIRST (in this order):
1. /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/spec.md
2. This phase doc (plan/phase-1-protocol-and-prompt.md) — the Design section is the contract; implement it as written.
3. tools/swarmery/internal/planning/prompt.go and prompt_test.go (current contract you are replacing)
4. tools/swarmery/internal/store/migrations/0033_trajectory_judgments.sql (migration file style)
5. tools/swarmery/CLAUDE.md — repo conventions ("make test" = go vet + go test)

TASKS (TDD: write the failing test, see it fail, implement, see it pass, commit each numbered task separately with conventional commits):
1. Create tools/swarmery/internal/planning/protocol.go with the types from Design §1 exactly (names/json tags verbatim — phase 2 and the frontend depend on them).
2. Write tools/swarmery/internal/planning/protocol_test.go — table-driven TestParseTurn covering ALL cases listed in Design §2 (clean fence, bare JSON, prose around, truncated-repair, trailing-comma repair, no JSON ⇒ nil question + full-text reasoning, wrong type, <2 options rejected, multi_select+isOther, Ukrainian text). Then implement ParseTurn + repairJSON until green.
3. Rewrite tools/swarmery/internal/planning/prompt.go with the new template from Design §3 (verbatim body) and add BuildAnswerMessage/BuildRefineMessage/BuildProceedMessage. Update prompt_test.go: BuildPrompt still interpolates the idea; new tests assert the answer/refine/proceed message contracts from Design §3.
4. Create tools/swarmery/internal/store/migrations/0034_planning_wizard.sql from Design §4 (verify 0033 is still the latest first; bump filename if not).
5. Verify: cd tools/swarmery && make test — everything green. Also run: go test ./internal/planning -v -run 'TestParseTurn|TestBuild' and paste the output in your report.

DO NOT: touch internal/api, service.go, runner.go, or any web/ files (phase 2/3 own those). Do not add new dependencies.

REPORT BACK: list of commits, test output for the two commands above, and any deviation from this doc with justification.
```

## Acceptance criteria

- [x] `internal/planning/protocol.go` defines `PlanningOption`, `PlanningSummary`, `PlanningQuestion`, `ParsedTurn`, `ParseTurn` with the exact JSON tags from Design §1
- [x] `ParseTurn` passes the full damage-matrix test table (fenced/bare/truncated/trailing-comma/absent/invalid/i18n) in `protocol_test.go`
- [x] `prompt.go` template contains the fenced-json contract, the "exactly one question per turn" rule, the `isOther` requirement, and the unchanged `PLAN SAVED:` terminal line; `BuildPrompt` signature unchanged
- [x] `BuildAnswerMessage`/`BuildRefineMessage`/`BuildProceedMessage` exist and their content contracts are asserted in `prompt_test.go`
- [x] `0034_planning_wizard.sql` creates `planning_sessions`, `planning_turns`, and the four `epic_phases` run columns; store tests apply it cleanly
- [x] `cd tools/swarmery && make test` green; no files outside `internal/planning` + `internal/store/migrations` changed

## Completion Report

Shipped the wizard's foundation: `internal/planning/protocol.go` (types + `ParseTurn` with a
three-strategy `repairJSON` — trailing-prose trim, unclosed-brace close, string-aware
trailing-comma strip), the new interview prompt with `BuildAnswerMessage` /
`BuildRefineMessage` / `BuildProceedMessage`, and migration `0034_planning_wizard.sql`
(`planning_sessions`, `planning_turns`, four `epic_phases` run columns).

- Commits: `8389dbc` (protocol+parser), `439c567` (prompt+builders), `b2ec34f` (migration),
  repair fixes `647b593`, `bfe5034`
- Verification: table-driven damage-matrix tests (fenced/bare/truncated/trailing-comma/absent/
  invalid/UA text) green; `make test` green
- Deviations: none — Design implemented verbatim
