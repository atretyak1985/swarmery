package wsingest

import (
	"strings"
	"testing"
)

// LintVerifyBlockVoid rides the same advisory ForecastLint channel every other
// doclint finding does (api/epics.go wires ForecastLints straight onto the
// phase card), so there is no new UI to build for this lint.

func TestLintVerifyBlockVoid_CommaFixtureNamesCommandAndChar(t *testing.T) {
	doc := "# Phase 1\n\n## Verify\n\n" +
		"Verify:\n- ./ok.sh\n- rg -n \"x\" src --glob '!a,b'\n"
	got := LintVerifyBlockVoid(doc)
	if len(lintCodes(got)) != 1 || got[0].Code != LintVerifyBlockVoidCode {
		t.Fatalf("LintVerifyBlockVoid = %+v, want one %s", got, LintVerifyBlockVoidCode)
	}
	msg := got[0].Message
	if !strings.Contains(msg, `rg -n "x" src --glob '!a,b'`) || !strings.Contains(msg, `,`) {
		t.Errorf("message %q does not name the offending command and char", msg)
	}
}

func TestLintVerifyBlockVoid_CleanBlockReportsNothing(t *testing.T) {
	doc := "# Phase 1\n\nVerify:\n- ./ok.sh\n- go test ./...\n"
	if got := LintVerifyBlockVoid(doc); len(got) != 0 {
		t.Errorf("clean Verify block linted: %+v", got)
	}
}

func TestLintVerifyBlockVoid_NoBlockReportsNothing(t *testing.T) {
	doc := "# Phase 1\n\n## Goal\n\nx\n"
	if got := LintVerifyBlockVoid(doc); len(got) != 0 {
		t.Errorf("doc with no Verify block linted: %+v", got)
	}
}

func TestLintVerifyBlockVoid_HistorySkipped(t *testing.T) {
	doc := "# Phase 1\n\nVerify:\n- rg -n \"x\" src --glob '!a,b'\n\n## Completion Report\n\nShipped.\n"
	if got := LintVerifyBlockVoid(doc); len(got) != 0 {
		t.Errorf("doc with a filled Completion Report linted: %+v", got)
	}
}

func TestLintVerifyBlockVoid_CommandTruncatedTo120(t *testing.T) {
	long := strings.Repeat("a", 200) + ",b"
	doc := "Verify:\n- ./ok.sh\n- " + long + "\n"
	got := LintVerifyBlockVoid(doc)
	if len(got) != 1 {
		t.Fatalf("LintVerifyBlockVoid = %+v, want one finding", got)
	}
	if strings.Contains(got[0].Message, long) {
		t.Errorf("message carries the full 202-char command untruncated: %q", got[0].Message)
	}
}
