//go:build linux

package procinfo

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// clockTicks is USER_HZ, the unit of /proc/<pid>/stat's starttime. It is 100 on
// every mainstream linux ABI; reading sysconf(_SC_CLK_TCK) would need cgo.
const clockTicks = 100

var ttyDirs = []string{"/dev", "/dev/pts"}

func getOS(pid int) (Proc, error) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return Proc{}, ErrNotFound
	}
	p, ok := parseStat(pid, string(raw))
	if !ok {
		return Proc{}, ErrNotFound
	}
	return p, nil
}

func allOS() ([]Proc, error) {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	out := make([]Proc, 0, len(ents))
	for _, de := range ents {
		pid, convErr := strconv.Atoi(de.Name())
		if convErr != nil || pid <= 0 {
			continue
		}
		if p, err := getOS(pid); err == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

// parseStat reads /proc/<pid>/stat. comm (field 2) is parenthesised and may
// itself hold spaces and parentheses, so the fields after it are counted from
// the LAST ')'.
func parseStat(pid int, s string) (Proc, bool) {
	l, r := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if l < 0 || r < l {
		return Proc{}, false
	}
	f := strings.Fields(s[r+1:])
	// f[0]=state(3) f[1]=ppid(4) f[4]=tty_nr(7) … f[19]=starttime(22)
	if len(f) < 20 {
		return Proc{}, false
	}
	ppid, err1 := strconv.Atoi(f[1])
	tty, err2 := strconv.ParseInt(f[4], 10, 64)
	ticks, err3 := strconv.ParseUint(f[19], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return Proc{}, false
	}
	boot, ok := bootTime()
	if !ok {
		return Proc{}, false
	}
	p := Proc{
		PID:     pid,
		PPID:    ppid,
		Start:   time.Unix(boot+int64(ticks/clockTicks), 0),
		Stopped: f[0] == "T",
		Zombie:  f[0] == "Z" || f[0] == "X",
		Comm:    s[l+1 : r],
	}
	if tty != 0 {
		p.TTY, p.HasTTY = uint64(uint32(tty)), true
	}
	return p, true
}

var boot struct {
	once sync.Once
	sec  int64
	ok   bool
}

// bootTime is /proc/stat's btime: fixed for the life of the system, so a
// process's start time computed from it never drifts between reads (procps's
// own "now − uptime" can move by a second from one call to the next).
func bootTime() (int64, bool) {
	boot.once.Do(func() {
		f, err := os.Open("/proc/stat")
		if err != nil {
			return
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if v, found := strings.CutPrefix(sc.Text(), "btime "); found {
				if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
					boot.sec, boot.ok = n, true
				}
				return
			}
		}
	})
	return boot.sec, boot.ok
}

// commandOS is the stat comm — what linux's `ps -o comm=` prints.
func commandOS(p Proc) string { return p.Comm }

// rdev is the device number in the kernel's "new" encoding, the one
// /proc/<pid>/stat's tty_nr uses: for every real terminal (major < 4096,
// minor < 2^20) it equals glibc's makedev, which Stat_t.Rdev holds.
func rdev(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(uint32(st.Rdev)), true
}
