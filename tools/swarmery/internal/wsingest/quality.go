// The phase doc's per-phase quality override: the `**Quality:**` header row
// (proportional quality gates, phase 1). It is stored VERBATIM on
// epic_phases.quality_header — the first word is the level, what follows a dash
// is the reason (`strict — D-3 (migration)`, `off — operator`) — and resolved
// into an effective level at run start by internal/quality, together with the
// project's `quality.level` and the prior forecast's size band.
//
// Same contract as ParseTDD: the header block only, the first `## ` section ends
// the scan, so a row quoted in the doc's embedded agent prompt is ignored.

package wsingest

import (
	"database/sql"
	"regexp"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
)

var (
	// docQualityRe matches the header line `**Quality:** strict`.
	docQualityRe = regexp.MustCompile(`(?i)^\s*\*\*Quality:\*\*\s*(.*?)\s*$`)
	// docQualityRowRe matches the header TABLE form `| **Quality** | strict |`.
	docQualityRowRe = regexp.MustCompile(`(?i)^\|\s*\*\*Quality:?\*\*\s*\|\s*(.*?)\s*\|\s*$`)
)

// ParseQuality returns the doc's `**Quality:**` header row as written, trimmed;
// "" when the header declares none. The value is NOT validated here — an
// unrecognized one is stored as written, treated as absent at run start, and
// linted quality_invalid (LintPhaseDoc). Pure; unit-tested.
func ParseQuality(text string) string {
	for _, line := range headerLines(text) {
		if cell, ok := headerCell(line, docQualityRe, docQualityRowRe); ok {
			return strings.TrimSpace(cell)
		}
	}
	return ""
}

// LintQualityInvalid: the doc's `**Quality:**` row does not start with one of
// off | standard | strict | auto, so the run ignores it and takes the project's
// level.
const LintQualityInvalid = "quality_invalid"

// qualityLint is the lint of the doc's `**Quality:**` row: nil when the doc has
// none or it starts with a level.
func qualityLint(md string) *PhaseDocLint {
	found := false
	cell := ""
	for _, line := range headerLines(md) {
		if c, ok := headerCell(line, docQualityRe, docQualityRowRe); ok {
			found, cell = true, strings.TrimSpace(c)
			break
		}
	}
	if !found {
		return nil
	}
	if _, _, ok := quality.HeaderValue(cell); ok {
		return nil
	}
	return &PhaseDocLint{
		Code: LintQualityInvalid,
		Message: "`**Quality:** " + cell + "` is not a quality level — write off | standard | strict | auto " +
			"(optionally followed by `— <reason>`); until then the run ignores the row and takes the project's level",
	}
}

// applyQualityHeader stores a phase's `**Quality:**` row. A separate statement
// rather than a PhaseUpsertSQL column, for the reason applyDecisionDeps gives:
// that statement's parameter list is pinned by the store's migration tests.
// Doc-owned — re-derived on every scan, back to empty when the row is deleted.
// quality_level / quality_source are the daemon's and are never written here.
func applyQualityHeader(tx *sql.Tx, taskID int64, p epicPhase) error {
	_, err := tx.Exec(`UPDATE epic_phases SET quality_header = ? WHERE workspace_task_id = ? AND doc_path = ?`,
		p.qualityHeader, taskID, p.docPath)
	return err
}
