package planmigrate_test

// How a namespace finds its project, and what one unreadable repository costs.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planmigrate"
)

// A codePath that names no directory on this machine — the placeholder a
// committed project.json may carry — maps nothing; the project the scanner
// linked the workspace row to is the checkout, and the plans move there.
func TestPlanFallsBackToLinkedProjectWhenCodePathIsNotADirectory(t *testing.T) {
	f := newFixture(t)
	f.setPhaseTwoStatus(t, alpha, "Pending")
	writeFile(t, filepath.Join(f.ns, "overlay", "project.json"),
		`{"name": "acme", "codePath": "/path/to/acme"}`+"\n")
	if _, err := f.db.Exec(`UPDATE workspaces SET project_id = (SELECT id FROM projects WHERE slug = 'acme')
		WHERE slug = 'acme'`); err != nil {
		t.Fatal(err)
	}

	m := planMoves(t, f, f.options())[alpha.oldID()]
	if m.Skip != "" {
		t.Fatalf("alpha skipped (%s: %s), want it to move into the linked project", m.Skip, m.Reason)
	}
	if !strings.HasPrefix(m.NewDir, f.specsDir()) || strings.Contains(m.NewDir, "/path/to/") {
		t.Errorf("alpha would move to %q, want it under %s", m.NewDir, f.specsDir())
	}
}

// A project whose repository cannot be read holds its own plans with a reason;
// the plans of every other project are still listed.
func TestPlanSkipsOnlyTheProjectWhoseRepositoryCannotBeRead(t *testing.T) {
	f := newFixture(t)
	f.setPhaseTwoStatus(t, alpha, "Pending")

	// A second namespace whose checkout has a .git that is not a repository.
	broken := filepath.Join(filepath.Dir(f.code), "broken")
	if err := os.MkdirAll(filepath.Join(broken, ".git", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	ns := filepath.Join(f.root, "broken")
	writeFile(t, filepath.Join(ns, "overlay", "project.json"), fmt.Sprintf(`{"name": "broken", "codePath": %q}`+"\n", broken))
	writeFile(t, filepath.Join(ns, "workspace", "working", "2026", "05", "01", "orphan", "plan", "README.md"),
		"# Orphan plan\n\n| # | Phase | Doc | Depends on |\n|---|---|---|---|\n")

	moves, err := planmigrate.Plan(f.db, f.options())
	if err != nil {
		t.Fatalf("Plan: %v — one unreadable repository failed every project", err)
	}
	var orphan, moved bool
	for _, m := range moves {
		if m.Kind != planmigrate.KindPlan {
			continue
		}
		switch {
		case m.OldID == "2026-05-01-orphan":
			orphan = true
			if m.Skip == "" {
				t.Errorf("the plan of the unreadable repository would move to %q", m.NewDir)
			}
		case m.OldID == alpha.oldID() && m.Skip == "":
			moved = true
		}
	}
	if !orphan || !moved {
		t.Errorf("orphan listed=%v, alpha still moves=%v — want both", orphan, moved)
	}
}
