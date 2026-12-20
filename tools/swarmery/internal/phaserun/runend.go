package phaserun

import (
	"fmt"
	"regexp"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// runEndErrorTail caps the stderr a non-zero run end stores as its cause.
const runEndErrorTail = 512

// runEndError is what a non-zero run end stores in run_error: the real cause,
// in this order — the daemon stopped it (daemonStop names why), a signal
// stopped it (reported by the runner, or an exit status of 128+n), or the
// child's own stderr with the CLI's unrelated warnings removed, and the bare
// exit status when nothing is left. The full stderr stays in the log line.
func runEndError(res *Run, daemonStop string) string {
	if daemonStop != "" {
		return "stopped by the daemon: " + daemonStop
	}
	if res == nil {
		return "exit unknown"
	}
	if res.Signal != "" {
		if n := unix.SignalNum(res.Signal); n != 0 {
			return fmt.Sprintf("stopped by signal %s (exit %d)", res.Signal, 128+int(n))
		}
		return "stopped by signal " + res.Signal
	}
	if res.ExitCode >= 128 && res.ExitCode < 128+65 {
		return fmt.Sprintf("stopped by signal %s (exit %d)", runcore.SignalName(syscall.Signal(res.ExitCode-128)), res.ExitCode)
	}
	if msg := strings.TrimSpace(runcore.Tail(filterCLIWarnings(res.Stderr), runEndErrorTail)); msg != "" {
		return msg
	}
	return fmt.Sprintf("exit %d", res.ExitCode)
}

// cliPluginWarning is the line the CLI prints for every plugin a settings file
// enables that the account has not installed (followed, on the same line, by
// the `— run claude plugin install …` hint). It is printed on every spawn and
// says nothing about how a run ended.
var cliPluginWarning = regexp.MustCompile(`^Plugin ".*" is enabled in .* but isn't installed`)

// filterCLIWarnings drops the CLI's plugin-not-installed warning lines, whole,
// from stderr and keeps every other line as it was.
func filterCLIWarnings(stderr string) string {
	if stderr == "" {
		return ""
	}
	lines := strings.SplitAfter(stderr, "\n")
	var b strings.Builder
	for _, line := range lines {
		if cliPluginWarning.MatchString(strings.TrimRight(line, "\r\n")) {
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}
