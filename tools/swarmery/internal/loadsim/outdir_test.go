package loadsim

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestCheckOutDirRefusesExcluded: the scratch sessions' cwd lives under
// <out>/scratch, and the scratch daemon excludes /tmp/* from ingest, so an out
// dir there measures no ingest at all (the 2026-12-14 gate ingested 0 of 3320
// lines). loadsim refuses it.
func TestCheckOutDirRefusesExcluded(t *testing.T) {
	for _, dir := range []string{"/tmp/loadsim-final-8", "/private/tmp/x", "/tmp"} {
		if err := CheckOutDir(dir); err == nil {
			t.Errorf("CheckOutDir(%q) = nil, want an error", dir)
		}
	}
	for _, dir := range []string{"/Volumes/Work/swarmery-worktrees/loadsim-8", "/home/dev/loadsim", "/var/folders/x/loadsim"} {
		if err := CheckOutDir(dir); err != nil {
			t.Errorf("CheckOutDir(%q) = %v, want nil", dir, err)
		}
	}
}

func TestRunRefusesExcludedOut(t *testing.T) {
	_, err := Run(context.Background(), Config{Sessions: 0, Duration: time.Second,
		Out: "/tmp/loadsim-refused", Binary: "/nonexistent", DBFrom: "/nonexistent"})
	if err == nil || !strings.Contains(err.Error(), "excluded") {
		t.Fatalf("Run with an out dir under /tmp: err = %v, want an 'excluded' refusal", err)
	}
}
