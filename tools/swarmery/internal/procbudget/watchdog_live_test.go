package procbudget

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The live test drives the real watchdog — real ps, real env-tag scan, real
// signals — against processes THIS TEST starts, and nothing else:
//
//	fake claude (/bin/bash script, own process group, tagged with uuid A)
//	├── offender: bash -c (its own group, as Claude Code starts a Bash-tool
//	│   shell) running 4 helpers named "jest-worker"          ← must be stopped
//	└── innocent: one helper named "dev-server" (no runner)   ← must survive
//	untagged sibling: a helper named "jest-worker", outside the tree
//	foreign sibling:  a helper named "jest-worker", tagged with uuid B
//
// The processes the watchdog must leave alone are this test binary re-executed
// in helper mode rather than /bin/sleep: macOS hides an Apple platform binary's
// environment from the process table, so a tagged /bin/sleep could not be told
// apart from an untagged one (same reason as internal/runcore's reap tests).
// The four workers it must stop ARE `sleep`: they are members by ancestry, not
// by tag, and a -race test binary takes seconds to tear down its shadow memory
// on exit — long enough to read as "still alive" at the 6 s mark. `exec -a`
// gives every process the argv[0] the runner table classifies.

const helperEnv = "PROCBUDGET_TEST_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "sleep" {
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func liveUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// liveEnv is this process's env with any inherited session tag removed (the
// test itself may run inside a tagged session), plus extra.
func liveEnv(extra ...string) []string {
	var out []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SWARMERY_RUN_SESSION=") && !strings.HasPrefix(kv, helperEnv+"=") {
			out = append(out, kv)
		}
	}
	return append(append(out, helperEnv+"=sleep"), extra...)
}

// startLive starts cmd in its own process group and kills that group when the
// test ends — every process signalled by the cleanup is one this test started.
func startLive(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	return pid
}

func readPid(t *testing.T, file string) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(file); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 1 {
				return pid
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no pid in %s", file)
	return 0
}

// alive reports whether pid is still the process with the given start stamp
// (a zombie counts as gone).
func alive(t *testing.T, pr Proc) bool {
	t.Helper()
	still, _, err := verifyAlive([]Proc{pr})
	if err != nil {
		t.Fatal(err)
	}
	return len(still) == 1
}

func find(procs []Proc, pid int) (Proc, bool) {
	for _, p := range procs {
		if p.PID == pid {
			return p, true
		}
	}
	return Proc{}, false
}

func TestWatchdogLive_StopsOnlyTheOffendingCommand(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("ps-based watchdog: darwin and linux only")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	uuidA, uuidB := liveUUID(t), liveUUID(t)

	untaggedCmd := exec.Command(bash, "-c", `exec -a jest-worker "$0"`, exe)
	untaggedCmd.Env = liveEnv()
	untagged := startLive(t, untaggedCmd)
	foreignCmd := exec.Command(bash, "-c", `exec -a jest-worker "$0"`, exe)
	foreignCmd.Env = liveEnv("SWARMERY_RUN_SESSION=" + uuidB)
	foreign := startLive(t, foreignCmd)

	script := `set -m
"$BASH" -c 'for i in 1 2 3 4; do (exec -a jest-worker sleep 300) & done; wait' &
echo $! > "$DIR/offender.pid"
set +m
(exec -a dev-server "$EXE") &
echo $! > "$DIR/innocent.pid"
wait
`
	claudeCmd := exec.Command(bash, "-c", script)
	claudeCmd.Env = liveEnv("SWARMERY_RUN_SESSION="+uuidA, "EXE="+exe, "DIR="+dir, "BASH="+bash)
	claude := startLive(t, claudeCmd)
	offender := readPid(t, filepath.Join(dir, "offender.pid"))
	innocent := readPid(t, filepath.Join(dir, "innocent.pid"))

	// Wait until the offender's four workers are up, so the watchdog's first two
	// samples both see the breach.
	var procs []Proc
	var cmd Command
	deadline := time.Now().Add(15 * time.Second)
	for {
		if procs, err = Snapshot(context.Background()); err != nil {
			t.Fatal(err)
		}
		cmd = Command{}
		for _, c := range Commands(Tree(procs, claude, nil), claude) {
			if c.Shell.PID == offender {
				cmd = c
			}
		}
		if cmd.Workers == 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("offender %d never showed 4 workers: %+v", offender, cmd)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if cmd.Shell.PGID != offender {
		t.Fatalf("offender shell does not lead its own group: %+v", cmd.Shell)
	}
	survivors := map[string]int{"fake claude": claude, "innocent command": innocent, "untagged sibling": untagged, "foreign-tagged sibling": foreign}
	survivorProcs := map[string]Proc{}
	for name, pid := range survivors {
		pr, ok := find(procs, pid)
		if !ok {
			t.Fatalf("%s (pid %d) not running before the watchdog started", name, pid)
		}
		survivorProcs[name] = pr
	}

	var (
		logMu sync.Mutex
		logs  []string
	)
	logged := func() []string {
		logMu.Lock()
		defer logMu.Unlock()
		return append([]string(nil), logs...)
	}
	w := New(Config{
		RunDir: dir,
		Logf: func(f string, a ...any) {
			logMu.Lock()
			defer logMu.Unlock()
			logs = append(logs, fmt.Sprintf(f, a...))
		},
	})
	w.Track(uuidA, claude, Budgets{Workers: 2})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	start := time.Now()
	go func() { w.Run(ctx); close(done) }()
	defer func() {
		cancel()
		<-done
	}()

	var killedAfter time.Duration
	for {
		gone := true
		for _, pr := range cmd.Procs {
			if alive(t, pr) {
				gone = false
			}
		}
		if gone {
			killedAfter = time.Since(start)
			break
		}
		if time.Since(start) > 6*time.Second {
			st, ok := w.Stats(uuidA)
			now, _ := Snapshot(context.Background())
			var still []string
			for _, pr := range Tree(now, claude, nil) {
				still = append(still, fmt.Sprintf("%d/%d/%d %q", pr.PID, pr.PPID, pr.PGID, pr.Command))
			}
			t.Fatalf("offending subtree still alive %s after the watchdog started; stats=%+v (%v); tree now: %v; logs: %v",
				time.Since(start), st, ok, still, logged())
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	<-done
	t.Logf("offending subtree (%d processes, group %d) stopped %s after the watchdog started", len(cmd.Procs), offender, killedAfter.Round(time.Millisecond))

	for name, pr := range survivorProcs {
		if !alive(t, pr) {
			t.Errorf("%s (pid %d) did not survive", name, pr.PID)
		}
	}

	f, err := os.Open(filepath.Join(dir, uuidA, EventsFile))
	if err != nil {
		t.Fatalf("no event file: %v; logs: %v", err, logged())
	}
	defer f.Close()
	var lines []map[string]any
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("bad event line %q: %v", sc.Text(), err)
		}
		lines = append(lines, m)
	}
	if len(lines) != 1 {
		t.Fatalf("event lines = %d, want exactly one: %v", len(lines), lines)
	}
	ev := lines[0]
	if ev["limit"] != LimitWorkers || ev["observed"] != float64(4) || ev["budget"] != float64(2) {
		t.Errorf("event = %v", ev)
	}
	if r, _ := ev["rerun"].(string); !strings.Contains(r, "at most 2 workers") {
		t.Errorf("event rerun = %q", r)
	}
	if _, err := os.Stat(filepath.Join(dir, uuidB)); !os.IsNotExist(err) {
		t.Errorf("an event dir exists for the foreign session: %v", err)
	}
}
