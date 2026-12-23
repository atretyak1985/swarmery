package wsingest

import (
	"os"
	"path/filepath"
	"testing"
)

// A repository can commit specs/NNN-slug as a symlink; indexing it would make
// the dir it points at the plan's root.
func TestScanSkipsLinkedPlanDir(t *testing.T) {
	_, proj := specsFixture(t)
	specsGitProject(t, proj)
	outside := t.TempDir()
	specsWrite(t, filepath.Join(outside, "README.md"), specsPlanReadme("Outside", "2026-07-20", "active"))
	if err := os.Symlink(outside, filepath.Join(proj, "specs", "003-linked")); err != nil {
		t.Fatal(err)
	}
	warned := 0
	_, dirs := specsPlanDirs(proj, "demo", map[string]bool{}, func(string, ...any) { warned++ })
	if len(dirs) != 2 {
		t.Errorf("dirs = %v, want the two real plans only", dirs)
	}
	if warned != 1 {
		t.Errorf("warnings = %d, want 1", warned)
	}
}
