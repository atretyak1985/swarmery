// Package checkoutsync reports how far a project's local default branch lags
// its remote and fast-forwards it when nothing is in the way (plan 102, phase
// 5, SC-7; AD-8).
//
// It only ever moves the default branch forward along the remote's history:
// `git merge --ff-only`, on the default branch, with no modified tracked file,
// no local file the incoming commits also change, no local commit and no merge
// or rebase in progress. It never makes a merge commit, rebases, stashes,
// resets or switches branches, and Status never fetches — it reads the last
// known remote ref. Only the project's own root is considered: a root that is a
// subdirectory of a repository, or no repository, answers "no-repository".
package checkoutsync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// remote is the remote whose default branch the checkout is measured against.
const remote = "origin"

// Reasons a fast-forward cannot happen, in the order Status checks them; the
// first that holds is the one reported. ReasonLiveSessions is FastForward's
// own: sessions working in the checkout, and the caller did not confirm.
const (
	ReasonNoRepository        = "no-repository"
	ReasonNoRemote            = "no-remote"
	ReasonOtherBranch         = "other-branch"
	ReasonAhead               = "ahead"
	ReasonUpToDate            = "up-to-date"
	ReasonDirty               = "dirty"
	ReasonBlockedByUntracked  = "blocked-by-untracked"
	ReasonOperationInProgress = "operation-in-progress"
	ReasonLiveSessions        = "live-sessions"
)

// ErrFetchFailed wraps a fetch that failed before a fast-forward: nothing was
// changed.
var ErrFetchFailed = errors.New("fetch failed")

// Status is the checkout as the last known remote ref sees it.
type Status struct {
	// Branch is the checked-out branch; "" when HEAD is detached.
	Branch string `json:"branch"`
	// DefaultBranch is the remote's default branch, short ("main").
	DefaultBranch string `json:"defaultBranch"`
	// RemoteRef is the remote-tracking ref measured against ("origin/main").
	RemoteRef string `json:"remoteRef"`
	// Behind and Ahead count the commits between the local default branch and
	// RemoteRef.
	Behind int `json:"behind"`
	Ahead  int `json:"ahead"`
	// DirtyFiles are modified tracked files (staged or not).
	DirtyFiles []string `json:"dirtyFiles"`
	// BlockingFiles are local files — modified or untracked — that the
	// incoming commits also change.
	BlockingFiles []string `json:"blockingFiles"`
	// LiveSessions counts the sessions working in the checkout.
	LiveSessions   int    `json:"liveSessions"`
	CanFastForward bool   `json:"canFastForward"`
	Reason         string `json:"reason"`
}

// Result is a fast-forward that happened.
type Result struct {
	OldCommit string `json:"oldCommit"`
	NewCommit string `json:"newCommit"`
	Status    Status `json:"status"`
}

// RefusedError is a fast-forward refused for Reason; Status is the checkout
// as it was judged. Nothing was changed.
type RefusedError struct {
	Reason string
	Status Status
}

func (e *RefusedError) Error() string {
	return "fast-forward refused: " + e.Reason
}

// Checkout is one project root.
type Checkout struct {
	Git  worktree.Git
	Root string
	// Sessions counts the live sessions working in root; nil counts none.
	Sessions func(root string) (int, error)
}

// locks serialises fast-forwards per root: a second click waits for the first.
var locks sync.Map // root → *sync.Mutex

// Status reports the checkout without fetching or changing anything. A root
// that is no repository's top level, or a repository without a known default
// branch on the remote, is no error: it answers with that reason and nothing
// behind.
func (c Checkout) Status() (Status, error) {
	st := Status{DirtyFiles: []string{}, BlockingFiles: []string{}}
	if c.Sessions != nil {
		n, err := c.Sessions(c.Root)
		if err != nil {
			return st, fmt.Errorf("count live sessions: %w", err)
		}
		st.LiveSessions = n
	}
	if !c.isTopLevel() {
		st.Reason = ReasonNoRepository
		return st, nil
	}
	def := c.defaultBranch()
	if def == "" {
		st.Reason = ReasonNoRemote
		return st, nil
	}
	st.DefaultBranch = def
	st.RemoteRef = remote + "/" + def
	remoteRef := "refs/remotes/" + remote + "/" + def
	localRef := "refs/heads/" + def
	if out, err := c.Git.Run(c.Root, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		st.Branch = strings.TrimSpace(out)
	}

	hasLocal := c.verify(localRef) != ""
	if hasLocal {
		out, err := c.Git.Run(c.Root, "rev-list", "--left-right", "--count", localRef+"..."+remoteRef)
		if err != nil {
			return st, fmt.Errorf("count commits: %w", err)
		}
		f := strings.Fields(out)
		if len(f) != 2 {
			return st, fmt.Errorf("count commits: unexpected output %q", strings.TrimSpace(out))
		}
		st.Ahead, _ = strconv.Atoi(f[0])
		st.Behind, _ = strconv.Atoi(f[1])
	}

	modified, untracked, err := c.localChanges()
	if err != nil {
		return st, err
	}
	st.DirtyFiles = modified
	if st.Behind > 0 {
		incoming, err := c.incoming(localRef, remoteRef)
		if err != nil {
			return st, err
		}
		for _, f := range append(append([]string{}, modified...), untracked...) {
			if incoming[f] {
				st.BlockingFiles = append(st.BlockingFiles, f)
			}
		}
	}
	inProgress, err := c.operationInProgress()
	if err != nil {
		return st, err
	}

	switch {
	case !hasLocal || st.Branch != def:
		st.Reason = ReasonOtherBranch
	case st.Ahead > 0:
		st.Reason = ReasonAhead
	case st.Behind == 0:
		st.Reason = ReasonUpToDate
	case len(st.DirtyFiles) > 0:
		st.Reason = ReasonDirty
	case len(st.BlockingFiles) > 0:
		st.Reason = ReasonBlockedByUntracked
	case inProgress:
		st.Reason = ReasonOperationInProgress
	default:
		st.CanFastForward = true
	}
	return st, nil
}

// FastForward fetches the default branch, judges the checkout again and, when
// nothing is in the way, moves the default branch to the remote's commit with
// `git merge --ff-only`. Live sessions in the checkout refuse it unless
// confirmLiveSessions is set. Every refusal is a *RefusedError and changes
// nothing; a failed fetch wraps ErrFetchFailed.
func (c Checkout) FastForward(confirmLiveSessions bool) (Result, error) {
	mu, _ := locks.LoadOrStore(filepath.Clean(c.Root), &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	st, err := c.Status()
	if err != nil {
		return Result{}, err
	}
	if st.Reason == ReasonNoRepository || st.Reason == ReasonNoRemote {
		return Result{}, &RefusedError{Reason: st.Reason, Status: st}
	}
	if out, err := c.Git.Run(c.Root, "fetch", "--quiet", remote, st.DefaultBranch); err != nil {
		return Result{}, fmt.Errorf("%w: %s", ErrFetchFailed, lastLine(out, err))
	}
	if st, err = c.Status(); err != nil {
		return Result{}, err
	}
	if !st.CanFastForward {
		return Result{}, &RefusedError{Reason: st.Reason, Status: st}
	}
	if st.LiveSessions > 0 && !confirmLiveSessions {
		st.Reason = ReasonLiveSessions
		return Result{}, &RefusedError{Reason: ReasonLiveSessions, Status: st}
	}
	old := c.verify("HEAD")
	if out, err := c.Git.Run(c.Root, "merge", "--ff-only", "--quiet", "refs/remotes/"+remote+"/"+st.DefaultBranch); err != nil {
		return Result{}, fmt.Errorf("fast-forward: %s", lastLine(out, err))
	}
	res := Result{OldCommit: old, NewCommit: c.verify("HEAD")}
	if res.Status, err = c.Status(); err != nil {
		return res, err
	}
	return res, nil
}

// isTopLevel: Root is the top level of a repository's working tree.
func (c Checkout) isTopLevel() bool {
	// A relative root (an empty project path cleans to ".") would resolve
	// against the daemon's own working directory: never that.
	if !filepath.IsAbs(c.Root) {
		return false
	}
	out, err := c.Git.Run(c.Root, "rev-parse", "--show-toplevel")
	if err != nil {
		return false
	}
	top, err1 := filepath.EvalSymlinks(strings.TrimSpace(out))
	root, err2 := filepath.EvalSymlinks(c.Root)
	return err1 == nil && err2 == nil && top == root
}

// defaultBranch is the remote's default branch: what refs/remotes/origin/HEAD
// points at, else main or master when the remote has one. "" when the remote
// is not configured or none is known.
func (c Checkout) defaultBranch() string {
	if _, err := c.Git.Run(c.Root, "config", "--get", "remote."+remote+".url"); err != nil {
		return ""
	}
	prefix := "refs/remotes/" + remote + "/"
	if out, err := c.Git.Run(c.Root, "symbolic-ref", "--quiet", prefix+"HEAD"); err == nil {
		if ref := strings.TrimSpace(out); strings.HasPrefix(ref, prefix) && c.verify(ref) != "" {
			return strings.TrimPrefix(ref, prefix)
		}
	}
	for _, b := range []string{"main", "master"} {
		if c.verify(prefix+b) != "" {
			return b
		}
	}
	return ""
}

// verify is the commit ref names, or "".
func (c Checkout) verify(ref string) string {
	out, err := c.Git.Run(c.Root, "rev-parse", "--quiet", "--verify", ref+"^{commit}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// localChanges lists the modified tracked files and the untracked files
// (ignored ones excluded), in git's order.
func (c Checkout) localChanges() (modified, untracked []string, err error) {
	out, err := c.Git.Run(c.Root, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, nil, fmt.Errorf("git status: %w", err)
	}
	modified = []string{}
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		xy, path := e[:2], e[3:]
		switch {
		case xy == "??":
			untracked = append(untracked, path)
		case xy == "!!":
		default:
			modified = append(modified, path)
			// A rename or copy carries its source as the next entry.
			if xy[0] == 'R' || xy[0] == 'C' {
				i++
			}
		}
	}
	return modified, untracked, nil
}

// incoming is the set of paths the commits on remoteRef but not on localRef
// change.
func (c Checkout) incoming(localRef, remoteRef string) (map[string]bool, error) {
	out, err := c.Git.Run(c.Root, "diff", "--name-only", "-z", "--no-renames", localRef+"..."+remoteRef)
	if err != nil {
		return nil, fmt.Errorf("list incoming files: %w", err)
	}
	set := map[string]bool{}
	for _, p := range strings.Split(out, "\x00") {
		if p = strings.TrimSpace(p); p != "" {
			set[p] = true
		}
	}
	return set, nil
}

// inProgressMarkers are the files git leaves while a merge, rebase,
// cherry-pick or revert waits to be finished.
var inProgressMarkers = []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD"}

func (c Checkout) operationInProgress() (bool, error) {
	args := []string{"rev-parse"}
	for _, m := range inProgressMarkers {
		args = append(args, "--git-path", m)
	}
	out, err := c.Git.Run(c.Root, args...)
	if err != nil {
		return false, fmt.Errorf("locate git state: %w", err)
	}
	for _, p := range strings.Split(strings.TrimSpace(out), "\n") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(c.Root, p)
		}
		if _, err := os.Stat(p); err == nil {
			return true, nil
		}
	}
	return false, nil
}

// lastLine is the most telling line of a failed git call.
func lastLine(out string, err error) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
		return l
	}
	return err.Error()
}
