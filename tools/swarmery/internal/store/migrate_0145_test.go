package store_test

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// TestMigrate0145HandoverCause: review_findings.type admits `spec` on top of the
// five lenses (and still refuses anything else, keeping its indexes), and
// review_handovers records a handover's cause within spec|executor|incomplete.
func TestMigrate0145HandoverCause(t *testing.T) {
	db, err := store.Open(t.TempDir() + "/m145.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ins := func(id, typ string) error {
		_, err := db.Exec(`INSERT INTO review_findings
			(workspace_task_id, doc_path, round, finding_id, type, source, created_at)
			VALUES (1, '/p/phase-1.md', '1', ?, ?, 'daemon', '2026-12-09T00:00:00Z')`, id, typ)
		return err
	}
	if err := ins("R1-1", "spec"); err != nil {
		t.Errorf("type 'spec' refused: %v", err)
	}
	if err := ins("R1-2", "correctness"); err != nil {
		t.Errorf("type 'correctness' refused: %v", err)
	}
	if err := ins("R1-3", "style"); err == nil {
		t.Error("type 'style' was accepted; the CHECK allows only the five lenses and spec")
	}
	if err := ins("R1-2", "quality"); err == nil {
		t.Error("a second (doc_path, round, finding_id) was accepted; want the unique key to refuse it")
	}
	for _, idx := range []string{"idx_review_findings_task", "idx_review_findings_type"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name=?`, idx).Scan(&n); err != nil || n != 1 {
			t.Errorf("index %s present = %d, %v; the rebuild must keep it", idx, n, err)
		}
	}

	hand := func(cause string) error {
		_, err := db.Exec(`INSERT INTO review_handovers (workspace_task_id, phase_id, round, cause, reason, created_at)
			VALUES (1, 2, 1, ?, 'why', '2026-12-09T00:00:00Z')`, cause)
		return err
	}
	for _, c := range []string{"spec", "executor", "incomplete"} {
		if err := hand(c); err != nil {
			t.Errorf("cause %q refused: %v", c, err)
		}
	}
	if err := hand("operator"); err == nil {
		t.Error("cause 'operator' was accepted; the CHECK allows spec|executor|incomplete")
	}
}
