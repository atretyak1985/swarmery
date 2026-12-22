package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustLink(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Fatal(err)
	}
}

// plan-report globs phase docs: a linked one must not bring in an outside file.
func TestPlanReportSkipsLinkedPhaseDoc(t *testing.T) {
	srv, runner, taskID, planDir := plainServer(t)
	outside := filepath.Join(t.TempDir(), "x.md")
	mustWrite(t, outside, "## Completion Report\n\nOUTSIDE\n")
	mustWrite(t, filepath.Join(planDir, "README.md"), "# Plan\n")
	mustWrite(t, filepath.Join(planDir, "phase-3-real.md"), "## Completion Report\n\nINSIDE\n")
	mustLink(t, outside, filepath.Join(planDir, "phase-4-linked.md"))

	code, _ := plainCall(t, http.MethodPost, srv.URL+"/api/epics/"+itoa(taskID)+"/plain?kind=plan-report")
	if code != http.StatusOK || len(runner.prompts) != 1 {
		t.Fatalf("POST = %d, runs = %d", code, len(runner.prompts))
	}
	if p := runner.prompts[0]; !strings.Contains(p, "INSIDE") || strings.Contains(p, "OUTSIDE") {
		t.Errorf("prompt must hold the real report only:\n%s", p)
	}
}

func TestWritePlanDocFileRefusesLinksOut(t *testing.T) {
	t.Run("backups dir", func(t *testing.T) {
		plan, outside := t.TempDir(), t.TempDir()
		doc := filepath.Join(plan, "README.md")
		mustWrite(t, doc, "old")
		mustLink(t, outside, filepath.Join(plan, ".backups"))
		if _, err := writePlanDocFile(doc, "new"); err == nil {
			t.Error("a write with .backups linked outside succeeded")
		}
		if es, _ := os.ReadDir(outside); len(es) != 0 {
			t.Errorf("the backup landed outside: %v", es)
		}
		if b, _ := os.ReadFile(doc); string(b) != "old" {
			t.Errorf("doc = %q, want it untouched without a backup", b)
		}
	})
	t.Run("the doc", func(t *testing.T) {
		plan := t.TempDir()
		outside := filepath.Join(t.TempDir(), "victim.md")
		mustWrite(t, outside, "**Status:** active\n")
		mustLink(t, outside, filepath.Join(plan, "README.md"))
		if err := setSpecsStatus(plan, "paused"); err == nil {
			t.Error("a status write through a linked README succeeded")
		}
		if b, _ := os.ReadFile(outside); string(b) != "**Status:** active\n" {
			t.Errorf("the outside file was rewritten: %q", b)
		}
	})
	t.Run("a plain doc still gets its backup", func(t *testing.T) {
		doc := filepath.Join(t.TempDir(), "README.md")
		mustWrite(t, doc, "old")
		backup, err := writePlanDocFile(doc, "new")
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(backup); string(b) != "old" {
			t.Errorf("backup = %q", b)
		}
		if b, _ := os.ReadFile(doc); string(b) != "new" {
			t.Errorf("doc = %q", b)
		}
	})
}

// A linked plan already in the DB (indexed by an older daemon) is not served.
func TestLinkedPlanDirIsNotServed(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "README.md"), "secret")
	specs := filepath.Join(t.TempDir(), "specs")
	if err := os.MkdirAll(specs, 0o755); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(specs, "001-linked")
	mustLink(t, outside, linked)
	if _, err := db.Exec(`UPDATE task_artifacts SET path = ? WHERE task_id = ? AND kind = 'plan'`, linked, taskID); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/docs?path=README.md", "/files"} {
		resp, err := http.Get(srv.URL + "/api/epics/" + itoa(taskID) + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", p, resp.StatusCode)
		}
	}
}
