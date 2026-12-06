package mdfence

import "testing"

func TestGuardGlobMatch(t *testing.T) {
	for _, c := range []struct {
		glob, path string
		want       bool
	}{
		{"**/*_test.go", "pkg/foo_test.go", true},
		{"**/*_test.go", "foo_test.go", true},
		{"**/*_test.go", "pkg/a/b/Foo_TEST.go", true},
		{"**/*_test.go", "pkg/foo.go", false},
		{".github/workflows/*.yml", ".github/workflows/ci.yml", true},
		{".github/workflows/*.yml", ".github/workflows/sub/ci.yml", false},
		{"scripts/tests/", "scripts/tests/a/b.sh", true},
		{"scripts/tests/**", "scripts/tests", false},
		{"./docs/*.md", "docs/a.md", true},
		{"**", "anything/at/all", true},
		{"pkg/[", "pkg/[", false},
	} {
		if got := GuardGlobMatch(c.glob, c.path); got != c.want {
			t.Errorf("GuardGlobMatch(%q, %q) = %v, want %v", c.glob, c.path, got, c.want)
		}
	}
}
