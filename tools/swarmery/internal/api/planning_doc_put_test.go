package api

// PUT /api/projects/{id}/planning/doc?path= {content} — the operator fixes a
// file of the staged wizard's plan by hand at a review stop (SC-10). Same
// contract as the epic docs PUT: the old bytes are backed up first, the
// response carries the backup path. The write is only allowed while the wizard
// is stopped for review — a stage that is being written right now belongs to
// the planner.
//
// Every test name carries "Planning" so the phase's `-run 'Planning'` gate
// selects it.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

const tPlanningDocOld = "# Spec\n\nold body\n"

// tPlanningDocFixture seeds a wizard session in `status` whose plan dir holds a
// spec.md, and returns the routes server, db and plan dir.
func tPlanningDocFixture(t *testing.T, status string) (string, *sql.DB, string) {
	t.Helper()
	_, db, _, planDir := epicFixture(t)
	if err := os.WriteFile(filepath.Join(planDir, "spec.md"), []byte(tPlanningDocOld), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO planning_sessions (project_id, session_uuid, status, idea, plan_dir, created_at, updated_at)
		VALUES (1, 'wiz-doc', ?, 'idea', ?, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, status, planDir); err != nil {
		t.Fatal(err)
	}
	srv := epicRoutesServer(t, db)
	return srv.URL + "/api/projects/1/planning/doc?path=", db, planDir
}

func tPutPlanningDoc(t *testing.T, base, rel, content string) (int, []byte) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"content": content})
	req, err := http.NewRequest(http.MethodPut, base+url.QueryEscape(rel), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

// SC-10: in awaiting_review the PUT writes the file and backs up the old bytes.
func TestPlanningDocPut_SC10_WritesWithBackupInAwaitingReview(t *testing.T) {
	base, _, planDir := tPlanningDocFixture(t, "awaiting_review")

	const fixed = "# Spec\n\nfixed by the operator\n"
	code, raw := tPutPlanningDoc(t, base, "spec.md", fixed)
	if code != http.StatusOK {
		t.Fatalf("PUT planning/doc in awaiting_review = %d, want 200; body: %s", code, raw)
	}
	got, err := os.ReadFile(filepath.Join(planDir, "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != fixed {
		t.Errorf("spec.md on disk = %q, want %q", got, fixed)
	}

	var doc planDocResponse
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode response: %v; body: %s", err, raw)
	}
	if doc.Content != fixed {
		t.Errorf("response content = %q, want %q", doc.Content, fixed)
	}
	if doc.Backup == "" {
		t.Fatalf("response names no backup: %s", raw)
	}
	backup, err := os.ReadFile(doc.Backup)
	if err != nil {
		t.Fatalf("backup %q unreadable: %v", doc.Backup, err)
	}
	if string(backup) != tPlanningDocOld {
		t.Errorf("backup holds %q, want the pre-write bytes %q", backup, tPlanningDocOld)
	}
}

// SC-10: a nested .md file of the stage (contracts/…) is writable too.
func TestPlanningDocPut_SC10_WritesNestedMarkdown(t *testing.T) {
	base, _, planDir := tPlanningDocFixture(t, "awaiting_review")
	p := filepath.Join(planDir, "contracts", "export.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("# Export\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, raw := tPutPlanningDoc(t, base, "contracts/export.md", "# Export\n\nv2\n")
	if code != http.StatusOK {
		t.Fatalf("PUT planning/doc contracts/export.md = %d, want 200; body: %s", code, raw)
	}
	if got, _ := os.ReadFile(p); string(got) != "# Export\n\nv2\n" {
		t.Errorf("contracts/export.md on disk = %q", got)
	}
}

// SC-10: while the planner is writing a stage (proceeding) the PUT is refused
// with 409 and nothing on disk changes — no write, no backup.
func TestPlanningDocPut_SC10_409WhileProceeding(t *testing.T) {
	base, db, planDir := tPlanningDocFixture(t, "proceeding")

	code, raw := tPutPlanningDoc(t, base, "spec.md", "# Spec\n\nracing the planner\n")
	if code != http.StatusConflict {
		t.Fatalf("PUT planning/doc while proceeding = %d, want 409; body: %s", code, raw)
	}
	if got, _ := os.ReadFile(filepath.Join(planDir, "spec.md")); string(got) != tPlanningDocOld {
		t.Errorf("spec.md changed under a refused PUT: %q", got)
	}
	if _, err := os.Stat(filepath.Join(planDir, ".backups")); !os.IsNotExist(err) {
		t.Errorf("a refused PUT left a backup dir (stat err = %v)", err)
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM planning_sessions WHERE session_uuid='wiz-doc'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "proceeding" {
		t.Errorf("wizard status after a refused PUT = %q, want proceeding", status)
	}
}
