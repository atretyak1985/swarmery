package phaserun

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// wipMaxFileBytes caps the size of one untracked file a teardown snapshot
// keeps. A run's scratch output can be a copied database; hashing that into
// the object store on every teardown would make it slow and the repo large,
// so such a file is left out and named in the log line instead. A var so a
// test can lower it.
var wipMaxFileBytes int64 = 50 << 20

// envGit is the optional part of the Git seam keepUncommitted needs
// (worktree.ExecGit implements it): a git call with GIT_INDEX_FILE pointed at
// a temporary index, so the checkout's real index is never written.
type envGit interface {
	RunEnv(dir string, env []string, args ...string) (string, error)
}

// WipRef is where a run's uncommitted work is kept when its checkout is torn
// down: one ref per run, never on the run branch.
func WipRef(phaseID int64, runUUID string) string {
	return fmt.Sprintf("refs/swarmery/wip/phase-%d/%s", phaseID, runUUID)
}

// keepUncommitted snapshots the uncommitted work of a run checkout — tracked
// edits and untracked files, minus the paths the worktree manager placed there
// itself and untracked files over wipMaxFileBytes — as a commit whose parent
// is the checkout's HEAD, and points WipRef at it. The checkout's files, its
// index and its branch are left exactly as they were. ref is "" when there is
// nothing of the run's to keep.
func (s *Service) keepUncommitted(phaseID int64, repoRoot string, acq worktree.Acquired, runUUID string) (ref string, err error) {
	if s.Git == nil || acq.Path == "" {
		return "", nil
	}
	if fi, statErr := os.Stat(acq.Path); statErr != nil || !fi.IsDir() {
		return "", nil // no checkout on disk, nothing to keep
	}
	status, err := s.Git.Run(acq.Path, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return "", fmt.Errorf("status of %s: %w", acq.Path, err)
	}
	placed := worktree.ManagerPlacedPaths(acq.Path)
	tracked, untracked := splitStatus(status, placed)
	if !tracked && len(untracked) == 0 {
		return "", nil
	}
	eg, ok := s.Git.(envGit)
	if !ok {
		return "", errors.New("the git seam cannot use a temporary index")
	}
	if strings.TrimSpace(runUUID) == "" {
		return "", errors.New("no run uuid to name the ref by")
	}

	excludes := append([]string(nil), placed...)
	var skipped []string
	for _, p := range untracked {
		rel := strings.Trim(p, `"`)
		fi, statErr := os.Lstat(filepath.Join(acq.Path, filepath.FromSlash(rel)))
		if statErr == nil && fi.Mode().IsRegular() && fi.Size() > wipMaxFileBytes {
			skipped = append(skipped, rel)
			excludes = append(excludes, rel)
		}
	}

	tmp, err := os.MkdirTemp("", "swarmery-wip-")
	if err != nil {
		return "", fmt.Errorf("temporary index dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(tmp, "index")}

	headOut, err := s.Git.Run(acq.Path, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", fmt.Errorf("resolve HEAD: %w", err)
	}
	head, err := lastSHA(headOut)
	if err != nil {
		return "", fmt.Errorf("resolve HEAD: %w", err)
	}
	if _, err := eg.RunEnv(acq.Path, env, "read-tree", head); err != nil {
		return "", fmt.Errorf("read-tree: %w", err)
	}
	addArgs := []string{"add", "-A", "--", "."}
	for _, ex := range s.notIgnored(acq.Path, excludes) {
		addArgs = append(addArgs, ":(exclude,literal)"+ex)
	}
	if _, err := eg.RunEnv(acq.Path, env, addArgs...); err != nil {
		return "", fmt.Errorf("add to the temporary index: %w", err)
	}
	treeOut, err := eg.RunEnv(acq.Path, env, "write-tree")
	if err != nil {
		return "", fmt.Errorf("write-tree: %w", err)
	}
	tree, err := lastSHA(treeOut)
	if err != nil {
		return "", fmt.Errorf("write-tree: %w", err)
	}
	headTreeOut, err := s.Git.Run(acq.Path, "rev-parse", head+"^{tree}")
	if err != nil {
		return "", fmt.Errorf("resolve HEAD's tree: %w", err)
	}
	if headTree, _ := lastSHA(headTreeOut); headTree == tree {
		// Everything that differed was excluded: placed paths or files over the cap.
		if len(skipped) > 0 {
			log.Printf("phaserun: phase=%d run %s: nothing kept; not kept (over %d bytes): %s",
				phaseID, runUUID, wipMaxFileBytes, strings.Join(skipped, ", "))
		}
		return "", nil
	}
	changed := 0
	if out, err := s.Git.Run(acq.Path, "diff-tree", "-r", "--name-only", "--no-commit-id", head, tree); err == nil {
		for _, line := range strings.Split(out, "\n") {
			if strings.TrimSpace(line) != "" {
				changed++
			}
		}
	}

	msg := fmt.Sprintf("wip: phase %d run %s, uncommitted at teardown", phaseID, runUUID)
	commitArgs := []string{"commit-tree", "--no-gpg-sign", tree, "-p", head, "-m", msg}
	commitOut, err := s.Git.Run(acq.Path, commitArgs...)
	if err != nil {
		// No configured identity: retry once under the daemon's own.
		commitOut, err = s.Git.Run(acq.Path, append([]string{"-c", "user.name=swarmery", "-c", "user.email=swarmery@localhost"}, commitArgs...)...)
	}
	if err != nil {
		return "", fmt.Errorf("commit-tree: %w", err)
	}
	sha, err := lastSHA(commitOut)
	if err != nil {
		return "", fmt.Errorf("commit-tree: %w", err)
	}
	ref = WipRef(phaseID, runUUID)
	refDir := repoRoot
	if refDir == "" {
		refDir = acq.Path
	}
	if _, err := s.Git.Run(refDir, "update-ref", ref, sha); err != nil {
		return "", fmt.Errorf("update-ref %s: %w", ref, err)
	}
	line := fmt.Sprintf("phaserun: phase=%d kept %d uncommitted path(s) of run %s as %s", phaseID, changed, runUUID, ref)
	if len(skipped) > 0 {
		line += fmt.Sprintf("; not kept (over %d bytes): %s", wipMaxFileBytes, strings.Join(skipped, ", "))
	}
	log.Print(line)
	return ref, nil
}

// notIgnored drops the paths git already ignores (and does not track) from
// paths: `add -A` skips those on its own, and naming an ignored path even in
// an exclude pathspec makes `git add` refuse.
func (s *Service) notIgnored(dir string, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	// Exit 1 means none is ignored; the output is then empty and every path stays.
	out, _ := s.Git.Run(dir, append([]string{"check-ignore", "--"}, paths...)...)
	ignored := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if l := strings.TrimSpace(line); l != "" {
			ignored[l] = true
		}
	}
	var keep []string
	for _, p := range paths {
		if !ignored[p] {
			keep = append(keep, p)
		}
	}
	return keep
}

// lastSHA reads the object name a plumbing command printed: the last non-empty
// line of its output (the seam returns stdout and stderr combined, so a
// warning may precede it), which must be a hex object id.
func lastSHA(out string) (string, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if len(last) < 40 || strings.Trim(last, "0123456789abcdef") != "" {
		return "", fmt.Errorf("no object id in %q", out)
	}
	return last, nil
}

// keepThenRemove tears down a run checkout: its uncommitted work is kept in
// WipRef first, then the worktree goes (keeping the branch). A failure to keep
// is logged and the removal still happens — the teardown must never hold the
// slot release. ref is "" when nothing was kept.
func (s *Service) keepThenRemove(phaseID int64, repoRoot string, acq worktree.Acquired, runUUID string) (ref string) {
	ref, err := s.keepUncommitted(phaseID, repoRoot, acq, runUUID)
	if err != nil {
		log.Printf("warning: phaserun: phase=%d could not keep the uncommitted work of run %s in %s: %v", phaseID, runUUID, acq.Path, err)
	}
	s.removeWorktree(repoRoot, acq)
	return ref
}

// noteWipRef appends where the run's uncommitted work was kept to the run's
// stored detail. Only a run that ended with a detail gets the note; a run
// that settled without one keeps an empty run_error, and its ref is in the
// log line.
func (s *Service) noteWipRef(phaseID int64, runUUID, ref string) {
	if ref == "" || s.DB == nil {
		return
	}
	if _, err := s.DB.Exec(`
		UPDATE epic_phases
		   SET run_error = run_error || ?
		 WHERE id=? AND run_session_uuid=? AND COALESCE(run_error, '') <> ''`,
		" — uncommitted work kept as "+ref, phaseID, runUUID); err != nil {
		log.Printf("warning: phaserun: phase=%d note wip ref %s on run %s: %v", phaseID, ref, runUUID, err)
	}
}
