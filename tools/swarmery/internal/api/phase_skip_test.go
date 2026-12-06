package api

// Handler tests for skipping a phase (phase_skip.go) and reopening a skipped
// one (phase_reopen.go → reopenSkipped). The doc mechanics — the header flip,
// the (skip) D-n line, the decision row — are phaserun's tests; these pin the
// route: statuses, codes, the D-5 dependents question and the state it answers.

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const skipTestDoc = "# Phase %d — Line items\nStatus: Pending\n\n## Acceptance Criteria\n" +
	"- [ ] POST creates a line item\n\n## Completion Report\n"

// skipFixture: a plan of three phases, 2 depends on 1, 3 on 2.
type skipFixture struct {
	reopenFixture // srv/db/taskID; phaseID is phase 1
	ids           [3]int64
	docs          [3]string
}

func newSkipFixture(t *testing.T) skipFixture {
	t.Helper()
	srv, db := reviewServer(t, t.TempDir())
	prev := phaserunSvc
	phaserunSvc = nil
	t.Cleanup(func() { phaserunSvc = prev })
	res, err := db.Exec(`INSERT INTO tasks (project_id, title, prompt, status, created_at, started_at, source, external_id)
		VALUES (1, 'Orders', 'goal', 'running', '2026-12-06T00:00:00Z', '2026-12-06T00:00:00Z', 'workspace', '2026-12-06-orders')`)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := res.LastInsertId()
	var f skipFixture
	dir := t.TempDir()
	deps := []string{"[]", "[1]", "[2]"}
	for i := range 3 {
		f.docs[i] = filepath.Join(dir, fmt.Sprintf("phase-%d-x.md", i+1))
		if err := os.WriteFile(f.docs[i], fmt.Appendf(nil, skipTestDoc, i+1), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := db.Exec(`INSERT INTO epic_phases
			(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done, doc_status, run_state)
			VALUES (?, ?, ?, ?, ?, 1, 0, 'pending', 'idle')`,
			taskID, i+1, fmt.Sprintf("Phase %d — Line items", i+1), f.docs[i], deps[i])
		if err != nil {
			t.Fatal(err)
		}
		f.ids[i], _ = res.LastInsertId()
	}
	f.reopenFixture = reopenFixture{srv: srv.URL, db: db, taskID: taskID, phaseID: f.ids[0], docPath: f.docs[0]}
	return f
}

func (f skipFixture) skip(t *testing.T, i int, body any) (int, map[string]any) {
	t.Helper()
	return f.postTo(t, f.url(f.taskID, f.ids[i], "skip"), body)
}

func (f skipFixture) reopen(t *testing.T, i int, body any) (int, map[string]any) {
	t.Helper()
	return f.postTo(t, f.url(f.taskID, f.ids[i], "reopen"), body)
}

func (f skipFixture) docOf(t *testing.T, i int) string {
	t.Helper()
	b, err := os.ReadFile(f.docs[i])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f skipFixture) decisions(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM phase_decisions WHERE workspace_task_id = ?`, f.taskID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// blockerOf reads a response's state.blocker.code and whether state.next is null.
func blockerOf(t *testing.T, out map[string]any) (code string, nextNil bool) {
	t.Helper()
	st, ok := out["state"].(map[string]any)
	if !ok {
		t.Fatalf("no state in %v", out)
	}
	b, _ := st["blocker"].(map[string]any)
	code, _ = b["code"].(string)
	return code, st["next"] == nil
}

func TestPhaseSkip_200SkipsAndIsIdempotent(t *testing.T) {
	f := newSkipFixture(t)
	// Phase 3 has no dependents: no dependents answer is needed.
	status, out := f.skip(t, 2, map[string]any{"reason": "  done another way  "})
	if status != http.StatusOK {
		t.Fatalf("status %d, body %v", status, out)
	}
	if code, nextNil := blockerOf(t, out); code != "skipped" || !nextNil {
		t.Errorf("state = %q next-nil=%v, want skipped with no action", code, nextNil)
	}
	if out["alreadySkipped"] != false {
		t.Errorf("alreadySkipped = %v, want false", out["alreadySkipped"])
	}
	doc := f.docOf(t, 2)
	if !strings.Contains(doc, "Status: Skipped") || !strings.Contains(doc, "(skip) — done another way → skipped") {
		t.Errorf("doc not skipped:\n%s", doc)
	}
	if n := f.decisions(t); n != 1 {
		t.Fatalf("decision rows = %d, want 1", n)
	}

	status, out = f.skip(t, 2, map[string]any{"reason": "again"})
	if status != http.StatusOK || out["alreadySkipped"] != true {
		t.Fatalf("second skip: %d %v, want 200 alreadySkipped", status, out)
	}
	if n := f.decisions(t); n != 1 {
		t.Errorf("second skip wrote a row: %d", n)
	}
	if got := f.docOf(t, 2); got != doc {
		t.Errorf("second skip changed the doc:\n%s", got)
	}
}

func TestPhaseSkip_400Refusals(t *testing.T) {
	f := newSkipFixture(t)
	cases := []struct {
		name string
		body map[string]any
		code string
	}{
		{"no reason", map[string]any{}, codeReasonRequired},
		{"blank reason", map[string]any{"reason": "   "}, codeReasonRequired},
		{"long reason", map[string]any{"reason": strings.Repeat("я", 501)}, codeReasonTooLong},
		{"bad dependents", map[string]any{"reason": "x", "dependents": "drop"}, codeBadDependents},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, out := f.skip(t, 2, c.body)
			if status != http.StatusBadRequest || out["code"] != c.code {
				t.Errorf("got %d %v, want 400 %s", status, out, c.code)
			}
		})
	}
	if strings.Contains(f.docOf(t, 2), "Skipped") || f.decisions(t) != 0 {
		t.Error("a refused skip wrote something")
	}
}

func TestPhaseSkip_404OtherPlan(t *testing.T) {
	f := newSkipFixture(t)
	status, _ := f.postTo(t, f.url(f.taskID+1, f.ids[2], "skip"), map[string]any{"reason": "x"})
	if status != http.StatusNotFound {
		t.Errorf("status %d, want 404", status)
	}
}

func TestPhaseSkip_409PhaseRunning(t *testing.T) {
	f := newSkipFixture(t)
	if _, err := f.db.Exec(`UPDATE epic_phases SET run_state = 'running' WHERE id = ?`, f.ids[2]); err != nil {
		t.Fatal(err)
	}
	status, out := f.skip(t, 2, map[string]any{"reason": "not needed"})
	if status != http.StatusConflict || out["code"] != codePhaseRunning {
		t.Fatalf("got %d %v, want 409 phase-running", status, out)
	}
	// skip-too refuses a running dependent the same way.
	status, out = f.skip(t, 1, map[string]any{"reason": "not needed", "dependents": "skip-too"})
	if status != http.StatusConflict || out["code"] != codePhaseRunning {
		t.Fatalf("skip-too over a running dependent: %d %v, want 409 phase-running", status, out)
	}
	if f.decisions(t) != 0 || strings.Contains(f.docOf(t, 1), "Skipped") {
		t.Error("a refused skip wrote something")
	}
}

// D-5: a phase with dependents asks what happens to them.
func TestPhaseSkip_409DependentsRequired(t *testing.T) {
	f := newSkipFixture(t)
	status, out := f.skip(t, 0, map[string]any{"reason": "not needed"})
	if status != http.StatusConflict || out["code"] != codeDependentsRequired {
		t.Fatalf("got %d %v, want 409 dependents-required", status, out)
	}
	deps, _ := out["dependents"].([]any)
	if len(deps) != 1 {
		t.Fatalf("dependents = %v, want the one direct dependent", out["dependents"])
	}
	d, _ := deps[0].(map[string]any)
	if d["phaseId"] != float64(f.ids[1]) || d["seq"] != float64(2) || d["name"] != "Phase 2 — Line items" {
		t.Errorf("dependent = %v", d)
	}
	if f.decisions(t) != 0 {
		t.Error("the question wrote a row")
	}
}

// D-5 release: the dependent keeps its status and no longer waits on the skipped phase.
func TestPhaseSkip_ReleaseFreesTheDependent(t *testing.T) {
	f := newSkipFixture(t)
	// Control: before the skip, phase 2 waits on phase 1.
	if _, st := landingJSON(t, http.MethodGet, f.url(f.taskID, f.ids[1], "state"), ""); st["blocker"].(map[string]any)["code"] != "deps" {
		t.Fatalf("control: phase 2 state before the skip = %v, want deps", st)
	}
	status, out := f.skip(t, 0, map[string]any{"reason": "not needed", "dependents": "release"})
	if status != http.StatusOK {
		t.Fatalf("status %d, body %v", status, out)
	}
	if skipped, _ := out["skipped"].([]any); len(skipped) != 1 {
		t.Errorf("skipped = %v, want only the addressed phase", out["skipped"])
	}
	if !strings.Contains(f.docOf(t, 0), "dependents=release → skipped") {
		t.Errorf("release not recorded:\n%s", f.docOf(t, 0))
	}
	if strings.Contains(f.docOf(t, 1), "Skipped") {
		t.Error("release skipped the dependent")
	}
	resp, st := landingJSON(t, http.MethodGet, f.url(f.taskID, f.ids[1], "state"), "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("state: %d %v", resp.StatusCode, st)
	}
	b, _ := st["blocker"].(map[string]any)
	if b["code"] == "deps" {
		t.Errorf("released dependent still waits on its dependencies: %v", st)
	}
}

// D-5 skip-too: every dependent, transitively, is skipped in the same write.
func TestPhaseSkip_SkipTooSkipsTheChain(t *testing.T) {
	f := newSkipFixture(t)
	status, out := f.skip(t, 0, map[string]any{"reason": "not needed", "dependents": "skip-too"})
	if status != http.StatusOK {
		t.Fatalf("status %d, body %v", status, out)
	}
	if skipped, _ := out["skipped"].([]any); len(skipped) != 3 {
		t.Errorf("skipped = %v, want all three phases", out["skipped"])
	}
	for i := range 3 {
		if doc := f.docOf(t, i); !strings.Contains(doc, "Status: Skipped") || !strings.Contains(doc, "dependents=skip-too → skipped") {
			t.Errorf("phase %d not skipped:\n%s", i+1, doc)
		}
	}
	if n := f.decisions(t); n != 1 {
		t.Errorf("decision rows = %d, want one for the whole skip", n)
	}
}

func TestPhaseReopen_SkippedGoesBackToPending(t *testing.T) {
	f := newSkipFixture(t)
	if status, out := f.skip(t, 2, map[string]any{"reason": "not needed"}); status != http.StatusOK {
		t.Fatalf("skip: %d %v", status, out)
	}
	// The defect reopen's fields are not asked for: the reason is enough.
	if status, out := f.reopen(t, 2, map[string]any{"reason": " "}); status != http.StatusBadRequest || out["code"] != codeReasonRequired {
		t.Fatalf("blank reason: %d %v, want 400 reason-required", status, out)
	}
	status, out := f.reopen(t, 2, map[string]any{"reason": "needed after all"})
	if status != http.StatusOK {
		t.Fatalf("reopen: %d %v", status, out)
	}
	if code, _ := blockerOf(t, out); code == "skipped" {
		t.Errorf("state still skipped: %v", out["state"])
	}
	doc := f.docOf(t, 2)
	if !strings.Contains(doc, "Status: Pending") || !strings.Contains(doc, "(skip) — needed after all → reopened") {
		t.Errorf("doc not reopened:\n%s", doc)
	}
	var ds string
	if err := f.db.QueryRow(`SELECT doc_status FROM epic_phases WHERE id = ?`, f.ids[2]).Scan(&ds); err != nil {
		t.Fatal(err)
	}
	if ds != "pending" {
		t.Errorf("doc_status = %q, want pending", ds)
	}
	// Reopened, it is no longer skipped: a second reopen takes the defect path
	// and asks for its own fields.
	if status, _ := f.reopen(t, 2, map[string]any{"reason": "again"}); status != http.StatusBadRequest {
		t.Errorf("second reopen: %d, want the defect path's 400", status)
	}
}
