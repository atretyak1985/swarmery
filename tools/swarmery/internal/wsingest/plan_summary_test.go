package wsingest

import "testing"

func TestNamesPlanSummary(t *testing.T) {
	const own = "`specs/090-demo/SUMMARY.md`"
	cases := []struct {
		name, doc string
		want      bool
	}{
		{"listed in the files section", "# P\n\n## Files to Create / Files to Modify\n\n- Create " + own + ".\n", true},
		{"another plan's summary", "# P\n\n## Files to Create\n\n- Create `specs/091-other/SUMMARY.md`.\n", false},
		{"only mentioned in prose", "# P\n\n## Notes\n\nDo not edit " + own + ".\n\n## Files to Modify\n\n- `pkg/a.go`\n", false},
		{"only in the completion report", "# P\n\n## Completion Report\n\nI wrote " + own + ".\n", false},
		{"no files section", "# P\n", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := NamesPlanSummary(c.doc, "090-demo"); got != c.want {
				t.Errorf("NamesPlanSummary = %v, want %v", got, c.want)
			}
		})
	}
}
