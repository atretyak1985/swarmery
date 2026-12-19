package worktree

// The branch half of the phase document (phase 13, SC-19). A phase of a plan
// already merged into the default branch does not need a lent copy: its
// document is a tracked file of every worktree cut from that branch, at
// specs/<id>/<doc>. The executor edits it there and commits it with its code,
// and what it leaves uncommitted the daemon commits here — exactly that one
// file, so the run's branch carries the doc's progress in the same history as
// the code and the phase's PR lands both.
//
// The lend (plandoc.go) is untouched by this file: every run that is not in the
// branch mode still lends and copies back exactly as before.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CommitDoc commits relPath — and nothing else — in the worktree at
// worktreeDir, with message. A file with no change against HEAD is
// changed=false and no commit is made. Every other change in the tree or the
// index stays exactly as it was: the commit takes the file's content alone
// (`git commit --only`), so a half-staged executor change is never swept into a
// daemon commit.
//
// relPath must be a local path inside the worktree (no "..", not absolute) that
// does not resolve through a symlink. Pre-commit hooks are skipped: the daemon's
// commit of a markdown file must not hang on, or be refused by, a hook meant for
// code; the executor's own commits ran them.
func CommitDoc(ctx context.Context, worktreeDir, relPath, message string) (changed bool, err error) {
	rel, err := docRel(relPath)
	if err != nil {
		return false, err
	}
	if worktreeDir == "" {
		return false, fmt.Errorf("worktree: commit %s: no worktree", rel)
	}
	if err := checkNoSymlink(worktreeDir, rel); err != nil {
		return false, fmt.Errorf("worktree: commit %s: %w", rel, err)
	}
	st, err := docGit(ctx, worktreeDir, "status", "--porcelain", "--untracked-files=all", "--", rel)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(st) == "" {
		return false, nil
	}
	// A file git does not know yet (the final phase's SUMMARY.md) must be added
	// before `commit --only` can name it; for a tracked one this stages the same
	// content the commit takes.
	if _, err := docGit(ctx, worktreeDir, "add", "--", rel); err != nil {
		return false, err
	}
	if _, err := docGit(ctx, worktreeDir, "commit", "--quiet", "--no-verify", "--only", "-m", message, "--", rel); err != nil {
		return false, err
	}
	return true, nil
}

// ReadDoc reads relPath in the worktree: a regular file reached without a
// symlink, at most maxPlanDocBytes.
func ReadDoc(worktreeDir, relPath string) ([]byte, error) {
	rel, err := docRel(relPath)
	if err != nil {
		return nil, err
	}
	if err := checkNoSymlink(worktreeDir, rel); err != nil {
		return nil, err
	}
	data, err := readRegular(filepath.Join(worktreeDir, rel), maxPlanDocBytes)
	if err != nil {
		return nil, err
	}
	if len(data) > maxPlanDocBytes {
		return nil, fmt.Errorf("worktree: %s exceeds %d bytes", rel, maxPlanDocBytes)
	}
	return data, nil
}

// WriteDoc overwrites relPath in the worktree with data, never through a
// symlink. The file must exist: the daemon rewrites a document the run has, it
// does not plant new ones.
func WriteDoc(worktreeDir, relPath string, data []byte) error {
	rel, err := docRel(relPath)
	if err != nil {
		return err
	}
	if err := checkNoSymlink(worktreeDir, rel); err != nil {
		return err
	}
	p := filepath.Join(worktreeDir, rel)
	if _, err := os.Lstat(p); err != nil {
		return err
	}
	f, err := openNoFollowWrite(p, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// docRel validates a worktree-relative document path and returns it cleaned.
func docRel(relPath string) (string, error) {
	if strings.TrimSpace(relPath) == "" || filepath.IsAbs(relPath) || !filepath.IsLocal(relPath) {
		return "", fmt.Errorf("worktree: %q is not a path inside the worktree", relPath)
	}
	return filepath.Clean(relPath), nil
}

// docGit runs git in dir with prompts off and returns its stdout.
func docGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return string(out), fmt.Errorf("worktree: git %s in %s: %w: %s", strings.Join(args, " "), dir, err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
