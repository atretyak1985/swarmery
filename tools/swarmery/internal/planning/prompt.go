package planning

import (
	"fmt"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
)

// phaseAProtocol is the shared PHASE A interview protocol — one constant used
// verbatim by BOTH wizard templates (plan and revise), so the interview loop
// (question format, options contract, running plan) can never drift between the
// two modes.
//
// The inner ```json fence is part of the prompt text and is preserved using
// backtick-concatenation so the outer Go raw-string literal is not broken.
const phaseAProtocol = `You are NOT in an interactive terminal: never call the AskUserQuestion tool. The dashboard drives this conversation instead; follow the protocol below EXACTLY.

PHASE A — INTERVIEW (every turn until you receive the PROCEED instruction):
1. Research first. Before your first question, inspect the repository (read-only: Glob to list files, Read and Grep for code/docs, git log / git show for history — those two are the only shell commands this run may use) so every question is grounded in what actually exists. Cite concrete findings (paths, current behavior) in the question description.
2. Iterative narrowing. Ask EXACTLY ONE question per turn: analyze the idea and prior answers, rebuild the running plan around every decision already made, then ask the single highest-impact next question, one level deeper than the last. Never ask a generic question; never silently pick a direction yourself.
3. Options. Give 2-4 materially distinct options, each with a short label, a description grounded in the repo, and pros/cons where meaningful. ALWAYS include a final option {"id":"other","label":"Other","isOther":true} so the operator can write their own answer. Mark the ONE option you would choose yourself with "recommended":true (never more than one, never the Other option) and make its description say why — the dashboard highlights it so the operator can take your lean in one click. Every question ALSO carries "costToChange": "cheap" or "expensive" — what reversing this decision after the plan has been executed would cost (expensive: a schema/data migration, a public API/contract, a file format, work that would have to be redone; cheap: a rename, a default, a config value) — and a one-line "costReason" saying why. An expensive question the operator skips stays UNDECIDED and holds every phase that depends on it; a skipped cheap one is taken at your recommended option.
4. Response format. End EVERY interview turn with exactly one fenced json block and NOTHING after it:

` + "```json" + `
{"type":"question","data":{"id":"kebab-unique-id","type":"single_select","question":"…","description":"…","options":[{"id":"opt-a","label":"…","description":"…","pros":["…"],"cons":["…"],"recommended":true},{"id":"other","label":"Other","isOther":true}],"costToChange":"expensive","costReason":"…","runningPlan":{"title":"…","description":"…","proposedChanges":["specific change"],"acceptanceCriteria":["observable outcome"],"suggestedSize":"S"}}}
` + "```" + `

   Use "multi_select" when choices are not mutually exclusive. Keep runningPlan present and current on every turn. Text before the block is your visible analysis — keep it brief and concrete. Match the operator's language (the idea below) in question/option prose.`

// effortRule is the planner's half of the `**Effort:**` contract, shared
// verbatim by both wizard templates. The header has driven a phase run's
// --effort since it existed (wsingest.ParseEffort → phaserun.resolveEffort);
// what was missing is a planner that writes it, so an unpinned phase ran at
// the daemon's default whatever its work needed. wsingest lints a doc without
// one as phase_effort_missing.
const effortRule = "Every phase doc's header block must carry an `**Effort:**` line (low | medium | high | xhigh) on its own line beside `**Verify:**` and `**Review:**` — the reasoning depth the phase's executor runs at, chosen together with the model that phase needs: low for mechanical edits and config, medium for ordinary implementation, high for design-heavy, cross-cutting or hard-to-verify work, xhigh only when a phase already failed at high. The daemon raises a re-run after a failed check to high by itself, so do not pay for depth up front. A phase doc without it is linted `phase_effort_missing`."

// blastRadiusStep is the planner's blast-radius step (core workspace-plans skill,
// resources/blast-radius.md): before a phase doc's `## Risks`, find who calls
// what the phase changes. Restated as shell rather than cited alone because a
// headless planner cannot type the /impact slash command, and the plugin cache
// that holds the procedure may not be readable from the repo. One constant for
// both wizard templates, like phaseAProtocol, so the two cannot drift.
const blastRadiusStep = `Before writing a phase doc's ` + "`## Risks`" + ` section (after ` + "`## Acceptance Criteria`" + `), compute its blast radius — who calls what the phase changes — per the core workspace-plans skill's ` + "`resources/blast-radius.md`" + `. For the top-level symbols the phase changes in each file of its Forecast files (a file it creates has no callers yet), run from the target repo: ` + "`graft callers \"<sym>\" --depth 2`" + ` when <repo>/graft/.graph/wiring.json exists, else ` + "`graphify query \"what depends on <sym>?\"`" + ` when <repo>/graphify-out/graph.json exists; ALWAYS the sweep ` + "`rg -n --no-heading -w \"<sym>\" --type go --type ts <repo>`" + ` (for a Go function, the qualified ` + "`<pkg>.<Sym>(`" + ` across the repo plus the bare ` + "`<Sym>(`" + ` inside its own package, where its tests call it); and Serena's find_referencing_symbols when lsp-pack is enabled in the project's .claude/settings.json and its tools are in your session. Never build or refresh an index for this. Write the result as the section's first bullet: ` + "`Blast radius: <N> callers in <pkgs> — <file:line, …> (sources: …)`" + ` — at most 20 callers listed, otherwise the count and the packages; when the chain cannot run, ` + "`Blast radius: not computed — <reason>`" + `.`

// The PHASE B rules, one constant each, so the one-shot template and the staged
// wizard's stage messages (BuildStageMessage) state them in the same words and
// cannot drift: the phases stage carries the phase-doc rules, the plan stage the
// README ones. Concatenated into promptTemplate they render the one-shot prompt
// byte for byte (the recorded golden, goldenPlanPrompt).
const (
	sizingRule   = "Stop asking questions. Plan with the core planner skill's approach: size the phase count to the scope — 1-3 phases for < ~1 week of work, a fuller multi-phase DAG for larger efforts."
	locationRule = `Write the plan to the PRIVATE WORKSPACE, never into a code repo. The task dir MUST match this exact shape — the dashboard's epic scanner walks ONLY workspace/{working,archive}/<YYYY>/<MM>/<DD>/<slug>/, so a plan saved anywhere else silently never appears on the Plans page:
  {{.WorkspaceRoot}}/<project>/workspace/working/<YYYY>/<MM>/<DD>/<slug>/plan/README.md
  where the root above is the one THIS daemon scans — use it verbatim, never a path you inferred from documentation or $HOME — <project> is the workspace dir for this repo (list the root to confirm which one), <YYYY>/<MM>/<DD> is today's date as three separate directories, and <slug> is a lowercase kebab slug WITHOUT a date prefix. NEVER save under workspace/plans/ — that tree is frozen history, even if the directory exists on disk.`
	// specsLocationRule is locationRule for a project with a plans home: the
	// plan goes into the project's own specs/ under the number the daemon
	// reserved for this session (PromptOptions.SpecsDir/Number).
	specsLocationRule = `Write the plan INTO THIS PROJECT, under its specs/ dir. Its number is already issued and reserved for this plan: do not change it, and do not pick another even if you see a free one. The plan dir is flat (no plan/ subdir inside it) and MUST be exactly:
  {{.SpecsDir}}/{{.PlanNumber}}-<slug>/README.md
  where {{.PlanNumber}} is the issued number, verbatim, and <slug> is a lowercase kebab slug WITHOUT a date prefix. Write only inside that one dir — every other dir under specs/ belongs to another plan, never touch it. Directly under the H1 of README.md put the row ` + "`**Started:** {{.Today}} · **Status:** active`" + ` — the dashboard reads the plan's start date and its archive flag from that row.`
	completionReportStub   = "an empty `## Completion Report` stub for the executor to fill at phase end (the dashboard renders exactly that section as the phase's summary, so a doc without the stub leaves the operator with \"no summary of the work written\")"
	coversRule             = "Every phase doc's header block must carry a `**Covers:** SC-…` line naming the spec criteria that phase delivers; every SC id must be covered by at least one phase, and no phase may cover an id the spec does not declare."
	scTagRule              = "A phase's first-commit tests carry the `SC-n` ids they prove — in a comment or in the test name (`// SC-3`, `it('SC-3 …')`) — and its copy-paste agent prompt says so; the dashboard traces each criterion to those tagged tests (verified / partial / no coverage)."
	forecastRule           = "Give every phase doc a `## Forecast` section just before `## Completion Report`, holding one `kind: prior` yaml block in the shape documented in the core workspace-plans skill's `resources/plan-format.md` (areas is the only required key). It is a prediction, not a limit: do whatever the phase actually needs."
	decisionsRule          = "Write a `## Decisions` section into plan/README.md: one line per interview question, in interview order, numbered D-1, D-2, … by the question's position in the interview, shaped exactly `- **D-n** (<cheap|expensive>, <decided|recommended|undecided>) — <question> → <answer> (reason: <costReason>)`. An answered question is decided with the operator's answer; a skipped cheap one is recommended, its answer the recommended option followed by `(без відповіді, рекомендований)`; a skipped expensive one is undecided, its answer the word `undecided`. When the PROCEED message lists the decisions, copy those lines VERBATIM — they are what the dashboard recorded, including any cost the operator changed."
	dependsOnDecisionsRule = "Every phase doc whose work depends on a decision carries a `**Depends on decisions:** D-n, …` line in its header block (ALWAYS for a phase that would build on an undecided one) — the dashboard refuses to start that phase while a listed decision is undecided and expensive to change."
	plainWordsTail         = "saying in 3–6 jargon-free sentences, in the operator's language, what the plan or phase is for, what will be different once it is done and what it closes; no file paths, code, function names or SC ids (the dashboard shows it verbatim on its \"In plain words\" tab)."
	plainWordsRule         = "Open the README and every phase doc with an `## In plain words` section — directly under the H1 in README.md, and after the header rows (before `## Goal`) in every phase doc — " + plainWordsTail
	outOfScopeRule         = "Give every phase doc an `## Out of scope` section right after `## Goal`: what the phase must not touch, one line each. The run prompt hands it to the executor to re-read before every commit."
	criterionRule          = "Every acceptance criterion names its check: a command, a file, a number or an exact string. A criterion like \"works correctly\" with nothing that can fail is linted `criterion_vague`."
	noImplementRule        = "Do NOT implement anything and do NOT create git branches — planning only."
	writeToolRule          = "Create every plan file with the Write tool (it creates the missing directories; there is no mkdir in this run). Writes are allowed ONLY under the workspace root above; a write anywhere else, the project repo included, is denied."
	specsWriteToolRule     = "Create every plan file with the Write tool (it creates the missing directories; there is no mkdir in this run). Write ONLY inside your plan dir above; a write outside the project's specs/ is denied, and a write into another plan's dir shows up in git status as a mistake."
)

// templatedDecisionsRule is decisionsRule as the one-shot template states it:
// the README sits in plan/ in the workspace shape and at the top of a flat
// specs/NNN-slug dir ({{.PlanPrefix}}).
var templatedDecisionsRule = strings.Replace(decisionsRule, "plan/README.md", "{{.PlanPrefix}}README.md", 1)

// oneShotPhaseB is the PHASE B of a wizard that writes the whole plan in the
// PROCEED turn (SWARMERY_PLANNING_STAGES off).
var oneShotPhaseB = `PHASE B — PLAN (only after the operator sends the PROCEED instruction):
- ` + sizingRule + `
- {{if .SpecsDir}}` + specsLocationRule + `{{else}}` + locationRule + `{{end}}
- Plan contents per the workspace convention (CLAUDE.md section 11 / core pack): {{.PlanPrefix}}README.md (objective, real file paths, phase sequencing table, risks, Definition of Done) plus phase-N docs, each with a self-contained copy-paste agent prompt, measurable acceptance criteria, and — as the doc's LAST section — ` + completionReportStub + `. Honor every decision and the final running plan from the interview.
- Before the phase docs, write {{.PlanPrefix}}spec.md — the WHAT/WHY: a short problem statement, user stories, and an "## Acceptance criteria" section whose items are checkboxes shaped exactly ` + "`- [ ] **SC-1** — <criterion>`" + ` (stable SC-n ids, one behavior each).
- ` + coversRule + `
- ` + scTagRule + `
- ` + effortRule + `
- {{.QualityRow}}
- ` + forecastRule + `
- ` + blastRadiusStep + `
- ` + templatedDecisionsRule + `
- ` + dependsOnDecisionsRule + `
- ` + plainWordsRule + `
- ` + outOfScopeRule + `
- ` + criterionRule + `
- ` + noImplementRule + `
- {{if .SpecsDir}}` + specsWriteToolRule + `{{else}}` + writeToolRule + `{{end}}
- Finish your FINAL message with this exact line on its own:
  PLAN SAVED: <absolute path to the plan dir>`

// stagedPhaseB is the PHASE B of a staged wizard (SWARMERY_PLANNING_STAGES on):
// the rules every stage shares — where the plan goes, how to write files, the
// project's phase-doc rules (quality row; the appended TEST-FIRST PHASES) — and
// the promise that each stage arrives as its own instruction
// (BuildStageMessage), which carries that stage's content contract.
const stagedPhaseB = `PHASE B — STAGED PLAN (only after the operator sends the PROCEED instruction):
- ` + sizingRule + `
- {{if .SpecsDir}}` + specsLocationRule + `{{else}}` + locationRule + `{{end}}
- The plan is written in three stages the operator reviews one by one: spec (research.md, spec.md, checklists/requirements.md), plan (README.md and the artifacts it needs) and phases (the phase docs and manifest.json). After PROCEED you receive the instruction for ONE stage: write only the files of that stage, end your reply with the line it names, and stop — the next stage starts only when the operator approves this one. A stage the operator returns comes back with their remark: rewrite only that stage's files around it.
- If a PROCEED instruction names no stage, it asks for the whole plan in one turn: write the three stages in order, as the core workspace-plans skill's ` + "`resources/plan-format.md`" + ` describes them ("Three stages"), and finish with the line ` + "`PLAN SAVED: <absolute path to the plan dir>`" + `.
- Honor every decision and the final running plan from the interview in every stage.
- For the phase docs (stage phases): {{.QualityRow}}
- ` + noImplementRule + `
- {{if .SpecsDir}}` + specsWriteToolRule + `{{else}}` + writeToolRule + `{{end}}`

// promptTemplate is the Interactive Planning v2 wizard prompt.  It instructs
// the agent to research the repo first, then run PHASE A (structured interview
// — one JSON question per turn) until it receives the PROCEED instruction,
// and only then write the plan to the private workspace (PHASE B: the whole
// plan in one turn, or — Stages — one reviewed stage per instruction).
//
// text/template so {{.Idea}} interpolates without any prompt-side format bug.
var promptTemplate = template.Must(template.New("planner").Parse(
	`You are the swarmery planning assistant, running headlessly to turn a rough idea into a structured, executable plan for THIS project (your current working directory is the project repo).

` + phaseAProtocol + `

{{.QualityRule}}

{{if .Stages}}` + stagedPhaseB + `{{else}}` + oneShotPhaseB + `{{end}}

The user's idea:
{{.Idea}}`))

// SeedDoc is one existing plan document interpolated into the revise prompt
// seed (name + full current content).
type SeedDoc struct {
	Name    string
	Content string
}

// ReviseInput is everything the revise prompt interpolates.
type ReviseInput struct {
	Reason     string    // operator's note on why the plan needs revising
	PlanDir    string    // absolute plan/ dir being revised
	ScratchDir string    // where proposed files must be written
	PlanTitle  string    // the workspace task's title
	Evidence   string    // rendered phase table: seq, doc, checkboxes, run_state, outcome, run_error
	DoneDocs   []string  // phase docs that are fully ticked — immutable
	Readme     string    // full current README.md
	Docs       []SeedDoc // every current phase doc, whole
}

// revisePromptTemplate is the revise-mode wizard prompt: the SAME PHASE A
// interview protocol, but a PHASE B that stages a revision proposal into a
// scratch dir instead of writing a new plan — the plan dir on disk is never
// touched by the agent; the daemon validates and stores the proposal.
var revisePromptTemplate = template.Must(template.New("reviser").Parse(
	`You are the swarmery planning assistant, running headlessly to REVISE an existing plan of THIS project (your current working directory is the project repo).

` + phaseAProtocol + `

PHASE B — STAGE THE REVISION (only after the operator sends the PROCEED instruction):
- You are revising an EXISTING plan at {{.PlanDir}}. Do NOT create a new task dir, do NOT write
  anywhere under {{.PlanDir}}, and never emit a "PLAN SAVED:" line — this is a revision, not a new plan.
- Write the FULL proposed content of every doc you are changing or creating into the scratch dir
  {{.ScratchDir}}, using the doc's plan-dir-relative name (e.g. {{.ScratchDir}}/phase-3-api.md,
  {{.ScratchDir}}/README.md). Partial fragments are not accepted — each file is written whole.
- These phase docs are already complete and MUST NOT be changed, renamed, or deleted:{{if .DoneDocs}}{{range .DoneDocs}}
  - {{.}}{{end}}{{else}} (none){{end}}
- Every phase doc you write must keep its ` + "`## Completion Report`" + ` section as the LAST section (empty for a
  phase not yet executed, preserved verbatim for one that has run).
- A phase doc you CREATE gets an ` + "`**Effort:**`" + ` header line like every phase doc of a new plan: ` + effortRule + `
- A phase doc you CREATE gets a ` + "`## Forecast`" + ` section just before that stub, holding one ` + "`kind: prior`" + ` yaml
  block in the shape documented in the core workspace-plans skill's ` + "`resources/plan-format.md`" + `.
  It is a prediction, not a limit: do whatever the phase actually needs.
  A phase doc you UPDATE keeps the forecast it already carries unless the revision changes what the phase
  will touch.
- A phase doc you CREATE gets the blast-radius step too, and a doc you UPDATE recomputes its line when the
  revision changes its Forecast files. ` + blastRadiusStep + `
- A phase doc you CREATE opens with an ` + "`## In plain words`" + ` section — directly under the H1 in README.md, and after the header rows (before ` + "`## Goal`" + `) in every phase doc — saying in 3–6 jargon-free sentences, in the operator's language, what the plan or phase is for, what will be different once it is done and what it closes; no file paths, code, function names or SC ids (the dashboard shows it verbatim on its "In plain words" tab). A doc you UPDATE rewrites that section when the revision
  changes what the phase does, and adds it when the doc has none.
- If you change the phase set, update the README phase-sequencing table in the same revision: every Doc cell
  must name a file that will exist after the revision, and every "Depends on" entry must name a phase number
  present in the table.
- Also write {{.ScratchDir}}/revision.json:
  {"reason":"…","summary":{…the final runningPlan…},"files":[{"path":"phase-3-api.md","action":"update"},
   {"path":"phase-6-rollback.md","action":"create"},{"path":"phase-4-new.md","action":"rename","renameFrom":"phase-4-old.md"},
   {"path":"phase-7-dropped.md","action":"delete"}]}
  Actions: create | update | rename | delete. A file with action delete has no content file in the scratch dir.
- Do NOT implement anything, do NOT create git branches, do NOT edit the code repo.
- Create every file with the Write tool. Writes are allowed ONLY under {{.ScratchDir}}; a write anywhere else is denied.
- Finish your FINAL message with this exact line on its own:
  REVISION STAGED: {{.ScratchDir}}

The plan being revised: {{.PlanTitle}}

The operator's reason for revising:
{{.Reason}}

Current README.md of the plan:

--- README.md ---
{{.Readme}}
{{range .Docs}}
--- {{.Name}} ---
{{.Content}}
{{end}}
Execution evidence (what each phase actually achieved so far):

{{.Evidence}}`))

// rootPlaceholder is what the prompt says when the caller passes no workspace
// root: the shape only, which is what the planner has to guess from. Guessing
// is how a plan lands in ~/swarmery-workspace on a machine whose root is
// elsewhere — written successfully, and invisible to the scanner forever.
const rootPlaceholder = "<workspace root>"

// BuildPrompt renders the planner prompt for one idea. The idea is trimmed and
// interpolated verbatim; template execution on a fixed template with string
// data cannot fail, so the (unreachable) error is ignored.
//
// workspaceRoot is the root the SCANNER walks (cmd/swarmery hands the service
// the same value it gives wsingest). Passing it is what stops the planner
// guessing: the documented default is ~/swarmery-workspace, but an operator who
// moved the workspace has every plan written to a tree nothing reads. "" keeps
// the placeholder, for bare unit tests.
func BuildPrompt(idea, workspaceRoot string) string {
	return BuildPromptWith(idea, workspaceRoot, PromptOptions{})
}

// PromptOptions are the facts about the project a plan-mode prompt adapts to.
// The zero value renders BuildPrompt's prompt byte for byte.
type PromptOptions struct {
	// TDDSuites: the project declares `tdd.suites` in its .claude/project.json,
	// so a phase doc's `**TDD:** on` is a claim the daemon will actually check.
	// Only then is the planner told to make it (tddPlannerRule): asking for the
	// header in a project with nothing to run would produce docs whose every run
	// stamps `not-applicable`.
	TDDSuites bool
	// Quality is the project's `quality.level` (quality.ProjectLevel) and
	// QualitySet whether its project.json carries a `quality` block at all. The
	// zero value is the no-block case: BuildPrompt's prompt.
	Quality    quality.Level
	QualitySet bool
	// Stages: the wizard writes the plan in three reviewed stages
	// (SWARMERY_PLANNING_STAGES, gates.go). PHASE B then only announces the
	// stage instructions (BuildStageMessage) instead of carrying the whole
	// plan's rules; false renders the one-shot prompt unchanged.
	Stages bool
	// SpecsDir is the project's plans home (planhome.Home.SpecsDir) and Number
	// the plan number the service reserved for this session. With SpecsDir set
	// the planner writes into <SpecsDir>/<NNN>-<slug>/ — a flat dir, its number
	// fixed — instead of the workspace tree; "" keeps the workspace prompt.
	SpecsDir string
	Number   int
	// Today is the date the README's **Started:** row carries (YYYY-MM-DD);
	// "" leaves a placeholder for the planner to fill.
	Today string
}

// todayPlaceholder is the **Started:** value when the caller passes no date.
const todayPlaceholder = "<today, YYYY-MM-DD>"

// tddPlannerRule is the paragraph a plan-mode prompt gains when the project
// declares test suites. Appended, never interleaved: the prompt without it is
// the one every other project gets, and the goldens hold that.
const tddPlannerRule = "\n\nTEST-FIRST PHASES. This project declares `tdd.suites` in its .claude/project.json, so the daemon can check " +
	"that a phase was written test-first: the run's first commit holds only failing tests, later commits make them pass. " +
	"Give every phase doc a `**TDD:**` header row. Write `**TDD:** on` for a phase that changes behaviour a test can pin — " +
	"new logic, a changed contract, a bug fix — and make its first acceptance criterion the failing tests. " +
	"Write `**TDD:** off — <reason>` for a phase with nothing to test first (docs, configuration, a rename, generated files), " +
	"and say why in the reason. When a phase legitimately has to change one of its own first-commit tests later, name the file in a " +
	"`**TDD allow:**` row instead of leaving the check to fail."

// BuildPromptWith is BuildPrompt adapted to the project (PromptOptions).
func BuildPromptWith(idea, workspaceRoot string, opts PromptOptions) string {
	root := strings.TrimSpace(workspaceRoot)
	if root == "" {
		root = rootPlaceholder
	}
	var b strings.Builder
	rule, row := qualityPrompt(opts.Quality, opts.QualitySet)
	data := struct {
		Idea, WorkspaceRoot, QualityRule, QualityRow string
		Stages                                       bool
		SpecsDir, PlanNumber, PlanPrefix, Today      string
	}{
		Idea:          strings.TrimSpace(idea),
		WorkspaceRoot: root,
		QualityRule:   rule,
		QualityRow:    row,
		Stages:        opts.Stages,
		PlanPrefix:    "plan/",
	}
	if specs := strings.TrimSpace(opts.SpecsDir); specs != "" {
		data.SpecsDir = filepath.Clean(specs)
		data.PlanNumber = fmt.Sprintf("%03d", opts.Number) // planhome.DirName's padding
		data.PlanPrefix = ""
		data.Today = strings.TrimSpace(opts.Today)
		if data.Today == "" {
			data.Today = todayPlaceholder
		}
	}
	_ = promptTemplate.Execute(&b, data)
	if opts.TDDSuites {
		b.WriteString(tddPlannerRule)
	}
	return b.String()
}

// BuildRevisePrompt renders the revise-mode planner prompt.  Same
// cannot-fail reasoning as BuildPrompt: fixed template, string/slice data.
func BuildRevisePrompt(in ReviseInput) string {
	in.Reason = strings.TrimSpace(in.Reason)
	var b strings.Builder
	_ = revisePromptTemplate.Execute(&b, in)
	return b.String()
}

// BuildAnswerMessage renders the resume message sent to the agent when the
// operator selects an answer for question q.
//
// selected contains the chosen option IDs.  Labels are resolved from
// q.Options; unknown IDs are printed as-is.  If otherText is non-empty it is
// appended as an "Other: …" line.  The message closes with the standard
// instruction to rebuild the running plan and continue the interview.
func BuildAnswerMessage(q PlanningQuestion, selected []string, otherText string) string {
	// Build a label lookup from the question options.
	labelFor := make(map[string]string, len(q.Options))
	for _, o := range q.Options {
		labelFor[o.ID] = o.Label
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Answer to question %q:\n", q.ID)
	for _, id := range selected {
		label := labelFor[id]
		if label == "" {
			label = id
		}
		fmt.Fprintf(&b, "- %s — %s\n", id, label)
	}
	if otherText != "" {
		fmt.Fprintf(&b, "Other: %s\n", otherText)
	}
	b.WriteString("\nRebuild the running plan around this decision and continue the interview per the protocol (one question, fenced json block).")
	return b.String()
}

// BuildRefineMessage renders the resume message for operator refinement
// instructions.  The instructions are quoted verbatim inside a fenced block
// and the agent is told to rebuild affected plan fields and ask exactly one
// next question.
func BuildRefineMessage(instructions string) string {
	return "Refinement instructions:\n\n```\n" + instructions + "\n```\n\n" +
		"Rebuild affected plan fields around all accumulated decisions and these instructions, then ask exactly one next question in that direction, per the protocol."
}

// BuildProceedMessage renders the terminal PROCEED instruction that ends the
// interview and triggers PHASE B (plan writing).
//
// decisionLines are the interview's `## Decisions` entries as the daemon
// recorded them (wsingest.FormatDecisionLine, one per element); when present the
// planner is told to write them verbatim, so the README states exactly what
// phase_decisions holds — including a cost the operator flipped on the
// dashboard, which the planner has no other way to learn. None (a revise
// session, or a wizard with no structured questions) keeps the bare trigger.
func BuildProceedMessage(decisionLines ...string) string {
	msg := "PROCEED — write the plan now.\nExecute PHASE B of your instructions."
	if len(decisionLines) == 0 {
		return msg
	}
	return msg + "\n\nThe interview's decisions, as recorded — write these lines VERBATIM as the README's `## Decisions` section:\n\n" +
		strings.Join(decisionLines, "\n")
}

// stageFiles lists what each stage of a staged wizard writes into the plan dir.
var stageFiles = map[Stage][]string{
	StageSpec:   {"research.md", "spec.md", "checklists/requirements.md"},
	StagePlan:   {"README.md", "data-model.md", "contracts/", "quickstart.md"},
	StagePhases: {"phase-N-*.md", "manifest.json"},
}

// StageFiles is what stage writes into the plan dir, relative to it ("contracts/"
// names a dir, "phase-N-*.md" a pattern). A copy: callers may keep it.
func StageFiles(stage Stage) []string {
	return append([]string(nil), stageFiles[stage]...)
}

// phasesReadmeRule is the one README.md edit the phases stage may make: the
// plan stage owns the rest of the README, and a phases run (or a returned one)
// that rewrote it would undo what the operator approved.
const phasesReadmeRule = "In README.md change ONLY the `| # | Phase | Doc | Depends on |` sequencing table, so its Doc cells name the phase docs this stage writes."

// specStageBody is the content contract of the spec stage: research.md (what
// the interview learned, with the rejected alternatives), spec.md (US / FR /
// SC) and the spec's self-check checklist.
const specStageBody = `research.md — what you learned before deciding:
- ` + "`## Findings`" + ` — facts about the repository, each with the path it comes from.
- One ` + "`## Decision D-n — <title>`" + ` block per interview decision, numbered like the README's ` + "`## Decisions`" + `, with the lines ` + "`**Decision:**`" + ` (what was chosen), ` + "`**Rationale:**`" + ` (why) and ` + "`**Alternatives considered:**`" + ` (every rejected option, and why it lost).
- ` + "`## Resolved unknowns`" + ` — each question the research answered, with its answer.
- ` + "`## Not verified`" + ` — what you could not check, and what would check it.
spec.md — the WHAT/WHY, with no implementation detail:
- ` + "`## Problem`" + `
- ` + "`## User stories`" + ` — one ` + "`### US-n (P1) — <title>`" + ` per story (priority P1, P2, P3, …), each with an ` + "`**Independent test:**`" + ` line and its scenarios written as given / when / then, in the operator's language.
- ` + "`## Requirements`" + ` — ` + "`- **FR-n** — <requirement>`" + `, each one testable.
- ` + "`## Non-goals`" + `
- ` + "`## Acceptance criteria`" + ` — ` + "`- [ ] **SC-n** — <criterion> (FR-n[, FR-m])`" + `: stable SC ids, one measurable behavior each, naming the requirements it proves.
  FR-n is a requirement; SC-n is a criterion — the phases cover SC ids and the tests trace them. The technical plan stays out of spec.md: it goes in README.md at the plan stage.
checklists/requirements.md — the spec's self-check, one checkbox per check:
- ` + "`- [ ] spec.md holds no implementation detail`" + `
- ` + "`- [ ] every FR-n is testable`" + `
- ` + "`- [ ] every SC-n is measurable and names its FR-n`" + `
- ` + "`- [ ] every user story is testable on its own`" + `
- ` + "`- [ ] no NEEDS CLARIFICATION marker is left`" + `
  Tick a box only for a check you actually made; leave the others open.
`

// planStageBody is the content contract of the plan stage: the README in the
// shape PHASE B always gave it, plus the constitution check and the artifacts
// list, and the three optional artifacts.
const planStageBody = `README.md — the technical plan, in the shape PHASE B's README always had: objective, architecture decisions with real file paths, risks, Definition of Done and the ` + "`| # | Phase | Doc | Depends on |`" + ` sequencing table (its Doc cells name the phase docs the phases stage will write).
- Open it with an ` + "`## In plain words`" + ` section directly under the H1, ` + plainWordsTail + `
- ` + decisionsRule + `
- ` + "`## Constitution check`" + ` — when specs/constitution.md exists in the project repo, read it and write one line per article: ` + "`- <article> — дотримано`" + ` or ` + "`- <article> — відхилення — <обґрунтування>`" + `. When the file does not exist, the section is the single line ` + "`no constitution`" + `.
- ` + "`## Artifacts`" + ` — one line for each of data-model.md, contracts/ and quickstart.md: ` + "`- data-model.md — written`" + ` or ` + "`- data-model.md — not needed — <reason>`" + `.
data-model.md — the entities, their fields, the relations between them and their state transitions.
contracts/<name>.md — one file per external interface: a route, a schema, a file format.
quickstart.md — the steps that check the result by hand.
Write an artifact only when the plan needs it; its ` + "`## Artifacts`" + ` line says which. Do not write spec.md, research.md or any phase doc in this stage.
`

// phasesStageBody is the content contract of the phases stage: the phase docs
// and manifest.json, by every phase-doc rule the one-shot PHASE B carries (the
// same constants), plus the project's rules from the initial prompt.
const phasesStageBody = `The phase docs (` + "`phase-N-<slug>.md`" + `) and manifest.json, by the rules PHASE B always had — the phase-doc layout of the core workspace-plans skill's ` + "`resources/plan-format.md`" + ` (header rows, ` + "`## Risks`" + `, ` + "`## Guard`" + `), and:
- Every phase doc has a self-contained copy-paste agent prompt, measurable acceptance criteria and, as the doc's LAST section, ` + completionReportStub + `.
- ` + coversRule + `
- ` + scTagRule + `
- ` + effortRule + `
- The project's phase-doc rules from your initial instructions — the quality level and, when they are there, TEST-FIRST PHASES — apply to every phase doc.
- ` + forecastRule + `
- ` + blastRadiusStep + `
- ` + dependsOnDecisionsRule + `
- Open every phase doc with an ` + "`## In plain words`" + ` section after the header rows (before ` + "`## Goal`" + `), ` + plainWordsTail + `
- ` + outOfScopeRule + `
- ` + criterionRule + `
- manifest.json mirrors the README's sequencing table, per ` + "`resources/plan-format.md`" + `.
- ` + phasesReadmeRule + ` Leave spec.md, research.md, checklists/ and the plan stage's artifacts as they are.
`

// stageBodies maps a stage to its content contract.
var stageBodies = map[Stage]string{
	StageSpec:   specStageBody,
	StagePlan:   planStageBody,
	StagePhases: phasesStageBody,
}

// stageDecisionsIntro says what the recorded decision lines are for in stage:
// the spec stage turns each into a research.md block (and the README copies
// them at the plan stage); the plan stage copies them into the README.
func stageDecisionsIntro(stage Stage) string {
	switch stage {
	case StageSpec:
		return "The interview's decisions, as recorded — each one gets its `## Decision D-n — <title>` block in research.md now, and at the plan stage README.md carries these lines VERBATIM as its `## Decisions` section:"
	case StagePhases:
		return "The interview's decisions, as recorded — the README's `## Decisions` section; cite them in `**Depends on decisions:**`:"
	}
	return "The interview's decisions, as recorded — write these lines VERBATIM as the README's `## Decisions` section:"
}

// stageDoneLine is the completion line a stage must end its reply with: the
// last stage reuses the one-shot "PLAN SAVED:" sentinel, the others name their
// stage after "STAGE SAVED:".
func stageDoneLine(stage Stage, dir string) string {
	if dir == "" {
		dir = "<absolute plan dir>"
	}
	if stage == StagePhases {
		return planSavedMarker + " " + dir
	}
	return stageSavedMarker + " " + string(stage) + " " + dir
}

// stageEarlier lists the stages whose files exist before each stage starts.
var stageEarlier = map[Stage][]Stage{
	StagePlan:   {StageSpec},
	StagePhases: {StageSpec, StagePlan},
}

// stageRereadLine tells the planner starting a later stage that the operator
// may have fixed an earlier stage's files by hand at its review stop, so the
// files on disk — not what it remembers writing — are the source of truth.
// "" for the first stage.
func stageRereadLine(stage Stage) string {
	var files []string
	for _, st := range stageEarlier[stage] {
		files = append(files, stageFiles[st]...)
	}
	if len(files) == 0 {
		return ""
	}
	return "The operator may have fixed files of the earlier stages by hand at their review stop: re-read " +
		strings.Join(files, ", ") + " from disk before you write, and build on them as they are now."
}

// BuildStageMessage renders the resume message that starts one stage of a
// staged wizard (gates.go): the stage, the plan dir ("" before the spec stage
// has minted it), the files the stage writes, the stage's content contract and
// the line that closes it. The planner must stop after this stage — the
// operator reviews it before the next one starts. decisionLines are
// BuildProceedMessage's, passed when the stage starts from PROCEED.
func BuildStageMessage(stage Stage, planDir string, decisionLines ...string) string {
	return BuildStageMessageIn(stage, planDir, "", decisionLines...)
}

// BuildStageMessageIn is BuildStageMessage for a wizard writing into a
// project's specs/: target is the reserved dir shape (<SpecsDir>/<NNN>-<slug>),
// named while planDir is still "" so the spec stage creates exactly that dir.
// A flat specs/NNN-slug plan dir — target set, or planDir of that shape — has
// its README at the top, so the README rules name README.md, not plan/README.md.
func BuildStageMessageIn(stage Stage, planDir, target string, decisionLines ...string) string {
	msg := buildStageMessage(stage, planDir, target, decisionLines...)
	if target != "" || flatPlanDir(planDir) {
		msg = strings.ReplaceAll(msg, "plan/README.md", "README.md")
	}
	return msg
}

// flatPlanDir reports whether dir has the specs/NNN-slug shape.
func flatPlanDir(dir string) bool {
	if dir == "" {
		return false
	}
	clean := filepath.Clean(dir)
	_, _, ok := planhome.ParseDirName(filepath.Base(clean))
	return ok && filepath.Base(filepath.Dir(clean)) == "specs"
}

func buildStageMessage(stage Stage, planDir, target string, decisionLines ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "PROCEED — write stage %q of the plan now, and ONLY this stage.\n", string(stage))
	switch {
	case planDir == "" && target != "":
		fmt.Fprintf(&b, "Plan dir: %s/ — create it per PHASE B of your instructions; its number is already issued, keep it.\n", target)
	case planDir == "":
		b.WriteString("Plan dir: create it per PHASE B of your instructions.\n")
	default:
		fmt.Fprintf(&b, "Plan dir: %s\n", planDir)
	}
	fmt.Fprintf(&b, "Files of this stage: %s\n", strings.Join(stageFiles[stage], ", "))
	if line := stageRereadLine(stage); line != "" {
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	b.WriteString(stageBodies[stage])
	if len(decisionLines) > 0 {
		b.WriteString("\n" + stageDecisionsIntro(stage) + "\n\n")
		b.WriteString(strings.Join(decisionLines, "\n"))
		b.WriteString("\n")
	}
	b.WriteString("\nThen STOP: the operator reviews this stage before the next one starts.\n")
	fmt.Fprintf(&b, "End your reply with exactly this line:\n%s", stageDoneLine(stage, planDir))
	return b.String()
}

// BuildStageReturnMessage renders the resume message that sends a stage back:
// the operator's remark verbatim in a fenced block, the files of THE SAME stage
// as the only ones to rewrite, and the rule for a remark that reaches into an
// earlier stage — change nothing, explain, and close the stage again.
func BuildStageReturnMessage(stage Stage, planDir, remark string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "RETURNED — the operator sent stage %q back with this remark:\n\n```\n%s\n```\n\n", string(stage), remark)
	if planDir != "" {
		fmt.Fprintf(&b, "Plan dir: %s\n", planDir)
	}
	fmt.Fprintf(&b, "Rewrite stage %q around the remark. Files of this stage — rewrite only these files:\n", string(stage))
	for _, f := range stageFiles[stage] {
		fmt.Fprintf(&b, "- %s\n", f)
	}
	if stage == StagePhases {
		b.WriteString(phasesReadmeRule + "\n")
	}
	b.WriteString("Keep the stage's content rules from its instruction.\n")
	b.WriteString("If the remark can only be met by changing a file of an earlier stage, change nothing: say so in your reply, explain what the remark needs, and end it with the same line.\n")
	b.WriteString("Then STOP again for review.\n")
	fmt.Fprintf(&b, "End your reply with exactly this line:\n%s", stageDoneLine(stage, planDir))
	return b.String()
}
