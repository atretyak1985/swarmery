package hoststat

import (
	"path"
	"sort"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
)

// otherTop bounds the "everything else" group the dashboard shows.
const otherTop = 5

// DaemonUsage is the daemon's own process.
type DaemonUsage struct {
	CPUPct float64
	RSSMB  int
}

// SessionUsage is one tracked session's process tree.
type SessionUsage struct {
	UUID    string
	CPUPct  float64
	RSSMB   int
	Procs   int
	Workers int
}

// OtherGroup is every process on the host that is neither the daemon nor part
// of a tracked session's tree, grouped by command basename (never the full
// command line, which can carry secrets in its arguments).
type OtherGroup struct {
	Name   string
	Count  int
	CPUPct float64
	RSSMB  int
}

// Grouped is one snapshot's process view: what Swarmery itself uses (Daemon,
// Sessions, their sum in Total*) and what the rest of the host is doing
// (Other, top otherTop by CPU%).
type Grouped struct {
	Daemon      DaemonUsage
	Sessions    []SessionUsage
	Other       []OtherGroup
	TotalCPUPct float64
	TotalRSSMB  int
}

// Group classifies one ps snapshot into Swarmery's own processes (the daemon
// itself, plus every tracked session's tree) and everything else. It takes no
// `ps` call of its own — procs is the watchdog's shared snapshot
// (procbudget.Watchdog.LastSnapshot), read once per tick.
func Group(procs []procbudget.Proc, daemonPID int, sessions []procbudget.SessionRoot) Grouped {
	claimed := make(map[int]bool, len(procs))
	var g Grouped

	for _, p := range procs {
		if p.PID == daemonPID {
			g.Daemon = DaemonUsage{CPUPct: p.CPUPct, RSSMB: int(p.RSSKB >> 10)}
			claimed[p.PID] = true
			break
		}
	}

	sorted := append([]procbudget.SessionRoot(nil), sessions...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].UUID < sorted[j].UUID })
	for _, sr := range sorted {
		if sr.PID <= 1 {
			continue
		}
		tree := procbudget.Tree(procs, sr.PID, nil)
		su := SessionUsage{UUID: sr.UUID}
		for _, p := range tree {
			su.CPUPct += p.CPUPct
			su.RSSMB += int(p.RSSKB >> 10)
			su.Procs++
			claimed[p.PID] = true
		}
		for _, c := range procbudget.Commands(tree, sr.PID) {
			su.Workers += c.Workers
		}
		g.Sessions = append(g.Sessions, su)
	}

	byName := map[string]*OtherGroup{}
	var names []string
	for _, p := range procs {
		if claimed[p.PID] {
			continue
		}
		name := commandName(p.Command)
		og, ok := byName[name]
		if !ok {
			og = &OtherGroup{Name: name}
			byName[name] = og
			names = append(names, name)
		}
		og.Count++
		og.CPUPct += p.CPUPct
		og.RSSMB += int(p.RSSKB >> 10)
	}
	sort.Strings(names) // deterministic before the CPU sort breaks ties
	other := make([]OtherGroup, len(names))
	for i, n := range names {
		other[i] = *byName[n]
	}
	sort.SliceStable(other, func(i, j int) bool { return other[i].CPUPct > other[j].CPUPct })
	if len(other) > otherTop {
		other = other[:otherTop]
	}
	g.Other = other

	g.TotalCPUPct = g.Daemon.CPUPct
	g.TotalRSSMB = g.Daemon.RSSMB
	for _, su := range g.Sessions {
		g.TotalCPUPct += su.CPUPct
		g.TotalRSSMB += su.RSSMB
	}
	return g
}

// commandName is the process's basename only — never argv, which routinely
// carries a phase document or a secret-looking flag value.
func commandName(command string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(command), " ")
	if first == "" {
		return "?"
	}
	return path.Base(first)
}
