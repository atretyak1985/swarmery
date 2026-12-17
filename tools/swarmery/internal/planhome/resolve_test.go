package planhome_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
)

// SC-12: the Home fields for a multi-repo root.
func TestResolve_SC12_Fields(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "app/.git")
	writeProjectJSON(t, root, `{"plansRepo":"app"}`)
	h, err := planhome.Resolve(root)
	if err != nil {
		t.Fatal(err)
	}
	if h.ProjectPath != root || h.RepoRoot != filepath.Join(root, "app") || h.SpecsDir != filepath.Join(root, "app", "specs") {
		t.Errorf("Home = %+v", h)
	}
}

// SC-12: a .git FILE (linked worktree) counts as a repository.
func TestResolve_SC12_GitFileCounts(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := planhome.Resolve(root)
	if err != nil || h.RepoRoot != root {
		t.Errorf("Resolve = %+v, %v; want the root itself", h, err)
	}
}

func TestResolve_SC12_NoGitNoSettingIsErrNoHome(t *testing.T) {
	root := t.TempDir()
	if _, err := planhome.Resolve(root); !errors.Is(err, planhome.ErrNoHome) {
		t.Errorf("bare dir: err = %v, want ErrNoHome", err)
	}
	writeProjectJSON(t, root, `{"name":"x"}`)
	if _, err := planhome.Resolve(root); !errors.Is(err, planhome.ErrNoHome) {
		t.Errorf("project.json without plansRepo: err = %v, want ErrNoHome", err)
	}
}

// SC-12: every bad plansRepo is an error that names the setting — never a
// silent ErrNoHome.
func TestResolve_SC12_BadPlansRepoNamesTheSetting(t *testing.T) {
	cases := map[string]string{
		"absolute":    "/abs/repo",
		"home":        "~/repo",
		"escape":      "../x",
		"no-git":      "plain",
		"missing-dir": "nowhere",
		"symlink-out": "link",
	}
	for name, val := range cases {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			root := filepath.Join(parent, "project")
			mkdirs(t, parent, "outside/.git", "project/plain")
			if err := os.Symlink(filepath.Join(parent, "outside"), filepath.Join(root, "link")); err != nil {
				t.Fatal(err)
			}
			writeProjectJSON(t, root, `{"plansRepo":"`+val+`"}`)
			_, err := planhome.Resolve(root)
			if err == nil || errors.Is(err, planhome.ErrNoHome) {
				t.Fatalf("plansRepo %q: err = %v, want a configuration error", val, err)
			}
			if !strings.Contains(err.Error(), "plansRepo") {
				t.Errorf("error %q does not name plansRepo", err)
			}
		})
	}
}

func TestResolve_SC12_UnparseableProjectJSONIsAnError(t *testing.T) {
	root := t.TempDir()
	writeProjectJSON(t, root, `{not json`)
	if _, err := planhome.Resolve(root); err == nil || errors.Is(err, planhome.ErrNoHome) {
		t.Errorf("err = %v, want a parse error", err)
	}
}
