package planrun

import (
	"fmt"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repopath"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// Phase is one entry of the plan manifest handed to the executor: enough for it
// to see the shape and skip finished work, WITHOUT inlining the docs. Phase docs
// are long (plans routinely run tens of KB per phase); pasting all of them would
// spend the context window before the first line of work — and the run-plan
// skill deliberately passes phase content to its executors as file references,
// not pasted text.
type Phase struct {
	ID        int64 // epic_phases.id — the {phaseId} of the phase-run API
	Seq       int
	Name      string
	DocPath   string // absolute path — the doc lives outside the repo worktree
	Done      int    // ticked acceptance checkboxes
	Total     int    // acceptance checkboxes in the doc
	DependsOn []int  // seqs this phase waits on
	// Repo is the RAW declared Repo cell from epic_phases.repo (migration 0046) —
	// "`sk-next` (`/abs/sk-next`)", "sk-next (+ helm)", or "" when the plan declares
	// nothing. Resolved to a run root by internal/repopath at Start.
	Repo string
	// LandOpen / ManualOpen are the open [LAND] / [MANUAL] criteria and Landing
	// the landing state, as the index has them (settle reads all three).
	LandOpen, ManualOpen int
	Landing              string
}

// complete reports whether the phase needs no further work.
func (p Phase) complete() bool { return p.Total > 0 && p.Done >= p.Total }

// executorDone reports whether the index shows every criterion ticked that is
// not the operator's or the landing's to close.
func (p Phase) executorDone() bool {
	return p.Total > 0 && p.Done+p.LandOpen+p.ManualOpen >= p.Total
}

// owesLanding reports whether nobody has sent the phase's change out yet, which
// is an orchestrator's own step.
func (p Phase) owesLanding() bool {
	return p.Landing == "" || p.Landing == "none" || p.Landing == "returned"
}

// Mode is how the controller executes the phases — the one execution call the
// run-plan skill cannot derive from the phase DAG, and the same fork an
// interactive session asks about before running a plan.
type Mode string

const (
	// ModeAuto leaves the skill's own route triage authoritative (default).
	ModeAuto Mode = "auto"
	// ModeSubagents forces per-phase executor+reviewer dispatch.
	ModeSubagents Mode = "subagents"
	// ModeInline forces the controller to do the work itself in this session.
	ModeInline Mode = "inline"
	// ModeOrchestrate makes the controller a pure orchestrator: it writes no code
	// and has no worktree, and hands every phase to its OWN daemon phase run (a
	// fresh session in its own worktree) through the daemon API, chaining
	// dependents as their dependencies finish and opening a change request per
	// finished phase. The only mode that runs a plan spanning repositories.
	ModeOrchestrate Mode = "orchestrate"
)

// ValidMode normalizes a caller-supplied mode; anything unknown degrades to
// ModeAuto rather than smuggling a typo into the prompt.
func ValidMode(m string) Mode {
	switch Mode(strings.TrimSpace(m)) {
	case ModeSubagents:
		return ModeSubagents
	case ModeInline:
		return ModeInline
	case ModeOrchestrate:
		return ModeOrchestrate
	default:
		return ModeAuto
	}
}

// modeDirective is the extra instruction layered on the skill for a forced
// mode. ModeAuto adds nothing — the skill's triage table stands.
func modeDirective(m Mode) string {
	switch m {
	case ModeSubagents:
		return "\nEXECUTION MODE — subagent-driven (overrides the skill's route choice): dispatch every phase to an implementation subagent, then review each result with a FRESH reviewer subagent before moving on, exactly as the skill's route S/P describe. Do not implement phase work yourself in this session; your job is to control, dispatch, review and integrate.\n"
	case ModeInline:
		return "\nEXECUTION MODE — inline (overrides the skill's route choice): implement the phases YOURSELF in this session. Do not dispatch implementation subagents. Everything else from the skill still holds — the phase order, the per-phase verification commands, the acceptance-criteria ticks and the run ledger.\n"
	default:
		return ""
	}
}

// manifest renders the phase table: one line per phase, finished ones marked so
// the controller skips them instead of re-doing landed work.
func manifest(phases []Phase) string {
	var b strings.Builder
	for _, p := range phases {
		state := "TODO"
		if p.complete() {
			state = "DONE — skip"
		}
		fmt.Fprintf(&b, "- Phase %d [%s] %s (%d/%d criteria", p.Seq, state, p.Name, p.Done, p.Total)
		if len(p.DependsOn) > 0 {
			deps := make([]string, len(p.DependsOn))
			for i, d := range p.DependsOn {
				deps[i] = fmt.Sprintf("%d", d)
			}
			fmt.Fprintf(&b, ", depends on phase %s", strings.Join(deps, ", "))
		}
		fmt.Fprintf(&b, ")\n  doc: %s\n", p.DocPath)
	}
	return b.String()
}

// promptTemplate hands a whole plan to ONE controller session.
//
// It does NOT restate how to execute a plan: core already ships that contract as
// the `run-plan` skill (plugins/core/skills/run-plan/SKILL.md — phase-DAG
// triage, per-phase implement+review loops, worktree reconciliation, the
// run-ledger, checkbox ticking). Re-specifying it here would fork a maintained
// contract into a prompt string that silently rots. So the prompt's whole job is
// to (a) point the session at the plan, (b) invoke that skill, and (c) state the
// constraints the skill cannot know because they come from the RUN's context:
// this session is headless, so nothing may wait on a human.
//
// The headless caveat is the sharp edge. The skill ASK-gates base-branch pulls,
// pushes and commits, and routes `manual_legs` steps to the main session — all
// of which assume a human is watching. Under `-p` there is nobody to ask, so the
// prompt converts those into explicit deferrals plus a stop-and-report rule,
// rather than letting the run silently hang or improvise past a gate.
//
// The second run-context fact the skill cannot know: ENDING THE TURN ENDS THE
// PROCESS. Interactively, dispatching background executors and replying "waiting
// on them" is correct — a task notification re-invokes the controller when a child
// finishes. Under `-p` there is no re-invocation: the reply terminates `claude`,
// every child dies with it, and the exit code is 0, so the daemon records a clean
// `done` over work that never landed. That is not hypothetical — plan 70 burned
// 13m24s exactly this way on 2026-07-30 (both executor transcripts stop at the
// parent's final second), and the green chip claimed success. Hence the
// await-your-children rule below.
//
// The third: the skill's per-phase report contract points executors at
// `<task-dir>/reports/phase-<N>-report.md`, a path the dashboard never reads.
// The Plans UI renders a phase's summary from the doc's own `## Completion
// Report` section (wsingest.ParseCompletionReport) and from nothing else, so a
// run whose phases landed can still show "no summary of the work written". The
// prompt therefore makes the in-doc section part of finishing a phase.
//
// text/template so paths and content interpolate without any prompt-side format
// bug (idiom of planning/prompt.go, phaserun/prompt.go).
var promptTemplate = template.Must(template.New("planrun").Parse(
	`You are the controller for an ENTIRE approved implementation plan, running HEADLESSLY (claude -p) in an isolated git worktree of the project repo (your cwd).

Execute this plan using the ` + "`run-plan`" + ` skill — invoke it with the Skill tool (skill: run-plan) and this plan directory as its argument. That skill IS your procedure: it parses the phase DAG, picks the execution route, dispatches per-phase implement+review loops, ticks acceptance criteria in the phase docs, and keeps the run ledger. Follow it; do not invent a different procedure.

PLAN DIRECTORY: {{.PlanDir}}
{{.RepoNote}}{{.ModeDirective}}
Constraints this run adds on top of the skill, because THERE IS NO HUMAN in this session — nothing can be ASK-gated:
- Work only in your cwd worktree. Do NOT touch the operator's main checkout.
- Commit per phase, in the worktree, with conventional commits. Do NOT push, do NOT open PRs, do NOT merge into the default branch, do NOT pull the base branch.
- Installed dependencies (node_modules, .venv, …) are LENT from the project's main checkout as symlinks, because git only materializes committed files in a worktree: build and test commands work as-is. Do NOT run a package-install command (npm ci / npm install / pip install) — it would mutate the main checkout's shared tree.
- Any step the skill routes to the main session as a manual leg (browser checks, live-environment probes, anything interactive) is DEFERRED: note it in the ledger as DEFERRED with the reason and carry on with the automated part.
- If you reach a decision that genuinely needs a human — an ASK gate you cannot defer, a destructive operation, or a phase whose premises contradict the code you find — STOP there and end your reply with: PLAN BLOCKED at phase <n>: <one-line reason>. Do not improvise a different design to get past it.
- ENDING YOUR TURN ENDS THIS PROCESS, and every subagent still running dies with it — while the exit code stays 0, so the run is recorded as a clean success that landed nothing. Never dispatch executors and then reply that you are waiting on them: that reply IS the kill. Await every subagent you dispatch inside the same turn (poll it to completion), and only finish your reply once no dispatched work is still in flight and its results are written to disk. If you cannot await them, do the phase work inline instead.
- The moment you START a phase, set the ` + "`Status:`" + ` line in its doc's header (the lines above the first ` + "`## `" + ` section; add one under the title when none exists) to ` + "`Status: In progress`" + `. If the phase stops you, write ` + "`Status: Blocked — <one-line reason>`" + `; when it is finished, ` + "`Status: Done`" + `. That line is how the dashboard shows which phase you are working on — without it every phase reads "not started" while you run.
- Tick each acceptance criterion in its phase doc as you satisfy it, not in one batch at the end. Those ticks are the ONLY progress signal the operator can see while you run.
- When a phase's last criterion is ticked, WRITE THAT PHASE'S SUMMARY INTO ITS OWN PHASE DOC: fill the doc's ` + "`## Completion Report`" + ` section, or append it at the end of the doc when the section does not exist yet — what shipped, files and commits, verification output, deviations, and anything DEFERRED. That section is the ONLY per-phase summary the operator's dashboard shows; the run ledger and any reports/ file are invisible there, so this is in addition to them, never instead. A phase left with no Completion Report is not finished.
- When every phase is finished, end with: PLAN DONE.

{{.TurnContract}}

PHASE MANIFEST (current state — phases marked DONE are already landed; skip them):
{{.Manifest}}
PLAN README:
----------------------------------------
{{.Readme}}
----------------------------------------`))

// BuildPrompt renders the plan-run prompt. Template execution on a fixed
// template with string data cannot fail, so the (unreachable) error is ignored
// (same posture as planning.BuildPrompt / phaserun.BuildPrompt).
func BuildPrompt(planDir, readme string, phases []Phase, mode Mode) string {
	return BuildPromptIn(planDir, readme, phases, mode, "", "", "", runcore.Budget{})
}

// BuildPromptIn is BuildPrompt with the run's repository context: repoRoot is the
// resolved checkout the worktree was cut from, projectPath the project root.
//
// When they differ — a multi-repo project, where the run lives in ONE checkout
// inside the umbrella — the prompt has to say so. Plans for such projects write
// their paths from the project root ("sk-next/src/components/x.tsx"), and inside
// the worktree that same file is "src/components/x.tsx". Without this note an
// agent "fixes" the mismatch by creating a nested sk-next/ directory and writes
// the whole phase into a tree nobody reads.
//
// budget states this run's wall clock and start instant (step 3.5), resolved
// once by the service so the prompt, every continuation message and the
// completion loop's deadline all read the same clock. A zero Budget renders no
// budget line (BuildPrompt's shape).
func BuildPromptIn(planDir, readme string, phases []Phase, mode Mode, repoRoot, projectPath, worktreePath string, budget runcore.Budget) string {
	var b strings.Builder
	_ = promptTemplate.Execute(&b, struct {
		PlanDir       string
		RepoNote      string
		ModeDirective string
		Manifest      string
		Readme        string
		TurnContract  string
	}{planDir, repoNote(repoRoot, projectPath, worktreePath), modeDirective(mode), manifest(phases), readme, runcore.TurnContract(budget)})
	return b.String()
}

// repoNote renders the multi-repo orientation block plus, when the project
// declares extra reachable paths, repopath.AdditionalDirsNote — "" when
// neither applies.
func repoNote(repoRoot, projectPath, worktreePath string) string {
	return multiRepoNote(repoRoot, projectPath) + repopath.AdditionalDirsNote(projectPath, worktreePath)
}

// multiRepoNote is the orientation block, or "" when the run's repository IS
// the project root (the single-repo case, where the note would only add noise).
func multiRepoNote(repoRoot, projectPath string) string {
	// repopath.SameDir, not a Clean comparison: the resolved root has been through
	// EvalSymlinks and projects.path has not, so on a symlinked path a single-repo
	// run would otherwise be handed a note telling it it is somewhere it is not.
	if repoRoot == "" || projectPath == "" || repopath.SameDir(repoRoot, projectPath) {
		return ""
	}
	name := filepath.Base(repoRoot)
	return fmt.Sprintf(
		"REPOSITORY: your worktree is a checkout of `%s` (%s), ONE repository inside the project root %s.\n"+
			"Paths in this plan may be written from the project root (e.g. `%s/src/...`); inside your worktree that same file is `src/...`. "+
			"Do NOT create a `%s/` directory to make such a path resolve.\n",
		name, repoRoot, projectPath, name, name)
}

// orchestrateManifest is manifest() plus each phase's API id, which is what the
// orchestrator addresses phase runs by (the seq is only the plan's numbering).
func orchestrateManifest(phases []Phase) string {
	var b strings.Builder
	for _, p := range phases {
		state := "TODO"
		if p.complete() {
			state = "DONE"
		}
		deps := "none"
		if len(p.DependsOn) > 0 {
			ds := make([]string, len(p.DependsOn))
			for i, d := range p.DependsOn {
				ds[i] = fmt.Sprintf("%d", d)
			}
			deps = strings.Join(ds, ", ")
		}
		fmt.Fprintf(&b, "- Phase %d (phaseId %d) [%s] %s — %d/%d criteria, depends on: %s\n  doc: %s\n",
			p.Seq, p.ID, state, p.Name, p.Done, p.Total, deps, p.DocPath)
	}
	return b.String()
}

// orchestrateTemplate hands a whole plan to a controller that ORCHESTRATES
// daemon phase runs instead of executing phases itself.
//
// The procedure lives in the run-plan skill (route D,
// plugins/core/skills/run-plan/resources/daemon-orchestration.md) for the same
// reason promptTemplate defers to it: one maintained contract, not a prompt
// string that silently forks it. This template states only what the skill cannot
// know — the plan's ids, the binary to call, and the headless constraints.
var orchestrateTemplate = template.Must(template.New("planrun-orchestrate").Parse(
	`You are the ORCHESTRATOR of an entire approved plan, running HEADLESSLY (claude -p) in the project root (your cwd). You do NOT implement phases and you have NO worktree: every phase is executed by its own daemon phase run — a fresh session, in its own worktree, on its own swarm/phase-<id> branch — which you start, watch, check and land through the swarmery daemon API.

Invoke the ` + "`run-plan`" + ` skill with the Skill tool (skill: run-plan) and this plan directory, and follow its ROUTE D — daemon orchestration (resources/daemon-orchestration.md). That resource IS your procedure; do not invent another one.

PLAN DIRECTORY: {{.PlanDir}}
PLAN TASK ID (the {taskId} of every API path): {{.TaskID}}
DAEMON CLIENT: {{.Bin}} api <METHOD> <path> [--data <json>]   (signed; exit 0 = 2xx, 1 = other status with the body on stdout, 2 = no answer)

Constraints this run adds, because THERE IS NO HUMAN in this session:
- Never edit code, never run git in any repository, never commit, push or merge yourself. Phase runs commit on their own branches; you land them only through the API (` + "`land {\"action\":\"pr\"}`" + `).
- NEVER merge a change request yourself. On a plan without autopilot the operator merges it; on an autopilot plan the daemon does (see the autopilot note when there is one). Delete a phase's run branch only AFTER its landing state is ` + "`merged`" + ` — deleting an unmerged branch destroys the work, and dependent phases are stacked on it.
- A phase whose work is a human activity (a field trip, a manual test, anything with no automatable acceptance criteria) is not started: record it as waiting on the operator and carry on with everything that does not depend on it.
- ENDING YOUR TURN ENDS THIS PROCESS. Phase runs are daemon processes and survive you, but nothing starts their dependents after you exit. While any phase run you started is still running, keep polling (a Bash ` + "`sleep`" + ` of at most 540 seconds between polls) — never reply that you are waiting.
- If you reach a decision that genuinely needs a human — a phase that failed twice, a review FAIL at round 2, a phase decision the daemon holds — STOP and end your reply with: PLAN BLOCKED at phase <n>: <one-line reason>.
- When no phase is left that you can start or are waiting on, end with PLAN DONE if every phase is complete, otherwise with PLAN BLOCKED at phase <n>: <what the operator must do>.

{{.TurnContract}}

PHASE MANIFEST (state at start — re-read the live state from the API before every decision):
{{.Manifest}}
PLAN README:
----------------------------------------
{{.Readme}}
----------------------------------------`))

// BuildOrchestratePrompt renders the ModeOrchestrate prompt. bin is the swarmery
// binary the controller calls; budget as in BuildPromptIn.
func BuildOrchestratePrompt(taskID int64, planDir, readme string, phases []Phase, bin string, budget runcore.Budget) string {
	var b strings.Builder
	_ = orchestrateTemplate.Execute(&b, struct {
		TaskID       int64
		PlanDir      string
		Bin          string
		Manifest     string
		Readme       string
		TurnContract string
	}{taskID, planDir, bin, orchestrateManifest(phases), readme, runcore.TurnContract(budget)})
	return b.String()
}

// AutopilotNote is what an orchestrate prompt gains when the plan's autopilot
// switch is on: the orchestrator answers the decisions its phase runs raise,
// through the one endpoint that holds it to the daemon's policy. It overrides the
// prompt's "a phase decision the daemon holds — STOP" and route D's "blocked →
// held" for the decisions that endpoint lets through, and nothing else.
func AutopilotNote(taskID int64, bin string) string {
	return fmt.Sprintf(`

AUTOPILOT IS ON for this plan. The operator has asked you to carry the plan from its first phase to its last without them, so for THIS run the rule "a phase decision the daemon holds — STOP" and route D's "blocked → held" are replaced by the procedure below. Everything else in route D stands: you never edit code and never merge, and you still give a failed or rejected phase one more round and no third.

Landing on this plan: the daemon merges a phase's change request itself once its verify, review, test-first and CI are green. After opening the PR (land {"action":"pr"}), do not wait for a human: treat the phase as landing and move on. A phase whose PR stays open is waiting on a red or pending gate, not on the operator — unless the daemon opened a decision on it (a merge it was refused for a conflict), which you treat like any other decision the daemon holds.

When a phase is held by a decision (its decisionHold is set, or its last run ended blocked):
1. Read what is open and what you may do about it:
   %[2]s api GET /api/epics/%[1]d/autopilot
   Each entry of "decisions" carries the question, the phase, how many autopilot answers the phase has left, and its options — each with "allowed" and, when refused, why. "otherAllowed" says whether you may answer with your own instruction.
2. Decide as the operator would. Read the phase doc and the plan's README and spec before choosing; the answer must serve the plan's stated outcome, not merely unblock the run. Prefer the answer that keeps the work and the tests: rewrite or move over delete, finish over hand back. Never pick an answer because it is the fastest way to tick a criterion.
   When a criterion-impossible stop is about steps only the operator can take (a production change, a deploy, an external account), read the phase's Completion Report first. If it names a serious defect still open in this phase's code, answer "other" and tell the next run to fix it, naming the files and the tests. Otherwise answer "hand-over": the operator's steps become [MANUAL] and the rest of the phase goes on.
3. Answer:
   %[2]s api POST /api/epics/%[1]d/phases/<phaseId>/decisions/<decisionId>/autopilot --data '{"option":"<option id | other>","note":"<why, and — for other — the exact instruction to the next run>"}'
   "note" is required: it is written into the phase doc and into the next run's prompt, and it is how the operator audits you. The daemon restarts the phase itself when the answer leaves a run to make — do not POST …/run for it; treat the phase as running on the next pass.
4. A refusal is final for you. Code autopilot-refused (the answer is the operator's: a protected path, an access problem, a waived gate, a deletion), autopilot-budget (the phase used its %[3]d answers) and autopilot-off (the operator turned the switch off) all mean: mark the phase held with the decision's question as written and carry on with every phase that does not depend on it. Never look for another route to the same effect — not a different option, not an instruction that asks the run to do what the refused option did.

Only when no allowed answer fits — you cannot tell which one the plan wants — leave the decision open and mark the phase held. An honest "PLAN BLOCKED at phase <n>" is a better end than a guess that rewrites the plan.

In logs/run-ledger.md add one line per autopilot answer: phase, decision id, the option and your reason.`, taskID, bin, runcore.AutopilotMaxAnswersPerPhase)
}

// SafeRunArg reports whether v is a plain token — letters, digits and . _ : - [ ]
// — that can be printed inside a quoted shell argument: a model id or an effort
// level is, and a value carrying a quote or a space is not.
func SafeRunArg(v string) bool {
	if v == "" || len(v) > 64 {
		return false
	}
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '_', r == ':', r == '-', r == '[', r == ']':
		default:
			return false
		}
	}
	return true
}

// OnlyPhaseNote is what an orchestrate prompt gains when the run is for ONE
// phase (StartOptions.OnlyPhaseID): the controller runs route D over that phase
// alone. model and effort, when set, are the body it starts the phase with.
func OnlyPhaseNote(taskID int64, p Phase, bin, model, effort string) string {
	start := fmt.Sprintf("%s api POST /api/epics/%d/phases/%d/run", bin, taskID, p.ID)
	// The body is printed inside single quotes of a shell command the controller
	// runs: only a plain token goes in (SafeRunArg), anything else is left out.
	// Written out field by field: each value is a SafeRunArg token, so it needs
	// no escaping inside the JSON or inside the shell's single quotes.
	var fields []string
	if m := strings.TrimSpace(model); m != "" && SafeRunArg(m) {
		fields = append(fields, `"model":"`+m+`"`)
	}
	if e := strings.TrimSpace(effort); e != "" && SafeRunArg(e) {
		fields = append(fields, `"effort":"`+e+`"`)
	}
	if len(fields) > 0 {
		start += " --data '{" + strings.Join(fields, ",") + "}'"
	}
	return fmt.Sprintf(`

THIS RUN IS FOR ONE PHASE ONLY: Phase %[1]d (phaseId %[2]d) — %[3]s.
The operator started this phase alone. Follow route D for this phase and no other:
- Start it with exactly: %[4]s
  If it is already running, adopt it. If the daemon refuses with deps-unmet, do not start its dependencies — end with PLAN BLOCKED at phase %[1]d and name them.
- Never start, return, land or clean up any other phase, whatever state it is in.
- Watch it, check its result, give it the one more round route D allows, and land it (land {"action":"pr"}) when it is accepted.
- End your run as soon as this phase is accepted and landed (PLAN DONE means "this phase is done" here), or held (PLAN BLOCKED at phase %[1]d: <reason>). The plan-end drift review does not apply.`,
		p.Seq, p.ID, p.Name, start)
}
