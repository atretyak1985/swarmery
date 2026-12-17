package planhome_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
)

// mkdirs creates every dir under root.
func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// writeProjectJSON writes <root>/.claude/project.json.
func writeProjectJSON(t *testing.T, root, body string) {
	t.Helper()
	mkdirs(t, root, ".claude")
	if err := os.WriteFile(filepath.Join(root, ".claude", "project.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// canon resolves symlinks (macOS t.TempDir lives under /var → /private/var) so
// two spellings of one existing dir compare equal.
func canon(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatalf("resolve %s: %v", p, err)
	}
	return filepath.Clean(r)
}

// SC-12: a project root that is NOT a git repository reads its plans from
// <plansRepo>/specs/, where plansRepo comes from .claude/project.json.
func TestSpecsDir_SC12_NonGitRootUsesPlansRepo(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "plans-repo/.git", "plans-repo/specs", "other-repo/.git", "other-repo/specs")
	writeProjectJSON(t, root, `{"name":"multi","plansRepo":"plans-repo"}`)

	got, err := planhome.SpecsDir(root)
	if err != nil {
		t.Fatalf("SpecsDir(%s) error: %v", root, err)
	}
	want := filepath.Join(root, "plans-repo", "specs")
	if canon(t, got) != canon(t, want) {
		t.Errorf("SpecsDir = %q, want the named repo's specs dir %q", got, want)
	}
}

// SC-12: plansRepo must name a repository inside the project root — a value
// that climbs out with ".." is refused, never followed.
func TestSpecsDir_SC12_PlansRepoWithDotDotIsAnError(t *testing.T) {
	for _, plansRepo := range []string{"..", "../outside", "plans-repo/../../outside"} {
		t.Run(plansRepo, func(t *testing.T) {
			parent := t.TempDir()
			root := filepath.Join(parent, "project")
			mkdirs(t, parent, "outside/.git", "outside/specs", "project/plans-repo/.git")
			writeProjectJSON(t, root, `{"name":"multi","plansRepo":"`+plansRepo+`"}`)

			got, err := planhome.SpecsDir(root)
			if err == nil {
				t.Fatalf("SpecsDir with plansRepo %q = %q, nil error; want an error", plansRepo, got)
			}
		})
	}
}

// SC-11: a project root that IS a git repository keeps its plans in its own
// specs/ dir — no plansRepo needed.
func TestSpecsDir_SC11_GitRootUsesOwnSpecs(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, ".git", "specs/001-demo")

	got, err := planhome.SpecsDir(root)
	if err != nil {
		t.Fatalf("SpecsDir(%s) error: %v", root, err)
	}
	want := filepath.Join(root, "specs")
	if canon(t, got) != canon(t, want) {
		t.Errorf("SpecsDir = %q, want %q", got, want)
	}
}
