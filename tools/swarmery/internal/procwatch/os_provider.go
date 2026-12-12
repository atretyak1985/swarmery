package procwatch

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procinfo"
)

// OsProvider is the real Provider. Liveness (Info, IsOrphaned, IsDetached)
// reads the kernel in-process through procinfo — the same fields
// `ps -o lstart=,ppid=,tty=,stat=,comm=` printed, without forking a ps per
// question. MatchByDir reads the process table in-process too and only asks
// for the working directories of processes whose command is the claude binary.
type OsProvider struct{}

// live reads pid, treating a free pid and a zombie alike as gone.
func live(pid int) (procinfo.Proc, bool) {
	p, err := procinfo.Get(pid)
	if err != nil || p.Zombie {
		return procinfo.Proc{}, false
	}
	return p, true
}

func (OsProvider) Info(pid int) (*ProcInfo, error) {
	p, ok := live(pid)
	if !ok {
		return nil, nil // process gone
	}
	return &ProcInfo{
		PID:       pid,
		StartTime: p.Lstart(),
		Command:   procinfo.Command(p),
		TTY:       procinfo.TTYName(p),
	}, nil
}

func (OsProvider) IsOrphaned(pid int) (bool, error) {
	p, ok := live(pid)
	if !ok {
		return false, nil
	}
	return p.PPID == 1 || !p.HasTTY, nil
}

// IsDetached reports whether pid is stopped (ps STAT contains "T") with no
// controlling tty. A stopped process that still has a live tty (Ctrl+Z in an
// ordinary terminal) is reachable with `fg` and is not detached.
func (OsProvider) IsDetached(pid int) (bool, error) {
	p, ok := live(pid)
	if !ok {
		return false, nil
	}
	return p.Stopped && !p.HasTTY, nil
}

// isDetachedStat is the classification `ps -o stat=,tty=` reduces to: stopped
// ("T") and no controlling tty ("??" or empty). IsDetached answers the same
// from kinfo; the ps parity tests use this table as their oracle.
func isDetachedStat(stat, tty string) bool {
	noTTY := tty == "??" || tty == ""
	return strings.Contains(stat, "T") && noTTY
}

// isClaudeBinary is the MatchByDir candidate test: the command's base name is
// "claude" — the CLI however it was installed (native binary behind a
// versioned symlink, node with process.title "claude"). A path that merely
// contains the word (the desktop app's helpers under Claude.app) is not one.
func isClaudeBinary(command string) bool {
	return strings.EqualFold(filepath.Base(command), "claude")
}

// dirScanTTL is how long one claude-cwd scan answers MatchByDir: every unbound
// session of a heuristicMatch pass (one Ticker tick, every 30 s) shares a single
// process-table read and at most one cwd lookup, instead of one per session.
const dirScanTTL = 2 * time.Second

var dirScan struct {
	mu   sync.Mutex
	at   time.Time
	cwds map[int]string
	err  error
}

// claudeCwds maps every live claude process to its working directory, reusing
// a scan younger than dirScanTTL.
func claudeCwds() (map[int]string, error) {
	dirScan.mu.Lock()
	defer dirScan.mu.Unlock()
	if !dirScan.at.IsZero() && time.Since(dirScan.at) < dirScanTTL {
		return dirScan.cwds, dirScan.err
	}
	all, err := procinfo.All()
	var cwds map[int]string
	if err == nil {
		var pids []int
		for _, p := range all {
			if p.Zombie || !isClaudeBinary(procinfo.Command(p)) {
				continue
			}
			pids = append(pids, p.PID)
		}
		cwds = cwdsOf(pids)
	}
	dirScan.at, dirScan.cwds, dirScan.err = time.Now(), cwds, err
	return cwds, err
}

// MatchByDir returns the pids of claude processes whose working directory
// contains dir, in ascending order.
func (OsProvider) MatchByDir(dir string) ([]int, error) {
	cwds, err := claudeCwds()
	if err != nil {
		return nil, err
	}
	var matched []int
	for pid, cwd := range cwds {
		if strings.Contains(cwd, dir) {
			matched = append(matched, pid)
		}
	}
	sort.Ints(matched)
	return matched, nil
}
