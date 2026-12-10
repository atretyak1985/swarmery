package phaserun

// SC-7: after the test-first check, every SC the phase **Covers:** gets a
// spec_trace row — verified when a red-commit test is tagged with it and the
// verdict is pass — and nothing at all at quality off.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// traceGit answers the two reads the trace makes — `show <commit>:<path>` and
// `diff --name-only <range>` — and fails everything else, so every other git
// read on the stage's path takes its own fallback.
type traceGit struct {
	files map[string]string // "<commit>:<path>" → content
	diff  map[string]string // "<range>" → name-only output
}

func (g *traceGit) Run(_ string, args ...string) (string, error) {
	if len(args) == 2 && args[0] == "show" {
		if body, ok := g.files[args[1]]; ok {
			return body, nil
		}
	}
	if len(args) == 3 && args[0] == "diff" && args[1] == "--name-only" {
		if out, ok := g.diff[args[2]]; ok {
			return out, nil
		}
	}
	return "", errors.New("traceGit: no answer for " + strings.Join(args, " "))
}

type traceRow struct {
	state   string
	tests   []string
	phaseID int64
}

func traceRows(t *testing.T, db *sql.DB, taskID int64) map[string]traceRow {
	t.Helper()
	rows, err := db.Query(`SELECT sc_id, state, tests_json, phase_id FROM spec_trace WHERE task_id = ?`, taskID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]traceRow{}
	for rows.Next() {
		var (
			sc, js string
			r      traceRow
		)
		if err := rows.Scan(&sc, &r.state, &js, &r.phaseID); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(js), &r.tests); err != nil {
			t.Fatalf("tests_json %q: %v", js, err)
		}
		out[sc] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func traceFixture(t *testing.T, quality string) (*sql.DB, int64, int64, *Service, phaseInfo, worktree.Acquired) {
	t.Helper()
	db, taskID, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE epic_phases SET tdd_mode = 'on', covers = '["SC-1","SC-2"]', quality_level = ? WHERE id = ?`,
		quality, p1)

	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.TDD = &stubTDD{verdict: tddcheck.Verdict{
		Verdict:   tddcheck.VerdictPass,
		Pass:      true,
		RedCommit: "red1",
		RedFiles:  []string{"internal/a/a_test.go", "internal/b/b_test.go"},
	}}
	s.Git = &traceGit{files: map[string]string{
		"red1:internal/a/a_test.go": "package a\n\n// SC-1: the parser\n",
		"red1:internal/b/b_test.go": "package b // no tag\n",
	}}

	repo := withTDDSuites(t, t.TempDir())
	info := phaseInfo{WorkspaceTaskID: taskID, RepoRoot: repo, ProjectPath: repo, TDDMode: TDDOn}
	acq := worktree.Acquired{Path: filepath.Join(repo, "wt"), Branch: "swarm/phase-1", StartPoint: "base1"}
	return db, taskID, p1, s, info, acq
}

func TestSpecTraceTaggedRedCommitAndPassIsVerified(t *testing.T) {
	db, taskID, p1, s, info, acq := traceFixture(t, "standard")
	s.tddStage(p1, info, acq, "done")

	got := traceRows(t, db, taskID)
	sc1, ok := got["SC-1"]
	if !ok {
		t.Fatalf("no spec_trace row for SC-1: %v", got)
	}
	if sc1.state != "verified" || sc1.phaseID != p1 || !reflect.DeepEqual(sc1.tests, []string{"internal/a/a_test.go"}) {
		t.Fatalf("SC-1 = %+v, want verified by phase %d backed by internal/a/a_test.go", sc1, p1)
	}
	sc2, ok := got["SC-2"]
	if !ok || sc2.state != "none" || len(sc2.tests) != 0 {
		t.Fatalf("SC-2 = %+v (present %v), want none with no tests", sc2, ok)
	}
	if len(got) != 2 {
		t.Fatalf("rows = %v, want exactly the phase's two Covers ids", got)
	}
}

func TestSpecTraceQualityOffWritesNoRow(t *testing.T) {
	db, taskID, p1, s, info, acq := traceFixture(t, "off")
	s.tddStage(p1, info, acq, "done")

	if got := traceRows(t, db, taskID); len(got) != 0 {
		t.Fatalf("quality off wrote spec_trace rows: %v", got)
	}
}

func TestSpecTraceFailingVerdictIsPartial(t *testing.T) {
	db, taskID, p1, s, info, acq := traceFixture(t, "strict")
	s.TDD = &stubTDD{verdict: tddcheck.Verdict{
		Verdict:   tddcheck.VerdictFail,
		Class:     tddcheck.ClassFixable,
		Check:     tddcheck.CheckGreen,
		RedCommit: "red1",
		RedFiles:  []string{"internal/a/a_test.go"},
	}}
	s.tddStage(p1, info, acq, "done")

	if sc1 := traceRows(t, db, taskID)["SC-1"]; sc1.state != "partial" {
		t.Fatalf("SC-1 = %+v, want partial on a failing verdict", sc1)
	}
}

// TDD off: no red commit to read, so a tagged test file the run CHANGED counts
// as partial — never verified.
func TestSpecTraceTDDOffTaggedChangedTestIsPartial(t *testing.T) {
	db, taskID, p1, s, info, acq := traceFixture(t, "standard")
	mustExec(t, db, `UPDATE epic_phases SET tdd_mode = 'off' WHERE id = ?`, p1)
	info.TDDMode = TDDOff
	s.Git = &traceGit{
		files: map[string]string{
			"swarm/phase-1:internal/a/a_test.go": "package a // SC-2\n",
			"swarm/phase-1:internal/a/a.go":      "package a // SC-1 is not a test file\n",
		},
		diff: map[string]string{"base1..swarm/phase-1": "internal/a/a_test.go\ninternal/a/a.go\n"},
	}
	s.specTraceUntested(p1, info, acq, "done")

	got := traceRows(t, db, taskID)
	if sc2 := got["SC-2"]; sc2.state != "partial" || !reflect.DeepEqual(sc2.tests, []string{"internal/a/a_test.go"}) {
		t.Fatalf("SC-2 = %+v, want partial backed by internal/a/a_test.go", sc2)
	}
	if sc1 := got["SC-1"]; sc1.state != "none" {
		t.Fatalf("SC-1 = %+v, want none (a tag in a non-test file does not count)", sc1)
	}
}
