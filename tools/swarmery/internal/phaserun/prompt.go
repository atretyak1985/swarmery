package phaserun

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repopath"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// promptTemplate is the phase-run execution contract (interactive planning v2
// phase 5, spec Part 2 §2.2). The phase DOC is the contract — the executor
// works in an isolated worktree, ticks the doc's acceptance checkboxes in
// place (progress then flows through the existing wsingest checkbox pipeline),
// commits locally, and never pushes.
//
// The doc is also where the phase's SUMMARY has to land. wsingest parses the
// doc's `## Completion Report` section (ParseCompletionReport) and the Plans UI
// renders exactly that as the phase summary; nothing else is read. Executors
// that write their account into a reports/ file or only into their final reply
// leave the operator staring at "no summary of the work written" over a phase
// that in fact shipped — so the prompt demands the section explicitly, on the
// blocked path too.
//
// THE FORECAST BULLET is the predictive half of the learning loop (phase 11):
// the executor writes a `kind: posterior` block after reading the code and
// before its first edit, so the prediction is made while it is still a
// prediction. The sentence "It is a prediction, not a limit: do whatever the
// phase actually needs." is load-bearing and appears EXACTLY ONCE here — the
// measured risk of asking an agent for a forecast is that the agent then treats
// its own forecast as a scope fence and under-delivers to stay inside it. No
// code path in this daemon gates on a forecast, and no second sentence in this
// prompt may suggest one does. TestPromptForecastContract pins the count.
//
// text/template so the doc path/content interpolate without any prompt-side
// format bug (idiom of planning/prompt.go).
//
// THE STOP-SHAPE BULLETS (PromptFinishThenStop … PromptRedBase) keep a stop
// from happening too early or in the wrong shape: a run that stopped on its
// first hard criterion left the easy ones undone, a question asked in prose
// reached no dashboard button, a paid call was made without anyone's say, and a
// gate red before the run started was reported as the run's regression. Each is
// one sentence; a test pins every one of them (TestPromptStopShapeSentences).
var promptTemplate = template.Must(template.New("phaserun").Parse(
	`You are executing ONE phase of an approved implementation plan, headlessly, in an isolated git worktree of the project repo (your cwd). This worktree is your ONE root: every path you read or write must be inside it. An absolute path pointing outside this root will be refused by the sandbox, so reaching for one costs you the turn — everything you need has been placed inside.

{{.ReturnedNote}}The phase document below is your complete contract. Follow it exactly:
- Complete the numbered tasks / acceptance criteria of THIS phase only — do not start other phases.
- As you complete each acceptance criterion, EDIT the phase document itself and tick its checkbox (- [ ] → - [x]). The document has been lent into this worktree at: {{.DocPath}} (relative to the worktree root) — edit it there. Your edits are copied back to the operator's workspace when the run ends.
- Criteria whose label starts with [LAND] (push / PR / merge — landing happens after your run) or [MANUAL] (only a human can do it: production, a console, a hand check) are NOT yours: do not tick them and do not attempt them. The phase is finished for you when every other criterion is ticked.
- FORECAST: after you have read the code this phase touches and before your first edit, add a ` + "`kind: posterior`" + ` yaml block to the document's ` + "`## Forecast`" + ` section, mirroring the shape of the ` + "`kind: prior`" + ` block already there (areas, size_band, duration_band, outcome, risks, confidence). It is a prediction, not a limit: do whatever the phase actually needs. If the work turns out different, add a short "Where reality diverged" paragraph to the Completion Report saying how and why.
- Run the verification commands the document specifies before declaring done.
- Installed dependencies (node_modules, .venv, …) are LENT from the project's main checkout as symlinks, because git only materializes committed files in a worktree: build and test commands work as-is. Do NOT run a package-install command (npm ci / npm install / pip install) — it would mutate the main checkout's shared tree.
- Commit your work in the worktree with conventional commits. Do NOT push, do NOT open PRs, do NOT merge.
- WRITE THE PHASE SUMMARY INTO THE PHASE DOCUMENT before you finish: fill the doc's ` + "`## Completion Report`" + ` section, or append it at the end of the doc when the section does not exist yet. Cover what shipped, the files and commits, the verification output, and every deviation or deferral. That section is the ONLY summary the operator's dashboard shows for this phase — a report left in your reply, in a scratchpad, or in a reports/ file is invisible there — editing the lent document IS how it reaches them. Write it on the blocked path too, describing how far you got and what stopped you.{{.DecisionsField}}
- Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as ` + "`not implemented: D-n — <why>`" + `.
- ENDING YOUR TURN ENDS THIS PROCESS, and any subagent still running dies with it — while the exit code stays 0, so the run is recorded as a clean success that landed nothing. Never dispatch helpers and then reply that you are waiting on them: that reply IS the kill. Await anything you dispatch inside the same turn, or do the work yourself.
- ` + PromptFinishThenStop + `
- ` + PromptNoProseQuestions + `
- ` + PromptPaidCalls + `
- ` + PromptRedBase + `
- If the document's premises don't match the code you find, STOP and end your reply with: PHASE BLOCKED: <one-line reason>. Otherwise end with: PHASE DONE.

{{.StopNote}}{{.TurnContract}}

{{.RepoNote}}PHASE DOCUMENT ({{.DocRelPath}}):
----------------------------------------
{{.DocContent}}
----------------------------------------`))

// The stop-shape bullets of the contract (see promptTemplate).
const (
	// PromptFinishThenStop: do everything closable before stopping on the rest.
	PromptFinishThenStop = "FINISH, THEN STOP. Do every criterion you can first, commit, and write the Completion Report. " +
		"Only then stop, and only for the criteria you could not do."
	// PromptNoProseQuestions: every ask of the operator is a stop block.
	PromptNoProseQuestions = "Never end your turn with a question in prose. Anything you need from the operator — " +
		"a choice, files, credentials, a paid call, a manual check — is a `kind: stop` block " +
		"(trigger criterion-impossible, or access-error with `needs:`)."
	// PromptPaidCalls: billable calls need a Decisions line.
	PromptPaidCalls = "A paid or billable call (model APIs, cloud resources) is never yours unless a Decisions line " +
		"in this document allows it; stop with the estimate in `reason`."
	// PromptRedBase: a gate already red at the start point is evidence, not a regression.
	PromptRedBase = "A gate that fails the same way on the untouched start point is not your regression: " +
		"put the command, the start-point SHA and the identical failure in `reason`."
	// PromptStopCriteria: the stopNote sentence for criterion-impossible stops.
	PromptStopCriteria = "For criterion-impossible, list the exact labels of the criteria you cannot close under `criteria:`. " +
		"The operator can hand them over or split them off — do not offer those two yourself. " +
		"Write every `paths:` and `criteria:` item as a double-quoted string, so a colon in it cannot break the block."
)

// BuildPrompt renders the phase-run prompt for one phase doc. Template
// execution on a fixed template with string data cannot fail, so the
// (unreachable) error is ignored (same posture as planning.BuildPrompt).
func BuildPrompt(docPath, docRelPath, docContent string) string {
	return BuildPromptIn(docPath, docRelPath, docContent, "", "", "", runcore.Budget{})
}

// BuildPromptIn is BuildPrompt with the run's repository context: repoRoot is the
// resolved checkout the worktree was cut from, projectPath the project root.
//
// When they differ — a multi-repo project, where the run lives in ONE checkout
// inside the umbrella — the prompt says so. Phase docs for such projects write
// their paths from the project root ("sk-next/src/components/x.tsx"), and inside
// the worktree that same file is "src/components/x.tsx"; without the note an
// agent "fixes" the mismatch by creating a nested directory and writes the whole
// phase into a tree nobody reads.
// docPath is WORKTREE-RELATIVE (worktree.LendPlanDoc lends the doc in). Relative,
// not absolute: the contract's first line says this worktree is the agent's one
// root, and an instruction to edit a file outside it contradicts that and is
// refused by the sandbox — which is what one retro window measured as 56
// isolation errors and 4 plan-read refusals.
//
// budget states this run's wall clock and start instant (step 3.5). It is a
// VALUE, not a knob read here, because the same budget has to reach three places
// — this prompt, every continuation message, and settle's loop deadline — and
// three independent reads of SWARMERY_PHASERUN_TIMEOUT plus three calls to
// time.Now() would leave the executor reading one clock while the harness enforces
// another. A zero Budget renders no budget line at all (the BuildPrompt shape and
// the prompt tests that predate the clock).
func BuildPromptIn(docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath string, budget runcore.Budget) string {
	return BuildPromptStacked(docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath, "", budget)
}

// BuildPromptStacked is BuildPromptIn for a run whose worktree was cut from an
// unmerged DEPENDENCY branch instead of the repo's base branch (base.go).
// stackedOn is that branch's name; "" renders nothing, so an unstacked run's
// prompt is byte-identical to BuildPromptIn's.
//
// The executor has to be told, because nothing in the worktree says so: `git log`
// shows the dependency's commits directly under HEAD, indistinguishable from
// history, and an agent asked to summarise or review "its" work would claim them.
func BuildPromptStacked(docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath, stackedOn string, budget runcore.Budget) string {
	return BuildPromptRun(docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath, stackedOn, false, budget)
}

// ReturnedNote is the sentence a RETURNED run's prompt carries (StartOptions.Returned):
// the operator reviewed the previous run and sent the phase back, and their note
// is the doc's most recent `## Operator feedback` section
// (wsingest.AppendOperatorFeedback). Rendered exactly once, right after the
// prompt's first paragraph, so it is read before the contract it amends.
const ReturnedNote = `THIS PHASE WAS RETURNED BY THE OPERATOR. Read the most recent "## Operator feedback" section of the document first and address it before anything else.`

// CatchUpNote is what a run's prompt gains when its base lacks the remote's
// default branch while a dependency's work is only there (baseResolution.CatchUp,
// ref is the short name, `origin/main`). "" for "" — every other run's prompt
// is unchanged.
//
// The merge is the executor's, before its first commit and by itself in one
// commit: that is the shape the verification base recognises (cleanBaseMerge),
// so what the merge brings is not counted as this phase's change.
func CatchUpNote(ref string) string {
	remote, branch, ok := strings.Cut(ref, "/")
	if !ok || remote == "" || branch == "" {
		return ""
	}
	return fmt.Sprintf("THIS WORKTREE IS BEHIND `%[1]s`. A phase this one depends on has landed there, and the branch this worktree was cut from does not hold it. "+
		"Before anything else, and before your first commit, run `git fetch %[2]s %[3]s`; then, unless `git merge-base --is-ancestor %[1]s HEAD` already succeeds, run `git merge --no-edit %[1]s` — "+
		"a merge, never a rebase or a reset, and with no edit of your own in the merge commit. "+
		"If the merge conflicts, run `git merge --abort` and stop with PHASE BLOCKED and git's output: how the two lines combine is the operator's call.",
		ref, remote, branch)
}

// BuildPromptRun is BuildPromptStacked for a run that may have been RETURNED by
// the operator: returned=true adds ReturnedNote after the first paragraph;
// returned=false renders BuildPromptStacked's prompt byte for byte.
func BuildPromptRun(docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath, stackedOn string, returned bool, budget runcore.Budget) string {
	note := ""
	if returned {
		note = ReturnedNote
	}
	return buildPromptNoted(docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath, stackedOn, note, "", budget)
}

// ReviewFixNote is ReturnedNote's counterpart for the fix re-run the review stage
// starts (StartOptions.ReviewFix): the previous run was sent back by the
// independent code review, not by the operator, and what it has to address is
// the latest `kind: review` block under the doc's `## Review` section
// (wsingest.AppendReviewFindings).
const ReviewFixNote = `THIS PHASE WAS RETURNED BY THE INDEPENDENT CODE REVIEW. Read the latest ` + "`kind: review`" + ` block (the highest round) in the document's "## Review" section first — a block marked unparsable is followed by the reviewer's own words — and fix every finding it lists before anything else. Re-verify each ticked acceptance criterion a finding touches and untick (` + "`- [x]` → `- [ ]`" + `) any that no longer holds, ticking it again only when it is true. Do not edit the review blocks.`

// runNote is the note a run's prompt opens its contract with: the review stage's
// for a review-fix run, the operator's for any other returned run, none otherwise.
func runNote(opts StartOptions) string {
	switch {
	case opts.ReviewFix:
		return ReviewFixNote
	case opts.Returned:
		return ReturnedNote
	}
	return ""
}

// runNoteFor is runNote with the test-first notes of a `**TDD:** on` phase: a fix
// round's own note (what the check found) in place of the operator's, and — on
// every run of such a phase, when the project declares suites — the rule the
// check enforces, so the executor reads it before its first commit. A phase that
// did not opt in gets runNote's answer unchanged.
func (s *Service) runNoteFor(phaseID int64, info phaseInfo, opts StartOptions) string {
	note := runNote(opts)
	if opts.TDDFix {
		v, round := s.stampedTDD(phaseID)
		note = TDDFixNote(v, round)
	}
	if info.TDDMode != TDDOn {
		return note
	}
	rule := testFirstNote(tddcheck.Suites(projectJSONPaths(info)...))
	if rule != "" {
		rule += branchTestFirstNote(info)
	}
	switch {
	case rule == "":
		return note
	case note == "":
		return rule
	}
	return note + "\n\n" + rule
}

// buildPromptNoted renders the phase-run prompt with note ("" ⇒ none) placed right
// after the first paragraph, then — ahead of the turn contract — the doc's stop
// triggers (stopNote) and decisions ("" ⇒ none; the run's DecisionsNote).
func buildPromptNoted(docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath, stackedOn, note, decisions string, budget runcore.Budget) string {
	return buildPromptLeveled(quality.Off, docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath, stackedOn, note, decisions, budget)
}

// DecisionsFieldNote is the sentence the summary bullet gains from quality
// standard up (proportional quality gates, phase 12): the report's fourth
// mandatory field, the behaviours the doc left to the executor. The reviewer
// lists what it finds independently; the dashboard shows the ones not declared.
const DecisionsFieldNote = " At this phase's quality level the report also carries the field `**Decisions not in the doc**`: one line per behaviour the document did not specify and you chose (edge case, error handling, data shape, default value, ordering, concurrency, migration choice), written as `- <what> — <file>:<line>`; write `none` when there is none."

// buildPromptLeveled is buildPromptNoted at the run's effective quality level:
// from standard up the summary bullet names the `**Decisions not in the doc**`
// field (DecisionsFieldNote); at off it renders buildPromptNoted's prompt byte
// for byte.
func buildPromptLeveled(level quality.Level, docPath, docRelPath, docContent, repoRoot, projectPath, worktreePath, stackedOn, note, decisions string, budget runcore.Budget) string {
	field := ""
	if quality.AtLeast(level, quality.Standard) {
		field = DecisionsFieldNote
	}
	if note != "" {
		note += "\n\n"
	}
	var b strings.Builder
	_ = promptTemplate.Execute(&b, struct {
		DocPath        string
		DocRelPath     string
		DocContent     string
		RepoNote       string
		TurnContract   string
		ReturnedNote   string
		StopNote       string
		DecisionsField string
	}{docPath, docRelPath, docContent,
		repoNote(repoRoot, projectPath, worktreePath) + stackNote(stackedOn),
		runcore.TurnContract(budget), note, scopeNote(docContent) + stopNote(docContent) + decisions, field})
	return b.String()
}

// stackNote is the orientation block for a stacked run, or "" when the run starts
// on the repo's base branch.
//
// The first two sentences are the design's, verbatim. The third is there because
// the contract above them forbids pushing and opening PRs: without it "Open your
// PR against that branch" reads as an instruction to the executor, when it
// describes how the WORK lands once a human takes it from here.
func stackNote(stackedOn string) string {
	if stackedOn == "" {
		return ""
	}
	return fmt.Sprintf(
		"STACKED BASE: This worktree is stacked on `%s`; its commits are not yours. "+
			"Open your PR against that branch, or rebase onto the default branch once it merges. "+
			"That describes how this work lands later — the rule above still holds for this run: commit locally, do NOT push, do NOT open a PR.\n\n",
		stackedOn)
}

// repoNote renders the multi-repo orientation block plus, when the project
// declares extra reachable paths, repopath.AdditionalDirsNote — "" when
// neither applies.
func repoNote(repoRoot, projectPath, worktreePath string) string {
	return multiRepoNote(repoRoot, projectPath) + repopath.AdditionalDirsNote(projectPath, worktreePath)
}

// multiRepoNote is the orientation block, or "" when the run's repository IS
// the project root (where the note would only add noise).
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
			"Paths in this document may be written from the project root (e.g. `%s/src/...`); inside your worktree that same file is `src/...`. "+
			"Do NOT create a `%s/` directory to make such a path resolve.\n\n",
		name, repoRoot, projectPath, name, name)
}

// ScopeHeading opens the scope block of a phase-run prompt.
const ScopeHeading = "SCOPE — re-read before each commit: this phase's `## Out of scope` section, verbatim. Do not touch anything it names:"

// scopeNote is the doc's `## Out of scope` section, verbatim under ScopeHeading,
// or "" when the doc has none. Rendered at every quality level: the lint that
// asks for the section is level-gated, the executor's reminder is not. It sits
// ahead of the stop triggers because a rule stated once at the top of a long
// context is the first one lost when the context is compacted.
func scopeNote(doc string) string {
	body := wsingest.Section(doc, "Out of scope")
	if body == "" {
		return ""
	}
	return ScopeHeading + "\n" + body + "\n\n"
}

// stopOptionsShape is the options half of a `kind: stop` block.
const stopOptionsShape = "options:\n  - id: <short-kebab-id>\n    label: <what the operator lets you do>\n    consequence: <what follows from it>\n" +
	"  - id: <short-kebab-id>\n    label: <the alternative>\n    consequence: <what follows from it>\n```\n"

// stopNeedsNote is how an access-error stop lists what a human has to do.
var stopNeedsNote = "For access-error, also list under `needs:` every action a human has to take before a re-run can get further " +
	"(at most " + strconv.Itoa(mdfence.MaxStopNeeds) + ", each with a `label`): `kind: login` with an optional one-line `command` the operator runs themself, " +
	"`kind: operator-check` for what they must check where you cannot reach, `kind: external` with `ref:` the https URL of the change that must merge first:\n" +
	"```yaml\nneeds:\n  - kind: login\n    label: <where to log in>\n    command: <the login command>\n" +
	"  - kind: operator-check\n    label: <what to check>\n" +
	"  - kind: external\n    label: <what must merge first>\n    ref: <https URL of the change request>\n```\n" +
	"Never ask for credentials and never propose a workaround: the operator restores the access, and the next run's prompt says what changed. " +
	"`" + mdfence.StopOptionAccessRestored + "` is the daemon's answer, never one of your options.\n"

// stopShapeNote is what a doc without a readable stop_if gets. The contract's
// "every ask is a `kind: stop` block" bullet (PromptNoProseQuestions) applies to
// every run, so every run needs the block's shape, guard or not.
var stopShapeNote = "STOP BLOCK — when you need something from the operator, put one fenced ```yaml block with exactly two options in your final reply, " +
	"then end with PHASE BLOCKED: <trigger>. `trigger` is one of " + strings.Join(mdfence.StopTriggers, ", ") + ":\n" +
	"```yaml\nkind: stop\ntrigger: <trigger>\nreason: <one sentence: what you found and why it stops you>\n" +
	stopOptionsShape + PromptStopCriteria + "\n" + stopNeedsNote +
	"Never offer `" + mdfence.StopOptionOther + "`: the operator can always answer in their own words.\n\n"

// stopNote is the stop-trigger contract (verify-not-trust phase 10, D4): the doc
// guard block's `stop_if` list, verbatim, and how to stop when one of them fires
// — a `kind: stop` block with exactly two options the operator answers from the
// dashboard, then the `PHASE BLOCKED: <trigger>` ending. A doc with no readable
// guard, or with an empty stop_if, gets stopShapeNote: the block's shape only.
func stopNote(doc string) string {
	g, perr := mdfence.ParseGuard(doc)
	if perr != nil || len(g.StopIf) == 0 {
		return stopShapeNote
	}
	var b strings.Builder
	b.WriteString("STOP TRIGGERS — this phase's guard says to stop and ask, instead of working around it, when:\n")
	for _, c := range g.StopIf {
		b.WriteString("- " + c + "\n")
	}
	b.WriteString("When a trigger fires, STOP: write the kind: stop block with exactly two options, then end with PHASE BLOCKED: <trigger>.\n")
	b.WriteString("The block is a fenced ```yaml block in your final reply; `trigger` is one of " +
		strings.Join(mdfence.StopTriggers, ", ") + ":\n")
	b.WriteString("```yaml\nkind: stop\ntrigger: <trigger>\nreason: <one sentence: what you found and why it stops you>\n" +
		"paths:\n  - \"<protected-path only: each file you need to edit>\"\n" +
		stopOptionsShape)
	b.WriteString(PromptStopCriteria + "\n")
	b.WriteString(stopNeedsNote)
	b.WriteString("For protected-path, the option that lets you edit those paths has the id `" + GuardOptionAllow + "`. " +
		"Never offer `" + mdfence.StopOptionOther + "`: the operator can always answer in their own words. " +
		"Their answer comes back as a `D-n` line under the doc's `## Decisions` and in the next run's prompt.\n\n")
	return b.String()
}

// DecisionsNote is the block a run's prompt carries about the decisions it builds
// on (verify-not-trust phase 10): the cheap decisions its doc depends on that
// nobody answered — taken at the planner's recommended option, so the executor
// must know it is building on a default — and the operator's answers to this
// phase's earlier stops ("Decision D-n: <answer>"). "" when there are neither.
func DecisionsNote(recommended, answered []store.Decision) string {
	if len(recommended) == 0 && len(answered) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("DECISIONS this run builds on:\n")
	for _, d := range recommended {
		ans := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(d.Answer), wsingest.RecommendedSuffix))
		if ans == "" || ans == wsingest.UndecidedAnswer {
			ans = "no recommended option was recorded — take the cheapest reversible choice and name it in the Completion Report"
		}
		fmt.Fprintf(&b, "- %s (recommended, no operator answer): %s → %s\n", d.DecisionID, flatten(d.Question), flatten(ans))
	}
	for _, d := range answered {
		fmt.Fprintf(&b, "- Decision %s: %s — %s\n", d.DecisionID, flatten(answerShown(d)), flatten(decisionAsked(d)))
	}
	b.WriteString("Build on the recommended ones (the operator skipped them as cheap to change) and follow every Decision line: " +
		"each one answers a stop an earlier run of this phase raised.\n\n")
	return b.String()
}

// flatten collapses whitespace runs so a value cannot break a one-line entry.
func flatten(s string) string { return strings.Join(strings.Fields(s), " ") }
