package tddcheck

import (
	"path/filepath"
	"strings"
	"testing"
)

// SC-11: this repository declares its own suites, so the phases that change the
// daemon are checked by the daemon. The globs are asserted against real paths:
// a glob that matches nothing would make every later phase fail its first check
// for a reason that has nothing to do with the phase.
func TestThisRepositoryDeclaresItsSuites(t *testing.T) {
	suites := Suites(filepath.Join("..", "..", "..", "..", ".claude", "project.json"))
	byName := map[string]Suite{}
	for _, s := range suites {
		byName[s.Name] = s
	}
	// Targeted, not whole-repository: a suite runs the packages / files the
	// phase's first commit wrote ({dirs} / {files}), so a test that fails for a
	// reason of its own elsewhere cannot make `red` vacuous or `green` unreachable.
	goSuite, ok := byName["go"]
	if !ok || goSuite.Command != "go test -count=1 {dirs}" || goSuite.Cwd != "tools/swarmery" {
		t.Fatalf("suite go = %+v (found %v), want `go test -count=1 {dirs}` in tools/swarmery", goSuite, ok)
	}
	// A fresh checkout has no node_modules: the web suite installs them first.
	web, ok := byName["web"]
	if !ok || web.Command != "npm test -- {files}" || web.Cwd != "tools/swarmery/web" ||
		!strings.HasPrefix(web.Setup, "npm ci") {
		t.Fatalf("suite web = %+v (found %v), want `npm test -- {files}` with an `npm ci` setup in tools/swarmery/web", web, ok)
	}
	for path, want := range map[string]string{
		"tools/swarmery/internal/tddcheck/dogfood_test.go":             "go",
		"tools/swarmery/cmd/swarmery/main_test.go":                     "go",
		"tools/swarmery/web/src/pages/plans/TddVerdict.test.tsx":       "web",
		"tools/swarmery/web/src/api/guard.test.ts":                     "web",
		"tools/swarmery/internal/tddcheck/tddcheck.go":                 "",
		"tools/swarmery/web/src/pages/plans/TddVerdict.tsx":            "",
		"plugins/core/skills/workspace-plans/resources/plan-format.md": "",
	} {
		got := ""
		for _, s := range suites {
			if s.Matches(path) {
				got = s.Name
			}
		}
		if got != want {
			t.Errorf("%s is matched by suite %q, want %q", path, got, want)
		}
	}
}
