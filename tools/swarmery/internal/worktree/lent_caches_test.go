package worktree

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLentCachesNamesOnlyCacheDirsOfLentTrees(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt := t.TempDir()
	for _, d := range []string{
		filepath.Join(repo, "web", "node_modules"), filepath.Join(repo, ".venv"),
		filepath.Join(wt, "web"), filepath.Join(wt, "node_modules"), // the worktree's own tree
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(wt, "web", "package.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	lendDependencies(repo, wt)

	got := LentCaches(wt)
	if want := filepath.Join(repo, "web", "node_modules", ".vite"); !slices.Contains(got, want) {
		t.Errorf("LentCaches = %v, want %s in it", got, want)
	}
	if len(got) != len(lentCacheDirs) {
		t.Errorf("LentCaches = %v: the .venv or the worktree's own node_modules is in it", got)
	}
}
