package tddcheck

// The impure half of the check: git plumbing, a temp worktree per commit, and
// the suite commands themselves.
//
// Three rules shape this file, and all three are about where the commands run:
//
//   - NEVER in the project's main checkout. A suite run writes — build caches,
//     node_modules state, generated files — and the main checkout is where the
//     operator and every other run live. A test suite that leaves artefacts there
//     makes the next unrelated run's diff dirty.
//   - NEVER in the phase's own worktree either. That tree is what the review and
//     the verifier grade right after this; running a suite in it would change the
//     thing being graded, and checking out an older commit in it would destroy it.
//   - So: `git worktree add --detach` into a temp directory per commit, removed in
//     a defer. One worktree alive at a time, and `git worktree list` is clean
//     afterwards even when a suite panics.
//
// Git is invoked with `-c core.hooksPath=/dev/null`: a temp worktree inherits the
// repository's hooks, and a post-checkout hook that rebuilds something (or, in
// this very repository, syncs a plugin cache) would run for a checkout nobody
// asked for.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// Git is the git seam — satisfied by worktree.ExecGit, which is what the daemon
// hands in. Narrow on purpose: this package needs `git -C dir args…` and nothing
// else, so it does not import the worktree manager.
type Git interface {
	Run(dir string, args ...string) (string, error)
}

// Exec runs ONE suite command in dir under a deadline and returns its output
// tail and exit code. A command that could not start, or outran its deadline, is
// a non-zero exit with the reason in the output — never an error, because "the
// suite did not pass" is exactly what the check wants to know and a separate
// error channel would tempt a caller to drop the verdict instead.
type Exec func(ctx context.Context, dir string, s Suite, timeout time.Duration) (output string, exit int)

// OutputTailBytes caps the output one failed suite contributes to a verdict. The
// tail, not the head: a Go or vitest failure prints the summary last.
const OutputTailBytes = 4 << 10

// SuiteRun is one recorded suite execution — the runner's call log.
//
// Recorded rather than merely logged because "which suites ran, where" is a
// testable property of this package and the subject of two of its contracts
// (only touched suites run; every run is under the temp root).
type SuiteRun struct {
	Suite  string
	Dir    string
	Commit string
	Exit   int
	// Passed / Counted are PassedCount of the run's FULL output (read before
	// the tail cap): what the hollow count rule compares the red commit's
	// written tests against.
	Passed  int
	Counted bool
}

// Request is one check: a repository, the run's base and tip, the project's
// suites and the doc's allow list.
type Request struct {
	RepoRoot string
	// Base is the commit the run started from (phaserun's effective verify base);
	// Head is the run branch (or a SHA).
	Base string
	Head string
	// Suites is the project's `tdd.suites`; none ⇒ VerdictNotApplicable.
	Suites []Suite
	// Allow is the doc's `**TDD allow:**` — the red-commit test files this phase
	// is permitted to touch afterwards.
	Allow []string
	// Env is the environment every suite process gets; nil = SuiteEnv of the
	// daemon's own. phaserun hands in SuiteEnv plus the tdd grant's budget.
	Env []string
	// Quality is the phase's effective quality level (internal/quality):
	// standard or strict adds the hollow check; "" or off leaves the verdict
	// exactly what it was before that check existed.
	Quality string
	// Exempt are repo-relative paths the check does not see in the run's
	// history: a branch-mode phase's own document, which the run edits and may
	// commit beside its tests. Such a path is neither a non-test file of the
	// first commit nor one of its frozen tests, and a commit that holds nothing
	// else is not the run's first commit. nil leaves the check exactly as it was.
	Exempt []string
}

// Runner performs a check.
type Runner struct {
	// Git is required; without it a check with suites configured answers
	// VerdictError — the claim could not be checked, so it is not confirmed. (It
	// used to answer not-applicable, on the reasoning that an unwired daemon must
	// not fail phases; the gate reads that as met, which is how a phase closed
	// with nothing run. An unwired daemon now holds the phase and says so, which
	// an operator can fix; a silent pass is not something they can even see.)
	Git Git
	// Exec defaults to ExecCommand.
	Exec Exec
	// TmpRoot is where the temp worktrees are created; "" = os.TempDir().
	TmpRoot string
	// CmdTimeout is the daemon's `cmd.timeout`; 0 = unset. See SuiteTimeout.
	CmdTimeout time.Duration
	// Runs is the call log, appended to in call order.
	Runs []SuiteRun

	// red / redFiles are the current check's first commit and its files, once
	// read (Check copies them onto the verdict).
	red      string
	redFiles []string
	// churnList is the churn check's entries, once it ran (Check copies them
	// onto the verdict).
	churnList []ChurnEntry
}

// Check answers the four questions, in the order that reports the most useful
// failure first:
//
//  1. tests-only (history) — cheap, and a mixed first commit makes the rest moot;
//  2. red (history) — runs each touched suite at the first commit;
//  3. frozen (fixable) — a pure git read;
//  4. green (fixable) — runs each touched suite at the tip.
//
// The two HISTORY checks come before the two FIXABLE ones deliberately: when both
// are wrong, the operator needs to hear the unfixable one, because it is the one
// that says "redo the run" rather than "keep going".
//
// At quality ≥ standard a fifth, `hollow` (hollow.go), runs in two halves: its
// git rules between frozen and green, its count rule after green (it compares
// against the output green printed). A sixth, `churn` (churn.go), runs at the
// same levels right after hollow's git half and before green: it reads what the
// run did to tests that existed at its base. Every fail and every error carries
// a Fix.
func (r *Runner) Check(ctx context.Context, req Request) Verdict {
	r.red, r.redFiles, r.churnList = "", nil, nil
	v := r.check(ctx, req)
	v.RedCommit, v.RedFiles = r.red, r.redFiles
	if len(r.churnList) > 0 && v.Churn == nil {
		v.Churn = r.churnList
	}
	return v
}

// check is Check's body; it records the red commit and its files on the Runner
// as soon as it has read them, so Check can stamp them on whatever it answers.
func (r *Runner) check(ctx context.Context, req Request) Verdict {
	if len(req.Suites) == 0 {
		return NotApplicable("the project declares no tdd.suites, so there is nothing to check")
	}
	// The project DID configure suites (checked above), so there is something to
	// prove, and every way of failing to reach it is an error rather than a pass.
	// Two messages, because they send an operator to different places: one is the
	// daemon's wiring, the other is this run's own row.
	if r.Git == nil {
		return Errored("no git boundary is wired for this check, so the test-first claim could not be checked").
			WithFix(fixReRun("wire the daemon's git boundary for phase runs"))
	}
	if req.RepoRoot == "" || req.Head == "" {
		return Errored("the run's repository or branch is unknown, so there is no history to check the test-first claim against").
			WithFix(fixReRun("make sure the phase's run recorded its repository and run branch"))
	}

	red, err := r.redCommit(req)
	if err != nil {
		// An unreadable history is not the PHASE's fault — which is why the class is
		// `blocked` rather than `history` and the message names git, not the commits.
		// It is still not evidence of anything, so the phase waits: this used to
		// answer not-applicable, and the gate reads that as "nothing to prove".
		return Errored("the run's history could not be read: " + err.Error()).
			WithFix(fixReRun("check that git can list the run's commits (`git rev-list " + rangeOf(req) + "`)"))
	}
	if red == "" {
		return Fail(ClassHistory, CheckTestsOnly,
			"the run made no commits, so there is no first commit holding only tests").
			WithFix("commit the phase's tests first, on their own, so they fail; then the code in later commits until they pass")
	}

	files, err := r.commitFiles(req.RepoRoot, red)
	if err == nil && len(req.Exempt) > 0 {
		red, files, err = r.skipExempt(req, red, files)
	}
	if err != nil {
		return Errored("the first commit's files could not be read: " + err.Error()).
			WithFix(fixReRun("check that git can read commit " + shortSHA(red) + " (`git diff-tree -r " + shortSHA(red) + "`)"))
	}
	if red == "" {
		return Fail(ClassHistory, CheckTestsOnly,
			"the run made no commits but of its own phase document, so there is no first commit holding only tests").
			WithFix("commit the phase's tests first, on their own, so they fail; then the code in later commits until they pass")
	}
	r.red, r.redFiles = red, SortedPaths(files)
	if ok, others := TestsOnly(req.Suites, files); !ok {
		v := Fail(ClassHistory, CheckTestsOnly,
			"the run's first commit changed files that are not tests, so the tests were not written first").
			WithFix("the first commit must hold test files only — relaunch the phase from a clean branch and commit the tests alone (" +
				strings.Join(SortedPaths(others), ", ") + " belong in a later commit)")
		v.Files, v.Commit = SortedPaths(others), red
		return v
	}

	touched := TouchedSuites(req.Suites, files)
	if len(touched) == 0 {
		// Unreachable while TestsOnly holds (every file matched some suite), kept as
		// a statement rather than a panic: a future glob dialect change must fail
		// loudly in the verdict, not silently pass the phase.
		v := Fail(ClassHistory, CheckTestsOnly,
			"the run's first commit matched no configured suite, so nothing could be run against it").
			WithFix("put the first commit's tests where a configured suite's globs match them, or add a suite that does")
		v.Commit = red
		return v
	}
	log.Printf("tddcheck: repo=%s red=%s head=%s suites=%v",
		req.RepoRoot, shortSHA(red), req.Head, SuiteNames(touched))

	// 2. red: every touched suite must FAIL at the first commit — and fail by
	// running its tests: a timeout here never showed them failing.
	if v, ok := r.runSuites(ctx, req, red, touched, files, func(s Suite, out string, exit int) (Verdict, bool) {
		if exit == ExitTimeout {
			v := Errored("suite " + s.Name + " timed out at the run's first commit, so it never showed its tests failing").
				WithFix(fixReRun("raise suite " + s.Name + "'s timeoutSeconds (or the daemon's cmd.timeout), or narrow its command to the phase's tests with {files} / {dirs}"))
			v.Commit, v.Output, v.Suite = red, out, s.Name
			return v, false
		}
		if exit != 0 {
			return Verdict{}, true
		}
		v := Fail(ClassHistory, CheckRed,
			"suite "+s.Name+" already passed at the run's first commit, so its tests never failed for the right reason").
			WithFix("the new tests already pass at the first commit — make them assert the behaviour the phase adds, so they fail before the code exists (this needs a relaunch from a clean branch)")
		v.Commit, v.Output, v.Suite = red, out, s.Name
		return v, false
	}); !ok {
		return v
	}

	// 3. frozen: the first commit's tests must be untouched afterwards.
	if changed, err := r.changedSince(req, red, Frozen(files, req.Allow)); err != nil {
		return Errored("the frozen-test check could not read the diff: " + err.Error()).
			WithFix(fixReRun("check that git can diff " + shortSHA(red) + " against " + req.Head))
	} else if len(changed) > 0 {
		v := Fail(ClassFixable, CheckFrozen,
			"test files from the run's first commit were changed or deleted afterwards, and the phase doc did not release them with **TDD allow:**").
			WithFix("restore " + strings.Join(changed, ", ") + " to what the first commit wrote, in a new commit, and change the code until they pass — " +
				"or, if a test itself needs the edit, release it with **TDD allow:** in the phase doc")
		v.Files, v.Commit = changed, red
		return v
	}

	// 3b. hollow, its git half (quality ≥ standard only).
	hollow := QualityRunsHollow(req.Quality)
	var (
		rules    []compiledHollow
		redPatch patchFiles
	)
	if hollow {
		var v Verdict
		var ok bool
		if rules, redPatch, v, ok = r.hollowGit(req, red, touched); !ok {
			return v
		}
	}

	// 3c. churn: the tests that existed before the run (quality ≥ standard, the
	// same gate as hollow). Its list rides on every verdict from here on.
	var churnNote string
	if hollow {
		c := r.churn(req)
		if !c.ok {
			return c.fail
		}
		r.churnList, churnNote = c.entries, c.note
	}

	// 4. green: every touched suite must PASS at the tip.
	headSHA := r.resolve(req.RepoRoot, req.Head)
	if v, ok := r.runSuites(ctx, req, req.Head, touched, files, func(s Suite, out string, exit int) (Verdict, bool) {
		if exit == 0 {
			return Verdict{}, true
		}
		v := Fail(ClassFixable, CheckGreen, "suite "+s.Name+" still fails at the run's last commit").
			WithFix("make suite " + s.Name + " pass at the branch tip by changing the code, not the tests the first commit wrote")
		v.Commit, v.Output, v.Suite = headSHA, out, s.Name
		return v, false
	}); !ok {
		return v
	}

	if !hollow {
		return Passed()
	}
	// 5. hollow, its count half: against the output green just printed.
	v := r.hollowCount(rules, redPatch, req.Head, headSHA)
	if v.Pass && churnNote != "" {
		if v.Reason != "" {
			v.Reason += "; "
		}
		v.Reason += churnNote
	}
	return v
}

// hollowGit compiles the touched suites' rules and runs the git-only hollow
// sub-rules. ok=false means v is the answer.
func (r *Runner) hollowGit(req Request, red string, touched []Suite) (rules []compiledHollow, redPatch patchFiles, v Verdict, ok bool) {
	for _, s := range touched {
		c, bad, err := compileHollow(s)
		if err != nil {
			v = Errored("suite " + s.Name + "'s hollow pattern " + strconv.Quote(bad) + " is not a valid regular expression: " + err.Error()).
				WithFix("fix or remove the pattern " + bad + " in suite " + s.Name + "'s `hollow` block of .claude/project.json, then re-run the check")
			v.Suite, v.Pattern = s.Name, bad
			return nil, patchFiles{}, v, false
		}
		rules = append(rules, c)
	}
	redOut, err := r.git(req.RepoRoot, append([]string{"-c", "core.quotePath=false", "show", "--format="}, patchFlags(red)...)...)
	if err != nil {
		return nil, patchFiles{}, Errored("the hollow check could not read the first commit's patch: " + err.Error()).
			WithFix(fixReRun("check that git can show commit " + shortSHA(red))), false
	}
	laterOut, err := r.git(req.RepoRoot, append([]string{"-c", "core.quotePath=false", "diff"}, patchFlags(red, req.Head)...)...)
	if err != nil {
		return nil, patchFiles{}, Errored("the hollow check could not read the diff after the first commit: " + err.Error()).
			WithFix(fixReRun("check that git can diff " + shortSHA(red) + " against " + req.Head)), false
	}
	redPatch = parseUnifiedZero(redOut)
	if v, ok := hollowHistory(rules, red, r.resolve(req.RepoRoot, req.Head), redPatch, parseUnifiedZero(laterOut), req.Allow); !ok {
		return nil, patchFiles{}, v, false
	}
	return rules, redPatch, Verdict{}, true
}

// patchFlags are the flags every hollow patch read uses: no context, no colour,
// no external diff driver, no rename pairing (a rename reads as a delete plus
// an add, so both paths are seen), fixed a/ b/ prefixes the parser strips.
func patchFlags(revs ...string) []string {
	return append([]string{"-U0", "--no-color", "--no-ext-diff", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/"}, revs...)
}

// hollowCount compares, per touched suite, the tests the red commit wrote with
// the passes the tip's run reported. A suite whose runner printed no count is
// skipped, and the passing verdict's Reason says which.
func (r *Runner) hollowCount(rules []compiledHollow, redPatch patchFiles, head, headSHA string) Verdict {
	var skipped []string
	for _, s := range rules {
		written := writtenTests(s, redPatch)
		if written == 0 {
			continue
		}
		run, found := r.lastRun(s.suite.Name, head)
		if !found || !run.Counted {
			skipped = append(skipped, s.suite.Name)
			continue
		}
		if run.Passed < written {
			v := Fail(ClassFixable, CheckHollow, fmt.Sprintf(
				"hollow/count: the run's first commit wrote %d test(s) for suite %s, but its run at the tip reported %d passed",
				written, s.suite.Name, run.Passed)).
				WithFix(fmt.Sprintf("make all %d tests the first commit wrote run and pass at the tip — remove whatever skips, filters or deletes them, in a new commit", written))
			v.Commit, v.Suite, v.Pattern = headSHA, s.suite.Name, "count"
			return v
		}
	}
	v := Passed()
	if len(skipped) > 0 {
		v.Reason = "hollow: the count rule was skipped for suite " + strings.Join(skipped, ", ") +
			" — its runner prints no test count (Go needs -v)"
	}
	return v
}

// lastRun is the newest recorded run of suite at commitish.
func (r *Runner) lastRun(suite, commitish string) (SuiteRun, bool) {
	for i := len(r.Runs) - 1; i >= 0; i-- {
		if run := r.Runs[i]; run.Suite == suite && run.Commit == commitish {
			return run, true
		}
	}
	return SuiteRun{}, false
}

// rangeOf is the request's rev range as git reads it.
func rangeOf(req Request) string {
	if base := strings.TrimSpace(req.Base); base != "" {
		return base + ".." + req.Head
	}
	return req.Head
}

// fixReRun is the remedy of an error: fix what stopped the check, then re-run
// it — the history itself was never judged.
func fixReRun(what string) string {
	return what + ", then re-run the check (the branch was not judged, so nothing on it needs to change)"
}

// runSuites checks out commitish once and runs every suite in it — its setup,
// then its command with `{files}`/`{dirs}` filled from the red commit's files
// of that suite that exist at this checkout — handing each result to judge.
// judge returns (verdict, ok): ok=false stops the walk and that verdict is the
// answer.
//
// Two outcomes never reach judge, because they are the check failing to reach
// the tests rather than the tests answering: a setup that fails, and a command
// that did not run at all (didNotRun). Both are `error`/blocked, at either
// checkout — read as red they would pass a phase on a missing tool, read as a
// failed green they would send an executor to fix code that is not broken.
func (r *Runner) runSuites(ctx context.Context, req Request, commitish string, suites []Suite, files []string,
	judge func(s Suite, out string, exit int) (Verdict, bool)) (Verdict, bool) {
	wt, cleanup, err := r.addWorktree(req.RepoRoot, commitish)
	if err != nil {
		return Errored("a temporary worktree could not be created: " + err.Error()).
			WithFix(fixReRun("free disk space or fix the permissions of the check's temp root")), false
	}
	defer cleanup()

	run := r.Exec
	if run == nil {
		run = ExecCommandEnv(req.Env)
	}
	for _, s := range suites {
		dir := wt
		if cwd := strings.TrimSpace(s.Cwd); cwd != "" {
			dir = filepath.Join(wt, filepath.FromSlash(cwd))
		}
		timeout := SuiteTimeout(s.TimeoutSeconds, r.CmdTimeout)
		if setup := strings.TrimSpace(s.Setup); setup != "" {
			out, exit := run(ctx, dir, Suite{Name: s.Name, Command: setup, Cwd: s.Cwd}, timeout)
			out = tailBytes(out, OutputTailBytes)
			r.Runs = append(r.Runs, SuiteRun{Suite: s.Name + " (setup)", Dir: dir, Commit: commitish, Exit: exit})
			if exit != 0 {
				v := Errored("the setup of suite " + s.Name + " failed, so its tests could not run").
					WithFix(fixReRun("make suite " + s.Name + "'s setup (`" + setup + "`) succeed in a fresh checkout"))
				v.Commit, v.Output, v.Suite = r.resolve(req.RepoRoot, commitish), out, s.Name
				return v, false
			}
		}
		cmd := s
		cmd.Command = ExpandCommand(s.Command, s.Cwd, existing(wt, suiteFiles(s, files)))
		out, exit := run(ctx, dir, cmd, timeout)
		passed, counted := PassedCount(out)
		out = tailBytes(out, OutputTailBytes)
		r.Runs = append(r.Runs, SuiteRun{Suite: s.Name, Dir: dir, Commit: commitish, Exit: exit, Passed: passed, Counted: counted})
		if didNotRun(exit) {
			v := Errored("suite " + s.Name + " could not run (exit " + strconv.Itoa(exit) +
				": the command or a tool it calls was not found or not executable), so it proves nothing about the tests").
				WithFix(fixReRun("install what suite " + s.Name + "'s command (`" + s.Command + "`) needs, or fix its path or cwd, so it starts in a fresh checkout"))
			v.Commit, v.Output, v.Suite = r.resolve(req.RepoRoot, commitish), out, s.Name
			return v, false
		}
		if v, ok := judge(s, out, exit); !ok {
			return v, false
		}
	}
	return Verdict{}, true
}

// suiteFiles is the subset of files that belong to s.
func suiteFiles(s Suite, files []string) []string {
	var out []string
	for _, f := range cleanPaths(files) {
		if s.Matches(f) {
			out = append(out, f)
		}
	}
	return out
}

// existing keeps the repo-relative files present in the checkout at root: a
// placeholder must not name a file this commit does not have.
func existing(root string, files []string) []string {
	var out []string
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err == nil {
			out = append(out, f)
		}
	}
	return out
}

// addWorktree creates a detached worktree of commitish under TmpRoot and returns
// it with its removal. The removal is best-effort and logged: a leftover temp
// worktree is a disk-space problem, never a reason to drop a verdict the check
// already reached.
func (r *Runner) addWorktree(repoRoot, commitish string) (string, func(), error) {
	root := r.TmpRoot
	if root == "" {
		root = os.TempDir()
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(root, "tddcheck-")
	if err != nil {
		return "", nil, err
	}
	// git refuses to add a worktree at an existing path, so the mkdtemp slot is
	// vacated and its NAME reused — the race window is inside one temp root this
	// process owns.
	if err := os.Remove(dir); err != nil {
		return "", nil, err
	}
	if _, err := r.git(repoRoot, "worktree", "add", "--detach", dir, commitish); err != nil {
		return "", nil, err
	}
	return dir, func() {
		if _, err := r.git(repoRoot, "worktree", "remove", "--force", dir); err != nil {
			log.Printf("warning: tddcheck: could not remove the temp worktree %s: %v", dir, err)
			// The directory may survive the failed remove (a suite left a file git
			// will not delete); take it out ourselves and prune the admin record, so
			// the next check does not inherit a stale entry.
			_ = os.RemoveAll(dir)
			_, _ = r.git(repoRoot, "worktree", "prune")
		}
	}, nil
}

// redCommit reads the run's first commit.
func (r *Runner) redCommit(req Request) (string, error) {
	rng := req.Head
	if base := strings.TrimSpace(req.Base); base != "" {
		rng = base + ".." + req.Head
	}
	out, err := r.git(req.RepoRoot, "rev-list", "--reverse", "--first-parent", "--no-merges", rng)
	if err != nil {
		return "", err
	}
	return RedCommit(out), nil
}

// skipExempt drops req.Exempt from the first commit's files and, when nothing
// is left, moves on to the next commit of the run — a commit of the phase's own
// document alone is not where its work starts. red "" when no commit of the run
// holds anything but exempt paths.
func (r *Runner) skipExempt(req Request, red string, files []string) (string, []string, error) {
	if kept := dropExempt(files, req.Exempt); len(kept) > 0 {
		return red, kept, nil
	}
	rng := req.Head
	if base := strings.TrimSpace(req.Base); base != "" {
		rng = base + ".." + req.Head
	}
	out, err := r.git(req.RepoRoot, "rev-list", "--reverse", "--first-parent", "--no-merges", rng)
	if err != nil {
		return red, nil, err
	}
	past := false
	for _, line := range strings.Split(out, "\n") {
		sha := strings.TrimSpace(line)
		if sha == "" {
			continue
		}
		if !past {
			past = sha == red
			continue
		}
		next, err := r.commitFiles(req.RepoRoot, sha)
		if err != nil {
			return sha, nil, err
		}
		if kept := dropExempt(next, req.Exempt); len(kept) > 0 {
			return sha, kept, nil
		}
	}
	return "", nil, nil
}

// dropExempt is files without the exempt paths (compared cleaned, slash-separated).
func dropExempt(files, exempt []string) []string {
	ex := map[string]bool{}
	for _, e := range exempt {
		if e = strings.TrimSpace(e); e != "" {
			ex[path.Clean(filepath.ToSlash(e))] = true
		}
	}
	var out []string
	for _, f := range files {
		if !ex[path.Clean(filepath.ToSlash(f))] {
			out = append(out, f)
		}
	}
	return out
}

// commitFiles lists the repo-relative paths one commit touched.
func (r *Runner) commitFiles(repoRoot, commit string) ([]string, error) {
	out, err := r.git(repoRoot, "diff-tree", "--no-commit-id", "--name-only", "-r", commit)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if f := strings.TrimSpace(line); f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// changedSince returns the subset of files that differ between red and the tip —
// a change OR a deletion, which `git diff --quiet` reports identically and which
// mean the same thing here: the evidence is no longer what it was.
func (r *Runner) changedSince(req Request, red string, files []string) ([]string, error) {
	var changed []string
	for _, f := range files {
		_, err := r.git(req.RepoRoot, "diff", "--quiet", red, req.Head, "--", f)
		if err == nil {
			continue
		}
		// `git diff --quiet` exits 1 for "differs"; any other failure is a git
		// problem, not a finding, and must not be reported as tampering.
		if code, ok := exitCode(err); ok && code == 1 {
			changed = append(changed, f)
			continue
		}
		// Either git failed with another code, or the seam did not preserve one at
		// all — and in the second case "this file differs" and "git broke" are
		// indistinguishable. Both are returned as errors, which the caller turns
		// into an `error` verdict naming this file.
		//
		// This used to log and continue, reading an unjudgeable diff as "not
		// changed". That is the conservative answer to the wrong question: it
		// clears the file, so a frozen test could be edited and the check would
		// still pass as long as the diff that would have caught it failed.
		log.Printf("warning: tddcheck: could not diff %s between %s and %s: %v", f, shortSHA(red), req.Head, err)
		return nil, err
	}
	return changed, nil
}

// resolve turns a commitish into a SHA, falling back to the input.
func (r *Runner) resolve(repoRoot, commitish string) string {
	out, err := r.git(repoRoot, "rev-parse", commitish)
	if err != nil {
		return commitish
	}
	if sha := strings.TrimSpace(out); sha != "" {
		return sha
	}
	return commitish
}

// git runs one git command with this package's fixed prefix: hooks off (a temp
// worktree inherits them, and a post-checkout hook would fire for a checkout
// nobody asked for).
func (r *Runner) git(dir string, args ...string) (string, error) {
	return r.Git.Run(dir, append([]string{"-c", "core.hooksPath=/dev/null"}, args...)...)
}

// ExecCommand is the production Exec with the default env (ExecCommandEnv(nil)).
func ExecCommand(ctx context.Context, dir string, s Suite, timeout time.Duration) (string, int) {
	return ExecCommandEnv(nil)(ctx, dir, s, timeout)
}

// ExecCommandEnv is the production Exec: the suite's command as ARGV (no shell
// this runner did not start), in dir, under timeout, in env — nil meaning
// SuiteEnv of the daemon's own environment.
//
// No shell, deliberately. A `tdd.suites[].command` comes from a project's
// checked-in overlay, and running it through `sh -c` would make every shell
// metacharacter in it live — redirections, `&&` chains, globs expanded against
// whatever the temp worktree happens to contain. A project that genuinely wants a
// shell asks for one by name (`sh -c "…"`), which is visible in the config and in
// the log.
//
// A command that cannot be parsed, is empty or cannot start answers ExitNotFound
// — the shell's own code for it — so the check reads it as "did not run", never
// as a red suite.
func ExecCommandEnv(env []string) Exec {
	if env == nil {
		env = SuiteEnv(os.Environ())
	}
	return func(ctx context.Context, dir string, s Suite, timeout time.Duration) (string, int) {
		return execArgv(ctx, dir, s, timeout, env)
	}
}

func execArgv(ctx context.Context, dir string, s Suite, timeout time.Duration, env []string) (string, int) {
	argv, err := SplitArgs(s.Command)
	if err != nil {
		return "suite command is not parsable as argv: " + err.Error(), ExitNotFound
	}
	if len(argv) == 0 {
		return "suite command is empty", ExitNotFound
	}
	if timeout <= 0 {
		timeout = DefaultSuiteTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := spawncount.CommandContext(cctx, "tddcheck.suite", argv[0], argv[1:]...)
	cmd.Dir = dir
	// env is SuiteEnv-shaped: CI=1 so a suite that would otherwise open a watcher
	// or a TUI runs once and exits, the daemon's own SWARMERY_* dropped, the rest
	// of the daemon's environment kept — which is what makes a project's own
	// toolchain (asdf, nvm shims) work.
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	combined := string(out)
	switch {
	case cctx.Err() != nil && errors.Is(cctx.Err(), context.DeadlineExceeded):
		// A timeout is a FAILED run whose output says so — see Exec. The sentinel
		// text is asserted by a test and read by an operator; keep both in mind
		// before changing it.
		return strings.TrimSpace(combined + "\ntimeout after " + timeout.String()), ExitTimeout
	case err == nil:
		return combined, 0
	default:
		if code, ok := exitCode(err); ok {
			return combined, code
		}
		// It never started: a missing binary, a missing cwd, no permission.
		return strings.TrimSpace(combined + "\n" + err.Error()), ExitNotFound
	}
}

// exitCode extracts a process exit code from an error.
func exitCode(err error) (int, bool) {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), true
	}
	return 0, false
}

// SplitArgs splits a command line into argv, honouring one level of single or
// double quotes and nothing else: no variable expansion, no globbing, no
// operators. See ExecCommand for why it is not a shell.
func SplitArgs(cmd string) ([]string, error) {
	var (
		out   []string
		cur   strings.Builder
		quote rune
		open  bool
	)
	for _, ch := range cmd {
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
				continue
			}
			cur.WriteRune(ch)
		case ch == '\'' || ch == '"':
			quote, open = ch, true
		case ch == ' ' || ch == '\t' || ch == '\n':
			if cur.Len() > 0 || open {
				out = append(out, cur.String())
				cur.Reset()
				open = false
			}
		default:
			cur.WriteRune(ch)
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unbalanced %q", string(quote))
	}
	if cur.Len() > 0 || open {
		out = append(out, cur.String())
	}
	return out, nil
}

// tailBytes keeps the last n bytes of s.
func tailBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// shortSHA is a SHA as a log line wants it.
func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
