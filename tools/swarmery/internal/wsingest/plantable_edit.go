package wsingest

import (
	"strconv"
	"strings"
)

// The README phase-sequencing table, read and extended by the daemon itself —
// phaserun's split-off answer appends the follow-up phase it creates. The table
// grammar lives here, beside parsePlanTable (and ParsePlanTable, its exported
// reader), so a row the daemon writes is one the next scan reads back the same
// way.

// ParseDocRepo is the repo a phase doc's own header declares (`**Repo:** …`, as
// the scanner reads it — parseDocRepo), "" when it declares none: what a phase
// the daemon derives from this one inherits.
func ParseDocRepo(text string) string { return parseDocRepo(text) }

// AppendPlanTableRow returns readme with row added after the last row of its
// last phase-sequencing table, its cells laid out by that table's header: the
// seq, name, doc (in backticks), depends-on and repo columns filled, every other
// column `—`. A pipe in the name would split the cell, so it is written as `/`.
// ErrNoPlanTable when the README has no table to extend. Pure.
func AppendPlanTableRow(readme string, row PlanPhase) (string, error) {
	lines := strings.Split(readme, "\n")
	var (
		cols     phaseCols
		width    int
		haveHdr  bool
		lastRow  = -1
		lastCols phaseCols
		lastW    int
	)
	// The same walk as parsePlanTable: a header line opens a table block, every
	// table line after it belongs to the block, the first non-table line ends it.
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "|") {
			haveHdr = false
			continue
		}
		cells := tableCells(t)
		if !haveHdr {
			if c, ok := phaseTableCols(cells); ok {
				cols, width, haveHdr = c, len(cells), true
				lastRow, lastCols, lastW = i, cols, width
			}
			continue
		}
		lastRow, lastCols, lastW = i, cols, width
	}
	if lastRow < 0 {
		return readme, ErrNoPlanTable
	}
	cells := make([]string, lastW)
	for i := range cells {
		cells[i] = "—"
	}
	set := func(col int, v string) {
		if col >= 0 && col < len(cells) && strings.TrimSpace(v) != "" {
			cells[col] = v
		}
	}
	set(lastCols.seq, strconv.Itoa(row.Seq))
	set(lastCols.name, strings.ReplaceAll(strings.Join(strings.Fields(row.Name), " "), "|", "/"))
	set(lastCols.doc, "`"+row.Doc+"`")
	deps := make([]string, 0, len(row.DependsOn))
	for _, d := range row.DependsOn {
		deps = append(deps, strconv.Itoa(d))
	}
	set(lastCols.dep, strings.Join(deps, ", "))
	set(lastCols.repo, strings.ReplaceAll(row.Repo, "|", "/"))

	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:lastRow+1]...)
	out = append(out, "| "+strings.Join(cells, " | ")+" |")
	out = append(out, lines[lastRow+1:]...)
	return strings.Join(out, "\n"), nil
}
