package phaserun

// The strict test-writer stage (proportional quality gates, phase 8; SC-8, D-5).
//
// The weakest point of a test-first phase is that ONE agent writes both the code
// and the tests that judge it: nothing stops it from writing the tests it already
// knows the code will pass. At an effective quality of strict (or auto resolving
// to strict) with `**TDD:** on`, an independent session runs FIRST, in the run's
// worktree, before the executor:
//
//   - it sees only the phase's intent and promises — `## In plain words`,
//     `## Goal`, `## Acceptance Criteria`, `## Out of scope`, the spec criteria the
//     doc's `**Covers:**` names, and the project's `tdd.suites` (D-5). Never the
//     implementation plan or the agent prompt: the brief's shape is what makes its
//     tests independent of the code to come;
//   - it may write only files the suites' test globs match (its allow-list names
//     exactly those globs, and a post-run audit of the worktree enforces it), and
//     it commits once;
//   - the daemon then checks that commit with the deterministic test-first runner
//     (internal/tddcheck): tests-only, RED at the commit, not hollow.
//
// Success hands the executor a worktree whose first commit holds the failing
// tests, and a prompt that says they are frozen (TestWriterNote); the run-end TDD
// check then runs unchanged, with this commit as its red commit. Failure — no
// commit, a write outside the globs, suites that pass at the commit, a check that
// could not run — hands the phase to the operator with cause `test-writer` and
// the executor never starts. A commit the daemon rejected is first the
// test-writer's to rewrite: the attempt is discarded and a new session is told
// why, up to testWriterMaxAttempts sessions a run.

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The stage's states (epic_phases.testwriter_state, migration 0148). "" is a
// phase whose current run never ran the stage.
const (
	TestWriterRunning = "running"
	TestWriterDone    = "done"
	TestWriterFailed  = "failed"
)

// HandoverTestWriter is the review_handovers cause (and the run_error prefix) of
// a failed stage.
const HandoverTestWriter = "test-writer"

// The stage's daemon keys (internal/settings, group verification, live): each is
// read at every stage start. Unset, each falls back to the review stage's own
// key, then to that key's fallback.
const (
	TestWriterPermEnv    = "SWARMERY_TESTWRITER_PERMISSION_MODE"
	TestWriterTimeoutEnv = "SWARMERY_TESTWRITER_TIMEOUT_MIN"
)

// defaultTestWriterTimeout is the bound when none of the timeout keys is set:
// the review's and the verifier's own default.
const defaultTestWriterTimeout = 15 * time.Minute

// testWriterTimeout is the stage's hard wall clock: SWARMERY_TESTWRITER_TIMEOUT_MIN,
// else the review's SWARMERY_REVIEW_TIMEOUT_MIN, else the verifier's
// SWARMERY_VERIFY_TIMEOUT_MIN, else 15 minutes — the chain main.go applies to the
// review stage, read live.
func testWriterTimeout() time.Duration {
	for _, env := range []string{TestWriterTimeoutEnv, "SWARMERY_REVIEW_TIMEOUT_MIN", "SWARMERY_VERIFY_TIMEOUT_MIN"} {
		if v, err := strconv.Atoi(strings.TrimSpace(settings.Getenv(env))); err == nil && v > 0 {
			return time.Duration(v) * time.Minute
		}
	}
	return defaultTestWriterTimeout
}

// testWriterPermKnob is the --permission-mode knob of the stage's spawn: its own
// when set, the reviewers' (verify.ReviewPermEnv) otherwise. Either resolves on
// the read-only site — dontAsk with the explicit allow-list — unless a knob says
// otherwise.
func testWriterPermKnob() string {
	if strings.TrimSpace(settings.Getenv(TestWriterPermEnv)) != "" {
		return TestWriterPermEnv
	}
	return verify.ReviewPermEnv
}

// testWriterApplies is the run-start decision (D-5's gate): strict, test-first,
// with suites to write for, on a run that starts a fresh branch — a run that
// continues its own branch (returned, a review or TDD fix round) already has its
// red commit. why names the inputs for the log line.
func testWriterApplies(level quality.Level, tddMode string, suites []tddcheck.Suite, fresh bool) (ok bool, why string) {
	why = fmt.Sprintf("quality=%s tdd=%s suites=%d fresh=%v", level, tddMode, len(suites), fresh)
	return level == quality.Strict && tddMode == TDDOn && len(suites) > 0 && fresh, why
}

// TestWriterNoteLead opens the executor's note after a successful stage.
const TestWriterNoteLead = "THE FAILING TESTS ARE ALREADY COMMITTED."

// TestWriterNote is what the executor reads in place of the test-first rule when
// the stage has written its tests: the commit is the run's FIRST commit, and its
// tests are frozen — the TDD check at the run's end refuses any change to them.
func TestWriterNote(commit string) string {
	return TestWriterNoteLead + " An independent test-writer stage wrote this phase's tests from its goal and acceptance criteria before you started, " +
		"and committed them as " + commit + " — the FIRST commit of this run. Those tests are FROZEN: do not edit, delete, rename, skip or weaken them " +
		"unless the doc's `**TDD allow:**` row names the file; the daemon checks the branch's history when the run ends. " +
		"Your job is the code that makes them pass: write it in later commits, until the suites pass at the branch tip. " +
		"If a test asks for something the criteria do not, stop and say so (a `kind: stop` block) instead of editing it. " +
		"History is never rewritten: no `git rebase`, no `git reset`, no `git commit --amend`, no force — a mistake is fixed by a new commit."
}

// promptContractAnchor is the sentence the executor's contract opens with — where
// TestWriterNote goes when the prompt carries no test-first rule to replace.
const promptContractAnchor = "The phase document below is your complete contract."

// withTestWriterNote puts note into an executor prompt built before the stage
// ran: in place of the test-first rule (which asks the executor to make the
// first commit the stage already made), or ahead of the contract when the
// prompt carries none.
func withTestWriterNote(prompt, rule, note string) string {
	if rule != "" && strings.Contains(prompt, rule) {
		return strings.Replace(prompt, rule, note, 1)
	}
	if i := strings.Index(prompt, promptContractAnchor); i >= 0 {
		return prompt[:i] + note + "\n\n" + prompt[i:]
	}
	return note + "\n\n" + prompt
}

// testWriterSections are the doc sections the brief carries (D-5), in order,
// under the canonical headings the brief prints.
var testWriterSections = []string{"In plain words", "Goal", "Acceptance Criteria", "Out of scope"}

// buildTestWriterBrief is everything the test-writer is told about the phase: the
// sections D-5 names (wsingest.Section, nothing else of the doc), the spec
// criteria the doc's `**Covers:**` names (only those), and the suites' globs and
// commands. Pure.
func buildTestWriterBrief(doc string, spec []wsingest.SpecCriterion, suites []tddcheck.Suite) string {
	var b strings.Builder
	b.WriteString("BRIEF — the phase's intent and promises. Its implementation plan is withheld on purpose: test what the criteria promise, not how anyone means to build it.\n")
	for _, h := range testWriterSections {
		if body := wsingest.Section(doc, h); body != "" {
			b.WriteString("\n## " + h + "\n\n" + body + "\n")
		}
	}
	covered := map[string]bool{}
	for _, cid := range wsingest.ParseCovers(doc) {
		covered[strings.ToUpper(cid)] = true
	}
	var lines []string
	for _, c := range spec {
		if covered[strings.ToUpper(c.Cid)] {
			lines = append(lines, "- **"+c.Cid+"** — "+c.Text)
		}
	}
	if len(lines) > 0 {
		b.WriteString("\n## Spec criteria this phase covers\n\nTag every test with the id it proves.\n\n" + strings.Join(lines, "\n") + "\n")
	}
	b.WriteString("\n## Test suites\n\nYou may write only files these globs match. `{files}` in a command stands for your test files and `{dirs}` for their directories (as `./dir`), relative to the suite's cwd.\n\n")
	for _, s := range suites {
		line := "- " + s.Name + " — test globs: " + strings.Join(s.Globs, ", ") + " — command: `" + s.Command + "`"
		if cwd := strings.TrimSpace(s.Cwd); cwd != "" {
			line += " (run from `" + cwd + "`)"
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// testWriterMaxAttempts bounds the stage's sessions in one run: the first, and a
// rewrite after each commit the daemon rejected. A stage still rejected after
// that many is not converging, and each attempt is a whole session.
const testWriterMaxAttempts = 3

// testWriterRetryLead opens the part of the prompt that names a rejection.
const testWriterRetryLead = "YOUR PREVIOUS ATTEMPT WAS REJECTED."

// testWriterBudgetLine tells the stage its hard timeout (testWriterTimeout), or ""
// for none. The commit is the stage's only product, so that is what it protects.
func testWriterBudgetLine(budget time.Duration) string {
	if budget < time.Minute {
		return ""
	}
	return fmt.Sprintf("\n\nTIME BUDGET: %d minutes from your start, running the suites included. At the limit the process is killed and uncommitted tests are lost. "+
		"Read only the code the criteria touch, run only your own tests, and leave time to commit.", int(budget/time.Minute))
}

// testWriterPrompt is the stage's whole prompt: the role, the daemon-API rule,
// the time budget, the phase's title and the brief — and, after a rejected attempt (rejection is
// the daemon's reason), what was wrong with it. The rejection names files, lines
// and rules, never the implementation plan the brief withholds.
func testWriterPrompt(title, brief string, daemonPort int, budget time.Duration, rejection string) string {
	p := testWriterRole + "\n\n" + verify.DaemonAPINotice(daemonPort) + testWriterBudgetLine(budget) + "\n\nPHASE: " + title + "\n\n" + brief
	if rejection = strings.TrimSpace(rejection); rejection != "" {
		p += "\n" + testWriterRetryLead + " The daemon checked the commit of the previous test-writer session for this phase and refused it: " +
			clipRunes(flatten(rejection), 600) + "\n" +
			"That commit is gone and the worktree is back at its start: nothing of the previous attempt is on disk. " +
			"Write the tests again so that this exact rejection cannot repeat, keep every rule above, and commit once.\n"
	}
	return p
}

// testWriterGitRules are the git commands the stage needs: read its own state,
// stage its test files and commit them once.
var testWriterGitRules = []string{
	"Bash(git status*)", "Bash(git diff*)", "Bash(git log*)", "Bash(git show*)",
	"Bash(git add *)", "Bash(git commit *)",
}

// testWriterAllowList is the stage's --allowedTools: the read tools, Write and
// Edit on each suite glob (path rules, relative to the worktree), the git rules,
// and each suite's command up to its first placeholder — from the worktree root
// and from the suite's cwd.
func testWriterAllowList(suites []tddcheck.Suite) []string {
	out := verify.ReadOnlyTools()
	for _, s := range suites {
		for _, g := range s.Globs {
			if g = strings.TrimSpace(g); g != "" {
				out = append(out, "Write("+g+")", "Edit("+g+")")
			}
		}
	}
	out = append(out, testWriterGitRules...)
	for _, s := range suites {
		prefix := commandPrefix(s.Command)
		if prefix == "" {
			continue
		}
		out = append(out, "Bash("+prefix+"*)")
		if cwd := strings.Trim(strings.TrimSpace(s.Cwd), "/"); cwd != "" && cwd != "." {
			out = append(out, "Bash(cd "+cwd+" && "+prefix+"*)")
		}
	}
	return uniquePaths(out)
}

// commandPrefix is cmd up to its first placeholder, trimmed: the part an allow
// rule can name literally.
func commandPrefix(cmd string) string {
	cut := len(cmd)
	for _, ph := range []string{tddcheck.PlaceholderFiles, tddcheck.PlaceholderDirs} {
		if i := strings.Index(cmd, ph); i >= 0 && i < cut {
			cut = i
		}
	}
	return strings.TrimSpace(cmd[:cut])
}

// testWriterDenials keep the stage off what D-5 withholds and off the daemon's
// API: the lent phase doc and its workspace copy (lentDocDenials), every plan doc
// lent into the worktree, the plan directory itself (sibling phase docs carry
// designs too), and the daemon's port.
func (s *Service) testWriterDenials(docPath string) []string {
	out := append([]string{"Read(./.swarmery/plan/**)"}, lentDocDenials(docPath)...)
	if dir := filepath.Dir(docPath); docPath != "" && filepath.IsAbs(dir) && !strings.ContainsAny(dir, ",()") {
		out = append(out, "Read(/"+filepath.ToSlash(filepath.Clean(dir))+"/**)")
	}
	return append(out, verify.DaemonDenyPatterns(s.DaemonPort)...)
}

// testWriterOutcome is what the stage settled on.
type testWriterOutcome struct {
	// Commit is the stage's commit ("" when it made none, or more than one).
	Commit string
	// OK: the commit holds only tests, red at the commit — the executor may start.
	OK bool
	// Reason is why it failed, "" on success.
	Reason string
	// SessionUUID is the stage's claude session ("" when it never spawned).
	SessionUUID string
}

// testWriterStage runs the stage for one run and records it on the phase row:
// parked as running at spawn, then done or failed. A failure is also recorded as
// a `test-writer` handover; the caller stamps the run blocked and never starts
// the executor. Never panics into the caller.
//
// ctx is the run's own: Cancel() during the stage kills its session too.
func (s *Service) testWriterStage(ctx context.Context, phaseID int64, info phaseInfo, acq worktree.Acquired, model, effort string) (out testWriterOutcome) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("error: phaserun: phase=%d test-writer stage panicked: %v", phaseID, r)
			out = testWriterOutcome{Commit: out.Commit, SessionUUID: out.SessionUUID, Reason: fmt.Sprintf("the test-writer stage panicked: %v", r)}
		}
		s.finishTestWriter(phaseID, out)
		if !out.OK {
			s.recordHandover(phaseID, info.WorkspaceTaskID, 0, HandoverTestWriter, out.Reason)
			log.Printf("warning: phaserun: phase=%d test-writer FAILED: %s — handed to the operator, the executor does not start", phaseID, out.Reason)
		} else {
			log.Printf("phaserun: phase=%d test-writer committed %s", phaseID, shortSHA(out.Commit))
		}
		s.notify(info.WorkspaceTaskID)
	}()
	// A commit the daemon rejects is the test-writer's to rewrite, not the
	// operator's to answer: the attempt is discarded and the next session is told
	// why, up to testWriterMaxAttempts. What a rewrite cannot change — a session
	// that never ran or timed out, a check that could not run, a test-writer that
	// says the criteria cannot be tested — goes to the operator at once.
	rejection := info.TestWriterPrior
	for attempt := 1; ; attempt++ {
		out.SessionUUID = s.UUID()
		s.parkTestWriter(phaseID, out.SessionUUID)
		var retry bool
		out, retry = s.runTestWriter(ctx, phaseID, info, acq, model, effort, out.SessionUUID, rejection)
		if out.OK || !retry {
			return out
		}
		if attempt >= testWriterMaxAttempts {
			out.Reason = fmt.Sprintf("%s — still rejected after %d attempts", out.Reason, attempt)
			return out
		}
		if ctx.Err() != nil {
			return out
		}
		if err := s.discardTestWriterAttempt(acq, info.TestWriterSuites); err != nil {
			log.Printf("warning: phaserun: phase=%d the rejected test-writer attempt could not be discarded, so it is not retried: %v", phaseID, err)
			return out
		}
		log.Printf("phaserun: phase=%d test-writer attempt %d of %d rejected: %s — discarded, asking again", phaseID, attempt, testWriterMaxAttempts, out.Reason)
		// The rejected session stays linked to the plan: its transcript is why the
		// next one was told what it was told.
		runcore.LinkSession(s.DB, Engine, info.WorkspaceTaskID, out.SessionUUID)
		rejection = out.Reason
		out = testWriterOutcome{}
	}
}

// discardTestWriterAttempt puts the worktree back at the run's start point after
// a rejected attempt: its commits go, and so do the untracked test files it left.
// Only files the suites' globs match are removed — what the stage may write.
// Anything else still dirty afterwards is an error, and the stage is not retried
// over it.
func (s *Service) discardTestWriterAttempt(acq worktree.Acquired, suites []tddcheck.Suite) error {
	g := s.reviewGit()
	base := strings.TrimSpace(acq.StartPoint)
	if base == "" || acq.Path == "" {
		return fmt.Errorf("the run recorded no start point")
	}
	if _, err := g.Run(acq.Path, "reset", "--hard", base); err != nil {
		return fmt.Errorf("git reset to %s: %w", shortSHA(base), err)
	}
	status, err := g.Run(acq.Path, "-c", "core.quotepath=off", "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return fmt.Errorf("git status: %w", err)
	}
	root, err := filepath.Abs(acq.Path)
	if err != nil {
		return err
	}
	for _, p := range ownPaths(porcelainPaths(withoutPlaced(status, worktree.ManagerPlacedPaths(acq.Path)))) {
		abs := filepath.Join(root, filepath.FromSlash(p))
		if len(outsideSuites(suites, []string{p})) > 0 || !strings.HasPrefix(abs, root+string(filepath.Separator)) {
			return fmt.Errorf("%s is still changed after the reset and is not a test file", p)
		}
		if err := os.Remove(abs); err != nil {
			return fmt.Errorf("remove %s: %w", p, err)
		}
	}
	return nil
}

// testWriterGaveUp reports whether the session's last line is the role's
// `TESTS NOT WRITTEN:` — its own statement that the criteria cannot be tested.
func testWriterGaveUp(output string) bool {
	return strings.HasPrefix(strings.ToUpper(lastLine(output)), "TESTS NOT WRITTEN")
}

// runTestWriter is one attempt of the stage: spawn, audit the worktree, check the
// commit. rejection is why the previous attempt was refused ("" on the first).
// retry reports that the failure is a commit a new session could write better.
func (s *Service) runTestWriter(parent context.Context, phaseID int64, info phaseInfo, acq worktree.Acquired, model, effort, uuid, rejection string) (out testWriterOutcome, retry bool) {
	out = testWriterOutcome{SessionUUID: uuid}
	fail := func(format string, args ...any) (testWriterOutcome, bool) {
		out.OK, out.Reason = false, fmt.Sprintf(format, args...)
		return out, false
	}
	// reject is a failure of what the session committed or left behind.
	reject := func(format string, args ...any) (testWriterOutcome, bool) {
		out.OK, out.Reason = false, fmt.Sprintf(format, args...)
		return out, true
	}
	suites := info.TestWriterSuites
	if s.TestWriter == nil {
		return fail("the test-writer stage is not wired on this daemon")
	}
	doc := info.LentDoc
	if doc == "" {
		b, err := os.ReadFile(info.DocPath)
		if err != nil {
			return fail("the phase doc is unreadable: %v", err)
		}
		doc = string(b)
	}
	var spec []wsingest.SpecCriterion
	// The plan's own dir: an overlay copy (a lend of a merged plan's phase in
	// another repo) has no spec.md beside it.
	if plan := info.planDocPath(); plan != "" {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(plan), "spec.md")); err == nil {
			spec = wsingest.ParseSpecCriteria(string(b))
		}
	}
	timeout := testWriterTimeout()
	prompt := testWriterPrompt(info.Name, buildTestWriterBrief(doc, spec, suites), s.DaemonPort, timeout, rejection)
	resolution := claudeacct.Resolve(info.ProjectPath)
	log.Printf("phaserun: phase=%d test-writer starting session=%s worktree=%q timeout=%s", phaseID, uuid, acq.Path, timeout)
	ctx, cancel := context.WithTimeout(parent, timeout)
	run, err := s.TestWriter.Run(ctx, verify.RunSpec{
		Prompt:      prompt,
		SessionUUID: uuid,
		Cwd:         acq.Path,
		// The executor's resolved model and effort (its keys and ladders).
		Model:  model,
		Effort: effort,
		// Account and estate from the PROJECT path, as the reviewer resolves them.
		Resolution:      resolution,
		SettingsFile:    runsettings.Compose("testwriter", resolution, runsettings.Inputs{}),
		AllowedTools:    testWriterAllowList(suites),
		DisallowedTools: append(s.testWriterDenials(info.DocPath), planDirDenials(info)...),
		PermissionEnv:   testWriterPermKnob(),
		Writable:        true,
		// Inside the phase's own reservation, still held (stageGrant).
		Grant: s.stageGrant(phaseID, uuid),
	})
	cancel()
	// The lent doc is the executor's contract and comes back to the workspace at
	// the run's end: whatever the stage did to it is undone first.
	docTouched := s.restoreLentDoc(info, acq)
	switch {
	case err != nil:
		return fail("the test-writer session did not run: %v", err)
	case run == nil:
		return fail("the test-writer session did not run: the runner returned no run")
	case run.TimedOut:
		return fail("the test-writer session timed out after %s", timeout)
	}

	g := s.reviewGit()
	base := strings.TrimSpace(acq.StartPoint)
	if base == "" {
		return fail("the run recorded no start point, so the test-writer's commit cannot be told apart")
	}
	revs, gerr := g.Run(acq.Path, "rev-list", "--reverse", base+"..HEAD")
	if gerr != nil {
		return fail("the test-writer's commits could not be read: %v", gerr)
	}
	commits := strings.Fields(revs)
	switch {
	case len(commits) == 0:
		why := "the test-writer made no commit"
		if last := lastLine(run.Output); last != "" {
			why += " (it said: " + clipRunes(flatten(last), 200) + ")"
		}
		if testWriterGaveUp(run.Output) {
			return fail("%s", why)
		}
		return reject("%s", why)
	case len(commits) > 1:
		return reject("the test-writer made %d commits; the stage commits exactly once", len(commits))
	}
	out.Commit = commits[0]

	committed, gerr := g.Run(acq.Path, "-c", "core.quotepath=off", "diff", "--name-only", "--no-renames", base, "HEAD")
	if gerr != nil {
		return fail("the test-writer's commit could not be read: %v", gerr)
	}
	status, gerr := g.Run(acq.Path, "-c", "core.quotepath=off", "status", "--porcelain=v1", "--untracked-files=all")
	if gerr != nil {
		return fail("the worktree's state after the test-writer could not be read: %v", gerr)
	}
	files := ownPaths(strings.Split(committed, "\n"))
	dirty := ownPaths(porcelainPaths(withoutPlaced(status, worktree.ManagerPlacedPaths(acq.Path))))
	if outside := outsideSuites(suites, append(append([]string{}, files...), dirty...)); len(outside) > 0 {
		return reject("the test-writer wrote outside the suites' test globs: %s", strings.Join(outside, ", "))
	}
	if docTouched {
		return reject("the test-writer edited the phase document")
	}
	if len(dirty) > 0 {
		return reject("the test-writer left test files uncommitted: %s", strings.Join(dirty, ", "))
	}
	if len(files) == 0 {
		return reject("the test-writer's commit %s holds no test files", shortSHA(out.Commit))
	}

	if v, ok, rewritable := s.testWriterRed(phaseID, info, base, out.Commit, suites); !ok {
		if rewritable {
			return reject("%s", v)
		}
		return fail("%s", v)
	}
	out.OK = true
	return out, false
}

// testWriterRed checks the stage's commit with the deterministic test-first
// runner, alone: base..commit. A healthy commit passes tests-only, red and the
// hollow git half, and then FAILS green — the code is not written yet, so its
// suites are red at the tip, which is the commit. Every other answer is the
// reason the stage failed; rewritable says the commit itself was judged and found
// wanting, as opposed to a check that could not run.
func (s *Service) testWriterRed(phaseID int64, info phaseInfo, base, commit string, suites []tddcheck.Suite) (reason string, ok, rewritable bool) {
	check := s.tddChecker()
	if check == nil {
		return "this daemon has no git boundary wired, so the test-writer's commit could not be checked", false, false
	}
	select {
	case tddGate <- struct{}{}:
	default:
		log.Printf("phaserun: phase=%d waiting for a test slot before checking the test-writer's commit", phaseID)
		tddGate <- struct{}{}
	}
	defer func() { <-tddGate }()
	grant, untrack := s.trackTDD(phaseID)
	defer untrack()
	v := check.Check(context.Background(), tddcheck.Request{
		RepoRoot: info.RepoRoot,
		Base:     base,
		Head:     commit,
		Suites:   suites,
		Env:      tddSuiteEnv(grant),
		Quality:  string(info.QualityLevel),
	})
	log.Printf("phaserun: phase=%d test-writer commit %s checked: %s %s/%s", phaseID, shortSHA(commit), v.Verdict, v.Class, v.Check)
	switch {
	case v.Verdict == tddcheck.VerdictFail && v.Check == tddcheck.CheckGreen:
		return "", true, false
	case v.Verdict == tddcheck.VerdictFail && v.Check == tddcheck.CheckRed:
		return "the suites pass at the test-writer's commit " + shortSHA(commit) + suiteSuffix(v.Suite) + ": its tests prove nothing", false, true
	case v.Pass:
		return "the suites pass at the test-writer's commit " + shortSHA(commit) + ": its tests prove nothing", false, true
	case v.Verdict == tddcheck.VerdictError:
		return "the red check of the test-writer's commit could not run: " + strings.TrimSpace(v.Reason), false, false
	}
	why := fmt.Sprintf("the test-writer's commit %s failed the %s check", shortSHA(commit), v.Check)
	if r := strings.TrimSpace(v.Reason); r != "" {
		why += ": " + r
	}
	if len(v.Files) > 0 {
		why += " (" + strings.Join(v.Files, ", ") + ")"
	}
	return why, false, true
}

func suiteSuffix(suite string) string {
	if suite == "" {
		return ""
	}
	return " (suite " + suite + ")"
}

// restoreLentDoc puts the lent phase doc back to what Start lent when the stage
// changed it, and reports whether it had.
func (s *Service) restoreLentDoc(info phaseInfo, acq worktree.Acquired) bool {
	if info.LentDoc == "" || acq.Path == "" || info.DocPath == "" {
		return false
	}
	p := filepath.Join(acq.Path, filepath.FromSlash(worktree.LentPlanDocRel(info.DocPath)))
	b, err := os.ReadFile(p)
	if err == nil && string(b) == info.LentDoc {
		return false
	}
	if werr := os.WriteFile(p, []byte(info.LentDoc), 0o644); werr != nil {
		log.Printf("error: phaserun: the lent doc %s could not be restored after the test-writer: %v", p, werr)
	}
	return true
}

// ownPaths drops blanks and the daemon's own .swarmery/ paths (the lent doc, the
// guard log), keeping first-seen order.
func ownPaths(paths []string) []string {
	var out []string
	for _, p := range uniquePaths(paths) {
		if !isDaemonOwnPath(p) {
			out = append(out, p)
		}
	}
	return out
}

// porcelainPaths are the paths of `git status --porcelain=v1` lines — the
// destination of a rename.
func porcelainPaths(status string) []string {
	var out []string
	for _, l := range strings.Split(status, "\n") {
		if len(l) < 4 {
			continue
		}
		p := l[3:]
		if i := strings.Index(p, " -> "); i >= 0 {
			p = p[i+4:]
		}
		out = append(out, strings.Trim(p, `"`))
	}
	return out
}

// withoutPlaced drops from `git status --porcelain=v1` output the untracked
// entries the worktree manager placed itself (a lent dependency symlink such as
// `node_modules`, a synced config file): git lists them in every worktree, and
// none of them is something the test-writer wrote. A tracked change on such a
// path, and every other untracked path, stays.
func withoutPlaced(status string, placed []string) string {
	var keep []string
	for _, line := range strings.Split(status, "\n") {
		if rest, untracked := strings.CutPrefix(strings.TrimRight(line, "\r"), "?? "); untracked && isPlacedPath(rest, placed) {
			continue
		}
		keep = append(keep, line)
	}
	return strings.Join(keep, "\n")
}

// outsideSuites are the paths no suite's globs match.
func outsideSuites(suites []tddcheck.Suite, paths []string) []string {
	var out []string
	for _, p := range uniquePaths(paths) {
		matched := false
		for _, s := range suites {
			if s.Matches(p) {
				matched = true
				break
			}
		}
		if !matched {
			out = append(out, p)
		}
	}
	return out
}

// lastLine is the last non-blank line of s.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// parkTestWriter records the stage at spawn: running, its session and start —
// the way parkReviewSession records the reviewer — and clears the previous
// stage's commit, reason and end.
func (s *Service) parkTestWriter(phaseID int64, uuid string) {
	if _, err := s.DB.Exec(`UPDATE epic_phases
		   SET testwriter_state = ?, testwriter_session_uuid = ?, testwriter_started_at = ?,
		       testwriter_commit = '', testwriter_reason = '', testwriter_finished_at = ''
		 WHERE id = ?`, TestWriterRunning, uuid, s.ts(), phaseID); err != nil {
		log.Printf("warning: phaserun: phase=%d park test-writer session: %v", phaseID, err)
	}
}

// finishTestWriter stamps how the stage ended.
func (s *Service) finishTestWriter(phaseID int64, out testWriterOutcome) {
	state := TestWriterFailed
	if out.OK {
		state = TestWriterDone
	}
	if _, err := s.DB.Exec(`UPDATE epic_phases
		   SET testwriter_state = ?, testwriter_commit = ?, testwriter_reason = ?, testwriter_finished_at = ?
		 WHERE id = ?`, state, out.Commit, out.Reason, s.ts(), phaseID); err != nil {
		log.Printf("error: phaserun: phase=%d could not stamp the test-writer stage: %v", phaseID, err)
	}
}

// failedTestWriterReason is the reason the phase's last stage failed, "" when it
// did not fail or never ran.
func (s *Service) failedTestWriterReason(phaseID int64) string {
	var reason string
	if err := s.DB.QueryRow(`SELECT testwriter_reason FROM epic_phases WHERE id = ? AND testwriter_state = ?`,
		phaseID, TestWriterFailed).Scan(&reason); err != nil {
		return ""
	}
	return reason
}

// clearTestWriter forgets the previous run's stage when a run starts a fresh
// branch: its commit is not on this run's branch, and a stale `failed` would be
// read as this run's.
func (s *Service) clearTestWriter(phaseID int64) {
	if _, err := s.DB.Exec(`UPDATE epic_phases
		   SET testwriter_state = '', testwriter_commit = '', testwriter_reason = '',
		       testwriter_session_uuid = '', testwriter_started_at = '', testwriter_finished_at = ''
		 WHERE id = ?`, phaseID); err != nil {
		log.Printf("warning: phaserun: phase=%d clear the test-writer record: %v", phaseID, err)
	}
}
