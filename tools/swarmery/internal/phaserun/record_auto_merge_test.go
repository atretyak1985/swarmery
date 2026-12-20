package phaserun

// SC-6 (plan 099): a merge the landing poller makes on an autopilot plan appends
// an `(auto: merge)` decision line to the phase doc. RecordAutoMerge writes it
// as a decided D-n under the doc's `## Decisions` — and takes the minted row back
// out when the doc cannot be written, so no D-n exists that the doc never names.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// autoMergeHead is the head commit the gates judged and the merge was pinned to.
const autoMergeHead = "9f2c4e1a7b3d5f6081a2b3c4d5e6f708192a3b4c"

// autoMergeDoc is a phase doc whose executable criteria are done and whose
// [LAND] criterion waits for the merge.
const autoMergeDoc = "# Phase 1 — Schema\n\n- [x] a\n- [x] b\n- [ ] [LAND] phase PR merged into main\n\n## Completion Report\n\nShipped.\n"

// autoMergeFixture is fixture with phase 1 on an autopilot plan, its PR open
// and its doc as autoMergeDoc.
func autoMergeFixture(t *testing.T) (s *Service, taskID, p1 int64, doc string) {
	t.Helper()
	db, taskID, p1, _ := fixture(t)
	doc = phaseDocPath(t, db, p1)
	mustWriteDoc(t, doc, autoMergeDoc)
	mustExec(t, db, `UPDATE epic_phases SET run_state = 'done', run_branch = ?, landing_state = 'pr_open',
		pr_provider = 'github', pr_number = 42, pr_url = 'https://github.com/acme/widgets/pull/42' WHERE id = ?`,
		"swarm/phase-"+strconv.FormatInt(p1, 10), p1)
	if err := store.SetPlanAutopilot(db, taskID, true, testEpoch); err != nil {
		t.Fatal(err)
	}
	return newTestService(db, &stubRunner{}, &stubWt{}), taskID, p1, doc
}

func TestRecordAutoMerge(t *testing.T) {
	// SC-6: the merge is recorded as one decided D-n of the phase, named by one
	// `(auto: merge)` line under the doc's `## Decisions` that carries the head
	// SHA the merge was pinned to.
	t.Run("writes one (auto: merge) decision line with the head SHA", func(t *testing.T) {
		s, taskID, p1, doc := autoMergeFixture(t)

		if err := s.RecordAutoMerge(p1, autoMergeHead); err != nil {
			t.Fatalf("RecordAutoMerge: %v", err)
		}

		ds := phaseDecisions(t, s.DB, taskID, p1)
		if len(ds) != 1 {
			t.Fatalf("decisions on the phase = %+v, want exactly one", ds)
		}
		d := ds[0]
		if d.Status != store.DecisionDecided {
			t.Errorf("decision %s status = %s, want decided — the merge already happened", d.DecisionID, d.Status)
		}
		if d.HoldsWork() {
			t.Errorf("decision %s holds the phase's work, want a record that holds nothing", d.DecisionID)
		}

		got := readDoc(t, doc)
		var autoLines []string
		for _, line := range strings.Split(got, "\n") {
			if strings.Contains(line, "(auto: merge)") {
				autoLines = append(autoLines, line)
			}
		}
		if len(autoLines) != 1 {
			t.Fatalf("doc has %d `(auto: merge)` lines, want 1:\n%s", len(autoLines), got)
		}
		line := autoLines[0]
		if !strings.Contains(line, autoMergeHead) {
			t.Errorf("decision line %q does not carry the head SHA %s", line, autoMergeHead)
		}
		if !strings.Contains(line, "**"+d.DecisionID+"**") {
			t.Errorf("decision line %q does not name the recorded decision %s", line, d.DecisionID)
		}
		sec := strings.Index(got, "## Decisions")
		at := strings.Index(got, line)
		report := strings.Index(got, "## Completion Report")
		if sec < 0 || at < sec {
			t.Errorf("the `(auto: merge)` line is not under `## Decisions`:\n%s", got)
		}
		if report >= 0 && at > report {
			t.Errorf("the `(auto: merge)` line was written after the Completion Report, which stays last:\n%s", got)
		}
		if !strings.Contains(got, "- [x] a\n- [x] b\n- [ ] [LAND] phase PR merged into main\n") {
			t.Errorf("recording the merge changed the criteria:\n%s", got)
		}
	})

	// SC-6: a doc that cannot be written takes the minted decision row back out
	// — no D-n exists that the doc never names — and the failure is returned.
	t.Run("a failed doc write deletes the minted decision row", func(t *testing.T) {
		s, taskID, p1, doc := autoMergeFixture(t)
		dir := filepath.Dir(doc)
		if err := os.Chmod(doc, 0o444); err != nil {
			t.Fatalf("make the phase doc read-only: %v", err)
		}
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatalf("make the plan dir read-only: %v", err)
		}
		t.Cleanup(func() {
			_ = os.Chmod(dir, 0o755)
			_ = os.Chmod(doc, 0o644)
		})
		if err := os.WriteFile(filepath.Join(dir, ".write-probe"), []byte("x"), 0o644); err == nil {
			t.Fatal("this test needs a plan dir the test user cannot write to; the read-only dir accepted a write (running as root?)")
		}

		if err := s.RecordAutoMerge(p1, autoMergeHead); err == nil {
			t.Fatal("RecordAutoMerge succeeded although the phase doc could not be written")
		}
		if ds := phaseDecisions(t, s.DB, taskID, p1); len(ds) != 0 {
			t.Fatalf("decisions on the phase = %+v, want none — the minted row must be deleted when the doc write fails", ds)
		}
		if got := readDoc(t, doc); got != autoMergeDoc {
			t.Errorf("the doc changed although its write failed:\n%s", got)
		}
	})
}
