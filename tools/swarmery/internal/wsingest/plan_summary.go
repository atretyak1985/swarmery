package wsingest

import (
	"path"
	"strings"
)

// NamesPlanSummary reports whether a phase doc lists its plan's closing summary,
// specs/<planID>/SUMMARY.md, as its own work (ownWorkPaths: the "## Files …"
// sections and the prior forecast). The plan's last phase may always write it;
// this is how an earlier one does, when only an optional phase follows it. Read
// it from the plan's copy of the doc, never the run's, so a run cannot grant
// itself the file. Pure; unit-tested.
func NamesPlanSummary(doc, planID string) bool {
	want := path.Join("specs", planID, "SUMMARY.md")
	for _, p := range ownWorkPaths(doc) {
		if strings.EqualFold(path.Clean(p), want) {
			return true
		}
	}
	return false
}
