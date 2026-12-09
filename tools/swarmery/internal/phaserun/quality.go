package phaserun

import (
	"database/sql"
	"errors"
	"log"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// resolveQuality is the phase's effective quality level for the run starting
// now (proportional quality gates, phase 1): the project's `quality.level` from
// the same project.json files the test-first check reads, the doc's
// `**Quality:**` row from the doc bytes this start already holds, the PRIOR
// forecast's size band (what `auto` reads, as the complexity router reads it),
// and the SWARMERY_QUALITY_GATES kill switch, read live per start.
//
// Read-only and best-effort: nothing here can refuse a run. Stamped with the run
// in StartWith's opening UPDATE; no gate reads it yet.
func (s *Service) resolveQuality(phaseID int64, info phaseInfo, doc string) quality.Resolution {
	project, set := quality.ProjectLevel(projectJSONPaths(info)...)
	return quality.Effective(quality.Inputs{
		Project:    project,
		ProjectSet: set,
		Header:     wsingest.ParseQuality(doc),
		Band:       priorSizeBand(s.DB, phaseID),
		Disabled:   quality.GatesDisabled(),
	})
}

// priorSizeBand is the size band of the phase's latest non-post-hoc PRIOR
// forecast — the row applyPrior (route_signals.go) reads. "" when there is none
// or it cannot be read.
func priorSizeBand(db *sql.DB, phaseID int64) string {
	var size string
	err := db.QueryRow(`
		SELECT size_band
		  FROM phase_forecasts
		 WHERE phase_id = ? AND LOWER(TRIM(kind)) = 'prior' AND post_hoc = 0
		 ORDER BY id DESC LIMIT 1`, phaseID).Scan(&size)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("warning: phaserun: quality band phase=%d: %v", phaseID, err)
		}
		return ""
	}
	return strings.TrimSpace(size)
}
