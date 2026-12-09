package planning

import (
	"strings"
	"testing"
)

// PHASE B asks for an `## Out of scope` section in every phase doc and a named
// check in every criterion.
func TestPlanPromptAsksForScopeAndNamedChecks(t *testing.T) {
	got := BuildPrompt("idea", "/ws")
	b := strings.Index(got, "PHASE B — PLAN (")
	if b < 0 {
		t.Fatal("prompt lacks PHASE B")
	}
	for _, want := range []string{
		"an `## Out of scope` section right after `## Goal`: what the phase must not touch, one line each",
		"Every acceptance criterion names its check: a command, a file, a number or an exact string.",
	} {
		if i := strings.Index(got, want); i < b {
			t.Errorf("PHASE B lacks %q", want)
		}
	}
}
