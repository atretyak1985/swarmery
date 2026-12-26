package api

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// A specs/ plan whose folder was deleted from the checkout (a cleanup, a
// branch switch, a hand `rm -r`) keeps its tasks row: the scanner never
// deletes one. Archive is then the only way to take it off the Plans list, so
// it must work without the README it normally rewrites.
func TestEpicLifecycleArchivePlanWhoseDirIsGone(t *testing.T) {
	srv, db, taskID, planDir := specsLifecycleFixture(t)
	wsRoot := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(planDir))), "ws")
	rescan := func() {
		t.Helper()
		if _, err := wsingest.New(db, wsingest.Config{WorkspaceRoot: wsRoot}).Scan(); err != nil {
			t.Fatalf("rescan: %v", err)
		}
	}

	if err := os.RemoveAll(planDir); err != nil {
		t.Fatal(err)
	}
	rescan()
	if got := epicStatus(t, srv.URL, taskID); got != "active" {
		t.Fatalf("status of a plan whose dir is gone = %q, want it still listed as active", got)
	}

	// Pause has nothing to write to: a refusal the operator can read, not a 500.
	if code, _ := postLifecycle(t, srv.URL, taskID, "pause"); code != http.StatusConflict {
		t.Errorf("pause with the plan dir gone = %d, want 409", code)
	}

	code, derived := postLifecycle(t, srv.URL, taskID, "archive")
	if code != http.StatusOK || derived != "archived" {
		t.Fatalf("archive with the plan dir gone = %d %q, want 200 archived", code, derived)
	}
	if _, err := os.Stat(planDir); !os.IsNotExist(err) {
		t.Errorf("archive recreated the plan dir (err=%v); it must write no file", err)
	}
	var archivedAt sql.NullString
	if err := db.QueryRow(`SELECT archived_at FROM tasks WHERE id = ?`, taskID).Scan(&archivedAt); err != nil {
		t.Fatal(err)
	}
	if !archivedAt.Valid {
		t.Errorf("tasks.archived_at is NULL after archive")
	}

	rescan()
	if got := epicStatus(t, srv.URL, taskID); got != "archived" {
		t.Errorf("status after archive + rescan = %q, want archived", got)
	}

	// Restore needs the README back: there is no file to set to active.
	if code, _ := postLifecycle(t, srv.URL, taskID, "restore"); code != http.StatusConflict {
		t.Errorf("restore with the plan dir gone = %d, want 409", code)
	}
	if got := epicStatus(t, srv.URL, taskID); got != "archived" {
		t.Errorf("status after a refused restore = %q, want archived", got)
	}
}
