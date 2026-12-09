// The heavy-command lease's HTTP transport (Phase 4, heavy-command-lease):
// POST /api/lease/acquire and POST /api/lease/release, behind
// requireLocalOrigin — the same fence /api/hooks/* sits behind, and the one
// `swarmery api`/`swarmery lease` authenticate through with the session's own
// link token. A session asks for workers only while a command runs; this file
// is the daemon side of that ask.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// maxLeaseWait bounds one long-poll acquire call: the client re-polls, so no
// single request holds a connection open longer than this. A var, not a
// const: a test shortens it rather than waiting 60s for a timeout.
var maxLeaseWait = 60 * time.Second

// maxLeaseBody bounds a lease request body.
const maxLeaseBody = 4 << 10

// runLeases is the daemon's one lease pool; nil ⇒ every lease route answers
// 503, so a shim whose daemon has no lease pool attached falls back to its
// static cap exactly as it does when the daemon is unreachable.
var runLeases *runcore.Leases

// AttachRunLeases wires the daemon's lease pool into the api layer. nil
// detaches it.
func AttachRunLeases(l *runcore.Leases) { runLeases = l }

type leaseAcquireRequest struct {
	Want    int    `json:"want"`
	Min     int    `json:"min"`
	PID     int    `json:"pid"`
	Session string `json:"session"`
}

type leaseAcquireResponse struct {
	ID      string `json:"id"`
	Workers int    `json:"workers"`
}

type leaseReleaseRequest struct {
	ID string `json:"id"`
}

// POST /api/lease/acquire {want,min,pid,session} — long-poll, at most
// maxLeaseWait per call.
//
//	200 leaseAcquireResponse   granted
//	204                        nothing free before the wait elapsed; re-poll
//	400                        bad body (pid missing)
//	503                        no lease pool attached
func (h *Handler) leaseAcquire(w http.ResponseWriter, r *http.Request) {
	leases := runLeases
	if leases == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "lease pool not attached")
		return
	}
	var req leaseAcquireRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLeaseBody)).Decode(&req); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.PID <= 0 {
		writeClientErr(w, http.StatusBadRequest, "pid is required")
		return
	}
	start, ok := runcore.ProcessStartTime(req.PID)
	if !ok {
		// The pid is already gone: nothing to grant it. The client's own
		// process check made this request; treat it as a normal, if useless,
		// timeout rather than an error.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), maxLeaseWait)
	defer cancel()
	lease, err := leases.Acquire(ctx, req.Want, req.Min, req.PID, start, req.Session)
	if err != nil {
		if r.Context().Err() != nil {
			return // the caller hung up; nothing to answer
		}
		w.WriteHeader(http.StatusNoContent) // our own timeout: re-poll
		return
	}
	writeJSON(w, leaseAcquireResponse{ID: lease.ID, Workers: lease.Workers}, nil)
}

// POST /api/lease/release {id} — always 204 (best-effort: releasing an
// unknown or already-released id is a no-op, not an error) except 503 with no
// pool attached.
func (h *Handler) leaseRelease(w http.ResponseWriter, r *http.Request) {
	leases := runLeases
	if leases == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "lease pool not attached")
		return
	}
	var req leaseReleaseRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLeaseBody)).Decode(&req); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.ID != "" {
		leases.Release(req.ID)
	}
	w.WriteHeader(http.StatusNoContent)
}
