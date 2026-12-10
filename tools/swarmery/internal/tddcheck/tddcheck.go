// Package tddcheck is the DETERMINISTIC test-first check: given a phase run's
// base and branch tip, it answers "was this branch written test-first?" without
// asking an agent anything.
//
// Why it is deterministic, and why that matters:
//
//   - `**Verify:** on` grades a phase with a read-only agent session. That is the
//     right tool for "did the work meet its criteria", a judgement call. "Did the
//     first commit contain only tests, did they fail there, do they pass now, and
//     were they left alone in between" is not a judgement call — it is four
//     questions about a git history and two exit codes. An agent asked those
//     questions answers them inconsistently and costs a session; git answers them
//     the same way every time, for free.
//   - Before this existed, test-first was ADVICE: the phase contract asked for it,
//     nothing checked, and nothing could tell a run that wrote tests first from one
//     that wrote them alongside the code — or from one that softened a test until
//     the code passed. That last move is the one the check exists to refuse, and it
//     is invisible in a diff against the base: the test is there, it passes, and the
//     only evidence is the shape of the history.
//
// The vocabulary is two axes, deliberately:
//
//   - CLASS says whether the operator can do anything about it. `history` is a
//     property of commits already made — a mixed first commit, or tests that passed
//     at it — and no further work on the branch can change it; the run has to be
//     redone. `fixable` is a property of the current tip — tests still failing, or a
//     frozen test edited — and the next run can put it right.
//   - CHECK says which of the four questions failed, so the message can name the
//     files, the commit and the command's own output rather than a grade.
//
// Everything here is PURE: no git, no filesystem beyond reading a project.json,
// no clock. Runner (run.go) is the half that shells out.
package tddcheck

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
)

// Verdict values, as stamped on epic_phases.tdd_verdict.
const (
	// VerdictPass — every applicable check passed.
	VerdictPass = "pass"
	// VerdictFail — one check failed; Class/Check/Files/Commit/Output say which.
	VerdictFail = "fail"
	// VerdictNotApplicable — there was nothing to check, because the project
	// configures no `tdd.suites`. It is a PASSING verdict on purpose: a project
	// that has not declared its suites must behave exactly as it did before this
	// package existed (SC-7), and the completion gate therefore treats it as met.
	//
	// It is deliberately NOT used for a run with no commits. That case is a real
	// failure of the first check — there is no first commit holding only tests —
	// and collapsing the two would make the gate unable to tell "nothing to prove"
	// from "nothing was proven" without re-reading the project's config in three
	// read paths.
	VerdictNotApplicable = "not-applicable"
	// VerdictError — the check COULD NOT RUN: the history could not be read, a
	// temp worktree could not be created, no git boundary was wired. It does NOT
	// pass, and that is the whole of this verdict's existence.
	//
	// Every one of these cases used to answer VerdictNotApplicable, and the gate
	// treats that as met — so an unwritable temp root or a git that failed once
	// closed a `**TDD:** on` phase with no suite ever executed and no trace of it
	// on the row. The posture "a git stumble is not the phase's fault" was right
	// about the CLASS of the answer and wrong about its direction: the phase is
	// not blamed (Class is `blocked`, not `history`), but nothing confirms the
	// tests came first either, so the claim stays unproven and the phase waits.
	// Reason carries what stopped it, which is the only thing an operator can act
	// on.
	VerdictError = "error"
)

// Class values: can the operator still fix it on this branch?
const (
	ClassHistory = "history"
	ClassFixable = "fixable"
	// ClassBlocked is neither: the check never reached an answer, so the branch's
	// history is not what is wrong. The action is to fix what stopped the check
	// (disk, git, the daemon's own wiring) and run the phase again — a third
	// answer, because sending the operator to "redo the run" or to "write the
	// code" would both be wrong.
	ClassBlocked = "blocked"
)

// Check values: which of the four questions failed.
const (
	// CheckTestsOnly — the first commit of the run did not consist solely of files
	// the configured suites match (or there was no first commit at all).
	CheckTestsOnly = "tests-only"
	// CheckRed — a touched suite already PASSED at the first commit, so its tests
	// never failed for the right reason.
	CheckRed = "red"
	// CheckGreen — a touched suite still FAILS at the branch tip.
	CheckGreen = "green"
	// CheckFrozen — a test file from the first commit was changed or deleted later
	// in the run, without the doc releasing it via `**TDD allow:**`.
	CheckFrozen = "frozen"
	// CheckHollow — the tests exist and the history is in order, but they test
	// nothing: an assertion-free test, a skip or focus marker, a runner config
	// or a filter changed after the first commit, or fewer tests ran at the tip
	// than the first commit wrote (hollow.go). Runs only at quality ≥ standard.
	CheckHollow = "hollow"
	// CheckChurn — a test that existed BEFORE the run (at its base) was deleted,
	// lost a test function, or lost more assert lines than it gained (churn.go).
	// Every other edit to such a test is listed in Verdict.Churn without failing.
	// Runs only at quality ≥ standard.
	CheckChurn = "churn"
)

// ChurnEntry kinds.
const (
	// ChurnDeleted — a pre-existing test file, or a test function/case in it, is
	// gone at the tip. Fails the check unless `**TDD allow:**` releases the file.
	ChurnDeleted = "deleted"
	// ChurnWeakened — a pre-existing test file has fewer assert lines at the tip
	// than at the base. Fails the check unless released.
	ChurnWeakened = "weakened"
	// ChurnChanged — any other hunk that edits (not only adds to) a pre-existing
	// test file. Never fails; the reviewer is asked to justify it.
	ChurnChanged = "changed"
)

// ChurnEntry is one edit to a test that existed before the run: the file (its
// tip path; the base path for a deleted file), the line (in the tip file for an
// edit, in the base file for a deletion), and the old and new expectation line.
type ChurnEntry struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
	Old  string `json:"old"`
	New  string `json:"new"`
}

// Verdict is the check's answer.
//
// Pass and Verdict are both carried, and that redundancy is intentional: Verdict
// is the string the row stores and the gate compares, while Pass is the question
// every caller actually asks ("may this phase close?") — including for
// VerdictNotApplicable, which is a pass whose name does not look like one.
type Verdict struct {
	// Verdict is pass | fail | not-applicable | error.
	Verdict string
	// Pass is true for pass AND not-applicable — and for nothing else: an `error`
	// is a check that produced no evidence, which is not a reason to let the
	// phase close.
	Pass bool
	// Class is history | fixable | blocked, "" on a pass.
	Class string
	// Check is tests-only | red | green | frozen, "" on a pass.
	Check string
	// Files are the paths the failed check is about: the non-test paths of a mixed
	// first commit, or the frozen tests that changed. nil for the suite checks,
	// whose subject is a command, not a file.
	Files []string
	// Commit is the commit the failed check judged: the first commit for
	// tests-only / red / frozen, the tip for green. "" on a pass.
	Commit string
	// Output is the tail of what the suite printed, for red and green. "" otherwise.
	Output string
	// Suite is the name of the suite whose run failed, "" when the failure is not
	// about one suite.
	Suite string
	// Reason is the one-line explanation for a case that has no file and no
	// command behind it (no commits, no suites configured, a check that could not
	// run).
	Reason string
	// Fix is the remedy: what to do about this verdict, in one or two sentences
	// an executor's fix round and the operator's card both quote. Set on every
	// fail and every error; "" on a pass.
	Fix string
	// Line is the 1-based line in Files[0] a hollow finding is about; 0 otherwise.
	Line int
	// Pattern is the regex or glob a hollow finding matched (or, for no-assert,
	// looked for and did not find); "" otherwise.
	Pattern string
	// RedCommit is the run's first commit and RedFiles the paths it touched,
	// set on every verdict reached after the history was read — a pass AND
	// every later failure — and "" / nil before that (no commits, unreadable
	// history, no suites). Unlike Commit, which names what a FAILED check
	// judged, these are the check's subject on any outcome: the SC ↔ test
	// trace (internal/sctrace) reads its tags from exactly this commit.
	RedCommit string
	RedFiles  []string
	// Churn is the churn check's list of edits to pre-existing tests (churn.go),
	// set on every verdict reached after that check ran; nil when it did not run
	// (quality below standard) or found nothing.
	Churn []ChurnEntry
}

// Passed builds a passing verdict.
func Passed() Verdict { return Verdict{Verdict: VerdictPass, Pass: true} }

// NotApplicable builds the "nothing to check" verdict. See VerdictNotApplicable.
//
// Its ONE caller-visible case is a project that declares no `tdd.suites`.
// Anything that merely stopped the check from running is Errored: see
// VerdictError for what collapsing the two cost.
func NotApplicable(reason string) Verdict {
	return Verdict{Verdict: VerdictNotApplicable, Pass: true, Reason: reason}
}

// Errored builds the "could not run" verdict: non-passing, class `blocked`, and
// no failed check, because none of the four questions was reached.
func Errored(reason string) Verdict {
	return Verdict{Verdict: VerdictError, Class: ClassBlocked, Reason: reason}
}

// Fail builds a failing verdict of class/check with a reason.
func Fail(class, check, reason string) Verdict {
	return Verdict{Verdict: VerdictFail, Class: class, Check: check, Reason: reason}
}

// WithFix returns v with its remedy set.
func (v Verdict) WithFix(fix string) Verdict {
	v.Fix = fix
	return v
}

// Suite is one configured test suite: the files that belong to it, and the
// command that runs it.
//
// Globs are matched in the guard block's dialect (mdfence.GuardGlobMatch), so a
// project declares its test files exactly as a phase guard would protect them —
// one glob language in the system, not two.
//
// Command may carry two placeholders, each a whole argv word (ExpandCommand):
// `{files}` — the red commit's test files of THIS suite, relative to Cwd — and
// `{dirs}` — their directories as `./dir`. With them a suite runs the tests the
// phase wrote; without them it runs whatever the command runs, which for a
// whole-repository command means any test failing for a reason of its own makes
// `red` vacuous and `green` unreachable.
//
// Setup, when set, runs in the same checkout before Command (e.g. `npm ci`: a
// temp worktree has no node_modules). A setup that fails is the check not
// reaching the tests — an `error`, never a red.
type Suite struct {
	Name           string   `json:"name"`
	Globs          []string `json:"globs"`
	Command        string   `json:"command"`
	Setup          string   `json:"setup"`
	Cwd            string   `json:"cwd"`
	TimeoutSeconds int      `json:"timeoutSeconds"`
	// Hollow overrides the hollow check's patterns for this suite, field by
	// field: a field left unset keeps DefaultHollow's. nil = all defaults.
	Hollow *HollowRules `json:"hollow,omitempty"`
}

// The exit codes that mean "the suite never reached its tests", by the shell's
// own convention: 126 cannot execute, 127 not found (what `npm test` gives in a
// checkout with no node_modules, and what ExecCommand reports for a command
// that could not start). 124 is a timeout (ExecCommand's own sentinel).
const (
	ExitTimeout    = 124
	ExitCannotExec = 126
	ExitNotFound   = 127
)

// didNotRun reports whether exit says the suite never ran its tests at all —
// which is no evidence either way, at the first commit or at the tip.
func didNotRun(exit int) bool { return exit == ExitCannotExec || exit == ExitNotFound }

// The command placeholders (Suite.Command).
const (
	PlaceholderFiles = "{files}"
	PlaceholderDirs  = "{dirs}"
)

// ExpandCommand fills `{files}` and `{dirs}` in cmd from files — repo-relative
// paths, rewritten relative to cwd. `{dirs}` lists each distinct directory once,
// as `./dir` (or `.` for cwd itself), in first-seen order, which is the form
// `go test` takes a package in. A word holding whitespace or a quote is quoted
// so SplitArgs reads it back as one argument. A command without placeholders is
// returned unchanged.
func ExpandCommand(cmd, cwd string, files []string) string {
	if !strings.Contains(cmd, PlaceholderFiles) && !strings.Contains(cmd, PlaceholderDirs) {
		return cmd
	}
	cwd = strings.Trim(strings.TrimPrefix(strings.TrimSpace(cwd), "./"), "/")
	var rels, dirs []string
	seen := map[string]bool{}
	for _, f := range cleanPaths(files) {
		rel := f
		if cwd != "" {
			if r, err := filepath.Rel(filepath.FromSlash(cwd), filepath.FromSlash(f)); err == nil {
				rel = filepath.ToSlash(r)
			}
		}
		rels = append(rels, rel)
		d := path.Dir(rel)
		if d != "." && !strings.HasPrefix(d, "../") {
			d = "./" + d
		}
		if !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	out := strings.ReplaceAll(cmd, PlaceholderFiles, quoteWords(rels))
	return strings.ReplaceAll(out, PlaceholderDirs, quoteWords(dirs))
}

// quoteWords joins words with spaces, quoting the ones SplitArgs would split.
func quoteWords(words []string) string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		switch {
		case !strings.ContainsAny(w, " \t\n'\""):
			out = append(out, w)
		case !strings.Contains(w, `"`):
			out = append(out, `"`+w+`"`)
		default:
			out = append(out, `'`+w+`'`)
		}
	}
	return strings.Join(out, " ")
}

// DaemonEnvPrefix names the daemon's own settings (routing, budgets, ports). A
// project's suite has no business reading them, and on a live daemon some of
// them change what the daemon's OWN test suite does — so they are dropped
// before a suite runs, and the check's own budget is added back explicitly
// (phaserun applies the tdd grant on top).
const DaemonEnvPrefix = "SWARMERY_"

// SuiteEnv is base without the daemon's own variables and with CI=1, so a
// suite that would otherwise open a watcher or a TUI runs once and exits. The
// rest of base is kept: it is what makes a project's toolchain (asdf, nvm
// shims, GOPATH) work.
func SuiteEnv(base []string) []string {
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, DaemonEnvPrefix) || k == "CI" {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "CI=1")
}

// complete reports whether the suite can be both matched and run. A half-declared
// suite is dropped by Suites rather than carried: a suite with no globs matches
// nothing (so it is never touched, so it never runs) and one with no command
// cannot be run at all — keeping either would only make the runner trip over it.
func (s Suite) complete() bool {
	if strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.Command) == "" {
		return false
	}
	for _, g := range s.Globs {
		if strings.TrimSpace(g) != "" {
			return true
		}
	}
	return false
}

// Matches reports whether the repo-relative path belongs to this suite.
func (s Suite) Matches(p string) bool {
	p = strings.TrimPrefix(strings.TrimSpace(p), "./")
	if p == "" {
		return false
	}
	for _, g := range s.Globs {
		if mdfence.GuardGlobMatch(g, p) {
			return true
		}
	}
	return false
}

// projectTDD is the subset of a consumer's project.json this package reads
// (overlays/_schema/project.schema.json → tdd).
type projectTDD struct {
	TDD *struct {
		Suites []Suite `json:"suites"`
	} `json:"tdd"`
}

// Suites returns the `tdd.suites` of the FIRST project.json in paths that
// declares a usable one, or nil.
//
// Same posture as every other hint the daemon reads from a consumer's overlay
// (compare actuals.AreaDepth): a missing file, an unparsable file or a
// half-declared suite is skipped, never fatal. A project that declares nothing
// gets nil, which is what makes the whole mechanism invisible to it.
func Suites(paths ...string) []Suite {
	for _, p := range paths {
		if p == "" {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var cfg projectTDD
		if err := json.Unmarshal(raw, &cfg); err != nil {
			continue
		}
		if cfg.TDD == nil {
			continue
		}
		var out []Suite
		for _, s := range cfg.TDD.Suites {
			if s.complete() {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// RedCommit returns the first commit of `git rev-list --reverse <base>..<head>`
// — the run's FIRST commit, which is the one the whole check hinges on. "" when
// the run made none.
func RedCommit(revListReverse string) string {
	for _, line := range strings.Split(revListReverse, "\n") {
		if sha := strings.TrimSpace(line); sha != "" {
			return sha
		}
	}
	return ""
}

// TestsOnly reports whether every path in files belongs to some suite, and names
// the ones that do not.
//
// A commit with NO files is not tests-only: the question is "does the first
// commit consist of tests", and an empty commit consists of nothing.
func TestsOnly(suites []Suite, files []string) (ok bool, others []string) {
	clean := cleanPaths(files)
	if len(clean) == 0 {
		return false, nil
	}
	for _, f := range clean {
		if !anySuiteMatches(suites, f) {
			others = append(others, f)
		}
	}
	return len(others) == 0, others
}

// TouchedSuites returns the suites with at least one glob match in files, in the
// order they were declared.
//
// Only these run. A project with a Go suite and a web suite pays for the web
// suite alone when the run's first commit held only `*.test.tsx` — the check is
// about the tests the phase WROTE, and running a suite the phase never touched
// measures the repository's health, not the phase's history.
func TouchedSuites(suites []Suite, files []string) []Suite {
	clean := cleanPaths(files)
	var out []Suite
	for _, s := range suites {
		for _, f := range clean {
			if s.Matches(f) {
				out = append(out, s)
				break
			}
		}
	}
	return out
}

// Frozen returns the files that must not change after the first commit: every
// path not released by allow, sorted the way files were given.
//
// `allow` is read with the guard block's own allow dialect
// (mdfence.GuardAllowed): a literal path releases exactly that file, a glob
// releases what it matches. The release exists because a test can legitimately
// need one later edit — a compile error IN THE TEST, a renamed symbol the test
// names — and a rule with no escape hatch gets worked around instead of followed.
func Frozen(files []string, allow []string) []string {
	var out []string
	for _, f := range cleanPaths(files) {
		if mdfence.GuardAllowed(allow, f) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// DefaultSuiteTimeout bounds a suite with no bound of its own and no daemon
// command timeout: long enough for a real suite, short enough that a wedged one
// does not hold the phase's slot all day.
const DefaultSuiteTimeout = 30 * time.Minute

// SuiteTimeout is the bound one suite run gets: the SMALLER of the suite's own
// `timeoutSeconds` and the daemon's `cmd.timeout`, because each is a promise
// about a different thing (this suite is not worth more than N seconds; no
// command this daemon starts runs longer than T) and the stricter promise wins.
// A zero means "unset" on either side; both unset gives DefaultSuiteTimeout.
func SuiteTimeout(suiteSeconds int, cmdTimeout time.Duration) time.Duration {
	suite := time.Duration(suiteSeconds) * time.Second
	switch {
	case suite > 0 && cmdTimeout > 0:
		return min(suite, cmdTimeout)
	case suite > 0:
		return suite
	case cmdTimeout > 0:
		return cmdTimeout
	default:
		return DefaultSuiteTimeout
	}
}

// SuiteNames lists suites by name, for a log line.
func SuiteNames(suites []Suite) []string {
	out := make([]string, 0, len(suites))
	for _, s := range suites {
		out = append(out, s.Name)
	}
	return out
}

// anySuiteMatches reports whether p belongs to any suite.
func anySuiteMatches(suites []Suite, p string) bool {
	for _, s := range suites {
		if s.Matches(p) {
			return true
		}
	}
	return false
}

// cleanPaths trims, drops empties and de-duplicates, keeping first-seen order.
func cleanPaths(files []string) []string {
	seen := make(map[string]bool, len(files))
	out := make([]string, 0, len(files))
	for _, f := range files {
		f = strings.TrimPrefix(strings.TrimSpace(f), "./")
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// SortedPaths is cleanPaths plus a sort, for a verdict's Files when the order it
// was discovered in carries no meaning.
func SortedPaths(files []string) []string {
	out := cleanPaths(files)
	sort.Strings(out)
	return out
}
