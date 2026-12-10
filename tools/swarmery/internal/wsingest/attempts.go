package wsingest

// The phase doc's `## Attempts` section (proportional quality gates, phase 14,
// AD-14): one entry per run the daemon discarded on an operator's relaunch
// answer (a test-first relaunch, a raise-quality), written before the run branch
// is deleted, so a relaunch no longer erases what the attempt did and why it
// failed. Daemon-written only, append-only, placed before `## Forecast` (or the
// Completion Report) so `## Completion Report` stays the last section.
//
// The section is INERT to every criteria walker (forEachCriterionLine): a
// `- [x]` line inside it is history, never a criterion. The old report is quoted
// with "> " besides, so no line of an entry reads as a checkbox even to a parser
// that does not know the rule.

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// AttemptsHeading is the section's exact level-2 title — the one key of the
// inert rule.
const AttemptsHeading = "Attempts"

// Attempt is one entry of the `## Attempts` section.
type Attempt struct {
	// N is the attempt number, the <n> of its archive ref.
	N int
	// At is when the attempt was archived, UTC RFC3339.
	At string
	// Outcome is why the run was discarded: the test-first verdict, check and
	// class, or the review hand-over cause.
	Outcome string
	// DecisionID / Answer / By are the decision whose answer discarded the run.
	DecisionID string
	Answer     string
	By         string
	// Ref is refs/swarmery/attempts/phase-<id>/<n>, "" when there was no branch
	// to archive. Tip and Base are the archived commit and the run's start
	// point; the doc writes 12 characters of each, so ParseAttempts returns those.
	Ref  string
	Tip  string
	Base string
	// Unticked is how many criteria the relaunch unticked.
	Unticked int
	// Report is the Completion Report the attempt had written, unquoted; "" for
	// none. AppendAttempt takes it from the doc itself, never from this field.
	Report string
}

// shortSHA is the 12-character form an entry writes.
func shortSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

// formatAttempt renders one entry, report included, without a trailing newline.
func formatAttempt(a Attempt, report string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Attempt %d — %s\n", a.N, a.At)
	fmt.Fprintf(&b, "- Outcome: %s\n", oneLine(a.Outcome))
	by := a.By
	if by == "" {
		by = "operator"
	}
	fmt.Fprintf(&b, "- Decision: %s answered `%s` by %s\n", a.DecisionID, oneLine(a.Answer), by)
	if a.Ref != "" {
		base := shortSHA(a.Base)
		if base == "" {
			base = "unknown"
		}
		fmt.Fprintf(&b, "- Commits: `%s` @ %s (base %s)\n", a.Ref, shortSHA(a.Tip), base)
	} else {
		b.WriteString("- Commits: none (branch already gone)\n")
	}
	fmt.Fprintf(&b, "- Criteria unticked: %d\n", a.Unticked)
	if report == "" {
		b.WriteString("- Previous Completion Report: none")
		return b.String()
	}
	b.WriteString("- Previous Completion Report:")
	for _, line := range strings.Split(report, "\n") {
		if line = strings.TrimRight(line, " \t"); line == "" {
			b.WriteString("\n  >")
		} else {
			b.WriteString("\n  > " + line)
		}
	}
	return b.String()
}

// AppendAttempt appends attempt a to the doc's `## Attempts` section — creating
// it right before `## Forecast`, else before `## Completion Report`, else at the
// end — and MOVES the doc's Completion Report body into the entry, leaving the
// stub empty. Existing entries are never touched. Pure; unit-tested.
func AppendAttempt(body string, a Attempt) (string, error) {
	if a.N < 1 {
		return "", errors.New("attempts: an entry needs its attempt number")
	}
	if strings.TrimSpace(a.At) == "" {
		return "", errors.New("attempts: an entry needs its time")
	}
	lines := strings.Split(body, "\n")

	// 1. Take the report out: its body lines are dropped, the heading stays.
	report := ""
	if _, heading, end := completionReportBounds(body); heading >= 0 {
		report = strings.TrimSpace(strings.Join(lines[heading+1:end], "\n"))
		rest := append([]string{}, lines[:heading+1]...)
		rest = append(rest, "")
		if end < len(lines) {
			rest = append(rest, lines[end:]...)
		}
		lines = rest
	}
	text := strings.Join(lines, "\n")
	entry := strings.Split(formatAttempt(a, report), "\n")

	// 2. Append to the existing section, or create it.
	if head, end, ok := sectionBounds(text, AttemptsHeading); ok {
		// Back over the section's trailing blank lines.
		last := end
		for last > head+1 && strings.TrimSpace(lines[last-1]) == "" {
			last--
		}
		out := append([]string{}, lines[:last]...)
		out = append(out, "")
		out = append(out, entry...)
		out = append(out, "")
		if end < len(lines) {
			out = append(out, lines[end:]...)
		}
		return strings.Join(out, "\n"), nil
	}
	at := -1
	for _, h := range []string{"Forecast", completionReportHeading} {
		if i, _, ok := sectionBounds(text, h); ok && (at < 0 || i < at) {
			at = i
		}
	}
	section := append([]string{"## " + AttemptsHeading, ""}, entry...)
	if at < 0 {
		trimmed := strings.TrimRight(text, "\n")
		return trimmed + "\n\n" + strings.Join(section, "\n") + "\n", nil
	}
	out := append([]string{}, lines[:at]...)
	out = append(out, section...)
	out = append(out, "")
	out = append(out, lines[at:]...)
	return strings.Join(out, "\n"), nil
}

var (
	attemptHeadingRe  = regexp.MustCompile(`^###\s+Attempt\s+(\d+)\s+—\s+(\S+)\s*$`)
	attemptOutcomeRe  = regexp.MustCompile(`^-\s+Outcome:\s*(.*?)\s*$`)
	attemptDecisionRe = regexp.MustCompile("^-\\s+Decision:\\s*(\\S+)\\s+answered\\s+`(.*)`\\s+by\\s+(\\S+)\\s*$")
	attemptCommitsRe  = regexp.MustCompile("^-\\s+Commits:\\s*`([^`]+)`\\s+@\\s+(\\S+)(?:\\s+\\(base\\s+([^)]*)\\))?\\s*$")
	attemptUntickedRe = regexp.MustCompile(`^-\s+Criteria unticked:\s*(\d+)\s*$`)
	attemptReportRe   = regexp.MustCompile(`^-\s+Previous Completion Report:`)
	attemptQuoteRe    = regexp.MustCompile(`^\s*>(?: (.*))?$`)
)

// ParseAttempts reads the doc's `## Attempts` entries in document order. Never
// nil; empty when the doc has no section. An entry is keyed on its
// `### Attempt <n> — <at>` heading; a field it cannot read stays zero. Pure;
// unit-tested.
func ParseAttempts(body string) []Attempt {
	out := []Attempt{}
	head, end, ok := sectionBounds(body, AttemptsHeading)
	if !ok {
		return out
	}
	lines := strings.Split(body, "\n")
	if end > len(lines) {
		end = len(lines)
	}
	var (
		cur      *Attempt
		inReport bool
		report   []string
	)
	flush := func() {
		if cur == nil {
			return
		}
		cur.Report = strings.TrimSpace(strings.Join(report, "\n"))
		out = append(out, *cur)
		cur, inReport, report = nil, false, nil
	}
	for _, line := range lines[head+1 : end] {
		if m := attemptHeadingRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			flush()
			n, _ := strconv.Atoi(m[1])
			cur = &Attempt{N: n, At: m[2]}
			continue
		}
		if cur == nil {
			continue
		}
		if inReport {
			if m := attemptQuoteRe.FindStringSubmatch(line); m != nil {
				report = append(report, m[1])
				continue
			}
			inReport = false
		}
		t := strings.TrimSpace(line)
		switch {
		case attemptOutcomeRe.MatchString(t):
			cur.Outcome = attemptOutcomeRe.FindStringSubmatch(t)[1]
		case attemptDecisionRe.MatchString(t):
			m := attemptDecisionRe.FindStringSubmatch(t)
			cur.DecisionID, cur.Answer, cur.By = m[1], m[2], m[3]
		case attemptCommitsRe.MatchString(t):
			m := attemptCommitsRe.FindStringSubmatch(t)
			cur.Ref, cur.Tip, cur.Base = m[1], m[2], m[3]
			if cur.Base == "unknown" {
				cur.Base = ""
			}
		case attemptUntickedRe.MatchString(t):
			cur.Unticked, _ = strconv.Atoi(attemptUntickedRe.FindStringSubmatch(t)[1])
		case attemptReportRe.MatchString(t):
			inReport = true
		}
	}
	flush()
	return out
}

// forEachCriterionLine is forEachLineOutsideFences without the `## Attempts`
// section: the walker every criteria reader and writer goes through, so a line
// of a discarded attempt is never counted, listed, ticked or unticked. Keyed on
// the exact level-2 heading; the section ends at the next level-1/2 heading.
func forEachCriterionLine(text string, fn func(i int, line string)) {
	inAttempts := false
	forEachLineOutsideFences(text, func(i int, line string) {
		if level, title, ok := atxHeading(line); ok && level <= 2 {
			inAttempts = level == 2 && title == AttemptsHeading
		}
		if inAttempts {
			return
		}
		fn(i, line)
	})
}

// UntickExecutable unticks every ticked criterion of text that carries no
// [LAND]/[MANUAL] class — the reset a relaunch applies before its fresh run —
// and returns the new text and how many lines it flipped. By line, not by label,
// so two criteria sharing a label are both reset. Lines inside `## Attempts`
// are not criteria and stay as written. Pure; unit-tested.
func UntickExecutable(text string) (string, int) {
	lines := strings.Split(text, "\n")
	n := 0
	for _, c := range ListCriteria(text) {
		if !c.Done || c.Class != "" {
			continue
		}
		line := lines[c.Line]
		loc := checkboxRe.FindStringSubmatchIndex(line)
		if loc == nil {
			continue
		}
		lines[c.Line] = line[:loc[2]] + " " + line[loc[3]:]
		n++
	}
	if n == 0 {
		return text, 0
	}
	return strings.Join(lines, "\n"), n
}
