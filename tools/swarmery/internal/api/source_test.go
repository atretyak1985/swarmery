package api

// Source browser routes: GET /api/projects/{id}/source/{roots,tree,file}.
// Operator-only (requireDashboardSession), confined to the roots srctree
// discovers, and blind to the content of secret files.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

type sourceFixture struct {
	srv     *httptest.Server
	proj    string
	session string
}

// newSourceFixture registers a plain (non-git) project dir as project id 1:
// a .env, a config/creds.json denied by a Read() rule, a Go file, and a
// symlink pointing outside the project.
func newSourceFixture(t *testing.T) *sourceFixture {
	t.Helper()
	proj, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	writeSourceFixture(t, filepath.Join(outside, "loot.txt"), "outside\n")
	writeSourceFixture(t, filepath.Join(proj, ".env"), "TOKEN=hunter2\n")
	writeSourceFixture(t, filepath.Join(proj, "config", "creds.json"), `{"password":"hunter2"}`)
	writeSourceFixture(t, filepath.Join(proj, "config", "app.json"), `{"ok":true}`)
	writeSourceFixture(t, filepath.Join(proj, "src", "a.go"), "package a\n")
	writeSourceFixture(t, filepath.Join(proj, ".claude", "settings.json"),
		`{"permissions":{"deny":["Read(./config/creds.json)"]}}`)
	if err := os.Symlink(filepath.Join(outside, "loot.txt"), filepath.Join(proj, "escape.txt")); err != nil {
		t.Fatal(err)
	}

	db, err := store.Open(filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO projects (id, path, slug, name, first_seen)
		VALUES (1, ?, ?, 'Src', '2026-12-16T00:00:00Z')`, proj, ingest.SlugForPath(proj)); err != nil {
		t.Fatal(err)
	}
	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	_, session := mintTestSession(t)
	return &sourceFixture{srv: srv, proj: proj, session: session}
}

func (f *sourceFixture) get(t *testing.T, path string) (int, string) {
	t.Helper()
	return originDo(t, f.srv, http.MethodGet, path, "", "", f.session, "")
}

// rootID fetches /source/roots and returns the id of the only root.
func (f *sourceFixture) rootID(t *testing.T) string {
	t.Helper()
	status, body := f.get(t, "/api/projects/1/source/roots")
	if status != http.StatusOK {
		t.Fatalf("roots status = %d %s", status, body)
	}
	var got struct {
		Roots []struct {
			ID, Path, Kind string
		} `json:"roots"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("roots body: %v\n%s", err, body)
	}
	if len(got.Roots) != 1 || got.Roots[0].Kind != "project" || got.Roots[0].Path != f.proj {
		t.Fatalf("roots = %+v, want the single project root %s", got.Roots, f.proj)
	}
	return got.Roots[0].ID
}

func srcURL(route, root, path string) string {
	q := url.Values{}
	q.Set("root", root)
	q.Set("path", path)
	return "/api/projects/1/source/" + route + "?" + q.Encode()
}

func decodeSourceObj(t *testing.T, body string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("body is not a JSON object: %v\n%s", err, body)
	}
	return m
}

// SC-7: a program holding the link token is not the operator — every source
// route refuses an Authorization header, valid or not.
func TestSource_OperatorOnly_SC7(t *testing.T) {
	f := newSourceFixture(t)
	id := f.rootID(t)
	for _, p := range []string{
		"/api/projects/1/source/roots",
		srcURL("tree", id, ""),
		srcURL("file", id, "src/a.go"),
	} {
		status, body := originDo(t, f.srv, http.MethodGet, p, "", "", f.session, "Bearer anything")
		if status != http.StatusForbidden {
			t.Errorf("%s with Authorization: status = %d %s, want 403", p, status, body)
			continue
		}
		if code, _ := decodeSourceObj(t, body)["code"].(string); code != "operator_only" {
			t.Errorf("%s: code = %q, want operator_only", p, code)
		}
	}
}

func TestSource_LockedWithoutSession(t *testing.T) {
	f := newSourceFixture(t)
	status, body := originDo(t, f.srv, http.MethodGet, "/api/projects/1/source/roots", "", "", "", "")
	if status != http.StatusUnauthorized {
		t.Fatalf("status = %d %s, want 401 dashboard_locked", status, body)
	}
}

// SC-12: secret files are visible by name only.
func TestSource_SecretFile_SC12(t *testing.T) {
	f := newSourceFixture(t)
	id := f.rootID(t)
	for _, p := range []string{".env", "config/creds.json", "./config/creds.json"} {
		status, body := f.get(t, srcURL("file", id, p))
		if status != http.StatusForbidden {
			t.Errorf("file %s: status = %d %s, want 403", p, status, body)
			continue
		}
		m := decodeSourceObj(t, body)
		if m["code"] != "secret_file" {
			t.Errorf("file %s: code = %v, want secret_file", p, m["code"])
		}
		if _, has := m["content"]; has {
			t.Errorf("file %s: a secret answer carries a content key: %s", p, body)
		}
	}

	secretIn := func(dir, name string) bool {
		t.Helper()
		status, body := f.get(t, srcURL("tree", id, dir))
		if status != http.StatusOK {
			t.Fatalf("tree %q: status = %d %s", dir, status, body)
		}
		var got struct {
			Entries []struct {
				Name   string `json:"name"`
				Secret bool   `json:"secret"`
			} `json:"entries"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("tree body: %v\n%s", err, body)
		}
		for _, e := range got.Entries {
			if e.Name == name {
				return e.Secret
			}
		}
		t.Fatalf("tree %q has no %s: %s", dir, name, body)
		return false
	}
	if !secretIn("", ".env") {
		t.Error(`tree: .env not marked "secret": true`)
	}
	if !secretIn("config", "creds.json") {
		t.Error(`tree: config/creds.json (Read deny rule) not marked "secret": true`)
	}
	if secretIn("config", "app.json") {
		t.Error("tree: config/app.json marked secret")
	}
}

// SC-6: paths that leave the root are a client error, a symlink that leads
// out is forbidden.
func TestSource_Traversal_SC6(t *testing.T) {
	f := newSourceFixture(t)
	id := f.rootID(t)
	for _, c := range []struct {
		route, path string
		want        int
	}{
		{"file", "../x", http.StatusBadRequest},
		{"file", "a/../../x", http.StatusBadRequest},
		{"file", "/etc/passwd", http.StatusBadRequest},
		{"file", ".git/config", http.StatusBadRequest},
		{"tree", "../", http.StatusBadRequest},
		{"tree", "/etc", http.StatusBadRequest},
		{"file", "escape.txt", http.StatusForbidden},
	} {
		status, body := f.get(t, srcURL(c.route, id, c.path))
		if status != c.want {
			t.Errorf("%s %q: status = %d %s, want %d", c.route, c.path, status, body, c.want)
		}
	}
}

func TestSource_FileAndTree(t *testing.T) {
	f := newSourceFixture(t)
	id := f.rootID(t)

	status, body := f.get(t, srcURL("file", id, "src/a.go"))
	if status != http.StatusOK {
		t.Fatalf("file status = %d %s", status, body)
	}
	m := decodeSourceObj(t, body)
	if m["content"] != "package a\n" || m["language"] != "go" || m["binary"] != false || m["hash"] == "" {
		t.Errorf("file body = %s", body)
	}

	status, body = f.get(t, srcURL("tree", id, ""))
	if status != http.StatusOK {
		t.Fatalf("tree status = %d %s", status, body)
	}
	var tree struct {
		Root    string           `json:"root"`
		Path    string           `json:"path"`
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal([]byte(body), &tree); err != nil {
		t.Fatalf("tree body: %v", err)
	}
	if tree.Root != id || len(tree.Entries) == 0 {
		t.Fatalf("tree = %s", body)
	}
	first := tree.Entries[0]
	if first["type"] != "dir" {
		t.Errorf("dirs come first: %s", body)
	}
	for _, e := range tree.Entries {
		if st, has := e["status"]; !has || st != nil {
			t.Errorf("entry %v: status must be present and null in phase 1", e["name"])
		}
		if e["hasChanges"] != false {
			t.Errorf("entry %v: hasChanges must be false in phase 1", e["name"])
		}
	}
}

func TestSource_NotFound(t *testing.T) {
	f := newSourceFixture(t)
	id := f.rootID(t)
	for _, p := range []string{
		srcURL("file", id, "nope.txt"),
		srcURL("tree", id, "nope"),
		srcURL("file", "000000000000", "src/a.go"),
		srcURL("tree", "000000000000", ""),
		"/api/projects/999/source/roots",
	} {
		if status, body := f.get(t, p); status != http.StatusNotFound {
			t.Errorf("%s: status = %d %s, want 404", p, status, body)
		}
	}
}

func TestSource_FileOnDirectoryIsBadRequest(t *testing.T) {
	f := newSourceFixture(t)
	id := f.rootID(t)
	if status, body := f.get(t, srcURL("file", id, "src")); status != http.StatusBadRequest {
		t.Errorf("file on a dir: status = %d %s, want 400", status, body)
	}
	if status, body := f.get(t, srcURL("tree", id, "src/a.go")); status != http.StatusBadRequest {
		t.Errorf("tree on a file: status = %d %s, want 400", status, body)
	}
}

func writeSourceFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, path, content)
}
