package planhome

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
)

// GitRunner runs one git command in dir and returns its stdout. The seam lets a
// caller (or a test) decide how git is reached; NextNumber uses the git binary.
type GitRunner interface {
	Output(dir string, args ...string) ([]byte, error)
}

// execGit is the production GitRunner: the git binary, never prompting for
// credentials (a number must not wait on a terminal nobody watches).
type execGit struct{}

func (execGit) Output(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	return cmd.Output()
}

// defaultBranchRefs is the ladder the phase runs use to find the remote's
// default branch (phaserun's integrationBase): origin's HEAD, then origin/main.
// The first one that resolves is the default branch; none → the repo has no
// default branch to read, which is not an error.
var defaultBranchRefs = []string{"origin/HEAD", "origin/main"}

// planBranchPrefixes are the ref namespaces of plan branches (plan/NNN-slug),
// local and on origin. A plan on such a branch has taken its number even
// before it merges.
var planBranchPrefixes = []string{"refs/heads/plan/", "refs/remotes/origin/plan/"}

// NextNumber is the number a new plan in home gets: one past the largest
// NNN of any plan dir already taken, wherever it lives —
//
//   - the dirs under h.SpecsDir on disk (uncommitted drafts included);
//   - specs/ in the tree of the remote's default branch;
//   - specs/ in the tree of every plan/* branch, local and origin.
//
// Nothing anywhere → 1. A missing ref, or a tree with no specs/, contributes
// nothing rather than failing. It does not fetch: whether the remote refs are
// refreshed first is the caller's decision. Numbers a caller holds in memory
// for plans not yet on disk are the caller's to add on top.
func NextNumber(h Home) (int, error) {
	return nextNumber(h, execGit{})
}

func nextNumber(h Home, git GitRunner) (int, error) {
	highest, err := localMax(h.SpecsDir)
	if err != nil {
		return 0, err
	}
	if h.RepoRoot != "" {
		refs, err := numberedRefs(h.RepoRoot, git)
		if err != nil {
			return 0, err
		}
		for _, ref := range refs {
			if n := treeMax(h.RepoRoot, ref, git); n > highest {
				highest = n
			}
		}
	}
	return highest + 1, nil
}

// localMax is the largest plan number among the dirs under specsDir; a missing
// specs/ is 0.
func localMax(specsDir string) (int, error) {
	if specsDir == "" {
		return 0, nil
	}
	entries, err := os.ReadDir(specsDir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("planhome: read %s: %w", specsDir, err)
	}
	highest := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if n, _, ok := ParseDirName(e.Name()); ok && n > highest {
			highest = n
		}
	}
	return highest, nil
}

// numberedRefs lists the refs whose specs/ tree counts: the default branch
// (first of defaultBranchRefs that resolves) and every plan/* branch.
func numberedRefs(repo string, git GitRunner) ([]string, error) {
	var refs []string
	for _, ref := range defaultBranchRefs {
		if _, err := git.Output(repo, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			refs = append(refs, ref)
			break
		}
	}
	args := append([]string{"for-each-ref", "--format=%(refname)"}, planBranchPrefixes...)
	out, err := git.Output(repo, args...)
	if err != nil {
		return nil, fmt.Errorf("planhome: list plan branches in %s: %w", repo, err)
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if ref := strings.TrimSpace(sc.Text()); ref != "" && !strings.HasSuffix(ref, "/HEAD") {
			refs = append(refs, ref)
		}
	}
	return refs, nil
}

// treeMax is the largest plan number under specs/ in ref's tree. A ref git can
// no longer read, or a tree without specs/, is 0: one unreadable branch must
// not stop every new plan from getting a number.
func treeMax(repo, ref string, git GitRunner) int {
	out, err := git.Output(repo, "ls-tree", "-d", "--name-only", ref, "specs/")
	if err != nil {
		return 0
	}
	highest := 0
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if n, _, ok := ParseDirName(path.Base(strings.TrimSpace(sc.Text()))); ok && n > highest {
			highest = n
		}
	}
	return highest
}
