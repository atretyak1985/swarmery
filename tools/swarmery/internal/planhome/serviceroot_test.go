package planhome

import (
	"os"
	"path/filepath"
	"testing"
)

// SC-14: a project's service data (card micro-plans, logs, metrics, session
// notes) lives in a hidden dir inside the project itself — <project>/.swarmery —
// so its micro-plans land at <project>/.swarmery/workspace/working/…/card-<id>/.
func TestServiceRoot_IsTheHiddenSwarmeryDirOfTheProjectRoot(t *testing.T) {
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := ServiceRoot(project)
	if want := filepath.Join(project, ".swarmery"); got != want {
		t.Fatalf("ServiceRoot(%q) = %q, want %q", project, got, want)
	}
}

// SC-14: service data belongs to every project, not only to one that keeps its
// plans in a git checkout — a project dir with no .git (and no plansRepo) still
// has a service root at <project>/.swarmery.
func TestServiceRoot_DoesNotDependOnThePlansHome(t *testing.T) {
	project := t.TempDir() // no .git, no .claude/project.json

	got := ServiceRoot(project)
	if want := filepath.Join(project, ".swarmery"); got != want {
		t.Fatalf("ServiceRoot(%q) = %q, want %q", project, got, want)
	}
}
