// Frozen acceptance criteria (proportional quality gates, phase 3).
//
// An executor works on a LENT copy of its phase doc and ticks criteria there.
// Nothing stopped it from rewording a criterion until it became true, and the
// copy-back carried the rewording into the workspace doc as if the plan had said
// so. FreezeCriteria is the copy-back's answer: the executor may tick, never
// edit. It compares the `## Acceptance Criteria` section of the doc as it was
// lent with the section the executor returned, puts every lent label back, and
// reports what it had to undo. Nothing outside that section is touched — the
// Status line, the Completion Report, live-check notes stay the executor's.

package wsingest

import (
	"sort"
	"strings"
)

// CriterionEdit kinds.
const (
	// CriterionReworded: a lent criterion came back with another label (a changed
	// class marker counts). The lent label is restored, the returned tick kept.
	CriterionReworded = "reworded"
	// CriterionAdded: the returned doc carries a criterion the lent doc did not.
	// It is kept, unticked.
	CriterionAdded = "added"
	// CriterionDeleted: a lent criterion is missing from the returned doc. It is
	// restored, unticked, where it was.
	CriterionDeleted = "deleted"
)

// CriterionEdit is one change FreezeCriteria undid or flagged. Before is the lent
// label and After the returned one, each with its class marker (`[LAND] …`) as
// the doc writes it; an added criterion has no Before, a deleted one no After.
type CriterionEdit struct {
	Kind   string `json:"kind"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// criteriaSection is the heading FreezeCriteria guards.
const criteriaSection = "Acceptance Criteria"

// sectionBounds locates the level-2 section `## <heading>` on the same rules as
// Section (fence-aware, case-insensitive): head is the heading's line index, end
// the index of the line that closes the section (the next level-1/2 heading, or
// the line count).
func sectionBounds(doc, heading string) (head, end int, ok bool) {
	head, end = -1, -1
	forEachLineOutsideFences(doc, func(i int, line string) {
		if end >= 0 {
			return
		}
		level, title, isHeading := atxHeading(line)
		if !isHeading || level > 2 {
			return
		}
		if head < 0 {
			if level == 2 && strings.EqualFold(title, heading) {
				head = i
			}
			return
		}
		end = i
	})
	if head < 0 {
		return -1, -1, false
	}
	if end < 0 {
		end = strings.Count(doc, "\n") + 1
	}
	return head, end, true
}

// sectionCriterion is a criterion of the guarded section with the key it is
// matched on.
type sectionCriterion struct {
	Criterion
	// key is the normalized label: trimmed, spaces collapsed, class marker
	// stripped (ListCriteria already strips it into Class).
	key string
}

// display is the label as an event reports it: class marker and label.
func (c sectionCriterion) display() string {
	if c.Class != "" {
		return "[" + c.Class + "] " + c.Label
	}
	return c.Label
}

func normalizeCriterion(label string) string { return strings.Join(strings.Fields(label), " ") }

// sectionCriteria lists the criteria between head and end.
func sectionCriteria(doc string, head, end int) []sectionCriterion {
	var out []sectionCriterion
	for _, c := range ListCriteria(doc) {
		if c.Line <= head || c.Line >= end {
			continue
		}
		out = append(out, sectionCriterion{Criterion: c, key: normalizeCriterion(c.Label)})
	}
	return out
}

// withState rewrites a checkbox line's state character.
func withState(line string, done bool) string {
	loc := checkboxRe.FindStringSubmatchIndex(line)
	if loc == nil {
		return line
	}
	state := " "
	if done {
		state = "x"
	}
	return line[:loc[2]] + state + line[loc[3]:]
}

// FreezeCriteria restores the lent doc's acceptance-criteria labels in the
// returned doc and reports every edit it undid. Criteria are matched by
// normalized label first — so a pure reorder or a whitespace change is not an
// edit — and the leftovers by position, in order:
//
//   - a matched criterion keeps the returned line, unless its class marker
//     changed (the marker is part of the label): then it is reworded;
//   - a leftover pair is reworded: the lent line comes back with the returned
//     tick state;
//   - a leftover returned criterion was added: kept, forced unticked;
//   - a leftover lent criterion was deleted: restored unticked after the
//     criterion that preceded it (or before the one that followed it).
//
// A returned doc that dropped the whole section gets the lent section back,
// criteria unticked, before its `## Completion Report` (or at the end). A lent
// doc without the section has nothing to freeze. With no edit, out is returned
// byte for byte. Pure; unit-tested.
func FreezeCriteria(lent, returned string) (out string, edits []CriterionEdit) {
	lHead, lEnd, ok := sectionBounds(lent, criteriaSection)
	if !ok {
		return returned, nil
	}
	lentLines := strings.Split(lent, "\n")
	lc := sectionCriteria(lent, lHead, lEnd)
	rHead, rEnd, ok := sectionBounds(returned, criteriaSection)
	if !ok {
		return restoreSection(returned, lentLines[lHead:lEnd], lc)
	}
	rc := sectionCriteria(returned, rHead, rEnd)
	if len(lc) == 0 && len(rc) == 0 {
		return returned, nil
	}

	// pair[j] is the lent criterion returned criterion j stands for (-1: added).
	pair := make([]int, len(rc))
	used := make([]bool, len(lc))
	for j := range rc {
		pair[j] = -1
		for i := range lc {
			if !used[i] && lc[i].key == rc[j].key {
				pair[j], used[i] = i, true
				break
			}
		}
	}
	// Leftovers, by position.
	next := 0
	for j := range rc {
		if pair[j] >= 0 {
			continue
		}
		for next < len(lc) && used[next] {
			next++
		}
		if next == len(lc) {
			break
		}
		pair[j], used[next] = next, true
	}

	lines := strings.Split(returned, "\n")
	for j, r := range rc {
		i := pair[j]
		switch {
		case i < 0:
			lines[r.Line] = withState(lines[r.Line], false)
			edits = append(edits, CriterionEdit{Kind: CriterionAdded, After: r.display()})
		case lc[i].key != r.key || lc[i].Class != r.Class:
			lines[r.Line] = withState(lentLines[lc[i].Line], r.Done)
			edits = append(edits, CriterionEdit{Kind: CriterionReworded, Before: lc[i].display(), After: r.display()})
		}
	}

	// Deleted criteria: where each goes back in.
	at := make([]int, len(lc)) // returned line a lent criterion is paired with, or -1
	for i := range at {
		at[i] = -1
	}
	for j, i := range pair {
		if i >= 0 {
			at[i] = rc[j].Line
		}
	}
	before := map[int][]string{}
	after := map[int][]string{}
	for i, c := range lc {
		if used[i] {
			continue
		}
		restored := withState(lentLines[c.Line], false)
		edits = append(edits, CriterionEdit{Kind: CriterionDeleted, Before: c.display()})
		anchor, isAfter := -1, true
		for k := i - 1; k >= 0 && anchor < 0; k-- {
			anchor = at[k]
		}
		if anchor < 0 {
			for k := i + 1; k < len(lc) && anchor < 0; k++ {
				anchor, isAfter = at[k], false
			}
		}
		if anchor < 0 {
			// Nothing left to anchor on: the section's last non-blank line.
			anchor, isAfter = rHead, true
			for k := rEnd - 1; k > rHead; k-- {
				if strings.TrimSpace(lines[k]) != "" {
					anchor = k
					break
				}
			}
		}
		if isAfter {
			after[anchor] = append(after[anchor], restored)
		} else {
			before[anchor] = append(before[anchor], restored)
		}
	}
	if len(edits) == 0 {
		return returned, nil
	}
	if len(before) == 0 && len(after) == 0 {
		return strings.Join(lines, "\n"), edits
	}
	merged := make([]string, 0, len(lines)+len(lc))
	for k, l := range lines {
		merged = append(merged, before[k]...)
		merged = append(merged, l)
		merged = append(merged, after[k]...)
	}
	return strings.Join(merged, "\n"), edits
}

// restoreSection puts the lent section back into a returned doc that dropped
// it: its lines verbatim with every criterion unticked, before the Completion
// Report heading, or appended.
func restoreSection(returned string, section []string, lc []sectionCriterion) (string, []CriterionEdit) {
	if len(lc) == 0 {
		return returned, nil
	}
	restored := make([]string, len(section))
	for k, l := range section {
		restored[k] = withState(l, false)
	}
	var edits []CriterionEdit
	for _, c := range lc {
		edits = append(edits, CriterionEdit{Kind: CriterionDeleted, Before: c.display()})
	}
	lines := strings.Split(returned, "\n")
	if head, _, ok := sectionBounds(returned, "Completion Report"); ok {
		merged := make([]string, 0, len(lines)+len(restored))
		merged = append(merged, lines[:head]...)
		merged = append(merged, restored...)
		merged = append(merged, lines[head:]...)
		return strings.Join(merged, "\n"), edits
	}
	out := strings.TrimRight(returned, "\n") + "\n\n" + strings.TrimRight(strings.Join(restored, "\n"), "\n") + "\n"
	return out, edits
}

// SameCriteria reports whether two docs' `## Acceptance Criteria` sections hold
// the same criteria — labels and class markers, normalized as FreezeCriteria
// matches them, in any order, ticks ignored. Two docs without the section are
// the same; one with and one without are not.
func SameCriteria(a, b string) bool {
	keys := func(doc string) ([]string, bool) {
		head, end, ok := sectionBounds(doc, criteriaSection)
		if !ok {
			return nil, false
		}
		var out []string
		for _, c := range sectionCriteria(doc, head, end) {
			out = append(out, c.Class+"\x00"+c.key)
		}
		sort.Strings(out)
		return out, true
	}
	ka, oka := keys(a)
	kb, okb := keys(b)
	if oka != okb || len(ka) != len(kb) {
		return false
	}
	for i := range ka {
		if ka[i] != kb[i] {
			return false
		}
	}
	return true
}
