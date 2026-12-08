package phaserun

// Round-2 review finding R1-1: the production checker had no caller.
//
// `NewTDDRunner` existed, the stage returned at `s.TDD == nil`, and nothing in
// the daemon ever assigned the field — so a real run of a `**TDD:** on` phase
// stamped no verdict at all and the gate held it forever on "carries no
// verdict", with nothing an operator could do about it.
//
// Two defences, both tested here, because a single assignment in main.go is
// exactly the kind of line a refactor drops without a test noticing:
//
//  1. the stage resolves its own checker from the service's git seam, which the
//     daemon already wires (main.go: phaserunSvc.Git = wtMgr.Git), so the check
//     runs even when nothing assigns TDD explicitly;
//  2. with NO checker available at all, the stage STAMPS the reason instead of
//     returning silently, so the hold names the daemon's gap rather than looking
//     like a check that never got round to running.

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The stage's checker: the explicitly wired one wins; absent that, the service's
// own git seam is enough to build the production runner.
func TestTDDCheckerResolvesFromTheGitSeam(t *testing.T) {
	db, _, _, _ := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})

	if got := s.tddChecker(); got != nil {
		t.Fatalf("tddChecker() = %T with neither a checker nor a git seam, want nil", got)
	}

	s.Git = &stubGit{head: "main"}
	got := s.tddChecker()
	if got == nil {
		t.Fatal("tddChecker() = nil with a git seam wired: the production check would never run in the daemon")
	}
	r, ok := got.(*tddRunner)
	if !ok {
		t.Fatalf("tddChecker() = %T, want the production *tddRunner", got)
	}
	if r.git != s.Git {
		t.Fatal("the production runner must check through the service's own git seam")
	}
	if r.tmpRoot == "" {
		t.Fatal("the production runner must have a temp root to put its worktrees in")
	}

	explicit := &stubTDD{verdict: tddcheck.Passed()}
	s.TDD = explicit
	if s.tddChecker() != explicit {
		t.Fatal("an explicitly wired checker must win over the derived one")
	}
}

// The derived runner reads the daemon's `cmd.timeout` from the live settings, so
// a suite is bounded by the same promise every other command this daemon starts
// is bounded by.
func TestTDDRunnerReadsTheDaemonCmdTimeout(t *testing.T) {
	db, _, _, _ := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.Git = &stubGit{head: "main"}
	s.Pool = func() poolcfg.Snapshot { return poolcfg.Snapshot{CmdTimeout: 7 * time.Minute} }

	r, ok := s.tddChecker().(*tddRunner)
	if !ok {
		t.Fatalf("tddChecker() = %T, want the production *tddRunner", s.tddChecker())
	}
	if r.cmdTimeout == nil {
		t.Fatal("the production runner must be able to read the daemon's cmd.timeout")
	}
	if got := r.cmdTimeout(); got != 7*time.Minute {
		t.Fatalf("cmdTimeout() = %s, want the live 7m setting", got)
	}
	// cmd.timeout off is 0, which SuiteTimeout reads as "unset" — it must not be
	// turned into a bound of its own.
	s.Pool = func() poolcfg.Snapshot { return poolcfg.Snapshot{} }
	if got := r.cmdTimeout(); got != 0 {
		t.Fatalf("cmdTimeout() = %s with cmd.timeout off, want 0", got)
	}
}

// With no checker and no git seam, a phase that ASKED for the check is held —
// and the row says why. A silent return leaves the operator with "carries no
// verdict" and no way to tell a daemon gap from a check still to come.
func TestTDDStageStampsTheDaemonsOwnGap(t *testing.T) {
	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE epic_phases SET tdd_mode = 'on' WHERE id = ?`, p1)
	s := newTestService(db, &stubRunner{}, &stubWt{})

	repo := withTDDSuites(t, t.TempDir())
	info := phaseInfo{RepoRoot: repo, ProjectPath: repo, TDDMode: TDDOn}
	acq := worktree.Acquired{Path: filepath.Join(repo, "wt"), Branch: "swarm/phase-1", StartPoint: "base1"}
	s.tddStage(p1, info, acq, "done")

	var verdict, detail string
	if err := db.QueryRow(`SELECT tdd_verdict, tdd_detail FROM epic_phases WHERE id = ?`, p1).
		Scan(&verdict, &detail); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictError {
		t.Fatalf("tdd_verdict = %q, want %q", verdict, tddcheck.VerdictError)
	}
	if !strings.Contains(detail, "blocked") {
		t.Fatalf("tdd_detail = %q, want the blocked class", detail)
	}
}

// A project with no suites is still `not-applicable` — the one verdict that
// passes without a suite ever running (SC-7). Pinned beside the error case
// because the two are now different words and must stay that way.
func TestTDDStageStampsNotApplicableWithoutSuites(t *testing.T) {
	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE epic_phases SET tdd_mode = 'on' WHERE id = ?`, p1)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.Git = &stubGit{head: "main"}

	repo := t.TempDir() // no .claude/project.json at all
	info := phaseInfo{RepoRoot: repo, ProjectPath: repo, TDDMode: TDDOn}
	s.tddStage(p1, info, worktree.Acquired{Path: repo, Branch: "swarm/phase-1"}, "done")

	var verdict string
	if err := db.QueryRow(`SELECT tdd_verdict FROM epic_phases WHERE id = ?`, p1).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictNotApplicable {
		t.Fatalf("tdd_verdict = %q, want %q", verdict, tddcheck.VerdictNotApplicable)
	}
}
