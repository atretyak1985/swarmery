package api

import (
	"net/http"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// debugSpawnsResponse is GET /api/debug/spawns: every child process the daemon
// started since it booted, per call site (internal/spawncount). Two reads and
// their `since`/`at` make a rate; the load simulator (internal/loadsim) does
// exactly that.
type debugSpawnsResponse struct {
	Since string                 `json:"since"`
	At    string                 `json:"at"`
	Total int64                  `json:"total"`
	Sites map[string]int64       `json:"sites"`
	Top   []spawncount.SiteCount `json:"top"`
}

// GET /api/debug/spawns — operator-only (requireDashboardSession), read-only.
func (h *Handler) debugSpawns(w http.ResponseWriter, _ *http.Request) {
	snap := spawncount.Snapshot()
	writeJSON(w, debugSpawnsResponse{
		Since: snap.Since.UTC().Format(time.RFC3339Nano),
		At:    time.Now().UTC().Format(time.RFC3339Nano),
		Total: snap.Total,
		Sites: snap.Sites,
		Top:   snap.Sorted(),
	}, nil)
}
