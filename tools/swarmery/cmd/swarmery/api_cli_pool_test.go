package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// countingDaemon answers 200 to anything and counts the requests it received.
func countingDaemon(t *testing.T) (srv *httptest.Server, port string, hits *atomic.Int64) {
	t.Helper()
	hits = new(atomic.Int64)
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return srv, u.Port(), hits
}

// sessionEnv is a getenv with the run-session tag set to tag ("" = unset) and
// nothing else.
func sessionEnv(tag string) func(string) string {
	return func(k string) string {
		if k == procreap.Tag {
			return tag
		}
		return ""
	}
}

const testRunSession = "0b8f2d3e-6c4a-4f1e-9a7b-2d5c8e1f3a60"

// poolCall is one `swarmery api` invocation against the counting daemon.
type poolCall struct {
	name string
	args func(port, base string) []string
}

func plainCall(method, p string, extra ...string) poolCall {
	return poolCall{name: method + " " + p, args: func(port, _ string) []string {
		return append([]string{method, p, "--port", port}, extra...)
	}}
}

// deniedPoolCalls are the resource-pool calls an agent session must not make:
// every Phase 3 route, Phase 7's GET /api/resource-pool, and the spellings a
// router or a later normaliser could fold back onto them.
var deniedPoolCalls = []poolCall{
	plainCall(http.MethodGet, "/api/resource-pool"),
	plainCall(http.MethodGet, "/api/resource-pool/settings"),
	plainCall(http.MethodGet, "/api/resource-pool/settings/sessions.max"),
	plainCall(http.MethodPut, "/api/resource-pool/settings/sessions.max", "--data", `{"value":"64"}`),
	plainCall(http.MethodDelete, "/api/resource-pool/settings/sessions.max"),
	plainCall(http.MethodGet, "/api/resource-pool/settings/log"),
	plainCall(http.MethodGet, "/api/resource-pool/settings/log?limit=500"),
	plainCall(http.MethodGet, "/api/resource-pool/settings/recommended"),
	plainCall(http.MethodPost, "/api/resource-pool/settings/recommended"),
	plainCall(http.MethodGet, "/api/resource%2Dpool/settings"),
	plainCall(http.MethodGet, "/api/resource%252Dpool/settings"),
	plainCall(http.MethodGet, "/API/Resource-Pool"),
	plainCall(http.MethodGet, "/api//resource-pool/settings"),
	plainCall(http.MethodGet, "/api/x/../resource-pool"),
	plainCall(http.MethodGet, "/api/resource-pool/"),
	{name: "--url GET /api/resource-pool/settings", args: func(_, base string) []string {
		return []string{"--url", base, http.MethodGet, "/api/resource-pool/settings"}
	}},
}

func runAPIEnv(t *testing.T, env func(string) string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb strings.Builder
	code := cmdAPIEnv(args, strings.NewReader(""), &out, &errb, env)
	return code, out.String(), errb.String()
}

func TestAPIPoolPathsRefusedInRunSession(t *testing.T) {
	kp, _ := keyFile(t)
	for _, c := range deniedPoolCalls {
		t.Run(c.name, func(t *testing.T) {
			srv, port, hits := countingDaemon(t)
			args := append(c.args(port, srv.URL), "--key-file", kp)
			code, stdout, stderr := runAPIEnv(t, sessionEnv(testRunSession), args...)
			if code != 2 {
				t.Errorf("exit = %d, want 2", code)
			}
			if strings.TrimSpace(stderr) != poolRefusal {
				t.Errorf("stderr = %q, want %q", stderr, poolRefusal)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing", stdout)
			}
			if n := hits.Load(); n != 0 {
				t.Errorf("daemon received %d request(s), want 0", n)
			}
		})
	}
}

// Controls: the refusal is the run session's, and the pool path's — the same
// calls outside a session, and another path inside one, go out.
func TestAPIPoolPathsSentOutsideRunSession(t *testing.T) {
	kp, _ := keyFile(t)
	for _, c := range deniedPoolCalls {
		t.Run(c.name, func(t *testing.T) {
			srv, port, hits := countingDaemon(t)
			args := append(c.args(port, srv.URL), "--key-file", kp)
			code, _, stderr := runAPIEnv(t, sessionEnv(""), args...)
			if code != 0 || hits.Load() != 1 {
				t.Errorf("tag unset: exit %d, %d request(s), stderr %q; want 0 and 1", code, hits.Load(), stderr)
			}
		})
	}
}

func TestAPINonPoolPathsSentInRunSession(t *testing.T) {
	kp, _ := keyFile(t)
	for _, p := range []string{"/api/sessions", "/api/resource-pool-x", "/api/plans/resource-pool"} {
		t.Run(p, func(t *testing.T) {
			_, port, hits := countingDaemon(t)
			code, _, stderr := runAPIEnv(t, sessionEnv(testRunSession), http.MethodGet, p, "--port", port, "--key-file", kp)
			if code != 0 || hits.Load() != 1 {
				t.Errorf("tag set, %s: exit %d, %d request(s), stderr %q; want 0 and 1", p, code, hits.Load(), stderr)
			}
		})
	}
}

func TestIsPoolPath(t *testing.T) {
	for p, want := range map[string]bool{
		"/api/resource-pool":                 true,
		"/api/resource-pool/settings":        true,
		"/api/resource-pool#frag":            true,
		"/api/Resource%2DPool/Settings":      true,
		"/api/./resource-pool":               true,
		"/api/resource-poolx":                false,
		"/api/resource-pool-x/settings":      false,
		"/api/sessions?q=/api/resource-pool": false,
		"/api":                               false,
	} {
		if got := isPoolPath(p); got != want {
			t.Errorf("isPoolPath(%q) = %v, want %v", p, got, want)
		}
	}
}
