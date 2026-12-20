package planrun

// SC-6 (plan 099): on a plan whose autopilot switch is on, the landing poller —
// the daemon — merges a phase whose gates are all green. The orchestrator's
// prompt must say so, must stop telling it that a human merges, and must still
// forbid the orchestrator itself to merge anything.

import (
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// SC-6: the autopilot note tells the orchestrator that the daemon merges a
// green phase, and that the orchestrator itself still never merges.
func TestAutopilotNote_SaysTheDaemonMerges(t *testing.T) {
	note := AutopilotNote(7, "/opt/bin/swarmery")
	if !strings.Contains(note, "the daemon merges") {
		t.Errorf("autopilot note does not say %q:\n%s", "the daemon merges", note)
	}
	if !strings.Contains(strings.ToLower(note), "never merge") {
		t.Errorf("autopilot note no longer forbids the orchestrator to merge:\n%s", note)
	}
	if strings.Contains(note, "A human merges") {
		t.Errorf("autopilot note still says %q:\n%s", "A human merges", note)
	}
}

// SC-6: the orchestrate prompt itself no longer says that a human merges; it
// still forbids the orchestrator to merge a change request.
func TestAutopilotNote_OrchestratePromptNoLongerSaysAHumanMerges(t *testing.T) {
	phases := []Phase{{ID: 41, Seq: 1, Name: "Contract", DocPath: "/ws/plan/phase-1.md", Total: 2}}
	p := BuildOrchestratePrompt(7, "/ws/plan", "# Readme", phases, "/opt/bin/swarmery", runcore.Budget{})
	if strings.Contains(p, "A human merges") {
		t.Errorf("orchestrate prompt still says %q", "A human merges")
	}
	if !strings.Contains(p, "NEVER merge") {
		t.Errorf("orchestrate prompt no longer forbids the orchestrator to merge")
	}
}

// SC-6: the prompt an orchestrated run of an autopilot plan actually starts
// with says the daemon merges, and nowhere that a human does.
func TestAutopilotNote_InTheOrchestratorPromptOfAnAutopilotPlan(t *testing.T) {
	db, taskID, _ := fixture(t)
	if err := store.SetPlanAutopilot(db, taskID, true, "2026-12-20T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{})
	s.SwarmeryBin = "/opt/bin/swarmery"

	if _, err := s.Start(taskID, "", "orchestrate"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	prompt := r.firstSpec().Prompt
	if !strings.Contains(prompt, "AUTOPILOT IS ON") {
		t.Fatalf("the orchestrator of an autopilot plan was not given the autopilot note:\n%s", prompt)
	}
	if !strings.Contains(prompt, "the daemon merges") {
		t.Errorf("the orchestrator prompt does not say %q", "the daemon merges")
	}
	if strings.Contains(prompt, "A human merges") {
		t.Errorf("the orchestrator prompt still says %q", "A human merges")
	}
}
