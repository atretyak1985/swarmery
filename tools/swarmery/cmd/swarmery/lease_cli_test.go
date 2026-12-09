package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func runLease(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb strings.Builder
	code := cmdLease(args, &out, &errb)
	return code, out.String(), errb.String()
}

// srvPort extracts the numeric port httptest.NewServer bound (its URL is
// always http://127.0.0.1:<port>), for --port.
func srvPort(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLeaseAcquireGranted(t *testing.T) {
	kp, _ := keyFile(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/lease/acquire", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": "lease-7", "workers": 3})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	code, out, stderr := runLease(t, "acquire", "--want", "4", "--pid", "123",
		"--port", strconv.Itoa(srvPort(t, srv)), "--key-file", kp)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	var resp leaseAcquireResponse
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &resp); err != nil {
		t.Fatalf("stdout %q: %v", out, err)
	}
	if resp.ID != "lease-7" || resp.Workers != 3 {
		t.Fatalf("resp = %+v, want lease-7/3", resp)
	}
}

func TestLeaseAcquireMissingPIDIsUsageError(t *testing.T) {
	code, _, stderr := runLease(t, "acquire", "--want", "1")
	if code != 2 || !strings.Contains(stderr, "--pid") {
		t.Fatalf("exit %d stderr %q, want 2 naming --pid", code, stderr)
	}
}

func TestLeaseAcquireDaemonUnreachableExitsNonZero(t *testing.T) {
	kp, _ := keyFile(t)
	code, _, stderr := runLease(t, "acquire", "--want", "1", "--pid", "123", "--port", "1", "--key-file", kp)
	if code != 2 || !strings.Contains(stderr, "unreachable") {
		t.Fatalf("exit %d stderr %q, want 2 and unreachable", code, stderr)
	}
}

func TestLeaseAcquireTimesOutWhenAlwaysNoContent(t *testing.T) {
	kp, _ := keyFile(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/lease/acquire", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	code, _, stderr := runLease(t, "acquire", "--want", "1", "--pid", "123",
		"--port", strconv.Itoa(srvPort(t, srv)), "--key-file", kp, "--timeout", "150ms")
	if code != 2 || !strings.Contains(stderr, "timed out") {
		t.Fatalf("exit %d stderr %q, want 2 and timed out", code, stderr)
	}
}

func TestLeaseReleaseBestEffort(t *testing.T) {
	kp, _ := keyFile(t)
	var released string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/lease/release", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		released = body["id"]
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	code, _, stderr := runLease(t, "release", "lease-7", "--port", strconv.Itoa(srvPort(t, srv)), "--key-file", kp)
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	if released != "lease-7" {
		t.Fatalf("released id = %q, want lease-7", released)
	}
}

func TestLeaseReleaseUnreachableExitsNonZero(t *testing.T) {
	kp, _ := keyFile(t)
	code, _, stderr := runLease(t, "release", "lease-7", "--port", "1", "--key-file", kp)
	if code != 2 || !strings.Contains(stderr, "unreachable") {
		t.Fatalf("exit %d stderr %q, want 2 and unreachable", code, stderr)
	}
}

func TestLeaseUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"nonsense"},
		{"release"},
		{"release", "a", "b"},
	} {
		t.Run(fmt.Sprint(args), func(t *testing.T) {
			if code, _, _ := runLease(t, args...); code != 2 {
				t.Errorf("%v: exit %d, want 2 (usage)", args, code)
			}
		})
	}
}
