package procwatch

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// The subjects these tests read are this process and children it starts: this
// test binary re-executed in helper mode (exec'd through a symlink when a test
// needs a process "named" something) and /bin/sleep. Nothing else is touched.

const procwatchHelperEnv = "PROCWATCH_TEST_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(procwatchHelperEnv) == "sleep" {
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func havePS(t *testing.T) bool {
	t.Helper()
	if _, err := exec.LookPath("ps"); err != nil {
		t.Logf("no ps on this platform: parity not checked")
		return false
	}
	return true
}

// psCols runs `ps -p <pid> -o <cols>` and returns its whitespace fields.
func psCols(t *testing.T, pid int, cols string) []string {
	t.Helper()
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", cols).Output()
	if err != nil {
		t.Fatalf("ps -o %s for pid %d: %v", cols, pid, err)
	}
	return strings.Fields(string(out))
}

// normTTY is ps's "no controlling terminal" marker ("??" on darwin, "?" on
// linux) reduced to "".
func normTTY(tty string) string {
	if tty == "??" || tty == "?" {
		return ""
	}
	return tty
}

// psInfo is the pre-phase-3 Info, reading `ps -o pid=,lstart=,tty=,comm=`
// exactly as the old provider did, as the parity oracle.
func psInfo(t *testing.T, pid int) ProcInfo {
	t.Helper()
	f := psCols(t, pid, "pid=,lstart=,tty=,comm=")
	if len(f) < 8 {
		t.Fatalf("ps info for pid %d: short output %q", pid, f)
	}
	return ProcInfo{PID: pid, StartTime: strings.Join(f[1:6], " "), TTY: normTTY(f[6]), Command: strings.Join(f[7:], " ")}
}

const lstartLayout = "Mon Jan 2 15:04:05 2006"

// sameStart compares two lstart strings: exactly on darwin (both come from the
// same kinfo p_starttime); within a second on linux, where procps derives the
// boot time from "now − uptime" per call instead of /proc/stat's btime.
func sameStart(t *testing.T, got, want string) bool {
	t.Helper()
	if runtime.GOOS != "linux" {
		return got == want
	}
	g, err1 := time.ParseInLocation(lstartLayout, got, time.Local)
	w, err2 := time.ParseInLocation(lstartLayout, want, time.Local)
	if err1 != nil || err2 != nil {
		return false
	}
	d := g.Unix() - w.Unix()
	return d >= -1 && d <= 1
}

func startHelper(t *testing.T, path, dir string) int {
	t.Helper()
	cmd := exec.Command(path)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), procwatchHelperEnv+"=sleep")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper %s: %v", path, err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd.Process.Pid
}

func startSleep(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd.Process.Pid
}

// Info, IsOrphaned and IsDetached answer what ps answers, for this process, a
// re-executed copy of it and a /bin/sleep child.
func TestOsProviderParityWithPS(t *testing.T) {
	if !havePS(t) {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pids := map[string]int{
		"self":   os.Getpid(),
		"helper": startHelper(t, exe, t.TempDir()),
		"sleep":  startSleep(t),
	}
	var p OsProvider
	for name, pid := range pids {
		want := psInfo(t, pid)
		got, err := p.Info(pid)
		if err != nil || got == nil {
			t.Fatalf("%s: Info(%d) = %v, %v", name, pid, got, err)
		}
		if got.PID != pid {
			t.Errorf("%s: Info.PID = %d, want %d", name, got.PID, pid)
		}
		if !sameStart(t, got.StartTime, want.StartTime) {
			t.Errorf("%s: Info.StartTime = %q, ps lstart = %q", name, got.StartTime, want.StartTime)
		}
		if got.TTY != want.TTY {
			t.Errorf("%s: Info.TTY = %q, ps tty = %q", name, got.TTY, want.TTY)
		}
		if g := strings.Join(strings.Fields(got.Command), " "); g != want.Command {
			t.Errorf("%s: Info.Command = %q, ps comm = %q", name, got.Command, want.Command)
		}

		f := psCols(t, pid, "ppid=,tty=,stat=")
		if len(f) < 3 {
			t.Fatalf("%s: ps ppid/tty/stat: %q", name, f)
		}
		ppid, _ := strconv.Atoi(f[0])
		tty := normTTY(f[1])
		wantOrphan := ppid == 1 || tty == ""
		if got, err := p.IsOrphaned(pid); err != nil || got != wantOrphan {
			t.Errorf("%s: IsOrphaned = %v, %v; ps (ppid=%d tty=%q) says %v", name, got, err, ppid, tty, wantOrphan)
		}
		wantDetached := isDetachedStat(f[2], tty)
		if got, err := p.IsDetached(pid); err != nil || got != wantDetached {
			t.Errorf("%s: IsDetached = %v, %v; ps (stat=%q tty=%q) says %v", name, got, err, f[2], tty, wantDetached)
		}
	}
}

// A stopped child is classified as ps classifies it: STAT "T", and detached
// exactly when it has no controlling terminal.
func TestOsProviderStoppedChildParityWithPS(t *testing.T) {
	if !havePS(t) {
		return
	}
	pid := startSleep(t)
	if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
		t.Fatalf("SIGSTOP %d: %v", pid, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGCONT) })

	var f []string
	deadline := time.Now().Add(5 * time.Second)
	for {
		f = psCols(t, pid, "stat=,tty=")
		if len(f) >= 2 && strings.Contains(f[0], "T") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %d never showed STAT T after SIGSTOP: %q", pid, f)
		}
		time.Sleep(20 * time.Millisecond)
	}
	want := isDetachedStat(f[0], normTTY(f[1]))
	got, err := OsProvider{}.IsDetached(pid)
	if err != nil || got != want {
		t.Errorf("IsDetached(stopped) = %v, %v; ps (stat=%q tty=%q) says %v", got, err, f[0], f[1], want)
	}
}

// A reaped pid is gone: Info answers nil, nil and the classifiers answer false.
func TestOsProviderGonePID(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run a short-lived child: %v", err)
	}
	pid := cmd.ProcessState.Pid()
	var p OsProvider
	if info, err := p.Info(pid); info != nil || err != nil {
		t.Errorf("Info(reaped %d) = %+v, %v; want nil, nil", pid, info, err)
	}
	if o, err := p.IsOrphaned(pid); o || err != nil {
		t.Errorf("IsOrphaned(reaped %d) = %v, %v; want false, nil", pid, o, err)
	}
	if d, err := p.IsDetached(pid); d || err != nil {
		t.Errorf("IsDetached(reaped %d) = %v, %v; want false, nil", pid, d, err)
	}
}

// Info, IsOrphaned and IsDetached read the kernel directly: no ps, no child
// process at all.
func TestOsProviderLivenessSpawnsNothing(t *testing.T) {
	before := procwatchSpawns()
	var p OsProvider
	for i := 0; i < 3; i++ {
		if info, err := p.Info(os.Getpid()); info == nil || err != nil {
			t.Fatalf("Info(self) = %v, %v", info, err)
		}
		_, _ = p.IsOrphaned(os.Getpid())
		_, _ = p.IsDetached(os.Getpid())
	}
	if d := procwatchSpawns() - before; d != 0 {
		t.Errorf("liveness checks spawned %d processes, want 0 (%v)", d, spawncount.Snapshot().Sites)
	}
}

func procwatchSpawns() int64 {
	var n int64
	for site, c := range spawncount.Snapshot().Sites {
		if strings.HasPrefix(site, "procwatch.") {
			n += c
		}
	}
	return n
}

// symlinkHelper makes dir/name point at this test binary, so a helper exec'd
// through it carries name as its argv[0] / command.
func symlinkHelper(t *testing.T, dir, name string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, name)
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	return link
}

func realDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// MatchByDir binds a cwd only to a process whose command IS the claude binary:
// a process that merely has "claude" somewhere in its path (an app helper, a
// "not-claude-helper") sitting in the same directory is not a candidate, so the
// match stays unambiguous.
func TestMatchByDirOnlyClaudeBinary(t *testing.T) {
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("lsof"); err != nil {
			t.Logf("no lsof: MatchByDir not checked")
			return
		}
	}
	bin := t.TempDir()
	cwd := realDir(t)
	claude := startHelper(t, symlinkHelper(t, bin, "claude"), cwd)
	_ = startHelper(t, symlinkHelper(t, bin, "not-claude-helper"), cwd)

	want := []int{claude}
	var got []int
	deadline := time.Now().Add(5 * time.Second)
	for {
		var err error
		got, err = OsProvider{}.MatchByDir(cwd)
		if err != nil {
			t.Fatalf("MatchByDir: %v", err)
		}
		if reflect.DeepEqual(got, want) || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MatchByDir(%s) = %v, want only the claude process %v", cwd, got, want)
	}
}

// One heuristic pass resolves several unbound sessions' directories with no ps
// and at most one lsof between them.
func TestMatchByDirSharesOneScanPerPass(t *testing.T) {
	dirs := []string{realDir(t), realDir(t), realDir(t)}
	for _, d := range dirs {
		_ = startHelper(t, symlinkHelper(t, t.TempDir(), "claude"), d)
	}
	snap := func() (ps, lsof int64) {
		s := spawncount.Snapshot().Sites
		for site, c := range s {
			switch {
			case strings.HasPrefix(site, "procwatch.ps"):
				ps += c
			case strings.HasPrefix(site, "procwatch.lsof"):
				lsof += c
			}
		}
		return ps, lsof
	}
	ps0, lsof0 := snap()
	for _, d := range dirs {
		if _, err := (OsProvider{}).MatchByDir(d); err != nil {
			t.Fatalf("MatchByDir(%s): %v", d, err)
		}
	}
	ps1, lsof1 := snap()
	if ps1 != ps0 {
		t.Errorf("MatchByDir spawned %d ps over 3 dirs, want 0", ps1-ps0)
	}
	if lsof1-lsof0 > 1 {
		t.Errorf("MatchByDir spawned %d lsof over 3 dirs of one pass, want at most 1", lsof1-lsof0)
	}
}

// A process with a controlling terminal: Info reports the terminal by the name
// ps prints, it is neither orphaned nor detached, and stopping it (Ctrl+Z in a
// live terminal) still does not make it detached.
func TestOsProviderTerminalChildParityWithPS(t *testing.T) {
	if !havePS(t) {
		return
	}
	master, slavePath := openPTY(t)
	_ = master
	slave, err := os.OpenFile(slavePath, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open %s: %v", slavePath, err)
	}
	defer slave.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), procwatchHelperEnv+"=sleep")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper on %s: %v", slavePath, err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	pid := cmd.Process.Pid

	var p OsProvider
	want := psInfo(t, pid)
	if want.TTY == "" {
		t.Fatalf("ps sees no terminal for pid %d on %s", pid, slavePath)
	}
	got, err := p.Info(pid)
	if err != nil || got == nil {
		t.Fatalf("Info(%d) = %v, %v", pid, got, err)
	}
	if got.TTY != want.TTY {
		t.Errorf("Info.TTY = %q, ps tty = %q (slave %s)", got.TTY, want.TTY, slavePath)
	}
	if !sameStart(t, got.StartTime, want.StartTime) {
		t.Errorf("Info.StartTime = %q, ps lstart = %q", got.StartTime, want.StartTime)
	}
	if o, err := p.IsOrphaned(pid); o || err != nil {
		t.Errorf("IsOrphaned(terminal child) = %v, %v; want false", o, err)
	}
	if d, err := p.IsDetached(pid); d || err != nil {
		t.Errorf("IsDetached(running terminal child) = %v, %v; want false", d, err)
	}

	if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
		t.Fatalf("SIGSTOP %d: %v", pid, err)
	}
	defer func() { _ = syscall.Kill(pid, syscall.SIGCONT) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		f := psCols(t, pid, "stat=")
		if len(f) > 0 && strings.Contains(f[0], "T") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %d never showed STAT T after SIGSTOP", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if d, err := p.IsDetached(pid); d || err != nil {
		t.Errorf("IsDetached(stopped terminal child) = %v, %v; want false (it can still be fg'd)", d, err)
	}
}
