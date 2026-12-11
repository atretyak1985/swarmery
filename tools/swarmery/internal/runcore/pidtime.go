package runcore

import (
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// lstartLayout matches `ps -o lstart=` with its fields re-joined by single
// spaces (ps pads the day-of-month to two characters with an extra space,
// which strings.Fields/strings.Join collapses).
const lstartLayout = "Mon Jan 2 15:04:05 2006"

// execPSLstart runs `ps -o lstart= -p <pid>`, a seam for tests.
var execPSLstart = func(pid int) ([]byte, error) {
	return spawncount.Command("runcore.ps-lstart", "ps", "-o", "lstart=", "-p", strconv.Itoa(pid)).Output()
}

// ProcessStartTime resolves pid's current start time — the same identity
// stamp procbudget's watchdog reads elsewhere, so a lease acquired for one
// process and reaped for a pid the OS recycled never collide: ok is false
// when the pid is gone, `ps` fails, or its output cannot be parsed.
func ProcessStartTime(pid int) (time.Time, bool) {
	out, err := execPSLstart(pid)
	if err != nil {
		return time.Time{}, false
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(lstartLayout, strings.Join(strings.Fields(s), " "), time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
