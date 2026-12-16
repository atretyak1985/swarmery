package srctree

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func names(es []Entry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Name
	}
	return out
}

func byName(es []Entry) map[string]Entry {
	m := map[string]Entry{}
	for _, e := range es {
		m[e.Name] = e
	}
	return m
}

func TestList_SortsDirsFirstCaseInsensitive(t *testing.T) {
	root := realDir(t)
	writeFile(t, filepath.Join(root, "b.txt"), "bb")
	writeFile(t, filepath.Join(root, "A.txt"), "a")
	writeFile(t, filepath.Join(root, "zeta", "x"), "")
	writeFile(t, filepath.Join(root, "Alpha", "x"), "")
	writeFile(t, filepath.Join(root, "beta", "x"), "")
	mkdir(t, filepath.Join(root, ".git"))

	es, err := List(root, "", LoadSecretMatcher(root), nil)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"Alpha", "beta", "zeta", "A.txt", "b.txt"}
	got := names(es)
	if len(got) != len(want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("names = %v, want %v", got, want)
		}
	}
	m := byName(es)
	if m["Alpha"].Type != "dir" || m["b.txt"].Type != "file" || m["b.txt"].Size != 2 {
		t.Errorf("types/sizes wrong: %+v", es)
	}
	for _, e := range es {
		if e.Status != nil || e.HasChanges {
			t.Errorf("%s: status/hasChanges must stay empty in phase 1: %+v", e.Name, e)
		}
	}
}

func TestList_MarksGitIgnored(t *testing.T) {
	root := realDir(t)
	gitInit(t, root)
	writeFile(t, filepath.Join(root, ".gitignore"), "node_modules/\n*.log\n")
	writeFile(t, filepath.Join(root, "node_modules", "pkg", "index.js"), "")
	writeFile(t, filepath.Join(root, "debug.log"), "")
	writeFile(t, filepath.Join(root, "src", "main.go"), "package main\n")
	writeFile(t, filepath.Join(root, "src", "trace.log"), "")

	es, err := List(root, "", LoadSecretMatcher(root), nil)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	m := byName(es)
	if !m["node_modules"].Ignored || !m["debug.log"].Ignored {
		t.Errorf("node_modules / debug.log not marked ignored: %+v", es)
	}
	if m["src"].Ignored || m["README.md"].Ignored || m[".gitignore"].Ignored {
		t.Errorf("tracked entries marked ignored: %+v", es)
	}
	if _, ok := m[".git"]; ok {
		t.Errorf(".git must never be listed: %+v", es)
	}

	sub, err := List(root, "src", LoadSecretMatcher(root), nil)
	if err != nil {
		t.Fatalf("List src: %v", err)
	}
	sm := byName(sub)
	if !sm["trace.log"].Ignored || sm["main.go"].Ignored {
		t.Errorf("src level ignore flags wrong: %+v", sub)
	}
}

// A nested repo inside a non-repo project root answers its own ignore rules.
func TestList_IgnoredUsesNearestRepo(t *testing.T) {
	proj := realDir(t)
	repo := filepath.Join(proj, "repoA")
	gitInit(t, repo)
	writeFile(t, filepath.Join(repo, ".gitignore"), "dist/\n")
	mkdir(t, filepath.Join(repo, "dist"))
	writeFile(t, filepath.Join(proj, "loose.txt"), "")

	es, err := List(proj, "repoA", LoadSecretMatcher(proj), nil)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !byName(es)["dist"].Ignored {
		t.Errorf("dist not ignored via the nested repo: %+v", es)
	}
	top, err := List(proj, "", LoadSecretMatcher(proj), nil)
	if err != nil {
		t.Fatalf("List top: %v", err)
	}
	for _, e := range top {
		if e.Ignored {
			t.Errorf("no repo above the project root, nothing is ignored: %+v", e)
		}
	}
}

func TestList_SymlinkAndSecret(t *testing.T) {
	root := realDir(t)
	writeFile(t, filepath.Join(root, ".env"), "TOKEN=x")
	writeFile(t, filepath.Join(root, "real.txt"), "hello")
	if err := os.Symlink(filepath.Join(root, "real.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	es, err := List(root, "", LoadSecretMatcher(root), nil)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	m := byName(es)
	if m["link.txt"].Type != "symlink" || m["link.txt"].Size != 0 {
		t.Errorf("symlink entry = %+v, want type symlink size 0", m["link.txt"])
	}
	if !m[".env"].Secret || m["real.txt"].Secret {
		t.Errorf("secret flags wrong: %+v", es)
	}
}

func TestList_RefusesEscapeAndFiles(t *testing.T) {
	root := realDir(t)
	writeFile(t, filepath.Join(root, "f.txt"), "")
	if _, err := List(root, "../", LoadSecretMatcher(root), nil); !errors.Is(err, ErrEscape) {
		t.Errorf("List ../ err = %v, want ErrEscape", err)
	}
	if _, err := List(root, "f.txt", LoadSecretMatcher(root), nil); !errors.Is(err, ErrNotDir) {
		t.Errorf("List on a file err = %v, want ErrNotDir", err)
	}
}

// With a Status, List marks changed files, flags directories holding a change,
// and adds deleted files as phantom entries.
func TestList_WithStatus(t *testing.T) {
	f := newWorktreeFixture(t)
	writeFile(t, filepath.Join(f.repo, "dir", "c.go"), "package dir\n\nvar C = 1\n")
	if err := os.Remove(filepath.Join(f.repo, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	root := newRoot(f.repo, f.repo, "main", KindCheckout, true)
	st, err := ComputeStatus(root, nil)
	if err != nil {
		t.Fatalf("ComputeStatus: %v", err)
	}
	es, err := List(root.Path, "", LoadSecretMatcher(root.Path), st)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	m := byName(es)
	if d := m["dir"]; !d.HasChanges || d.Status != nil {
		t.Errorf("dir = %+v, want hasChanges and no status", d)
	}
	if g, ok := m["gone.txt"]; !ok || g.Type != "file" || g.Status == nil || *g.Status != "deleted" {
		t.Errorf("gone.txt = %+v (present %v), want a deleted phantom file", g, ok)
	}
	if r := m["README.md"]; r.Status != nil || r.HasChanges {
		t.Errorf("README.md = %+v, want unchanged", r)
	}

	sub, err := List(root.Path, "dir", LoadSecretMatcher(root.Path), st)
	if err != nil {
		t.Fatalf("List(dir): %v", err)
	}
	if c := byName(sub)["c.go"]; c.Status == nil || *c.Status != "modified" {
		t.Errorf("dir/c.go = %+v, want modified", c)
	}
}
