package phasestate

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
)

// raise-quality carries its label and drops the run branch, on a review
// decision and on a test-first one alike; the other options are unchanged.
func TestDecisionOptionsRaiseQuality(t *testing.T) {
	for _, c := range []struct {
		name, source, opts, guard string
	}{
		{"review", DecisionSourceReview, `["repeat-review","accept-as-is","raise-quality"]`, `{}`},
		{"test-first", DecisionSourceStop, `["relaunch","accept","tdd-off","raise-quality"]`, `{"tdd":true,"class":"history"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := decisionOptions(c.source, c.opts, c.guard)
			if len(got) == 0 {
				t.Fatal("no options")
			}
			last := got[len(got)-1]
			if last.ID != phaserun.QualityOptionRaise || last.Label != phaserun.QualityLabelRaise || last.Consequence != ConsequenceDropsBranch {
				t.Errorf("raise-quality option = %+v", last)
			}
			if got[0].Label != "" {
				t.Errorf("first option gained a label: %+v", got[0])
			}
		})
	}
}
