package api

// The notch companion's switch (internal/notchctl): is it installed, on and
// running, and one PUT that turns it on or off. Behind requireDashboardSession
// like the daemon settings: it starts and stops a program on this machine.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/notchctl"
)

// notchCtl is nil where there is no notch to switch: any system but macOS.
var notchCtl *notchctl.Controller

// AttachNotch wires the notch switch into the api layer.
func AttachNotch(c *notchctl.Controller) { notchCtl = c }

type notchDTO struct {
	Installed bool `json:"installed"`
	Enabled   bool `json:"enabled"`
	Running   bool `json:"running"`
}

// GET /api/notch → 200 notchDTO; all false where the notch cannot run.
func (h *Handler) getNotch(w http.ResponseWriter, _ *http.Request) {
	if notchCtl == nil {
		writeJSONStatus(w, http.StatusOK, notchDTO{})
		return
	}
	st, err := notchCtl.Status()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSONStatus(w, http.StatusOK, notchDTO(st))
}

// PUT /api/notch {"enabled":bool} → 200 notchDTO; 400 for another body, 409
// when the notch is not installed.
func (h *Handler) putNotch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxSettingBody)).Decode(&body); err != nil || body.Enabled == nil {
		writeClientErr(w, http.StatusBadRequest, `invalid body: want {"enabled":true|false}`)
		return
	}
	err := notchctl.ErrNotInstalled
	if notchCtl != nil {
		err = notchCtl.Set(*body.Enabled)
	}
	switch {
	case errors.Is(err, notchctl.ErrNotInstalled):
		writeClientErr(w, http.StatusConflict, err.Error())
	case err != nil:
		writeErr(w, err)
	default:
		h.getNotch(w, r)
	}
}
