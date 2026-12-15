package procbudget

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// EventsFile is the per-session file the watchdog appends limit events to and
// the session's notice hook reads (D-13): <RunDir>/<session-uuid>/EventsFile.
const EventsFile = "limit-events.jsonl"

// The limits an event can name.
const (
	LimitWorkers = "workers"
	LimitMemory  = "memory"
	LimitTime    = "time"
)

// Event is one line of limit-events.jsonl. Observed and Budget share Unit:
// "workers" (a process count), "MB" (tree RSS) or "s" (the command's runtime).
type Event struct {
	TS       string `json:"ts"`
	Limit    string `json:"limit"`
	Observed int64  `json:"observed"`
	Budget   int64  `json:"budget"`
	Unit     string `json:"unit"`
	Command  string `json:"command"`
	Rerun    string `json:"rerun"`
	// PID is the stopped subtree's root (the Bash-tool shell).
	PID int `json:"pid"`
}

// RunDirEnv overrides the run dir, as it does for runsettings and for the core
// plugin's hooks (lib/session-file.sh). The notice hook that reads the events
// file resolves the same variable, so writer and reader must agree on it.
const RunDirEnv = "SWARMERY_RUN_DIR"

// DefaultRunDir is $SWARMERY_RUN_DIR when set, else ~/.swarmery/run — the
// daemon owns ~/.swarmery.
func DefaultRunDir() (string, error) {
	if v := strings.TrimSpace(settings.Getenv(RunDirEnv)); v != "" {
		return filepath.Clean(v), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".swarmery", "run"), nil
}

// AppendEvent appends ev as one JSON line to <runDir>/<uuid>/limit-events.jsonl,
// creating the session dir 0700 and the file 0600. Only a canonical uuid names a
// directory, so a session id can never walk out of runDir.
func AppendEvent(runDir, uuid string, ev Event) (string, error) {
	if !validUUID(uuid) {
		return "", fmt.Errorf("procbudget: event for non-uuid session %q not written", uuid)
	}
	if runDir == "" {
		return "", fmt.Errorf("procbudget: no run dir")
	}
	dir := filepath.Join(runDir, uuid)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	_ = os.Chmod(dir, 0o700) // MkdirAll leaves an existing dir's mode alone
	line, err := json.Marshal(ev)
	if err != nil {
		return "", err
	}
	file := filepath.Join(dir, EventsFile)
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return "", err
	}
	return file, f.Close()
}

// ReadEvents returns the limit events recorded for one session, oldest first.
// A missing file is no events; a line that is not an event is skipped (the file
// is append-only and a torn last line must not hide the ones before it). Only a
// canonical uuid names a directory, as in AppendEvent.
func ReadEvents(runDir, uuid string) ([]Event, error) {
	if !validUUID(uuid) {
		return nil, fmt.Errorf("procbudget: events of non-uuid session %q not read", uuid)
	}
	f, err := os.Open(filepath.Join(runDir, uuid, EventsFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var ev Event
		if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.Limit != "" {
			out = append(out, ev)
		}
	}
	return out, sc.Err()
}

// validUUID mirrors procreap.ValidUUID without importing it for one function.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}

// maxEventCommand bounds the command text an event carries.
const maxEventCommand = 1000

// UserCommand extracts the command the agent typed from a Bash-tool shell's
// command line. Claude Code runs it as `<shell> -c "… eval '<cmd>' < /dev/null
// && pwd -P >| …"`, single-quote escaped; anything else comes back whole.
func UserCommand(shellCmd string) string {
	const open = "eval '"
	i := strings.Index(shellCmd, open)
	if i < 0 {
		return clip(shellCmd)
	}
	body := shellCmd[i+len(open):]
	if j := strings.LastIndex(body, "' < /dev/null"); j >= 0 {
		body = body[:j]
	} else if j := strings.LastIndex(body, "'"); j >= 0 {
		body = body[:j]
	}
	return clip(strings.ReplaceAll(body, `'\''`, `'`))
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxEventCommand {
		return s[:maxEventCommand] + "…"
	}
	return s
}

var (
	turboRunRe    = regexp.MustCompile(`\bturbo\s+run\s+((?:[^\s-]\S*\s*)+)`)
	concurrencyRe = regexp.MustCompile(`--concurrency(=|\s+)\S+`)
)

// Rerun is the hint an event carries: how to run the stopped command within
// budget. A single turbo command gets the rewritten command itself; anything
// else the generic advice.
func Rerun(limit, command string, workers int, ran, timeout time.Duration, memMB int) string {
	switch limit {
	case LimitWorkers:
		if cmd, ok := turboRerun(command, workers); ok {
			return "rerun as: " + cmd
		}
		return fmt.Sprintf("rerun with at most %d workers and turbo --concurrency=1 (jest/vitest --maxWorkers=%d, playwright --workers=%d, go test -p %d)",
			workers, workers, workers, workers)
	case LimitMemory:
		return fmt.Sprintf("the session's processes held more than %d MB; rerun one package at a time with at most %d workers, e.g. `pnpm turbo run test --filter=<pkg> --concurrency=1`; SWARMERY_SESSION_MEM_MB raises the budget (off disables it)",
			memMB, max(1, workers))
	case LimitTime:
		return fmt.Sprintf("the command ran %s (limit %s); split it or rerun one package: `pnpm turbo run test --filter=<pkg>`; SWARMERY_CMD_TIMEOUT raises the limit (off disables it)",
			ran.Round(time.Second), timeout)
	}
	return ""
}

// turboRerun rewrites one plain `turbo run …` command (no chaining, no pipes)
// to --concurrency=1. `-- --maxWorkers=<n>` is appended only when every task is
// a test task: turbo hands the words after `--` to EVERY task, and tsc or
// eslint would reject a --maxWorkers they do not know.
func turboRerun(command string, workers int) (string, bool) {
	if strings.ContainsAny(command, ";&|\n") {
		return "", false
	}
	m := turboRunRe.FindStringSubmatch(command)
	if m == nil {
		return "", false
	}
	cmd := command
	switch {
	case concurrencyRe.MatchString(cmd):
		cmd = concurrencyRe.ReplaceAllString(cmd, "--concurrency=1")
	case strings.Contains(cmd, " -- "):
		// a turbo flag after `--` would go to the tasks, not to turbo
		cmd = strings.Replace(cmd, " -- ", " --concurrency=1 -- ", 1)
	default:
		cmd += " --concurrency=1"
	}
	allTests := true
	for _, task := range strings.Fields(m[1]) {
		if !strings.Contains(task, "test") {
			allTests = false
		}
	}
	if allTests && !strings.Contains(cmd, "maxWorkers") {
		if strings.Contains(cmd, " -- ") {
			cmd += fmt.Sprintf(" --maxWorkers=%d", workers)
		} else {
			cmd += fmt.Sprintf(" -- --maxWorkers=%d", workers)
		}
	}
	return cmd, true
}
