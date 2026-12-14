package wsingest

import "testing"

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
