package sctrace

import "testing"

// The fallback test-file filter for a project without tdd.suites (SC-7): a tag
// in a non-test file is never a test proving anything.
func TestLooksLikeTest(t *testing.T) {
	for path, want := range map[string]bool{
		"internal/a/a_test.go":        true,
		"web/src/b.test.tsx":          true,
		"web/src/c.spec.ts":           true,
		"web/src/__tests__/d.ts":      true,
		"tests/test_e.py":             true,
		"pkg/f_test.py":               true,
		"Tests/AppTests/GTests.swift": true,
		"internal/a/a.go":             false,
		"web/src/latest.ts":           false,
		"docs/testing.md":             false,
		"scripts/contest.py":          false,
	} {
		if got := LooksLikeTest(path); got != want {
			t.Errorf("LooksLikeTest(%q) = %v, want %v", path, got, want)
		}
	}
}
