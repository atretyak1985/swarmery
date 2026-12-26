package phaserun

// The check checkout sweep (plan 102, phase 2, SC-4): a check checkout
// (checkcheckout.go) lives only while an open [MANUAL] criterion of its phase
// needs it. The sweep finds every <worktree root>/<slug>/check-<digits> on disk
// and removes the ones nothing needs and that hold no work. Work is never lost
// (AD-5): a checkout with a modified tracked file, an untracked non-ignored
// file, a HEAD other than the commit the daemon prepared, or a process or live
// session inside is kept — and so is one about which any of these questions
// cannot be answered. An error always means keep. Removal is plain
// `git worktree remove`, never --force, so git itself refuses anything unclean;
// git-ignored files (build output) go with the directory.
//
// Candidates are found on disk, not in the database, and their repository comes
// from the checkout's own `git rev-parse --git-common-dir`: a phase row that was
// deleted or re-keyed leaves a checkout no query would find.

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// CheckCheckoutSweepInterval is how often the daemon runs CheckCheckoutSweep:
// it rides the TDD/verify sweep ticker.
const CheckCheckoutSweepInterval = TDDSweepInterval

// checkPrefix is the directory-name prefix of a check checkout (checkTaskName).
const checkPrefix = "check-"

// rootDirer is the part of *worktree.Manager that names the worktree root.
type rootDirer interface {
	RootDir() (string, error)
}

// checkCandidate is one check-<id> directory under the worktree root.
type checkCandidate struct {
	path    string
	phaseID int64
}

// CheckCheckoutSweep removes every check checkout no open [MANUAL] criterion
// needs and that holds no work. removed lists the paths it removed. err is only
// a failure to find the candidates; a candidate that cannot be judged is kept
// and logged, and a panic while judging one is recovered and keeps it, so the
// passes sharing the daemon's ticker always run.
func (s *Service) CheckCheckoutSweep(_ time.Time) (removed []string, err error) {
	cands, err := s.checkCandidates()
	if err != nil {
		return nil, err
	}
	for _, c := range cands {
		if s.sweepCheckCheckout(c) {
			removed = append(removed, c.path)
		}
	}
	return removed, nil
}

// checkCandidates lists <root>/*/check-<digits> directories (not symlinks). The
// name must be exactly check- followed by a phase id in canonical decimal form,
// so no other worktree (phase-<id>, plan-<id>, an agent's) is ever a candidate.
func (s *Service) checkCandidates() ([]checkCandidate, error) {
	rd, ok := s.Wt.(rootDirer)
	if s.Wt == nil || !ok || s.Git == nil {
		return nil, nil
	}
	root, err := rd.RootDir()
	if err != nil {
		return nil, fmt.Errorf("check checkout sweep: worktree root: %w", err)
	}
	matches, err := filepath.Glob(filepath.Join(root, "*", checkPrefix+"*"))
	if err != nil {
		return nil, fmt.Errorf("check checkout sweep: %w", err)
	}
	var cands []checkCandidate
	for _, p := range matches {
		id, ok := checkPhaseID(filepath.Base(p))
		if !ok {
			continue
		}
		st, err := os.Lstat(p)
		if err != nil || !st.IsDir() {
			continue
		}
		cands = append(cands, checkCandidate{path: p, phaseID: id})
	}
	return cands, nil
}

// checkPhaseID parses check-<id>; ok only when the name is exactly checkTaskName(id).
func checkPhaseID(name string) (int64, bool) {
	digits, ok := strings.CutPrefix(name, checkPrefix)
	if !ok || digits == "" {
		return 0, false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || id <= 0 || checkTaskName(id) != name {
		return 0, false
	}
	return id, true
}

// sweepCheckCheckout judges one candidate and removes it when nothing keeps it.
// It holds the same per-checkout mutex PrepareCheckCheckout does, but never waits
// for it: a prepare in progress keeps the checkout until the next tick.
func (s *Service) sweepCheckCheckout(c checkCandidate) (removed bool) {
	defer func() {
		if r := recover(); r != nil {
			removed = false
			s.logCheckKept(c.path, fmt.Sprintf("the sweep panicked: %v", r))
		}
	}()
	mu := checkLock(c.path)
	if !mu.TryLock() {
		return false // a prepare holds it; the next tick decides
	}
	defer mu.Unlock()

	root, reason := s.checkKeepReason(c)
	if reason != "" {
		s.logCheckKept(c.path, reason)
		return false
	}
	if err := s.removeCheckCheckout(root, c); err != nil {
		s.logCheckKept(c.path, err.Error())
		return false
	}
	s.checkKept.Delete(c.path)
	log.Printf("phaserun: check checkout sweep: removed %s (phase=%d: no open manual check needs it)", c.path, c.phaseID)
	return true
}

// checkKeepReason answers why the checkout stays, "" when nothing keeps it. root
// is the checkout's repository (its main work tree, or the bare repository).
func (s *Service) checkKeepReason(c checkCandidate) (root, reason string) {
	// 1. An open [MANUAL] criterion of a live plan still needs it.
	needed, err := s.checkNeeded(c.phaseID)
	if err != nil {
		return "", fmt.Sprintf("cannot read phase=%d: %v", c.phaseID, err)
	}
	if needed {
		return "", "an open manual check needs it"
	}

	root, err = s.checkRepoRoot(c.path)
	if err != nil {
		return "", err.Error()
	}
	listed, _, err := s.checkListed(root, c.path)
	if err != nil {
		return "", err.Error()
	}
	if !listed {
		return "", "not a registered worktree of " + root
	}

	// 2. Unsaved work: a modified tracked file or an untracked, non-ignored one.
	files, err := s.checkDirtyFiles(c.path)
	if err != nil {
		return "", err.Error()
	}
	if len(files) > 0 {
		return "", "it holds unsaved work: " + strings.Join(files, ", ")
	}

	// 3. A HEAD other than the commit the daemon prepared there.
	head := s.headOf(c.path)
	if head == "" {
		return "", "cannot read its HEAD"
	}
	ref := CheckCheckoutRef(c.phaseID)
	out, err := s.Git.Run(root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	recorded := strings.TrimSpace(out)
	if err != nil || recorded == "" {
		return "", ref + " is missing, so its commit cannot be told apart from work made there"
	}
	if head != recorded {
		return "", fmt.Sprintf("its HEAD %s is not the prepared %s", shortSHA(head), shortSHA(recorded))
	}

	// 4. A process or a live session inside.
	if s.Busy == nil {
		return "", "no process check is wired"
	}
	busy, err := s.Busy(c.path)
	if err != nil {
		return "", fmt.Sprintf("cannot tell whether anything runs inside: %v", err)
	}
	if busy {
		return "", "a process or a session is inside"
	}
	return root, ""
}

// checkNeeded: the phase exists, its plan is not archived and it has an open
// [MANUAL] criterion. A missing phase row (deleted, re-keyed) or plan row is
// not needed; a database error is returned and keeps the checkout.
func (s *Service) checkNeeded(phaseID int64) (bool, error) {
	var manualOpen int
	var gone bool
	err := s.DB.QueryRow(`
		SELECT COALESCE(e.criteria_manual_open, 0),
		       t.id IS NULL OR t.archived_at IS NOT NULL
		  FROM epic_phases e
		  LEFT JOIN tasks t ON t.id = e.workspace_task_id
		 WHERE e.id = ?`, phaseID).Scan(&manualOpen, &gone)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !gone && manualOpen > 0, nil
}

// checkRepoRoot is the repository the checkout belongs to, from its own
// --git-common-dir: the main work tree for <repo>/.git, the directory itself
// for a bare repository. A checkout that IS that work tree is refused.
func (s *Service) checkRepoRoot(path string) (string, error) {
	out, err := s.Git.Run(path, "rev-parse", "--git-common-dir")
	common := strings.TrimSpace(out)
	if err != nil || common == "" {
		return "", fmt.Errorf("cannot find its repository: %v", err)
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(path, common)
	}
	root := filepath.Clean(common)
	if filepath.Base(root) == ".git" {
		root = filepath.Dir(root)
	}
	if sameWorktreeDir(root, path) {
		return "", fmt.Errorf("it is the main work tree of its repository, not a check checkout")
	}
	return root, nil
}

// removeCheckCheckout unlocks the checkout, removes it without --force and
// deletes its ref. A refused removal locks it again.
func (s *Service) removeCheckCheckout(root string, c checkCandidate) error {
	_, locked, err := s.checkListed(root, c.path)
	if err != nil {
		return err
	}
	if locked {
		if out, err := s.Git.Run(root, "worktree", "unlock", c.path); err != nil {
			return fmt.Errorf("unlock: %v: %s", err, strings.TrimSpace(out))
		}
	}
	if out, err := s.Git.Run(root, "worktree", "remove", c.path); err != nil {
		if lockOut, lockErr := s.Git.Run(root, "worktree", "lock", "--reason", checkLockReason, c.path); lockErr != nil {
			log.Printf("warning: phaserun: check checkout sweep: relock %s: %v: %s", c.path, lockErr, strings.TrimSpace(lockOut))
		}
		return fmt.Errorf("git refused to remove it: %v: %s", err, strings.TrimSpace(out))
	}
	ref := CheckCheckoutRef(c.phaseID)
	if out, err := s.Git.Run(root, "update-ref", "-d", ref); err != nil {
		log.Printf("warning: phaserun: check checkout sweep: removed %s but not %s: %v: %s", c.path, ref, err, strings.TrimSpace(out))
	}
	return nil
}

// logCheckKept logs a kept checkout only when its reason changed since the last
// tick.
func (s *Service) logCheckKept(path, reason string) {
	if prev, ok := s.checkKept.Load(path); ok && prev.(string) == reason {
		return
	}
	s.checkKept.Store(path, reason)
	log.Printf("phaserun: check checkout sweep: keeping %s: %s", path, reason)
}
