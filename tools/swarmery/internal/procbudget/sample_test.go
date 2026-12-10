package procbudget

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestParseEtime(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"07", 7 * time.Second},
		{"00:00", 0},
		{"01:05", time.Minute + 5*time.Second},
		{"59:59", 59*time.Minute + 59*time.Second},
		{"01:02:03", time.Hour + 2*time.Minute + 3*time.Second},
		{"23:59:59", 23*time.Hour + 59*time.Minute + 59*time.Second},
		{"2-03:04:05", 2*24*time.Hour + 3*time.Hour + 4*time.Minute + 5*time.Second},
		{"  12:00 ", 12 * time.Minute},
	}
	for _, c := range cases {
		got, err := ParseEtime(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseEtime(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "x", "1:2:3:4", "-1:00", "a-01:02:03", "2-03:04", "1::2", "01:-2"} {
		if _, err := ParseEtime(bad); err == nil {
			t.Errorf("ParseEtime(%q) succeeded, want an error", bad)
		}
	}
}

func TestParsePS(t *testing.T) {
	out := strings.Join([]string{
		"  101     1   101  2048   0.0       01:05 Wed Dec  2 09:30:01 2026 /Users/x/.local/bin/claude -p --session-id u",
		"  202   101   202  1024   1.5    01:02:03 Wed Dec  2 08:28:00 2026 /bin/bash -c source snap && eval 'pnpm turbo run test' < /dev/null",
		"  303   202   202 51200  42.8  2-03:04:05 Mon Nov 30 06:26:00 2026 node /repo/node_modules/jest-worker/build/workers/processChild.js",
		"garbage line",
		"  404   303   202   abc   0.0       00:01 Wed Dec  2 09:30:01 2026 bad rss",
		"  505   303   202    10   0.0       00:01 Wed Dec  2",
		"",
		"  606   303   202    10   0.0       00:01 Wed Dec  2 09:30:01 2026",
	}, "\n")
	procs := ParsePS([]byte(out))
	if len(procs) != 4 {
		t.Fatalf("parsed %d rows, want 4: %+v", len(procs), procs)
	}
	p := procs[2]
	if p.PID != 303 || p.PPID != 202 || p.PGID != 202 || p.RSSKB != 51200 || p.CPUPct != 42.8 {
		t.Errorf("row 3 ids = %+v", p)
	}
	if p.Elapsed != 2*24*time.Hour+3*time.Hour+4*time.Minute+5*time.Second {
		t.Errorf("row 3 elapsed = %v", p.Elapsed)
	}
	if p.Start != "Mon Nov 30 06:26:00 2026" {
		t.Errorf("row 3 start = %q", p.Start)
	}
	if p.Command != "node /repo/node_modules/jest-worker/build/workers/processChild.js" {
		t.Errorf("row 3 command = %q", p.Command)
	}
	if procs[0].Start != "Wed Dec 2 09:30:01 2026" {
		t.Errorf("lstart not whitespace-normalised: %q", procs[0].Start)
	}
	if procs[3].PID != 606 || procs[3].Command != "" {
		t.Errorf("a row without a command = %+v", procs[3])
	}
}

func TestParsePS_ClipsLongCommands(t *testing.T) {
	long := "  7 1 7 1 0.0 00:01 Wed Dec  2 09:30:01 2026 claude " + strings.Repeat("x", 3*maxCommandBytes)
	procs := ParsePS([]byte(long))
	if len(procs) != 1 || len(procs[0].Command) != maxCommandBytes {
		t.Fatalf("command not clipped to %d: %d", maxCommandBytes, len(procs[0].Command))
	}
}

func TestParseIdentities(t *testing.T) {
	ids := parseIdentities([]byte("  10   10 Ss   Wed Dec  2 09:30:01 2026\n  11   10 Z    Wed Dec  2 09:30:02 2026\nbad\n"))
	if len(ids) != 2 {
		t.Fatalf("ids = %+v", ids)
	}
	if ids[10].PGID != 10 || ids[10].Stat != "Ss" || ids[10].Start != "Wed Dec 2 09:30:01 2026" {
		t.Errorf("ids[10] = %+v", ids[10])
	}
	if ids[11].Stat != "Z" {
		t.Errorf("ids[11] = %+v", ids[11])
	}
}

// The real ps: this test process is in the snapshot, with its own identity.
func TestSnapshot_SeesSelf(t *testing.T) {
	procs, err := Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var self *Proc
	for i := range procs {
		if procs[i].PID == os.Getpid() {
			self = &procs[i]
		}
	}
	if self == nil {
		t.Fatalf("own pid %d missing from %d rows", os.Getpid(), len(procs))
	}
	if self.PPID != os.Getppid() || self.Start == "" || self.RSSKB <= 0 {
		t.Errorf("self = %+v", *self)
	}
	// A child this test started and reaped: its pid exists no more.
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	deadPID := gone.Process.Pid
	ids, err := readIdentities([]int{os.Getpid(), deadPID})
	if err != nil {
		t.Fatal(err)
	}
	if ids[os.Getpid()].Start != self.Start {
		t.Errorf("identity start %q != snapshot start %q", ids[os.Getpid()].Start, self.Start)
	}
	if _, ok := ids[deadPID]; ok {
		t.Error("a reaped pid still has an identity")
	}
	if ids, err := readIdentities(nil); err != nil || len(ids) != 0 {
		t.Errorf("readIdentities(nil) = %v, %v", ids, err)
	}
}
