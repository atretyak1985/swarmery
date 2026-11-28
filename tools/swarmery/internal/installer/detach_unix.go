//go:build unix

package installer

import (
	"fmt"
	"io"
	"os/exec"
	"syscall"
)

// reloadCmd builds the detached restart helper: the freshly installed binary
// re-entered as `swarmery service-reload`, in a NEW session (Setsid). A new
// session means a new process group with no controlling terminal, so neither
// the daemon's shutdown (termMgr.CloseAll signals each dock terminal's
// process group) nor a closing terminal (SIGHUP) reaches it — the bootstrap
// still runs after the process that started it is gone.
func reloadCmd(bin, logPath string, out io.Writer) *exec.Cmd {
	cmd := exec.Command(bin, "service-reload", "--log", logPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd
}

// detachedRestart returns a System.Detach that runs reloadCmd and waits for
// it, so an install that is NOT killed still reports the helper's outcome and
// exit status as before.
func detachedRestart(bin, logPath string, out io.Writer) func() error {
	return func() error {
		if err := reloadCmd(bin, logPath, out).Run(); err != nil {
			return fmt.Errorf("service restart helper failed: %w (details: %s)", err, logPath)
		}
		return nil
	}
}
