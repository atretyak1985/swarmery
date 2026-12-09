package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// leaseDo is a plain, Origin-less request to the real mux (testServerWithDB):
// the lease routes sit behind requireLocalOrigin, which — with the test
// binary's originlessAuthRequired left at its test default (false, see
// usage_login_test.go's TestMain) — a local, Origin-less request passes
// without a credential, exactly as `swarmery lease` does with its link token
// in production.
func leaseDo(t *testing.T, srv *httptest.Server, method, path string, body any) (int, string) {
	t.Helper()
	raw := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		raw = string(b)
	}
	return originDo(t, srv, method, path, raw, "", "", "")
}

func TestLeaseAcquireNotAttached(t *testing.T) {
	srv, _ := testServerWithDB(t)
	AttachRunLeases(nil)
	status, _ := leaseDo(t, srv, http.MethodPost, "/api/lease/acquire", leaseAcquireRequest{Want: 1, Min: 1, PID: os.Getpid()})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", status)
	}
}

func TestLeaseAcquireAndRelease(t *testing.T) {
	srv, _ := testServerWithDB(t)
	leases := runcore.NewLeases(2, 0)
	AttachRunLeases(leases)
	t.Cleanup(func() { AttachRunLeases(nil) })

	status, body := leaseDo(t, srv, http.MethodPost, "/api/lease/acquire",
		leaseAcquireRequest{Want: 2, Min: 1, PID: os.Getpid(), Session: "sess-1"})
	if status != http.StatusOK {
		t.Fatalf("acquire status = %d body %s", status, body)
	}
	var resp leaseAcquireResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID == "" || resp.Workers != 2 {
		t.Fatalf("acquire response = %+v, want 2 workers granted", resp)
	}
	if active, _ := leases.Snapshot(); len(active) != 1 {
		t.Fatalf("leases.Snapshot() active = %+v, want one lease held", active)
	}

	status, _ = leaseDo(t, srv, http.MethodPost, "/api/lease/release", leaseReleaseRequest{ID: resp.ID})
	if status != http.StatusNoContent {
		t.Fatalf("release status = %d", status)
	}
	if free := leases.Free(); free != 2 {
		t.Fatalf("Free() = %d after release, want 2", free)
	}

	// Releasing the same id again is a no-op, not an error.
	status, _ = leaseDo(t, srv, http.MethodPost, "/api/lease/release", leaseReleaseRequest{ID: resp.ID})
	if status != http.StatusNoContent {
		t.Fatalf("double release status = %d, want 204", status)
	}
}

func TestLeaseAcquireUnknownPID(t *testing.T) {
	srv, _ := testServerWithDB(t)
	leases := runcore.NewLeases(2, 0)
	AttachRunLeases(leases)
	t.Cleanup(func() { AttachRunLeases(nil) })

	// `ps` cannot resolve this pid, so the handler answers 204 rather than
	// blocking on an Acquire that could never be reaped: a dead pid is not
	// granted a lease it will just be reaped from a moment later.
	status, _ := leaseDo(t, srv, http.MethodPost, "/api/lease/acquire",
		leaseAcquireRequest{Want: 1, Min: 1, PID: 999999999})
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 for an unresolvable pid", status)
	}
}

func TestLeaseAcquireMissingPID(t *testing.T) {
	srv, _ := testServerWithDB(t)
	leases := runcore.NewLeases(2, 0)
	AttachRunLeases(leases)
	t.Cleanup(func() { AttachRunLeases(nil) })

	status, _ := leaseDo(t, srv, http.MethodPost, "/api/lease/acquire", leaseAcquireRequest{Want: 1, Min: 1})
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
}

// TestLeaseAcquireTimesOutWhenPoolExhausted checks the long-poll 204: with the
// pool fully held and no release coming, a waiter gets 204 once the server's
// own (shortened, for the test) wait elapses, so the shim knows to re-poll
// rather than having its HTTP call hang for a minute.
func TestLeaseAcquireTimesOutWhenPoolExhausted(t *testing.T) {
	old := maxLeaseWait
	maxLeaseWait = 100 * time.Millisecond
	t.Cleanup(func() { maxLeaseWait = old })

	srv, _ := testServerWithDB(t)
	leases := runcore.NewLeases(1, 0)
	AttachRunLeases(leases)
	t.Cleanup(func() { AttachRunLeases(nil) })
	held, err := leases.Acquire(t.Context(), 1, 1, os.Getpid(), time.Now(), "holder")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { leases.Release(held.ID) })

	status, _ := leaseDo(t, srv, http.MethodPost, "/api/lease/acquire",
		leaseAcquireRequest{Want: 1, Min: 1, PID: os.Getpid()})
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 on timeout", status)
	}
}

// TestResourcePoolStatusIncludesLeases checks GET /api/resource-pool lists an
// active lease and a queued waiter (Phase 4 acceptance: "/api/resource-pool
// lists active leases and the wait queue").
func TestResourcePoolStatusIncludesLeases(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	attachPoolSlots(t)
	leases := runcore.NewLeases(1, 0)
	AttachRunLeases(leases)
	t.Cleanup(func() { AttachRunLeases(nil) })

	held, err := leases.Acquire(t.Context(), 1, 1, os.Getpid(), time.Now(), "s-active")
	if err != nil {
		t.Fatal(err)
	}
	waiterDone := make(chan struct{})
	go func() {
		_, _ = leases.Acquire(t.Context(), 1, 1, os.Getpid()+1, time.Now(), "s-queued")
		close(waiterDone)
	}()
	for leases.QueueLen() != 1 {
		time.Sleep(time.Millisecond)
	}

	got, raw := getPoolStatus(t, srv, session)
	t.Logf("GET /api/resource-pool → %s", raw)
	if len(got.Leases) != 1 || got.Leases[0].ID != held.ID || got.Leases[0].Workers != 1 {
		t.Fatalf("Leases = %+v, want one entry for %s", got.Leases, held.ID)
	}
	if len(got.LeaseQueue) != 1 || got.LeaseQueue[0].SessionUUID != "s-queued" {
		t.Fatalf("LeaseQueue = %+v, want one queued waiter", got.LeaseQueue)
	}

	leases.Release(held.ID)
	<-waiterDone
}

// TestResourcePoolStatusEmptyLeasesIsArrayNotNull checks that leases/leaseQueue
// render as [] rather than null when no lease pool is attached — a client
// iterates them unconditionally, the same contract the rest of this payload
// already keeps (TestResourcePoolStatusEmptyPoolHasArrays).
func TestResourcePoolStatusEmptyLeasesIsArrayNotNull(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	attachPoolSlots(t)
	AttachRunLeases(nil)

	_, raw := getPoolStatus(t, srv, session)
	for _, field := range []string{`"leases":[]`, `"leaseQueue":[]`} {
		if !strings.Contains(raw, field) {
			t.Errorf("body %s does not contain %s", raw, field)
		}
	}
}
