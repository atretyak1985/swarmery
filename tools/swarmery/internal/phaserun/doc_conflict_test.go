package phaserun

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// mergeDoc is a phase doc with the sections the copy-back merge keys on.
const mergeDoc = `# Phase 1 — Schema
Status: Pending

## Goal

Build the schema.

## Acceptance Criteria

- [ ] a
- [ ] b
- [ ] c

## Decisions

## Completion Report
`

// mergeFixture is the phaserun fixture with phase 1's doc replaced by mergeDoc,
// and a worktree path the run lends into.
func mergeFixture(t *testing.T) (db *sql.DB, taskID, p1 int64, docPath, wtPath string) {
	t.Helper()
	db, taskID, p1, _ = fixture(t)
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, p1).Scan(&docPath); err != nil {
		t.Fatalf("read doc_path: %v", err)
	}
	if err := os.WriteFile(docPath, []byte(mergeDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `UPDATE epic_phases SET checkboxes_total = 3 WHERE id = ?`, p1)
	return db, taskID, p1, docPath, t.TempDir()
}

// editFile replaces old with new once in the file at path.
func editFile(t *testing.T, path, old, new string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("read %s: %v", path, err)
		return
	}
	if !strings.Contains(string(b), old) {
		t.Errorf("%q not in %s:\n%s", old, path, b)
		return
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
		t.Errorf("write %s: %v", path, err)
	}
}

func readString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

// docConflicts are the phase's doc-conflict decisions.
func docConflicts(t *testing.T, db *sql.DB, taskID, phaseID int64) []store.Decision {
	t.Helper()
	ds, err := store.ListTaskDecisions(db, taskID)
	if err != nil {
		t.Fatal(err)
	}
	var out []store.Decision
	for _, d := range ds {
		if store.IsDocConflictDecision(d) && d.PhaseID != nil && *d.PhaseID == phaseID {
			out = append(out, d)
		}
	}
	return out
}

// A decision answered while the executor is still working in a continuation
// writes its D-n line into the workspace doc; the next copy-back must keep it,
// and the copy-back after that (the base has moved) must not read the line as a
// conflict.
func TestCopyBack_DecisionLineWrittenDuringContinuationSurvives(t *testing.T) {
	db, taskID, p1, docPath, wtPath := mergeFixture(t)
	lent := filepath.Join(wtPath, worktree.PlanDocDir, filepath.Base(docPath))
	const dLine = "- **D-1** (stop) — may the run touch the schema? → allow-add-to-scope"

	var mu sync.Mutex
	spawn := 0
	r := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		mu.Lock()
		n := spawn
		spawn++
		mu.Unlock()
		switch n {
		case 0:
			editFile(t, lent, "- [ ] a", "- [x] a")
			editFile(t, lent, "Status: Pending", "Status: In progress")
		case 1:
			editFile(t, lent, "- [ ] b", "- [x] b")
			// The daemon answers a decision while the continuation works.
			if err := rewriteDoc(docPath, func(body string) (string, error) {
				return wsingest.AppendPhaseDecision(body, dLine), nil
			}); err != nil {
				t.Errorf("rewriteDoc: %v", err)
			}
		default:
			editFile(t, lent, "- [ ] c", "- [x] c")
			editFile(t, lent, "Status: In progress", "Status: Done")
			editFile(t, lent, "## Completion Report\n", "## Completion Report\n\nAll three shipped.\n")
		}
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	s := newTestService(db, r, &stubWt{pathOverride: wtPath})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	var state string
	waitFor(t, func() bool {
		db.QueryRow(`SELECT run_state FROM epic_phases WHERE id=?`, p1).Scan(&state)
		return state != "" && state != "running"
	})
	if r.specCount() != 3 {
		t.Fatalf("executor spawns = %d, want the run and two continuations", r.specCount())
	}
	got := readString(t, docPath)
	for _, want := range []string{dLine, "- [x] a", "- [x] b", "- [x] c", "Status: Done", "All three shipped."} {
		if !strings.Contains(got, want) {
			t.Errorf("workspace doc lost %q:\n%s", want, got)
		}
	}
	if state != "done" {
		t.Errorf("run_state = %q, want done", state)
	}
	if cs := docConflicts(t, db, taskID, p1); len(cs) != 0 {
		t.Errorf("doc-conflict decisions = %v, want none: the base must advance after each copy-back", cs)
	}
}

// conflictRun runs phase 1 once with the executor and the operator both
// rewriting ## Goal: the copy-back must write nothing and open a doc-conflict
// decision. Returns what the workspace doc held when the run ended.
func conflictRun(t *testing.T) (db *sql.DB, taskID, p1 int64, docPath string, d store.Decision, wsText string) {
	t.Helper()
	db, taskID, p1, docPath, wtPath := mergeFixture(t)
	lent := filepath.Join(wtPath, worktree.PlanDocDir, filepath.Base(docPath))
	r := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		if spec.Resume {
			return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
		}
		editFile(t, lent, "Build the schema.", "Build the schema and its indexes.")
		editFile(t, lent, "- [ ] a", "- [x] a")
		editFile(t, lent, "- [ ] b", "- [x] b")
		editFile(t, lent, "- [ ] c", "- [x] c")
		editFile(t, lent, "Status: Pending", "Status: Done")
		// The operator rewrites the same section in the workspace meanwhile.
		editFile(t, docPath, "Build the schema.", "Build the schema, no indexes yet.")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	s := newTestService(db, r, &stubWt{pathOverride: wtPath})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	var state string
	waitFor(t, func() bool {
		db.QueryRow(`SELECT run_state FROM epic_phases WHERE id=?`, p1).Scan(&state)
		return state != "" && state != "running"
	})
	if n := r.specCount(); n != 1 {
		t.Errorf("executor spawns = %d, want 1: a conflict hides the ticks, so a continuation could only repeat the work", n)
	}
	wsText = readString(t, docPath)
	if want := strings.Replace(mergeDoc, "Build the schema.", "Build the schema, no indexes yet.", 1); wsText != want {
		t.Fatalf("workspace doc changed by a conflicting copy-back:\n%s\nwant\n%s", wsText, want)
	}
	cs := docConflicts(t, db, taskID, p1)
	if len(cs) != 1 {
		t.Fatalf("doc-conflict decisions = %d, want 1", len(cs))
	}
	d = cs[0]
	if d.Status != store.DecisionUndecided {
		t.Errorf("decision status = %q, want undecided", d.Status)
	}
	if !strings.Contains(d.Question, "Goal") {
		t.Errorf("question %q does not name the conflicting section", d.Question)
	}
	if strings.Join(d.OptionIDs, ",") != DocConflictOptionTakeRun+","+DocConflictOptionKeepWorkspace {
		t.Errorf("options = %v, want [take-run keep-workspace]", d.OptionIDs)
	}
	var dbFile string
	var seq int
	var name string
	if err := db.QueryRow(`PRAGMA database_list`).Scan(&seq, &name, &dbFile); err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(filepath.Dir(dbFile), "returns", "phase-"+strconv.FormatInt(p1, 10)+"-uuid-1.md")
	if b := readString(t, saved); !strings.Contains(b, "Build the schema and its indexes.") || !strings.Contains(b, "- [x] a") {
		t.Errorf("the returned text was not saved at %s:\n%s", saved, b)
	}
	return db, taskID, p1, docPath, d, wsText
}

func TestCopyBack_ConflictTakeRun(t *testing.T) {
	db, taskID, p1, docPath, d, _ := conflictRun(t)
	got, err := AnswerDocConflictDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: DocConflictOptionTakeRun}, time.Now())
	if err != nil {
		t.Fatalf("answer take-run: %v", err)
	}
	if got.Status != store.DecisionDecided || !strings.Contains(got.Answer, DocConflictOptionTakeRun) || !strings.Contains(got.Answer, "operator") {
		t.Errorf("decided row = %+v, want decided take-run by the operator", got)
	}
	doc := readString(t, docPath)
	for _, want := range []string{"Build the schema and its indexes.", "- [x] a", "- [x] b", "- [x] c", "Status: Done", "**" + d.DecisionID + "**"} {
		if !strings.Contains(doc, want) {
			t.Errorf("take-run doc lacks %q:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "no indexes yet") {
		t.Errorf("take-run kept the workspace's Goal:\n%s", doc)
	}
	if _, err := AnswerDocConflictDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: DocConflictOptionTakeRun}, time.Now()); err != ErrDecisionNotOpen {
		t.Errorf("second answer err = %v, want ErrDecisionNotOpen", err)
	}
}

func TestCopyBack_ConflictKeepWorkspace(t *testing.T) {
	db, taskID, p1, docPath, d, _ := conflictRun(t)
	got, err := AnswerDocConflictDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: DocConflictOptionKeepWorkspace}, time.Now())
	if err != nil {
		t.Fatalf("answer keep-workspace: %v", err)
	}
	if got.Status != store.DecisionDecided || !strings.Contains(got.Answer, DocConflictOptionKeepWorkspace) || !strings.Contains(got.Answer, "operator") {
		t.Errorf("decided row = %+v, want decided keep-workspace by the operator", got)
	}
	doc := readString(t, docPath)
	for _, want := range []string{"Build the schema, no indexes yet.", "- [x] a", "- [x] b", "- [x] c", "**" + d.DecisionID + "**"} {
		if !strings.Contains(doc, want) {
			t.Errorf("keep-workspace doc lacks %q:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "and its indexes") {
		t.Errorf("keep-workspace took the run's Goal:\n%s", doc)
	}
}

func TestAnswerDocConflictDecision_RejectsAnUnknownOption(t *testing.T) {
	db, taskID, p1, docPath, d, wsText := conflictRun(t)
	if _, err := AnswerDocConflictDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: "allow-add-to-scope"}, time.Now()); err == nil {
		t.Fatal("an option the decision does not offer was accepted")
	}
	if got := readString(t, docPath); got != wsText {
		t.Errorf("a refused answer changed the doc:\n%s", got)
	}
}
