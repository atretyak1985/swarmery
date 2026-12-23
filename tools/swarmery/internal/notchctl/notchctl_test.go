package notchctl

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeLaunchd is the part of launchd the controller relies on.
type fakeLaunchd struct {
	disabled, registered, running bool
	disabledWord                  string
	lingers                       int // prints that still see a booted-out job
	leaving                       bool
	stuck                         bool
	bootstrapFails                int
	calls                         []string
}

func (f *fakeLaunchd) Run(_ string, args ...string) (string, error) {
	f.calls = append(f.calls, args[0])
	fail := errors.New("exit status 5")
	switch args[0] {
	case "print-disabled":
		word := "enabled"
		if f.disabled {
			word = f.disabledWord
		}
		return "disabled services = {\n\t\"com.swarmery.notch.other\" => disabled\n\t\"com.swarmery.notch\" => " + word + "\n}", nil
	case "print":
		if f.leaving {
			if f.lingers == 0 {
				f.leaving, f.registered, f.running = false, false, false
			} else {
				f.lingers--
			}
		}
		if !f.registered {
			return "Could not find service", errors.New("exit status 113")
		}
		if f.running {
			return "\tstate = running", nil
		}
		return "\tstate = not running", nil
	case "enable":
		f.disabled = false
	case "disable":
		f.disabled = true
	case "bootout":
		f.leaving = !f.stuck
	case "kickstart":
		f.running = true
	case "bootstrap":
		if f.disabled || f.registered || f.bootstrapFails > 0 {
			f.bootstrapFails--
			return "Bootstrap failed: 5: Input/output error", fail
		}
		f.registered, f.running = true, true
	}
	return "", nil
}

func controller(t *testing.T, f *fakeLaunchd, installed bool) *Controller {
	t.Helper()
	if f.disabledWord == "" {
		f.disabledWord = "disabled"
	}
	c := &Controller{Home: t.TempDir(), UID: "501", Run: f, Sleep: func(time.Duration) {}}
	if installed {
		if err := os.MkdirAll(filepath.Dir(c.plist()), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(c.plist(), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func mustStatus(t *testing.T, c *Controller) Status {
	t.Helper()
	st, err := c.Status()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestOffAndOnAgain(t *testing.T) {
	for _, word := range []string{"disabled", "true"} {
		f := &fakeLaunchd{registered: true, running: true, lingers: 3, disabledWord: word}
		c := controller(t, f, true)
		if got := mustStatus(t, c); got != (Status{Installed: true, Enabled: true, Running: true}) {
			t.Fatalf("before: %+v", got)
		}
		for range 2 { // the second call is a repeat
			if err := c.Set(false); err != nil {
				t.Fatal(err)
			}
			if got := mustStatus(t, c); got != (Status{Installed: true}) {
				t.Fatalf("off (%s): %+v", word, got)
			}
		}
		f.bootstrapFails = 2
		if err := c.Set(true); err != nil {
			t.Fatal(err)
		}
		if got := mustStatus(t, c); got != (Status{Installed: true, Enabled: true, Running: true}) {
			t.Fatalf("on: %+v", got)
		}
	}
}

// Quit in the notch's menu leaves the job registered but not running.
func TestOnStartsAQuitNotch(t *testing.T) {
	f := &fakeLaunchd{registered: true}
	c := controller(t, f, true)
	if got := mustStatus(t, c); !got.Enabled || got.Running {
		t.Fatalf("after Quit: %+v", got)
	}
	if err := c.Set(true); err != nil {
		t.Fatal(err)
	}
	if !mustStatus(t, c).Running {
		t.Error("the notch was not started")
	}
}

func TestNotInstalled(t *testing.T) {
	f := &fakeLaunchd{}
	c := controller(t, f, false)
	if got := mustStatus(t, c); got != (Status{}) {
		t.Errorf("status: %+v", got)
	}
	if err := c.Set(true); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Set = %v, want ErrNotInstalled", err)
	}
	if len(f.calls) != 0 {
		t.Errorf("launchctl was called: %v", f.calls)
	}
}

func TestFailuresAreReported(t *testing.T) {
	c := controller(t, &fakeLaunchd{bootstrapFails: attempts}, true)
	if err := c.Set(true); err == nil || !strings.Contains(err.Error(), "Input/output error") {
		t.Errorf("bootstrap failure = %v", err)
	}
	c = controller(t, &fakeLaunchd{registered: true, stuck: true}, true)
	if err := c.Set(false); err == nil {
		t.Error("a notch that never leaves launchd was reported as off")
	}
}
