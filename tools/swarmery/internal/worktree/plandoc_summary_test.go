package worktree

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// summarySrc is where a daemon run writes the plan summary in its worktree.
func summarySrc(wt string) string {
	return filepath.Join(wt, PlanDocDir, PlanSummaryName)
}

func TestReturnPlanSummaryCopiesANewSummary(t *testing.T) {
	wt, planDir := t.TempDir(), t.TempDir()
	writeFile(t, summarySrc(wt), "# Summary\n\nAll phases done.\n")

	wrote, err := ReturnPlanSummary(wt, planDir)
	if err != nil || !wrote {
		t.Fatalf("ReturnPlanSummary = (%v, %v), want (true, nil)", wrote, err)
	}
	if got := readFile(t, filepath.Join(planDir, PlanSummaryName)); got != "# Summary\n\nAll phases done.\n" {
		t.Errorf("plan summary = %q", got)
	}
	baks, _ := filepath.Glob(filepath.Join(planDir, PlanSummaryName+".bak-*"))
	if len(baks) != 0 {
		t.Errorf("a first summary needs no backup, got %v", baks)
	}
}

func TestReturnPlanSummaryBacksUpTheOldOne(t *testing.T) {
	wt, planDir := t.TempDir(), t.TempDir()
	dst := filepath.Join(planDir, PlanSummaryName)
	writeFile(t, dst, "# Summary\n\nwritten by hand\n")
	writeFile(t, summarySrc(wt), "# Summary\n\nwritten by the final phase\n")

	wrote, err := ReturnPlanSummary(wt, planDir)
	if err != nil || !wrote {
		t.Fatalf("ReturnPlanSummary = (%v, %v), want (true, nil)", wrote, err)
	}
	if got := readFile(t, dst); got != "# Summary\n\nwritten by the final phase\n" {
		t.Errorf("plan summary = %q", got)
	}
	baks, _ := filepath.Glob(dst + ".bak-*")
	if len(baks) != 1 {
		t.Fatalf("backups = %v, want exactly one", baks)
	}
	if got := readFile(t, baks[0]); got != "# Summary\n\nwritten by hand\n" {
		t.Errorf("backup = %q, want the previous summary", got)
	}
}

func TestReturnPlanSummaryLeavesAnEqualSummaryAlone(t *testing.T) {
	wt, planDir := t.TempDir(), t.TempDir()
	dst := filepath.Join(planDir, PlanSummaryName)
	writeFile(t, dst, "# Summary\n")
	writeFile(t, summarySrc(wt), "# Summary\n")

	if wrote, err := ReturnPlanSummary(wt, planDir); wrote || err != nil {
		t.Fatalf("ReturnPlanSummary = (%v, %v), want (false, nil)", wrote, err)
	}
	if baks, _ := filepath.Glob(dst + ".bak-*"); len(baks) != 0 {
		t.Errorf("an unchanged summary must not be backed up, got %v", baks)
	}
}

func TestReturnPlanSummaryWithNothingToReturn(t *testing.T) {
	wt, planDir := t.TempDir(), t.TempDir()
	if wrote, err := ReturnPlanSummary(wt, planDir); wrote || err != nil {
		t.Errorf("no summary = (%v, %v), want (false, nil) — most phases write none", wrote, err)
	}
	if wrote, err := ReturnPlanSummary("", planDir); wrote || err != nil {
		t.Errorf("no worktree = (%v, %v), want (false, nil)", wrote, err)
	}
	if wrote, err := ReturnPlanSummary(wt, ""); wrote || err != nil {
		t.Errorf("no plan dir = (%v, %v), want (false, nil)", wrote, err)
	}
	if _, err := os.Stat(filepath.Join(planDir, PlanSummaryName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("nothing should have been written: %v", err)
	}
}

// A symlinked summary in the worktree is ignored: its target is outside the
// worktree and must never reach the workspace.
func TestReturnPlanSummaryIgnoresASymlink(t *testing.T) {
	wt, planDir := t.TempDir(), t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	writeFile(t, outside, "outside the worktree\n")
	if err := os.MkdirAll(filepath.Join(wt, PlanDocDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, summarySrc(wt)); err != nil {
		t.Fatal(err)
	}

	wrote, err := ReturnPlanSummary(wt, planDir)
	if wrote || !errors.Is(err, ErrSymlinkInWorktree) {
		t.Fatalf("ReturnPlanSummary = (%v, %v), want (false, ErrSymlinkInWorktree)", wrote, err)
	}
	if _, err := os.Stat(filepath.Join(planDir, PlanSummaryName)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a symlinked summary was copied: %v", err)
	}
}

// A symlinked plan directory component on the worktree side is ignored too.
func TestReturnPlanSummaryIgnoresASymlinkedPlanDir(t *testing.T) {
	wt, planDir := t.TempDir(), t.TempDir()
	elsewhere := t.TempDir()
	writeFile(t, filepath.Join(elsewhere, PlanSummaryName), "elsewhere\n")
	if err := os.MkdirAll(filepath.Join(wt, ".swarmery"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(wt, PlanDocDir)); err != nil {
		t.Fatal(err)
	}
	if wrote, err := ReturnPlanSummary(wt, planDir); wrote || !errors.Is(err, ErrSymlinkInWorktree) {
		t.Fatalf("ReturnPlanSummary = (%v, %v), want (false, ErrSymlinkInWorktree)", wrote, err)
	}
}

func TestReturnPlanSummaryRefusesASymlinkedDestination(t *testing.T) {
	wt, planDir := t.TempDir(), t.TempDir()
	target := filepath.Join(t.TempDir(), "target.md")
	writeFile(t, target, "keep me\n")
	if err := os.Symlink(target, filepath.Join(planDir, PlanSummaryName)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, summarySrc(wt), "# Summary\n")
	if wrote, err := ReturnPlanSummary(wt, planDir); wrote || err == nil {
		t.Fatalf("ReturnPlanSummary = (%v, %v), want (false, error)", wrote, err)
	}
	if got := readFile(t, target); got != "keep me\n" {
		t.Errorf("wrote through a symlinked destination: %q", got)
	}
}

func TestBackupFileNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, PlanSummaryName)
	now := time.Unix(1_700_000_000, 0)
	for _, body := range []string{"one", "two"} {
		if err := backupFile(path, []byte(body), now); err != nil {
			t.Fatal(err)
		}
	}
	if got := readFile(t, path+".bak-1700000000"); got != "one" {
		t.Errorf("first backup = %q", got)
	}
	if got := readFile(t, path+".bak-1700000000-1"); got != "two" {
		t.Errorf("second backup in the same second = %q", got)
	}
}
