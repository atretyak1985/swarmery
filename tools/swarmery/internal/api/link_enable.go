// Turning the swarmery-link mod's `control` option on from the dashboard: the
// composer's "Enable control" button on a terminal session that takes no
// messages. The option is written into the user settings of the account the
// session runs under (claudeacct.EnableLinkControl), because Claude Code reads
// plugin options from user settings only and each account has its own file.
package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
)

// linkControlEnabled is the 200 body of POST /api/sessions/{id}/link/enable-control.
type linkControlEnabled struct {
	// Account is the account whose settings carry the option.
	Account string `json:"account"`
	// SettingsFile is the file the option is set in.
	SettingsFile string `json:"settingsFile"`
	// Changed is false when the option was already on and nothing was written.
	Changed bool `json:"changed"`
}

// POST /api/sessions/{id}/link/enable-control — set the mod's control option
// for the account of this session. A session already running keeps the options
// it started with; the option reaches sessions started afterwards.
//
//	200 linkControlEnabled
//	400 invalid id
//	404 unknown session
//	409 the settings file cannot be safely rewritten (the reason names the file)
func (h *Handler) linkEnableControl(w http.ResponseWriter, r *http.Request) {
	sid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var account string
	err = h.DB.QueryRowContext(r.Context(),
		`SELECT COALESCE(NULLIF(account, ''), NULLIF(launch_account, ''), '') FROM sessions WHERE id = ?`, sid).Scan(&account)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeClientErr(w, http.StatusNotFound, "session not found")
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	if account == "" {
		account = ingest.DefaultAccount
	}
	path, changed, err := claudeacct.EnableLinkControl(account)
	if err != nil {
		writeClientErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, linkControlEnabled{Account: account, SettingsFile: path, Changed: changed}, nil)
}
