package runcore

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// The escaped-process teardown, driven through real processes. The long-lived
// subjects are this test binary re-executed in helper mode rather than
// /bin/sleep: macOS hides an Apple platform binary's environment from the
// process table, so a tagged /bin/sleep could not be told apart from an untagged
// one. Every process signalled here is one this test started (through the fake
// claude script), and every session uuid is freshly minted.

const runcoreHelperEnv = "RUNCORE_TEST_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(runcoreHelperEnv) == "sleep" {
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func helperExe(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// gone polls until pid no longer exists (a zombie briefly awaiting its new
// parent still answers signal 0, hence the poll).
func gone(pid int) bool {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func cleanupPid(t *testing.T, pid int) {
	t.Cleanup(func() {
		if syscall.Kill(pid, 0) == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
}

// escapeScript is a fake claude that starts the helper in a NEW process group
// (job control) — out of procgroup.Drain's reach — records its pid, then either
// exits at once (wait=false) or blocks until it is killed.
func escapeScript(t *testing.T, pidFile, prefix string, wait bool) func() (string, error) {
	exe := helperExe(t)
	body := "set -m\n" + prefix + runcoreHelperEnv + "=sleep '" + exe + "' >/dev/null 2>&1 &\necho $! > " + pidFile + "\n"
	if wait {
		body += "wait\n"
	}
	return fakeBin(t, body)
}

func runAndStop(t *testing.T, spec Spec, pidFile string) int {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := (ClaudeRunner{Engine: "test"}).Start(ctx, spec); err != nil {
			t.Errorf("Start: %v", err)
		}
	}()
	pid := waitForPid(t, pidFile)
	cleanupPid(t, pid)
	time.Sleep(100 * time.Millisecond) // the helper is exec'd and its env is in place
	cancel()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("Start did not return after cancellation")
	}
	return pid
}

// The child env carries the session tag — and only a canonical uuid's.
func TestStart_TagsChildEnvWithSessionUUID(t *testing.T) {
	uuid := NewUUID()
	t.Setenv(procreap.Tag, "inherited-from-the-daemon")
	res, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: uuid, Cwd: t.TempDir(), Timeout: 30 * time.Second,
		Bin:           fakeBin(t, `printf '%s' "${`+procreap.Tag+`-absent}"`+"\n"),
		CaptureStdout: true,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if res.Output != uuid {
		t.Errorf("child saw %s=%q, want %q", procreap.Tag, res.Output, uuid)
	}

	res, err = ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: "not-a-uuid", Cwd: t.TempDir(), Timeout: 30 * time.Second,
		Bin:           fakeBin(t, `printf '%s' "${`+procreap.Tag+`-absent}"`+"\n"),
		CaptureStdout: true,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if res.Output != "absent" {
		t.Errorf("a non-uuid session leaked a tag into the child: %q", res.Output)
	}
}

// The stop path: a cancelled run's escaped, tagged descendant is gone once Start
// returns.
func TestStart_StopReapsEscapedTaggedDescendant(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "helper.pid")
	pid := runAndStop(t, Spec{
		Prompt: "p", SessionUUID: NewUUID(), Cwd: dir, Timeout: 30 * time.Second,
		Bin: escapeScript(t, pidFile, "", true),
	}, pidFile)
	if !gone(pid) {
		t.Errorf("escaped descendant %d survived a stopped run", pid)
	}
}

// Natural exit: no cancel, so no tree snapshot — the tag alone must find the
// orphan the run left behind.
func TestStart_NaturalExitReapsEscapedTaggedOrphan(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "helper.pid")
	if _, err := (ClaudeRunner{Engine: "test"}).Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: NewUUID(), Cwd: dir, Timeout: 30 * time.Second,
		// Give the helper a moment to exec before the fake claude exits.
		Bin: fakeBin(t, "set -m\n"+runcoreHelperEnv+"=sleep '"+helperExe(t)+"' >/dev/null 2>&1 &\necho $! > "+pidFile+"\nsleep 0.2\n"),
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	pid := waitForPid(t, pidFile)
	cleanupPid(t, pid)
	if !gone(pid) {
		t.Errorf("tagged orphan %d outlived a run that exited normally", pid)
	}
}

// Addendum: a descendant that escaped the group AND cleared its environment
// carries no tag — the stop-time tree snapshot is what proves it was the run's.
func TestStart_StopReapsUntaggedEscapedDescendantViaTreeSnapshot(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "helper.pid")
	pid := runAndStop(t, Spec{
		Prompt: "p", SessionUUID: NewUUID(), Cwd: dir, Timeout: 30 * time.Second,
		Bin: escapeScript(t, pidFile, "env -i ", true),
	}, pidFile)
	if !gone(pid) {
		t.Errorf("untagged escaped descendant %d survived a stopped run", pid)
	}
}

// Negative: a process this test started OUTSIDE the run — untagged, its argv
// naming the run's own cwd — is never signalled by the run's teardown.
func TestStart_ReapSparesUntaggedProcessesNamingTheWorktree(t *testing.T) {
	dir := t.TempDir()
	bystander := startBystander(t, dir)

	if _, err := (ClaudeRunner{Engine: "test"}).Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: NewUUID(), Cwd: dir, Timeout: 30 * time.Second,
		Bin: fakeBin(t, "exit 0\n"),
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if syscall.Kill(bystander, 0) != nil {
		t.Errorf("bystander %d (untagged, argv names the worktree) was signalled", bystander)
	}
}

func startBystander(t *testing.T, dir string) int {
	t.Helper()
	p, err := os.StartProcess(helperExe(t), []string{helperExe(t), dir, "/Volumes/Work/swarmery"}, &os.ProcAttr{
		Env:   append(procreap.WithTag(os.Environ(), ""), runcoreHelperEnv+"=sleep"),
		Files: []*os.File{nil, nil, nil},
		Sys:   &syscall.SysProcAttr{Setpgid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = p.Kill()
		_, _ = p.Wait()
	})
	return p.Pid
}
