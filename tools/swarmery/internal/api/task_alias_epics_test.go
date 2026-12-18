package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// SC-15: the {taskId} routes of /api/epics/ take a task's external id or an id
// it had before a plan migration, not only its numeric id; /api/tasks/{id}
// answers an old id with the canonical row. An id that names nothing is
// answered as before.
func TestTaskRefsResolveExternalIDsAndAliasesAtTheRouter(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range []string{
		`INSERT INTO projects (id, path, slug, name, first_seen) VALUES (1, '/code/acme', 'acme', 'Acme', '2026-01-01T00:00:00Z')`,
		`INSERT INTO workspaces (id, slug, root_path, code_path, project_id) VALUES (1, 'acme', '/ws/acme', '/code/acme', 1)`,
		`INSERT INTO tasks (id, project_id, title, prompt, status, created_at, started_at, source, external_id, workspace_id)
			VALUES (42, 1, 'Alpha plan', '', 'running', '2026-02-05T00:00:00Z', '2026-02-05T00:00:00Z', 'workspace', '001-alpha', 1)`,
		`INSERT INTO task_aliases (workspace_id, alias, task_id, created_at) VALUES (1, '2026-02-05-alpha', 42, '2026-12-18T00:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	h, err := NewServer(db, false)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	status := func(path string) int {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, ref := range []string{"42", "001-alpha", "2026-02-05-alpha"} {
		if got := status("/api/epics/" + ref + "/decisions"); got != http.StatusOK {
			t.Errorf("GET /api/epics/%s/decisions = %d, want 200", ref, got)
		}
	}
	if got := status("/api/epics/no-such-plan/decisions"); got != http.StatusBadRequest {
		t.Errorf("GET /api/epics/no-such-plan/decisions = %d, want the 400 an unknown id always got", got)
	}
	if got := status("/api/tasks/no-such-plan"); got != http.StatusNotFound {
		t.Errorf("GET /api/tasks/no-such-plan = %d, want 404", got)
	}

	resp, err := http.Get(srv.URL + "/api/tasks/2026-02-05-alpha")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || got["externalId"] != "001-alpha" {
		t.Errorf("GET /api/tasks/<old id> = %d %v, want 200 with externalId 001-alpha", resp.StatusCode, got["externalId"])
	}
}
