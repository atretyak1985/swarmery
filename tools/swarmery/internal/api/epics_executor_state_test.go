package api

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
)

func strp(s string) *string { return &s }

func TestExecutorState(t *testing.T) {
	cases := []struct {
		name        string
		phase       epicPhaseDTO
		planRunning bool
		want        string // "" = nil
	}{
		{"plan run on an in-progress doc", epicPhaseDTO{DocStatus: strp("in_progress")}, true, "running"},
		{"in progress with no plan run is not live", epicPhaseDTO{DocStatus: strp("in_progress")}, false, ""},
		{"doc says blocked", epicPhaseDTO{DocStatus: strp("blocked")}, false, "blocked"},
		{"blocked while the plan runs", epicPhaseDTO{DocStatus: strp("blocked")}, true, "blocked"},
		{"pending doc", epicPhaseDTO{DocStatus: strp("pending")}, true, ""},
		{"no marker", epicPhaseDTO{}, true, ""},
		{"own phase run wins", epicPhaseDTO{DocStatus: strp("in_progress"), RunState: "running"}, true, ""},
		{"complete phase ignores a stale marker",
			epicPhaseDTO{DocStatus: strp("blocked"), CompletionState: phasegate.StateComplete}, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := executorState(c.phase, c.planRunning)
			gotS := ""
			if got != nil {
				gotS = *got
			}
			if gotS != c.want {
				t.Errorf("executorState = %q, want %q", gotS, c.want)
			}
		})
	}
}

func TestApplyExecutorState(t *testing.T) {
	phases := []epicPhaseDTO{
		{Seq: 1, DocStatus: strp("in_progress")},
		{Seq: 2, DocStatus: strp("pending")},
	}
	applyExecutorState(phases, &planRunDTO{RunState: "running"})
	if phases[0].ExecutorState == nil || *phases[0].ExecutorState != "running" {
		t.Fatalf("phase 1 = %v, want running", phases[0].ExecutorState)
	}
	if phases[1].ExecutorState != nil {
		t.Fatalf("phase 2 = %v, want nil", *phases[1].ExecutorState)
	}
	applyExecutorState(phases, nil)
	if phases[0].ExecutorState != nil {
		t.Fatalf("no plan run: phase 1 = %v, want nil", *phases[0].ExecutorState)
	}
}
