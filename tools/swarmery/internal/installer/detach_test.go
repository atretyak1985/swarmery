//go:build unix

package installer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestReinstallOfLiveServiceGoesThroughDetach: the regression this guards is
// the installer being killed between bootout and bootstrap (it ran inside a
// dock terminal the daemon's shutdown tears down). A reinstall over a
// registered service must hand the restart to Detach and issue NO bootout
// itself — the detached helper owns the whole bootout → bootstrap sequence.
func TestReinstallOfLiveServiceGoesThroughDetach(t *testing.T) {
	sys, fake, src := testSystem(t)
	if err := sys.Install(src, 0); err != nil {
		t.Fatalf("first install: %v", err)
	}
	detached := 0
	sys.Detach = func() error { detached++; return nil }

	if err := sys.Install(src, 0); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	if detached != 1 {
		t.Errorf("Detach calls = %d, want 1", detached)
	}
	if got := fake.count("bootout"); got != 0 {
		t.Errorf("bootout calls from the installer = %d, want 0 (the helper restarts)", got)
	}
	if _, err := os.Stat(sys.PlistPath()); err != nil {
		t.Errorf("plist must be written before the helper runs: %v", err)
	}
}

// TestFreshInstallBootstrapsInline: with nothing registered there is no daemon
// to kill the installer, so the bootstrap stays inline.
func TestFreshInstallBootstrapsInline(t *testing.T) {
	sys, fake, src := testSystem(t)
	sys.Detach = func() error { t.Fatal("Detach called for a fresh install"); return nil }
	if err := sys.Install(src, 0); err != nil {
		t.Fatalf("install: %v", err)
	}
	if !fake.registered || fake.count("bootstrap") != 1 {
		t.Errorf("registered=%v bootstraps=%d, want true/1", fake.registered, fake.count("bootstrap"))
	}
}

// TestDetachErrorSurfaces: a failed helper is the install's failure.
func TestDetachErrorSurfaces(t *testing.T) {
	sys, _, src := testSystem(t)
	if err := sys.Install(src, 0); err != nil {
		t.Fatalf("first install: %v", err)
	}
	boom := errors.New("helper exit 1")
	sys.Detach = func() error { return boom }
	if err := sys.Install(src, 0); !errors.Is(err, boom) {
		t.Errorf("install = %v, want %v", err, boom)
	}
}

// TestRestartIsTheHelpersSequence: what the helper runs — bootout of the live
// service, then bootstrap — leaves exactly one registration.
func TestRestartIsTheHelpersSequence(t *testing.T) {
	sys, fake, src := testSystem(t)
	if err := sys.Install(src, 0); err != nil {
		t.Fatalf("first install: %v", err)
	}
	if err := sys.Restart(); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if !fake.registered || fake.count("bootout") != 1 || fake.count("bootstrap") != 2 {
		t.Errorf("registered=%v bootouts=%d bootstraps=%d, want true/1/2",
			fake.registered, fake.count("bootout"), fake.count("bootstrap"))
	}
}

// TestReloadCmdRunsInOwnSession: the helper must escape the installer's
// process group — that is the entire fix.
func TestReloadCmdRunsInOwnSession(t *testing.T) {
	cmd := reloadCmd("/x/swarmery", "/x/reload.log", nil)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Fatal("reload helper must start with Setsid")
	}
	if got := strings.Join(cmd.Args[1:], " "); got != "service-reload --log /x/reload.log" {
		t.Errorf("args = %q", got)
	}
}

// TestNewServiceDarwinWiresDetach: production launchd wiring uses the helper.
func TestNewServiceDarwinWiresDetach(t *testing.T) {
	svc, err := newService("darwin", "/home/u", "501", &fakeLaunchd{}, os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	s := svc.(*System)
	if s.Detach == nil {
		t.Fatal("darwin service has no Detach")
	}
	if want := filepath.Join("/home/u", ".swarmery", "logs", "service-reload.log"); s.ReloadLogPath() != want {
		t.Errorf("ReloadLogPath = %q, want %q", s.ReloadLogPath(), want)
	}
}

// TestBootstrapRetryWindowOutlastsExitTimeout: the retries must cover
// launchd's default 20s ExitTimeOut, or a slow daemon shutdown still beats them.
func TestBootstrapRetryWindowOutlastsExitTimeout(t *testing.T) {
	var total time.Duration
	for a := 2; a <= bootstrapAttempts; a++ {
		d := bootstrapDelay(a)
		if d > bootstrapBackoffMax {
			t.Fatalf("delay(%d) = %s exceeds cap", a, d)
		}
		total += d
	}
	if total < 20*time.Second {
		t.Errorf("total retry window = %s, want ≥ 20s", total)
	}
	if bootstrapDelay(2) != bootstrapBackoff || bootstrapDelay(3) != 2*bootstrapBackoff {
		t.Errorf("backoff must start at %s and double", bootstrapBackoff)
	}
}
