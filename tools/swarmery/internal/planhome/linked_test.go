package planhome

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckPlanDir(t *testing.T) {
	base := t.TempDir()
	mk := func(parts ...string) string {
		t.Helper()
		p := filepath.Join(append([]string{base}, parts...)...)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
	}
	real := mk("repo", "specs", "001-real")
	outside := mk("outside")
	linked := filepath.Join(base, "repo", "specs", "002-linked")
	link(outside, linked)
	mk("other", "001-x")
	mk("repo2")
	link(filepath.Join(base, "other"), filepath.Join(base, "repo2", "specs"))
	link(filepath.Join(base, "repo"), filepath.Join(base, "alias"))
	link(outside, filepath.Join(base, "plan"))

	for _, tc := range []struct {
		name, dir string
		refused   bool
	}{
		{"a real plan dir", real, false},
		{"a linked plan dir", linked, true},
		{"a trailing slash does not hide the link", linked + "/", true},
		{"a linked specs dir", filepath.Join(base, "repo2", "specs", "001-x"), true},
		{"a link above specs", filepath.Join(base, "alias", "specs", "001-real"), false},
		{"a dir that is not specs/NNN-slug", filepath.Join(base, "plan"), false},
		{"a missing dir", filepath.Join(base, "repo", "specs", "009-gone"), false},
	} {
		if err := CheckPlanDir(tc.dir); errors.Is(err, ErrLinkedPlan) != tc.refused || (err != nil && !tc.refused) {
			t.Errorf("%s: err = %v, want refused = %v", tc.name, err, tc.refused)
		}
	}
}
