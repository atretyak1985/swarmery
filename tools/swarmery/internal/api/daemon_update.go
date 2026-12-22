package api

// Updating a daemon that was built from source (internal/selfupdate): what main
// has that this build does not, and one POST that rebuilds and restarts.
//
// All three routes are behind requireDashboardSession. The update runs new code
// on this machine, so the operator's click is the only way to start it: link
// auth, which an agent session may hold through `swarmery api`, is refused.

import (
	"errors"
	"net/http"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/selfupdate"
)

// selfUpdate is nil when this process is not the installed service binary: an
// update would replace that one, not this.
var selfUpdate *selfupdate.Service

// AttachSelfUpdate wires the updater into the api layer.
func AttachSelfUpdate(s *selfupdate.Service) { selfUpdate = s }

type daemonUpdateDTO struct {
	// State is a selfupdate.State, or "unsupported".
	State       string   `json:"state"`
	Commits     int      `json:"commits"`
	Subjects    []string `json:"subjects"`
	CheckedAt   *string  `json:"checkedAt"`
	CheckFailed bool     `json:"checkFailed"`
	Running     bool     `json:"running"`
	// Cause is a selfupdate.Cause, null unless the last update failed.
	Cause   *string `json:"cause"`
	LogPath string  `json:"logPath"`
	// ActiveRuns is how many headless runs a restart now could interrupt.
	ActiveRuns int `json:"activeRuns"`
}

func daemonUpdateStatus(st selfupdate.Status) daemonUpdateDTO {
	out := daemonUpdateDTO{
		State: string(st.State), Commits: st.Commits, Subjects: st.Subjects,
		CheckFailed: st.CheckFailed, Running: st.Running, LogPath: st.LogPath,
	}
	if out.Subjects == nil {
		out.Subjects = []string{}
	}
	if !st.CheckedAt.IsZero() {
		at := st.CheckedAt.Format(time.RFC3339)
		out.CheckedAt = &at
	}
	if st.Cause != "" {
		c := string(st.Cause)
		out.Cause = &c
	}
	if runSlots != nil {
		out.ActiveRuns = runSlots.Count()
	}
	return out
}

// GET /api/daemon/update → 200 daemonUpdateDTO. Reads memory only.
func (h *Handler) getDaemonUpdate(w http.ResponseWriter, _ *http.Request) {
	if selfUpdate == nil {
		writeJSONStatus(w, http.StatusOK, daemonUpdateDTO{State: "unsupported", Subjects: []string{}})
		return
	}
	writeJSONStatus(w, http.StatusOK, daemonUpdateStatus(selfUpdate.Status()))
}

// POST /api/daemon/update/check → 200 daemonUpdateDTO after reading main.
func (h *Handler) checkDaemonUpdate(w http.ResponseWriter, r *http.Request) {
	if selfUpdate == nil {
		h.getDaemonUpdate(w, r)
		return
	}
	writeJSONStatus(w, http.StatusOK, daemonUpdateStatus(selfUpdate.Check(r.Context())))
}

// POST /api/daemon/update → 202 daemonUpdateDTO; 409 when an update already
// runs or there is nothing to update to.
func (h *Handler) startDaemonUpdate(w http.ResponseWriter, _ *http.Request) {
	err := selfupdate.ErrNothing
	if selfUpdate != nil {
		err = selfUpdate.Start()
	}
	switch {
	case errors.Is(err, selfupdate.ErrBusy), errors.Is(err, selfupdate.ErrNothing):
		writeJSONStatus(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSONStatus(w, http.StatusAccepted, daemonUpdateStatus(selfUpdate.Status()))
	}
}
