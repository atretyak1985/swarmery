package phaserun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// raiseDocBody is a phase doc with the header rows a real one carries and, in
// its embedded agent prompt, a `**Quality:**` line that describes the phase and
// must never be rewritten.
const raiseDocBody = "## Copy-paste Agent Prompt\n\n```\n**Quality:** off\n```\n\n## Acceptance Criteria\n\n- [ ] a\n"

// The header row becomes `strict — operator, D-n` — the prose form, the table
// form, or a new row when the doc had none — and nothing below the first `## `
// moves.
func TestRaiseQualityRewritesHeaderOnly(t *testing.T) {
	cases := []struct {
		name, header, wantHeader string
	}{
		{"prose row",
			"# Phase 2 — API\nStatus: Pending\n**Quality:** standard — D-2 (no signal)\n**TDD:** on\n",
			"# Phase 2 — API\nStatus: Pending\n**Quality:** strict — operator, D-7\n**TDD:** on\n"},
		{"table row",
			"# Phase 2 — API\n| **Quality** | standard |\n| **TDD** | on |\n",
			"# Phase 2 — API\n| **Quality** | strict — operator, D-7 |\n| **TDD** | on |\n"},
		{"no row",
			"# Phase 2 — API\nStatus: Pending\n**TDD:** on\n",
			"# Phase 2 — API\nStatus: Pending\n**TDD:** on\n**Quality:** strict — operator, D-7\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := c.header + "\n" + raiseDocBody
			got, err := rewriteQualityRow(body, "D-7")
			if err != nil {
				t.Fatalf("rewriteQualityRow: %v", err)
			}
			want := c.wantHeader + "\n" + raiseDocBody
			if got != want {
				t.Fatalf("rewritten doc:\n%s\nwant:\n%s", got, want)
			}
			if h := wsingest.ParseQuality(got); h != "strict — operator, D-7" {
				t.Errorf("ParseQuality = %q, want the rewritten row", h)
			}
			if l, _, ok := quality.HeaderValue(wsingest.ParseQuality(got)); !ok || l != quality.Strict {
				t.Errorf("the rewritten row does not read as strict: %v %v", l, ok)
			}
		})
	}
	if _, err := rewriteQualityRow("# Phase\n**TDD:** on\n", ""); err == nil {
		t.Error("an empty decision id was accepted — the row must cite the D-n")
	}
	if _, err := rewriteQualityRow("", "D-7"); err == nil {
		t.Error("an empty doc was accepted")
	}
}

// raise-quality is offered while the level the run ran at is off or standard,
// never at strict, and never when off was somebody's explicit choice: the
// project's `quality.level: off`, a header `off — operator`, the kill switch.
func TestRaiseQualityOfferedByLevel(t *testing.T) {
	cases := []struct {
		level  quality.Level
		source string
		want   bool
	}{
		{quality.Off, quality.SourceDefault, true}, // no quality block
		{"", "", true},                             // a run stamped before the levels existed
		{quality.Standard, quality.SourceProject, true},
		{quality.Standard, quality.SourceAuto, true},
		{quality.Standard, quality.SourceHeader, true},
		{quality.Strict, quality.SourceProject, false},
		{quality.Strict, quality.SourceHeader, false},
		{quality.Strict, quality.SourceAuto, false},
		{quality.Off, quality.SourceProject, false},  // the project said off
		{quality.Off, quality.SourceHeader, false},   // `off — operator`
		{quality.Off, quality.SourceDisabled, false}, // the kill switch
	}
	for _, c := range cases {
		if got := raiseQualityOffered(c.level, c.source); got != c.want {
			t.Errorf("raiseQualityOffered(%q, %q) = %v, want %v", c.level, c.source, got, c.want)
		}
	}
}

// writeTDDQualityProject gives the TDD fixture's project a project.json that
// declares the suite AND, when level is not "", a `quality` block.
func writeTDDQualityProject(t *testing.T, s *Service, level string) {
	t.Helper()
	body := `{"tdd":{"suites":[{"name":"go","globs":["**/*_test.go"],"command":"go test ./..."}]}`
	if level != "" {
		body += `,"quality":{"level":"` + level + `"}`
	}
	body += "}"
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "project.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s.DB, `UPDATE projects SET path = ? WHERE id = 1`, dir)
}

// A history-class test-first failure offers raise-quality below strict, and
// not at strict or at an explicit off. A fixable failure that spent its rounds
// does not offer it (TestTDDFixableStartsBoundedFixRounds pins its three).
func TestRaiseQualityOfferedOnTDDHistory(t *testing.T) {
	for _, c := range []struct {
		level string
		want  bool
	}{{"", true}, {"standard", true}, {"auto", true}, {"strict", false}, {"off", false}} {
		t.Run("level="+c.level, func(t *testing.T) {
			s, db, taskID, p1, _, _, _ := tddFixture(t, historyTestsOnly())
			writeTDDQualityProject(t, s, c.level)
			if _, err := s.Start(p1, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
			ds := tddDecisions(t, db, taskID)
			if len(ds) != 1 {
				t.Fatalf("decisions = %+v, want one", ds)
			}
			want := TDDOptionRelaunch + "," + TDDOptionAccept + "," + TDDOptionOff
			if c.want {
				want += "," + QualityOptionRaise
			}
			if got := strings.Join(ds[0].OptionIDs, ","); got != want {
				t.Errorf("options = %s, want %s", got, want)
			}
		})
	}
}

// A review FAIL handed over after the automatic fix round (cause executor)
// offers raise-quality below strict; an all-spec FAIL (cause spec) never does —
// a stricter run cannot repair a doc.
func TestRaiseQualityOfferedOnReviewExecutorHandover(t *testing.T) {
	const finding = "[{id: R1-1, type: correctness, file: a.go, line: 3, evidence: broken}]"
	for _, c := range []struct {
		level string
		want  bool
	}{{"", true}, {"standard", true}, {"strict", false}, {"off", false}} {
		t.Run("level="+c.level, func(t *testing.T) {
			_, _, _, _, dec := startReviewedAtQuality(t, c.level, reviewerOutput("FAIL", finding), reviewerOutput("FAIL", finding))
			got := dec.all()
			if len(got) != 1 || got[0].Cause != HandoverExecutor {
				t.Fatalf("decisions = %+v, want one executor hand-over", got)
			}
			if has := containsString(got[0].Options, QualityOptionRaise); has != c.want {
				t.Errorf("options = %v, raise-quality offered = %v, want %v", got[0].Options, has, c.want)
			}
		})
	}
	t.Run("spec", func(t *testing.T) {
		_, _, _, _, dec := startReviewedAtQuality(t, "standard", reviewerOutput("FAIL", specFindings))
		got := dec.all()
		if len(got) != 1 || got[0].Cause != HandoverSpec {
			t.Fatalf("decisions = %+v, want one spec hand-over", got)
		}
		if containsString(got[0].Options, QualityOptionRaise) {
			t.Errorf("a spec hand-over offers raise-quality: %v", got[0].Options)
		}
	})
}

// Choosing raise-quality on a test-first decision rewrites the header row,
// records the D-n, and relaunches through the TDD relaunch's path: the run
// branch discarded once, a fresh (not Returned) run started, and that run
// resolves strict from the header. Without the answer — or once carried out —
// the relaunch refuses and touches nothing.
func TestRaiseQualityRelaunchesTDDPhase(t *testing.T) {
	s, db, taskID, p1, runner, wt, stub := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	d := tddDecisions(t, db, taskID)[0]

	if _, err := s.RelaunchRaised(p1); !errors.Is(err, ErrRaiseNotAnswered) {
		t.Fatalf("relaunch before the answer: %v, want ErrRaiseNotAnswered", err)
	}
	if len(wt.deleted) != 0 {
		t.Fatalf("the branch was deleted without an answer: %v", wt.deleted)
	}

	got, err := AnswerRaiseQuality(db, taskID, p1, d.DecisionID, GuardAnswer{Option: QualityOptionRaise}, time.Now())
	if err != nil || got.Status != store.DecisionDecided || !strings.HasPrefix(got.Answer, QualityAnswerRaise) {
		t.Fatalf("raise-quality = %+v, %v", got, err)
	}
	doc, _, _, _ := phaseDocAndState(t, db, p1)
	if !strings.Contains(doc, "**Quality:** strict — operator, "+d.DecisionID+"\n") {
		t.Errorf("the header row was not written:\n%s", doc)
	}
	if !strings.Contains(doc, "- **"+d.DecisionID+"** (stop: test-first) — ") || !strings.Contains(doc, "→ "+QualityAnswerRaise) {
		t.Errorf("the D-n line is missing:\n%s", doc)
	}
	if !strings.Contains(doc, "**TDD:** on") {
		t.Errorf("raise-quality touched the TDD row:\n%s", doc)
	}
	if _, err := AnswerRaiseQuality(db, taskID, p1, d.DecisionID, GuardAnswer{Option: QualityOptionRaise}, time.Now()); !errors.Is(err, ErrDecisionNotOpen) {
		t.Errorf("second answer: %v, want ErrDecisionNotOpen", err)
	}

	stub.verdict = tddcheck.Passed()
	if _, err := s.RelaunchRaised(p1); err != nil {
		t.Fatalf("RelaunchRaised: %v", err)
	}
	if len(wt.deleted) != 1 {
		t.Fatalf("deleted branches = %v, want the run branch, once", wt.deleted)
	}
	if n := runner.specCount(); n != 2 {
		t.Fatalf("executor runs = %d, want 2 (the run + the relaunch)", n)
	}
	runner.mu.Lock()
	relaunched := runner.specs[1]
	runner.mu.Unlock()
	if relaunched.Returned {
		t.Error("the relaunch is a continuation, want a fresh run")
	}
	if level, source := stampedQuality(t, s, p1); level != string(quality.Strict) || source != quality.SourceHeader {
		t.Errorf("relaunched run's quality = %s/%s, want strict/header", level, source)
	}
	// Carried out: a second call must not discard the fresh run's branch.
	if _, err := s.RelaunchRaised(p1); !errors.Is(err, ErrRaiseNotAnswered) {
		t.Errorf("second relaunch: %v, want ErrRaiseNotAnswered", err)
	}
	if len(wt.deleted) != 1 {
		t.Errorf("deleted branches after a second relaunch = %v, want still one", wt.deleted)
	}
}

// The same answer on a review decision: header row, `(review)` D-n line, the
// same clean relaunch, at strict.
func TestRaiseQualityRelaunchesReviewedPhase(t *testing.T) {
	const finding = "[{id: R1-1, type: correctness, file: a.go, line: 3, evidence: broken}]"
	var wt *stubWt
	s, db, p1, runner, _, _ := startReviewedHook(t, func(s *Service) {
		wt = s.Wt.(*stubWt)
	}, reviewerOutput("FAIL", finding), reviewerOutput("FAIL", finding), reviewerOutput("PASS", "[]"))
	var taskID int64
	if err := db.QueryRow(`SELECT workspace_task_id FROM epic_phases WHERE id = ?`, p1).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	ds, err := store.ListTaskDecisions(db, taskID)
	if err != nil || len(ds) != 1 {
		t.Fatalf("decisions = %+v, %v", ds, err)
	}
	d := ds[0]
	if d.Source != store.DecisionSourceReview || !containsString(d.OptionIDs, QualityOptionRaise) {
		t.Fatalf("review decision = %+v, want raise-quality offered", d)
	}
	runsBefore := runner.specCount()

	if _, err := AnswerRaiseQuality(db, taskID, p1, d.DecisionID, GuardAnswer{Option: QualityOptionRaise, Note: "touches billing"}, time.Now()); err != nil {
		t.Fatalf("raise-quality: %v", err)
	}
	doc, _, _, _ := phaseDocAndState(t, db, p1)
	if !strings.Contains(doc, "**Quality:** strict — operator, "+d.DecisionID+"\n") {
		t.Errorf("the header row was not written:\n%s", doc)
	}
	if !strings.Contains(doc, "- **"+d.DecisionID+"** (review) — ") || !strings.Contains(doc, "→ "+QualityAnswerRaise+" — touches billing") {
		t.Errorf("the D-n line is missing:\n%s", doc)
	}

	if _, err := s.RelaunchRaised(p1); err != nil {
		t.Fatalf("RelaunchRaised: %v", err)
	}
	if len(wt.deleted) != 1 {
		t.Fatalf("deleted branches = %v, want the run branch, once", wt.deleted)
	}
	if n := runner.specCount(); n != runsBefore+1 {
		t.Fatalf("executor runs = %d, want %d (one relaunch)", n, runsBefore+1)
	}
	runner.mu.Lock()
	relaunched := runner.specs[len(runner.specs)-1]
	runner.mu.Unlock()
	if relaunched.Returned {
		t.Error("the relaunch is a continuation, want a fresh run")
	}
	if level, source := stampedQuality(t, s, p1); level != string(quality.Strict) || source != quality.SourceHeader {
		t.Errorf("relaunched run's quality = %s/%s, want strict/header", level, source)
	}
	if _, err := s.RelaunchRaised(p1); !errors.Is(err, ErrRaiseNotAnswered) {
		t.Errorf("second relaunch: %v, want ErrRaiseNotAnswered", err)
	}
}

// A decision that does not offer raise-quality (the run was already strict)
// refuses it and stays open.
func TestRaiseQualityRefusedWhereNotOffered(t *testing.T) {
	s, db, taskID, p1, _, _, _ := tddFixture(t, historyTestsOnly())
	writeTDDQualityProject(t, s, "strict")
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	d := tddDecisions(t, db, taskID)[0]
	if _, err := AnswerRaiseQuality(db, taskID, p1, d.DecisionID, GuardAnswer{Option: QualityOptionRaise}, time.Now()); !errors.Is(err, ErrDecisionBadOption) {
		t.Fatalf("raise-quality at strict: %v, want ErrDecisionBadOption", err)
	}
	if got := tddDecisions(t, db, taskID)[0]; got.Status != store.DecisionUndecided {
		t.Errorf("the refused answer closed the decision: %+v", got)
	}
}
