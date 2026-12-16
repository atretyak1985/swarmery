package srctree

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wtjanitor"
)

// Root is one browsable checkout of a project.
type Root struct {
	ID     string `json:"id"`     // first 12 hex of sha256(abs path) — stable
	Path   string `json:"path"`   // absolute
	Repo   string `json:"repo"`   // abs path of the repo's main checkout; "" for Kind=project
	Branch string `json:"branch"` // "" — detached (or unknown)
	Kind   string `json:"kind"`   // "project" | "checkout" | "worktree"
	IsMain bool   `json:"isMain"`
}

const (
	KindProject  = "project"
	KindCheckout = "checkout"
	KindWorktree = "worktree"
)

// WorktreeLister enumerates a repository's worktrees, main checkout first.
// wtjanitor.RepoGit satisfies it.
type WorktreeLister interface {
	List(repoRoot string) ([]wtjanitor.Worktree, error)
}

// repoScanDepth bounds how deep below a non-repo project root Roots looks
// for nested repositories.
const repoScanDepth = 2

// Roots discovers every checkout the source browser may show for a project.
//
// A project that is itself a repository (.git dir or file) yields that
// checkout first, then the repository's other worktrees. Otherwise the
// project root is a Kind=project root, followed by every repository found at
// depth ≤ 2 (node_modules and dot-dirs skipped) with its worktrees. A repo
// whose worktree listing fails is logged and skipped; the rest stay.
func Roots(projectPath string, wl WorktreeLister) ([]Root, error) {
	proj := filepath.Clean(projectPath)
	st, err := os.Stat(proj)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("srctree: project %s: %w", proj, ErrNotDir)
	}

	if isRepo(proj) {
		rs, err := repoRoots(proj, wl)
		if err != nil {
			// The project itself is the repo: without it there is nothing to
			// browse, so fall back to the checkout alone, minus its worktrees.
			log.Printf("srctree: list worktrees %s: %v", proj, err)
			return []Root{newRoot(proj, proj, "", KindCheckout, true)}, nil
		}
		return rs, nil
	}

	out := []Root{newRoot(proj, "", "", KindProject, false)}
	for _, repo := range findRepos(proj, repoScanDepth) {
		rs, err := repoRoots(repo, wl)
		if err != nil {
			log.Printf("srctree: list worktrees %s: %v", repo, err)
			continue
		}
		out = append(out, rs...)
	}
	return dedupe(out), nil
}

// repoRoots lists one repository's checkouts: the entry for repo itself first
// (Kind checkout), then every other live worktree in git's order.
func repoRoots(repo string, wl WorktreeLister) ([]Root, error) {
	wts, err := wl.List(repo)
	if err != nil {
		return nil, err
	}
	realRepo := evalOr(repo)

	mainPath := repo
	for _, wt := range wts {
		if wt.IsMain && wt.Path != "" {
			if evalOr(wt.Path) != realRepo {
				mainPath = wt.Path
			}
			break
		}
	}

	self := newRoot(repo, mainPath, "", KindCheckout, mainPath == repo)
	var rest []Root
	for _, wt := range wts {
		if wt.Path == "" {
			continue
		}
		if evalOr(wt.Path) == realRepo {
			self.Branch = wt.Branch
			self.IsMain = wt.IsMain
			continue
		}
		if !dirExists(wt.Path) {
			continue // registered but gone (prunable): nothing to browse
		}
		kind := KindWorktree
		if wt.IsMain {
			kind = KindCheckout
		}
		rest = append(rest, newRoot(wt.Path, mainPath, wt.Branch, kind, wt.IsMain))
	}
	return append([]Root{self}, rest...), nil
}

// findRepos returns every directory below proj, at most depth levels down,
// that holds a .git entry. It does not descend into a repo it found, nor into
// node_modules or dot-directories. Sorted by path.
func findRepos(proj string, depth int) []string {
	var out []string
	var walk func(dir string, level int)
	walk = func(dir string, level int) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range ents {
			name := e.Name()
			if !e.IsDir() || strings.HasPrefix(name, ".") || name == "node_modules" {
				continue
			}
			child := filepath.Join(dir, name)
			if isRepo(child) {
				out = append(out, child)
				continue
			}
			if level < depth {
				walk(child, level+1)
			}
		}
	}
	walk(proj, 1)
	sort.Strings(out)
	return out
}

func isRepo(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// evalOr is EvalSymlinks with the cleaned input as the fallback.
func evalOr(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

func newRoot(path, repo, branch, kind string, isMain bool) Root {
	return Root{ID: RootID(path), Path: path, Repo: repo, Branch: branch, Kind: kind, IsMain: isMain}
}

// RootID is the stable id of a root: the first 12 hex of sha256(abs path).
func RootID(path string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(path)))
	return hex.EncodeToString(sum[:])[:12]
}

func dedupe(rs []Root) []Root {
	seen := make(map[string]bool, len(rs))
	out := rs[:0]
	for _, r := range rs {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		out = append(out, r)
	}
	return out
}
