package runcore

import (
	"sync/atomic"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// ProcTracker is the process-tree watchdog as a spawn sees it — in the daemon,
// the one *procbudget.Watchdog main.go builds. A run is registered with its
// session budget right after its claude process starts, and removed after the
// teardown (drain + escaped-process reap) is done.
type ProcTracker interface {
	Track(sessionUUID string, claudePID int, b procbudget.Budgets)
	Untrack(sessionUUID string)
}

// The watchdog is process-wide, like the session budget it enforces: every
// engine spawns through ClaudeRunner.Start (or is adopted through Adopter), so
// one seam here reaches all of them without threading a field through each
// engine's runner struct.
var procTracker atomic.Pointer[trackerBox]

type trackerBox struct{ t ProcTracker }

// SetProcTracker installs the daemon's watchdog; nil removes it. Without one,
// spawns are not tracked at all (the CLI, tests).
func SetProcTracker(t ProcTracker) {
	if t == nil {
		procTracker.Store(nil)
		return
	}
	procTracker.Store(&trackerBox{t: t})
}

// Budgets is the session budget as the watchdog enforces it: each rule that
// is off ("off", or no RAM reading for the memory rule) is a zero.
func (b SessionBudget) Budgets() procbudget.Budgets {
	return procbudget.Budgets{Workers: b.Workers, MemMB: b.MemMB, CmdTimeout: b.Timeout}
}

// trackRun registers a started run with the watchdog and returns its Untrack.
// Only a canonical session uuid is tracked — the same rule as the env tag
// (procreap.ValidUUID): it is what names the run's limit-event file and what
// proves an escaped process is the run's.
func trackRun(sessionUUID string, pid int, b SessionBudget) (untrack func()) {
	box := procTracker.Load()
	if box == nil || pid <= 1 || !procreap.ValidUUID(sessionUUID) {
		return func() {}
	}
	box.t.Track(sessionUUID, pid, b.Budgets())
	return func() { box.t.Untrack(sessionUUID) }
}
