package srctree

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wtjanitor"
)

// fakeLister returns the main checkout (and any extras) for each repo, or an
// error for the repos named in fail.
type fakeLister struct {
	extra map[string][]wtjanitor.Worktree
	fail  map[string]bool
	calls []string
}

func (f *fakeLister) List(repo string) ([]wtjanitor.Worktree, error) {
	f.calls = append(f.calls, repo)
	if f.fail[repo] {
		return nil, errors.New("boom")
	}
	out := []wtjanitor.Worktree{{Path: repo, Branch: "main", IsMain: true}}
	return append(out, f.extra[repo]...), nil
}

func kinds(rs []Root) map[string]int {
	m := map[string]int{}
	for _, r := range rs {
		m[r.Kind]++
	}
	return m
}

// A project dir that is not a repo itself, holding two nested repos (depth 1
// and depth 2), plus repos under node_modules and a dot-dir that must be skipped.
func TestRoots_MultiRepo(t *testing.T) {
	proj := realDir(t)
	repoA := filepath.Join(proj, "repoA")
	repoB := filepath.Join(proj, "group", "repoB")
	mkdir(t, filepath.Join(repoA, ".git"))
	mkdir(t, filepath.Join(repoB, ".git"))
	mkdir(t, filepath.Join(proj, "node_modules", "pkg", ".git"))
	mkdir(t, filepath.Join(proj, ".cache", "repoC", ".git"))
	mkdir(t, filepath.Join(proj, "a", "b", "tooDeep", ".git"))

	wl := &fakeLister{}
	rs, err := Roots(proj, wl)
	if err != nil {
		t.Fatalf("Roots: %v", err)
	}
	k := kinds(rs)
	if len(rs) != 3 || k["project"] != 1 || k["checkout"] != 2 {
		t.Fatalf("roots = %+v, want 1 project + 2 checkout", rs)
	}
	if rs[0].Kind != "project" || rs[0].Path != proj || rs[0].Repo != "" {
		t.Errorf("first root = %+v, want the project root with empty repo", rs[0])
	}
	got := map[string]Root{}
	for _, r := range rs[1:] {
		got[r.Path] = r
	}
	for _, repo := range []string{repoA, repoB} {
		r, ok := got[repo]
		if !ok {
			t.Errorf("missing checkout %s in %+v", repo, rs)
			continue
		}
		if r.Repo != repo || !r.IsMain || r.Branch != "main" {
			t.Errorf("checkout %+v: want Repo=%s IsMain Branch=main", r, repo)
		}
	}
	seen := map[string]bool{}
	for _, r := range rs {
		if len(r.ID) != 12 {
			t.Errorf("id %q: want 12 hex chars", r.ID)
		}
		if seen[r.ID] {
			t.Errorf("duplicate id %q", r.ID)
		}
		seen[r.ID] = true
	}
}

func TestRoots_IDIsStable(t *testing.T) {
	proj := realDir(t)
	mkdir(t, filepath.Join(proj, "r", ".git"))
	a, _ := Roots(proj, &fakeLister{})
	b, _ := Roots(proj, &fakeLister{})
	if len(a) != len(b) || a[0].ID != b[0].ID || a[1].ID != b[1].ID {
		t.Fatalf("ids differ across calls: %+v vs %+v", a, b)
	}
}

// A repo whose worktree listing fails is logged and skipped; the rest stay.
func TestRoots_ListErrorSkipsOnlyThatRepo(t *testing.T) {
	proj := realDir(t)
	good := filepath.Join(proj, "good")
	bad := filepath.Join(proj, "bad")
	mkdir(t, filepath.Join(good, ".git"))
	mkdir(t, filepath.Join(bad, ".git"))
	rs, err := Roots(proj, &fakeLister{fail: map[string]bool{bad: true}})
	if err != nil {
		t.Fatalf("Roots: %v", err)
	}
	k := kinds(rs)
	if k["project"] != 1 || k["checkout"] != 1 {
		t.Fatalf("roots = %+v, want project + the good checkout", rs)
	}
	for _, r := range rs {
		if r.Path == bad {
			t.Fatalf("the failing repo leaked into roots: %+v", r)
		}
	}
}

// The project itself is a repo: it is the one checkout, and each linked
// worktree is a worktree root.
func TestRoots_SingleRepoWithWorktree(t *testing.T) {
	proj := realDir(t)
	wtDir := filepath.Join(realDir(t), "wt1")
	gitInit(t, proj)
	gitRun(t, proj, "worktree", "add", "-q", "-b", "feature", wtDir)

	rs, err := Roots(proj, wtjanitor.RepoGit{})
	if err != nil {
		t.Fatalf("Roots: %v", err)
	}
	if len(rs) != 2 {
		t.Fatalf("roots = %+v, want checkout + worktree", rs)
	}
	if rs[0].Kind != "checkout" || rs[0].Path != proj || !rs[0].IsMain || rs[0].Repo != proj || rs[0].Branch != "main" {
		t.Errorf("rs[0] = %+v, want main checkout of %s on main", rs[0], proj)
	}
	if rs[1].Kind != "worktree" || rs[1].Path != wtDir || rs[1].IsMain || rs[1].Repo != proj || rs[1].Branch != "feature" {
		t.Errorf("rs[1] = %+v, want worktree %s on feature", rs[1], wtDir)
	}
}

// .git as a FILE (a linked worktree registered as the project) still counts.
func TestRoots_GitFileCountsAsRepo(t *testing.T) {
	proj := realDir(t)
	writeFile(t, filepath.Join(proj, ".git"), "gitdir: /elsewhere\n")
	rs, err := Roots(proj, &fakeLister{})
	if err != nil {
		t.Fatalf("Roots: %v", err)
	}
	if len(rs) != 1 || rs[0].Kind != "checkout" || rs[0].Path != proj {
		t.Fatalf("roots = %+v, want the single checkout", rs)
	}
}

func TestRoots_MissingProject(t *testing.T) {
	if _, err := Roots(filepath.Join(realDir(t), "gone"), &fakeLister{}); err == nil {
		t.Fatal("want an error for a project path that does not exist")
	}
}
