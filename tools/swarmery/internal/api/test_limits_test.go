package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/testlimits"
)

// ── GET /api/projects/{id}/test-limits ───────────────────────────────────────

func TestProjectTestLimits(t *testing.T) {
	srv, db := projectsTestServer(t)
	root := projectPath(t, srv.URL, "1")

	pkg := `{
  "scripts": {
    "test": "jest",
    "ci": "jest --maxWorkers=2"
  }
}`
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(root, "package.json"))

	var got testlimits.Report
	getJSON(t, srv.URL+"/api/projects/1/test-limits", &got)
	if len(got.Findings) != 1 {
		t.Fatalf("findings = %+v, want the one unlimited jest script", got.Findings)
	}
	f := got.Findings[0]
	if f.File != "package.json" || f.Line != 3 || f.Runner != "jest" || f.Kind != testlimits.KindScript || f.Suggest == "" {
		t.Errorf("finding = %+v", f)
	}
	if len(got.Notes) == 0 {
		t.Error("notes empty, want the go-skipped footer")
	}
	after, _ := os.ReadFile(filepath.Join(root, "package.json"))
	if string(before) != string(after) {
		t.Error("the handler changed the project's package.json")
	}

	// A registered project whose directory is gone is a 422, not a 500.
	execSQL(t, db, `UPDATE projects SET path = ? WHERE id = 1`, filepath.Join(t.TempDir(), "gone"))
	for path, code := range map[string]int{
		"/api/projects/1/test-limits":   http.StatusUnprocessableEntity,
		"/api/projects/999/test-limits": http.StatusNotFound,
		"/api/projects/abc/test-limits": http.StatusBadRequest,
	} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != code {
			t.Errorf("GET %s = %d, want %d", path, resp.StatusCode, code)
		}
	}
}
