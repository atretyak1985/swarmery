package phaserun

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// ── the auto-[LAND] pass (decision D-4, SC-6) ──

func TestAutoLandCandidates(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want []int // 0-based lines it would mark
	}{
		{"only a PR criterion open", "# P\n\n- [x] a\n- [ ] PR відкрито в main\n", []int{3}},
		{"two landing criteria", "# P\n\n- [x] a\n- [ ] push the branch\n- [ ] open the PR\n", []int{3, 4}},
		{"marked [LAND] already open is not re-marked", "# P\n\n- [x] a\n- [ ] [LAND] PR merged\n- [ ] gh pr create\n", []int{4}},
		{"mixed: landing + ordinary", "# P\n\n- [ ] PR відкрито в main\n- [ ] b\n", nil},
		{"manual wording", "# P\n\n- [ ] merge and check production\n", nil},
		{"screenshot veto", "# P\n\n- [ ] PR description includes screenshots\n", nil},
		{"veto past the label cap", "# P\n\n- [ ] PR " + strings.Repeat("x", 300) + " with screenshots\n", nil},
		{"nothing open", "# P\n\n- [x] a\n- [x] PR merged\n", nil},
		{"only classed criteria open", "# P\n\n- [x] a\n- [ ] [MANUAL] check prod\n", nil},
		{"fenced template is not a criterion", "# P\n\n- [x] a\n```\n- [ ] b\n```\n- [ ] push\n", []int{6}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []int
			for _, cr := range autoLandCandidates(c.doc) {
				got = append(got, cr.Line)
			}
			if len(got) != len(c.want) {
				t.Fatalf("lines = %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("lines = %v, want %v", got, c.want)
				}
			}
		})
	}
}

func readDoc(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestSettle_AutoLand_BlockedOnPR: the shape seen 23 times — the run did
// everything, then blocked on "PR відкрито в main", which it may not do. It ends
// `done`, the line is marked [LAND], and an (auto) D-n records why.
func TestSettle_AutoLand_BlockedOnPR(t *testing.T) {
	db, taskID, p1, _ := fixture(t)
	doc := phaseDocPath(t, db, p1)

	r := &stubRunner{}
	r.runFn = func(spec RunSpec) (*Run, error) {
		mustWriteDoc(t, doc, "# Phase 1 — Schema\n\n- [x] a\n- [ ] PR відкрито в main\n\n## Completion Report\n\nDone.\n")
		seedTranscript(t, db, spec.SessionUUID, "All code is in.\n\nPHASE BLOCKED: I am not allowed to open the PR")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}

	state, _, _, runErr := phaseRow(t, db, p1)
	if state != "done" {
		t.Errorf("run_state = %q, want done", state)
	}
	if runErr.String != "1 [LAND] criteria left for landing" {
		t.Errorf("run_error = %q, want the [LAND] detail that reads ready-to-land", runErr.String)
	}
	got := readDoc(t, doc)
	if !strings.Contains(got, "\n- [ ] [LAND] PR відкрито в main\n") {
		t.Errorf("criterion not marked [LAND]:\n%s", got)
	}
	ds, err := store.ListTaskDecisions(db, taskID)
	if err != nil || len(ds) != 1 {
		t.Fatalf("decisions = %+v, %v; want one", ds, err)
	}
	d := ds[0]
	if d.Status != store.DecisionDecided || d.HoldsWork() || d.PhaseID == nil || *d.PhaseID != p1 {
		t.Errorf("decision = %+v, want decided, not holding, on phase %d", d, p1)
	}
	line := "- **" + d.DecisionID + "** (auto: land) — PR відкрито в main → marked [LAND]"
	if !strings.Contains(got, "## Decisions\n\n"+line+"\n") {
		t.Errorf("doc lacks the (auto) decision line %q:\n%s", line, got)
	}
	// The section lands before the Completion Report, which stays last.
	if strings.Index(got, "## Decisions") > strings.Index(got, "## Completion Report") {
		t.Errorf("## Decisions written after the Completion Report:\n%s", got)
	}
	// Settled done: no stop decision, no continuation, and the timeline says why.
	if n := r.specCount(); n != 1 {
		t.Errorf("spawned %d times, want 1 — a blocked run is never continued", n)
	}
	k := runEventKinds(t, db, p1)
	if len(k) != 2 || k[0] != runcore.EventBlocked || k[1] != runcore.EventDone {
		t.Errorf("run events = %v, want [blocked done]", k)
	}
}

// TestSettle_AutoLand_Partial: no blocked line, two continuations that change
// nothing, so the loop ends `partial` — the pass applies to that ending too.
func TestSettle_AutoLand_Partial(t *testing.T) {
	db, _, p1, _ := fixture(t)
	doc := phaseDocPath(t, db, p1)

	r := &stubRunner{}
	r.runFn = func(spec RunSpec) (*Run, error) {
		mustWriteDoc(t, doc, "# Phase 1 — Schema\n\n- [x] a\n- [ ] push the branch and open the PR\n")
		seedTranscript(t, db, spec.SessionUUID, "Everything but the push is done.")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if state, _, _, _ := phaseRow(t, db, p1); state != "done" {
		t.Errorf("run_state = %q, want done", state)
	}
	if got := readDoc(t, doc); !strings.Contains(got, "- [ ] [LAND] push the branch and open the PR") ||
		!strings.Contains(got, "(auto: land)") {
		t.Errorf("doc not auto-marked:\n%s", got)
	}
}

// TestSettle_AutoLand_MixedLeftAlone: one landing-worded and one ordinary open
// criterion — the run left real work, so the doc is not touched and the run
// stays blocked.
func TestSettle_AutoLand_MixedLeftAlone(t *testing.T) {
	db, taskID, p1, _ := fixture(t)
	doc := phaseDocPath(t, db, p1)
	const body = "# Phase 1 — Schema\n\n- [ ] PR відкрито в main\n- [ ] b\n"

	r := &stubRunner{}
	r.runFn = func(spec RunSpec) (*Run, error) {
		mustWriteDoc(t, doc, body)
		seedTranscript(t, db, spec.SessionUUID, "PHASE BLOCKED: the table does not exist")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	state, _, _, runErr := phaseRow(t, db, p1)
	if state != "blocked" || runErr.String != "the table does not exist" {
		t.Errorf("run = %q / %q, want blocked with its own reason", state, runErr.String)
	}
	if got := readDoc(t, doc); got != body {
		t.Errorf("doc changed:\n%s", got)
	}
	assertOnlyStopDecision(t, db, taskID)
}

// TestSettle_AutoLand_VetoLeftAlone: "PR description includes screenshots" says
// PR, but a person takes and judges screenshots — never auto-marked.
func TestSettle_AutoLand_VetoLeftAlone(t *testing.T) {
	db, _, p1, _ := fixture(t)
	doc := phaseDocPath(t, db, p1)
	const body = "# Phase 1 — Schema\n\n- [x] a\n- [ ] PR description includes screenshots\n"

	r := &stubRunner{}
	r.runFn = func(spec RunSpec) (*Run, error) {
		mustWriteDoc(t, doc, body)
		seedTranscript(t, db, spec.SessionUUID, "PHASE BLOCKED: I cannot open the PR")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if state, _, _, _ := phaseRow(t, db, p1); state != "blocked" {
		t.Errorf("run_state = %q, want blocked", state)
	}
	if got := readDoc(t, doc); got != body {
		t.Errorf("doc changed:\n%s", got)
	}
}

// TestSettle_AutoLand_StopBlockWins (review R1-1): the doc qualifies — the only
// open criterion is "PR відкрито в main" — but the executor ended with a
// `kind: stop` block. That is the agent's question to the operator; the pass
// must leave the run blocked, the doc untouched, and stopStage must raise the
// stop decision.
func TestSettle_AutoLand_StopBlockWins(t *testing.T) {
	s, r, _, taskID, p1, doc := stopService(t)
	const body = "# Phase 1 — Schema\n\n- [x] a\n- [ ] PR відкрито в main\n\n## Completion Report\n"

	r.mu.Lock()
	r.runFn = func(spec RunSpec) (*Run, error) {
		mustWriteDoc(t, doc, body)
		seedTranscript(t, s.DB, spec.SessionUUID, stopOutput(protectedPathStop))
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	r.mu.Unlock()
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	state, _, _, runErr := phaseRow(t, s.DB, p1)
	if state != "blocked" || runErr.String != "protected-path" {
		t.Errorf("run = %q / %q, want blocked / protected-path", state, runErr.String)
	}
	if got := readDoc(t, doc); got != body {
		t.Errorf("doc changed:\n%s", got)
	}
	ds, err := store.ListTaskDecisions(s.DB, taskID)
	if err != nil || len(ds) != 1 {
		t.Fatalf("decisions = %+v, %v; want the one stop decision", ds, err)
	}
	if d := ds[0]; d.Source != store.DecisionSourceStop || d.Status != store.DecisionUndecided || d.Question != stopReason {
		t.Errorf("decision = %+v, want the undecided stop decision", d)
	}
}

// TestSettle_AutoLand_RefusalWins: a safeguard refusal outranks any tick count
// (runcore.ClassifyRunEnd), so the pass does not settle a refused run done.
func TestSettle_AutoLand_RefusalWins(t *testing.T) {
	db, taskID, p1, _ := fixture(t)
	doc := phaseDocPath(t, db, p1)
	const body = "# Phase 1 — Schema\n\n- [x] a\n- [ ] PR відкрито в main\n"

	r := &stubRunner{}
	r.runFn = func(spec RunSpec) (*Run, error) {
		mustWriteDoc(t, doc, body)
		seedTranscript(t, db, spec.SessionUUID, "Working on it.")
		if _, err := db.Exec(`UPDATE turns SET stop_reason='refusal'
			WHERE session_id=(SELECT id FROM sessions WHERE session_uuid=?)`, spec.SessionUUID); err != nil {
			t.Fatalf("stop_reason: %v", err)
		}
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	state, _, _, runErr := phaseRow(t, db, p1)
	if state != "blocked" || !strings.HasPrefix(runErr.String, "safeguard refusal") {
		t.Errorf("run = %q / %q, want blocked on the refusal", state, runErr.String)
	}
	if got := readDoc(t, doc); got != body {
		t.Errorf("doc changed:\n%s", got)
	}
	assertOnlyStopDecision(t, db, taskID)
}

// assertOnlyStopDecision: the auto-[LAND] pass left the run alone, so no
// decided `(auto: land)` D-n exists; the block itself is still raised as the one
// undecided stop decision (phase-block-resolution phase 2: every block is a
// decision).
func assertOnlyStopDecision(t *testing.T, db *sql.DB, taskID int64) {
	t.Helper()
	ds, err := store.ListTaskDecisions(db, taskID)
	if err != nil || len(ds) != 1 {
		t.Fatalf("decisions = %+v, %v; want exactly the stop decision", ds, err)
	}
	if d := ds[0]; d.Source != store.DecisionSourceStop || d.Status != store.DecisionUndecided {
		t.Errorf("decision = %+v, want an undecided stop decision, no auto-[LAND]", d)
	}
}
