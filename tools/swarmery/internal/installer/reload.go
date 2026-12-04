package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// ReloadLabel names the transient launchd job that restarts the daemon on a
// reinstall. It is a job of its OWN, not a child process of the installer,
// because a reinstall is very often run from a dock terminal the daemon spawned
// (daemon → bash → claude → make → `swarmery install`), and the bootout tears
// that tree down. A Setsid'd child escaped the process-group kills
// (termMgr.CloseAll) but NOT a ppid-tree kill: on 2026-12-04 the helper logged
// its bootout and then died within ~5s, before its first bootstrap attempt,
// leaving the service unregistered. launchd itself was ruled out — a Setsid'd
// child of a job survives that job's bootout, even one started from inside the
// job — which leaves the session above it tearing down its command's process
// tree when the dock terminal closed. A separate job has launchd as its
// parent and none of the session's env, so no pgid kill, ppid-tree kill or
// SWARMERY_RUN_SESSION reap reaches it.
const ReloadLabel = Label + ".reload"

// The helper needs at most ~5s (unregister polls) + ~25s (bootstrap retries);
// the installer waits a little longer for its verdict. The installer surviving
// that long is a courtesy — when the bootout kills the installer itself, the
// helper carries on and its outcome is in ReloadLogPath.
const (
	reloadWaitPolls   = 90
	reloadWaitDelay   = 500 * time.Millisecond
	reloadSubmitTries = 5
)

// ReloadPlistPath lives OUTSIDE ~/Library/LaunchAgents on purpose: a plist
// there is loaded at every login, and this job must run only when an install
// submits it.
func (s *System) ReloadPlistPath() string {
	return filepath.Join(s.Home, ".swarmery", "run", ReloadLabel+".plist")
}

func (s *System) reloadTarget() string { return s.domain() + "/" + ReloadLabel }

// ReloadPlist renders the one-shot job: `swarmery service-reload --log <log>`,
// run once at load and never kept alive. launchd does not pass the installer's
// environment to the job, so HOME (os.UserHomeDir) and a PATH that finds
// launchctl/plutil are baked in. stdout is dropped because service-reload
// already mirrors every line into the log; stderr goes there for panics.
func ReloadPlist(binPath, logPath, home string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>service-reload</string>
		<string>--log</string>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<false/>
	<key>StandardOutPath</key>
	<string>/dev/null</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
	<key>EnvironmentVariables</key>
	<dict>
		<key>HOME</key>
		<string>%s</string>
		<key>PATH</key>
		<string>/usr/bin:/bin:/usr/sbin:/sbin</string>
	</dict>
</dict>
</plist>
`, ReloadLabel, xmlEscape(binPath), xmlEscape(logPath), xmlEscape(logPath), xmlEscape(home))
}

// submitReload is the production System.Detach on macOS: it registers the
// reload job (clearing a finished one left by an earlier install first) and
// waits for its verdict.
func (s *System) submitReload() error {
	dir := filepath.Dir(s.ReloadPlistPath())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if err := os.WriteFile(s.ReloadPlistPath(), []byte(ReloadPlist(s.BinPath(), s.ReloadLogPath(), s.Home)), 0o644); err != nil {
		return fmt.Errorf("write reload plist: %w", err)
	}
	// A finished helper stays registered (inactive), and a label can be
	// bootstrapped only once — drop it. Not registered → error, ignored.
	_, _ = s.Run.Run("launchctl", "bootout", s.reloadTarget())

	var out string
	var err error
	for attempt := 1; attempt <= reloadSubmitTries; attempt++ {
		if attempt > 1 {
			s.sleep(bootstrapDelay(attempt))
		}
		if out, err = s.Run.Run("launchctl", "bootstrap", s.domain(), s.ReloadPlistPath()); err == nil {
			return s.awaitReload()
		}
	}
	// Nothing was booted out yet: the daemon still runs the previous binary.
	return fmt.Errorf("submit restart job %s: %v\n%s\nthe daemon still runs the previous binary; restart it with:\n  launchctl kickstart -k %s",
		ReloadLabel, err, out, s.serviceTarget())
}

// awaitReload polls the reload job until it has run and exited, and turns its
// exit code into the install's result.
func (s *System) awaitReload() error {
	for i := 0; i < reloadWaitPolls; i++ {
		s.sleep(reloadWaitDelay)
		out, err := s.Run.Run("launchctl", "print", s.reloadTarget())
		if err != nil || parseLaunchdField(out, "state") == "running" {
			continue
		}
		if runs, _ := strconv.Atoi(parseLaunchdField(out, "runs")); runs < 1 {
			continue
		}
		if code := parseLaunchdField(out, "last exit code"); code != "0" {
			return fmt.Errorf("service restart job %s exited with %q (details: %s)", ReloadLabel, code, s.ReloadLogPath())
		}
		return nil
	}
	fmt.Fprintf(s.Out, "restart job %s still running after %s — it carries on by itself; outcome in %s\n",
		ReloadLabel, time.Duration(reloadWaitPolls)*reloadWaitDelay, s.ReloadLogPath())
	return nil
}
