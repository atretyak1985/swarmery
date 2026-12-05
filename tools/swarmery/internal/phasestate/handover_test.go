package phasestate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// SC-2: once the operator answers a criterion-impossible stop hand-over, the
// phase is no longer held by a decision. Its state, derived from the facts as the
// next rescan leaves them, is not-pushed (nothing executable left, a [LAND]
// open), manual-open (only hand checks left) or not-started (other executable
// criteria still need a run) — never decision-open.
func TestHandOverLeavesNoDecisionOpen(t *testing.T) {
	const doc = "# Phase 1 — Callbacks\nStatus: In progress\n\n## Acceptance Criteria\n\n" +
		"- [x] parser lands\n" +
		"- [ ] `go vet ./...` is clean\n" +
		"- [ ] check the production console by hand\n" +
		"%LAND%" +
		"\n## Completion Report\n"
	for _, c := range []struct {
		name     string
		land     string
		criteria []string
		want     string
	}{
		{"every open criterion handed, a LAND left", "- [ ] [LAND] PR merged\n",
			[]string{"`go vet ./...` is clean", "check the production console by hand"}, CodeNotPushed},
		{"every open criterion handed, nothing to land", "",
			[]string{"`go vet ./...` is clean", "check the production console by hand"}, CodeManualOpen},
		{"one executable criterion still open", "- [ ] [LAND] PR merged\n",
			[]string{"check the production console by hand"}, CodeNotStarted},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, "/repo")
			body := strings.Replace(doc, "%LAND%", c.land, 1)
			docPath := filepath.Join(t.TempDir(), "phase-1-callbacks.md")
			if err := os.WriteFile(docPath, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			id := f.phase(t, 1, "[]", 0, 0)
			mustExec(t, f.db, `UPDATE epic_phases SET doc_path = ? WHERE id = ?`, docPath, id)
			rescan(t, f, id, docPath)
			f.ran(t, id, "blocked", "")

			payload := &phaserun.StopPayload{
				Trigger: mdfence.StopTriggerCriterionImpossible, Reason: "needs a console",
				Options:  []mdfence.StopOption{{ID: "wait", Label: "Wait"}, {ID: "drop", Label: "Drop"}},
				Criteria: c.criteria,
			}
			raw, err := json.Marshal(map[string]any{"stop": payload})
			if err != nil {
				t.Fatal(err)
			}
			guard := string(raw)
			mustExec(t, f.db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status,
				option_ids_json, phase_id, created_at, guard_json)
				VALUES (?, 'D-1', 1, 'stop', 'needs a console', 'undecided', '["wait","drop","hand-over","split-off"]', ?, '2026-12-01T10:30:00Z', ?)`,
				f.taskID, id, guard)

			before, err := LoadFacts(f.db, id)
			if err != nil {
				t.Fatal(err)
			}
			if st := Derive(before); st.Blocker.Code != CodeDecisionOpen {
				t.Fatalf("premise: blocker %q, want decision-open", st.Blocker.Code)
			}

			if _, err := phaserun.AnswerGuardDecision(f.db, f.taskID, id, "D-1",
				phaserun.GuardAnswer{Option: mdfence.StopOptionHandOver}, time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)); err != nil {
				t.Fatal(err)
			}
			rescan(t, f, id, docPath)
			after, err := LoadFacts(f.db, id)
			if err != nil {
				t.Fatal(err)
			}
			if after.Decision != nil {
				t.Fatalf("decision still holds the phase: %+v", after.Decision)
			}
			st := Derive(after)
			if st.Blocker.Code == CodeDecisionOpen || st.Blocker.Code != c.want {
				t.Fatalf("blocker %q (next %+v), want %q", st.Blocker.Code, st.Next, c.want)
			}
		})
	}
}

// rescan folds the doc's counts into the phase row, as the workspace watcher's
// next scan does.
func rescan(t *testing.T, f *fixture, id int64, docPath string) {
	t.Helper()
	b, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	cc := wsingest.CountCriteria(string(b))
	mustExec(t, f.db, `UPDATE epic_phases SET checkboxes_total = ?, checkboxes_done = ?, criteria_land_open = ?,
		criteria_manual_open = ? WHERE id = ?`, cc.Total, cc.Done, cc.LandOpen, cc.ManualOpen, id)
}
