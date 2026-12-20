package planstate

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// State is where a plan stands with the code host. Stable wire values.
type State string

const (
	Local  State = "local"
	PROpen State = "pr-open"
	Merged State = "merged"
)

// Info is one plan's state and where it is read from now.
type Info struct {
	State State
	// Ignored: git ignores the plan's dir. Such a plan is always Local and is
	// never offered a PR.
	Ignored bool
	// Dir is the dir the plan is read from now: the checkout's specs/<id>
	// (local), its plan branch's working copy (pr-open) or the mirror of the
	// default branch (merged). When the place the state names does not hold the
	// plan (the mirror not made yet, a teammate's plan branch with no working
	// copy here), Dir is the checkout's specs/<id>, which may not exist.
	Dir string
	// Branch is the plan's branch on the host (plan/<id> as it was opened; a
	// renumber does not rename it); "" when it has none.
	Branch   string
	PRNumber int
	PRURL    string
	// Error is the last failure of sending the plan for review (plan_prs), ""
	// when none; the plan is then Local and the operator may retry.
	Error string
}

// branchModeEnv switches plan branch mode (settings registry; on by default
// since phase 14).
const branchModeEnv = "SWARMERY_PLAN_BRANCH_MODE"

// BranchMode reports whether SWARMERY_PLAN_BRANCH_MODE is on, through the
// settings resolver (stored → env → the registry default, on). Read per call,
// so a change applies to the next scan, request or poll.
func BranchMode() bool { return settings.Bool(branchModeEnv) }

// Deps are what planstate reaches outside the repository through.
type Deps struct {
	// DB is the daemon's store: plan_prs (0155), tasks, task_aliases. nil →
	// no rows are consulted and nothing is recorded.
	DB *sql.DB
	// Provider pushes branches and opens change requests. Required by
	// OpenPlanPR and Renumber; nil elsewhere.
	Provider repoprovider.Provider
	// DataDir is the daemon's data dir, which holds the mirrors. "" →
	// $HOME/.swarmery.
	DataDir string
	// Now stamps rows and attic dirs. nil → time.Now.
	Now func() time.Time
	// Logf reports what a best-effort step could not do. nil → none.
	Logf func(format string, args ...any)
}

func (d Deps) dataDir() string {
	if d.DataDir != "" {
		return d.DataDir
	}
	return DefaultDataDir()
}

// DefaultDataDir is the daemon's data dir, $HOME/.swarmery.
func DefaultDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.Getenv("HOME")
	}
	return filepath.Join(home, ".swarmery")
}

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d Deps) logf(format string, args ...any) {
	if d.Logf != nil {
		d.Logf(format, args...)
	}
}

// Of is the state of plan id in home, read from git alone (no plan_prs rows).
func Of(h planhome.Home, id string) (State, error) {
	info, err := Resolve(context.Background(), h, id, Deps{})
	return info.State, err
}

// Resolve is one plan's state:
//
//  1. git ignores specs/<id> → Local, Ignored;
//  2. the repository has no origin → Local;
//  3. origin/<default> holds specs/<id>/README.md → Merged;
//  4. the newest plan_prs row of the plan decides: opening, closed and failed
//     → Local; open → PROpen; merged (the host merged it, the refs not fetched
//     yet) → Merged;
//  5. the host has a plan/<id> branch (origin/plan/<id>) → PROpen;
//  6. otherwise Local.
//
// It does not fetch: the remote refs are as the daemon last fetched them.
func Resolve(ctx context.Context, h planhome.Home, planID string, deps Deps) (Info, error) {
	all, err := ResolveMany(ctx, h, []string{planID}, deps)
	return all[planID], err
}

// ResolveMany is Resolve for several plans of one home at the cost of one:
// every git read covers all of them. The map holds every id asked for; on an
// error the ids not yet decided read Local.
func ResolveMany(ctx context.Context, h planhome.Home, ids []string, deps Deps) (map[string]Info, error) {
	out := make(map[string]Info, len(ids))
	for _, id := range ids {
		out[id] = Info{State: Local, Dir: filepath.Join(h.SpecsDir, id)}
	}
	if h.RepoRoot == "" || len(ids) == 0 {
		return out, nil
	}
	repo := h.RepoRoot

	ignored, err := ignoredPlans(ctx, repo, ids)
	if err != nil {
		return out, err
	}
	for id := range ignored {
		info := out[id]
		info.Ignored = true
		out[id] = info
	}
	if !hasOrigin(ctx, repo) {
		return out, nil
	}

	merged := map[string]bool{}
	if ref, _, ok := defaultBranch(ctx, repo); ok {
		if merged, err = plansInTree(ctx, repo, ref); err != nil {
			return out, err
		}
	}
	branches, err := remotePlanBranches(ctx, repo)
	if err != nil {
		return out, err
	}
	rows, err := latestRows(ctx, deps.DB, repo)
	if err != nil {
		return out, err
	}
	mirror := MirrorDir(deps.dataDir(), repo)

	for _, id := range ids {
		info := out[id]
		if info.Ignored {
			continue
		}
		checkout := info.Dir
		row, hasRow := rows[id]
		if hasRow {
			info.Branch, info.PRNumber, info.PRURL = row.branch, row.prNumber, row.prURL
		}
		mirrored := filepath.Join(mirror, "specs", id)
		switch {
		case merged[id]:
			info.State = Merged
			info.Dir = planDirOr(checkout, mirrored)
		case hasRow:
			wt := ""
			if row.worktree != "" {
				wt = filepath.Join(row.worktree, "specs", id)
			}
			switch row.state {
			case rowOpen:
				info.State = PROpen
				info.Dir = planDirOr(checkout, wt)
			case rowMerged:
				info.State = Merged
				info.Dir = planDirOr(checkout, mirrored, wt)
			default: // opening, closed, failed
				info.State = Local
				info.Dir = planDirOr(checkout, checkout, wt)
				if row.state == rowFailed {
					info.Error = row.err
				}
			}
		case branches[id]:
			info.State = PROpen
			info.Branch = "plan/" + id
		}
		out[id] = info
	}
	return out, nil
}

// planDirOr is the first of candidates that holds a plan (a README.md), else
// fallback.
func planDirOr(fallback string, candidates ...string) string {
	for _, d := range candidates {
		if d == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "README.md")); err == nil {
			return d
		}
	}
	return fallback
}

// ─── git reads ──────────────────────────────────────────────────────────────

// gitEnv keeps git from prompting (nobody watches a daemon's terminal).
func gitEnv() []string {
	// Optional locks off: the reads here run in the operator's checkout, and a
	// killed read must never strand an index.lock there.
	return append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
}

// git runs one git command in dir and returns its stdout.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	return gitIn(ctx, dir, nil, args...)
}

func gitIn(ctx context.Context, dir string, stdin []byte, args ...string) (string, error) {
	return gitWith(ctx, dir, gitEnv(), stdin, args...)
}

// gitWith is gitIn with the environment named (a temporary index).
func gitWith(ctx context.Context, dir string, env []string, stdin []byte, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = env
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return string(out), &gitError{args: args, err: err, stderr: strings.TrimSpace(stderr.String())}
	}
	return string(out), nil
}

type gitError struct {
	args   []string
	err    error
	stderr string
}

func (e *gitError) Error() string {
	msg := fmt.Sprintf("git %s: %v", strings.Join(e.args, " "), e.err)
	if e.stderr != "" {
		msg += ": " + e.stderr
	}
	return msg
}

func (e *gitError) Unwrap() error { return e.err }

// exitCode is the exit status of a failed git run, -1 when it did not exit.
func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

// hasOrigin reports whether repo has a remote named origin.
func hasOrigin(ctx context.Context, repo string) bool {
	_, err := git(ctx, repo, "remote", "get-url", repoprovider.DefaultRemote)
	return err == nil
}

// HasOrigin reports whether the repository that holds h's plans has an origin
// to send a plan to.
func HasOrigin(ctx context.Context, h planhome.Home) bool {
	return h.RepoRoot != "" && hasOrigin(ctx, h.RepoRoot)
}

// defaultBranch finds origin's default branch: origin/HEAD when it names one,
// else origin/main, else origin/master. ref is the full remote-tracking ref,
// name the branch on the host ("main"). ok=false when none resolves.
func defaultBranch(ctx context.Context, repo string) (ref, name string, ok bool) {
	if out, err := git(ctx, repo, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil {
		full := strings.TrimSpace(out)
		if n, cut := strings.CutPrefix(full, "refs/remotes/origin/"); cut && n != "" && refExists(ctx, repo, full) {
			return full, n, true
		}
	}
	for _, n := range []string{"main", "master"} {
		full := "refs/remotes/origin/" + n
		if refExists(ctx, repo, full) {
			return full, n, true
		}
	}
	return "", "", false
}

func refExists(ctx context.Context, repo, ref string) bool {
	_, err := git(ctx, repo, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}

func revParse(ctx context.Context, dir, rev string) (string, error) {
	out, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	return strings.TrimSpace(out), err
}

// ignoredPlans is the subset of ids whose specs/<id> dir (or its README.md)
// git ignores.
func ignoredPlans(ctx context.Context, repo string, ids []string) (map[string]bool, error) {
	var in bytes.Buffer
	for _, id := range ids {
		fmt.Fprintf(&in, "specs/%s/\nspecs/%s/README.md\n", id, id)
	}
	out, err := gitIn(ctx, repo, in.Bytes(), "check-ignore", "--stdin")
	if err != nil && exitCode(err) != 1 { // 1: nothing is ignored
		return nil, fmt.Errorf("planstate: %w", err)
	}
	got := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		p := strings.TrimSuffix(strings.TrimSpace(sc.Text()), "/")
		p = strings.TrimSuffix(p, "/README.md")
		if id, ok := strings.CutPrefix(p, "specs/"); ok && id != "" {
			got[id] = true
		}
	}
	return got, nil
}

// plansInTree lists the plans whose specs/<id>/README.md is in rev's tree.
func plansInTree(ctx context.Context, repo, rev string) (map[string]bool, error) {
	out, err := git(ctx, repo, "ls-tree", "-r", "--name-only", rev, "--", "specs/")
	if err != nil {
		return nil, fmt.Errorf("planstate: %w", err)
	}
	got := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		p := strings.TrimSpace(sc.Text())
		if path.Base(p) != "README.md" {
			continue
		}
		dir := path.Dir(p)
		if path.Dir(dir) != "specs" {
			continue
		}
		got[path.Base(dir)] = true
	}
	return got, nil
}

// planDirsInTree lists the plan dirs (NNN-slug) directly under specs/ in rev.
func planDirsInTree(ctx context.Context, repo, rev string) ([]string, error) {
	out, err := git(ctx, repo, "ls-tree", "-d", "--name-only", rev, "--", "specs/")
	if err != nil {
		return nil, err
	}
	var dirs []string
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		name := path.Base(strings.TrimSpace(sc.Text()))
		if _, _, ok := planhome.ParseDirName(name); ok {
			dirs = append(dirs, name)
		}
	}
	return dirs, nil
}

// remotePlanBranches is the set of <id> with an origin/plan/<id> ref.
func remotePlanBranches(ctx context.Context, repo string) (map[string]bool, error) {
	out, err := git(ctx, repo, "for-each-ref", "--format=%(refname)", "refs/remotes/origin/plan/")
	if err != nil {
		return nil, fmt.Errorf("planstate: %w", err)
	}
	got := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if id, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "refs/remotes/origin/plan/"); ok && id != "" {
			got[id] = true
		}
	}
	return got, nil
}

// fetch brings origin's refs up to date. Best effort for the callers that can
// work from the refs they have.
func fetch(ctx context.Context, repo string) error {
	ctx, cancel := repoprovider.NetCtx(ctx)
	defer cancel()
	_, err := git(ctx, repo, "fetch", "--quiet", "--prune", repoprovider.DefaultRemote)
	return err
}

// ─── locks ──────────────────────────────────────────────────────────────────

// repoLocks serialises the writers of one repository's plan branches and
// mirror inside this process: OpenPlanPR, Renumber, the poller and the mirror
// all run git commands that would trip over each other's index.lock.
var repoLocks sync.Map // repo root → *sync.Mutex

func lockRepo(repo string) func() {
	v, _ := repoLocks.LoadOrStore(filepath.Clean(repo), &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
