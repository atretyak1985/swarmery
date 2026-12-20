package runcore

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"
)

// SC-2: a child killed by a signal is reported by that signal's name.
func TestExitSignal(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on PATH")
	}
	err := exec.Command("sh", "-c", "kill -TERM $$").Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("run = %v, want an exit error", err)
	}
	if got := exitSignal(ee); got != "SIGTERM" {
		t.Errorf("exitSignal = %q, want SIGTERM", got)
	}

	err = exec.Command("sh", "-c", "exit 3").Run()
	if !errors.As(err, &ee) {
		t.Fatalf("run = %v, want an exit error", err)
	}
	if got := exitSignal(ee); got != "" {
		t.Errorf("exitSignal(exit 3) = %q, want empty", got)
	}
	if got := SignalName(syscall.SIGKILL); got != "SIGKILL" {
		t.Errorf("SignalName(SIGKILL) = %q", got)
	}
}
