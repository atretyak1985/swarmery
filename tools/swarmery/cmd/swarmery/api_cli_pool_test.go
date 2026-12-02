package main

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// `swarmery api` inside a daemon-spawned session refuses the resource-pool
// settings on its own (shared-resource-pool plan, Phase 10, A-9 layer 3): one
// subtest per denied spelling, each with no HTTP request at all, and controls
// proving the same client still talks to the daemon everywhere else.

const testSessionUUID = "0b6c2f6e-7d1a-4c55-9a43-2f1e8d7c6b5a"

// taggedEnv is a getenv for a daemon-spawned session: only the tag is set.
func taggedEnv(k string) string {
	if k == procreap.Tag {
		return testSessionUUID
	}
	return ""
}

// untaggedEnv is a getenv with nothing set.
func untaggedEnv(string) string { return "" }

// unreadable is a stdin that fails the test when read: a refusal must come
// before --data @- is consumed.
type unreadable struct{ t *testing.T }

func (u unreadable) Read([]byte) (int, error) {
	u.t.Errorf("stdin was read before the pool refusal")
	return 0, io.EOF
}

func runAPIEnv(t *testing.T, stdin io.Reader, getenv func(string) string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb strings.Builder
	code := cmdAPIEnv(args, stdin, &out, &errb, getenv)
	return code, out.String(), errb.String()
}

// poolCall is one denied call: the args after the connection flags.
type poolCall struct {
	name string
	args []string
	// viaURL connects with --url <base>/<urlPath> instead of --port.
	viaURL  bool
	urlPath string
}

func poolCalls() []poolCall {
	return []poolCall{
		{name: "GET pool root", args: []string{"GET", "/api/resource-pool"}},
		{name: "GET settings", args: []string{"GET", "/api/resource-pool/settings"}},
		{name: "GET settings key", args: []string{"GET", "/api/resource-pool/settings/sessions.max"}},
		{name: "PUT settings key", args: []string{"PUT", "/api/resource-pool/settings/sessions.max", "--data", `{"value":"64"}`}},
		{name: "PUT settings key from stdin", args: []string{"PUT", "/api/resource-pool/settings/sessions.max", "--data", "@-"}},
		{name: "DELETE settings key", args: []string{"DELETE", "/api/resource-pool/settings/sessions.max"}},
		{name: "GET settings log", args: []string{"GET", "/api/resource-pool/settings/log"}},
		{name: "GET settings log with query", args: []string{"GET", "/api/resource-pool/settings/log?limit=5"}},
		{name: "GET recommended", args: []string{"GET", "/api/resource-pool/settings/recommended"}},
		{name: "POST recommended", args: []string{"POST", "/api/resource-pool/settings/recommended"}},
		{name: "percent-encoded hyphen", args: []string{"GET", "/api/resource%2Dpool/settings"}},
		{name: "double-encoded hyphen", args: []string{"GET", "/api/resource%252Dpool/settings"}},
		{name: "upper case", args: []string{"GET", "/API/Resource-Pool"}},
		{name: "doubled slash", args: []string{"GET", "/api//resource-pool/settings"}},
		{name: "dot-dot segment", args: []string{"GET", "/api/x/../resource-pool"}},
		{name: "trailing slash", args: []string{"GET", "/api/resource-pool/"}},
		{name: "--url elsewhere", args: []string{"GET", "/api/resource-pool/settings"}, viaURL: true},
		{name: "--url with an /api prefix", args: []string{"GET", "/resource-pool/settings"}, viaURL: true, urlPath: "/api"},
	}
}

// connArgs points a call at srv: --port by default, --url for the variants.
func connArgs(t *testing.T, srvURL, kp string, c poolCall) []string {
	t.Helper()
	if c.viaURL {
		return []string{"--url", srvURL + c.urlPath, "--key-file", kp}
	}
	u, err := url.Parse(srvURL)
	if err != nil {
		t.Fatal(err)
	}
	return []string{"--port", u.Port(), "--key-file", kp}
}

func TestAPIPoolRefusedInAgentSession(t *testing.T) {
	kp, key := keyFile(t)
	srv, got := verifyingDaemon(t, key, http.StatusOK)
	for _, c := range poolCalls() {
		t.Run(c.name, func(t *testing.T) {
			before := len(got())
			args := append(connArgs(t, srv.URL, kp, c), c.args...)
			code, out, stderr := runAPIEnv(t, unreadable{t}, taggedEnv, args...)
			if code != 2 {
				t.Errorf("exit %d, want 2", code)
			}
			if stderr != apiPoolRefusal+"\n" {
				t.Errorf("stderr %q, want %q", stderr, apiPoolRefusal+"\n")
			}
			if out != "" {
				t.Errorf("stdout %q, want nothing", out)
			}
			if hits := len(got()) - before; hits != 0 {
				t.Errorf("daemon saw %d request(s), want 0", hits)
			}
		})
	}
	if n := len(got()); n != 0 {
		t.Fatalf("daemon saw %d request(s) across the refusals, want 0", n)
	}
}

// The refusal text is the documented one, verbatim.
func TestAPIPoolRefusalText(t *testing.T) {
	const want = "swarmery api: resource-pool settings are operator-only and cannot be called from an agent session"
	if apiPoolRefusal != want {
		t.Errorf("apiPoolRefusal = %q, want %q", apiPoolRefusal, want)
	}
}

// Control 1: the same calls outside an agent session go out (the daemon's
// own fence answers them there).
func TestAPIPoolSentOutsideAgentSession(t *testing.T) {
	kp, key := keyFile(t)
	srv, got := verifyingDaemon(t, key, http.StatusOK)
	for _, c := range poolCalls() {
		t.Run(c.name, func(t *testing.T) {
			before := len(got())
			args := append(connArgs(t, srv.URL, kp, c), c.args...)
			code, _, stderr := runAPIEnv(t, strings.NewReader(`{"value":"6"}`), untaggedEnv, args...)
			if code != 0 {
				t.Errorf("exit %d (stderr %q), want 0", code, stderr)
			}
			if strings.Contains(stderr, apiPoolRefusal) {
				t.Errorf("refused without the session tag: %q", stderr)
			}
			if hits := len(got()) - before; hits != 1 {
				t.Errorf("daemon saw %d request(s), want 1", hits)
			}
		})
	}
}

// Control 2: inside an agent session every other path still goes out.
func TestAPINonPoolSentInAgentSession(t *testing.T) {
	kp, key := keyFile(t)
	srv, got := verifyingDaemon(t, key, http.StatusOK)
	for _, args := range [][]string{
		{"GET", "/api/sessions"},
		{"POST", "/api/phases/7/run", "--data", `{}`},
		{"GET", "/api/resource-poolside"},
		{"GET", "/api/sessions?q=resource-pool"},
	} {
		t.Run(strings.Join(args[:2], " "), func(t *testing.T) {
			before := len(got())
			code, out, stderr := runAPIEnv(t, strings.NewReader(""), taggedEnv, append([]string{"--url", srv.URL, "--key-file", kp}, args...)...)
			if code != 0 || out != `{"ok":true}` {
				t.Errorf("exit %d stdout %q stderr %q, want 0 and the answer", code, out, stderr)
			}
			if hits := len(got()) - before; hits != 1 {
				t.Errorf("daemon saw %d request(s), want 1", hits)
			}
		})
	}
	reqs := got()
	if len(reqs) == 0 || reqs[0].target != "/api/sessions" || !reqs[0].verified {
		t.Errorf("first request %+v, want a signed GET /api/sessions", reqs)
	}
}

// cmdAPI reads the real environment: with the tag exported, it refuses too.
func TestAPIPoolRefusedThroughProcessEnv(t *testing.T) {
	kp, key := keyFile(t)
	srv, got := verifyingDaemon(t, key, http.StatusOK)
	t.Setenv(procreap.Tag, testSessionUUID)
	code, out, stderr := runAPI(t, "", "--url", srv.URL, "--key-file", kp, "GET", "/api/resource-pool/settings")
	if code != 2 || out != "" || !strings.Contains(stderr, apiPoolRefusal) {
		t.Errorf("exit %d stdout %q stderr %q, want 2 and the refusal", code, out, stderr)
	}
	if n := len(got()); n != 0 {
		t.Errorf("daemon saw %d request(s), want 0", n)
	}
}
