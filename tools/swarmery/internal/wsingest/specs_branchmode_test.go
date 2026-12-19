package wsingest

// SC-17: with SWARMERY_PLAN_BRANCH_MODE on, a merged specs/ plan is read from
// the mirror of the default branch, not from whatever the operator's checkout
// has checked out — and the move from one source to the other keeps every
// phase row (and the state the daemon wrote on it), because the stored paths
// follow the plan instead of the scan filing its phases afresh.

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func bmGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s (in %s): %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// branchModeProject is a checkout (projRoot of specsFixture) of a bare origin
// whose main holds specs/001-demo.
func branchModeProject(t *testing.T) (wsRoot, projRoot string) {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv("GIT_AUTHOR_NAME", "Scan Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "scan@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "Scan Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "scan@example.test")

	wsRoot, projRoot = specsFixture(t)
	if err := os.Remove(projRoot); err != nil {
		t.Fatal(err)
	}
	base := filepath.Dir(projRoot)
	seed := filepath.Join(base, "seed")
	bmGit(t, base, "init", "-q", "-b", "main", seed)
	specsWrite(t, filepath.Join(seed, "specs", "001-demo", "README.md"), specsPlanReadme("Demo plan", "2026-07-20", "active"))
	specsWrite(t, filepath.Join(seed, "specs", "001-demo", "phase-1-demo.md"), specsPhaseDoc)
	bmGit(t, seed, "add", "-A")
	bmGit(t, seed, "commit", "-q", "-m", "seed")
	origin := filepath.Join(base, "origin.git")
	bmGit(t, base, "init", "-q", "--bare", "-b", "main", origin)
	bmGit(t, seed, "push", "-q", origin, "main")
	bmGit(t, base, "clone", "-q", origin, projRoot)
	return wsRoot, projRoot
}

func bmPlanPath(t *testing.T, db *sql.DB, externalID string) string {
	t.Helper()
	var p string
	if err := db.QueryRow(`SELECT a.path FROM task_artifacts a JOIN tasks t ON t.id = a.task_id
		WHERE t.external_id = ? AND a.kind = 'plan'`, externalID).Scan(&p); err != nil {
		t.Fatalf("plan path of %s: %v", externalID, err)
	}
	return p
}

type bmPhase struct {
	id       int64
	docPath  string
	runState string
}

func bmPhases(t *testing.T, db *sql.DB, externalID string) []bmPhase {
	t.Helper()
	rows, err := db.Query(`SELECT e.id, e.doc_path, COALESCE(e.run_state, '') FROM epic_phases e
		JOIN tasks t ON t.id = e.workspace_task_id WHERE t.external_id = ? ORDER BY e.seq`, externalID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []bmPhase
	for rows.Next() {
		var p bmPhase
		if err := rows.Scan(&p.id, &p.docPath, &p.runState); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func TestSC17_BranchModeReadsMergedPlanFromTheMirrorAndKeepsPhaseState(t *testing.T) {
	wsRoot, projRoot := branchModeProject(t)
	db := testDB(t)

	// Setting off: the checkout is the source, as it always was.
	t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "0")
	specsScan(t, db, wsRoot)
	checkoutDir := filepath.Join(projRoot, "specs", "001-demo")
	if got := bmPlanPath(t, db, "001-demo"); got != checkoutDir {
		t.Fatalf("plan path with the setting off = %s, want the checkout's %s", got, checkoutDir)
	}
	before := bmPhases(t, db, "001-demo")
	if len(before) != 1 {
		t.Fatalf("phases = %+v, want one", before)
	}
	mustExec(t, db, `UPDATE epic_phases SET run_state = 'done' WHERE id = ?`, before[0].id)

	// Setting on: the plan is merged, so it is read from the mirror, and its
	// phase row moved with it.
	t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "1")
	specsScan(t, db, wsRoot)
	mirrored := bmPlanPath(t, db, "001-demo")
	if mirrored == checkoutDir || !strings.Contains(mirrored, filepath.Join(".swarmery", "mirrors")) {
		t.Fatalf("plan path with the setting on = %s, want a dir under the mirror", mirrored)
	}
	after := bmPhases(t, db, "001-demo")
	if len(after) != 1 || after[0].id != before[0].id {
		t.Fatalf("phases after the move = %+v, want the same row %d", after, before[0].id)
	}
	if after[0].runState != "done" || !strings.HasPrefix(after[0].docPath, mirrored+string(filepath.Separator)) {
		t.Errorf("moved phase = %+v, want run_state done and its doc under %s", after[0], mirrored)
	}

	// A feature branch in the checkout that drops the plan does not take it
	// away: the mirror still holds the default branch.
	bmGit(t, projRoot, "checkout", "-q", "-b", "feature/drop")
	bmGit(t, projRoot, "rm", "-q", "-r", "specs/001-demo")
	bmGit(t, projRoot, "commit", "-q", "-m", "drop")
	specsScan(t, db, wsRoot)
	if got := bmPlanPath(t, db, "001-demo"); got != mirrored {
		t.Errorf("plan path after the checkout dropped it = %s, want the mirror's %s", got, mirrored)
	}

	// Setting off again, back on main: back to the checkout, the row kept.
	bmGit(t, projRoot, "checkout", "-q", "main")
	t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "0")
	specsScan(t, db, wsRoot)
	if got := bmPlanPath(t, db, "001-demo"); got != checkoutDir {
		t.Errorf("plan path with the setting off again = %s, want %s", got, checkoutDir)
	}
	if back := bmPhases(t, db, "001-demo"); len(back) != 1 || back[0].id != before[0].id || back[0].runState != "done" {
		t.Errorf("phases back in the checkout = %+v, want row %d with run_state done", back, before[0].id)
	}
}
