package runcore

import (
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procinfo"
)

// ProcessStartTime resolves pid's current start time — the same identity
// stamp procbudget's watchdog reads elsewhere, so a lease acquired for one
// process and reaped for a pid the OS recycled never collide: ok is false
// when the pid is gone (or a zombie) or cannot be read.
//
// It reads the kernel directly (procinfo: kinfo_proc on darwin, /proc on
// linux) — no `ps` child per call — and keeps ps's resolution: the second, in
// local time, as `ps -o lstart=` printed it before.
func ProcessStartTime(pid int) (time.Time, bool) {
	p, err := procinfo.Get(pid)
	if err != nil || p.Zombie {
		return time.Time{}, false
	}
	return p.Start, true
}
