package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// A doc-conflict decision rides on the phase card with its two labelled answers
// and no paths, and is answered through the per-phase decision endpoint: an
// option it does not offer is refused, keep-workspace keeps the doc, applies the
// returned copy's ticks and records who answered.
func TestDocConflictDecisionCardAndAnswer(t *testing.T) {
	srv, db := needsYouServerDB(t)
	taskID, phaseID, _ := decisionPlans(t, db)
	dir := t.TempDir()
	doc := filepath.Join(dir, "phase-1.md")
	const ws = "# Phase 1\nStatus: Pending\n\n## Goal\n\noperator\n\n## Acceptance Criteria\n\n- [ ] a\n\n## Decisions\n"
	if err := os.WriteFile(doc, []byte(ws), 0o644); err != nil {
		t.Fatal(err)
	}
	returned := filepath.Join(dir, "phase-returned.md")
	if err := os.WriteFile(returned, []byte(strings.Replace(strings.Replace(ws, "operator", "executor", 1), "- [ ] a", "- [x] a", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET doc_path = ? WHERE id = ?`, doc, phaseID); err != nil {
		t.Fatal(err)
	}
	guard, _ := json.Marshal(map[string]any{"docConflict": true, "sections": []string{"Goal"}, "returned": returned})
	d, created, err := store.UpsertDocConflictDecision(db, taskID, phaseID, "Goal changed on both sides",
		phaserun.DocConflictOptions, string(guard), time.Now().UTC().Format(time.RFC3339))
	if err != nil || !created {
		t.Fatalf("seed doc-conflict decision: %v (created %v)", err, created)
	}

	dec := (&Handler{DB: db}).phaseGuardDecisions(taskID)[phaseID]
	if dec == nil || dec.DecisionID != d.DecisionID {
		t.Fatalf("decision card = %+v", dec)
	}
	if len(dec.Options) != 2 || dec.Options[0].ID != phaserun.DocConflictOptionTakeRun ||
		dec.Options[1].ID != phaserun.DocConflictOptionKeepWorkspace || dec.Options[0].Label == dec.Options[0].ID {
		t.Errorf("options = %+v, want labelled take-run and keep-workspace", dec.Options)
	}
	if len(dec.Paths) != 0 || len(dec.Flags) != 0 {
		t.Errorf("a doc-conflict decision carries paths %v / flags %v", dec.Paths, dec.Flags)
	}

	url := srv.URL + "/api/epics/" + strconv.FormatInt(taskID, 10) + "/phases/" + strconv.FormatInt(phaseID, 10) +
		"/decisions/" + d.DecisionID
	post := func(body string) (int, string) {
		t.Helper()
		resp, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if c, _ := post(`{"option":"allow-add-to-scope"}`); c != http.StatusBadRequest {
		t.Errorf("a guard option on a doc-conflict decision: %d, want 400", c)
	}
	c, body := post(`{"option":"keep-workspace"}`)
	if c != http.StatusOK {
		t.Fatalf("keep-workspace: %d %s", c, body)
	}
	var decided store.Decision
	if err := json.Unmarshal([]byte(body), &decided); err != nil || decided.Status != store.DecisionDecided ||
		!strings.Contains(decided.Answer, "keep-workspace") || !strings.Contains(decided.Answer, "operator") {
		t.Errorf("decided = %+v (%v)", decided, err)
	}
	b, _ := os.ReadFile(doc)
	got := string(b)
	if !strings.Contains(got, "operator") || strings.Contains(got, "executor") || !strings.Contains(got, "- [x] a") ||
		!strings.Contains(got, "**"+d.DecisionID+"**") {
		t.Errorf("keep-workspace doc:\n%s", got)
	}
	if c, _ := post(`{"option":"take-run"}`); c != http.StatusConflict {
		t.Errorf("second answer: %d, want 409", c)
	}
}
