package verify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// phaseReqWithInputs is phaseReq carrying the doc half phaserun fills in.
func phaseReqWithInputs(phaseID, epicID int64) runcore.PhaseVerifyRequest {
	req := phaseReq(phaseID, epicID, "normal")
	req.Inputs = runcore.GraderInputs{
		V: runcore.GraderInputsVersion, Grader: runcore.GraderVerify,
		DocStripped: []string{"completion-report"}, DocSHA256: "docsha",
		Hints: []string{runcore.HintFocusHint},
	}
	return req
}

// runInputs reads inputs_json of every verification_runs row, oldest first.
func runInputs(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT inputs_json FROM verification_runs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// A phase whose verifier started records what it was shown: phaserun's doc half
// completed with the model, the diff base and the prompt's sha256.
func TestVerifyPhase_RecordsGraderInputs(t *testing.T) {
	db := testDB(t)
	runner := &stubRunner{out: "VERDICT: PASS"}
	s := newTestService(t, db, runner, stubTrees{hash: "phasetree"})
	phaseID, epicID := insertPhase(t, db, "normal")

	if err := s.VerifyPhase(context.Background(), phaseReqWithInputs(phaseID, epicID)); err != nil {
		t.Fatalf("VerifyPhase: %v", err)
	}
	rows := runInputs(t, db)
	if len(rows) != 1 {
		t.Fatalf("%d run rows", len(rows))
	}
	t.Logf("verify inputs_json: %s", rows[0])
	var g runcore.GraderInputs
	if err := json.Unmarshal([]byte(rows[0]), &g); err != nil {
		t.Fatalf("inputs_json %q: %v", rows[0], err)
	}
	want := runcore.GraderInputs{
		V: 1, Grader: "verify",
		DocStripped: []string{"completion-report"}, DocSHA256: "docsha",
		DiffBase:     "phasebase00",
		Hints:        []string{runcore.HintFocusHint},
		Model:        DefaultModel,
		PromptSHA256: runcore.SHA256Hex(runner.lastPrompt()),
		// No measured suites: the budget formula's 10m, above the harness floor.
		BudgetSec: 600,
	}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("inputs = %+v\nwant     %+v", g, want)
	}
}

// A cache hit spawns nothing, and a run refused before the verifier started
// (an unreadable tree, a diff over the bound) shows nothing: both keep '{}'.
func TestVerifyPhase_NoVerifierNoInputs(t *testing.T) {
	t.Run("cache hit", func(t *testing.T) {
		db := testDB(t)
		s := newTestService(t, db, &stubRunner{out: "VERDICT: PASS"}, stubTrees{hash: "sametree"})
		phaseID, epicID := insertPhase(t, db, "normal")
		for i := 0; i < 2; i++ {
			if err := s.VerifyPhase(context.Background(), phaseReqWithInputs(phaseID, epicID)); err != nil {
				t.Fatalf("VerifyPhase %d: %v", i, err)
			}
		}
		var cache string
		if err := db.QueryRow(`SELECT inputs_json FROM verification_runs WHERE detail='cache'`).Scan(&cache); err != nil {
			t.Fatalf("cache row: %v", err)
		}
		if cache != "{}" {
			t.Errorf("cache row inputs_json = %s, want {}", cache)
		}
	})
	t.Run("tree unreadable", func(t *testing.T) {
		db := testDB(t)
		runner := &stubRunner{out: "VERDICT: PASS"}
		s := newTestService(t, db, runner, stubTrees{err: errors.New("gone")})
		phaseID, epicID := insertPhase(t, db, "normal")
		if err := s.VerifyPhase(context.Background(), phaseReqWithInputs(phaseID, epicID)); err != nil {
			t.Fatalf("VerifyPhase: %v", err)
		}
		if v, _ := phaseVerdict(t, db, phaseID); v != string(VerdictInconclusive) {
			t.Fatalf("verdict = %q, want inconclusive", v)
		}
		if rows := runInputs(t, db); len(rows) != 1 || rows[0] != "{}" || runner.count() != 0 {
			t.Errorf("inputs rows = %v (spawns %d), want one {} and no spawn", rows, runner.count())
		}
	})
	t.Run("diff over the bound", func(t *testing.T) {
		db := testDB(t)
		runner := &stubRunner{out: "VERDICT: PASS"}
		s := newTestService(t, db, runner, stubTrees{hash: "h", diffFiles: 10_000})
		phaseID, epicID := insertPhase(t, db, "normal")
		s.Cfg.MaxDiffFiles = 5
		if err := s.VerifyPhase(context.Background(), phaseReqWithInputs(phaseID, epicID)); err != nil {
			t.Fatalf("VerifyPhase: %v", err)
		}
		if rows := runInputs(t, db); len(rows) != 1 || rows[0] != "{}" || runner.count() != 0 {
			t.Errorf("inputs rows = %v (spawns %d), want one {} and no spawn", rows, runner.count())
		}
	})
}

// A board card carries no inputs: its row keeps '{}' even though it ran.
func TestVerifyTask_RecordsNoInputs(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{out: "VERDICT: PASS"}, stubTrees{hash: "h"})
	taskID := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), taskID); err != nil {
		t.Fatalf("VerifyTask: %v", err)
	}
	if rows := runInputs(t, db); len(rows) != 1 || rows[0] != "{}" {
		t.Errorf("inputs rows = %v, want one {}", rows)
	}
}
