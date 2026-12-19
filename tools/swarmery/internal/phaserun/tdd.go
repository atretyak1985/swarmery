package phaserun

// The deterministic test-first stage (migration 0142, internal/tddcheck).
//
// Where it sits, and why: in runAndHandle's defer, AFTER the doc has been
// returned and the guard/stop stages have run, and BEFORE the review and the
// verifier. Three reasons, in order of how much they would cost to get wrong:
//
//  1. It must come before the review and the verify stages because both spend a
//     Claude session. A phase whose history is not test-first has an answer
//     already, from git, for free; grading it first would pay for a judgement the
//     operator is going to act on anyway.
//  2. It must come before removeWorktree only incidentally — unlike the verifier
//     it does NOT read the phase's worktree, it checks out its own. That is the
//     point: the tree the reviewer and the verifier grade must be exactly what the
//     executor left, and running a test suite in it would change it.
//  3. It must come after returnDoc, because the allow list it honours is the
//     doc's `**TDD allow:**` as the run returned it — read from the doc itself
//     (tddAllowNow), since the row is only as fresh as the last scan.
//
// The stage is BLOCKING, like verifyRun: the phase's slot stays held for the
// duration, which is what stops a retry from reusing the worktree path under it,
// and the derived grant (kind `tdd`) is what the pool admits the suite runs
// under. It never fails a run: every stumble is a `not-applicable` verdict with
// the reason, logged — a check that could not run must not turn a phase that DID
// land work into a failure.

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// TDDOn / TDDOff mirror wsingest's epic_phases.tdd_mode values, re-exported here
// so this package's own skip predicate reads without a cross-import at every
// call site.
const (
	TDDOn  = "on"
	TDDOff = "off"
)

// TDDChecker is the check behind a seam, for the reason every other stage has
// one: the stage's ORDER and its stamping are what this package owns, and they
// have to be testable without a git fixture and a real test suite.
type TDDChecker interface {
	Check(ctx context.Context, req tddcheck.Request) tddcheck.Verdict
}

// tddGate serializes the checks across the whole daemon.
//
// One at a time, deliberately, and this is the mechanism behind the `tdd` pool
// kind's one-worker default (poolcfg.kindWorkerDefaults): two projects' suites
// running at once on one machine is how a green suite goes red for reasons that
// have nothing to do with either phase being checked — and a flaky verdict is
// worse than a slow one, because it holds a phase the operator cannot unblock by
// doing anything to their code.
var tddGate = make(chan struct{}, 1)

// tddApplies reports whether the stage runs for this run.
//
// `done` only — not `partial`, which verifyRun does accept. The two differ
// because they measure different things: the verifier grades a DIFF, and a
// partial run's diff is real work worth grading; this check judges a HISTORY
// against the claim "this phase was written test-first", and a run that stopped
// with criteria left open has not finished making that history. Checking it
// early would stamp a `fail` that the next continuation would have fixed, and the
// stamped fail is what the gate reads.
func tddApplies(mode, endState, worktreePath string) bool {
	if mode == "" || mode == TDDOff {
		return false
	}
	return endState == "done" && worktreePath != ""
}

// tddChecker is the check this stage runs through: the one the daemon wired
// explicitly, or — when nothing did — the production runner built from the
// service's OWN git seam, which the daemon assigns anyway (main.go:
// phaserunSvc.Git = wtMgr.Git).
//
// The derivation is the fix for a defect that shipped once already: the field
// was the only way in, nothing in the daemon ever assigned it, and the result
// was a stage that returned immediately on every real run — so a `**TDD:** on`
// phase stamped no verdict and the gate held it forever on "carries no verdict",
// with no action available that could clear it. A seam whose production value has
// to be remembered in a composition root nothing tests is a seam that will be
// forgotten again; this way the invariant is "a service that can run git can run
// this check", and a test holds it.
//
// Returns nil only when there is no git at all, which tddStage reports rather
// than passes.
func (s *Service) tddChecker() TDDChecker {
	if s.TDD != nil {
		return s.TDD
	}
	if s.Git == nil {
		return nil
	}
	return NewTDDRunner(s.Git, tddTmpRoot(), s.tddCmdTimeout)
}

// tddCmdTimeout is the daemon's live `cmd.timeout` (poolcfg), or 0 when the pool
// is not wired or the rule is off — which SuiteTimeout reads as "unset", leaving
// a suite its own bound. Read per check, so a settings write is seen by the next
// one.
func (s *Service) tddCmdTimeout() time.Duration {
	if s.Pool == nil {
		return 0
	}
	return s.Pool().CmdTimeout
}

// tddTmpRoot is where the check's throwaway worktrees live: the OS temp dir, NOT
// under the daemon's worktree root, which the worktree-cleanup CLI scans and
// would count a check's half-second checkout as a stale phase worktree.
func tddTmpRoot() string { return filepath.Join(os.TempDir(), "swarmery-tddcheck") }

// tddStage runs the check for a settled run and stamps the verdict.
//
// It returns the verdict it stamped and whether it stamped one, so the follow-up
// (tddFollowUp) acts on the same answer the gate will read instead of reading
// the row back.
func (s *Service) tddStage(phaseID int64, info phaseInfo, acq worktree.Acquired, endState string) (v tddcheck.Verdict, ran bool) {
	if !tddApplies(info.TDDMode, endState, acq.Path) {
		return tddcheck.Verdict{}, false
	}
	return s.tddCheck(phaseID, info, acq.StartPoint, acq.Branch)
}

// tddCheck runs the check on branch (whose run started at startPoint) and
// stamps the verdict — the body of tddStage, and of a rerun-check
// (AdmitTDDRecheck), which has a branch but no run that just ended.
func (s *Service) tddCheck(phaseID int64, info phaseInfo, startPoint, branch string) (v tddcheck.Verdict, ran bool) {
	check := s.tddChecker()
	if check == nil {
		// Stamped, not skipped. An empty verdict column holds the phase (phasegate:
		// "carries no verdict — the check never ran") and says nothing about WHY,
		// which leaves an operator waiting for a check that is never coming. The
		// error names the daemon's own gap.
		v = tddcheck.Errored(
			"this daemon has no git boundary wired for the test-first check, so the phase's claim could not be checked").
			WithFix("wire the daemon's git boundary for phase runs, then re-run the check (the branch was not judged, so nothing on it needs to change)")
		s.stampTDD(phaseID, v, "")
		return v, true
	}
	suites := tddcheck.Suites(projectJSONPaths(info)...)
	if len(suites) == 0 {
		// Stamped, not skipped, and that is load-bearing: the gate holds a
		// dispatched `**TDD:** on` phase that carries NO verdict, so a project
		// without `tdd.suites` would otherwise be held forever with no action that
		// could clear it. `not-applicable` is the gate's "nothing to prove" (SC-7).
		v = tddcheck.NotApplicable("the project declares no tdd.suites, so there is nothing to check")
		s.stampTDD(phaseID, v, "")
		return v, true
	}

	// One check at a time across the daemon. Announced when it has to wait, so
	// the phase's log says "waiting for a test slot" rather than going quiet for
	// as long as another project's suite takes.
	select {
	case tddGate <- struct{}{}:
	default:
		log.Printf("phaserun: phase=%d waiting for a test slot before the test-first check", phaseID)
		tddGate <- struct{}{}
	}
	defer func() { <-tddGate }()

	// Inside the phase's own reservation, which is still held here — the same
	// contract the review and verify stages run under (stageGrant). Nothing extra
	// is reserved; the grant is BOOKKEEPING, so the pool's status names the suite
	// runs with kind `tdd` and their budget instead of attributing minutes of test
	// execution to the phase's executor.
	grant, untrack := s.trackTDD(phaseID)
	defer untrack()

	base := s.verifyBaseFor(phaseID, info.RepoRoot, startPoint, branch)
	head := branch
	log.Printf("phaserun: phase=%d test-first check base=%s head=%s suites=%v",
		phaseID, shortSHA(base), head, tddcheck.SuiteNames(suites))

	v = check.Check(context.Background(), tddcheck.Request{
		RepoRoot: info.RepoRoot,
		Base:     base,
		Head:     head,
		Suites:   suites,
		Allow:    tddAllowNow(info),
		Env:      tddSuiteEnv(grant),
		Quality:  s.qualityLevelOf(phaseID),
		Exempt:   s.tddExempt(info),
	})
	s.stampTDD(phaseID, v, s.branchTip(info.RepoRoot, head))
	// After the stamp, from the same answer: the SC ↔ test trace reads its tags
	// from the red commit this verdict judged (spectrace.go).
	s.specTraceTested(phaseID, info, v, suites)
	if !v.Pass {
		log.Printf("warning: phaserun: phase=%d test-first check FAILED %s/%s: %s",
			phaseID, v.Class, v.Check, v.Reason)
	}
	return v, true
}

// tddAllowNow is the doc's `**TDD allow:**` list as the doc stands when the
// check runs, so a row the run itself wrote and returned releases its files in
// that run's own check. info.TDDAllow is the copy read at admission; it stays in
// force only when the doc cannot be read.
func tddAllowNow(info phaseInfo) []string {
	if info.DocPath == "" {
		return info.TDDAllow
	}
	body, err := os.ReadFile(info.DocPath)
	if err != nil {
		log.Printf("warning: phaserun: the phase doc %s is unreadable for the test-first allow list: %v — using the list read at admission", info.DocPath, err)
		return info.TDDAllow
	}
	return wsingest.ParseTDDAllow(string(body))
}

// qualityLevelOf is the effective quality level stamped on the phase when its
// run started (quality.go, epic_phases.quality_level) — the level this run's
// check is asked to apply. "" (read as off) when unreadable: a check that
// cannot tell the level must not grow stricter than the run was promised.
func (s *Service) qualityLevelOf(phaseID int64) string {
	var level string
	if err := s.DB.QueryRow(`SELECT COALESCE(quality_level, '') FROM epic_phases WHERE id = ?`, phaseID).Scan(&level); err != nil {
		log.Printf("warning: phaserun: phase=%d quality level unreadable for the test-first check: %v — checking at off", phaseID, err)
		return ""
	}
	return level
}

// trackTDD lists this check in the pool's status under kind `tdd`, derived from
// the phase's own reservation, and returns that grant with the untrack. nil
// grant and a no-op untrack without the pool seams, so an unwired service still
// checks.
//
// The grant is not only bookkeeping: tddSuiteEnv applies its budget to the
// suite processes, which is what makes `profile.tdd.workers` reach the suite
// (GOFLAGS -p, the CPU-cap preload) instead of describing it.
func (s *Service) trackTDD(phaseID int64) (*runcore.Grant, func()) {
	if s.Requests == nil || s.Slots == nil {
		return nil, func() {}
	}
	p := s.Requests(poolcfg.KindTDD, nil)
	p.Key = "tdd:" + strconv.FormatInt(phaseID, 10)
	if parent, ok := s.Slots.GrantOf(s.slotKey(phaseID)); ok {
		g := parent.Derive(poolcfg.KindTDD, "", runcore.Share{Workers: p.BudgetWorkers, MemMB: p.BudgetMemMB})
		g.Key = p.Key
		return &g, s.Slots.TrackUnpooled(g)
	}
	g := runcore.UnpooledGrant(p)
	return &g, s.Slots.TrackUnpooled(g)
}

// tddSuiteEnv is the environment the suites run in: the daemon's own minus its
// SWARMERY_* settings (tddcheck.SuiteEnv — on a live daemon those include the
// routing variables that change what this repository's own tests do), with the
// tdd grant's budget applied on top. A nil grant applies no budget.
func tddSuiteEnv(g *runcore.Grant) []string {
	return runcore.GrantEnv(tddcheck.SuiteEnv(os.Environ()), g)
}

// stampTDD writes the verdict trio. Daemon-owned columns — see migration 0142
// on why they are absent from wsingest.PhaseUpsertSQL.
func (s *Service) stampTDD(phaseID int64, v tddcheck.Verdict, head string) {
	if _, err := s.DB.Exec(
		`UPDATE epic_phases SET tdd_verdict = ?, tdd_detail = ?, tdd_head = ? WHERE id = ?`,
		v.Verdict, tddDetail(v), head, phaseID); err != nil {
		log.Printf("error: phaserun: phase=%d could not stamp the TDD verdict: %v", phaseID, err)
	}
}

// tddDetailDTO is epic_phases.tdd_detail: everything the phase view needs to say
// what failed and what to do, and nothing the row already carries.
type tddDetailDTO struct {
	Class  string   `json:"class"`
	Check  string   `json:"check"`
	Files  []string `json:"files"`
	Commit string   `json:"commit"`
	Output string   `json:"output"`
	Suite  string   `json:"suite"`
	Reason string   `json:"reason"`
	// Fix, Line and Pattern are the remedy and a hollow finding's location
	// (tddcheck.Verdict). omitempty, so a verdict that has none — every pass —
	// stamps the same detail it always did.
	Fix     string `json:"fix,omitempty"`
	Line    int    `json:"line,omitempty"`
	Pattern string `json:"pattern,omitempty"`
	// Churn is the churn check's list of edits to tests that existed before the
	// run (tddcheck.ChurnEntry). omitempty for the same reason: a verdict the
	// check did not run for (quality off) stamps the detail it always did.
	Churn []tddcheck.ChurnEntry `json:"churn,omitempty"`
}

// TDDDetailJSON is the epic_phases.tdd_detail a verdict stamps — exported so
// the API's tests can stamp a row exactly as the stage does.
func TDDDetailJSON(v tddcheck.Verdict) string { return tddDetail(v) }

// tddDetail renders a verdict's detail JSON. Always valid JSON, including for a
// pass: the reader is a UI that parses the column, and a "" would make every
// consumer handle two shapes.
func tddDetail(v tddcheck.Verdict) string {
	d := tddDetailDTO{
		Class: v.Class, Check: v.Check, Commit: v.Commit,
		Output: v.Output, Suite: v.Suite, Reason: v.Reason,
		Files: v.Files, Fix: v.Fix, Line: v.Line, Pattern: v.Pattern,
		Churn: v.Churn,
	}
	if d.Files == nil {
		d.Files = []string{}
	}
	b, err := json.Marshal(d)
	if err != nil {
		// Unreachable for a struct of strings; a non-empty, parsable fallback beats
		// writing a "" the UI would have to special-case.
		return `{"class":"","check":"","files":[],"commit":"","output":"","suite":"","reason":"detail could not be encoded"}`
	}
	return string(b)
}

// projectJSONPaths lists the project.json files a `tdd.suites` declaration may
// live in, in priority order: the repo the run executed in, the workspace
// overlay, then the project root — the same three sources actuals.projectJSONs
// reads its area-depth knob from, so a consumer declares every daemon-read knob
// in one place.
func projectJSONPaths(info phaseInfo) []string {
	var out []string
	if info.RepoRoot != "" {
		out = append(out, filepath.Join(info.RepoRoot, ".claude", "project.json"))
	}
	if info.WorkspaceRoot != "" {
		out = append(out, filepath.Join(info.WorkspaceRoot, "overlay", "project.json"))
	}
	if info.ProjectPath != "" && info.ProjectPath != info.RepoRoot {
		out = append(out, filepath.Join(info.ProjectPath, ".claude", "project.json"))
	}
	return out
}

// NewTDDRunner is the production checker: tddcheck.Runner with a git seam and a
// temp root for its throwaway worktrees.
//
// cmdTimeout is a FUNCTION, not a value, so each check reads the bound in force
// when it starts rather than the one that happened to be set when the daemon
// booted. It is sampled once per check and not again, so a settings write cannot
// retime a suite that is already running.
//
// Exported because a daemon may want its own seam or root; the stage builds this
// same thing from the service's git seam when nothing does (see tddChecker).
func NewTDDRunner(git tddcheck.Git, tmpRoot string, cmdTimeout func() time.Duration) TDDChecker {
	return &tddRunner{git: git, tmpRoot: tmpRoot, cmdTimeout: cmdTimeout}
}

// tddRunner adapts tddcheck.Runner to TDDChecker: one Runner per check, so the
// call log of one check is never mixed with another's.
type tddRunner struct {
	git        tddcheck.Git
	tmpRoot    string
	cmdTimeout func() time.Duration
	mu         sync.Mutex
}

func (t *tddRunner) Check(ctx context.Context, req tddcheck.Request) tddcheck.Verdict {
	t.mu.Lock()
	defer t.mu.Unlock()
	root := t.tmpRoot
	if root == "" {
		root = tddTmpRoot()
	}
	r := &tddcheck.Runner{Git: t.git, TmpRoot: root}
	if t.cmdTimeout != nil {
		// 0 stays 0: `cmd.timeout` off means the daemon bounds nothing, and
		// SuiteTimeout then leaves each suite its own `timeoutSeconds`. Turning the
		// off state into a bound here would silently override a project that asked
		// for a longer one.
		r.CmdTimeout = t.cmdTimeout()
	}
	return r.Check(ctx, req)
}
