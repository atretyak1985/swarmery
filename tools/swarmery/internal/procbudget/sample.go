// Package procbudget is the daemon's process-tree watchdog: every two seconds
// it samples the process tree of each Swarmery session — how many test workers
// it runs, how much memory the tree holds, how long the current test or build
// command has been running — and, when a session stays over its budget for two
// samples in a row, stops the ONE Bash-tool command subtree that caused it and
// writes a limit event the session's notice hook turns into a message.
//
// Ownership is proven, never guessed (D-7, D-12): a process belongs to a session
// only if it descends from the session's claude pid (a ppid walk over one
// snapshot) or carries the session's SWARMERY_RUN_SESSION=<uuid> env tag
// (procreap.Find). Never by name, cwd or command line — a worker's argv routinely
// names the main checkout, because node_modules are symlinked into worktrees.
// The claude pid itself, the daemon and anything outside the tree are never
// signalled, and every pid's start time is re-read right before a signal so a
// recycled pid is skipped.
//
// The package is CGO-free: it reads the process table with one `ps` call per
// tick for all sessions.
package procbudget

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// Proc is one process-table row.
type Proc struct {
	PID, PPID, PGID int
	RSSKB           int64
	// CPUPct is ps's %cpu column — hoststat's host-wide and per-group CPU
	// grouping reads this off the one shared snapshot instead of a second ps
	// call (phase-2-host-metrics-api, SC "no second ps call per tick").
	CPUPct  float64
	Elapsed time.Duration
	// Start is the process start time exactly as `ps -o lstart=` prints it
	// (whitespace-normalised) — the identity stamp of the PID-reuse guard: a pid
	// whose Start changed is a different process.
	Start   string
	Command string
}

// maxCommandBytes bounds a sampled command line. A phase run's argv embeds a
// whole phase document; classification only ever needs the first words.
const maxCommandBytes = 4096

// psColumns is the one snapshot every tick takes. lstart is five words
// ("Wed Dec  2 09:30:01 2026") under the C locale, which psEnv forces.
const psColumns = "pid=,ppid=,pgid=,rss=,pcpu=,etime=,lstart=,command="

// fixedWords is how many whitespace-separated words precede lstart: pid,
// ppid, pgid, rss, pcpu, etime.
const fixedWords = 6

// lstartWords is how many whitespace-separated words lstart prints.
const lstartWords = 5

// psEnv is the environment of every ps call: the C locale keeps lstart's
// weekday and month names, and so its word count, fixed.
func psEnv() []string { return append(os.Environ(), "LC_ALL=C") }

// Snapshot reads the whole process table in one `ps` call. -ww turns off ps's
// width truncation (a truncated line would hide the words that classify it).
func Snapshot(ctx context.Context) ([]Proc, error) {
	cmd := spawncount.CommandContext(ctx, "procbudget.ps-snapshot", "ps", "-A", "-ww", "-o", psColumns)
	cmd.Env = psEnv()
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("procbudget: ps: %w", err)
	}
	procs := ParsePS(out)
	if len(procs) == 0 {
		return nil, errors.New("procbudget: ps: no parsable rows")
	}
	return procs, nil
}

// ParsePS parses `ps -o pid=,ppid=,pgid=,rss=,pcpu=,etime=,lstart=,command=`
// output. A row that does not parse is skipped, never guessed at.
func ParsePS(out []byte) []Proc {
	var procs []Proc
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		if p, ok := parsePSLine(sc.Text()); ok {
			procs = append(procs, p)
		}
	}
	return procs
}

func parsePSLine(line string) (Proc, bool) {
	words, rest := splitWords(line, fixedWords+lstartWords)
	if len(words) < fixedWords+lstartWords {
		return Proc{}, false
	}
	var p Proc
	var err error
	if p.PID, err = strconv.Atoi(words[0]); err != nil || p.PID <= 0 {
		return Proc{}, false
	}
	if p.PPID, err = strconv.Atoi(words[1]); err != nil || p.PPID < 0 {
		return Proc{}, false
	}
	if p.PGID, err = strconv.Atoi(words[2]); err != nil || p.PGID < 0 {
		return Proc{}, false
	}
	if p.RSSKB, err = strconv.ParseInt(words[3], 10, 64); err != nil || p.RSSKB < 0 {
		return Proc{}, false
	}
	// pcpu: skipped (left at 0) rather than rejecting the row — some ps builds
	// print a transient "-" for a just-reaped pid, and CPUPct is advisory only.
	if v, err := strconv.ParseFloat(words[4], 64); err == nil && v >= 0 {
		p.CPUPct = v
	}
	if p.Elapsed, err = ParseEtime(words[5]); err != nil {
		return Proc{}, false
	}
	p.Start = strings.Join(words[fixedWords:fixedWords+lstartWords], " ")
	rest = strings.TrimSpace(rest)
	if len(rest) > maxCommandBytes {
		rest = rest[:maxCommandBytes]
	}
	p.Command = rest
	return p, true
}

// splitWords returns the first n whitespace-separated words of s and the
// remainder after them (its own spacing kept).
func splitWords(s string, n int) ([]string, string) {
	words := make([]string, 0, n)
	for len(words) < n {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			break
		}
		end := strings.IndexAny(s, " \t")
		if end < 0 {
			words = append(words, s)
			s = ""
			break
		}
		words = append(words, s[:end])
		s = s[end:]
	}
	return words, s
}

// ParseEtime parses ps's elapsed-time column in every form it prints:
// "ss" (some Linux builds), "mm:ss", "hh:mm:ss" and "d-hh:mm:ss".
func ParseEtime(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("procbudget: empty etime")
	}
	var days int64
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.ParseInt(d, 10, 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("procbudget: etime %q: bad days", s)
		}
		days, s = n, rest
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 || (days > 0 && len(parts) != 3) {
		return 0, fmt.Errorf("procbudget: etime %q: unexpected shape", s)
	}
	var secs int64
	for _, part := range parts {
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil || n < 0 || part == "" {
			return 0, fmt.Errorf("procbudget: etime %q: bad field %q", s, part)
		}
		secs = secs*60 + n
	}
	return time.Duration(days*86400+secs) * time.Second, nil
}

// identity is one live process as the PID-reuse guard re-reads it.
type identity struct {
	PGID  int
	Stat  string // ps STAT; a leading Z is a zombie, already dead
	Start string
}

// readIdentities re-reads pgid, stat and lstart for pids with one `ps -p`
// call. A pid that is gone is simply absent from the result.
func readIdentities(pids []int) (map[int]identity, error) {
	out := map[int]identity{}
	if len(pids) == 0 {
		return out, nil
	}
	list := make([]string, len(pids))
	for i, p := range pids {
		list[i] = strconv.Itoa(p)
	}
	cmd := spawncount.Command("procbudget.ps-verify", "ps", "-o", "pid=,pgid=,stat=,lstart=", "-p", strings.Join(list, ","))
	cmd.Env = psEnv()
	raw, err := cmd.Output()
	if err != nil {
		// ps exits non-zero when some or all of the pids are gone; the rows it
		// did print are still exact. Only a ps that never ran is a failure.
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return nil, fmt.Errorf("procbudget: ps -p: %w", err)
		}
	}
	return parseIdentities(raw), nil
}

// parseIdentities parses `ps -o pid=,pgid=,stat=,lstart=` rows.
func parseIdentities(raw []byte) map[int]identity {
	out := map[int]identity{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		words, _ := splitWords(sc.Text(), 3+lstartWords)
		if len(words) < 3+lstartWords {
			continue
		}
		pid, err1 := strconv.Atoi(words[0])
		pgid, err2 := strconv.Atoi(words[1])
		if err1 != nil || err2 != nil {
			continue
		}
		out[pid] = identity{PGID: pgid, Stat: words[2], Start: strings.Join(words[3:3+lstartWords], " ")}
	}
	return out
}
