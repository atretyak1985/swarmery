package hoststat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
)

func proc(pid, ppid int, cpu float64, rssKB int64, command string) procbudget.Proc {
	return procbudget.Proc{PID: pid, PPID: ppid, PGID: pid, CPUPct: cpu, RSSKB: rssKB, Start: "s", Command: command}
}

func TestGroup_DaemonSessionsOther(t *testing.T) {
	procs := []procbudget.Proc{
		proc(1, 0, 0, 1000, "/sbin/launchd"),
		proc(10, 1, 5.0, 200_000, "/usr/local/bin/swarmery -port 7777"),       // daemon
		proc(20, 10, 1.0, 50_000, "/Users/x/.local/bin/claude -p phase-doc"),  // session root
		proc(21, 20, 40.0, 300_000, "node .../jest-worker/processChild.js"),   // session worker
		proc(30, 1, 2.0, 10_000, "mdworker_shared --flag"),                    // other
		proc(31, 1, 3.0, 20_000, "mdworker_shared --other"),                   // other, same name
		proc(32, 1, 0.5, 5_000, "/usr/bin/sshd: --secret-looking-token=abcd"), // other
	}
	sessions := []procbudget.SessionRoot{{UUID: "u1", PID: 20}}

	g := Group(procs, 10, sessions)

	if g.Daemon.CPUPct != 5.0 || g.Daemon.RSSMB != int(200_000>>10) {
		t.Errorf("daemon = %+v", g.Daemon)
	}
	if len(g.Sessions) != 1 {
		t.Fatalf("sessions = %+v", g.Sessions)
	}
	su := g.Sessions[0]
	if su.UUID != "u1" || su.Procs != 2 || su.CPUPct != 41.0 {
		t.Errorf("session = %+v", su)
	}
	if su.Workers != 1 {
		t.Errorf("session workers = %d, want 1 (jest-worker)", su.Workers)
	}

	if g.TotalCPUPct != 5.0+41.0 {
		t.Errorf("total cpu = %v", g.TotalCPUPct)
	}

	var mdworker *OtherGroup
	for i := range g.Other {
		if g.Other[i].Name == "mdworker_shared" {
			mdworker = &g.Other[i]
		}
	}
	if mdworker == nil || mdworker.Count != 2 {
		t.Fatalf("mdworker_shared group = %+v (other=%+v)", mdworker, g.Other)
	}
}

func TestGroup_NeverLeaksCommandLines(t *testing.T) {
	const secret = "sk-ultrasecrettoken1234567890"
	procs := []procbudget.Proc{
		proc(10, 1, 1, 1000, "/usr/local/bin/swarmery"),
		proc(50, 1, 99.0, 1000, "node run.js --token="+secret),
	}
	g := Group(procs, 10, nil)

	blob := fmt.Sprintf("%+v", g)
	if strings.Contains(blob, secret) {
		t.Fatalf("Grouped leaked a command-line secret: %s", blob)
	}
	if len(g.Other) != 1 || g.Other[0].Name != "node" {
		t.Errorf("other = %+v", g.Other)
	}
}

func TestGroup_OtherTopLimitedAndSortedByCPU(t *testing.T) {
	var procs []procbudget.Proc
	procs = append(procs, proc(1, 0, 0, 0, "/sbin/launchd"))
	procs = append(procs, proc(10, 1, 0, 0, "/usr/local/bin/swarmery"))
	names := []string{"a", "b", "c", "d", "e", "f", "g"}
	for i, n := range names {
		procs = append(procs, proc(100+i, 1, float64(i+1), 0, n))
	}
	g := Group(procs, 10, nil)
	if len(g.Other) != otherTop {
		t.Fatalf("other len = %d, want %d", len(g.Other), otherTop)
	}
	for i := 1; i < len(g.Other); i++ {
		if g.Other[i].CPUPct > g.Other[i-1].CPUPct {
			t.Errorf("other not sorted by CPU desc: %+v", g.Other)
		}
	}
	if g.Other[0].Name != "g" {
		t.Errorf("highest-cpu group = %+v, want g", g.Other[0])
	}
}
