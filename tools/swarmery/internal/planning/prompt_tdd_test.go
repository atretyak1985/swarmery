package planning

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SC-10: with suites declared the planner is told to mark behaviour phases
// test-first and to give a reason on the others; without them the prompt is the
// one it always was, byte for byte — the goldens depend on it.
func TestBuildPromptWithTDDSuites(t *testing.T) {
	const idea, root = "add order totals", "/ws"
	base := BuildPrompt(idea, root)
	if got := BuildPromptWith(idea, root, PromptOptions{}); got != base {
		t.Fatal("BuildPromptWith with zero options differs from BuildPrompt")
	}
	if strings.Contains(base, "**TDD:**") {
		t.Fatal("the prompt of a project without suites mentions the TDD header")
	}
	got := BuildPromptWith(idea, root, PromptOptions{TDDSuites: true})
	for _, want := range []string{"`**TDD:** on`", "`**TDD:** off — <reason>`", "tdd.suites", "behaviour"} {
		if !strings.Contains(got, want) {
			t.Errorf("the prompt with suites lacks %q", want)
		}
	}
	// Nothing else moved: the paragraph is an addition, and removing it gives
	// back the prompt every other project gets.
	if strings.Replace(got, tddPlannerRule, "", 1) != base {
		t.Error("the TDD paragraph is not a pure addition to the prompt")
	}
}

// The service passes the fact it reads from the project's own project.json.
func TestStartPassesTheProjectsSuitesFact(t *testing.T) {
	for name, tc := range map[string]struct {
		projectJSON string
		want        bool
	}{
		"suites declared": {`{"tdd":{"suites":[{"name":"go","globs":["**/*_test.go"],"command":"go test ./..."}]}}`, true},
		"no tdd block":    {`{}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			db := testDB(t)
			dir := t.TempDir()
			// A git root: Start refuses a project with no plans home.
			specsGit(t, dir, "init", "-q")
			if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".claude", "project.json"), []byte(tc.projectJSON), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE projects SET path = ? WHERE id = 1`, dir); err != nil {
				t.Fatal(err)
			}
			r := &stubRunner{}
			s := newInlineService(t, db, r)
			if _, err := s.Start(1, "add order totals", "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
			if got := strings.Contains(r.lastSpec().Prompt, tddPlannerRule); got != tc.want {
				t.Fatalf("prompt carries the TDD paragraph = %v, want %v", got, tc.want)
			}
		})
	}
}
