package planrun

import (
	"errors"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

func TestResumeForDecision(t *testing.T) {
	setup := func(t *testing.T, state, runErr string) (*Service, *stubRunner, int64, int64) {
		t.Helper()
		db, taskID, _ := fixture(t)
		if err := store.SetPlanAutopilot(db, taskID, true, "2026-12-23T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
		mustExec(t, db, `INSERT INTO plan_runs (workspace_task_id, agent, mode, run_state, run_error)
			VALUES (?, 'my-lead', 'orchestrate', ?, NULLIF(?, ''))`, taskID, state, runErr)
		r := &stubRunner{}
		s := newTestService(db, r, &stubWt{})
		phases, err := s.loadPhases(taskID)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range phases {
			if !p.complete() {
				return s, r, taskID, p.ID
			}
		}
		t.Fatal("the fixture has no unfinished phase")
		return nil, nil, 0, 0
	}

	t.Run("after a crashed orchestrator", func(t *testing.T) {
		s, r, taskID, phaseID := setup(t, "failed", "SessionEnd hook failed: Hook cancelled")
		if err := s.ResumeForDecision(taskID, phaseID); err != nil {
			t.Fatalf("ResumeForDecision: %v", err)
		}
		waitFor(t, func() bool { return r.count() > 0 })
		if p := r.firstSpec().Prompt; !strings.Contains(p, "AUTOPILOT IS ON") || !strings.Contains(p, "hand-over") {
			t.Errorf("the resumed orchestrator lacks the autopilot note:\n%s", p)
		}
		_, agent, _, _, _ := planRow(t, s.DB, taskID)
		if agent.String != "my-lead" {
			t.Errorf("agent = %q, want the last run's", agent.String)
		}
	})

	for _, c := range []struct {
		name, state, runErr string
		want                error
	}{
		{"the operator cancelled the last run", "failed", "cancelled", ErrCancelled},
		{"a run is in flight", "running", "", ErrRunning},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, r, taskID, phaseID := setup(t, c.state, c.runErr)
			if err := s.ResumeForDecision(taskID, phaseID); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if r.count() != 0 {
				t.Fatalf("runs = %d, want 0", r.count())
			}
		})
	}
}
