package api

// GET /api/epics/{taskId}/phases/{phaseId}/files (phase 5, D-5): the files a
// phase's run actually changed, for the Forecast and actual tab's files row
// and file list. Read-only, like the reviews/reopens/findings reads beside
// it: never writes phase_actuals, and never changes what AfterRun records.
//
// Three sources, cheapest first:
//   - the phase never ran (no run_session_uuid)        → files: null
//   - a stored phase_actuals row for the CURRENT run    → that row, live=false
//   - the run has finished but nothing is stored yet    → a live git diff via
//     actuals.Recorder.Compute, live=true, cached per phase for
//     phaseFilesCacheTTL (Compute runs git on every call)
//   - the run has not finished                          → files: null, live=false
//
// Compute never runs for a phase still in progress (actuals.ErrNotFinished):
// an in-flight run's branch is incomplete, and nothing here should encourage
// reading it as a diff.

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/actuals"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/gitstat"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// phaseFilesGit is the git boundary a live measurement reads through, wired
// once at daemon startup next to AttachPhaseDiag; nil disables the live path
// (actuals.Recorder.Compute degrades to a DiffNote rather than panicking).
var phaseFilesGit worktree.Git

// phaseFilesRunRoot resolves a phase's repository the same way phaserun.Service
// does (phaserun.Service.RunRoot), so a live diff looks for the run's branch
// where it actually committed. nil disables the live path.
var phaseFilesRunRoot func(phaseID int64) (string, error)

// AttachPhaseFiles wires the git boundary and repo resolver the files
// endpoint's live-measurement path uses. Called once from cmd/swarmery next
// to AttachPhaseDiag; nil (unit tests) answers every undiffable case with
// files: null rather than attempting a measurement.
func AttachPhaseFiles(git worktree.Git, runRoot func(int64) (string, error)) {
	phaseFilesGit = git
	phaseFilesRunRoot = runRoot
}

// phaseFilesDTO mirrors the phase doc's contract: Files is JSON `null`, never
// `[]`, when nothing was measured — gitstat.FileStat already carries the
// {path,added,removed} shape the doc asks for.
type phaseFilesDTO struct {
	Files      []gitstat.FileStat `json:"files"`
	MeasuredAt string             `json:"measuredAt"`
	Live       bool               `json:"live"`
	Reason     string             `json:"reason"`
}

// phaseFilesCacheTTL bounds how often the live path re-runs git for the same
// phase (risk noted in the phase doc: Compute runs git per request).
const phaseFilesCacheTTL = 30 * time.Second

var phaseFilesCache = struct {
	mu      sync.Mutex
	entries map[int64]phaseFilesCacheEntry
}{entries: map[int64]phaseFilesCacheEntry{}}

type phaseFilesCacheEntry struct {
	at          time.Time
	sessionUUID string
	resp        phaseFilesDTO
}

// cachedLiveFiles answers from the cache when it is fresh AND still describes
// the phase's CURRENT run; a new run (different session uuid) always
// recomputes, so a stale measurement never survives past it.
func cachedLiveFiles(phaseID int64, sessionUUID string, compute func() phaseFilesDTO) phaseFilesDTO {
	phaseFilesCache.mu.Lock()
	defer phaseFilesCache.mu.Unlock()
	if e, ok := phaseFilesCache.entries[phaseID]; ok && e.sessionUUID == sessionUUID && time.Since(e.at) < phaseFilesCacheTTL {
		return e.resp
	}
	resp := compute()
	phaseFilesCache.entries[phaseID] = phaseFilesCacheEntry{at: time.Now(), sessionUUID: sessionUUID, resp: resp}
	return resp
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

// phaseFiles answers the three sources in order; h.DB is the caller's own
// handle, so this works the same against the daemon's db and a test's.
func (h *Handler) phaseFiles(phaseID int64) phaseFilesDTO {
	var sessionUUID, runState string
	err := h.DB.QueryRow(
		`SELECT COALESCE(run_session_uuid, ''), COALESCE(run_state, '') FROM epic_phases WHERE id = ?`,
		phaseID).Scan(&sessionUUID, &runState)
	if err != nil || sessionUUID == "" {
		return phaseFilesDTO{Reason: "phase has no recorded run", MeasuredAt: nowRFC3339()}
	}

	if files, measuredAt, ok := h.storedPhaseFiles(sessionUUID); ok {
		return phaseFilesDTO{Files: files, MeasuredAt: measuredAt}
	}

	switch runState {
	case "", "idle", "running":
		return phaseFilesDTO{Reason: "run is still in progress", MeasuredAt: nowRFC3339()}
	}

	return cachedLiveFiles(phaseID, sessionUUID, func() phaseFilesDTO {
		return h.livePhaseFiles(phaseID, sessionUUID)
	})
}

// storedPhaseFiles reads the CURRENT run's phase_actuals row, when one
// exists and was itself measured (files_json non-NULL). ok is false for "no
// such row" and for "a row exists but its diff was never measured" alike —
// both fall through to the live path.
func (h *Handler) storedPhaseFiles(sessionUUID string) (files []gitstat.FileStat, measuredAt string, ok bool) {
	var filesJSON sql.NullString
	err := h.DB.QueryRow(
		`SELECT files_json, computed_at FROM phase_actuals WHERE session_uuid = ?`,
		sessionUUID).Scan(&filesJSON, &measuredAt)
	if err != nil || !filesJSON.Valid {
		return nil, "", false
	}
	if jsonErr := json.Unmarshal([]byte(filesJSON.String), &files); jsonErr != nil {
		return nil, "", false
	}
	return files, measuredAt, true
}

// livePhaseFiles measures the CURRENT run on demand via actuals.Recorder —
// built fresh per call against h.DB (never the daemon's package-global
// recorder, so this also works against a test's own in-memory store).
func (h *Handler) livePhaseFiles(phaseID int64, sessionUUID string) phaseFilesDTO {
	if phaseFilesRunRoot == nil {
		return phaseFilesDTO{Reason: "live measurement not attached", Live: true, MeasuredAt: nowRFC3339()}
	}
	repoRoot, err := phaseFilesRunRoot(phaseID)
	if err != nil {
		return phaseFilesDTO{Reason: err.Error(), Live: true, MeasuredAt: nowRFC3339()}
	}
	rec := actuals.Recorder{DB: h.DB, Git: phaseFilesGit}
	a, err := rec.Compute(phaseID, sessionUUID, repoRoot, false)
	if err != nil {
		return phaseFilesDTO{Reason: err.Error(), Live: true, MeasuredAt: nowRFC3339()}
	}
	return phaseFilesDTO{Files: a.Files, MeasuredAt: a.ComputedAt, Live: true, Reason: a.DiffNote}
}

// getPhaseFiles — GET /api/epics/{taskId}/phases/{phaseId}/files. 200
// phaseFilesDTO; 404 unknown phase or a phase of another task.
func (h *Handler) getPhaseFiles(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	writeJSON(w, h.phaseFiles(phaseID), nil)
}
