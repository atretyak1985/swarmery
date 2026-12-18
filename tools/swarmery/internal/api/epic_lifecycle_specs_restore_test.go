package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

func specsReadmeStatusLine(t *testing.T, planDir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(planDir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "**Status:**") {
			return line
		}
	}
	t.Fatalf("no **Status:** row in README:\n%s", raw)
	return ""
}

// SC-11: restoring an archived specs/ plan writes "active" back and the folder
// still never moved; the README is byte-identical to the original.
func TestEpicLifecycleRestoreSpecsPlan_SC11(t *testing.T) {
	srv, _, taskID, planDir := specsLifecycleFixture(t)

	if code, _ := postLifecycle(t, srv.URL, taskID, "archive"); code != http.StatusOK {
		t.Fatalf("archive = %d", code)
	}
	code, derived := postLifecycle(t, srv.URL, taskID, "restore")
	if code != http.StatusOK || derived != "active" {
		t.Fatalf("restore = %d %q, want 200 active", code, derived)
	}
	if got := specsReadmeStatusLine(t, planDir); got != "**Status:** active" {
		t.Errorf("Status row after restore = %q, want **Status:** active", got)
	}
	raw, err := os.ReadFile(filepath.Join(planDir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != specsLifecycleReadme {
		t.Errorf("README after archive+restore differs from the original:\n%s", raw)
	}
	// The backup of each rewrite sits beside the README.
	if _, err := os.Stat(filepath.Join(planDir, ".backups")); err != nil {
		t.Errorf("no .backups beside the rewritten README: %v", err)
	}
}

// Pause on a specs/ plan writes "paused" to the row, and a rescan keeps the
// plan paused instead of reading it back as running.
func TestEpicLifecyclePauseSpecsPlanSurvivesRescan_SC11(t *testing.T) {
	srv, db, taskID, planDir := specsLifecycleFixture(t)

	code, derived := postLifecycle(t, srv.URL, taskID, "pause")
	if code != http.StatusOK || derived != "paused" {
		t.Fatalf("pause = %d %q, want 200 paused", code, derived)
	}
	if got := specsReadmeStatusLine(t, planDir); got != "**Status:** paused" {
		t.Errorf("Status row after pause = %q", got)
	}
	wsRoot := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(planDir))), "ws")
	if _, err := wsingest.New(db, wsingest.Config{WorkspaceRoot: wsRoot}).Scan(); err != nil {
		t.Fatalf("rescan: %v", err)
	}
	if got := epicStatus(t, srv.URL, taskID); got != "paused" {
		t.Errorf("after pause + rescan = %q, want paused", got)
	}
	if code, derived := postLifecycle(t, srv.URL, taskID, "resume"); code != http.StatusOK || derived != "active" {
		t.Errorf("resume = %d %q, want 200 active", code, derived)
	}
}
