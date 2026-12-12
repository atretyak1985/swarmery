// Package procinfo reads one process's identity — start time, parent, terminal,
// run state and command — straight from the kernel: sysctl kinfo_proc and
// kern.procargs2 on darwin, /proc on linux. No ps, no child process.
//
// It exists so the daemon's hot liveness paths (runcore's lease identity,
// procwatch's per-session checks) answer exactly what `ps -o
// lstart=,ppid=,tty=,stat=,comm=` used to answer without forking a copy of the
// daemon for every question. The package is CGO-free; any other platform
// reports ErrUnsupported.
package procinfo

import (
	"errors"
	"time"
)

// ErrNotFound means no live process holds the pid.
var ErrNotFound = errors.New("procinfo: no such process")

// ErrUnsupported means this platform has no in-process reader.
var ErrUnsupported = errors.New("procinfo: not supported on this platform")

// LstartLayout is `ps -o lstart=` with its fields re-joined by single spaces
// (ps pads the day of the month; strings.Fields collapses it).
const LstartLayout = "Mon Jan 2 15:04:05 2006"

// Proc is one process as the kernel reports it.
type Proc struct {
	PID  int
	PPID int
	// Start is the process's start time to the second, in local time — the
	// resolution `ps -o lstart=` prints and every stored identity stamp uses.
	Start time.Time
	// TTY is the controlling terminal's device number; HasTTY is false when
	// the process has none (ps prints "??" on darwin, "?" on linux).
	TTY    uint64
	HasTTY bool
	// Stopped is ps's STAT "T" (SIGSTOP / Ctrl+Z); Zombie is "Z".
	Stopped bool
	Zombie  bool
	// Comm is the kernel's accounting name (p_comm / stat comm), at most 16
	// bytes. On darwin it is the exec'd FILE's name — a versioned binary
	// behind a symlink shows its version, not "claude" — so Command, not
	// Comm, is what ps -o comm= prints.
	Comm string
}

// Lstart formats Start exactly as `ps -o lstart=` prints it, fields joined
// by single spaces.
func (p Proc) Lstart() string { return p.Start.Format(LstartLayout) }

// Get reads pid's identity. ErrNotFound when the pid is free (or not
// positive); a zombie is returned with Zombie set.
func Get(pid int) (Proc, error) {
	if pid <= 0 {
		return Proc{}, ErrNotFound
	}
	return getOS(pid)
}

// All reads the whole process table in one pass.
func All() ([]Proc, error) { return allOS() }

// Command is what `ps -o comm=` prints for p: on darwin the process's argv[0]
// (kern.procargs2), falling back to Comm when the arguments cannot be read
// (another user's process); on linux the stat comm.
func Command(p Proc) string { return commandOS(p) }

// TTYName is p's controlling terminal as ps names it, relative to /dev
// ("ttys004", "pts/3"), or "" when it has none or the device is unknown.
func TTYName(p Proc) string {
	if !p.HasTTY {
		return ""
	}
	return ttyName(p.TTY)
}
