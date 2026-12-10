package wsingest

// Implicit decisions (proportional quality gates, phase 12). A phase doc never
// says everything: the executor decides what an empty input does, what shape the
// data takes, which default applies, how an error is handled. From quality
// standard up the executor lists those choices in its Completion Report under
//
//	**Decisions not in the doc**
//	- an empty export returns 204, not an empty file — src/export/handler.ts:41
//
// (`none`, written out, is a legitimate answer), and the reviewer — who never
// sees the report — lists what it found under `implicit_decisions:` in its
// `kind: review` block (mdfence.ImplicitDecision). The two lists are matched by
// file and line proximity only; what the reviewer found and the executor did not
// declare is shown to the operator as advice. Nothing here gates anything.

import (
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
)

// DecisionsField is the Completion Report field's name, as written in bold or as
// a heading.
const DecisionsField = "Decisions not in the doc"

// DecisionMatchLines is how far apart (in lines, inclusive) a declared and a
// found decision in the same file may be and still be the same decision.
const DecisionMatchLines = 10

// Declared is one line of the report's `**Decisions not in the doc**` field. File
// is "" (and Line 0) when the line names no `file:line`; such a line never
// matches a found decision.
type Declared struct {
	What string `json:"what"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// decisionsFieldRe matches the field's opening line: `**Decisions not in the
// doc**` (a trailing `:` inside or outside the bold allowed) or a markdown
// heading of that name; group 1 is whatever follows on the same line.
var decisionsFieldRe = regexp.MustCompile(`(?im)^[ \t]*(?:\*\*` + regexp.QuoteMeta(DecisionsField) +
	`:?\*\*|#{1,6}[ \t]+` + regexp.QuoteMeta(DecisionsField) + `)[ \t]*:?[ \t]*(.*)$`)

// declaredLineRe splits a bullet into its words and a trailing `file:line`
// (optionally in backticks) after a dash separator.
var declaredLineRe = regexp.MustCompile("^(.*?)\\s+[—–-]+\\s+`?([^\\s`]+?):(\\d+)`?\\s*\\.?$")

// HasDecisionsField reports whether report carries the field at all.
func HasDecisionsField(report string) bool {
	return decisionsFieldRe.MatchString(report)
}

// isNone reports whether s is the written-out `none` answer.
func isNone(s string) bool {
	s = strings.Trim(strings.TrimSpace(s), "*_`.")
	return strings.EqualFold(s, "none") || strings.EqualFold(s, "немає")
}

// ParseDeclaredDecisions reads the field's lines out of a Completion Report: the
// bullets right under its opening line (blank lines before the first allowed),
// up to the first line that is not a bullet. `none` — on the opening line, on the
// next line or as the only bullet — yields an empty list, and so does a report
// without the field (HasDecisionsField tells the two apart). Never nil.
func ParseDeclaredDecisions(report string) []Declared {
	out := []Declared{}
	loc := decisionsFieldRe.FindStringSubmatchIndex(report)
	if loc == nil {
		return out
	}
	if rest := report[loc[2]:loc[3]]; strings.TrimSpace(rest) != "" {
		// Words on the opening line: `none`, or the field's one inline answer.
		if isNone(rest) {
			return out
		}
		if d, ok := declaredFrom(rest); ok {
			out = append(out, d)
		}
		return out
	}
	started := false
	for _, line := range strings.Split(report[loc[1]:], "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			if started {
				break
			}
			continue
		}
		item, bullet := strings.CutPrefix(t, "- ")
		if !bullet {
			item, bullet = strings.CutPrefix(t, "* ")
		}
		if !bullet {
			if !started && isNone(t) {
				return out
			}
			break
		}
		started = true
		if isNone(item) {
			continue
		}
		if d, ok := declaredFrom(item); ok {
			out = append(out, d)
		}
	}
	return out
}

// declaredFrom parses one item's text: `<what> — <file>:<line>`, or the words
// alone when no `file:line` closes it.
func declaredFrom(item string) (Declared, bool) {
	item = strings.TrimSpace(item)
	if item == "" {
		return Declared{}, false
	}
	if m := declaredLineRe.FindStringSubmatch(item); m != nil {
		if n, err := strconv.Atoi(m[3]); err == nil {
			return Declared{What: strings.TrimSpace(m[1]), File: m[2], Line: n}, true
		}
	}
	return Declared{What: item}, true
}

// sameFile reports whether two repository paths name the same file: equal once
// cleaned, or one a path-boundary suffix of the other (an executor writes paths
// from the repo root, a reviewer from its cwd).
func sameFile(a, b string) bool {
	a, b = path.Clean(strings.TrimPrefix(a, "./")), path.Clean(strings.TrimPrefix(b, "./"))
	if a == "" || b == "" || a == "." || b == "." {
		return false
	}
	if a == b {
		return true
	}
	if len(a) < len(b) {
		a, b = b, a
	}
	return strings.HasSuffix(a, "/"+b)
}

// MatchDecisions splits the reviewer's found decisions into the ones some
// declared line covers — same file, lines at most DecisionMatchLines apart — and
// the undeclared rest, both in the reviewer's order. A declared line without
// `file:line` matches nothing. Never nil.
func MatchDecisions(declared []Declared, found []mdfence.ImplicitDecision) (matched, undeclared []mdfence.ImplicitDecision) {
	matched, undeclared = []mdfence.ImplicitDecision{}, []mdfence.ImplicitDecision{}
	for _, f := range found {
		hit := false
		for _, d := range declared {
			if d.File == "" || !sameFile(d.File, f.File) {
				continue
			}
			if diff := d.Line - f.Line; diff >= -DecisionMatchLines && diff <= DecisionMatchLines {
				hit = true
				break
			}
		}
		if hit {
			matched = append(matched, f)
		} else {
			undeclared = append(undeclared, f)
		}
	}
	return matched, undeclared
}

// FoundDecisions is every review round's implicit_decisions in doc, in document
// order, the same decision (what, file, line) listed once.
func FoundDecisions(doc string) []mdfence.ImplicitDecision {
	reviews, _ := mdfence.ParseReviews(doc)
	seen := map[mdfence.ImplicitDecision]bool{}
	var out []mdfence.ImplicitDecision
	for _, r := range reviews {
		for _, d := range r.ImplicitDecisions {
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	return out
}

// DocDecisions reads both lists off one phase doc: the Completion Report's
// declared lines, and the reviewers' found decisions that none of them covers.
// Never nil.
func DocDecisions(doc string) (declared []Declared, undeclared []mdfence.ImplicitDecision) {
	declared = ParseDeclaredDecisions(ParseCompletionReport(doc))
	_, undeclared = MatchDecisions(declared, FoundDecisions(doc))
	return declared, undeclared
}
