package api

import (
	"net/http"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/selfupdate"
)

func attachUpdate(t *testing.T, s *selfupdate.Service) {
	t.Helper()
	AttachSelfUpdate(s)
	t.Cleanup(func() { AttachSelfUpdate(nil) })
}

// An agent session may hold the link token; it must never start an update.
func TestDaemonUpdateRoutesFenced(t *testing.T) {
	srv, key, _ := poolServer(t, nil)
	for _, rt := range []struct{ method, path string }{
		{http.MethodGet, "/api/daemon/update"},
		{http.MethodPost, "/api/daemon/update/check"},
		{http.MethodPost, "/api/daemon/update"},
	} {
		auth := signedAuth(t, key, rt.method, rt.path, "")
		if status, body := originDo(t, srv, rt.method, rt.path, "", "", "", auth); status != http.StatusForbidden || errorCode(body) != codeOperatorOnly {
			t.Errorf("%s %s link-signed = %d %s, want 403 operator_only", rt.method, rt.path, status, body)
		}
		if status, body := originDo(t, srv, rt.method, rt.path, "", srv.URL, "", ""); status != http.StatusUnauthorized {
			t.Errorf("%s %s without a session = %d %s, want 401", rt.method, rt.path, status, body)
		}
	}
}

func TestDaemonUpdateStates(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	get := func() daemonUpdateDTO {
		t.Helper()
		status, body := poolDo(t, srv, session, http.MethodGet, "/api/daemon/update", "")
		if status != http.StatusOK {
			t.Fatalf("GET = %d %s", status, body)
		}
		return poolDecode[daemonUpdateDTO](t, body)
	}
	start := func() int {
		t.Helper()
		status, _ := poolDo(t, srv, session, http.MethodPost, "/api/daemon/update", "")
		return status
	}

	if d := get(); d.State != "unsupported" || d.Subjects == nil {
		t.Errorf("not attached: %+v", d)
	}
	if got := start(); got != http.StatusConflict {
		t.Errorf("start when not attached = %d, want 409", got)
	}
	attachUpdate(t, selfupdate.New(t.TempDir(), "0.2.3"))
	if d := get(); d.State != "release" || d.CheckedAt != nil || d.Cause != nil {
		t.Errorf("release build: %+v", d)
	}
	attachUpdate(t, selfupdate.New(t.TempDir(), "0.2.3-4-g41157a8"))
	if d := get(); d.State != "unknown" {
		t.Errorf("never checked: %+v", d)
	}
	if got := start(); got != http.StatusConflict {
		t.Errorf("start with nothing found = %d, want 409", got)
	}
}
