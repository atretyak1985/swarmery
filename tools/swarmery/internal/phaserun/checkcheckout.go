package phaserun

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The check checkout (plan 102): one detached, locked worktree per phase at
// <worktree root>/<project slug>/check-<phaseId>, holding the code the phase's
// [MANUAL] checks need — the run branch while the phase is unmerged, the default
// branch once it is merged or never ran (AD-2). It is created through the Git
// seam, not Acquire, which always creates a branch (AD-1): detached, it never
// holds swarm/phase-<id> checked out, so it blocks neither a run nor the branch
// cleanup after a merge. The prepared commit is recorded under
// CheckCheckoutRef (AD-3), which keeps it from being garbage-collected and tells
// a commit made in the checkout apart from the one the daemon put there. The
// worktree is locked (AD-4), which the janitor and wtcleanup already skip.
// Nothing here writes to the operator's checkout or to any branch.

// What the check checkout holds: the phase's run branch or the default branch.
const (
	CheckRefRunBranch     = "run-branch"
	CheckRefDefaultBranch = "default-branch"
)

// checkLockReason is the `git worktree lock --reason` of every check checkout.
const checkLockReason = "swarmery manual check"

// maxCheckDirtyFiles caps the paths a dirty refusal and a description list.
const maxCheckDirtyFiles = 20

var (
	// ErrCheckCheckoutMoved: the checkout's HEAD is not the commit the daemon
	// prepared — somebody committed or checked something else out there. Nothing
	// was changed (409 check-checkout-moved).
	ErrCheckCheckoutMoved = errors.New("the check checkout's HEAD is not the commit swarmery prepared there")
	// ErrCheckCheckoutDirty is what a *CheckCheckoutDirtyError unwraps to
	// (409 check-checkout-dirty).
	ErrCheckCheckoutDirty = errors.New("the check checkout holds unsaved work")
	// ErrCheckPathForeign: the checkout's path holds a directory that is not a
	// worktree of the phase's repository. It is left alone.
	ErrCheckPathForeign = errors.New("the check checkout's path holds a directory that is not a worktree of this repository")
)

// CheckCheckoutDirtyError: the checkout has a modified tracked file or an
// untracked, non-ignored one. Files lists at most maxCheckDirtyFiles of them.
type CheckCheckoutDirtyError struct {
	Path  string
	Files []string
}

func (e *CheckCheckoutDirtyError) Error() string {
	return fmt.Sprintf("%v at %s: %s", ErrCheckCheckoutDirty, e.Path, strings.Join(e.Files, ", "))
}

func (e *CheckCheckoutDirtyError) Unwrap() error { return ErrCheckCheckoutDirty }

// CheckCheckout describes a phase's check checkout — the body of both routes.
// Fetched says whether THIS answer reached the remote: a description never
// fetches, so it is false there.
type CheckCheckout struct {
	Exists   bool   `json:"exists"`
	Path     string `json:"path"`
	RepoRoot string `json:"repoRoot"`
	// Ref is the ref the commit was taken from: `origin/swarm/phase-12`,
	// `swarm/phase-12`, `origin/main`, or the repository's current branch.
	Ref     string `json:"ref"`
	RefKind string `json:"refKind"`
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	Fetched bool   `json:"fetched"`
	// DirtyFiles is what `git status --porcelain --untracked-files=all` lists in
	// the checkout, at most maxCheckDirtyFiles paths; empty after a prepare.
	DirtyFiles []string `json:"dirtyFiles"`
}

// CheckCheckoutRef records the commit the daemon prepared in a phase's check
// checkout, beside refs/swarmery/{attempts,landed,wip}.
func CheckCheckoutRef(phaseID int64) string {
	return "refs/swarmery/check/phase-" + strconv.FormatInt(phaseID, 10)
}

// checkTaskName is the check checkout's directory name under the project slug.
func checkTaskName(phaseID int64) string {
	return "check-" + strconv.FormatInt(phaseID, 10)
}

// checkLocks serializes preparing one checkout: a second click for the same
// phase waits for the first. Keyed by the checkout's path, which is one per
// phase of one project.
var checkLocks sync.Map

func checkLock(path string) *sync.Mutex {
	m, _ := checkLocks.LoadOrStore(path, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// checkoutPather is the part of *worktree.Manager that names a worktree's path.
type checkoutPather interface {
	Path(projectSlug, taskID string) (string, error)
}

// checkTarget resolves the phase, its repository (runRoot, so a multi-repo phase
// resolves its own) and the checkout's path.
func (s *Service) checkTarget(phaseID int64) (info phaseInfo, root, path string, err error) {
	info, err = s.loadPhase(phaseID)
	if err != nil {
		return info, "", "", err
	}
	pather, ok := s.Wt.(checkoutPather)
	if s.Wt == nil || !ok || s.Git == nil {
		return info, "", "", ErrNoWorktrees
	}
	if info.ProjectPath == "" {
		return info, "", "", ErrNoPath
	}
	if root, err = s.runRoot(info); err != nil {
		return info, "", "", err
	}
	if path, err = pather.Path(info.ProjectSlug, checkTaskName(phaseID)); err != nil {
		return info, "", "", err
	}
	return info, root, path, nil
}

// checkChoice is the commit a check checkout holds and where it came from.
type checkChoice struct {
	ref, kind, commit string
}

// chooseCheckCommit picks the commit (AD-2). With fetch it first fetches the
// remote's default branch and the run branch; fetched reports whether the
// remote was reached. An unreachable remote, or none, keeps the last known refs.
func (s *Service) chooseCheckCommit(info phaseInfo, root string, fetch bool) (choice checkChoice, fetched bool, err error) {
	runBranch := info.RunBranch
	if runBranch == "" {
		runBranch = runcore.PhaseBranch(info.ID)
	}
	hasRemote := false
	if out, err := s.Git.Run(root, "config", "--get", "remote."+defaultRemote+".url"); err == nil && strings.TrimSpace(out) != "" {
		hasRemote = true
	}
	defRef := remoteDefaultRef(s.Git, root)
	// remoteGone: the remote was reached and has no run branch, so a tracking
	// ref left from before (deleted on merge) is stale and must not be chosen.
	remoteGone := false
	if fetch && hasRemote {
		fetched, remoteGone = s.fetchForCheck(root, defRef, runBranch)
	}

	defTip, defName := "", ""
	if defRef != "" {
		if out, err := s.Git.Run(root, "rev-parse", "--verify", "--quiet", defRef+"^{commit}"); err == nil {
			defTip, defName = strings.TrimSpace(out), strings.TrimPrefix(defRef, "refs/remotes/")
		}
	}
	if defTip == "" {
		sha, branch, err := currentTip(s.Git, root)
		if err != nil {
			return checkChoice{}, fetched, err
		}
		defTip, defName = sha, branch
		if defName == "" {
			defName = "HEAD"
		}
	}
	def := checkChoice{ref: defName, kind: CheckRefDefaultBranch, commit: defTip}
	if s.phaseLanded(info.ID) {
		return def, fetched, nil
	}

	localTip, _, err := branchTip(s.Git, root, runBranch)
	if err != nil {
		return checkChoice{}, fetched, err
	}
	remoteTip := ""
	if hasRemote && !remoteGone {
		if out, err := s.Git.Run(root, "rev-parse", "--verify", "--quiet", "refs/remotes/"+defaultRemote+"/"+runBranch+"^{commit}"); err == nil {
			remoteTip = strings.TrimSpace(out)
		}
	}
	run, ok, err := s.pickRunTip(root, runBranch, localTip, remoteTip)
	if err != nil {
		return checkChoice{}, fetched, err
	}
	if !ok {
		return def, fetched, nil
	}
	// A run branch the default branch already holds — an ancestor, or a merge
	// that changes nothing (a squash merge nobody recorded) — is merged.
	state, err := depStateOf(s.Git, &s.gitCaps, root, defTip, run.commit)
	if err != nil {
		log.Printf("warning: phaserun: check checkout phase=%d: is %s merged into %s: %v (taking the run branch)",
			info.ID, run.ref, defName, err)
	} else if state == depMerged {
		return def, fetched, nil
	}
	return run, fetched, nil
}

// fetchForCheck fetches the remote's default branch and the run branch. fetched
// is true when every fetch reached the remote (a run branch missing there is an
// answer, not a failure); remoteGone when the remote has no run branch.
func (s *Service) fetchForCheck(root, defRef, runBranch string) (fetched, remoteGone bool) {
	fetched = true
	if name := strings.TrimPrefix(defRef, "refs/remotes/"+defaultRemote+"/"); defRef != "" && !strings.HasPrefix(name, "-") {
		if _, err := s.Git.Run(root, "fetch", "--quiet", defaultRemote, name); err != nil {
			log.Printf("warning: phaserun: check checkout: fetch %s %s in %s: %v (using the last known refs)", defaultRemote, name, root, err)
			return false, false
		}
	}
	if strings.HasPrefix(runBranch, "-") {
		return fetched, false
	}
	out, err := s.Git.Run(root, "fetch", "--quiet", defaultRemote, runBranch)
	if err == nil {
		return fetched, false
	}
	if strings.Contains(out, "couldn't find remote ref") {
		return fetched, true
	}
	log.Printf("warning: phaserun: check checkout: fetch %s %s in %s: %v (using the last known refs)", defaultRemote, runBranch, root, err)
	return false, false
}

// pickRunTip chooses between the local and the remote tip of the run branch:
// the one that contains the other, and the remote one when they diverged — that
// is what the PR merges. ok is false when neither exists.
func (s *Service) pickRunTip(root, runBranch, localTip, remoteTip string) (checkChoice, bool, error) {
	local := checkChoice{ref: runBranch, kind: CheckRefRunBranch, commit: localTip}
	remote := checkChoice{ref: defaultRemote + "/" + runBranch, kind: CheckRefRunBranch, commit: remoteTip}
	switch {
	case localTip == "" && remoteTip == "":
		return checkChoice{}, false, nil
	case remoteTip == "":
		return local, true, nil
	case localTip == "" || localTip == remoteTip:
		return remote, true, nil
	}
	localAhead, err := isAncestor(s.Git, root, remoteTip, localTip)
	if err != nil {
		return checkChoice{}, false, err
	}
	if localAhead {
		return local, true, nil
	}
	return remote, true, nil
}

// checkListed reports whether path is a registered worktree of root, and
// whether it is locked.
func (s *Service) checkListed(root, path string) (listed, locked bool, err error) {
	out, err := s.Git.Run(root, "worktree", "list", "--porcelain")
	if err != nil {
		return false, false, fmt.Errorf("list worktrees of %s: %w", root, err)
	}
	for _, e := range worktree.ParseWorktreeList(out) {
		if sameWorktreeDir(e.Path, path) {
			return true, e.Locked, nil
		}
	}
	return false, false, nil
}

// PrepareCheckCheckout creates or updates the phase's check checkout at the
// commit chooseCheckCommit picks, after fetching. An existing checkout is moved
// only when it is clean and still at the commit the daemon prepared there; work
// made in it refuses with ErrCheckCheckoutMoved or a *CheckCheckoutDirtyError and
// nothing changes.
func (s *Service) PrepareCheckCheckout(phaseID int64) (CheckCheckout, error) {
	info, root, path, err := s.checkTarget(phaseID)
	if err != nil {
		return CheckCheckout{}, err
	}
	mu := checkLock(path)
	mu.Lock()
	defer mu.Unlock()

	choice, fetched, err := s.chooseCheckCommit(info, root, true)
	if err != nil {
		return CheckCheckout{}, err
	}
	listed, locked, err := s.checkListed(root, path)
	if err != nil {
		return CheckCheckout{}, err
	}
	_, statErr := os.Lstat(path)
	exists := statErr == nil
	if listed && !exists {
		// Registered but deleted by hand: a locked entry survives `prune`.
		_, _ = s.Git.Run(root, "worktree", "unlock", path)
		listed = false
	}
	if listed {
		err = s.updateCheckCheckout(root, path, phaseID, choice.commit, locked)
	} else {
		if exists {
			return CheckCheckout{}, fmt.Errorf("%w: %s", ErrCheckPathForeign, path)
		}
		err = s.createCheckCheckout(root, path, phaseID, choice.commit)
	}
	if err != nil {
		return CheckCheckout{}, err
	}
	log.Printf("phaserun: check checkout of phase=%d at %s holds %s (%s %s, fetched=%v)",
		phaseID, path, shortSHA(choice.commit), choice.kind, choice.ref, fetched)
	return CheckCheckout{
		Exists: true, Path: path, RepoRoot: root,
		Ref: choice.ref, RefKind: choice.kind, Commit: choice.commit,
		Subject: s.commitSubject(root, choice.commit), Fetched: fetched,
		DirtyFiles: []string{},
	}, nil
}

// createCheckCheckout adds the detached checkout, locks it and records its
// commit. A step after the add that fails removes the new checkout again.
func (s *Service) createCheckCheckout(root, path string, phaseID int64, sha string) error {
	if out, err := s.Git.Run(root, "worktree", "prune"); err != nil {
		return fmt.Errorf("prune worktrees of %s: %w: %s", root, err, strings.TrimSpace(out))
	}
	if out, err := s.Git.Run(root, "worktree", "add", "--detach", path, sha); err != nil {
		return fmt.Errorf("add the check checkout %s at %s: %w: %s", path, shortSHA(sha), err, strings.TrimSpace(out))
	}
	undo := func(step string, err error, out string) error {
		if rmOut, rmErr := s.Git.Run(root, "worktree", "remove", "--force", "--force", path); rmErr != nil {
			log.Printf("warning: phaserun: remove the half-prepared check checkout %s: %v: %s", path, rmErr, strings.TrimSpace(rmOut))
		}
		return fmt.Errorf("%s the check checkout %s: %w: %s", step, path, err, strings.TrimSpace(out))
	}
	if out, err := s.Git.Run(root, "worktree", "lock", "--reason", checkLockReason, path); err != nil {
		return undo("lock", err, out)
	}
	if out, err := s.Git.Run(root, "update-ref", CheckCheckoutRef(phaseID), sha); err != nil {
		return undo("record the commit of", err, out)
	}
	return nil
}

// updateCheckCheckout moves an existing checkout to sha when it holds no work.
func (s *Service) updateCheckCheckout(root, path string, phaseID int64, sha string, locked bool) error {
	head := s.headOf(path)
	recorded := ""
	if out, err := s.Git.Run(root, "rev-parse", "--verify", "--quiet", CheckCheckoutRef(phaseID)); err == nil {
		recorded = strings.TrimSpace(out)
	}
	if head == "" || head != recorded {
		return fmt.Errorf("%w: %s is at %s, prepared at %s", ErrCheckCheckoutMoved, path, shortSHA(head), shortSHA(recorded))
	}
	files, err := s.checkDirtyFiles(path)
	if err != nil {
		return err
	}
	if len(files) > 0 {
		return &CheckCheckoutDirtyError{Path: path, Files: files}
	}
	if head != sha {
		if out, err := s.Git.Run(path, "checkout", "-q", "--detach", sha); err != nil {
			return fmt.Errorf("move the check checkout %s to %s: %w: %s", path, shortSHA(sha), err, strings.TrimSpace(out))
		}
	}
	if out, err := s.Git.Run(root, "update-ref", CheckCheckoutRef(phaseID), sha); err != nil {
		return fmt.Errorf("record the commit of the check checkout %s: %w: %s", path, err, strings.TrimSpace(out))
	}
	if !locked {
		if out, err := s.Git.Run(root, "worktree", "lock", "--reason", checkLockReason, path); err != nil {
			log.Printf("warning: phaserun: relock the check checkout %s: %v: %s", path, err, strings.TrimSpace(out))
		}
	}
	return nil
}

// checkDirtyFiles lists what `git status --porcelain --untracked-files=all`
// names in the checkout — modified tracked files and untracked, non-ignored
// ones — at most maxCheckDirtyFiles paths.
func (s *Service) checkDirtyFiles(path string) ([]string, error) {
	out, err := s.Git.Run(path, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("status of the check checkout %s: %w", path, err)
	}
	files := []string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 4 {
			continue
		}
		name := line[3:]
		if _, to, ok := strings.Cut(name, " -> "); ok {
			name = to
		}
		files = append(files, strings.Trim(name, `"`))
		if len(files) == maxCheckDirtyFiles {
			break
		}
	}
	return files, nil
}

// commitSubject is sha's subject line, "" when git cannot say.
func (s *Service) commitSubject(root, sha string) string {
	out, err := s.Git.Run(root, "log", "-1", "--format=%s", sha)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// CheckCheckout describes the phase's check checkout without changing anything:
// it never fetches, and Exists is false when there is none. Ref and RefKind are
// what the phase's checks would take from the refs as they are now; Commit is
// what the checkout holds.
func (s *Service) CheckCheckout(phaseID int64) (CheckCheckout, error) {
	info, root, path, err := s.checkTarget(phaseID)
	if err != nil {
		return CheckCheckout{}, err
	}
	listed, _, err := s.checkListed(root, path)
	if err != nil {
		return CheckCheckout{}, err
	}
	if _, statErr := os.Lstat(path); !listed || statErr != nil {
		return CheckCheckout{Exists: false}, nil
	}
	head := s.headOf(path)
	files, err := s.checkDirtyFiles(path)
	if err != nil {
		return CheckCheckout{}, err
	}
	cc := CheckCheckout{
		Exists: true, Path: path, RepoRoot: root, Commit: head,
		Subject: s.commitSubject(root, head), DirtyFiles: files,
	}
	if choice, _, err := s.chooseCheckCommit(info, root, false); err == nil {
		cc.Ref, cc.RefKind = choice.ref, choice.kind
	}
	return cc, nil
}
