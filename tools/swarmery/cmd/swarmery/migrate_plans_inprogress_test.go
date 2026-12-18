package main

// SC-15: `swarmery migrate-plans` leaves a plan whose phase doc says
// `Status: In progress` where it is, by default; --include-in-progress moves
// it anyway (a row left stale by work that has ended).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mpAlphaPhaseDoc is alpha's only phase doc in the CLI fixture.
func mpAlphaPhaseDoc(f *mpFixture) string {
	return filepath.Join(f.root, "acme", "workspace", "working", "2026", "02", "05", "alpha", "plan", "phase-1-schema.md")
}

func mpMarkAlphaInProgress(t *testing.T, f *mpFixture) {
	t.Helper()
	mpWrite(t, mpAlphaPhaseDoc(f), "# Phase 1 — Schema\n\nStatus: In progress\n\n"+
		"## Acceptance criteria\n\n- [x] Table created.\n- [ ] Endpoint added.\n")
}

// mpLine is the listing's line for one old id.
func mpLine(t *testing.T, stdout, oldID string) string {
	t.Helper()
	for _, l := range strings.Split(stdout, "\n") {
		if strings.Contains(l, "acme/"+oldID) {
			return l
		}
	}
	t.Fatalf("the listing has no line for %s:\n%s", oldID, stdout)
	return ""
}

func TestMigratePlansDryRunHoldsInProgressPlanUnlessIncluded(t *testing.T) {
	f := newMPFixture(t)
	mpMarkAlphaInProgress(t, f)

	code, stdout, stderr := runSwarmery(t, f, "migrate-plans", "--dry-run")
	if code != 0 {
		t.Fatalf("--dry-run exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	line := mpLine(t, stdout, "2026-02-05-alpha")
	for _, want := range []string{"skip", "active-run", "phase-1-schema.md", "--include-in-progress"} {
		if !strings.Contains(line, want) {
			t.Errorf("alpha's line %q does not say %q", line, want)
		}
	}
	if line := mpLine(t, stdout, "2026-01-10-zulu"); !strings.Contains(line, "001-zulu") {
		t.Errorf("zulu (phase Done) should still move: %q", line)
	}

	code, stdout, stderr = runSwarmery(t, f, "migrate-plans", "--dry-run", "--include-in-progress")
	if code != 0 {
		t.Fatalf("--dry-run --include-in-progress exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if line := mpLine(t, stdout, "2026-02-05-alpha"); !strings.Contains(line, "002-alpha") {
		t.Errorf("with --include-in-progress alpha should move as 002-alpha: %q", line)
	}
}

func TestMigratePlansApplyLeavesInProgressPlanInPlace(t *testing.T) {
	f := newMPFixture(t)
	mpMarkAlphaInProgress(t, f)
	alphaDir := filepath.Dir(filepath.Dir(mpAlphaPhaseDoc(f)))

	code, stdout, stderr := runSwarmery(t, f, "migrate-plans", "--apply")
	if code != 0 {
		t.Fatalf("--apply exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	entries, err := os.ReadDir(filepath.Join(f.code, "specs"))
	if err != nil {
		t.Fatalf("specs/: %v\nstdout:\n%s", err, stdout)
	}
	var got []string
	for _, e := range entries {
		if e.IsDir() {
			got = append(got, e.Name())
		}
	}
	if len(got) != 1 || got[0] != "001-zulu" {
		t.Errorf("specs/ dirs = %v, want [001-zulu] — alpha says In progress", got)
	}
	if _, err := os.Stat(filepath.Join(alphaDir, ".migrated")); err == nil {
		t.Errorf("alpha, held as In progress, got a .migrated marker")
	}
}
