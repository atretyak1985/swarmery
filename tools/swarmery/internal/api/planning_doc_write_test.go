package api

// PUT /api/projects/{id}/planning/doc refuses what is not a markdown file of
// the wizard's plan dir (SC-10): another extension, a path that climbs out of
// the plan dir, or a file the plan does not have. Nothing on disk changes.

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// SC-10
func TestPlanningDocPut_SC10_RefusesNonMarkdownAndEscapes(t *testing.T) {
	base, _, planDir := tPlanningDocFixture(t, "awaiting_review")
	if err := os.WriteFile(filepath.Join(planDir, "manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"manifest.json", "../x.md", "../x", "/etc/passwd.md"} {
		code, raw := tPutPlanningDoc(t, base, rel, "# overwritten\n")
		if code < 400 || code >= 500 {
			t.Errorf("PUT planning/doc %q = %d, want a 4xx refusal; body: %s", rel, code, raw)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(planDir, "manifest.json")); string(got) != "{}" {
		t.Errorf("manifest.json changed under a refused PUT: %q", got)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(planDir), "x.md")); !os.IsNotExist(err) {
		t.Errorf("a PUT outside the plan dir wrote a file (stat err = %v)", err)
	}
}

// SC-10: the hand fix edits the stage's files; it does not create new ones.
func TestPlanningDocPut_SC10_404ForMissingFile(t *testing.T) {
	base, _, planDir := tPlanningDocFixture(t, "awaiting_review")
	code, raw := tPutPlanningDoc(t, base, "nope.md", "# new\n")
	if code != http.StatusNotFound {
		t.Fatalf("PUT planning/doc nope.md = %d, want 404; body: %s", code, raw)
	}
	if _, err := os.Stat(filepath.Join(planDir, "nope.md")); !os.IsNotExist(err) {
		t.Errorf("a refused PUT created nope.md (stat err = %v)", err)
	}
}
