// The phase doc's opt-in to the deterministic test-first check (migration
// 0142). A doc carrying `**TDD:** on` has its run's own git history checked
// after the run settles — the first commit must hold only tests, they must fail
// there and pass at the tip, and they must not be edited in between —
// by internal/tddcheck, with no agent involved. `**TDD allow:** <paths>` names
// the red-commit tests the phase is nevertheless permitted to touch.
//
// Both parsers live beside ParseDocVerify and ParseDocReview and share their
// contracts exactly: the header block only, the first `## ` section ends the
// scan, and an unrecognized value degrades to off with a warning rather than
// failing a scan that runs on a debounce over every plan on the machine.

package wsingest

import (
	"log"
	"regexp"
	"strings"
)

// TDDOn / TDDOff are the values epic_phases.tdd_mode stores.
const (
	TDDOn  = "on"
	TDDOff = "off"
)

var (
	// docTDDRe matches the header line `**TDD:** on`. The `:` inside the asterisks
	// is required, so this cannot also match `**TDD allow:**`.
	docTDDRe = regexp.MustCompile(`(?i)^\s*\*\*TDD:\*\*\s*(.+?)\s*$`)
	// docTDDRowRe matches the header TABLE form `| **TDD** | on |`.
	docTDDRowRe = regexp.MustCompile(`(?i)^\|\s*\*\*TDD:?\*\*\s*\|\s*(.+?)\s*\|\s*$`)
	// The same two shapes for the allow list.
	docTDDAllowRe    = regexp.MustCompile(`(?i)^\s*\*\*TDD allow:\*\*\s*(.+?)\s*$`)
	docTDDAllowRowRe = regexp.MustCompile(`(?i)^\|\s*\*\*TDD allow:?\*\*\s*\|\s*(.+?)\s*\|\s*$`)
)

// ParseTDD returns the doc's test-first opt-in, normalized to on|off.
//
// Accepted spellings for on: on, yes, true; for off: off, no, false, none.
// Absent and unrecognized both mean off — a check nobody asked for would run a
// project's whole test suite twice on every phase run.
//
// Bounded by docStatusHeaderLines and stopping at the first `## `, exactly like
// ParseDocVerify: every phase doc in this workspace embeds a copy-paste agent
// prompt further down, and a `**TDD:**` line quoted inside one is describing
// someone else's phase. Pure; unit-tested.
func ParseTDD(text string) string {
	for _, line := range headerLines(text) {
		cell, ok := headerCell(line, docTDDRe, docTDDRowRe)
		if !ok {
			continue
		}
		switch v := tddValue(cell); v {
		case TDDOn, "yes", "true":
			return TDDOn
		case TDDOff, "no", "false", "none", "":
			return TDDOff
		default:
			log.Printf("warn: wsingest: unrecognized **TDD:** %q in a phase doc header — the test-first check stays off", v)
			return TDDOff
		}
	}
	return TDDOff
}

// tddValue is the declared value of a `**TDD:**` cell: its first word, lowered.
//
// What follows a dash is for the reader — `off — docs only, no behaviour` is
// what the planner writes on a phase with nothing to test first, and
// `off — operator, D-7` what the tdd-off answer writes (SetTDDOff). Reading the
// whole cell as the value would turn both into "unrecognized", which happens to
// mean off as well, but with a warning on every scan of a doc that is saying
// exactly what it should.
func tddValue(cell string) string {
	v := strings.ToLower(strings.TrimSpace(cell))
	for _, sep := range []string{"—", "–", " - "} {
		if i := strings.Index(v, sep); i >= 0 {
			v = v[:i]
		}
	}
	return strings.TrimSpace(v)
}

// SetTDDOff retracts a doc's test-first opt-in in the doc itself: the header's
// `**TDD:**` row (either form ParseTDD reads) becomes `off — <reason>`, and a doc
// that never carried the row gets one at the end of its header block. Only the
// header block is touched — a `**TDD:**` line quoted in the doc's embedded agent
// prompt describes the phase and is left as written.
//
// The doc is the source of truth for the opt-in (epic_phases.tdd_mode is
// re-derived from it on every scan), so this is the only edit that makes an
// operator's "turn the check off" survive the next scan. Pure; unit-tested.
func SetTDDOff(text, reason string) string {
	value := TDDOff
	if r := strings.Join(strings.Fields(reason), " "); r != "" {
		value += " — " + r
	}
	lines := strings.Split(text, "\n")
	header := len(headerLines(text))
	for i := 0; i < header && i < len(lines); i++ {
		for _, re := range []*regexp.Regexp{docTDDRowRe, docTDDRe} {
			line := lines[i]
			if re == docTDDRowRe {
				line = strings.TrimSpace(line)
			}
			if m := re.FindStringSubmatchIndex(line); m != nil {
				lines[i] = line[:m[2]] + value + line[m[3]:]
				return strings.Join(lines, "\n")
			}
		}
	}
	// No row: after the last non-blank header line.
	at := 0
	for i := 0; i < header && i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "" {
			at = i + 1
		}
	}
	out := append([]string{}, lines[:at]...)
	out = append(out, "**TDD:** "+value)
	out = append(out, lines[at:]...)
	return strings.Join(out, "\n")
}

// ParseTDDAllow returns the paths the doc releases from the frozen-test rule
// (and from the churn check's deleted/weakened rules) — comma-separated, each
// optionally followed by ` — <reason>`, markdown decoration stripped. nil when the doc declares none.
//
// The release exists because a red-commit test can legitimately need one later
// edit: a compile error IN THE TEST, or a symbol the test names being renamed by
// the code it drove. A rule with no escape hatch is worked around rather than
// followed, and the point of declaring the exception in the doc is that it is
// reviewable — the daemon can then refuse every OTHER edit absolutely.
//
// Entries are matched later with the guard block's own allow dialect
// (mdfence.GuardAllowed, via tddcheck.Frozen): a literal path releases exactly
// that file, a glob releases what it matches. Pure; unit-tested.
func ParseTDDAllow(text string) []string {
	for _, line := range headerLines(text) {
		cell, ok := headerCell(line, docTDDAllowRe, docTDDAllowRowRe)
		if !ok {
			continue
		}
		var (
			out      []string
			inReason bool
		)
		for _, part := range strings.Split(cell, ",") {
			// `<path> — <reason>` (the form the churn check's Fix asks for): the
			// reason is for the reader, the path is the release. A comma inside a
			// reason splits it too; a part with inner whitespace right after a
			// reason is read as its continuation, never as a path.
			p, _, hasReason := strings.Cut(part, " — ")
			p = strings.Trim(strings.TrimSpace(p), "`*_ ")
			if !hasReason && inReason && strings.ContainsAny(p, " \t") {
				continue
			}
			inReason = hasReason
			if p == "" || strings.EqualFold(p, "none") || strings.EqualFold(p, "n/a") {
				continue
			}
			out = append(out, p)
		}
		// The first declaration wins, even when it releases nothing — an author who
		// wrote `**TDD allow:** none` said something, and a later line in the same
		// header should not override it.
		return out
	}
	return nil
}

// headerLines is the doc's header block: the first docStatusHeaderLines lines,
// cut at the first `## ` section. The one implementation of the bound these
// header parsers share.
func headerLines(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) > docStatusHeaderLines {
		lines = lines[:docStatusHeaderLines]
	}
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			return lines[:i]
		}
	}
	return lines
}

// headerCell matches one header line against the prose form and the table form,
// returning the declared value.
func headerCell(line string, prose, row *regexp.Regexp) (string, bool) {
	if m := row.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
		return m[1], true
	}
	if m := prose.FindStringSubmatch(line); m != nil {
		return m[1], true
	}
	return "", false
}
