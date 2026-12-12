package procinfo

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGetSelf(t *testing.T) {
	p, err := Get(os.Getpid())
	if err != nil {
		t.Fatalf("Get(self): %v", err)
	}
	if p.PID != os.Getpid() || p.PPID != os.Getppid() {
		t.Errorf("Get(self) pid/ppid = %d/%d, want %d/%d", p.PID, p.PPID, os.Getpid(), os.Getppid())
	}
	if since := time.Since(p.Start); since < 0 || since > time.Hour {
		t.Errorf("Get(self).Start = %v, not within the last hour", p.Start)
	}
	if p.Start.Nanosecond() != 0 {
		t.Errorf("Start %v carries sub-second precision; ps resolution is the second", p.Start)
	}
	if p.Zombie || p.Stopped {
		t.Errorf("Get(self) zombie=%v stopped=%v", p.Zombie, p.Stopped)
	}
	if got, err := time.ParseInLocation(LstartLayout, p.Lstart(), time.Local); err != nil || !got.Equal(p.Start) {
		t.Errorf("Lstart %q does not round-trip to %v (%v)", p.Lstart(), p.Start, err)
	}
	if strings.Contains(p.Lstart(), "  ") {
		t.Errorf("Lstart %q has a double space; ps fields are re-joined by single spaces", p.Lstart())
	}
	if c := Command(p); c == "" {
		t.Error("Command(self) is empty")
	}
}

func TestGetGoneAndInvalid(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run a short-lived child: %v", err)
	}
	for _, pid := range []int{cmd.ProcessState.Pid(), 0, -3} {
		if _, err := Get(pid); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%d) err = %v, want ErrNotFound", pid, err)
		}
	}
}

func TestAllHoldsSelfAndParent(t *testing.T) {
	all, err := All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	seen := map[int]Proc{}
	for _, p := range all {
		seen[p.PID] = p
	}
	self, ok := seen[os.Getpid()]
	if !ok {
		t.Fatalf("All (%d procs) lacks this process", len(all))
	}
	if one, err := Get(os.Getpid()); err != nil || one.Start != self.Start || one.PPID != self.PPID {
		t.Errorf("All's row %+v disagrees with Get's %+v (%v)", self, one, err)
	}
	if _, ok := seen[os.Getppid()]; !ok {
		t.Error("All lacks the parent process")
	}
}

func TestTTYNameWithoutTerminal(t *testing.T) {
	if n := TTYName(Proc{HasTTY: false, TTY: 5}); n != "" {
		t.Errorf("TTYName(no tty) = %q, want empty", n)
	}
	// A device no terminal has is unknown, and stays unknown without a rescan
	// storm: the second lookup is answered from the negative cache.
	const bogus = 0xfffffff0
	if n := TTYName(Proc{HasTTY: true, TTY: bogus}); n != "" {
		t.Errorf("TTYName(bogus device) = %q, want empty", n)
	}
	ttys.Lock()
	_, cached := ttys.unknown[bogus]
	ttys.Unlock()
	if !cached {
		t.Error("an unknown device was not remembered")
	}
	if n := TTYName(Proc{HasTTY: true, TTY: bogus}); n != "" {
		t.Errorf("TTYName(bogus device) second time = %q, want empty", n)
	}
}
