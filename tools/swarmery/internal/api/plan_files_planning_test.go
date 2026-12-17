package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// SC-7: /planning/files and /planning/doc answer from the plan_dir of the
// project's wizard session, and 404 while it has none.
func TestPlanFiles_SC7_PlanningRoutes(t *testing.T) {
	_, db, _, planDir := epicFixture(t)
	for rel, body := range map[string]string{
		"README.md":                  "# Plan\n",
		"contracts/x.md":             "# Contract X\n\nnested body\n",
		"contracts/deep/schema.json": `{"type":"object"}`,
	} {
		p := filepath.Join(planDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	srv := epicRoutesServer(t, db)
	base := srv.URL + "/api/projects/1/planning"

	// No wizard session yet → 404 on both.
	for _, u := range []string{base + "/files", base + "/doc?path=README.md"} {
		if got := doReq(t, http.MethodGet, u, ""); got != http.StatusNotFound {
			t.Errorf("GET %s without a session = %d, want 404", u, got)
		}
	}
	// A session that has not written a plan yet → still 404.
	if _, err := db.Exec(`INSERT INTO planning_sessions (project_id, session_uuid, idea, created_at, updated_at)
		VALUES (1, 'wiz-1', 'idea', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if got := doReq(t, http.MethodGet, base+"/files", ""); got != http.StatusNotFound {
		t.Errorf("GET files with an empty plan_dir = %d, want 404", got)
	}
	if _, err := db.Exec(`UPDATE planning_sessions SET plan_dir = ? WHERE session_uuid = 'wiz-1'`, planDir); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(base + "/files")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET planning/files = %d", resp.StatusCode)
	}
	var files planFilesResponse
	if err := json.NewDecoder(resp.Body).Decode(&files); err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, f := range files.Files {
		seen[f.Path] = f.Type
	}
	if seen["contracts"] != "dir" || seen["contracts/deep/schema.json"] != "file" || seen["README.md"] != "file" {
		t.Errorf("planning files = %v", seen)
	}

	dr, err := http.Get(base + "/doc?path=" + url.QueryEscape("contracts/x.md"))
	if err != nil {
		t.Fatal(err)
	}
	defer dr.Body.Close()
	var doc planDocResponse
	if dr.StatusCode != http.StatusOK {
		t.Fatalf("GET planning/doc = %d", dr.StatusCode)
	}
	if err := json.NewDecoder(dr.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Content != "# Contract X\n\nnested body\n" {
		t.Errorf("content = %q", doc.Content)
	}
	for p, want := range map[string]int{
		"../secret.md": http.StatusBadRequest,
		"/etc/passwd":  http.StatusBadRequest,
		"notes.exe":    http.StatusUnsupportedMediaType,
		"nope.md":      http.StatusNotFound,
	} {
		if got := doReq(t, http.MethodGet, base+"/doc?path="+url.QueryEscape(p), ""); got != want {
			t.Errorf("GET planning/doc?path=%s = %d, want %d", p, got, want)
		}
	}
}

// SC-7: the epic docs reader maps the planfiles refusals to their codes.
func TestPlanFiles_SC7_DocsErrorCodes(t *testing.T) {
	srv, taskID, _ := planFilesFixture(t)
	base := srv.URL + "/api/epics/" + itoa(taskID) + "/docs?path="
	for p, want := range map[string]int{
		"/etc/passwd":            http.StatusBadRequest,
		"notes.exe":              http.StatusUnsupportedMediaType,
		"nope.md":                http.StatusNotFound,
		"nodir/nope.md":          http.StatusNotFound,
		"contracts/deep/../x.md": http.StatusBadRequest,
	} {
		if got := doReq(t, http.MethodGet, base+url.QueryEscape(p), ""); got != want {
			t.Errorf("GET docs?path=%s = %d, want %d", p, got, want)
		}
	}
	// PATCH on a non-.md path is still refused.
	if got := doReq(t, http.MethodPatch, base+url.QueryEscape("contracts/deep/schema.json"), `{"line":0,"done":true}`); got != http.StatusBadRequest {
		t.Errorf("PATCH non-.md = %d, want 400", got)
	}
}
