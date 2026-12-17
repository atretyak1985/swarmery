package wsingest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The specs/ dir and each plan dir in it are on the watch list, so a new
// plan dir or a ticked phase doc reaches the index without the periodic tick.
func TestSpecsScan_SC11_WatchListCoversSpecsDirs(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	sc := New(db, Config{WorkspaceRoot: wsRoot})
	if _, err := sc.Scan(); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		filepath.Join(projRoot, "specs"):             false,
		filepath.Join(projRoot, "specs", "001-demo"): false,
		filepath.Join(projRoot, "specs", "002-old"):  false,
	}
	for _, d := range sc.watchList {
		if _, ok := want[d]; ok {
			want[d] = true
		}
		if d == filepath.Join(projRoot, "specs", "001-demo", "plan") {
			t.Errorf("watch list carries a plan/ subdir for a specs plan: %s", d)
		}
	}
	for d, seen := range want {
		if !seen {
			t.Errorf("watch list misses %s", d)
		}
	}
}

// Two namespaces mapped to one checkout index its specs/ plans once.
func TestSpecsScan_SC11_SharedCheckoutIndexedOnce(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	overlay, _ := json.Marshal(map[string]string{"name": "twin", "codePath": projRoot})
	specsWrite(t, filepath.Join(wsRoot, "twin", "overlay", "project.json"), string(overlay))
	if err := os.MkdirAll(filepath.Join(wsRoot, "twin", "workspace", "working"), 0o755); err != nil {
		t.Fatal(err)
	}
	specsScan(t, db, wsRoot)
	specsTask(t, db, "001-demo") // fails on 0 or 2 rows
}

// A dir with the plan shape but no README is not a plan yet; a dir of any
// other shape never is.
func TestSpecsScan_SC11_SkipsNonPlans(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	if err := os.MkdirAll(filepath.Join(projRoot, "specs", "004-empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	specsWrite(t, filepath.Join(projRoot, "specs", "notes", "README.md"), "# Notes\n")
	specsWrite(t, filepath.Join(projRoot, "specs", "5-short", "README.md"), "# Short\n")
	specsScan(t, db, wsRoot)
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id IN ('004-empty','notes','5-short')`); n != 0 {
		t.Errorf("non-plan dirs indexed: %d rows", n)
	}
}

// No **Started:** row → the README's mtime is the start date.
func TestSpecsScan_SC11_NoStartedRowUsesReadmeMtime(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	if err := os.MkdirAll(filepath.Join(projRoot, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	readme := filepath.Join(projRoot, "specs", "007-nodate", "README.md")
	specsWrite(t, readme, "# No date\n\nbody\n")
	fi, err := os.Stat(readme)
	if err != nil {
		t.Fatal(err)
	}
	specsScan(t, db, wsRoot)
	r := specsTask(t, db, "007-nodate")
	if want := fi.ModTime().UTC().Format("2006-01-02"); len(r.startedAt) < 10 || r.startedAt[:10] != want {
		t.Errorf("started_at = %q, want README mtime date %s", r.startedAt, want)
	}
	if r.archived || r.status != "running" {
		t.Errorf("headerless plan = %+v, want running", r)
	}
}

// SC-12: a broken plansRepo skips the project's specs walk with a warning but
// leaves its legacy workspace cards indexed.
func TestSpecsScan_SC12_BadPlansRepoKeepsLegacyCards(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsWrite(t, filepath.Join(projRoot, ".claude", "project.json"), `{"plansRepo":"../elsewhere"}`)
	stats, err := New(db, Config{WorkspaceRoot: wsRoot}).Scan()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Warnings == 0 {
		t.Errorf("bad plansRepo produced no warning")
	}
	specsTask(t, db, "2026-07-01-legacy-plan")
}
