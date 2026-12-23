package runcore

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// A cancelled request ends the read transaction the timelines are read in. That
// is the reader leaving, not a database failure, so nothing is logged; a real
// failure still is.
func TestRunEventsFromLogsFailuresOnly(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	ctx, cancel := context.WithCancel(context.Background())
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if got := RunEventsFrom(tx, "phaserun", 7); got != nil {
		t.Errorf("RunEventsFrom on an ended transaction = %v, want nil", got)
	}
	tx.Rollback() //nolint:errcheck // already ended by the cancel
	if got := RunEventsFrom(tx, "phaserun", 7); got != nil {
		t.Errorf("RunEventsFrom on a rolled-back transaction = %v, want nil", got)
	}
	if logs.Len() != 0 {
		t.Errorf("logged a cancelled read as an error:\n%s", logs.String())
	}

	if _, err := db.Exec(`DROP TABLE run_events`); err != nil {
		t.Fatal(err)
	}
	RunEventsFrom(db, "phaserun", 7)
	if !strings.Contains(logs.String(), "run events for phaserun subject=7") {
		t.Errorf("a real read failure was not logged: %q", logs.String())
	}
}
