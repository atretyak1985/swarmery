package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/notchctl"
)

// notchLaunchd is a launchd that only remembers whether the notch is on.
type notchLaunchd struct{ off bool }

func (f *notchLaunchd) Run(_ string, args ...string) (string, error) {
	switch args[0] {
	case "print-disabled":
		if f.off {
			return "\"" + notchctl.Label + "\" => disabled", nil
		}
	case "print":
		if f.off {
			return "", errors.New("exit status 113")
		}
		return "state = running", nil
	case "disable":
		f.off = true
	case "enable":
		f.off = false
	}
	return "", nil
}

func attachNotch(t *testing.T, installed bool) {
	t.Helper()
	home := t.TempDir()
	if installed {
		dir := filepath.Join(home, "Library", "LaunchAgents")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, notchctl.Label+".plist"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	AttachNotch(&notchctl.Controller{Home: home, UID: "501", Run: &notchLaunchd{}, Sleep: func(time.Duration) {}})
	t.Cleanup(func() { AttachNotch(nil) })
}

func TestNotchRoutesFenced(t *testing.T) {
	srv, key, _ := poolServer(t, nil)
	for _, rt := range []struct{ method, body string }{{http.MethodGet, ""}, {http.MethodPut, `{"enabled":false}`}} {
		auth := signedAuth(t, key, rt.method, "/api/notch", rt.body)
		if status, body := originDo(t, srv, rt.method, "/api/notch", rt.body, "", "", auth); status != http.StatusForbidden || errorCode(body) != codeOperatorOnly {
			t.Errorf("%s link-signed = %d %s, want 403 operator_only", rt.method, status, body)
		}
		if status, body := originDo(t, srv, rt.method, "/api/notch", rt.body, srv.URL, "", ""); status != http.StatusUnauthorized {
			t.Errorf("%s without a session = %d %s, want 401", rt.method, status, body)
		}
	}
}

func TestNotchSwitch(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	do := func(method, body string, want int) notchDTO {
		t.Helper()
		status, out := poolDo(t, srv, session, method, "/api/notch", body)
		if status != want {
			t.Fatalf("%s %s = %d %s, want %d", method, body, status, out, want)
		}
		if status != http.StatusOK {
			return notchDTO{}
		}
		return poolDecode[notchDTO](t, out)
	}

	// Not macOS, then macOS without the notch.
	for _, attach := range []bool{false, true} {
		if attach {
			attachNotch(t, false)
		}
		if got := do(http.MethodGet, "", http.StatusOK); got != (notchDTO{}) {
			t.Errorf("not installed: %+v", got)
		}
		do(http.MethodPut, `{"enabled":true}`, http.StatusConflict)
	}

	attachNotch(t, true)
	on := notchDTO{Installed: true, Enabled: true, Running: true}
	if got := do(http.MethodGet, "", http.StatusOK); got != on {
		t.Errorf("installed: %+v", got)
	}
	if got := do(http.MethodPut, `{"enabled":false}`, http.StatusOK); got != (notchDTO{Installed: true}) {
		t.Errorf("off: %+v", got)
	}
	if got := do(http.MethodPut, `{"enabled":true}`, http.StatusOK); got != on {
		t.Errorf("on: %+v", got)
	}
	do(http.MethodPut, `{}`, http.StatusBadRequest)
}
