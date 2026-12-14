package verify

import (
	"strings"
	"testing"
)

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
