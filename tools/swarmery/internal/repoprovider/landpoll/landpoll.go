// Package landpoll is the change-request status poller (phase-landing plan,
// phase 7): it asks the code host for the state of every phase whose landing
// opened a PR/MR, stores the normalized repoprovider.ChangeStatus on the phase,
// and flips landing_state to `merged` when the change lands.
//
// The daemon runs RunOnce on a ticker; the manual refresh endpoint calls
// RefreshOne. Both read and write epic_phases' landing columns (migration
// 0103) and nothing else:
//
//   - pr_status / pr_checked_at   the last read, always (a failed read stamps
//     pr_checked_at too, so one broken PR cannot hold the head of the queue);
//   - landing_state / landed_at   pr_open → merged, once, when State is merged
//     (returned → merged too: a phase sent back whose change request was merged
//     instead, unless its run is on);
//   - landing_error               cleared by a successful read, stamped
//     "<code>: <redacted detail>" by a failed one (the same shape the land
//     handler writes, so the project's auth banner reads both).
//
// A change request closed without merging keeps landing_state pr_open with
// status state "closed": the operator may reopen it, and only they decide
// what a closed PR means for the phase. The only branch the poller deletes is a
// MERGED change request's local run branch (settle.go, through Branches); a
// finished phase whose run branch is already gone is settled as merged there too.
//
// A change request opened outside the dashboard is discovered (land-criteria UX
// plan, phase 4, D7/D8): each tick also asks the host, through
// Provider.FindChangeRequest, about up to DiscoverMax ready/pushed phases that
// have a run branch and no change request recorded, each at most once per
// DiscoverMinAge (pr_checked_at doubles as "last asked"). A found one is
// recorded — landing_state pr_open, pr_url/pr_number/pr_provider — by a guarded
// UPDATE and read at once, so a merged one reaches merged in the same tick. A
// failed lookup on the tick stamps only pr_checked_at and is logged — never
// landing_error, which belongs to a landing the phase does not have yet. The
// poller never opens a change request.
//
// The one write it makes to the host is the autopilot merge pass (plan 099,
// automerge.go): on a plan whose autopilot switch is on, a pr_open phase whose
// gates are all green, read in the same tick, is merged at the head its gates
// judged and recorded as an `(auto: merge)` decision; the next status read
// flips it to merged as it does any merge. Off while Poller.AutoMerge is nil.
//
// The one criterion it does tick is the class landing closes (phase-run
// outcomes plan, phase 3, D3): the moment a phase flips to merged, every
// unticked `[LAND]` criterion in its doc is ticked (wsingest.TickCriteriaByClass,
// atomic); the plan-dir watcher sees the atomic rename and its rescan folds the
// new count in (the merge's own plan_updated event only refreshes the page —
// the scanner publishes a second one once the counts are in). Executable and `[MANUAL]` criteria are
// never touched — done and landed stay separate facts (D2). When that tick
// leaves the doc with no open criterion, the phase is handed to PlanReview, so
// the plan branch review starts on a merge as it does on a run's `done` stamp.
//
// Imports: repoprovider, credstore, wsingest and database/sql only. The api-side effects
// (the plan_updated WS event, the project's auth-expired mark) arrive as funcs,
// the repo a phase ran in arrives through RepoDir (production:
// phaserun.Service.RunRoot) and the plan review through the PlanReviewHook
// interface (production: *phaserun.Service), and the external needs of
// access-error stops through the AccessNeeds interface (access_needs.go), and
// the autopilot merge pass's gates and record through AutoMergeHooks
// (production: *phaserun.Service), so this package imports neither
// internal/api nor internal/phaserun.
package landpoll

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider/credstore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// DefaultMax is how many change requests one RunOnce reads when Poller.Max is
// unset: one `gh pr view` / `glab mr view` each, well under any host's rate limit.
const DefaultMax = 20

// DefaultDiscoverMax is how many phases one RunOnce asks the host about when
// Poller.DiscoverMax is unset (one `gh pr list` / `glab mr list` each), and
// DiscoverMinAge how long a phase that was asked about waits before it is asked
// again (land-criteria UX plan, D8). pr_checked_at doubles as "last asked".
const (
	DefaultDiscoverMax = 5
	DiscoverMinAge     = time.Hour
)

// Landing states the poller reads and writes (epic_phases.landing_state; the
// same wire values as internal/api's landing constants).
const (
	StateNone   = "none"
	StatePushed = "pushed"
	StatePROpen = "pr_open"
	StateMerged = "merged"
	// StateReturned: the operator sent the phase back; its change request, when
	// it had one, is still the phase's.
	StateReturned = "returned"
)

// landing_error codes. CodeNotAuthenticated matches the land handler's
// `not-authenticated` prefix, which the project's auth banner keys on.
const (
	CodeNotAuthenticated = "not-authenticated"
	CodeBinaryMissing    = "binary-missing"
	CodeNoRemote         = "no-remote"
	CodeProviderUnknown  = "provider-unknown"
	CodeStatusFailed     = "status-failed"
)

// Sentinels RefreshOne returns before any provider call.
var (
	// ErrPhaseNotFound: no epic_phases row has the id.
	ErrPhaseNotFound = errors.New("phase not found")
	// ErrNoChangeRequest: the phase has no change request to read — its
	// landing_state is neither pr_open nor merged (nor returned with no run on),
	// or it carries neither a URL nor a number.
	ErrNoChangeRequest = errors.New("phase has no change request")
	// ErrNoChangeRequestFound: the phase could have a change request (ready or
	// pushed, with a run branch), the host was asked, and it has no open or
	// merged one for the run branch.
	ErrNoChangeRequestFound = errors.New("no open or merged change request for the run branch")
)

// PlanReviewHook starts the plan branch review of a phase's plan when the plan
// is complete (production: *phaserun.Service, whose own check decides). The
// api package declares its own twin for the Criteria-tab tick.
type PlanReviewHook interface {
	MaybePlanReview(phaseID int64, docPath string)
}

// Poller reads change-request status for landed phases. DB and Factory are
// required; every other field has a default.
type Poller struct {
	// DB is the daemon's store (migration 0103 applied).
	DB *sql.DB
	// Factory builds the provider for a kind (production: providers.Factory
	// over repoprovider.OSExec and credstore.Env).
	Factory func(kind repoprovider.Kind) (repoprovider.Provider, error)
	// Exec runs the local git reads repoprovider.Detect makes to find the
	// remote. nil ⇒ repoprovider.OSExec{}.
	Exec repoprovider.Exec
	// RepoDir resolves the repository the phase ran in (production:
	// (&phaserun.Service{DB: db}).RunRoot). nil ⇒ the project path.
	RepoDir func(phaseID int64) (string, error)
	// Clock stamps pr_checked_at and landed_at. nil ⇒ time.Now.
	Clock func() time.Time
	// Publish announces that a phase's landing changed, with the phase's
	// workspace task id (production: api's plan_updated publisher). nil ⇒ none.
	Publish func(taskID int64)
	// OnAuthExpired is told the project whose credentials the host rejected
	// (production: api.MarkVcsAuthExpired). nil ⇒ none.
	OnAuthExpired func(projectID int64)
	// Logf logs per-PR failures; every argument is already redacted. nil ⇒ none.
	Logf func(format string, args ...any)
	// PlanReview is told when a merge's [LAND] tick closed the last open
	// criterion of the phase's doc. nil ⇒ none.
	PlanReview PlanReviewHook
	// Max caps the change requests one RunOnce reads. ≤0 ⇒ DefaultMax.
	Max int
	// DiscoverMax caps the phases one RunOnce asks the host to find a change
	// request for. ≤0 ⇒ DefaultDiscoverMax.
	DiscoverMax int
	// Branches probes and deletes run branches (settle.go): a finished phase
	// whose run branch is gone is settled as merged, and a merged change
	// request's run branch is deleted. nil ⇒ neither runs.
	Branches RunBranches
	// SettleMax caps the phases one RunOnce probes for a gone run branch.
	// ≤0 ⇒ DefaultSettleMax.
	SettleMax int
	// CleanupMax caps the merged phases one RunOnce retries the run-branch
	// cleanup for (settle.go, cleanupRetryPass). ≤0 ⇒ DefaultCleanupMax.
	CleanupMax int
	// AccessNeeds lists and resolves the external needs of access-error stops
	// (access_needs.go). nil ⇒ the needs pass does not run.
	AccessNeeds AccessNeeds
	// PlanPRs follows the plan PRs (production: *planstate.Poller) at the end
	// of every RunOnce, and is told when a phase's change request merged, so
	// the mirror of the default branch moves with it. nil ⇒ neither.
	PlanPRs PlanPRHook
	// PlanDocs writes the [LAND] tick of a phase whose plan's state says where
	// its document is written (production: *phaserun.Service — a merged plan's
	// tick goes to the plan's overlay and record branch, never into the mirror
	// or the operator's checkout of the default branch). nil, or a document it
	// does not route, ⇒ the doc is ticked in place.
	PlanDocs PlanDocWriter
	// AutoMerge is the phaserun side of the autopilot merge pass (automerge.go:
	// the plan's switch, the phase's gates, its run slot, open decisions and
	// judged head, and the record of a merge). nil ⇒ the pass does not run and
	// the daemon merges nothing.
	AutoMerge AutoMergeHooks

	// mergeLogged keeps the autopilot merge pass's log lines to one per phase
	// and cause (logMergeOnce).
	mergeLogMu  sync.Mutex
	mergeLogged map[string]struct{}

	// needLogged rate-limits a failing need's log line (needErr).
	needLogMu  sync.Mutex
	needLogged map[string]time.Time
}

// PlanPRHook is the plan-PR side of a tick (internal/planstate): its own
// change requests, and the mirror a phase merge moves. An interface so this
// package does not import planstate.
type PlanPRHook interface {
	// PollPlanPRs reads every open plan PR once (merged, closed, renumbered).
	PollPlanPRs(ctx context.Context) (checked, changed int, err error)
	// PhaseMerged is told the workspace task of a phase whose change request
	// merged.
	PhaseMerged(ctx context.Context, taskID int64)
}

// PlanDocWriter ticks the [LAND] criteria of a phase's document where its
// plan's state says the document is written (internal/planstate.WriteTarget).
// handled=false: the document is not routed and the caller ticks docPath.
type PlanDocWriter interface {
	TickLandRouted(phaseID int64, docPath string) (handled bool, ticked int, err error)
}

// phaseRow is what one poll needs to know about a phase.
type phaseRow struct {
	phaseID, taskID, projectID int64
	projectPath                string
	docPath                    string
	landingState               string
	provider, url              string
	number                     int
	status, landingError       sql.NullString
	runBranch, runState        string
}

// selectColumns is the SELECT list scanRow reads, over epic_phases e → tasks t
// → projects p (the same join the landing handlers use).
const selectColumns = `
	SELECT e.id, e.workspace_task_id, p.id, COALESCE(p.path, ''), COALESCE(e.doc_path, ''), e.landing_state,
	       COALESCE(e.pr_provider, ''), COALESCE(e.pr_url, ''), COALESCE(e.pr_number, 0),
	       e.pr_status, e.landing_error, COALESCE(e.run_branch, ''), COALESCE(e.run_state, '')
	  FROM epic_phases e
	  JOIN tasks t ON t.id = e.workspace_task_id
	  JOIN projects p ON p.id = t.project_id`

type scanner interface{ Scan(dest ...any) error }

func scanRow(s scanner) (phaseRow, error) {
	var r phaseRow
	err := s.Scan(&r.phaseID, &r.taskID, &r.projectID, &r.projectPath, &r.docPath, &r.landingState,
		&r.provider, &r.url, &r.number, &r.status, &r.landingError, &r.runBranch, &r.runState)
	r.projectPath = strings.TrimSpace(r.projectPath)
	return r, err
}

// RunOnce reads the status of up to Max open change requests, the ones read
// longest ago first (never-read first), then asks the host for a change request
// on up to DiscoverMax ready/pushed phases that have none recorded (discover),
// and stores what it learns. checked is how many host reads it made (status and
// discovery); changed is how many phases' landing changed (and were published).
// A per-phase failure is stamped on that phase (a discovery failure only as
// pr_checked_at) and logged, and the rest are still read; err is non-nil only when the tick itself failed (the store, or
// ctx ending).
func (p *Poller) RunOnce(ctx context.Context) (checked, changed int, err error) {
	limit := p.Max
	if limit <= 0 {
		limit = DefaultMax
	}
	discoverLimit := p.DiscoverMax
	if discoverLimit <= 0 {
		discoverLimit = DefaultDiscoverMax
	}
	// Read every row of both passes before writing any: the store runs on one
	// connection, so an UPDATE issued while a cursor is open would wait on itself.
	// A returned phase keeps its change request, and the operator may merge it
	// instead of sending the work back: it is read too, unless its run is on.
	batch, err := p.selectRows(ctx, "open change requests", selectColumns+`
		 WHERE e.landing_state = ?
		    OR (e.landing_state = ? AND COALESCE(e.run_state, '') <> 'running'
		        AND (COALESCE(e.pr_url, '') <> '' OR COALESCE(e.pr_number, 0) > 0))
		 ORDER BY e.pr_checked_at IS NOT NULL, e.pr_checked_at, e.id
		 LIMIT ?`, StatePROpen, StateReturned, limit)
	if err != nil {
		return 0, 0, err
	}
	// Discovery candidates (D8): a run branch, no change request recorded, ready
	// (none + run done) or pushed, a [LAND] criterion still open or already
	// pushed, a live plan, and not asked within DiscoverMinAge.
	staleBefore := p.now().Add(-DiscoverMinAge).UTC().Format(time.RFC3339)
	candidates, err := p.selectRows(ctx, "discovery candidates", selectColumns+`
		 WHERE COALESCE(e.run_branch, '') <> ''
		   AND COALESCE(e.pr_url, '') = '' AND COALESCE(e.pr_number, 0) = 0
		   AND (e.landing_state = ? OR (COALESCE(e.landing_state, ?) = ? AND e.run_state = 'done'))
		   AND (e.criteria_land_open > 0 OR e.landing_state = ?)
		   AND t.archived_at IS NULL
		   AND (e.pr_checked_at IS NULL OR e.pr_checked_at < ?)
		 ORDER BY e.pr_checked_at IS NOT NULL, e.pr_checked_at, e.id
		 LIMIT ?`, StatePushed, StateNone, StateNone, StatePushed, staleBefore, discoverLimit)
	if err != nil {
		return 0, 0, err
	}

	if err := p.cleanupRetryPass(ctx); err != nil {
		return 0, 0, err
	}

	dets := map[string]detection{}
	// fresh: the statuses this tick read for phases still pr_open — the only
	// ones the autopilot merge pass judges.
	fresh := map[int64]repoprovider.ChangeStatus{}
	for _, r := range batch {
		if err := ctx.Err(); err != nil {
			return checked, changed, err
		}
		checked++
		res, err := p.poll(ctx, r, dets)
		if err != nil {
			return checked, changed, err
		}
		noteFresh(fresh, r, res)
		if res.changed {
			changed++
		}
	}
	for _, r := range candidates {
		if err := ctx.Err(); err != nil {
			return checked, changed, err
		}
		checked++
		res, _, err := p.discover(ctx, r, dets, true)
		if err != nil {
			return checked, changed, err
		}
		noteFresh(fresh, r, res)
		if res.changed {
			changed++
		}
	}
	// The autopilot merge pass, over this tick's reads. A merge changes no
	// landing here: the next status read flips the phase to merged.
	if _, err := p.autoMergePass(ctx, fresh, dets); err != nil {
		return checked, changed, err
	}
	settled, err := p.settlePass(ctx)
	changed += settled
	if err != nil {
		return checked, changed, err
	}
	needsChecked, needsChanged, err := p.needsPass(ctx, dets)
	checked += needsChecked
	changed += needsChanged
	if err != nil {
		return checked, changed, err
	}
	if p.PlanPRs != nil {
		// A plan PR the host cannot answer is the plan's problem, not the
		// tick's: logged, and the phase passes above already stand.
		planChecked, planChanged, err := p.PlanPRs.PollPlanPRs(ctx)
		checked += planChecked
		changed += planChanged
		if err != nil {
			p.logf("landpoll: plan PRs: %v", err)
		}
	}
	return checked, changed, nil
}

// selectRows runs q and reads every row before returning, so the caller's
// writes never run while its cursor is open. what names the query in errors.
func (p *Poller) selectRows(ctx context.Context, what, q string, args ...any) ([]phaseRow, error) {
	rows, err := p.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("landpoll: select %s: %w", what, err)
	}
	var out []phaseRow
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("landpoll: scan: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("landpoll: select %s: %w", what, err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("landpoll: select %s: %w", what, err)
	}
	return out, nil
}

// returnedReadable reports whether r is a returned phase whose change request
// may be read: it has one, and no run is working on the branch.
func returnedReadable(r phaseRow) bool {
	return r.landingState == StateReturned && r.runState != "running" && (r.url != "" || r.number > 0)
}

// discoverable reports whether RefreshOne may ask the host to find r's change
// request: a run branch, none recorded, and ready (none + run done) or pushed.
// Unlike RunOnce's candidates it needs no open [LAND] criterion and ignores
// DiscoverMinAge — the operator asked.
func discoverable(r phaseRow) bool {
	if r.runBranch == "" || r.url != "" || r.number > 0 {
		return false
	}
	switch r.landingState {
	case StatePushed:
		return true
	case StateNone, "":
		return r.runState == "done"
	default:
		return false
	}
}

// discover asks the host for the change request whose source branch is r's run
// branch. Not found ⇒ only pr_checked_at is stamped (the throttle). Found ⇒ the
// phase is moved to pr_open with the reference by a guarded UPDATE (a land or a
// second tick that recorded one first wins, and nothing is written), then read
// at once through poll, so a merged change request reaches merged — and its
// [LAND] tick — in the same pass. found reports whether the host has one.
//
// A failed host call depends on who asked. The operator's click (background
// false) stamps it like a failed status read — landing_error and pr_checked_at —
// and RefreshOne returns it. The background tick (background true) stamps only
// pr_checked_at, so the throttle still advances, and logs it: a phase with no
// change request has no landing to fail, and a transient gh failure or an
// expired token written to landing_error would stay on the ready phase (and
// keep the project's auth banner up through it) until a land clears it. A
// rejected credential still tells OnAuthExpired, which the next probe answers.
// Not found never touches landing_error either: the land handler's own error on
// a pushed phase ("pushed but the PR was not opened") stays until a land or a
// discovery clears it.
func (p *Poller) discover(ctx context.Context, r phaseRow, dets map[string]detection, background bool) (res pollResult, found bool, err error) {
	now := p.now()
	ts := now.UTC().Format(time.RFC3339)
	ref, found, readErr := p.find(ctx, r, dets)
	if readErr != nil && !background {
		changed, err := p.stampFailure(r, readErr, now)
		return pollResult{state: r.landingState, changed: changed, readErr: readErr}, false, err
	}
	if readErr != nil {
		code, detail := Classify(readErr)
		p.logf("landpoll: phase %d (task %d): discovery failed: %s: %s", r.phaseID, r.taskID, code, detail)
		if code == CodeNotAuthenticated && p.OnAuthExpired != nil {
			p.OnAuthExpired(r.projectID)
		}
		if _, err := p.DB.Exec(`UPDATE epic_phases SET pr_checked_at = ? WHERE id = ?`, ts, r.phaseID); err != nil {
			return pollResult{}, false, fmt.Errorf("landpoll: stamp discovery of phase %d: %w", r.phaseID, err)
		}
		return pollResult{state: r.landingState, readErr: readErr}, false, nil
	}
	if !found || (ref.URL == "" && ref.Number <= 0) {
		if _, err := p.DB.Exec(`UPDATE epic_phases SET pr_checked_at = ? WHERE id = ?`, ts, r.phaseID); err != nil {
			return pollResult{}, false, fmt.Errorf("landpoll: stamp discovery of phase %d: %w", r.phaseID, err)
		}
		return pollResult{state: r.landingState}, false, nil
	}
	var number any
	if ref.Number > 0 {
		number = ref.Number
	}
	out, err := p.DB.Exec(`UPDATE epic_phases
		    SET landing_state = ?, pr_url = ?, pr_number = ?, pr_provider = ?, pr_checked_at = ?, landing_error = NULL
		  WHERE id = ? AND COALESCE(landing_state, ?) IN (?, ?) AND COALESCE(pr_url, '') = ''`,
		StatePROpen, ref.URL, number, string(ref.Provider), ts, r.phaseID, StateNone, StateNone, StatePushed)
	if err != nil {
		return pollResult{}, true, fmt.Errorf("landpoll: record discovery on phase %d: %w", r.phaseID, err)
	}
	if n, _ := out.RowsAffected(); n == 0 {
		return pollResult{state: r.landingState}, true, nil // recorded elsewhere first
	}
	p.logf("landpoll: phase %d discovered %s for %s", r.phaseID, ref.URL, r.runBranch)
	r.landingState, r.url, r.number, r.provider = StatePROpen, ref.URL, ref.Number, string(ref.Provider)
	r.status, r.landingError = sql.NullString{}, sql.NullString{}
	res, err = p.poll(ctx, r, dets)
	res.changed = true // poll published the never-read status (or its failure)
	return res, true, err
}

// RefreshOne reads one phase's change request now, for the manual refresh
// endpoint. It returns the stored status and the phase's landing state after
// the read. ErrPhaseNotFound / ErrNoChangeRequest come before any provider
// call; a provider failure is stamped on the phase (as RunOnce does) AND
// returned, wrapping the classified repoprovider error (errors.Is works on
// repoprovider.ErrNotAuthenticated etc.). A merged phase is re-read but never
// leaves merged.
//
// A ready or pushed phase with a run branch and no change request recorded is
// discovered instead (discover, without the DiscoverMinAge throttle): the host
// having none is ErrNoChangeRequestFound; a found one is recorded and read, and
// a failure of that first status read is stamped on the phase, not returned —
// the change request IS recorded.
//
// A pr_open phase of an autopilot plan whose read succeeded then goes through
// the autopilot merge pass, under the same gates a tick applies (automerge.go):
// the operator's click may merge it, and a merge the host accepted is read
// again at once, so the answer shows what the merge did.
func (p *Poller) RefreshOne(ctx context.Context, phaseID int64) (repoprovider.ChangeStatus, string, error) {
	r, err := scanRow(p.DB.QueryRowContext(ctx, selectColumns+` WHERE e.id = ?`, phaseID))
	if errors.Is(err, sql.ErrNoRows) {
		return repoprovider.ChangeStatus{}, "", ErrPhaseNotFound
	}
	if err != nil {
		return repoprovider.ChangeStatus{}, "", fmt.Errorf("landpoll: load phase %d: %w", phaseID, err)
	}
	// A run branch that is gone has no change request to find by its name:
	// settle it (settle.go) instead of asking the host.
	if settled, err := p.SettleOne(ctx, phaseID); err != nil {
		return repoprovider.ChangeStatus{}, r.landingState, err
	} else if settled {
		return repoprovider.ChangeStatus{}, StateMerged, nil
	}
	if discoverable(r) {
		dets := map[string]detection{}
		res, found, err := p.discover(ctx, r, dets, false)
		switch {
		case err != nil:
			return repoprovider.ChangeStatus{}, r.landingState, err
		case !found && res.readErr != nil:
			return repoprovider.ChangeStatus{}, r.landingState, res.readErr
		case !found:
			return repoprovider.ChangeStatus{}, r.landingState, ErrNoChangeRequestFound
		}
		if res, err = p.autoMergeRefreshed(ctx, r.phaseID, res, dets); err != nil {
			return repoprovider.ChangeStatus{}, r.landingState, err
		}
		return res.status, res.state, nil
	}
	if r.landingState != StatePROpen && r.landingState != StateMerged && !returnedReadable(r) {
		return repoprovider.ChangeStatus{}, r.landingState, ErrNoChangeRequest
	}
	if r.url == "" && r.number <= 0 {
		return repoprovider.ChangeStatus{}, r.landingState, ErrNoChangeRequest
	}
	dets := map[string]detection{}
	res, err := p.poll(ctx, r, dets)
	if err != nil {
		return repoprovider.ChangeStatus{}, r.landingState, err
	}
	if res.readErr != nil {
		return repoprovider.ChangeStatus{}, r.landingState, res.readErr
	}
	if res, err = p.autoMergeRefreshed(ctx, r.phaseID, res, dets); err != nil {
		return repoprovider.ChangeStatus{}, r.landingState, err
	}
	return res.status, res.state, nil
}

// pollResult is one poll's outcome. readErr is the provider-side failure that
// was stamped on the phase; the error poll itself returns is a store failure.
type pollResult struct {
	status  repoprovider.ChangeStatus
	state   string
	changed bool
	readErr error
}

// detection is a repo dir's Detect answer, cached for one tick.
type detection struct {
	det repoprovider.Detection
	err error
}

// poll reads r's change request and writes the outcome.
func (p *Poller) poll(ctx context.Context, r phaseRow, dets map[string]detection) (pollResult, error) {
	now := p.now()
	st, readErr := p.read(ctx, r, dets)
	if readErr != nil {
		changed, err := p.stampFailure(r, readErr, now)
		return pollResult{state: r.landingState, changed: changed, readErr: readErr}, err
	}
	st.CheckedAt = now
	return p.store(r, st, now)
}

// read resolves the phase's target and provider and asks for the status.
func (p *Poller) read(ctx context.Context, r phaseRow, dets map[string]detection) (repoprovider.ChangeStatus, error) {
	if r.url == "" && r.number <= 0 {
		return repoprovider.ChangeStatus{}, ErrNoChangeRequest
	}
	prov, target, kind, err := p.resolve(ctx, r, dets)
	if err != nil {
		return repoprovider.ChangeStatus{}, err
	}
	return prov.Status(ctx, target, repoprovider.ChangeRef{URL: r.url, Number: r.number, Provider: kind})
}

// find resolves the phase's target and provider and asks for the change
// request whose source branch is the phase's run branch.
func (p *Poller) find(ctx context.Context, r phaseRow, dets map[string]detection) (repoprovider.ChangeRef, bool, error) {
	prov, target, _, err := p.resolve(ctx, r, dets)
	if err != nil {
		return repoprovider.ChangeRef{}, false, err
	}
	return prov.FindChangeRequest(ctx, target, r.runBranch)
}

// resolve finds the repo the phase ran in, its origin remote (Detect, cached per
// repo dir for one tick) and the provider for the phase's stored kind — or, with
// none stored, the detected one.
func (p *Poller) resolve(ctx context.Context, r phaseRow, dets map[string]detection) (repoprovider.Provider, repoprovider.Target, repoprovider.Kind, error) {
	var none repoprovider.Target
	repoDir := r.projectPath
	if p.RepoDir != nil {
		dir, err := p.RepoDir(r.phaseID)
		if err != nil {
			return nil, none, "", fmt.Errorf("resolve the phase's repo: %w", err)
		}
		repoDir = dir
	}
	if repoDir == "" {
		return nil, none, "", errors.New("the project has no known path")
	}
	d, ok := dets[repoDir]
	if !ok {
		// cfg is the PROJECT's vcs config, never repoDir's (a multi-repo phase
		// runs in a sub-repo whose own .claude/ is not where vcs.provider lives).
		// No prober: the kind the change request was opened with is stored, and
		// discovery on a self-hosted host relies on vcs.provider (or the host
		// name) the way the land handler's own detection does.
		d.det, d.err = repoprovider.Detect(ctx, p.exec(), repoDir, repoprovider.LoadConfig(r.projectPath), nil)
		dets[repoDir] = d
	}
	if d.err != nil {
		return nil, none, "", d.err
	}
	kind := repoprovider.Kind(r.provider)
	if kind != repoprovider.KindGitHub && kind != repoprovider.KindGitLab {
		kind = d.det.Kind
	}
	prov, err := p.Factory(kind)
	if err != nil {
		return nil, none, "", err
	}
	return prov, repoprovider.Target{RepoDir: repoDir, RemoteName: repoprovider.DefaultRemote, Remote: d.det.Remote}, kind, nil
}

// store writes a successful read: always the status and its time, the merged
// flip when the change landed (landed_at = the host's merge time, or now when
// it reports none), and a cleared landing_error. The phase is
// published when anything the UI shows changed — not for a re-read that only
// moved checkedAt, which would refetch every open plan on every tick.
func (p *Poller) store(r phaseRow, st repoprovider.ChangeStatus, now time.Time) (pollResult, error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return pollResult{}, fmt.Errorf("landpoll: encode status: %w", err)
	}
	ts := now.UTC().Format(time.RFC3339)
	res := pollResult{status: st, state: r.landingState}
	merging := (r.landingState == StatePROpen || r.landingState == StateReturned) &&
		st.State == repoprovider.StateMerged

	var q string
	args := []any{string(raw), ts}
	if merging {
		// Guarded on the state it was read in: a return, a finished run or a
		// refresh racing this tick decides.
		q = `UPDATE epic_phases
		        SET pr_status = ?, pr_checked_at = ?, landing_error = NULL,
		            landing_state = ?, landed_at = ?
		      WHERE id = ? AND landing_state = ?
		        AND NOT (landing_state = 'returned' AND COALESCE(run_state, '') = 'running')`
		landedAt := ts
		if !st.MergedAt.IsZero() {
			landedAt = st.MergedAt.UTC().Format(time.RFC3339)
		}
		args = append(args, StateMerged, landedAt, r.phaseID, r.landingState)
	} else {
		q = `UPDATE epic_phases SET pr_status = ?, pr_checked_at = ?, landing_error = NULL WHERE id = ?`
		args = append(args, r.phaseID)
	}
	out, err := p.DB.Exec(q, args...)
	if err != nil {
		return pollResult{}, fmt.Errorf("landpoll: store status of phase %d: %w", r.phaseID, err)
	}
	if n, _ := out.RowsAffected(); n == 0 {
		return res, nil // the phase moved under us; its new owner publishes
	}
	if merging {
		res.state = StateMerged
		p.tickLand(r)
		p.cleanupMerged(r, false)
		if p.PlanPRs != nil {
			// The fetch inside carries its own network budget.
			p.PlanPRs.PhaseMerged(context.Background(), r.taskID)
		}
	}
	res.changed = merging || r.landingError.Valid || statusChanged(r.status, st)
	if res.changed {
		p.publish(r.taskID)
	}
	return res, nil
}

// tickLand ticks the [LAND] criteria of a phase that just merged. Best effort:
// the merge is already stored, so a doc that cannot be written is logged and
// left for the operator (the Criteria tab ticks by hand), never retried here. A
// doc that is gone (an archived or renamed plan) has nothing to tick. A tick
// that leaves the doc with no open criterion hands the phase to PlanReview.
func (p *Poller) tickLand(r phaseRow) {
	if p.tickLandOnly(r) > 0 {
		p.planReviewIfClosed(r)
	}
}

// tickLandOnly is tickLand without the plan review hand-off (a settled phase has
// no branch left to review). It returns how many criteria it ticked.
func (p *Poller) tickLandOnly(r phaseRow) int {
	if r.docPath == "" {
		return 0
	}
	if p.PlanDocs != nil {
		handled, n, err := p.PlanDocs.TickLandRouted(r.phaseID, r.docPath)
		switch {
		case !handled:
		case err != nil:
			p.logf("landpoll: phase %d (task %d) merged, but ticking its [LAND] criteria in the plan's record failed: %v", r.phaseID, r.taskID, err)
			return 0
		default:
			if n > 0 {
				p.logf("landpoll: phase %d (task %d) merged: ticked %d [LAND] criteria in the plan's record", r.phaseID, r.taskID, n)
			}
			return n
		}
	}
	n, err := wsingest.TickCriteriaByClass(r.docPath, wsingest.ClassLand)
	switch {
	case err != nil && errors.Is(err, fs.ErrNotExist):
		return 0
	case err != nil:
		p.logf("landpoll: phase %d (task %d) merged, but ticking its [LAND] criteria failed: %v", r.phaseID, r.taskID, err)
		return 0
	case n > 0:
		p.logf("landpoll: phase %d (task %d) merged: ticked %d [LAND] criteria", r.phaseID, r.taskID, n)
	}
	return n
}

// planReviewIfClosed hands r's phase to PlanReview when its doc, re-read after
// the [LAND] tick, has no open criterion left — an open executable or [MANUAL]
// one keeps the plan unfinished. An unreadable doc triggers nothing.
func (p *Poller) planReviewIfClosed(r phaseRow) {
	if p.PlanReview == nil {
		return
	}
	body, err := os.ReadFile(r.docPath)
	if err != nil {
		return
	}
	if done, total := wsingest.CountCheckboxes(string(body)); total == 0 || done < total {
		return
	}
	p.PlanReview.MaybePlanReview(r.phaseID, r.docPath)
}

// statusChanged reports whether st differs from the stored status in anything
// but checkedAt (and mergedAt, which pr_status does not store). No (or an
// unreadable) stored status counts as changed.
func statusChanged(stored sql.NullString, st repoprovider.ChangeStatus) bool {
	if !stored.Valid {
		return true
	}
	var prev repoprovider.ChangeStatus
	if json.Unmarshal([]byte(stored.String), &prev) != nil {
		return true
	}
	prev.CheckedAt, st.CheckedAt = time.Time{}, time.Time{}
	prev.MergedAt, st.MergedAt = time.Time{}, time.Time{}
	// Never stored (json:"-"), so never a change.
	st.URL, st.Base = "", ""
	return prev != st
}

// stampFailure records a failed read on the phase: landing_error (redacted,
// code-prefixed) and pr_checked_at, so the phase rotates to the back of the
// queue. A rejected credential also marks the project's auth expired. The phase
// is published only when its landing_error text changed.
func (p *Poller) stampFailure(r phaseRow, readErr error, now time.Time) (bool, error) {
	code, detail := Classify(readErr)
	msg := code + ": " + detail
	p.logf("landpoll: phase %d (task %d): %s", r.phaseID, r.taskID, msg)
	if code == CodeNotAuthenticated && p.OnAuthExpired != nil {
		p.OnAuthExpired(r.projectID)
	}
	if _, err := p.DB.Exec(`UPDATE epic_phases SET landing_error = ?, pr_checked_at = ? WHERE id = ?`,
		msg, now.UTC().Format(time.RFC3339), r.phaseID); err != nil {
		return false, fmt.Errorf("landpoll: stamp failure on phase %d: %w", r.phaseID, err)
	}
	if r.landingError.Valid && r.landingError.String == msg {
		return false, nil
	}
	p.publish(r.taskID)
	return true, nil
}

// Classify maps a failed read onto its landing_error code and a redacted,
// bounded detail — the tool's own output for a classified provider error,
// the error's message otherwise.
func Classify(err error) (code, detail string) {
	switch {
	case errors.Is(err, repoprovider.ErrNotAuthenticated):
		code = CodeNotAuthenticated
	case errors.Is(err, repoprovider.ErrBinaryMissing):
		code = CodeBinaryMissing
	case errors.Is(err, repoprovider.ErrNoRemote):
		code = CodeNoRemote
	case errors.Is(err, repoprovider.ErrUnknownProvider):
		code = CodeProviderUnknown
	default:
		code = CodeStatusFailed
	}
	var pe *repoprovider.Error
	if errors.As(err, &pe) && pe.Detail != "" {
		return code, credstore.Redact(pe.Detail)
	}
	return code, credstore.RedactedTail("", err, repoprovider.OutputTail)
}

func (p *Poller) now() time.Time {
	if p.Clock != nil {
		return p.Clock()
	}
	return time.Now()
}

func (p *Poller) exec() repoprovider.Exec {
	if p.Exec != nil {
		return p.Exec
	}
	return repoprovider.OSExec{}
}

func (p *Poller) publish(taskID int64) {
	if p.Publish != nil {
		p.Publish(taskID)
	}
}

func (p *Poller) logf(format string, args ...any) {
	if p.Logf != nil {
		p.Logf(format, args...)
	}
}
