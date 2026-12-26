package planrun

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

func phaseIDBySeq(t *testing.T, db *sql.DB, taskID int64, seq int) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT id FROM epic_phases WHERE workspace_task_id=? AND seq=?`, taskID, seq).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// startOnlyPhase2 runs phase 2 alone; every spawn leaves doc2 as the phase doc
// and ends with PLAN DONE.
func startOnlyPhase2(t *testing.T, db *sql.DB, taskID int64, planDir, doc2 string) *stubRunner {
	t.Helper()
	r := &stubRunner{}
	r.runFn = func(spec RunSpec) (*Run, error) {
		mustWrite(t, filepath.Join(planDir, "phase-2-ui.md"), doc2)
		seedTranscript(t, db, spec.SessionUUID, "Phase 2 is accepted.\n\nPLAN DONE")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.StartWith(taskID, "", "", StartOptions{OnlyPhaseID: phaseIDBySeq(t, db, taskID, 2)}); err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	return r
}

// A one-phase run was resumed twice over the open criteria of phases it is told
// never to touch, and the plan stayed "running" meanwhile.
func TestPlanSettle_OnePhaseRunIsMeasuredOnThatPhase(t *testing.T) {
	cases := []struct {
		name, doc2, index string
		wantState         string
		wantSpawns        int
	}{
		{name: "its criteria are ticked", doc2: "- [x] c\n", wantState: "done", wantSpawns: 1},
		{
			name:      "landed, only the operator's criteria are open",
			doc2:      "- [x] c\n- [ ] [MANUAL] try it\n- [ ] [LAND] PR merged\n",
			index:     `UPDATE epic_phases SET landing_state='merged' WHERE seq=2`,
			wantState: "done", wantSpawns: 1,
		},
		{
			name:      "PR open, the ticks are on the run branch only",
			doc2:      "- [ ] c\n- [ ] [LAND] PR merged\n",
			index:     `UPDATE epic_phases SET checkboxes_done=1, checkboxes_total=2, criteria_land_open=1, landing_state='pr_open' WHERE seq=2`,
			wantState: "done", wantSpawns: 1,
		},
		{
			name:      "work left in the phase",
			doc2:      "- [ ] c\n",
			wantState: "partial", wantSpawns: 1 + runcore.MaxContinuations,
		},
		{
			name:      "ticked but never landed",
			doc2:      "- [x] c\n- [ ] [LAND] PR merged\n",
			wantState: "partial", wantSpawns: 1 + runcore.MaxContinuations,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, taskID, planDir := fixture(t)
			if c.index != "" {
				mustExec(t, db, c.index)
			}
			r := startOnlyPhase2(t, db, taskID, planDir, "# Phase 2 — UI\n\n"+c.doc2)
			if state, runErr := planRunState(t, db, taskID); state != c.wantState {
				t.Errorf("run_state = %q (%s), want %q", state, runErr.String, c.wantState)
			}
			if n := r.specCount(); n != c.wantSpawns {
				t.Errorf("spawned %d times, want %d", n, c.wantSpawns)
			}
			if p := r.lastSpec().Prompt; r.specCount() > 1 && strings.Contains(p, "phase 1 — ") {
				t.Errorf("the continuation names another phase's criteria:\n%s", p)
			}
		})
	}
}

// A whole-plan run still owes every phase, but never the operator's criteria.
func TestPlanSettle_WholePlanLeavesManualCriteriaToTheOperator(t *testing.T) {
	db, taskID, planDir := fixture(t)
	r := &stubRunner{}
	r.runFn = func(spec RunSpec) (*Run, error) {
		finishAllPhases(t, planDir)
		mustWrite(t, filepath.Join(planDir, "phase-2-ui.md"), "# Phase 2 — UI\n\n- [x] c\n- [ ] [MANUAL] try it\n- [ ] [LAND] PR merged\n")
		seedTranscript(t, db, spec.SessionUUID, "PLAN DONE")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(taskID, "", "inline"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if state, _ := planRunState(t, db, taskID); state != "done" {
		t.Errorf("run_state = %q, want done", state)
	}
	if n := r.specCount(); n != 1 {
		t.Errorf("spawned %d times, want 1", n)
	}
}
