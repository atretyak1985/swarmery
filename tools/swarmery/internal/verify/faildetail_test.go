package verify

import (
	"strings"
	"testing"
)

func TestParseFailDetail_Found(t *testing.T) {
	out := strings.Join([]string{
		"- ran the declared check, it failed",
		"VERIFY_FAILED_COMMAND: go test ./internal/plan/...",
		"VERIFY_EXIT_CODE: 1",
		"VERIFY_OUTPUT_TAIL:",
		"no packages to test",
		"FAIL",
		"VERDICT: FAIL",
	}, "\n")
	fd, ok := ParseFailDetail(out)
	if !ok {
		t.Fatal("ParseFailDetail = not found, want found")
	}
	if fd.Command != "go test ./internal/plan/..." {
		t.Errorf("Command = %q", fd.Command)
	}
	if fd.ExitCode != 1 {
		t.Errorf("ExitCode = %d, want 1", fd.ExitCode)
	}
	if fd.OutputTail != "no packages to test\nFAIL" {
		t.Errorf("OutputTail = %q", fd.OutputTail)
	}
}

func TestParseFailDetail_NotFound(t *testing.T) {
	if _, ok := ParseFailDetail("- just reasons\nVERDICT: FAIL"); ok {
		t.Fatal("ParseFailDetail found a command in plain FAIL text")
	}
}

func TestParseFailDetail_TailCappedAt40Lines(t *testing.T) {
	var lines []string
	for i := 0; i < 60; i++ {
		lines = append(lines, "line")
	}
	out := "VERIFY_FAILED_COMMAND: make test\nVERIFY_EXIT_CODE: 2\nVERIFY_OUTPUT_TAIL:\n" +
		strings.Join(lines, "\n") + "\nVERDICT: FAIL"
	fd, ok := ParseFailDetail(out)
	if !ok {
		t.Fatal("not found")
	}
	got := strings.Split(fd.OutputTail, "\n")
	if len(got) > failDetailMaxLines {
		t.Errorf("tail has %d lines, want <= %d", len(got), failDetailMaxLines)
	}
}

func TestEncodeDecodeFailDetail_RoundTrips(t *testing.T) {
	fd := FailDetail{Command: "go test ./internal/plan/...", ExitCode: 1, OutputTail: "no packages to test\nFAIL"}
	stored := EncodeFailDetail("the suite named a package that does not exist", fd)

	reasons, got, ok := DecodeFailDetail(stored)
	if !ok {
		t.Fatal("DecodeFailDetail did not find the encoded detail")
	}
	if reasons != "the suite named a package that does not exist" {
		t.Errorf("reasons = %q", reasons)
	}
	if got != fd {
		t.Errorf("decoded = %+v, want %+v", got, fd)
	}
}

func TestDecodeFailDetail_PlainTextHasNone(t *testing.T) {
	_, _, ok := DecodeFailDetail("just a plain reason, no structured detail")
	if ok {
		t.Fatal("DecodeFailDetail found structure in plain text")
	}
}

// Review round 1, R1-1: truncate() kept the LAST verdictReasonsCap (4096)
// bytes of the WHOLE detail string. A 40-line, uncapped-per-line OutputTail
// can exceed 4096 bytes on its own, so the blind tail-keep sliced through
// EncodeFailDetail's marker and DecodeFailDetail came back ok=false —
// dropping failedCommand/exitCode/outputTail from every long-output FAIL.
// TruncateDetail must keep the structured suffix intact instead.
func TestTruncateDetail_SurvivesWhenOverBudget(t *testing.T) {
	var lines []string
	for i := 0; i < 40; i++ {
		lines = append(lines, strings.Repeat("x", 120))
	}
	fd := FailDetail{Command: "go test ./internal/plan/... -count=1", ExitCode: 1, OutputTail: strings.Join(lines, "\n")}
	reasons := strings.Repeat("the suite failed because the package does not exist; ", 50)
	stored := EncodeFailDetail(reasons, fd)
	if len(stored) <= verdictReasonsCap {
		t.Fatalf("test setup: encoded detail is %d bytes, want > %d to exercise truncation", len(stored), verdictReasonsCap)
	}

	got := TruncateDetail(stored, verdictReasonsCap)
	if len(got) > verdictReasonsCap {
		t.Errorf("TruncateDetail result is %d bytes, want <= %d", len(got), verdictReasonsCap)
	}
	_, gotFD, ok := DecodeFailDetail(got)
	if !ok {
		t.Fatal("TruncateDetail dropped the FailDetail marker — DecodeFailDetail came back ok=false")
	}
	if gotFD.Command != fd.Command {
		t.Errorf("Command = %q, want %q", gotFD.Command, fd.Command)
	}
	if gotFD.ExitCode != fd.ExitCode {
		t.Errorf("ExitCode = %d, want %d", gotFD.ExitCode, fd.ExitCode)
	}
	if gotFD.OutputTail == "" {
		t.Error("OutputTail was truncated away entirely")
	}
}

func TestTruncateDetail_PlainTextBehavesLikeTruncate(t *testing.T) {
	s := strings.Repeat("a", 5000)
	got := TruncateDetail(s, 4096)
	if got != truncate(s, 4096) {
		t.Error("TruncateDetail on plain text diverged from truncate")
	}
	if len(got) != 4096 {
		t.Errorf("len = %d, want 4096", len(got))
	}
}
