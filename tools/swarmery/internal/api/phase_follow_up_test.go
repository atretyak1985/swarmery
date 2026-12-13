package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func phaseFollowUpURL(srv *httptest.Server, taskID, phaseID int64) string {
	return srv.URL + "/api/epics/" + i64(taskID) + "/phases/" + i64(phaseID) + "/follow-up"
}

// followUpFixture is epicFixture's plan plus a README phase-sequencing table
// and a merged, FAIL-verdict phase 1 — the bloomblum 12.12.2026 shape (its PR
// merged while verify was still in flight, and the grade that landed after was
// FAIL).
func followUpFixture(t *testing.T) (srv *httptest.Server, db *sql.DB, taskID, phaseID int64, planDir string) {
	t.Helper()
	srv, db, taskID, planDir = epicFixture(t)
	readme := "# My Epic\n\n## Phases\n\n" +
		"| # | Phase | Doc | Depends on |\n" +
		"|---|-------|-----|------------|\n" +
		"| 1 | Schema | `phase-1-schema.md` | — |\n" +
		"| 2 | UI | `phase-2-ui.md` | 1 |\n\nCritical path: 1 → 2.\n"
	if err := os.WriteFile(filepath.Join(planDir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	p1, _ := fixturePhaseIDs(t, db, taskID)
	if _, err := db.Exec(`UPDATE epic_phases SET landing_state='merged', verify_mode='normal', verify_verdict='fail',
		checkboxes_done = checkboxes_total WHERE id = ?`, p1); err != nil {
		t.Fatal(err)
	}
	return srv, db, taskID, p1, planDir
}

// TestPhaseFollowUp_200_CreatesPhaseAndReleasesSource: the endpoint creates the
// new phase doc from the named criteria, and the source phase's own verdict
// flips to superseded-by-follow-up (so its dependents' gate releases).
func TestPhaseFollowUp_200_CreatesPhaseAndReleasesSource(t *testing.T) {
	srv, db, taskID, p1, planDir := followUpFixture(t)

	resp := postPhaseBody(t, phaseFollowUpURL(srv, taskID, p1),
		`{"criteria":[1],"reason":"verify came back FAIL after the merge"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		Seq     int      `json:"seq"`
		DocName string   `json:"docName"`
		DocPath string   `json:"docPath"`
		Moved   []string `json:"moved"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Seq != 3 || len(body.Moved) != 1 || body.Moved[0] != "b" {
		t.Fatalf("body = %+v, want seq 3 moving criterion \"b\"", body)
	}
	if _, err := os.Stat(filepath.Join(planDir, body.DocName)); err != nil {
		t.Fatalf("new doc not written: %v", err)
	}

	var verdict, docStatus string
	if err := db.QueryRow(`SELECT verify_verdict, doc_status FROM epic_phases WHERE id = ?`, p1).
		Scan(&verdict, &docStatus); err != nil {
		t.Fatal(err)
	}
	if verdict != "superseded-by-follow-up" || docStatus != "done" {
		t.Errorf("source row = verdict=%q doc_status=%q, want superseded-by-follow-up/done", verdict, docStatus)
	}
}

// TestPhaseFollowUp_400_UnknownIndex: an index past the doc's criteria list is
// a 400, and nothing is written.
func TestPhaseFollowUp_400_UnknownIndex(t *testing.T) {
	srv, _, taskID, p1, planDir := followUpFixture(t)
	before, err := os.ReadDir(planDir)
	if err != nil {
		t.Fatal(err)
	}

	resp := postPhaseBody(t, phaseFollowUpURL(srv, taskID, p1), `{"criteria":[9],"reason":"oops"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	after, err := os.ReadDir(planDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("a refused follow-up still wrote a file: before %d, after %d", len(before), len(after))
	}
}

// TestPhaseFollowUp_400_NoCriteria: an empty criteria list is a 400.
func TestPhaseFollowUp_400_NoCriteria(t *testing.T) {
	srv, _, taskID, p1, _ := followUpFixture(t)
	resp := postPhaseBody(t, phaseFollowUpURL(srv, taskID, p1), `{"criteria":[],"reason":"oops"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

// TestPhaseFollowUp_404_UnknownPhase: a phase of another epic (or none) is 404.
func TestPhaseFollowUp_404_UnknownPhase(t *testing.T) {
	srv, _, taskID, _, _ := followUpFixture(t)
	resp := postPhaseBody(t, phaseFollowUpURL(srv, taskID, 404), `{"criteria":[0]}`)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}
