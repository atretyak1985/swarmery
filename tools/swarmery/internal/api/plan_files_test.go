package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// planFilesFixture extends epicFixture's plan dir with a README, a nested
// contracts/ folder (two levels deep, mixed file types) and a sibling file
// OUTSIDE the plan dir that no request may ever reach. It serves the routes-only
// mux so an unregistered route answers a genuine 404, not the SPA index.html.
func planFilesFixture(t *testing.T) (*httptest.Server, int64, string) {
	t.Helper()
	_, db, taskID, planDir := epicFixture(t)
	mk := func(rel, body string) {
		p := filepath.Join(planDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("README.md", "# Plan\n")
	mk("contracts/x.md", "# Contract X\n\nnested body\n")
	mk("contracts/deep/schema.json", `{"type":"object"}`)
	// A file inside plan/ with the same name a traversal would aim at outside.
	mk("secret.md", "inside secret\n")
	if err := os.WriteFile(filepath.Join(filepath.Dir(planDir), "secret.md"), []byte("OUTSIDE"), 0o644); err != nil {
		t.Fatal(err)
	}
	return epicRoutesServer(t, db), taskID, planDir
}

// collectPaths walks any decoded JSON shape and gathers every string it finds
// under a "path" key, plus bare strings in arrays — so the test pins WHICH files
// are listed without pinning the response envelope.
func collectPaths(v any, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if s, ok := val.(string); ok && k == "path" {
				out[s] = true
				continue
			}
			collectPaths(val, out)
		}
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				out[s] = true
				continue
			}
			collectPaths(e, out)
		}
	}
}

func getPlanFiles(t *testing.T, srv *httptest.Server, taskID int64) (int, map[string]bool) {
	t.Helper()
	resp, err := http.Get(srv.URL + "/api/epics/" + itoa(taskID) + "/files")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	paths := map[string]bool{}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, paths
	}
	var body any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("files response is not JSON: %v", err)
	}
	collectPaths(body, paths)
	return resp.StatusCode, paths
}

// SC-7: GET /api/epics/{taskId}/files lists every file of the plan dir,
// including the ones in sub-folders, as plan-relative slash paths.
func TestPlanFiles_SC7_ListsAllFilesIncludingSubfolders(t *testing.T) {
	srv, taskID, _ := planFilesFixture(t)
	status, paths := getPlanFiles(t, srv, taskID)
	if status != http.StatusOK {
		t.Fatalf("GET /files = %d, want 200", status)
	}
	want := []string{
		"README.md",
		"phase-1-schema.md",
		"phase-2-ui.md",
		"secret.md",
		"contracts/x.md",
		"contracts/deep/schema.json",
	}
	for _, w := range want {
		if !paths[w] {
			got := make([]string, 0, len(paths))
			for p := range paths {
				got = append(got, p)
			}
			sort.Strings(got)
			t.Errorf("listing missing %q; got %v", w, got)
		}
	}
}

// SC-7: the listing never reaches outside the plan dir — no absolute paths and
// no `..` entries.
func TestPlanFiles_SC7_ListingStaysInsidePlanDir(t *testing.T) {
	srv, taskID, planDir := planFilesFixture(t)
	status, paths := getPlanFiles(t, srv, taskID)
	if status != http.StatusOK {
		t.Fatalf("GET /files = %d, want 200", status)
	}
	if len(paths) == 0 {
		t.Fatal("listing is empty")
	}
	for p := range paths {
		if filepath.IsAbs(p) || p == ".." || len(p) >= 3 && p[:3] == "../" {
			t.Errorf("listing entry %q is not plan-relative", p)
		}
		if p == filepath.Join(filepath.Dir(planDir), "secret.md") {
			t.Errorf("listing leaked a file outside the plan dir: %q", p)
		}
	}
}

func getDoc(t *testing.T, srv *httptest.Server, taskID int64, rel string) (int, planDocResponse) {
	t.Helper()
	resp, err := http.Get(srv.URL + "/api/epics/" + itoa(taskID) + "/docs?path=" + url.QueryEscape(rel))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var doc planDocResponse
	if resp.StatusCode == http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatalf("docs response is not JSON: %v (%s)", err, b)
		}
	}
	return resp.StatusCode, doc
}

// SC-7: GET …/docs?path=contracts/x.md reads a nested plan file.
func TestPlanFiles_SC7_DocsReadsNestedMarkdown(t *testing.T) {
	srv, taskID, _ := planFilesFixture(t)
	status, doc := getDoc(t, srv, taskID, "contracts/x.md")
	if status != http.StatusOK {
		t.Fatalf("GET docs?path=contracts/x.md = %d, want 200", status)
	}
	if doc.Content != "# Contract X\n\nnested body\n" {
		t.Errorf("content = %q", doc.Content)
	}
}

// SC-7: every file the listing returns is readable through …/docs?path= —
// including a nested non-markdown file.
func TestPlanFiles_SC7_DocsReadsNestedNonMarkdownFile(t *testing.T) {
	srv, taskID, _ := planFilesFixture(t)
	status, doc := getDoc(t, srv, taskID, "contracts/deep/schema.json")
	if status != http.StatusOK {
		t.Fatalf("GET docs?path=contracts/deep/schema.json = %d, want 200", status)
	}
	if doc.Content != `{"type":"object"}` {
		t.Errorf("content = %q", doc.Content)
	}
}

// SC-7: a ?path= containing `..` is refused with 400 — never silently clamped
// to a file inside the plan dir, never served from outside it.
func TestPlanFiles_SC7_DotDotPathIs400(t *testing.T) {
	srv, taskID, _ := planFilesFixture(t)
	for _, p := range []string{
		"../secret.md",
		"contracts/../../secret.md",
		"contracts/../secret.md",
		"../plan/secret.md",
	} {
		status, doc := getDoc(t, srv, taskID, p)
		if status != http.StatusBadRequest {
			t.Errorf("GET docs?path=%s = %d (content %q), want 400", p, status, doc.Content)
		}
	}
}

// SC-7: the PUT write path keeps its markdown-only rule (out of scope to change)
// — the read widening must not open writes to non-.md files.
func TestPlanFiles_SC7_WriteStaysMarkdownOnly(t *testing.T) {
	srv, taskID, planDir := planFilesFixture(t)
	got := doReq(t, http.MethodPut,
		srv.URL+"/api/epics/"+itoa(taskID)+"/docs?path=contracts/deep/schema.json",
		`{"content":"overwritten"}`)
	if got == http.StatusOK {
		t.Errorf("PUT non-.md = 200, want refusal")
	}
	b, err := os.ReadFile(filepath.Join(planDir, "contracts", "deep", "schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"type":"object"}` {
		t.Errorf("non-.md file was overwritten: %q", b)
	}
}
