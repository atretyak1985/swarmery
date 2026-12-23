package api

// GET /api/decisions/labels/{uuid} → {labels: SessionLabel | null}: the D2
// labels the decision classifier (internal/decide) gave a session.

import (
	"net/http"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/decide"
)

func (h *Handler) sessionDecisionLabels(w http.ResponseWriter, r *http.Request) {
	l, err := decide.LabelFor(h.DB, r.PathValue("uuid"))
	writeJSON(w, map[string]any{"labels": l}, err)
}
