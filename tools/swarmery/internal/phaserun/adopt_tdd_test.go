package phaserun

// An adopted run (one that outlived a daemon restart) used to settle with a
// stamp and nothing else: runAndHandle's TDD stage never ran for it, so a
// `**TDD:** on` phase kept whatever verdict it had before — a stale `fail`
// from the round the survivor was fixing, or none at all — and its completion
// gate held it with no action that could clear it. These tests pin that the
// adoption watcher now runs the same test-first check a rerun-check runs.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

const tddDoneDoc = "# Phase 1 — Schema\nStatus: In progress\n**Verify:** off\n**TDD:** on\n\n## Acceptance Criteria\n\n- [x] a\n- [x] b\n"

// adoptTDDSurvivor seeds phase p1 as a live run on its run branch that ends
// with every criterion ticked, adopts it, lets the pid vanish and runs the
// watcher to its end.
func adoptTDDSurvivor(t *testing.T, s *Service, p1 int64, doc string) {
	t.Helper()
	db := s.DB
	mustWriteDoc(t, phaseDocPath(t, db, p1), doc)
	mustExec(t, db, `UPDATE epic_phases SET run_state='running', run_session_uuid='live-uuid', run_branch=? WHERE id=?`,
		fmt.Sprintf("swarm/phase-%d", p1), p1)
	seedTranscript(t, db, "live-uuid", "Both criteria landed.\n\nPHASE DONE")

	s.Wt = &existingStubWt{stubWt: s.Wt.(*stubWt)}
	s.Git = &stubGit{head: stubBranchTip}
	var watcher func()
	s.Go = func(fn func()) {
		if watcher == nil {
			watcher = fn
			return
		}
		fn()
	}
	s.FindRun = func(uuid string) (int, bool) { return 4242, uuid == "live-uuid" }
	alive := true
	s.ProcAlive = func(pid int) bool { return alive && pid == 4242 }
	if err := s.HealStale(); err != nil {
		t.Fatalf("HealStale: %v", err)
	}
	if watcher == nil {
		t.Fatal("adoption spawned no watcher")
	}
	alive = false
	watcher()
}

func TestAdopt_DoneRunGetsTheTestFirstCheck(t *testing.T) {
	s, db, _, p1, runner, _, stub := tddFixture(t, tddcheck.Passed())
	// The stale verdict a fix round left behind: the survivor was fixing it.
	mustExec(t, db, `UPDATE epic_phases SET tdd_verdict='fail' WHERE id=?`, p1)

	adoptTDDSurvivor(t, s, p1, tddDoneDoc)

	state, _, _, _ := phaseRow(t, db, p1)
	if state != "done" {
		t.Fatalf("run_state = %q, want done", state)
	}
	if n := len(stub.reqs); n != 1 {
		t.Fatalf("checks = %d, want 1 — an adopted done run is checked like any other", n)
	}
	if got := stub.reqs[0].Head; !strings.HasPrefix(got, "swarm/phase-") {
		t.Errorf("check head = %q, want the run branch", got)
	}
	var verdict string
	if err := db.QueryRow(`SELECT tdd_verdict FROM epic_phases WHERE id = ?`, p1).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictPass {
		t.Fatalf("tdd_verdict = %q, want the check's pass stamped over the stale fail", verdict)
	}
	if n := runner.specCount(); n != 0 {
		t.Errorf("executor runs = %d, want 0 — the check starts no session", n)
	}
	if s.Slots.IsActive(s.slotKey(p1)) {
		t.Error("the run slot is still held after the adopted run's check")
	}
}

func TestAdopt_TDDOffRunIsNotChecked(t *testing.T) {
	s, db, _, p1, _, _, stub := tddFixture(t, tddcheck.Passed())
	setTDDMode(t, db, p1, TDDOff)

	adoptTDDSurvivor(t, s, p1, strings.Replace(tddDoneDoc, "**TDD:** on", "**TDD:** off", 1))

	if n := len(stub.reqs); n != 0 {
		t.Fatalf("checks = %d, want 0 — the phase does not ask for the check", n)
	}
}

func TestAdopt_PartialRunIsNotChecked(t *testing.T) {
	s, _, _, p1, _, _, stub := tddFixture(t, tddcheck.Passed())

	adoptTDDSurvivor(t, s, p1, strings.Replace(tddDoneDoc, "- [x] b", "- [ ] b", 1))

	if n := len(stub.reqs); n != 0 {
		t.Fatalf("checks = %d, want 0 — only a done run is checked, as in runAndHandle", n)
	}
}
