package procwatch

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// OsProvider is the real Provider using ps and lsof on macOS/Linux.
type OsProvider struct{}

func (OsProvider) Info(pid int) (*ProcInfo, error) {
	out, err := spawncount.Command("procwatch.ps-info", "ps", "-p", strconv.Itoa(pid), "-o", "pid=,lstart=,tty=,comm=").Output()
	if err != nil {
		return nil, nil // process gone — ps exits non-zero when PID not found
	}
	fields := strings.Fields(string(bytes.TrimSpace(out)))
	// lstart on macOS: "Mon Jan  2 15:04:05 2006" = 5 tokens after pid
	// pid(1) + lstart(5) + tty(1) + comm(1+) = at least 8 tokens
	if len(fields) < 8 {
		return nil, fmt.Errorf("procwatch: ps: unexpected output for pid %d: %q", pid, string(out))
	}
	startTime := strings.Join(fields[1:6], " ")
	tty := fields[6]
	if tty == "??" {
		tty = "" // ps's own "no controlling tty" marker — normalize to absent
	}
	command := strings.Join(fields[7:], " ")
	return &ProcInfo{PID: pid, StartTime: startTime, Command: command, TTY: tty}, nil
}

func (OsProvider) IsOrphaned(pid int) (bool, error) {
	out, err := spawncount.Command("procwatch.ps-ppid", "ps", "-p", strconv.Itoa(pid), "-o", "ppid=,tty=").Output()
	if err != nil {
		return false, nil
	}
	fields := strings.Fields(string(bytes.TrimSpace(out)))
	if len(fields) < 2 {
		return false, nil
	}
	ppid, _ := strconv.Atoi(fields[0])
	tty := fields[1]
	return ppid == 1 || tty == "??" || tty == "", nil
}

// IsDetached reports whether pid is stopped (ps STAT contains "T") with no
// controlling tty. A stopped process that still has a live tty (Ctrl+Z in an
// ordinary terminal) is reachable with `fg` and is not detached.
func (OsProvider) IsDetached(pid int) (bool, error) {
	out, err := spawncount.Command("procwatch.ps-stat", "ps", "-p", strconv.Itoa(pid), "-o", "stat=,tty=").Output()
	if err != nil {
		return false, nil
	}
	fields := strings.Fields(string(bytes.TrimSpace(out)))
	if len(fields) < 2 {
		return false, nil
	}
	return isDetachedStat(fields[0], fields[1]), nil
}

// isDetachedStat is the pure classification `ps -o stat=,tty=` is reduced to —
// factored out so the STAT/tty table is unit-testable without shelling out.
func isDetachedStat(stat, tty string) bool {
	noTTY := tty == "??" || tty == ""
	return strings.Contains(stat, "T") && noTTY
}

func (OsProvider) MatchByDir(dir string) ([]int, error) {
	// Step 1: find PIDs of processes whose command contains "claude"
	out, err := spawncount.Command("procwatch.ps-all", "ps", "-A", "-o", "pid=,comm=").Output()
	if err != nil {
		return nil, fmt.Errorf("procwatch: ps -A: %w", err)
	}
	var candidates []int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if !strings.Contains(strings.ToLower(fields[1]), "claude") {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		candidates = append(candidates, pid)
	}

	// Step 2: check each candidate's cwd via lsof
	var matched []int
	for _, pid := range candidates {
		cwdOut, err := spawncount.Command("procwatch.lsof-cwd", "lsof", "-a", "-p", strconv.Itoa(pid), "-d", "cwd", "-F", "n").Output()
		if err != nil {
			continue
		}
		if strings.Contains(string(cwdOut), dir) {
			matched = append(matched, pid)
		}
	}
	return matched, nil
}
