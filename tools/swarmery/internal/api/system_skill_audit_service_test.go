package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// SC-16: once migrate-plans moved the swarmery namespace (its retro/ dir with
// the weekly reports) into the project, the newest report is read from the
// project's service tree — with no workspace root on disk at all.
func TestSkillAuditReportIsReadFromTheProjectServiceTree(t *testing.T) {
	base := t.TempDir()
	AttachWorkspaceRoot(filepath.Join(base, "no-workspace"))
	t.Cleanup(func() { AttachWorkspaceRoot("") })
	project := filepath.Join(base, "code", "swarmery")
	retro := filepath.Join(project, ".swarmery", "workspace", "retro")
	if err := os.MkdirAll(retro, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(retro, "skill-audit-2026-12-14.md"), []byte("# Skill audit 2026-12-14\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := store.Open(filepath.Join(base, "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO projects (path, slug, name, first_seen)
		VALUES (?, 'swarmery', 'swarmery', '2026-01-01T00:00:00Z')`, project); err != nil {
		t.Fatal(err)
	}
	h, err := NewServer(db, false)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	var body skillAuditReportBodyDTO
	getJSON(t, srv.URL+"/api/system/skill-audit/report", &body)
	if body.Date != "2026-12-14" || body.Path != filepath.Join(retro, "skill-audit-2026-12-14.md") {
		t.Errorf("report = %+v, want the 2026-12-14 report from %s", body.skillAuditReportDTO, retro)
	}
}
