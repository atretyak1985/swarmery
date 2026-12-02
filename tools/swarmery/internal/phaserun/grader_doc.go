package phaserun

import (
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// A grader — the phase reviewer and the phase verifier — is shown the phase
// document WITHOUT anyone's account of the work: the executor's Completion
// Report, its posterior forecast, and the review rounds already appended to the
// doc. A grader that reads the executor's summary (and, for the verifier, the
// reviewer's verdict) can agree by repeating what it was told, and then their
// agreement proves nothing. What stays is the contract itself: the criteria
// with the executor's ticks — the claims a grader exists to check — and every
// section the operator wrote (Decisions, Operator feedback, Guard, Risks).

// The tags graderDoc reports, in the fixed order it reports them.
const (
	StrippedCompletionReport  = "completion-report"
	StrippedForecastPosterior = "forecast-posterior"
	StrippedReview            = "review"
)

// graderPlaceholder replaces a stripped section's body, so the heading still
// reads as a section and a grader does not take it for a missing one.
const graderPlaceholder = "_(removed for the grader)_"

// reviewerInputNote opens the reviewer's prompt right after its role: the
// stripped sections are absent on purpose, and that absence is not a finding.
const reviewerInputNote = "INPUT NOTE: the phase document below is shown without the executor's Completion Report, without its posterior forecast and without earlier review rounds. They were removed on purpose, so that you judge the change from the diff and the acceptance criteria rather than from anyone's account of it. Their absence is not a finding and not drift. The ticked boxes are the executor's claims: check them. Do not read the copy of the phase document inside this worktree."

// verifierInputNote is the verifier's counterpart, prepended to its contract.
const verifierInputNote = "INPUT NOTE: this contract is the phase document without the executor's Completion Report, its posterior forecast and the review rounds, removed on purpose so that you grade the work itself. Their absence fails no criterion. Do not read the copy of the phase document inside this worktree."

// verifierContract is the phase doc as the verifier receives it: the input note,
// then the doc through graderDoc. The note's lines never end at a colon, so
// verify.ParseVerifyCommands still finds the doc's own `Verify:` block.
func verifierContract(doc string) string {
	clean, _ := graderDoc(doc)
	return verifierInputNote + "\n\n" + clean
}

// graderHints records which of the prompt's optional parts a grader was given,
// for runcore.GraderInputs.Hints.
type graderHints struct {
	guardSummary, lookFirst, checkFirst, blastRadius, focusHint, round2Brief bool
}

// list is the hints that were given, in runcore's fixed order; never nil.
func (h graderHints) list() []string {
	out := []string{}
	for _, x := range []struct {
		on  bool
		tag string
	}{
		{h.guardSummary, runcore.HintGuardSummary},
		{h.lookFirst, runcore.HintLookFirst},
		{h.checkFirst, runcore.HintCheckFirst},
		{h.blastRadius, runcore.HintBlastRadius},
		{h.focusHint, runcore.HintFocusHint},
		{h.round2Brief, runcore.HintRound2Brief},
	} {
		if x.on {
			out = append(out, x.tag)
		}
	}
	return out
}

// verifierInputs is the document half of what the verifier is shown, for
// PhaseVerifyRequest.Inputs: graderDoc's tags, the sha256 of the doc as shown
// and whether a focus hint rides the contract. The verify engine adds the model,
// the diff base and the prompt's sha256 once it has built the prompt.
func verifierInputs(doc, focusHint string) runcore.GraderInputs {
	clean, stripped := graderDoc(doc)
	if stripped == nil {
		stripped = []string{}
	}
	return runcore.GraderInputs{
		V:           runcore.GraderInputsVersion,
		Grader:      runcore.GraderVerify,
		DocStripped: stripped,
		DocSHA256:   runcore.SHA256Hex(clean),
		Hints:       graderHints{focusHint: strings.TrimSpace(focusHint) != ""}.list(),
	}
}

// graderDoc is the phase doc as a grader (reviewer, verifier) is shown it.
// stripped lists what was actually removed, in the order above; nil when nothing was.
//
// `## Completion Report` and `## Review` keep their heading; the body down to the
// next `## ` heading (or EOF) becomes graderPlaceholder. A `### Live check …`
// subsection inside one stays: it is the only record of a check the verifier
// cannot re-run. `## Forecast` keeps its heading and the fenced blocks carrying
// `kind: prior`; everything else in it goes. A section is tagged only when a
// non-blank line other than the placeholder was removed, which is also what
// makes graderDoc(graderDoc(x)) == graderDoc(x) with an empty stripped.
//
// Headings are found with mdfence.ForEachLine, as stableDocBody finds them: a
// `## Completion Report` QUOTED inside a fenced block (every copy-paste agent
// prompt names it) is document text and is left alone.
func graderDoc(doc string) (clean string, stripped []string) {
	lines := strings.Split(doc, "\n")
	outside := make([]bool, len(lines))
	var h2 []int
	h3 := make(map[int]bool)
	mdfence.ForEachLine(doc, func(i int, line string) {
		outside[i] = true
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "## "):
			h2 = append(h2, i)
		case strings.HasPrefix(t, "### "):
			h3[i] = true
		}
	})
	blockStart := make(map[int]bool)
	for _, b := range mdfence.Blocks(doc) {
		blockStart[b.Start] = true
	}

	removed := make(map[string]bool, 3)
	out := make([]string, 0, len(lines))
	first := len(lines)
	if len(h2) > 0 {
		first = h2[0]
	}
	out = append(out, lines[:first]...)
	for k, h := range h2 {
		end := len(lines)
		if k+1 < len(h2) {
			end = h2[k+1]
		}
		out = append(out, lines[h])
		title := strings.TrimSpace(strings.TrimSpace(lines[h])[3:])
		var (
			body    []string
			changed bool
			tag     string
		)
		switch {
		case strings.EqualFold(title, "Completion Report"):
			body, changed = stripProseSection(lines, h+1, end, h3)
			tag = StrippedCompletionReport
		case strings.EqualFold(title, "Review"):
			body, changed = stripProseSection(lines, h+1, end, h3)
			tag = StrippedReview
		case strings.EqualFold(title, "Forecast"):
			body, changed = stripForecastSection(lines, h+1, end, outside, blockStart)
			tag = StrippedForecastPosterior
		default:
			body = lines[h+1 : end]
		}
		if changed {
			removed[tag] = true
		}
		out = append(out, body...)
	}
	for _, tag := range []string{StrippedCompletionReport, StrippedForecastPosterior, StrippedReview} {
		if removed[tag] {
			stripped = append(stripped, tag)
		}
	}
	return strings.Join(out, "\n"), stripped
}

// stripProseSection is the body of a Completion Report or Review section,
// lines[from:to], with everything but its `### Live check …` subsections
// replaced by one placeholder. A body with nothing to remove (blank, or only
// the placeholder already) is returned verbatim with changed=false.
func stripProseSection(lines []string, from, to int, h3 map[int]bool) (body []string, changed bool) {
	var kept []string
	live := false
	for i := from; i < to; i++ {
		if h3[i] {
			title := strings.TrimSpace(strings.TrimSpace(lines[i])[4:])
			live = strings.HasPrefix(strings.ToLower(title), "live check")
		}
		if live {
			kept = append(kept, lines[i])
			continue
		}
		if t := strings.TrimSpace(lines[i]); t != "" && t != graderPlaceholder {
			changed = true
		}
	}
	if !changed {
		return lines[from:to], false
	}
	return append([]string{"", graderPlaceholder, ""}, kept...), true
}

// stripForecastSection is the body of a Forecast section, lines[from:to],
// reduced to its fenced blocks that carry `kind: prior`. A block spans from its
// opening fence to the next line outside every fence (its closing fence is
// skipped by ForEachLine too) or the next block's opening fence.
func stripForecastSection(lines []string, from, to int, outside []bool, blockStart map[int]bool) (body []string, changed bool) {
	var kept [][]string
	for i := from; i < to; {
		if !blockStart[i] {
			if strings.TrimSpace(lines[i]) != "" {
				changed = true
			}
			i++
			continue
		}
		end := i + 1
		for end < to && !outside[end] && !blockStart[end] {
			end++
		}
		block := lines[i:end]
		if isPriorBlock(block) {
			kept = append(kept, block)
		} else {
			changed = true
		}
		i = end
	}
	if !changed {
		return lines[from:to], false
	}
	for _, b := range kept {
		body = append(body, "")
		body = append(body, b...)
	}
	return append(body, ""), true
}

// isPriorBlock reports whether a fenced block (fence lines included) is a
// forecast's `kind: prior` block.
func isPriorBlock(block []string) bool {
	for _, l := range block {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, "kind:") {
			continue
		}
		if f := strings.Fields(t[len("kind:"):]); len(f) > 0 && strings.Trim(f[0], `"'`) == "prior" {
			return true
		}
	}
	return false
}

// lentDocDenials are the deny rules that keep a grader off the phase document's
// own copies: the one lent into the worktree (worktree.LentPlanDocRel, relative
// to the run's cwd — `./` anchors a Read rule at the current directory) and the
// workspace original (`//` anchors at the filesystem root; a single leading `/`
// would anchor at the settings source instead). Both still carry the Completion
// Report graderDoc removed. The copy itself is NOT deleted or rewritten: the run
// returns it to the workspace afterwards.
//
// A Read deny rule also covers Grep and Glob (best effort) and the file commands
// Claude Code recognizes in Bash (cat, head, tail, sed); it does not cover a
// command that reads without naming the file (`grep -r . `) or a script that
// opens it itself. A path the comma-joined --disallowedTools value cannot carry
// (a comma or a parenthesis in it) is left out rather than breaking the flag.
func lentDocDenials(docPath string) []string {
	if strings.TrimSpace(docPath) == "" {
		return nil
	}
	rules := []string{"Read(./" + filepath.ToSlash(worktree.LentPlanDocRel(docPath)) + ")"}
	if filepath.IsAbs(docPath) {
		rules = append(rules, "Read(/"+filepath.ToSlash(filepath.Clean(docPath))+")")
	}
	var out []string
	for _, rule := range rules {
		inner := rule[len("Read(") : len(rule)-1]
		if strings.ContainsAny(inner, ",()") {
			continue
		}
		out = append(out, rule)
	}
	return out
}
