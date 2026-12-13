package runcore

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

func TestProcessStartTimeSelf(t *testing.T) {
	start, ok := ProcessStartTime(os.Getpid())
	if !ok {
		t.Fatal("ProcessStartTime(self) not ok")
	}
	if since := time.Since(start); since < 0 || since > time.Hour {
		t.Fatalf("ProcessStartTime(self) = %v, not within the last hour (since=%v)", start, since)
	}
}

// A pid that has exited and been reaped resolves to nothing, as do the pids no
// user process can hold.
func TestProcessStartTimeGonePID(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run a short-lived child: %v", err)
	}
	if st, ok := ProcessStartTime(cmd.ProcessState.Pid()); ok {
		t.Fatalf("ProcessStartTime(reaped pid %d) = %v, want not ok", cmd.ProcessState.Pid(), st)
	}
	for _, pid := range []int{0, -1} {
		if st, ok := ProcessStartTime(pid); ok {
			t.Errorf("ProcessStartTime(%d) = %v, want not ok", pid, st)
		}
	}
}

// psLstartOld is the pre-phase-3 reader, kept verbatim as the parity oracle:
// `ps -o lstart=` with its fields re-joined by single spaces, parsed in local
// time. ok=false when ps is not on this platform.
func psLstartOld(t *testing.T, pid int) (time.Time, bool) {
	t.Helper()
	if _, err := exec.LookPath("ps"); err != nil {
		t.Logf("no ps on this platform: parity not checked")
		return time.Time{}, false
	}
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "lstart=").Output()
	if err != nil {
		t.Fatalf("ps lstart for pid %d: %v", pid, err)
	}
	ts, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(strings.Fields(string(out)), " "), time.Local)
	if err != nil {
		t.Fatalf("parse ps lstart %q: %v", out, err)
	}
	return ts, true
}

// startTolerance is how far the in-process start time may sit from ps's. On
// darwin both read the same kinfo p_starttime, so they agree to the second.
// procps on linux derives boot time from "now − uptime" at each call rather
// than /proc/stat's btime, which can put its lstart one second off either way.
func startTolerance() int64 {
	if runtime.GOOS == "linux" {
		return 1
	}
	return 0
}

// The in-process start time agrees with `ps -o lstart=` to the second, for
// this test process and for a freshly spawned child.
func TestProcessStartTimeParityWithPS(t *testing.T) {
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = child.Wait()
	})

	for name, pid := range map[string]int{"self": os.Getpid(), "sleep child": child.Process.Pid} {
		want, ok := psLstartOld(t, pid)
		if !ok {
			return
		}
		got, ok := ProcessStartTime(pid)
		if !ok {
			t.Fatalf("%s: ProcessStartTime(%d) not ok", name, pid)
		}
		if d := got.Unix() - want.Unix(); d < -startTolerance() || d > startTolerance() {
			t.Errorf("%s: ProcessStartTime(%d) = %v, ps lstart = %v (Δ %ds)", name, pid, got, want, d)
		}
	}
}

// Resolving a start time spawns no child process.
func TestProcessStartTimeSpawnsNothing(t *testing.T) {
	before := runcoreSpawns()
	for i := 0; i < 5; i++ {
		if _, ok := ProcessStartTime(os.Getpid()); !ok {
			t.Fatal("ProcessStartTime(self) not ok")
		}
	}
	if d := runcoreSpawns() - before; d != 0 {
		t.Errorf("ProcessStartTime spawned %d processes over 5 calls, want 0", d)
	}
}

// runcoreSpawns sums the spawn counter over runcore's own ps sites.
func runcoreSpawns() int64 {
	var n int64
	for site, c := range spawncount.Snapshot().Sites {
		if strings.HasPrefix(site, "runcore.ps") {
			n += c
		}
	}
	return n
}
