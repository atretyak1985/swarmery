package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/testlimits"
)

// projectTestLimits handles GET /api/projects/{id}/test-limits: the same
// read-only report as `swarmery check test-limits --project <path> --json`,
// run over the project's registered path. Nothing in the project is written.
func (h *Handler) projectTestLimits(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project id"}`, http.StatusBadRequest)
		return
	}
	var path string
	if err := h.rdb().QueryRow(`SELECT path FROM projects WHERE id = ?`, id).Scan(&path); errors.Is(err, sql.ErrNoRows) {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	} else if err != nil {
		writeErr(w, err)
		return
	}
	rep, err := testlimits.ScanReport(path)
	if err != nil {
		// The row exists but its directory is gone or unreadable: a state of
		// the project, not a server fault.
		writeClientErr(w, http.StatusUnprocessableEntity, "project directory unreadable: "+err.Error())
		return
	}
	writeJSON(w, rep, nil)
}
