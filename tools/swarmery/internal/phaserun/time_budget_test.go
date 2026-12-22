package phaserun

import (
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/workaround"
)

// Every review and the test-writer are killed at a hard timeout, so each prompt
// names it; a prompt built without one says nothing about time.
func TestPromptsNameTheirTimeBudget(t *testing.T) {
	for _, tc := range []struct {
		site   string
		render func(budget time.Duration) string
	}{
		{"phase review", func(b time.Duration) string {
			return reviewPromptAt(quality.Off, "", "Phase 1", "# doc", "DIFF: none", "", 7777, 1, b, workaround.PhaseHits{}, "")
		}},
		{"round 2 review", func(b time.Duration) string { return round2Prompt("", "Phase 1", round2Brief{}, 7777, 2, b) }},
		{"plan review", func(b time.Duration) string { return planReviewPrompt("Plan", "", "", "", 7777, b) }},
		{"test-writer", func(b time.Duration) string { return testWriterPrompt("Phase 1", "BRIEF", 7777, b, "") }},
	} {
		// Rounded down: the prompt never promises more time than the run has.
		if p := tc.render(15*time.Minute + 59*time.Second); strings.Count(p, "TIME BUDGET: 15 minutes") != 1 {
			t.Errorf("%s: the prompt does not name its 15-minute budget once", tc.site)
		}
		for _, none := range []time.Duration{0, 30 * time.Second} {
			if p := tc.render(none); strings.Contains(p, "TIME BUDGET") {
				t.Errorf("%s: a budget of %s must render no budget line", tc.site, none)
			}
		}
	}
}
