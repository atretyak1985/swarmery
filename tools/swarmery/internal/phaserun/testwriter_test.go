package phaserun

// The strict test-writer stage (proportional quality gates, phase 8; SC-8, D-5):
// at an effective quality of strict with `**TDD:** on`, an independent session
// writes the phase's failing tests and commits them BEFORE the executor starts.
// These tests drive the stage end to end through Start, with a fake launcher that
// writes and commits into a real git repository standing in for the worktree.

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Markers the brief must leave out (D-5): the plan of the implementation and the
// executor's prompt are what would make the tests mirror the code to come.
const (
	twImplMarker   = "IMPL-DETAILS-MARKER-7f3a"
	twPromptMarker = "AGENT-PROMPT-MARKER-91bc"
)

// twDoc is a phase doc with every section the brief takes and the two it must not.
const twDoc = `# Phase 1 — Schema
Status: Pending
**Covers:** SC-1

## In plain words

PLAIN-WORDS-BODY: the widget remembers its colour.

## Goal

GOAL-BODY: persist the widget colour across restarts.

## Files to Create / Files to Modify

- FILES-BODY pkg/widget.go

## Implementation Details

` + twImplMarker + ` use a map keyed by id.

## Copy-paste Agent Prompt

` + "```" + `
` + twPromptMarker + ` implement it.
` + "```" + `

## Acceptance Criteria

- [ ] CRITERION-A the colour survives a restart
- [ ] CRITERION-B an unknown id reads as the default

## Out of scope

- OUT-OF-SCOPE-BODY no UI work.

## Completion Report
`

const twSpec = `# Spec

- [ ] **SC-1** — SPEC-SC1-BODY the colour is persisted
- [ ] **SC-2** — SPEC-SC2-BODY unrelated criterion
`

// seqTDD answers verdicts[i] on the i-th check (the last one repeats).
type seqTDD struct {
	mu       sync.Mutex
	verdicts []tddcheck.Verdict
	reqs     []tddcheck.Request
}

func (q *seqTDD) Check(_ context.Context, req tddcheck.Request) tddcheck.Verdict {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.reqs = append(q.reqs, req)
	i := len(q.reqs) - 1
	if i >= len(q.verdicts) {
		i = len(q.verdicts) - 1
	}
	return q.verdicts[i]
}

// redAtCommit is the check's answer for a healthy test-writer commit checked
// alone: tests-only and red passed, and green fails because the code is not
// written yet.
func redAtCommit() tddcheck.Verdict {
	return tddcheck.Fail(tddcheck.ClassFixable, tddcheck.CheckGreen, "suite go still fails at the run's last commit")
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false",
		"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// twRepo is a real git repository with one commit — the run's worktree.
func twRepo(t *testing.T) (dir, base string) {
	t.Helper()
	dir = t.TempDir()
	runGit(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("repo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "README.md")
	runGit(t, dir, "commit", "-q", "-m", "init")
	return dir, runGit(t, dir, "rev-parse", "HEAD")
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// twHarness is one strict, test-first phase ready to Start.
type twHarness struct {
	db       *sql.DB
	phase    int64
	s        *Service
	exec     *stubRunner
	writer   *fakeReviewer
	tdd      *seqTDD
	worktree string
	base     string
	mu       sync.Mutex
	order    []string
}

func (h *twHarness) record(step string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.order = append(h.order, step)
}

func (h *twHarness) steps() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.order...)
}

// newTWHarness builds the phase: the doc and its spec in the plan dir, a project
// declaring a go suite at level, `**TDD:**` tddMode, a real repo as the
// worktree, an executor that ticks every criterion, and a test-writer that runs
// write in the worktree and commits.
func newTWHarness(t *testing.T, level, tddMode string, write func(t *testing.T, wt string)) *twHarness {
	t.Helper()
	db, _, p1, _ := fixture(t)
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte(twDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(docPath), "spec.md"), []byte(twSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	writeFile(t, project, ".claude/project.json",
		`{"quality":{"level":"`+level+`"},"tdd":{"suites":[{"name":"go","globs":["**/*_test.go"],"command":"go test {dirs}"}]}}`)
	mustExec(t, db, `UPDATE projects SET path = ? WHERE id = 1`, project)
	mustExec(t, db, `UPDATE epic_phases SET checkboxes_total = 2 WHERE id = ?`, p1)
	setTDDMode(t, db, p1, tddMode)

	dir, base := twRepo(t)
	h := &twHarness{db: db, phase: p1, worktree: dir, base: base,
		tdd: &seqTDD{verdicts: []tddcheck.Verdict{redAtCommit(), tddcheck.Passed()}}}
	h.exec = &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		h.record("executor")
		tickEveryPhaseDoc(db)
		lent := filepath.Join(spec.Cwd, filepath.FromSlash(worktree.LentPlanDocRel(docPath)))
		if b, err := os.ReadFile(lent); err == nil {
			_ = os.WriteFile(lent, []byte(strings.ReplaceAll(string(b), "- [ ] ", "- [x] ")), 0o644)
		}
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	h.writer = &fakeReviewer{
		outputs: []string{"wrote the failing tests"},
		onRun: func(spec verify.RunSpec) {
			h.record("test-writer")
			if write != nil {
				write(t, spec.Cwd)
			}
		},
	}
	h.s = newTestService(db, h.exec, &stubWt{pathOverride: dir, startPoint: base})
	h.s.TDD = h.tdd
	h.s.TestWriter = h.writer
	return h
}

// commitTests is a well-behaved test-writer: one test file, one commit.
func commitTests(t *testing.T, wt string) {
	writeFile(t, wt, "pkg/widget_test.go", "package pkg\n\n// SC-1\nfunc TestWidgetColour(t *testing.T) { t.Fatal(\"red\") }\n")
	runGit(t, wt, "add", "pkg/widget_test.go")
	runGit(t, wt, "commit", "-q", "-m", "test: failing tests for Phase 1 — Schema")
}

func (h *twHarness) start(t *testing.T) {
	t.Helper()
	if _, err := h.s.Start(h.phase, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
}

func (h *twHarness) testWriterRow(t *testing.T) (state, commit, reason string) {
	t.Helper()
	if err := h.db.QueryRow(`SELECT testwriter_state, testwriter_commit, testwriter_reason FROM epic_phases WHERE id = ?`,
		h.phase).Scan(&state, &commit, &reason); err != nil {
		t.Fatalf("test-writer columns: %v", err)
	}
	return state, commit, reason
}

func (h *twHarness) handoverCauses(t *testing.T) []string {
	t.Helper()
	rows, err := h.db.Query(`SELECT cause FROM review_handovers WHERE phase_id = ? ORDER BY id`, h.phase)
	if err != nil {
		t.Fatalf("review_handovers: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

// (a) strict + TDD on: the stage runs BEFORE the executor, and its brief carries
// the plain words, the goal, the criteria, the out-of-scope list and the covered
// spec criteria — and nothing of the implementation plan or the agent prompt.
func TestTestWriter_StrictTDDOn_RunsBeforeExecutorWithBrief(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, commitTests)
	h.start(t)

	if got := strings.Join(h.steps(), ","); !strings.HasPrefix(got, "test-writer,executor") {
		t.Fatalf("order = %q, want the test-writer before the executor", got)
	}
	calls := h.writer.calls()
	if len(calls) != 1 {
		t.Fatalf("test-writer launched %d times, want once", len(calls))
	}
	prompt := calls[0].Prompt
	for _, want := range []string{"PLAIN-WORDS-BODY", "GOAL-BODY", "CRITERION-A", "CRITERION-B",
		"OUT-OF-SCOPE-BODY", "SPEC-SC1-BODY", "SC-1", "**/*_test.go", "go test {dirs}"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	for _, banned := range []string{twImplMarker, twPromptMarker, "## Implementation Details",
		"## Copy-paste Agent Prompt", "FILES-BODY", "SPEC-SC2-BODY"} {
		if strings.Contains(prompt, banned) {
			t.Errorf("brief carries %q, which D-5 excludes", banned)
		}
	}
	if calls[0].Cwd != h.worktree {
		t.Errorf("test-writer cwd = %q, want the run's worktree %q", calls[0].Cwd, h.worktree)
	}
	if !calls[0].Writable {
		t.Error("the test-writer must be able to write test files (Writable)")
	}
	if len(calls[0].AllowedTools) == 0 {
		t.Error("the test-writer must run on an explicit allow-list, not the open fallback")
	}
	for _, want := range []string{"Write(**/*_test.go)", "Edit(**/*_test.go)", "Read", "Grep", "Glob"} {
		if !containsString(calls[0].AllowedTools, want) {
			t.Errorf("allow-list %v lacks %q", calls[0].AllowedTools, want)
		}
	}
	if state, commit, _ := h.testWriterRow(t); state != TestWriterDone || commit == "" {
		t.Errorf("test-writer row = (%q, %q), want done with its commit", state, commit)
	}
}

// (b) standard: no stage, the executor runs as it always did.
func TestTestWriter_StandardLevel_NoStage(t *testing.T) {
	h := newTWHarness(t, "standard", TDDOn, commitTests)
	h.start(t)
	if n := len(h.writer.calls()); n != 0 {
		t.Fatalf("test-writer launched %d times at standard, want never", n)
	}
	if h.exec.specCount() == 0 {
		t.Fatal("the executor did not run")
	}
	if state, _, _ := h.testWriterRow(t); state != "" {
		t.Errorf("testwriter_state = %q, want empty for a phase that never ran the stage", state)
	}
}

// (c) strict but `**TDD:** off`: no stage (out of scope: no test-writer without
// the test-first check that freezes its tests).
func TestTestWriter_TDDOff_NoStage(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOff, commitTests)
	h.start(t)
	if n := len(h.writer.calls()); n != 0 {
		t.Fatalf("test-writer launched %d times with TDD off, want never", n)
	}
	if h.exec.specCount() == 0 {
		t.Fatal("the executor did not run")
	}
}

// (d) a write outside the suites' test globs fails the stage: the phase goes to
// the operator with cause test-writer, and the executor never starts.
func TestTestWriter_WriteOutsideGlobs_HandsOver(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, func(t *testing.T, wt string) {
		writeFile(t, wt, "pkg/widget_test.go", "package pkg\n")
		writeFile(t, wt, "pkg/widget.go", "package pkg\n\nvar colour = map[string]string{}\n")
		runGit(t, wt, "add", "pkg")
		runGit(t, wt, "commit", "-q", "-m", "test: failing tests for Phase 1 — Schema")
	})
	h.start(t)

	if n := h.exec.specCount(); n != 0 {
		t.Fatalf("the executor ran %d times after a failed test-writer, want never", n)
	}
	state, _, reason := h.testWriterRow(t)
	if state != TestWriterFailed {
		t.Fatalf("testwriter_state = %q, want %q", state, TestWriterFailed)
	}
	if !strings.Contains(reason, "pkg/widget.go") {
		t.Errorf("reason = %q, want it to name the file written outside the test globs", reason)
	}
	if got := h.handoverCauses(t); len(got) != 1 || got[0] != HandoverTestWriter {
		t.Errorf("handover causes = %v, want [%s]", got, HandoverTestWriter)
	}
	runState, _, _, runErr := phaseRow(t, h.db, h.phase)
	if runState != "blocked" || !strings.Contains(runErr.String, HandoverTestWriter) {
		t.Errorf("run = (%q, %q), want blocked with cause %s", runState, runErr.String, HandoverTestWriter)
	}
}

// A dependency symlink the worktree manager lends (`node_modules` is not matched
// by a dir-only `node_modules/` ignore, so git reports it untracked) is not a
// write of the test-writer: the stage passes and the executor runs.
func TestTestWriter_LentDependencySymlinks_NotCountedAsWrites(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, func(t *testing.T, wt string) {
		for _, rel := range []string{"node_modules", ".venv"} {
			if err := os.Symlink(t.TempDir(), filepath.Join(wt, rel)); err != nil {
				t.Fatalf("symlink %s: %v", rel, err)
			}
		}
		commitTests(t, wt)
	})
	h.start(t)

	if state, _, reason := h.testWriterRow(t); state == TestWriterFailed {
		t.Fatalf("test-writer failed over lent symlinks: %q", reason)
	}
	if h.exec.specCount() == 0 {
		t.Fatal("the executor did not run after a clean test-writer stage")
	}
}

// An untracked file the manager did NOT place is still a write outside the globs.
func TestWithoutPlaced_KeepsEverythingElse(t *testing.T) {
	status := "?? node_modules\n?? evals/node_modules\n?? notes.txt\n M node_modules\n"
	got := porcelainPaths(withoutPlaced(status, []string{"node_modules", "evals/node_modules"}))
	want := []string{"notes.txt", "node_modules"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

// (e) the suites PASS at the stage's commit: the tests prove nothing, so the
// phase goes to the operator and the executor never starts.
func TestTestWriter_SuitesPassAtCommit_HandsOver(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, commitTests)
	red := tddcheck.Fail(tddcheck.ClassHistory, tddcheck.CheckRed, "suite go passed at the run's first commit")
	red.Suite = "go"
	h.tdd.verdicts = []tddcheck.Verdict{red}
	h.start(t)

	if n := h.exec.specCount(); n != 0 {
		t.Fatalf("the executor ran %d times after a green test-writer commit, want never", n)
	}
	state, commit, reason := h.testWriterRow(t)
	if state != TestWriterFailed || commit == "" {
		t.Fatalf("test-writer row = (%q, %q), want failed with the commit it judged", state, commit)
	}
	if !strings.Contains(reason, "pass") {
		t.Errorf("reason = %q, want it to say the suites passed", reason)
	}
	if got := h.handoverCauses(t); len(got) != 1 || got[0] != HandoverTestWriter {
		t.Errorf("handover causes = %v, want [%s]", got, HandoverTestWriter)
	}
	if len(h.tdd.reqs) == 0 || h.tdd.reqs[0].Base != h.base {
		t.Fatalf("the red check ran on %+v, want base %s", h.tdd.reqs, h.base)
	}
}

// No commit at all is a failed stage too.
func TestTestWriter_NoCommit_HandsOver(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, func(t *testing.T, wt string) {
		writeFile(t, wt, "pkg/widget_test.go", "package pkg\n")
	})
	h.start(t)
	if n := h.exec.specCount(); n != 0 {
		t.Fatalf("the executor ran %d times without a test-writer commit, want never", n)
	}
	if state, _, reason := h.testWriterRow(t); state != TestWriterFailed || !strings.Contains(reason, "commit") {
		t.Fatalf("test-writer row = (%q, reason %q), want failed for the missing commit", state, reason)
	}
}

// (f) success: the executor's prompt says the failing tests are already
// committed, names the commit, and freezes them.
func TestTestWriter_Success_ExecutorPromptCarriesFrozenNote(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, commitTests)
	h.start(t)

	if h.exec.specCount() == 0 {
		t.Fatal("the executor did not run after a successful test-writer")
	}
	_, commit, _ := h.testWriterRow(t)
	prompt := h.exec.firstSpec().Prompt
	if !strings.Contains(prompt, TestWriterNoteLead) {
		t.Fatalf("executor prompt lacks the frozen-tests note %q", TestWriterNoteLead)
	}
	if commit == "" || !strings.Contains(prompt, commit) {
		t.Errorf("executor prompt does not name the test-writer commit %q", commit)
	}
	if strings.Contains(prompt, "Your FIRST commit must contain test files only") {
		t.Error("the executor is still told to make the first commit, which the test-writer already made")
	}
	// The TDD check at the run's end judges the branch from the run's base, so the
	// test-writer commit is its red commit.
	if n := len(h.tdd.reqs); n < 2 || h.tdd.reqs[n-1].Base == "" {
		t.Errorf("the run-end test-first check did not run after the executor: %+v", h.tdd.reqs)
	}
}

// buildTestWriterBrief takes only the sections D-5 names, and only the spec
// criteria the doc covers.
func TestTestWriterBrief_SectionsOnly(t *testing.T) {
	suites := []tddcheck.Suite{{Name: "go", Globs: []string{"**/*_test.go"}, Command: "go test {dirs}"}}
	brief := buildTestWriterBrief(twDoc, wsingest.ParseSpecCriteria(twSpec), suites)
	for _, want := range []string{"## In plain words", "## Goal", "## Acceptance Criteria", "## Out of scope",
		"SPEC-SC1-BODY", "**/*_test.go", "go test {dirs}"} {
		if !strings.Contains(brief, want) {
			t.Errorf("brief lacks %q:\n%s", want, brief)
		}
	}
	for _, banned := range []string{twImplMarker, twPromptMarker, "FILES-BODY", "SPEC-SC2-BODY", "Completion Report"} {
		if strings.Contains(brief, banned) {
			t.Errorf("brief carries %q", banned)
		}
	}
}

// hollowSkip is the check's answer for a commit whose tests carry a skip marker.
func hollowSkip() tddcheck.Verdict {
	return tddcheck.Fail(tddcheck.ClassHistory, tddcheck.CheckHollow,
		"hollow/skip: pkg/widget_test.go:4 skips or focuses a test in the run's first commit, so that test never failed for the right reason")
}

func (h *twHarness) commitsAboveBase(t *testing.T) int {
	t.Helper()
	return len(strings.Fields(runGit(t, h.worktree, "rev-list", h.base+"..HEAD")))
}

// A commit the check rejects is not the operator's question yet: the daemon
// discards it, tells the test-writer why, and the second attempt's commit is the
// run's first — the executor starts and nothing is handed over.
func TestTestWriter_RejectedCommit_RetriesWithTheReason(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, commitTests)
	h.tdd.verdicts = []tddcheck.Verdict{hollowSkip(), redAtCommit(), tddcheck.Passed()}
	h.start(t)

	calls := h.writer.calls()
	if len(calls) != 2 {
		t.Fatalf("the test-writer ran %d times, want 2 (one rejected, one accepted)", len(calls))
	}
	if strings.Contains(calls[0].Prompt, testWriterRetryLead) {
		t.Errorf("the first attempt's prompt already carries a rejection:\n%s", calls[0].Prompt)
	}
	if !strings.Contains(calls[1].Prompt, testWriterRetryLead) || !strings.Contains(calls[1].Prompt, "hollow/skip: pkg/widget_test.go:4") {
		t.Errorf("the second attempt's prompt does not say why the first was rejected:\n%s", calls[1].Prompt)
	}
	if n := h.commitsAboveBase(t); n != 1 {
		t.Errorf("the branch holds %d commits above its base, want 1: the rejected commit must be gone", n)
	}
	state, commit, reason := h.testWriterRow(t)
	if state != TestWriterDone || commit == "" || reason != "" {
		t.Errorf("test-writer row = (%q, %q, %q), want done with a commit and no reason", state, commit, reason)
	}
	if h.exec.specCount() == 0 {
		t.Error("the executor did not run after the accepted attempt")
	}
	if got := h.handoverCauses(t); len(got) != 0 {
		t.Errorf("handover causes = %v, want none", got)
	}
}

// Attempts are bounded: a commit rejected every time goes to the operator once,
// with the last reason and the number of attempts.
func TestTestWriter_RejectedEveryTime_HandsOverAfterTheLastAttempt(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, commitTests)
	h.tdd.verdicts = []tddcheck.Verdict{hollowSkip()}
	h.start(t)

	if n := len(h.writer.calls()); n != testWriterMaxAttempts {
		t.Fatalf("the test-writer ran %d times, want %d", n, testWriterMaxAttempts)
	}
	if n := h.exec.specCount(); n != 0 {
		t.Fatalf("the executor ran %d times, want never", n)
	}
	state, _, reason := h.testWriterRow(t)
	if state != TestWriterFailed || !strings.Contains(reason, "hollow/skip") || !strings.Contains(reason, "3 attempts") {
		t.Errorf("test-writer row = (%q, %q), want failed with the reason and the attempt count", state, reason)
	}
	if got := h.handoverCauses(t); len(got) != 1 || got[0] != HandoverTestWriter {
		t.Errorf("handover causes = %v, want [%s]", got, HandoverTestWriter)
	}
}

// A test-writer that says it could not write meaningful tests is not asked again:
// that is a statement about the criteria, which only the operator can change.
func TestTestWriter_TestsNotWritten_IsNotRetried(t *testing.T) {
	h := newTWHarness(t, "strict", TDDOn, nil)
	h.writer.outputs = []string{"I looked.\nTESTS NOT WRITTEN: the criteria name no observable behaviour"}
	h.start(t)

	if n := len(h.writer.calls()); n != 1 {
		t.Fatalf("the test-writer ran %d times, want 1", n)
	}
	if state, _, reason := h.testWriterRow(t); state != TestWriterFailed || !strings.Contains(reason, "TESTS NOT WRITTEN") {
		t.Errorf("test-writer row = (%q, %q), want failed quoting what it said", state, reason)
	}
}

// Files a rejected attempt left behind do not reach the next one: its untracked
// test files go with its commit.
func TestTestWriter_Retry_StartsFromACleanWorktree(t *testing.T) {
	attempt := 0
	h := newTWHarness(t, "strict", TDDOn, func(t *testing.T, wt string) {
		attempt++
		if attempt == 1 {
			writeFile(t, wt, "pkg/stray_test.go", "package pkg\n")
			return
		}
		if _, err := os.Stat(filepath.Join(wt, "pkg/stray_test.go")); err == nil {
			t.Errorf("the second attempt still sees the first attempt's uncommitted pkg/stray_test.go")
		}
		commitTests(t, wt)
	})
	h.start(t)
	if state, _, reason := h.testWriterRow(t); state != TestWriterDone {
		t.Fatalf("test-writer row = (%q, %q), want done on the second attempt", state, reason)
	}
}

// The prompt of a later attempt, and of a relaunched run's first one, names the
// rejection; a first attempt with nothing before it carries none.
func TestTestWriterPrompt_Rejection(t *testing.T) {
	if p := testWriterPrompt("Phase 1", "BRIEF", 7777, 0, ""); strings.Contains(p, testWriterRetryLead) {
		t.Errorf("a prompt with no rejection carries the lead:\n%s", p)
	}
	p := testWriterPrompt("Phase 1", "BRIEF", 7777, 0, "the suites pass at the commit")
	if !strings.Contains(p, testWriterRetryLead) || !strings.Contains(p, "the suites pass at the commit") {
		t.Errorf("the prompt does not carry the rejection:\n%s", p)
	}
}
