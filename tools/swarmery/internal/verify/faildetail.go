package verify

import (
	"regexp"
	"strconv"
	"strings"
)

// FailDetail is what a FAIL verdict names about the command that failed it.
// The phase's own incident (14.12.2026) was a FAIL with only bullet reasons —
// no command, no exit code, no output — so the only way to learn that
// `go test ./internal/plan/...` named a package the repo never had was to
// read the executor's own Completion Report, never the verdict itself.
// WithRunScope asks the verifier to write this shape right before its
// VERDICT line when a declared command fails; ParseFailDetail reads it back.
type FailDetail struct {
	Command    string `json:"command"`
	ExitCode   int    `json:"exitCode"`
	OutputTail string `json:"outputTail"`
}

// failDetailMaxLines bounds OutputTail: enough to show the operator what
// broke without parking an entire test run's log in a 4KB column.
const failDetailMaxLines = 40

var (
	failCommandLine  = regexp.MustCompile(`(?m)^VERIFY_FAILED_COMMAND:\s*(.+)$`)
	failExitCodeLine = regexp.MustCompile(`(?m)^VERIFY_EXIT_CODE:\s*(-?\d+)\s*$`)
	failOutputHeader = regexp.MustCompile(`(?m)^VERIFY_OUTPUT_TAIL:\s*$`)
	verdictLineAny   = regexp.MustCompile(`(?m)^\s*(?:\*{0,2}|` + "`" + `|>)*\s*VERDICT:`)
)

// ParseFailDetail extracts the FailDetail block WithRunScope asks a verifier
// to write right before its VERDICT line when a declared command fails. ok is
// false when the output carries none of it — a PASS, or a FAIL the model
// called without naming a command.
func ParseFailDetail(output string) (FailDetail, bool) {
	cm := failCommandLine.FindStringSubmatch(output)
	if cm == nil {
		return FailDetail{}, false
	}
	fd := FailDetail{Command: strings.TrimSpace(cm[1])}
	if em := failExitCodeLine.FindStringSubmatch(output); em != nil {
		fd.ExitCode, _ = strconv.Atoi(em[1])
	}
	if loc := failOutputHeader.FindStringIndex(output); loc != nil {
		fd.OutputTail = outputTailAfter(output[loc[1]:])
	}
	return fd, true
}

// outputTailAfter collects up to failDetailMaxLines of rest, starting right
// after the VERIFY_OUTPUT_TAIL: header, stopping at the VERDICT: line (any
// markdown wrapping) or EOF. A single leading blank line (the newline right
// after the header) is dropped without trimming blank lines the command
// itself produced.
func outputTailAfter(rest string) string {
	lines := strings.Split(rest, "\n")
	if len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	var tail []string
	for _, l := range lines {
		l = strings.TrimRight(l, "\r")
		if verdictLineAny.MatchString(l) {
			break
		}
		tail = append(tail, l)
		if len(tail) >= failDetailMaxLines {
			break
		}
	}
	return strings.Join(tail, "\n")
}

// failDetailSuffixMarker opens the structured suffix EncodeFailDetail appends
// to a verdict's human-readable reasons, so FailDetail survives the single
// verify_detail TEXT column (tasks.verify_detail / epic_phases.verify_detail)
// without a migration. \x1f (unit separator) delimits the three fields — a
// byte that never appears in verifier prose.
const failDetailSuffixMarker = "\n<<<VERIFY_FAIL_DETAIL>>>"

const failDetailFieldSep = "\x1f"

// EncodeFailDetail appends fd onto detail (the readable reasons text) as a
// stable, greppable suffix. DecodeFailDetail reverses it.
func EncodeFailDetail(detail string, fd FailDetail) string {
	return detail + failDetailSuffixMarker + fd.Command + failDetailFieldSep +
		strconv.Itoa(fd.ExitCode) + failDetailFieldSep + fd.OutputTail
}

// DecodeFailDetail splits a stored verify_detail back into its human-readable
// reasons and the structured FailDetail EncodeFailDetail appended, when
// present. ok is false for plain text — every verdict before this phase, and
// every FAIL whose output named no failing command.
func DecodeFailDetail(stored string) (reasons string, fd FailDetail, ok bool) {
	idx := strings.Index(stored, failDetailSuffixMarker)
	if idx < 0 {
		return stored, FailDetail{}, false
	}
	reasons = stored[:idx]
	rest := stored[idx+len(failDetailSuffixMarker):]
	parts := strings.SplitN(rest, failDetailFieldSep, 3)
	if len(parts) != 3 {
		return reasons, FailDetail{}, false
	}
	code, _ := strconv.Atoi(parts[1])
	return reasons, FailDetail{Command: parts[0], ExitCode: code, OutputTail: parts[2]}, true
}

// VisibleDetail is a stored verify_detail with any EncodeFailDetail suffix
// stripped back to its plain reasons text. Every surface that shows the
// column's text to a person or embeds it in another document (a board card,
// a phase's landing/epics API response, a landed PR body) must read it
// through here instead of the raw column — the encoded suffix's marker and
// \x1f field separators are an internal wire format, not something an
// operator or a PR description should ever see. The structured
// failedCommand/exitCode/outputTail are available separately via
// DecodeFailDetail for callers that render them explicitly (the phase card's
// verify-failed blocker).
func VisibleDetail(stored string) string {
	reasons, _, ok := DecodeFailDetail(stored)
	if !ok {
		return stored
	}
	return reasons
}

// TruncateDetail caps a stamped verdict's detail at n bytes, the way every
// stamping path (finishRun, stampVerdict) must before it reaches a 4KB
// schema column. A plain-text detail (no encoded FailDetail suffix) keeps
// its last n bytes, same as truncate() always did.
//
// A detail carrying an EncodeFailDetail suffix is handled differently: a
// blind tail-keep on the WHOLE string can slice through the marker itself —
// OutputTail alone can run to 40 unbounded lines, easily over n bytes on its
// own — leaving DecodeFailDetail unable to find the marker at all and
// silently dropping failedCommand/exitCode/outputTail from the stored
// verdict. Instead, the fixed-size marker/command/exitCode overhead is
// reserved first, and the remaining budget is split between the reasons
// prose and the output tail (favoring the tail, since the failing command's
// own output is what names the regression), each truncated independently and
// re-encoded — so the structured suffix always survives a cap.
func TruncateDetail(detail string, n int) string {
	reasons, fd, ok := DecodeFailDetail(detail)
	if !ok {
		return truncate(detail, n)
	}
	overhead := len(failDetailSuffixMarker) + len(fd.Command) + 2*len(failDetailFieldSep) + len(strconv.Itoa(fd.ExitCode))
	budget := n - overhead
	if budget < 0 {
		budget = 0
	}
	tailBudget := budget * 2 / 3
	if tailBudget > len(fd.OutputTail) {
		tailBudget = len(fd.OutputTail)
	}
	reasonBudget := budget - tailBudget
	fd.OutputTail = truncate(fd.OutputTail, tailBudget)
	reasons = truncate(reasons, reasonBudget)
	return EncodeFailDetail(reasons, fd)
}
