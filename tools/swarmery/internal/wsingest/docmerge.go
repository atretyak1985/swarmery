// Copy-back merge (proportional quality gates, phase 15).
//
// An executor edits a copy of its phase doc lent into its worktree, and the
// daemon copies that copy back over the workspace doc when the run (or each
// continuation) ends. The workspace doc is not frozen meanwhile: the operator
// edits it, and the daemon itself writes into it — an answered decision appends
// its D-n line while a continuation still works. A plain copy-back erased every
// such edit. MergeReturned is the three-way, section-level merge the copy-back
// runs instead whenever the workspace moved since the text both sides started
// from (base).

package wsingest

import (
	"strconv"
	"strings"
)

// Merge outcomes.
const (
	// MergeClean: the workspace did not move since base; the returned text is
	// taken as it is (today's copy-back).
	MergeClean = "clean"
	// MergeMerged: both sides moved, in different sections (or in ways the
	// section rules settle); out carries both.
	MergeMerged = "merged"
	// MergeConflict: both sides changed the same section differently. out is
	// empty and nothing may be written.
	MergeConflict = "conflict"
)

// MergeResult is what MergeReturned did.
type MergeResult struct {
	Outcome string `json:"outcome"`
	// Conflicts are the headings (as the workspace writes them; "header" for
	// the block before the first `## `) both sides changed differently.
	Conflicts []string `json:"conflicts,omitempty"`
	// Dropped are the acceptance criteria only the returned copy carried, left
	// out of a merged criteria section (class marker and label).
	Dropped []string `json:"dropped,omitempty"`
}

// HeaderSection is the name a conflict in the block before the first `## `
// heading is reported under.
const HeaderSection = "header"

// MergeReturned merges the executor's returned copy into the workspace doc, both
// descended from base, section by section:
//
//   - the header (everything before the first `## ` line) line by line: each
//     line from the side that changed it, the `Status:` line from the returned
//     copy whenever it changed it;
//   - a `## ` section changed on one side only comes from that side; unchanged,
//     or changed identically, it stays; added or deleted counts as changed;
//   - `## Acceptance Criteria` changed on both sides is merged per criterion:
//     labels, order and prose from the workspace, a tick from the returned copy
//     where it moved it; a criterion only the returned copy carries is dropped
//     and listed in Dropped;
//   - any other section changed on both sides differently is a conflict.
//
// Sections are keyed by heading text and occurrence, so a repeated heading is
// matched to its own counterpart; a `## ` line inside a fenced block is content,
// never a heading. A workspace equal to base returns the returned text verbatim
// (MergeClean). Pure; unit-tested.
func MergeReturned(base, workspace, returned string) (out string, res MergeResult) {
	if workspace == base {
		return returned, MergeResult{Outcome: MergeClean}
	}
	b, w, r := splitDoc(base), splitDoc(workspace), splitDoc(returned)
	res.Outcome = MergeMerged

	header, ok := mergeHeader(b.header, w.header, r.header)
	if !ok {
		res.Conflicts = append(res.Conflicts, HeaderSection)
	}

	bm, wm, rm := b.byKey(), w.byKey(), r.byKey()
	kept := map[string]string{}
	for _, key := range unionKeys(w, r, b) {
		bs, inB := bm[key]
		ws, inW := wm[key]
		rs, inR := rm[key]
		text, present, conflict := "", false, false
		switch {
		case inW == inR && ws.text == rs.text:
			text, present = ws.text, inW
		case !inB:
			switch {
			case !inR:
				text, present = ws.text, true
			case !inW:
				text, present = rs.text, true
			default:
				conflict = true
			}
		case inW && ws.text == bs.text:
			text, present = rs.text, inR
		case inR && rs.text == bs.text:
			text, present = ws.text, inW
		case inW && inR && strings.EqualFold(ws.title, criteriaSection):
			var dropped []string
			text, dropped = mergeCriteria(bs.text, ws.text, rs.text)
			present = true
			res.Dropped = append(res.Dropped, dropped...)
		default:
			conflict = true
		}
		if conflict {
			title := ws.title
			if !inW {
				title = rs.title
			}
			res.Conflicts = append(res.Conflicts, title)
			continue
		}
		if present {
			kept[key] = text
		}
	}
	if len(res.Conflicts) > 0 {
		return "", MergeResult{Outcome: MergeConflict, Conflicts: res.Conflicts}
	}
	return joinParts(header, orderKeys(w, r, kept), kept), res
}

// docSection is one `## ` section: its heading line and everything up to the
// next `## ` line outside a fence.
type docSection struct {
	key   string // normalized title + occurrence
	title string // the heading's text as written
	text  string
}

// splitDocResult is a doc cut into its header and sections, in order.
type splitDocResult struct {
	header   string
	sections []docSection
}

func (d splitDocResult) byKey() map[string]docSection {
	m := make(map[string]docSection, len(d.sections))
	for _, s := range d.sections {
		m[s.key] = s
	}
	return m
}

// splitDoc cuts doc at every level-2 heading outside a fenced block. Each part
// keeps its own line endings, so joining the parts gives doc back.
func splitDoc(doc string) splitDocResult {
	lines := strings.SplitAfter(doc, "\n")
	starts := map[int]string{}
	forEachLineOutsideFences(doc, func(i int, line string) {
		if level, title, ok := atxHeading(line); ok && level == 2 {
			starts[i] = title
		}
	})
	var out splitDocResult
	seen := map[string]int{}
	var cur *docSection
	var b strings.Builder
	flush := func() {
		if cur == nil {
			out.header = b.String()
		} else {
			cur.text = b.String()
			out.sections = append(out.sections, *cur)
		}
		b.Reset()
	}
	for i, line := range lines {
		if title, ok := starts[i]; ok {
			flush()
			norm := strings.ToLower(normalizeCriterion(title))
			n := seen[norm]
			seen[norm] = n + 1
			cur = &docSection{key: norm + "\x00" + strconv.Itoa(n), title: title}
		}
		b.WriteString(line)
	}
	flush()
	return out
}

// unionKeys are every section key of the three docs: the workspace's in order,
// then the returned copy's, then base's.
func unionKeys(docs ...splitDocResult) []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range docs {
		for _, s := range d.sections {
			if !seen[s.key] {
				seen[s.key] = true
				out = append(out, s.key)
			}
		}
	}
	return out
}

// orderKeys orders the kept sections: the workspace's order, and every section
// only the returned copy has right after the section that precedes it there
// (first when nothing kept precedes it).
func orderKeys(w, r splitDocResult, kept map[string]string) []string {
	var order []string
	inOrder := map[string]bool{}
	for _, s := range w.sections {
		if _, ok := kept[s.key]; ok {
			order = append(order, s.key)
			inOrder[s.key] = true
		}
	}
	prev := ""
	for _, s := range r.sections {
		if _, ok := kept[s.key]; ok && !inOrder[s.key] {
			at := 0
			if prev != "" {
				for i, k := range order {
					if k == prev {
						at = i + 1
						break
					}
				}
			}
			order = append(order[:at], append([]string{s.key}, order[at:]...)...)
			inOrder[s.key] = true
		}
		if inOrder[s.key] {
			prev = s.key
		}
	}
	return order
}

// joinParts concatenates the header and the sections in order, making sure every
// part but the last ends its line — a section that closed one doc may land in
// the middle of the merged one.
func joinParts(header string, order []string, kept map[string]string) string {
	parts := make([]string, 0, len(order)+1)
	if header != "" {
		parts = append(parts, header)
	}
	for _, k := range order {
		parts = append(parts, kept[k])
	}
	var b strings.Builder
	for i, p := range parts {
		b.WriteString(p)
		if i < len(parts)-1 && !strings.HasSuffix(p, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// isStatusLine reports whether line is the header's `Status:` row (plain or
// bold).
func isStatusLine(line string) bool {
	t := strings.ToLower(strings.TrimLeft(line, " *"))
	return strings.HasPrefix(t, "status:") || strings.HasPrefix(t, "status**:")
}

// withoutStatus splits a header into its lines without the Status row, the
// Status row ("" when there is none) and its index.
func withoutStatus(header string) (lines []string, status string, at int) {
	at = -1
	for i, l := range strings.SplitAfter(header, "\n") {
		if l == "" {
			continue
		}
		if at < 0 && isStatusLine(l) {
			status, at = l, i
			continue
		}
		lines = append(lines, l)
	}
	return lines, status, at
}

// mergeHeader merges the block before the first `## ` heading line by line
// (MergeReturned). false is a conflict: both sides changed one line
// differently, or changed lines where they no longer line up.
func mergeHeader(b, w, r string) (string, bool) {
	switch {
	case w == b || w == r:
		return r, true
	case r == b:
		return w, true
	}
	bl, bs, _ := withoutStatus(b)
	wl, ws, wAt := withoutStatus(w)
	rl, rs, rAt := withoutStatus(r)
	status, at := ws, wAt
	if rs != bs {
		status = rs
		if at < 0 {
			at = rAt
		}
	}
	var lines []string
	switch {
	case equalLines(wl, bl) || equalLines(wl, rl):
		lines = rl
	case equalLines(rl, bl):
		lines = wl
	case len(bl) == len(wl) && len(bl) == len(rl):
		lines = make([]string, len(bl))
		for i := range bl {
			switch {
			case wl[i] == bl[i] || wl[i] == rl[i]:
				lines[i] = rl[i]
			case rl[i] == bl[i]:
				lines[i] = wl[i]
			default:
				return "", false
			}
		}
	default:
		return "", false
	}
	if status != "" {
		if at < 0 || at > len(lines) {
			at = len(lines)
		}
		if !strings.HasSuffix(status, "\n") {
			status += "\n"
		}
		lines = append(lines[:at:at], append([]string{status}, lines[at:]...)...)
	}
	return strings.Join(lines, ""), true
}

func equalLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// criterionKey is a criterion's match key: class marker and normalized label.
func criterionKey(c Criterion) string { return c.Class + "\x00" + normalizeCriterion(c.Label) }

// mergeCriteria merges an `## Acceptance Criteria` section both sides changed
// (MergeReturned): the workspace's section with each criterion's tick taken
// from the returned copy where the returned copy moved it away from base.
//
// A workspace criterion finds its base counterpart by label, else — an
// operator's rewording — by position among the unmatched ones; it finds its
// returned counterpart by its base label, else by its own. A criterion with no
// counterpart stays as the workspace writes it. Returned criteria neither base
// nor the workspace knows are dropped, and returned.
func mergeCriteria(b, w, r string) (string, []string) {
	bc, wc, rc := ListCriteria(b), ListCriteria(w), ListCriteria(r)

	baseOf := make([]int, len(wc)) // workspace index → base index, -1 none
	usedB := make([]bool, len(bc))
	for i, c := range wc {
		baseOf[i] = -1
		for j, x := range bc {
			if !usedB[j] && criterionKey(x) == criterionKey(c) {
				baseOf[i], usedB[j] = j, true
				break
			}
		}
	}
	for i := range wc {
		if baseOf[i] < 0 && i < len(bc) && !usedB[i] {
			baseOf[i], usedB[i] = i, true
		}
	}

	usedR := make([]bool, len(rc))
	findR := func(key string) int {
		for j, x := range rc {
			if !usedR[j] && criterionKey(x) == key {
				return j
			}
		}
		return -1
	}
	lines := strings.Split(w, "\n")
	for i, c := range wc {
		if baseOf[i] < 0 {
			if j := findR(criterionKey(c)); j >= 0 {
				usedR[j] = true
			}
			continue
		}
		base := bc[baseOf[i]]
		j := findR(criterionKey(base))
		if j < 0 {
			j = findR(criterionKey(c))
		}
		if j < 0 {
			continue
		}
		usedR[j] = true
		if rc[j].Done != base.Done && rc[j].Done != c.Done {
			lines[c.Line] = withState(lines[c.Line], rc[j].Done)
		}
	}

	known := map[string]bool{}
	for _, c := range bc {
		known[criterionKey(c)] = true
	}
	for _, c := range wc {
		known[criterionKey(c)] = true
	}
	var dropped []string
	for j, c := range rc {
		if !usedR[j] && !known[criterionKey(c)] {
			dropped = append(dropped, sectionCriterion{Criterion: c}.display())
		}
	}
	return strings.Join(lines, "\n"), dropped
}

// ApplyReturnedTicks is workspace with every criterion the returned copy ticked
// ticked too, where the label (class marker included) matches — a keep-workspace
// answer to a doc conflict keeps the workspace's text and still credits the
// run's ticks. Nothing is unticked, and a label the workspace does not carry is
// ignored. Pure; unit-tested.
func ApplyReturnedTicks(workspace, returned string) string {
	ticked := map[string]int{}
	for _, c := range ListCriteria(returned) {
		if c.Done {
			ticked[criterionKey(c)]++
		}
	}
	if len(ticked) == 0 {
		return workspace
	}
	lines := strings.Split(workspace, "\n")
	for _, c := range ListCriteria(workspace) {
		k := criterionKey(c)
		if ticked[k] == 0 {
			continue
		}
		ticked[k]--
		if !c.Done {
			lines[c.Line] = withState(lines[c.Line], true)
		}
	}
	return strings.Join(lines, "\n")
}
