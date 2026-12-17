package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// SC-11: when an indexed specs/ plan's home no longer resolves (the checkout
// lost its .git, plansRepo broke), every lifecycle action is refused and
// nothing is written: no README is created in specs/ itself, the plan README
// is untouched, nothing moves, and the tasks row keeps its state.
func TestEpicLifecycleSpecsPlanBrokenHomeWritesNothing_SC11(t *testing.T) {
	for _, action := range []string{"pause", "resume", "archive"} {
		t.Run(action, func(t *testing.T) {
			srv, db, taskID, planDir := specsLifecycleFixture(t)
			specsDir := filepath.Dir(planDir)
			if err := os.RemoveAll(filepath.Join(filepath.Dir(specsDir), ".git")); err != nil {
				t.Fatal(err)
			}

			code, _ := postLifecycle(t, srv.URL, taskID, action)
			if code == http.StatusOK {
				t.Errorf("%s on a specs plan with no plans home = 200, want a refusal", action)
			}
			if _, err := os.Stat(filepath.Join(specsDir, "README.md")); !os.IsNotExist(err) {
				t.Errorf("%s created specs/README.md (err=%v)", action, err)
			}
			if _, err := os.Stat(filepath.Join(specsDir, ".backups")); !os.IsNotExist(err) {
				t.Errorf("%s created specs/.backups (err=%v)", action, err)
			}
			raw, err := os.ReadFile(filepath.Join(planDir, "README.md"))
			if err != nil {
				t.Fatalf("plan README gone: %v", err)
			}
			if string(raw) != specsLifecycleReadme {
				t.Errorf("%s rewrote the plan README:\n%s", action, raw)
			}
			var status string
			var archived bool
			if err := db.QueryRow(`SELECT status, archived_at IS NOT NULL FROM tasks WHERE id = ?`, taskID).
				Scan(&status, &archived); err != nil {
				t.Fatal(err)
			}
			if status != "running" || archived {
				t.Errorf("tasks row after refused %s = %s/%v, want running/false", action, status, archived)
			}
		})
	}
}

// The workspace-layout branch never writes outside a workspace zone: a plan
// dir that is neither a resolvable specs plan nor a <zone>/YYYY/MM/DD/<slug>/plan
// dir is refused before any README is touched.
func TestEpicLifecycleOutsideZoneLayoutWritesNothing(t *testing.T) {
	srv, db, taskID, planDir := specsLifecycleFixture(t)
	// Re-point the plan artifact at a plain dir/plan layout outside any zone.
	stray := filepath.Join(t.TempDir(), "stray")
	if err := os.MkdirAll(filepath.Join(stray, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE task_artifacts SET path = ? WHERE task_id = ? AND kind = 'plan'`,
		filepath.Join(stray, "plan"), taskID); err != nil {
		t.Fatal(err)
	}
	_ = planDir

	if code, _ := postLifecycle(t, srv.URL, taskID, "pause"); code == http.StatusOK {
		t.Errorf("pause outside a zone layout = 200, want a refusal")
	}
	if _, err := os.Stat(filepath.Join(stray, "README.md")); !os.IsNotExist(err) {
		t.Errorf("pause created %s/README.md (err=%v)", stray, err)
	}
}
