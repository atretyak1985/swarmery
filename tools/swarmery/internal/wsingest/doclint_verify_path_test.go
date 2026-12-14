package wsingest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LintVerifyPathMissing rides the same advisory ForecastLint channel every
// other doclint finding does. It replays phase 13's own incident: a Verify
// block named `go test ./internal/plan/...`, a package the repo never had, and
// nothing told the doc's author before the run hung at verify-failed.

func withPackage(t *testing.T, rel string) string {
	t.Helper()
	root := t.TempDir()
	if rel != "" {
		if err := os.MkdirAll(filepath.Join(root, rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestLintVerifyPathMissing_MissingGoPackage(t *testing.T) {
	root := withPackage(t, "") // no internal/plan directory at all
	doc := "# Phase 1\n\nVerify:\n- go test ./internal/plan/... -count=1\n"
	got := LintVerifyPathMissing(doc, root)
	if len(lintCodes(got)) != 1 || got[0].Code != LintVerifyPathMissingCode {
		t.Fatalf("LintVerifyPathMissing = %+v, want one %s", got, LintVerifyPathMissingCode)
	}
	if !strings.Contains(got[0].Message, "./internal/plan") {
		t.Errorf("message %q does not name the missing path", got[0].Message)
	}
}

func TestLintVerifyPathMissing_ExistingPackageSilent(t *testing.T) {
	root := withPackage(t, "internal/plan")
	doc := "# Phase 1\n\nVerify:\n- go test ./internal/plan/... -count=1\n"
	if got := LintVerifyPathMissing(doc, root); len(got) != 0 {
		t.Errorf("existing package linted: %+v", got)
	}
}

func TestLintVerifyPathMissing_MissingCdDirectory(t *testing.T) {
	root := withPackage(t, "")
	doc := "# Phase 1\n\nVerify:\n- cd " + root + "/tools/ghost && npm test\n"
	got := LintVerifyPathMissing(doc, root)
	if len(lintCodes(got)) != 1 || got[0].Code != LintVerifyPathMissingCode {
		t.Fatalf("LintVerifyPathMissing = %+v, want one %s", got, LintVerifyPathMissingCode)
	}
}

func TestLintVerifyPathMissing_ExistingCdDirectorySilent(t *testing.T) {
	root := withPackage(t, "tools/real")
	doc := "# Phase 1\n\nVerify:\n- cd " + root + "/tools/real && npm test\n"
	if got := LintVerifyPathMissing(doc, root); len(got) != 0 {
		t.Errorf("existing cd directory linted: %+v", got)
	}
}

// Review round 1, R1-2: isExistingDir(dir) stat'd a RELATIVE cd target
// against the daemon's own working directory, never filepath.Join(repoRoot,
// dir) — so a relative `cd` to a directory that genuinely exists under the
// phase's repo was false-flagged as missing.
func TestLintVerifyPathMissing_ExistingRelativeCdDirectorySilent(t *testing.T) {
	root := withPackage(t, "tools/real")
	doc := "# Phase 1\n\nVerify:\n- cd tools/real && npm test\n"
	if got := LintVerifyPathMissing(doc, root); len(got) != 0 {
		t.Errorf("existing relative cd directory linted: %+v", got)
	}
}

func TestLintVerifyPathMissing_MissingRelativeCdDirectory(t *testing.T) {
	root := withPackage(t, "")
	doc := "# Phase 1\n\nVerify:\n- cd tools/ghost && npm test\n"
	got := LintVerifyPathMissing(doc, root)
	if len(lintCodes(got)) != 1 || got[0].Code != LintVerifyPathMissingCode {
		t.Fatalf("LintVerifyPathMissing = %+v, want one %s", got, LintVerifyPathMissingCode)
	}
}

func TestLintVerifyPathMissing_NoBlockOrEmptyRootReportsNothing(t *testing.T) {
	root := withPackage(t, "")
	if got := LintVerifyPathMissing("# Phase 1\n\n## Goal\n\nx\n", root); len(got) != 0 {
		t.Errorf("doc with no Verify block linted: %+v", got)
	}
	doc := "Verify:\n- go test ./internal/plan/...\n"
	if got := LintVerifyPathMissing(doc, ""); len(got) != 0 {
		t.Errorf("unresolved repo root linted: %+v", got)
	}
}

func TestLintVerifyPathMissing_HistorySkipped(t *testing.T) {
	root := withPackage(t, "")
	doc := "Verify:\n- go test ./internal/plan/...\n\n## Completion Report\n\nShipped.\n"
	if got := LintVerifyPathMissing(doc, root); len(got) != 0 {
		t.Errorf("doc with a filled Completion Report linted: %+v", got)
	}
}
