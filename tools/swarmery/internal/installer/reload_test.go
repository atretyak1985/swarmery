package installer

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// fakeReloadJob scripts launchctl for the reload job: bootstrap fails
// bootstrapFails times, then each `print` returns the next scripted state
// (the last one repeats).
type fakeReloadJob struct {
	calls          []string
	bootstrapFails int
	prints         []string
}

func (f *fakeReloadJob) Run(name string, args ...string) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	switch args[0] {
	case "bootout":
		return "No such process", fmt.Errorf("exit status 3")
	case "bootstrap":
		if f.bootstrapFails > 0 {
			f.bootstrapFails--
			return "Bootstrap failed: 5: Input/output error", fmt.Errorf("exit status 5")
		}
		return "", nil
	case "print":
		if len(f.prints) == 0 {
			return "Could not find service", fmt.Errorf("exit status 113")
		}
		out := f.prints[0]
		if len(f.prints) > 1 {
			f.prints = f.prints[1:]
		}
		return out, nil
	}
	return "", fmt.Errorf("unexpected %v", args)
}

func reloadSystem(t *testing.T, f *fakeReloadJob) *System {
	t.Helper()
	return &System{Home: t.TempDir(), UID: "501", Run: f, Out: io.Discard, Sleep: func(time.Duration) {}}
}

const (
	jobRunning  = "state = running\nruns = 1\nlast exit code = (never exited)\n"
	jobExitedOK = "state = not running\nruns = 1\nlast exit code = 0\n"
	jobExitedKO = "state = not running\nruns = 1\nlast exit code = 1\n"
)

// TestSubmitReloadRunsAsOwnLaunchdJob is the regression guard: the restart
// must be a launchd job of its own (so the daemon's bootout cannot end it), its
// plist must live outside LaunchAgents (never loaded at login), and a finished
// job from an earlier install is cleared before the new bootstrap.
func TestSubmitReloadRunsAsOwnLaunchdJob(t *testing.T) {
	f := &fakeReloadJob{prints: []string{jobRunning, jobExitedOK}}
	s := reloadSystem(t, f)
	if err := s.submitReload(); err != nil {
		t.Fatalf("submitReload: %v", err)
	}
	if want := "launchctl bootout gui/501/" + ReloadLabel; f.calls[0] != want {
		t.Errorf("first call = %q, want %q", f.calls[0], want)
	}
	if want := "launchctl bootstrap gui/501 " + s.ReloadPlistPath(); f.calls[1] != want {
		t.Errorf("second call = %q, want %q", f.calls[1], want)
	}
	if strings.Contains(s.ReloadPlistPath(), "LaunchAgents") {
		t.Errorf("reload plist %s would load at every login", s.ReloadPlistPath())
	}
	body, err := os.ReadFile(s.ReloadPlistPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<string>" + ReloadLabel + "</string>", "<string>service-reload</string>",
		"<string>" + s.ReloadLogPath() + "</string>", "<key>KeepAlive</key>\n\t<false/>", "<string>" + s.Home + "</string>"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("reload plist lacks %q", want)
		}
	}
	for _, c := range f.calls {
		if strings.Contains(c, "gui/501/"+Label+" ") || strings.HasSuffix(c, "gui/501/"+Label) {
			t.Errorf("installer touched the daemon job itself: %q (the helper owns that)", c)
		}
	}
}

func TestSubmitReloadSurfacesHelperFailure(t *testing.T) {
	s := reloadSystem(t, &fakeReloadJob{prints: []string{jobExitedKO}})
	err := s.submitReload()
	if err == nil || !strings.Contains(err.Error(), `exited with "1"`) {
		t.Errorf("err = %v, want the helper's exit code", err)
	}
}

func TestSubmitReloadRetriesBootstrap(t *testing.T) {
	f := &fakeReloadJob{bootstrapFails: 2, prints: []string{jobExitedOK}}
	if err := reloadSystem(t, f).submitReload(); err != nil {
		t.Fatalf("submitReload: %v", err)
	}
}

// TestSubmitReloadBootstrapFailureLeavesDaemonUp: when the job cannot be
// submitted nothing was booted out, and the error says so.
func TestSubmitReloadBootstrapFailureLeavesDaemonUp(t *testing.T) {
	f := &fakeReloadJob{bootstrapFails: reloadSubmitTries}
	err := reloadSystem(t, f).submitReload()
	if err == nil || !strings.Contains(err.Error(), "still runs the previous binary") {
		t.Errorf("err = %v", err)
	}
}

// TestSubmitReloadOutlivedWaitIsNotAFailure: a helper still running when the
// installer stops waiting carries on by itself.
func TestSubmitReloadOutlivedWaitIsNotAFailure(t *testing.T) {
	if err := reloadSystem(t, &fakeReloadJob{prints: []string{jobRunning}}).submitReload(); err != nil {
		t.Errorf("submitReload = %v, want nil", err)
	}
}

// TestReloadWaitOutlastsHelper: the installer waits at least as long as the
// helper's own unregister + bootstrap windows.
func TestReloadWaitOutlastsHelper(t *testing.T) {
	var helper time.Duration = time.Duration(unregisterPolls) * unregisterDelay
	for a := 2; a <= bootstrapAttempts; a++ {
		helper += bootstrapDelay(a)
	}
	if wait := time.Duration(reloadWaitPolls) * reloadWaitDelay; wait <= helper {
		t.Errorf("installer waits %s, helper may take %s", wait, helper)
	}
}
