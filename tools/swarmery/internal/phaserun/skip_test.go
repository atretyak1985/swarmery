package phaserun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// ── skip a phase (SC-17, D-5 "ask at skip") ──

var skipNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func skipFixture3(t *testing.T) (taskID, p1, p2, p3 int64, docs [3]string, svc *Service) {
	t.Helper()
	db, taskID, p1, p2 := fixture(t)
	docs[0], docs[1] = phaseDocPath(t, db, p1), phaseDocPath(t, db, p2)
	docs[2] = filepath.Join(filepath.Dir(docs[0]), "phase-3-docs.md")
	mustWriteDoc(t, docs[2], "# Phase 3 — Docs\nStatus: Pending\n\n- [ ] d\n\n## Completion Report\n")
	res, err := db.Exec(`INSERT INTO epic_phases
		(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done)
		VALUES (?, 3, 'Phase 3 — Docs', ?, '[2]', 1, 0)`, taskID, docs[2])
	if err != nil {
		t.Fatal(err)
	}
	p3, _ = res.LastInsertId()
	return taskID, p1, p2, p3, docs, &Service{DB: db}
}

func skipDecisions(t *testing.T, s *Service, taskID int64) []store.Decision {
	t.Helper()
	ds, err := store.ListTaskDecisions(s.DB, taskID)
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

func docStatusRow(t *testing.T, s *Service, id int64) string {
	t.Helper()
	var v string
	if err := s.DB.QueryRow(`SELECT COALESCE(doc_status, '') FROM epic_phases WHERE id = ?`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// A phase nobody depends on: header flipped, D-n line, decided row, doc_status
// stamped — and a second skip changes nothing.
func TestSkipPhase_NoDependents_Idempotent(t *testing.T) {
	taskID, _, _, p3, docs, s := skipFixture3(t)

	res, err := SkipPhase(s.DB, SkipRequest{TaskID: taskID, PhaseID: p3, Reason: "  superseded by phase 9  "}, skipNow)
	if err != nil {
		t.Fatalf("SkipPhase: %v", err)
	}
	if res.AlreadySkipped || res.Decision == nil || len(res.Skipped) != 1 || res.Skipped[0].PhaseID != p3 {
		t.Fatalf("result = %+v", res)
	}
	doc := readDoc(t, docs[2])
	if wsingest.DocStatusOf(doc) != wsingest.DocStatusSkipped || !strings.Contains(doc, "\nStatus: Skipped\n") {
		t.Fatalf("doc status not flipped:\n%s", doc)
	}
	wantLine := "- **D-1** (skip) — superseded by phase 9 → skipped"
	if !strings.Contains(doc, "## Decisions\n\n"+wantLine+"\n") {
		t.Fatalf("doc lacks %q under ## Decisions:\n%s", wantLine, doc)
	}
	if strings.Index(doc, "## Decisions") > strings.Index(doc, "## Completion Report") {
		t.Errorf("## Decisions must come before ## Completion Report:\n%s", doc)
	}
	ds := skipDecisions(t, s, taskID)
	if len(ds) != 1 {
		t.Fatalf("decisions = %d, want 1", len(ds))
	}
	d := ds[0]
	if d.Source != store.DecisionSourceStop || d.Status != store.DecisionDecided || d.Answer != "skipped" ||
		d.PhaseID == nil || *d.PhaseID != p3 || !strings.Contains(d.GuardJSON, `"skip":true`) {
		t.Errorf("decision row = %+v (guard %s)", d, d.GuardJSON)
	}
	if got := docStatusRow(t, s, p3); got != "skipped" {
		t.Errorf("doc_status = %q, want skipped", got)
	}

	again, err := SkipPhase(s.DB, SkipRequest{TaskID: taskID, PhaseID: p3, Reason: "again"}, skipNow)
	if err != nil || !again.AlreadySkipped || again.Decision != nil {
		t.Fatalf("second skip = %+v, %v; want AlreadySkipped", again, err)
	}
	if readDoc(t, docs[2]) != doc {
		t.Error("a second skip rewrote the doc")
	}
	if n := len(skipDecisions(t, s, taskID)); n != 1 {
		t.Errorf("decisions after a second skip = %d, want 1", n)
	}
}

func TestSkipPhase_Refusals(t *testing.T) {
	taskID, p1, p2, _, docs, s := skipFixture3(t)
	before := readDoc(t, docs[0])

	cases := []struct {
		name string
		req  SkipRequest
		want error
	}{
		{"empty reason", SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "   "}, ErrSkipReasonRequired},
		{"reason too long", SkipRequest{TaskID: taskID, PhaseID: p1, Reason: strings.Repeat("я", SkipReasonMax+1)}, ErrSkipReasonTooLong},
		{"bad dependents", SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "x", Dependents: "drop"}, ErrSkipBadDependents},
		{"unknown phase", SkipRequest{TaskID: taskID, PhaseID: 9999, Reason: "x"}, ErrSkipPhaseNotFound},
		{"other plan", SkipRequest{TaskID: taskID + 1, PhaseID: p1, Reason: "x"}, ErrSkipPhaseNotFound},
		{"in flight", SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "x", Dependents: "release",
			InFlight: func(id int64) bool { return id == p1 }}, ErrSkipPhaseRunning},
		// skip-too refuses when a dependent it would skip is running.
		{"dependent in flight", SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "x", Dependents: "skip-too",
			InFlight: func(id int64) bool { return id == p2 }}, ErrSkipPhaseRunning},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := SkipPhase(s.DB, c.req, skipNow); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
	// Exactly 500 runes is accepted (counted in runes, not bytes) — checked on a
	// copy so the refusals above stay before any write.
	if _, err := skipReason(strings.Repeat("я", SkipReasonMax)); err != nil {
		t.Errorf("a %d-rune reason refused: %v", SkipReasonMax, err)
	}

	mustExec(t, s.DB, `UPDATE epic_phases SET run_state = 'running' WHERE id = ?`, p1)
	if _, err := SkipPhase(s.DB, SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "x", Dependents: "release"}, skipNow); !errors.Is(err, ErrSkipPhaseRunning) {
		t.Errorf("run_state running: err = %v, want ErrSkipPhaseRunning", err)
	}
	if readDoc(t, docs[0]) != before || len(skipDecisions(t, s, taskID)) != 0 {
		t.Error("a refused skip wrote something")
	}
}

// D-5: a phase with dependents and no answer is refused with the dependents.
func TestSkipPhase_DependentsRequired(t *testing.T) {
	taskID, p1, p2, _, docs, s := skipFixture3(t)
	before := readDoc(t, docs[0])
	_, err := SkipPhase(s.DB, SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "not needed"}, skipNow)
	var req *SkipDependentsRequiredError
	if !errors.As(err, &req) {
		t.Fatalf("err = %v, want *SkipDependentsRequiredError", err)
	}
	if len(req.Dependents) != 1 || req.Dependents[0].PhaseID != p2 || req.Dependents[0].Seq != 2 || req.Dependents[0].Name != "Phase 2 — UI" {
		t.Errorf("dependents = %+v, want only phase 2 (direct)", req.Dependents)
	}
	if readDoc(t, docs[0]) != before || len(skipDecisions(t, s, taskID)) != 0 {
		t.Error("a refused skip wrote something")
	}
}

// D-5 release: the dependents stay as they are and the dependency gate admits
// them on the skipped phase.
func TestSkipPhase_Release(t *testing.T) {
	taskID, p1, p2, _, docs, s := skipFixture3(t)
	doc2 := readDoc(t, docs[1])
	if ok, err := s.depSatisfied(taskID, 1); err != nil || ok {
		t.Fatalf("before the skip: depSatisfied = %v, %v; want false", ok, err)
	}

	res, err := SkipPhase(s.DB, SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "done elsewhere", Dependents: "release"}, skipNow)
	if err != nil {
		t.Fatalf("SkipPhase: %v", err)
	}
	if len(res.Skipped) != 1 {
		t.Errorf("skipped = %+v, want only phase 1", res.Skipped)
	}
	doc := readDoc(t, docs[0])
	if !strings.Contains(doc, "- **D-1** (skip) — done elsewhere · dependents=release → skipped") {
		t.Errorf("doc lacks the release line:\n%s", doc)
	}
	if readDoc(t, docs[1]) != doc2 {
		t.Error("release touched the dependent's doc")
	}
	if !strings.Contains(res.Decision.GuardJSON, `"dependents":"release"`) {
		t.Errorf("guard_json = %s", res.Decision.GuardJSON)
	}
	ok, err := s.depSatisfied(taskID, 1)
	if err != nil || !ok {
		t.Fatalf("after release: depSatisfied = %v, %v; want true", ok, err)
	}
	info, err := s.loadPhase(p2)
	if err != nil {
		t.Fatal(err)
	}
	if unmet, err := s.unmetDeps(info); err != nil || len(unmet) != 0 {
		t.Errorf("unmetDeps(phase 2) = %v, %v; want none", unmet, err)
	}
	// The skipped phase's own run branch is never a base to stack on.
	mustExec(t, s.DB, `UPDATE epic_phases SET run_branch = 'swarm/phase-1' WHERE id = ?`, p1)
	if branches, err := s.depRunBranches(info); err != nil || len(branches) != 0 {
		t.Errorf("depRunBranches = %v, %v; want none for a skipped dependency", branches, err)
	}
}

// D-5 skip-too: every dependent, transitively, is skipped with the same line.
func TestSkipPhase_SkipToo(t *testing.T) {
	taskID, p1, p2, p3, docs, s := skipFixture3(t)
	res, err := SkipPhase(s.DB, SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "scope cut", Dependents: "skip-too"}, skipNow)
	if err != nil {
		t.Fatalf("SkipPhase: %v", err)
	}
	if len(res.Skipped) != 3 || res.Skipped[0].PhaseID != p1 {
		t.Fatalf("skipped = %+v, want phases 1, 2, 3 (1 first)", res.Skipped)
	}
	line := "- **D-1** (skip) — scope cut · dependents=skip-too → skipped"
	for i, path := range docs {
		doc := readDoc(t, path)
		if wsingest.DocStatusOf(doc) != wsingest.DocStatusSkipped || !strings.Contains(doc, line) {
			t.Errorf("phase %d doc not skipped with %q:\n%s", i+1, line, doc)
		}
	}
	for _, id := range []int64{p1, p2, p3} {
		if got := docStatusRow(t, s, id); got != "skipped" {
			t.Errorf("phase %d doc_status = %q", id, got)
		}
	}
	if n := len(skipDecisions(t, s, taskID)); n != 1 {
		t.Errorf("decisions = %d, want ONE for the whole skip", n)
	}
	// skip-too releases nothing: the skipped dependency still holds.
	if ok, _ := s.depSatisfied(taskID, 1); ok {
		t.Error("skip-too released the dependents")
	}
}

// Reopen undoes a skip: Pending, a `→ reopened` line, and the release ends.
func TestReopenSkipped(t *testing.T) {
	taskID, p1, _, p3, docs, s := skipFixture3(t)
	if _, err := ReopenSkipped(s.DB, ReopenRequest{TaskID: taskID, PhaseID: p3, Reason: "x"}, skipNow); !errors.Is(err, ErrSkipNotSkipped) {
		t.Fatalf("reopen of an unskipped phase: err = %v, want ErrSkipNotSkipped", err)
	}
	if _, err := SkipPhase(s.DB, SkipRequest{TaskID: taskID, PhaseID: p1, Reason: "later", Dependents: "release"}, skipNow); err != nil {
		t.Fatal(err)
	}
	if _, err := ReopenSkipped(s.DB, ReopenRequest{TaskID: taskID, PhaseID: p1, Reason: ""}, skipNow); !errors.Is(err, ErrSkipReasonRequired) {
		t.Fatalf("reopen without a reason: err = %v", err)
	}
	d, err := ReopenSkipped(s.DB, ReopenRequest{TaskID: taskID, PhaseID: p1, Reason: "needed after all"}, skipNow)
	if err != nil {
		t.Fatalf("ReopenSkipped: %v", err)
	}
	doc := readDoc(t, docs[0])
	if wsingest.DocStatusOf(doc) != "pending" || !strings.Contains(doc, "\nStatus: Pending\n") {
		t.Errorf("doc not back to Pending:\n%s", doc)
	}
	if !strings.Contains(doc, "- **D-2** (skip) — needed after all → reopened") || d.DecisionID != "D-2" {
		t.Errorf("reopen line/decision missing (%s):\n%s", d.DecisionID, doc)
	}
	if got := docStatusRow(t, s, p1); got != "pending" {
		t.Errorf("doc_status = %q, want pending", got)
	}
	if ok, _ := s.depSatisfied(taskID, 1); ok {
		t.Error("the release outlived the reopen")
	}
	// Even if the row still read skipped, the latest skip row (the reopen) has no release.
	mustExec(t, s.DB, `UPDATE epic_phases SET doc_status = 'skipped' WHERE id = ?`, p1)
	if ok, _ := s.depSatisfied(taskID, 1); ok {
		t.Error("SkipReleasedSQL read an older release past the reopen")
	}
}

func TestSkipReleasedSQL_IgnoresOtherDecisions(t *testing.T) {
	taskID, p1, _, _, _, s := skipFixture3(t)
	mustExec(t, s.DB, `UPDATE epic_phases SET doc_status = 'skipped' WHERE id = ?`, p1)
	// An auto decision ('{}') and garbage guard_json are not skip rows.
	if _, err := store.InsertAutoDecision(s.DB, taskID, p1, "q", "a", "2026-12-06T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.InsertDecidedDecision(s.DB, taskID, p1, "q", "a", "not json", "2026-12-06T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	var released bool
	if err := s.DB.QueryRow(`SELECT `+phasegate.SkipReleasedSQL+` FROM epic_phases e WHERE e.id = ?`, p1).Scan(&released); err != nil {
		t.Fatal(err)
	}
	if released {
		t.Error("SkipReleasedSQL released without a skip row")
	}
}

// A doc write that fails takes the decision row back out.
func TestSkipPhase_WriteFailureLeavesNoRow(t *testing.T) {
	taskID, _, _, p3, docs, s := skipFixture3(t)
	dir := filepath.Dir(docs[2])
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Skip("cannot make the plan dir read-only:", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := SkipPhase(s.DB, SkipRequest{TaskID: taskID, PhaseID: p3, Reason: "x"}, skipNow); err == nil {
		t.Skip("the atomic write succeeded in a read-only dir (running as root?)")
	}
	if n := len(skipDecisions(t, s, taskID)); n != 0 {
		t.Errorf("decisions after a failed write = %d, want 0", n)
	}
}
