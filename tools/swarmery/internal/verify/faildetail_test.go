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
