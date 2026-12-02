package api

import "github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"

// TreeStatser is the process-tree watchdog as the API reads it: the latest
// sample of one session's tree (processes, test workers, RSS).
type TreeStatser interface {
	Stats(sessionUUID string) (procbudget.TreeStats, bool)
}

// watchdogStats is the daemon's watchdog; nil until attached (the CLI, tests),
// which reads as "no stats for any session". sessionProcTree reads it into
// sessionDTO.procTree (session_proctree.go).
var watchdogStats TreeStatser

// AttachWatchdog hands the daemon's process-tree watchdog to the API.
func AttachWatchdog(w TreeStatser) { watchdogStats = w }
