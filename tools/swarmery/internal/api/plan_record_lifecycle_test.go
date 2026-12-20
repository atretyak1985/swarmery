package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SC-21: pausing a plan the default branch holds rewrites its README
// **Status:** row in the overlay — the record — and leaves both the operator's
// checkout and the plan dir the daemon indexes (the mirror) untouched.
func TestPlanRecord_SC21_LifecycleOfAMergedPlanGoesToTheOverlay(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	var planDir string
	if err := w.db.QueryRow(`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`, task).Scan(&planDir); err != nil {
		t.Fatal(err)
	}

	if status, body := w.prDo(http.MethodPost, fmt.Sprintf("/api/epics/%d/lifecycle", task), map[string]any{"action": "pause"}); status != http.StatusOK {
		t.Fatalf("POST lifecycle pause = %d %v, want 200", status, body)
	}

	w.prCheckoutUntouched()
	if got := prCheckoutDoc(t, w, psMergedID, "README.md"); got != prReadme {
		t.Errorf("the checkout's README changed:\n%s", got)
	}
	if raw, err := os.ReadFile(filepath.Join(planDir, "README.md")); err != nil || string(raw) != prReadme {
		t.Errorf("the indexed plan dir's README = %q, %v; want it unchanged", raw, err)
	}
	raw, err := os.ReadFile(w.prOverlayFile(psMergedID, "README.md"))
	if err != nil {
		t.Fatalf("overlay README: %v", err)
	}
	if !strings.Contains(string(raw), "**Status:** paused") {
		t.Errorf("overlay README has no paused Status row:\n%s", raw)
	}
}
