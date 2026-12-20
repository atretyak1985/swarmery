package runcore

import (
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// exitSignal names the signal that killed the child behind ee ("SIGTERM"), or
// "" when it exited with a status of its own.
func exitSignal(ee *exec.ExitError) string {
	if ee == nil || ee.ProcessState == nil {
		return ""
	}
	ws, ok := ee.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() {
		return ""
	}
	return SignalName(ws.Signal())
}

// SignalName is the `SIG…` form of sig ("SIGTERM"), falling back to the
// numeric form for a signal the platform table does not name.
func SignalName(sig syscall.Signal) string {
	if name := unix.SignalName(sig); name != "" {
		return name
	}
	return "signal " + strconv.Itoa(int(sig))
}
