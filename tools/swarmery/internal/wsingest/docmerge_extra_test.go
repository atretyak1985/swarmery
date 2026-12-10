package wsingest

import "testing"

// keep-workspace credits the run's ticks where the label matches, never unticks,
// and ignores a label the workspace does not carry.
func TestApplyReturnedTicks(t *testing.T) {
	ws := "## Acceptance Criteria\n\n- [ ] a\n- [x] b\n- [ ] c, reworded\n- [ ] [LAND] merged\n"
	returned := "## Acceptance Criteria\n\n- [x] a\n- [ ] b\n- [x] c\n- [x] d\n- [ ] [LAND] merged\n"
	want := "## Acceptance Criteria\n\n- [x] a\n- [x] b\n- [ ] c, reworded\n- [ ] [LAND] merged\n"
	if got := ApplyReturnedTicks(ws, returned); got != want {
		t.Errorf("ApplyReturnedTicks =\n%s\nwant\n%s", got, want)
	}
	if got := ApplyReturnedTicks(ws, "no criteria"); got != ws {
		t.Errorf("no returned ticks changed the doc:\n%s", got)
	}
}
