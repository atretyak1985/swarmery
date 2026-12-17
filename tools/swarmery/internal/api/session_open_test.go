package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// stubOpen replaces the browser launch, clears the cooldown, and returns the
// origins the route asked to open.
func stubOpen(t *testing.T, err error) *[]string {
	t.Helper()
	var opened []string
	prev := launchUnlockedDashboard
	launchUnlockedDashboard = func(_ context.Context, origin, _ string) error {
		opened = append(opened, origin)
		return err
	}
	openMu.Lock()
	openLast = time.Time{}
	openMu.Unlock()
	t.Cleanup(func() {
		launchUnlockedDashboard = prev
		openMu.Lock()
		openLast = time.Time{}
		openMu.Unlock()
	})
	return &opened
}

// The locked page asks, the daemon opens: no session needed, nothing but a
// 204 comes back, and a second ask inside the cooldown opens nothing.
func TestSessionOpen(t *testing.T) {
	enableOriginlessAuth(t)
	srv, _, _ := serverWithRoutines(t)
	attachHookToken(t)
	opened := stubOpen(t, nil)

	status, body := originDo(t, srv, http.MethodPost, "/api/session/open", "", srv.URL, "", "")
	if status != http.StatusNoContent || body != "" {
		t.Fatalf("open from the daemon's own origin = %d %q, want 204 with no body", status, body)
	}
	if len(*opened) != 1 || (*opened)[0] != srv.URL {
		t.Fatalf("opened %v, want exactly [%s]", *opened, srv.URL)
	}

	status, body = originDo(t, srv, http.MethodPost, "/api/session/open", "", srv.URL, "", "")
	if status != http.StatusTooManyRequests || errorCode(body) != "open_cooldown" {
		t.Errorf("second open inside the cooldown = %d %s, want 429 open_cooldown", status, body)
	}
	if len(*opened) != 1 {
		t.Errorf("the cooldown still opened a browser: %v", *opened)
	}
}

func TestSessionOpenFence(t *testing.T) {
	enableOriginlessAuth(t)
	srv, _, _ := serverWithRoutines(t)
	attachHookToken(t)
	opened := stubOpen(t, nil)
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]

	for name, origin := range map[string]string{
		"no origin":       "",
		"foreign origin":  "http://evil.example",
		"localhost name":  "http://localhost" + port,
		"another port":    "http://127.0.0.1:1",
		"another literal": "http://127.0.0.2" + port,
	} {
		if status, body := originDo(t, srv, http.MethodPost, "/api/session/open", "", origin, "", ""); status != http.StatusForbidden {
			t.Errorf("%s: open = %d %s, want 403", name, status, body)
		}
	}

	const lan = "192.168.1.5:7777"
	req := listenerRequest(t, http.MethodPost, "/api/session/open", lan, nil)
	req.Header.Set("Origin", "http://"+lan)
	rec := httptest.NewRecorder()
	srv.Config.Handler.ServeHTTP(rec, req)
	if rec.Code == http.StatusNoContent {
		t.Errorf("open on an exposed listener = 204, want a refusal")
	}

	if len(*opened) != 0 {
		t.Errorf("a refused request opened a browser: %v", *opened)
	}
}

func TestSessionOpenWithoutLink(t *testing.T) {
	srv, _, _ := serverWithRoutines(t)
	AttachLink(nil, nil)
	opened := stubOpen(t, nil)

	status, body := originDo(t, srv, http.MethodPost, "/api/session/open", "", srv.URL, "", "")
	if status != http.StatusConflict || errorCode(body) != "open_unavailable" {
		t.Errorf("open with no link = %d %s, want 409 open_unavailable", status, body)
	}
	if len(*opened) != 0 {
		t.Errorf("opened a browser with no link token: %v", *opened)
	}
}

// A browser that cannot be started is a 502 the page can act on, and the
// answer carries the fixed message, never the launcher's own output.
func TestSessionOpenFailure(t *testing.T) {
	enableOriginlessAuth(t)
	srv, _, _ := serverWithRoutines(t)
	attachHookToken(t)
	stubOpen(t, errors.New("exit status 2: secret-looking launcher output"))

	status, body := originDo(t, srv, http.MethodPost, "/api/session/open", "", srv.URL, "", "")
	if status != http.StatusBadGateway || errorCode(body) != "open_failed" {
		t.Fatalf("open with a failing launcher = %d %s, want 502 open_failed", status, body)
	}
	if strings.Contains(body, "launcher output") {
		t.Errorf("the launcher's output reached the caller: %s", body)
	}
}
