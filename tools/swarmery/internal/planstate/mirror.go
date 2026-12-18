package planstate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
)

// ErrNoDefaultBranch: the repository has no origin, or origin has no default
// branch the daemon could read (origin/HEAD, origin/main, origin/master).
var ErrNoDefaultBranch = errors.New("planstate: the repository has no default branch on origin")

// mirrorsDirName is the dir under the daemon's data dir that holds every
// mirror and every plan branch's working copy. The worktree janitor never
// touches anything below it (internal/wtjanitor).
const mirrorsDirName = "mirrors"

// MirrorsRoot is <data>/mirrors.
func MirrorsRoot(dataDir string) string { return filepath.Join(dataDir, mirrorsDirName) }

// MirrorDir is the mirror of repoRoot's default branch:
// <data>/mirrors/<first 12 hex of sha256(repoRoot)>.
func MirrorDir(dataDir, repoRoot string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(repoRoot)))
	return filepath.Join(MirrorsRoot(dataDir), hex.EncodeToString(sum[:])[:12])
}

// branchWorktreeDir is the working copy of plan branch plan/<id> of repoRoot:
// <mirror>-plan-<id>, beside the mirror.
func branchWorktreeDir(dataDir, repoRoot, id string) string {
	return MirrorDir(dataDir, repoRoot) + "-plan-" + id
}

// UnderMirrors reports whether p is a mirror, a plan branch's working copy or
// a path inside one, for any data dir named "mirrors" — the scanner and the
// janitor use it without knowing the daemon's data dir.
func UnderMirrors(p string) bool {
	clean := filepath.Clean(p)
	for dir := clean; ; {
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		if filepath.Base(parent) == mirrorsDirName && filepath.Base(filepath.Dir(parent)) == ".swarmery" {
			return true
		}
		dir = parent
	}
}

// Mirror is EnsureMirror with the default data dir.
func Mirror(h planhome.Home) (string, error) {
	return EnsureMirror(context.Background(), h, Deps{})
}

// EnsureMirror makes sure the mirror of h's repository exists and holds
// origin/<default> as the daemon's refs have it, and returns its dir. The
// mirror is a detached worktree of the repository in the daemon's data dir: it
// shares the repository's objects, so it costs no clone, and it never touches
// the operator's checkout — its branch, its index, its files. It does not
// fetch; RefreshMirror does.
func EnsureMirror(ctx context.Context, h planhome.Home, deps Deps) (string, error) {
	if h.RepoRoot == "" {
		return "", ErrNoDefaultBranch
	}
	unlock := lockRepo(h.RepoRoot)
	defer unlock()
	return ensureMirror(ctx, h, deps)
}

func ensureMirror(ctx context.Context, h planhome.Home, deps Deps) (string, error) {
	repo := h.RepoRoot
	ref, _, ok := defaultBranch(ctx, repo)
	if !ok {
		return "", ErrNoDefaultBranch
	}
	want, err := revParse(ctx, repo, ref)
	if err != nil {
		return "", fmt.Errorf("planstate: resolve %s: %w", ref, err)
	}
	dir := MirrorDir(deps.dataDir(), repo)

	if isWorktree(dir) {
		head, err := revParse(ctx, dir, "HEAD")
		if err == nil && head == want && clean(ctx, dir) {
			return dir, nil
		}
		// Moved on (or someone wrote into it): back to exactly the default
		// branch. The mirror is the daemon's own copy, never a place for work.
		if _, err := git(ctx, dir, "checkout", "--quiet", "--force", "--detach", want); err == nil {
			if _, err := git(ctx, dir, "clean", "-fdq"); err != nil {
				deps.logf("planstate: clean mirror %s: %v", dir, err)
			}
			return dir, nil
		} else {
			deps.logf("planstate: move mirror %s to %s: %v — recreating it", dir, want, err)
		}
	}

	// Absent, or not a usable worktree: drop whatever is left (a stale
	// registration, a half-made dir) and add it afresh. The dir is the
	// daemon's own, under <data>/mirrors.
	if _, err := git(ctx, repo, "worktree", "prune"); err != nil {
		deps.logf("planstate: worktree prune in %s: %v", repo, err)
	}
	if _, err := os.Stat(dir); err == nil {
		if _, err := git(ctx, repo, "worktree", "remove", "--force", dir); err != nil {
			if err := os.RemoveAll(dir); err != nil {
				return "", fmt.Errorf("planstate: clear stale mirror %s: %w", dir, err)
			}
			_, _ = git(ctx, repo, "worktree", "prune")
		}
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", fmt.Errorf("planstate: %w", err)
	}
	if _, err := git(ctx, repo, "worktree", "add", "--quiet", "--force", "--detach", dir, want); err != nil {
		return "", fmt.Errorf("planstate: add mirror %s: %w", dir, err)
	}
	return dir, nil
}

// RefreshMirror fetches origin and moves the mirror to the new default
// branch, making it first when it is missing. A failed fetch still leaves the
// mirror on the refs the daemon has, and is returned.
func RefreshMirror(ctx context.Context, h planhome.Home, deps Deps) error {
	if h.RepoRoot == "" {
		return ErrNoDefaultBranch
	}
	unlock := lockRepo(h.RepoRoot)
	defer unlock()
	fetchErr := fetch(ctx, h.RepoRoot)
	if fetchErr != nil {
		fetchErr = fmt.Errorf("planstate: fetch origin: %w", fetchErr)
	}
	_, err := ensureMirror(ctx, h, deps)
	return errors.Join(fetchErr, err)
}

// isWorktree reports whether dir is a git checkout (a linked worktree has a
// .git file).
func isWorktree(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// clean reports whether the worktree at dir has nothing modified or untracked.
func clean(ctx context.Context, dir string) bool {
	out, err := git(ctx, dir, "status", "--porcelain", "--untracked-files=normal")
	return err == nil && strings.TrimSpace(out) == ""
}
