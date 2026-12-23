package api

import (
	"strings"
)

// Friction triage states, derived per error-group key on every read.
const (
	frictionUntriaged   = "untriaged"
	frictionTracked     = "tracked"
	frictionFixProposed = "fix_proposed"
)

// frictionTriageDTO is an error group's triage state. It is derived in
// buildRetroFriction from recommendations and stored nowhere else.
type frictionTriageDTO struct {
	State            string `json:"state"` // untriaged | tracked | fix_proposed
	RecommendationID int64  `json:"recommendationId,omitempty"`
}

// frictionRec is the newest open error_group recommendation for one key.
type frictionRec struct {
	id     int64
	status string
}

// frictionTriageStates resolves the state of every key with one query: the
// open error_group recommendations targeting the keys. An accepted one reads
// fix_proposed, a proposed one tracked, none untriaged.
func (h *Handler) frictionTriageStates(keys []string) (map[string]frictionTriageDTO, error) {
	out := make(map[string]frictionTriageDTO, len(keys))
	if len(keys) == 0 {
		return out, nil
	}

	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = k
	}
	rows, err := h.DB.Query(`
		SELECT id, target, status FROM recommendations
		 WHERE target_kind = 'error_group'
		   AND status IN ('proposed','accepted','adopted')
		   AND target IN (?`+strings.Repeat(",?", len(keys)-1)+`)
		 ORDER BY created_at DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recs := map[string]frictionRec{}
	for rows.Next() {
		var target string
		var rec frictionRec
		if err := rows.Scan(&rec.id, &target, &rec.status); err != nil {
			return nil, err
		}
		if _, seen := recs[target]; !seen { // newest first: keep the first
			recs[target] = rec
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, k := range keys {
		rec, ok := recs[k]
		if !ok {
			out[k] = frictionTriageDTO{State: frictionUntriaged}
			continue
		}
		state := frictionTracked
		if rec.status == "accepted" || rec.status == "adopted" {
			state = frictionFixProposed
		}
		out[k] = frictionTriageDTO{State: state, RecommendationID: rec.id}
	}
	return out, nil
}
