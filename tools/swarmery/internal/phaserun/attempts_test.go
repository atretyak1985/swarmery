package phaserun

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// answerLatestRelaunch answers the phase's latest test-first decision relaunch.
func answerLatestRelaunch(t *testing.T, s *Service, taskID, phaseID int64) store.Decision {
	t.Helper()
	d, has, err := store.LatestTDDDecision(s.DB, taskID, phaseID)
	if err != nil || !has {
		t.Fatalf("latest test-first decision: %+v %v %v", d, has, err)
	}
	got, err := AnswerTDDDecision(s.DB, taskID, phaseID, d.DecisionID, GuardAnswer{Option: TDDOptionRelaunch}, time.Now())
	if err != nil {
		t.Fatalf("answer relaunch: %v", err)
	}
	return got
}

// appendReport fills the phase doc's Completion Report, the way a run's
// executor does before it exits.
func appendReport(t *testing.T, s *Service, phaseID int64, report string) {
	t.Helper()
	info, err := s.loadPhase(phaseID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(info.DocPath)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.TrimRight(string(b), "\n") + "\n\n## Completion Report\n\n" + report + "\n"
	if err := os.WriteFile(info.DocPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func doneCriteria(doc string) int {
	n := 0
	for _, c := range wsingest.ListCriteria(doc) {
		if c.Done {
			n++
		}
	}
	return n
}

// AD-14: a relaunch archives the run branch's tip under
// refs/swarmery/attempts/phase-<id>/<n> BEFORE the branch is deleted, writes the
// attempt entry, moves the old report into it, and a second relaunch numbers /2.
func TestRelaunchArchivesTheAttempt(t *testing.T) {
	s, db, taskID, p1, _, wt, stub := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	appendReport(t, s, p1, "first run report\n- [x] a — done")
	d := answerLatestRelaunch(t, s, taskID, p1)

	// The relaunched run fails the same way: the operator is asked again.
	stub.verdict = historyTestsOnly()
	if _, err := s.RelaunchTDD(p1); err != nil {
		t.Fatalf("RelaunchTDD: %v", err)
	}
	ref1 := fmt.Sprintf("refs/swarmery/attempts/phase-%d/1", p1)
	if got := wt.refs[ref1]; got != stubTip {
		t.Fatalf("archived refs = %v, want %s at the old tip %s", wt.refs, ref1, stubTip)
	}
	if len(wt.events) < 2 || wt.events[0] != "archive "+ref1 || !strings.HasPrefix(wt.events[1], "delete ") {
		t.Fatalf("events = %v, want the archive before the branch delete", wt.events)
	}

	doc, _, _, _ := phaseDocAndState(t, db, p1)
	atts := wsingest.ParseAttempts(doc)
	if len(atts) != 1 {
		t.Fatalf("attempts = %+v, want one\n%s", atts, doc)
	}
	a := atts[0]
	if a.N != 1 || a.Ref != ref1 || a.Tip != stubTip[:12] || a.Base != stubStartPoint ||
		a.DecisionID != d.DecisionID || a.By != "operator" || a.Unticked != 2 {
		t.Errorf("attempt 1 = %+v", a)
	}
	if !strings.HasPrefix(a.Answer, TDDAnswerRelaunch) {
		t.Errorf("attempt answer = %q, want the relaunch answer", a.Answer)
	}
	for _, want := range []string{"test-first", tddcheck.VerdictFail, tddcheck.CheckTestsOnly, tddcheck.ClassHistory} {
		if !strings.Contains(a.Outcome, want) {
			t.Errorf("attempt outcome = %q, want it to name %q", a.Outcome, want)
		}
	}
	if !strings.Contains(a.Report, "first run report") {
		t.Errorf("attempt report = %q, want the old Completion Report", a.Report)
	}
	if !strings.Contains(doc, "> first run report") {
		t.Errorf("old report not quoted into the entry:\n%s", doc)
	}

	// Second relaunch: /2, appended after /1.
	answerLatestRelaunch(t, s, taskID, p1)
	stub.verdict = tddcheck.Passed()
	if _, err := s.RelaunchTDD(p1); err != nil {
		t.Fatalf("second RelaunchTDD: %v", err)
	}
	ref2 := fmt.Sprintf("refs/swarmery/attempts/phase-%d/2", p1)
	if _, ok := wt.refs[ref2]; !ok {
		t.Fatalf("archived refs = %v, want %s", wt.refs, ref2)
	}
	doc, _, _, _ = phaseDocAndState(t, db, p1)
	atts = wsingest.ParseAttempts(doc)
	if len(atts) != 2 || atts[0].N != 1 || atts[1].N != 2 || atts[1].Ref != ref2 {
		t.Fatalf("attempts = %+v, want 1 then 2\n%s", atts, doc)
	}
	if strings.Count(doc, "## Attempts") != 1 {
		t.Errorf("want one ## Attempts section:\n%s", doc)
	}
}

// The number comes from the refs, not the doc: a doc whose section was deleted
// by hand still gets the next free ref.
func TestRelaunchNumbersFromRefs(t *testing.T) {
	s, _, taskID, p1, _, wt, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	wt.refs = map[string]string{
		fmt.Sprintf("refs/swarmery/attempts/phase-%d/1", p1): "x",
		fmt.Sprintf("refs/swarmery/attempts/phase-%d/3", p1): "x",
		// Another phase's refs never count.
		fmt.Sprintf("refs/swarmery/attempts/phase-%d1/9", p1): "x",
	}
	answerLatestRelaunch(t, s, taskID, p1)
	if _, err := s.RelaunchTDD(p1); err != nil {
		t.Fatalf("RelaunchTDD: %v", err)
	}
	if _, ok := wt.refs[fmt.Sprintf("refs/swarmery/attempts/phase-%d/4", p1)]; !ok {
		t.Fatalf("refs = %v, want /4 (1 + the highest existing)", wt.refs)
	}
}

// ArchiveRef failing refuses the relaunch: no branch deleted, no criterion
// unticked, no entry written, no run started, the verdict still on the row.
func TestRelaunchRefusedWhenArchiveFails(t *testing.T) {
	s, db, taskID, p1, runner, wt, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	answerLatestRelaunch(t, s, taskID, p1)
	before, _, _, _ := phaseDocAndState(t, db, p1)
	runs := runner.specCount()
	wt.archiveErr = errors.New("cannot lock ref")

	if _, err := s.RelaunchTDD(p1); err == nil {
		t.Fatal("RelaunchTDD succeeded with the archive failing, want an error")
	}
	if len(wt.deleted) != 0 {
		t.Errorf("deleted = %v, want the branch kept", wt.deleted)
	}
	after, _, _, _ := phaseDocAndState(t, db, p1)
	if after != before {
		t.Errorf("the doc changed on a refused relaunch:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if doneCriteria(after) != 2 {
		t.Errorf("ticked criteria = %d, want both still ticked", doneCriteria(after))
	}
	if n := runner.specCount(); n != runs {
		t.Errorf("executor runs = %d, want %d (nothing started)", n, runs)
	}
	var verdict string
	if err := db.QueryRow(`SELECT tdd_verdict FROM epic_phases WHERE id = ?`, p1).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictFail {
		t.Errorf("tdd_verdict = %q, want the failed verdict kept", verdict)
	}
	// Restored, the same answer carries the relaunch out.
	wt.archiveErr = nil
	if _, err := s.RelaunchTDD(p1); err != nil {
		t.Fatalf("RelaunchTDD after the archive recovered: %v", err)
	}
}

// A phase with no recorded run branch still gets its entry, with no commits.
func TestRelaunchWithoutRunBranchRecordsAttempt(t *testing.T) {
	s, db, taskID, p1, _, wt, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	answerLatestRelaunch(t, s, taskID, p1)
	mustExec(t, db, `UPDATE epic_phases SET run_branch = NULL WHERE id = ?`, p1)

	if _, err := s.RelaunchTDD(p1); err != nil {
		t.Fatalf("RelaunchTDD: %v", err)
	}
	if len(wt.refs) != 0 {
		t.Errorf("refs = %v, want none (no branch to archive)", wt.refs)
	}
	doc, _, _, _ := phaseDocAndState(t, db, p1)
	if !strings.Contains(doc, "- Commits: none (branch already gone)") {
		t.Errorf("want a Commits: none entry:\n%s", doc)
	}
	if atts := wsingest.ParseAttempts(doc); len(atts) != 1 || atts[0].N != 1 || atts[0].Ref != "" {
		t.Errorf("attempts = %+v, want one with no ref", atts)
	}
}

// A recorded branch git no longer has: same entry, no ref.
func TestRelaunchWithBranchGoneRecordsAttempt(t *testing.T) {
	s, db, taskID, p1, _, wt, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	answerLatestRelaunch(t, s, taskID, p1)
	wt.branchMissing = true
	if _, err := s.RelaunchTDD(p1); err != nil {
		t.Fatalf("RelaunchTDD: %v", err)
	}
	doc, _, _, _ := phaseDocAndState(t, db, p1)
	if !strings.Contains(doc, "- Commits: none (branch already gone)") {
		t.Errorf("want a Commits: none entry:\n%s", doc)
	}
}

// Against real git: the ref archiveAttempt writes resolves to the tip of the
// branch DeleteRunBranch then removes.
func TestArchiveAttemptRealGit(t *testing.T) {
	if testing.Short() {
		t.Skip("needs git")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	db, _, p1, _ := fixture(t)
	repo := t.TempDir()
	git := worktree.ExecGit{}
	run := func(args ...string) string {
		t.Helper()
		out, err := git.Run(repo, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(out)
	}
	run("init", "-q", "-b", "main")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "T")
	if err := os.WriteFile(repo+"/a.txt", []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-q", "-m", "base")
	base := run("rev-parse", "HEAD")
	run("checkout", "-q", "-b", "swarm/phase-x")
	if err := os.WriteFile(repo+"/b.txt", []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "b.txt")
	run("commit", "-q", "-m", "work")
	tip := run("rev-parse", "HEAD")
	run("checkout", "-q", "main")

	mustExec(t, db, `UPDATE projects SET path = ? WHERE id = 1`, repo)
	mustExec(t, db, `UPDATE epic_phases SET run_branch = 'swarm/phase-x', run_start_point = ? WHERE id = ?`, base, p1)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.Wt = &worktree.Manager{Git: git, Root: t.TempDir()}
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.archiveAttempt(info, "test-first fail", "D-1", TDDAnswerRelaunch)
	if err != nil {
		t.Fatalf("archiveAttempt: %v", err)
	}
	if _, existed, err := s.DeleteRunBranch(p1); err != nil || !existed {
		t.Fatalf("DeleteRunBranch: %v existed=%v", err, existed)
	}
	want := fmt.Sprintf("refs/swarmery/attempts/phase-%d/1", p1)
	if a.N != 1 || a.Ref != want || a.Tip != tip || a.Base != base {
		t.Errorf("attempt = %+v, want n=1 ref=%s tip=%s base=%s", a, want, tip, base)
	}
	if got := run("rev-parse", want); got != tip {
		t.Errorf("%s = %s, want the deleted branch's tip %s", want, got, tip)
	}
	if out, err := git.Run(repo, "rev-parse", "--verify", "--quiet", "refs/heads/swarm/phase-x"); err == nil {
		t.Errorf("the branch survived: %s", out)
	}
}
