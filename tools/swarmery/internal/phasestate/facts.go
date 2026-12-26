package phasestate

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// ErrPhaseNotFound: no epic_phases row (joined to its plan and project) has the id.
var ErrPhaseNotFound = errors.New("phasestate: phase not found")

// Facts is everything Derive ranks. LoadFacts fills the database half; WithGit
// adds what only the repository can say; the api layer fills the two in-flight
// flags from the live run service.
type Facts struct {
	PhaseID int64
	TaskID  int64
	DocPath string
	// DocStatus is the doc's own `Status:` marker as wsingest normalises it
	// (pending | in_progress | blocked | done | skipped), "" when absent.
	DocStatus string

	RunState     string // epic_phases.run_state
	RunBranch    string // the branch stamped at spawn, "" when the phase never ran
	RunStartedAt string
	RunEndedAt   string
	RunOutcome   string // phasediag's checkbox-derived outcome

	CriteriaTotal  int
	CriteriaDone   int // ticked now, every class
	CriteriaBefore *int
	CriteriaAfter  int
	LandOpen       int // unticked [LAND] criteria
	ManualOpen     int // unticked [MANUAL] criteria

	LandingState string // stored: none | pushed | pr_open | merged | returned
	PRURL        string
	PRNumber     int
	PRStatus     *repoprovider.ChangeStatus // the last polled status, nil until polled

	VerifyVerdict string
	VerifyDetail  string
	// VerifyAccepted is epic_phases.verify_accepted_at IS NOT NULL: the operator
	// accepted an inconclusive verdict without a re-grade (POST …/verify/accept
	// — the route a landed phase is sent to, since it can no longer be
	// re-verified). Mirrors phasegate.Input.VerifyAccepted (#940); this is the
	// same acceptance, read for a different consumer (this phase's own state,
	// not the plan-wide completion gate).
	VerifyAccepted bool
	// VerifyAcceptedAt is epic_phases.verify_accepted_at, "" when never accepted.
	VerifyAcceptedAt string
	// VerifyAcceptReason is the operator's own reason text for POST
	// …/verify/accept, "" when absent.
	VerifyAcceptReason string
	// VerifyMode is the doc's `**Verify:**` opt-in (off | normal | strict), "" when
	// absent — the same normalisation phasegate.Input.VerifyMode reads. Needed to
	// tell a phase that never asked to be graded apart from one whose grade is
	// missing: mergedBeforeVerdict must never fire on the former.
	VerifyMode string
	// VerifyRunning: a verification of this phase is in flight right now (a
	// verification_runs row in status 'running' under its target key,
	// verify.PhaseKey) — whether a run's own grading or a re-verification.
	VerifyRunning bool
	// VerifyFailed is phasediag's verify-failed blocker: a FAIL that belongs to
	// the current run, not merely the stored verdict.
	VerifyFailed   bool
	ReviewVerdict  string
	ReviewFindings int
	GuardBlocks    int
	Runs           int
	AgentMessage   *phasediag.AgentMessage

	// Decision is the open decision that holds the phase: its own stop or review
	// decision first, else a plan decision its doc depends on. nil when none.
	Decision *Decision
	// Deps are the dependencies a run of this phase is waiting on.
	Deps []Dep
	// depStates caches each expanded dependency's own state by phase id, so a
	// second apply (WithGit) refills Code/Next without querying again.
	depStates map[int64]depState

	// InFlight: the run service holds the phase's slot (executing or tearing
	// down). ExecutorInFlight: the executor itself is still working. LoadFacts
	// reads both off run_state ('running'); the api layer overwrites them from the
	// attached service.
	InFlight         bool
	ExecutorInFlight bool

	// The repository's half (WithGit). GitKnown is false until it was asked.
	GitKnown          bool
	BranchDirty       bool // the phase's branch holds commits a retry would collide with
	BranchBlocksRetry bool // an empty leftover branch a retry reclaims
	BranchContinues   bool // a retry builds on the branch (answered stop, own worktree, awaited decision)
	BranchAhead       int
	BranchBase        string
	AlreadyLanded     bool // AlreadyLanded(run branch, default ref)
	// BranchNoChanges: the run branch changed no file since it forked
	// (LandedResult.NoChanges) — there is nothing a change request could carry.
	BranchNoChanges bool
	// RemoteBranch: origin/<run branch> still exists; close deletes it too.
	RemoteBranch bool
	// BranchGone: the run branch exists neither locally nor on origin, so there
	// is nothing left to push.
	BranchGone bool
}

// Decision is an open decision holding the phase.
type Decision struct {
	ID       string
	Source   string // DecisionSourceStop | DecisionSourceReview | DecisionSourcePlan
	Question string
	Trigger  string // an agent-declared stop's trigger
	Options  []Option
	// Needs are an access-error stop's `needs:` with their done state, in the
	// stored order (Need.Index); nil for every other decision.
	Needs []Need
	// Href is where a plan decision is taken (its planning turn), "" otherwise.
	Href  string
	Since string
	// Churn is the test-first churn check's own facts, set when this decision
	// was raised by the churn check (tddcheck.CheckChurn) over a pre-existing
	// test file; nil for every other decision. headline.go reads it to explain
	// and back a churn decision without the agent's own English paragraph.
	Churn *ChurnFacts
}

// ChurnFacts is one churn-triggered test-first decision's own facts: the file
// the check flagged, the commit that touched it and — when that commit
// reached this branch by a merge rather than one of the run's own commits —
// the merge commit and the change request it landed through, the phase whose
// work that was (when known), whether the run's OWN commits (after its branch
// point) ever touch File, and whether File's suite passes at the branch tip
// right now.
//
// OwnCommitsTouch is a pointer on purpose: nil means "not established" and
// headline.go's rule table never recommends on an unestablished fact — only an
// explicit false (confirmed untouched) earns the accept recommendation.
type ChurnFacts struct {
	File            string
	FileCommit      string
	MergeCommit     string
	RenamedByPhase  string
	OwnCommitsTouch *bool
}

// accessMissing reports whether d is an open access-error stop that listed at
// least one need — the access-missing blocker rather than decision-open.
func (d *Decision) accessMissing() bool {
	return d != nil && d.Source == DecisionSourceStop && d.Trigger == mdfence.StopTriggerAccessError && len(d.Needs) > 0
}

// Dep is one dependency blocker, as phasediag reported it, with the
// dependency's own state beside it: what holds THAT phase (Code) and the action
// that moves it (Next), so the waiting phase can say whom it waits on and what
// to press there instead of only "waiting".
type Dep struct {
	Kind         string `json:"kind"` // dep-incomplete | dep-unmerged
	Summary      string `json:"summary"`
	Branch       string `json:"branch,omitempty"`
	CommitsAhead int    `json:"commitsAhead,omitempty"`
	// PhaseID is the dependency's epic_phases id (the link target).
	PhaseID int64  `json:"phaseId,omitempty"`
	Seq     int    `json:"seq"`
	Name    string `json:"name"`
	// Code is the dependency's own blocker code (a Code* constant) and Next its
	// next action id (an Action* constant), from a database-only Derive of it —
	// depth 1, its own dependencies are not expanded. "" when it could not be
	// expanded (no phase id).
	Code string `json:"code"`
	Next string `json:"next"`
}

// depState is one expanded dependency's answer.
type depState struct {
	code, next string
}

// autoOpen counts the open criteria a run closes — neither [LAND] nor [MANUAL].
func (f Facts) autoOpen() int {
	n := f.CriteriaTotal - f.CriteriaDone - f.LandOpen - f.ManualOpen
	if n < 0 {
		return 0
	}
	return n
}

// needsRun reports whether only a run can move the phase: executable criteria
// are open, or there are no criteria at all and nothing says it is done.
func (f Facts) needsRun() bool {
	return f.autoOpen() > 0 || (f.CriteriaTotal == 0 && !f.done())
}

// done: no criterion a run closes is open, AND the doc says so, the work merged,
// or every criterion is ticked (phasediag.CriteriaMet).
//
// The autoOpen guard is what keeps this in step with the dependency gate
// (phasegate.DependencySatisfied): a merged phase whose executable criteria are
// still open would otherwise read done here while its dependents are refused
// deps-unmet. It is not done — the merge removed the run branch
// (landpoll's settle), so the rest of its work is a fresh run.
func (f Facts) done() bool {
	if f.autoOpen() > 0 {
		return false
	}
	if mb, _ := f.mergedBeforeVerdict(); mb {
		return false
	}
	return f.DocStatus == "done" || f.landingIs(landingMerged) || phasediag.CriteriaMet(f.CriteriaDone, f.CriteriaTotal)
}

// mergedBeforeVerdict reports whether this phase's change request merged while
// its own grade never confirmed the work: the doc opted into verification
// (VerifyMode on) and the newest verdict for this head is still running,
// missing, or a FAIL (bloomblum 12.12.2026 — a PR merged while verify was still
// in flight, then came back FAIL, and the phase kept reading done). verdict
// names the param the merged-before-verdict blocker carries: "pending" while a
// verification runs, else the stored VerifyVerdict ("" or "fail").
//
// A doc that never asked to be graded (VerifyMode "" or "off") is exempt — it
// has no verdict to miss, and treating every merged, ungraded phase as blocked
// would stall every plan that does not use verification.
//
// Only fail and missing hold here, never inconclusive: an inconclusive verdict
// is an absence of evidence the operator may accept (POST …/verify/accept), not
// a grade against the work, and #940 already made an ACCEPTED inconclusive
// verdict read as settled. An unaccepted inconclusive one is read as done too —
// it is not in the "missing, running or fail" set this blocker exists for.
func (f Facts) mergedBeforeVerdict() (bool, string) {
	if !f.landingIs(landingMerged) || f.VerifyMode == "" || f.VerifyMode == "off" {
		return false, ""
	}
	if f.VerifyRunning {
		return true, "pending"
	}
	if f.VerifyVerdict == "" || f.VerifyVerdict == "fail" {
		return true, f.VerifyVerdict
	}
	return false, f.VerifyVerdict
}

// landingIs reports whether the stored landing state is one of states ("" reads
// as none).
func (f Facts) landingIs(states ...string) bool {
	s := f.LandingState
	if s == "" {
		s = landingNone
	}
	for _, want := range states {
		if s == want {
			return true
		}
	}
	return false
}

// closedUnmerged: the phase's change request was closed without merging.
func (f Facts) closedUnmerged() bool {
	return f.landingIs(landingPROpen) && f.PRStatus != nil && f.PRStatus.State == repoprovider.StateClosed
}

// LandedAsRefusal says why the phase cannot be recorded as landed through a
// change request the operator names, "" when it can: a finished run with no
// executable criterion open, whose own change request is not still in play.
func (f Facts) LandedAsRefusal() string {
	switch {
	case f.landingIs(landingMerged):
		return "the phase is already merged"
	case f.RunState != "done" && f.RunState != "blocked":
		return "its run has not finished"
	case f.CriteriaTotal == 0 || f.autoOpen() > 0:
		return "a criterion the run closes is still open"
	case f.landingIs(landingPROpen) && !f.closedUnmerged():
		return "its own change request is still open — merge or close that one first"
	}
	return ""
}

// closable: the run branch's work is already on the default branch and close
// can finish.
func (f Facts) closable() bool {
	return f.AlreadyLanded && f.CloseShaped()
}

// CloseShaped reports whether close could finish once git says the work landed —
// landpoll's settle qualification (settleWhere): a run branch, a finished run
// (done, or blocked by its own checks), no executable criterion open, and either
// no change request recorded with nothing landed past a push, or one that was
// closed without merging (landpoll.SettleClosed). A caller that cannot
// afford git for every phase (the needs-you queue) asks git only when this holds.
func (f Facts) CloseShaped() bool {
	return f.RunBranch != "" && f.CriteriaTotal > 0 && f.autoOpen() == 0 &&
		(f.closedUnmerged() || (f.landingIs(landingNone, landingPushed) && f.PRURL == "" && f.PRNumber == 0)) &&
		(f.RunState == "done" || f.RunState == "blocked")
}

// LoadFacts reads one phase's facts from the database alone — no git, no
// filesystem beyond what phasediag reads — which is what the needs-you queue
// can afford per row. ErrPhaseNotFound when the phase (or its plan) is gone.
//
// Each dependency the phase waits on is expanded one level (ExpandDeps): its own
// blocker and next action, read the same database-only way.
func LoadFacts(db *sql.DB, phaseID int64) (Facts, error) {
	f, err := loadFacts(db, phaseID)
	if err != nil {
		return Facts{}, err
	}
	return ExpandDeps(db, f)
}

// ExpandDeps fills each dependency's Code and Next from a database-only Derive of
// that dependency (LoadFacts without its own expansion — depth 1, one query set
// per dependency). A dependency already expanded is not read again, so calling it
// after WithGit costs only the dependencies git added (dep-unmerged).
func ExpandDeps(db *sql.DB, f Facts) (Facts, error) {
	for i := range f.Deps {
		id := f.Deps[i].PhaseID
		if id == 0 {
			continue
		}
		st, ok := f.depStates[id]
		if !ok {
			dep, err := loadFacts(db, id)
			switch {
			case errors.Is(err, ErrPhaseNotFound):
				continue // gone since the diagnosis read it; the summary still says why
			case err != nil:
				return Facts{}, fmt.Errorf("phasestate: dependency %d of phase %d: %w", id, f.PhaseID, err)
			}
			ds := Derive(dep)
			st = depState{code: ds.Blocker.Code}
			if ds.Next != nil {
				st.next = ds.Next.ID
			}
			if f.depStates == nil {
				f.depStates = map[int64]depState{}
			}
			f.depStates[id] = st
		}
		f.Deps[i].Code, f.Deps[i].Next = st.code, st.next
	}
	return f, nil
}

// loadFacts is LoadFacts without the dependency expansion.
func loadFacts(db *sql.DB, phaseID int64) (Facts, error) {
	f := Facts{PhaseID: phaseID}
	var (
		runUUID          string
		prStatus         sql.NullString
		verifyAcceptedAt sql.NullString
	)
	err := db.QueryRow(`
		SELECT e.workspace_task_id, e.doc_path, COALESCE(e.doc_status, ''), COALESCE(e.run_state, ''),
		       COALESCE(e.run_branch, ''), COALESCE(e.run_session_uuid, ''),
		       COALESCE(e.run_started_at, ''), COALESCE(e.run_ended_at, ''),
		       e.checkboxes_total, e.checkboxes_done,
		       COALESCE(e.criteria_land_open, 0), COALESCE(e.criteria_manual_open, 0),
		       COALESCE(e.landing_state, 'none'), COALESCE(e.pr_url, ''), COALESCE(e.pr_number, 0), e.pr_status,
		       COALESCE(e.verify_verdict, ''), COALESCE(e.verify_detail, ''), COALESCE(e.verify_mode, ''),
		       e.verify_accepted_at, COALESCE(e.verify_accept_reason, '')
		  FROM epic_phases e
		 WHERE e.id = ?`, phaseID).Scan(
		&f.TaskID, &f.DocPath, &f.DocStatus, &f.RunState,
		&f.RunBranch, &runUUID, &f.RunStartedAt, &f.RunEndedAt,
		&f.CriteriaTotal, &f.CriteriaDone, &f.LandOpen, &f.ManualOpen,
		&f.LandingState, &f.PRURL, &f.PRNumber, &prStatus,
		&f.VerifyVerdict, &f.VerifyDetail, &f.VerifyMode,
		&verifyAcceptedAt, &f.VerifyAcceptReason)
	if errors.Is(err, sql.ErrNoRows) {
		return Facts{}, ErrPhaseNotFound
	}
	if err != nil {
		return Facts{}, fmt.Errorf("phasestate: load phase %d: %w", phaseID, err)
	}
	f.InFlight = f.RunState == "running"
	f.ExecutorInFlight = f.InFlight
	f.VerifyAccepted = verifyAcceptedAt.Valid
	f.VerifyAcceptedAt = verifyAcceptedAt.String
	if prStatus.Valid {
		var st repoprovider.ChangeStatus
		if json.Unmarshal([]byte(prStatus.String), &st) == nil {
			f.PRStatus = &st
		}
	}
	switch err := db.QueryRow(`SELECT 1 FROM verification_runs WHERE status = 'running' AND target_key = ?`,
		verify.PhaseKey(phaseID)).Scan(new(int)); {
	case err == nil:
		f.VerifyRunning = true
	case errors.Is(err, sql.ErrNoRows):
		f.VerifyRunning = false
	default:
		return Facts{}, fmt.Errorf("phasestate: verify running of phase %d: %w", phaseID, err)
	}

	// phasediag without git: the database-derivable blockers (decision, deps
	// incomplete, a current verify FAIL), the outcome and the agent's last word.
	d, err := phasediag.Diagnose(db, nil, nil, phaseID)
	if errors.Is(err, phasediag.ErrPhaseNotFound) {
		return Facts{}, ErrPhaseNotFound
	}
	if err != nil {
		return Facts{}, fmt.Errorf("phasestate: diagnose phase %d: %w", phaseID, err)
	}
	f.apply(d)

	if f.Decision, err = loadDecision(db, f.TaskID, phaseID); err != nil {
		return Facts{}, err
	}
	if err := f.loadStory(db, runUUID); err != nil {
		return Facts{}, err
	}
	return f, nil
}

// WithGit folds a diagnosis made WITH the repository (phasediag.Diagnose with a
// git seam) and the AlreadyLanded answer into f — what the per-phase /state
// endpoint can afford and the queue cannot.
func WithGit(f Facts, d phasediag.Diagnosis, landed bool) Facts {
	f.apply(d)
	f.GitKnown = true
	f.AlreadyLanded = landed
	return f
}

// apply replaces every diagnosis-derived fact with d's. A decision-open blocker
// is not read here: loadDecision reads the decision itself, with its options and
// the review source phasediag does not report.
func (f *Facts) apply(d phasediag.Diagnosis) {
	f.RunOutcome = d.RunOutcome
	f.CriteriaBefore = d.CriteriaBefore
	f.CriteriaAfter = d.CriteriaAfter
	f.AgentMessage = d.AgentMessage
	f.Deps = nil
	f.VerifyFailed = false
	f.BranchDirty, f.BranchBlocksRetry, f.BranchContinues = false, false, false
	f.BranchAhead, f.BranchBase = 0, ""
	for _, b := range d.Blockers {
		switch b.Kind {
		case phasediag.KindDepIncomplete, phasediag.KindDepUnmerged:
			dep := Dep{Kind: b.Kind, Summary: b.Summary, Branch: b.Branch, CommitsAhead: b.CommitsAhead,
				PhaseID: b.PhaseID, Seq: b.PhaseSeq, Name: b.PhaseName}
			if st, ok := f.depStates[b.PhaseID]; ok && b.PhaseID != 0 {
				dep.Code, dep.Next = st.code, st.next
			}
			f.Deps = append(f.Deps, dep)
		case phasediag.KindVerifyFailed:
			f.VerifyFailed = true
		case phasediag.KindBranchDirty:
			f.BranchDirty = true
			f.BranchAhead, f.BranchBase = b.CommitsAhead, b.Base
		case phasediag.KindBranchBlocksRetry:
			f.BranchBlocksRetry = true
		case phasediag.KindBranchContinues, phasediag.KindOwnWorktree, phasediag.KindBranchAwaitsDecision:
			f.BranchContinues = true
			f.BranchAhead, f.BranchBase = b.CommitsAhead, b.Base
		}
	}
}

// loadDecision returns the open decision holding the phase: its own newest
// undecided stop decision, else its newest undecided review decision, else the
// first plan decision its doc depends on that is still undecided and expensive
// (phaserun.DecisionHold — the same gate StartWith refuses on).
func loadDecision(db *sql.DB, taskID, phaseID int64) (*Decision, error) {
	var (
		d                  Decision
		optJSON, guardJSON string
	)
	err := db.QueryRow(`
		SELECT decision_id, source, question, option_ids_json, COALESCE(guard_json, '{}'), created_at
		  FROM phase_decisions
		 WHERE workspace_task_id = ? AND phase_id = ? AND source IN (?, ?) AND status = 'undecided'
		 ORDER BY CASE source WHEN ? THEN 0 ELSE 1 END, id DESC
		 LIMIT 1`, taskID, phaseID, DecisionSourceStop, DecisionSourceReview, DecisionSourceStop).
		Scan(&d.ID, &d.Source, &d.Question, &optJSON, &guardJSON, &d.Since)
	switch {
	case err == nil:
		d.Options = decisionOptions(d.Source, optJSON, guardJSON)
		if st := phaserun.StopFromJSON(guardJSON); st != nil {
			d.Trigger = st.Trigger
			d.Needs = needsOf(st.Needs)
		}
		d.Churn = churnFactsFromGuard(guardJSON)
		return &d, nil
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("phasestate: open decision of phase %d: %w", phaseID, err)
	}

	hold, err := phaserun.DecisionHold(db, phaseID)
	if err != nil {
		return nil, fmt.Errorf("phasestate: decision hold of phase %d: %w", phaseID, err)
	}
	if hold == nil || len(hold.Decisions) == 0 {
		return nil, nil
	}
	plan := &Decision{ID: hold.Decisions[0], Source: DecisionSourcePlan, Question: hold.Detail}
	for _, r := range hold.Refs {
		if r.PlanningTurn != "" {
			plan.Href = r.PlanningTurn
			break
		}
	}
	return plan, nil
}

// churnFactsFromGuard reads a test-first decision's own guard_json (tddGuard,
// phaserun/tdd_rounds.go) and reports the churn fixture File and FileCommit it
// stamped, when the decision was raised over the churn check
// (tddcheck.CheckChurn) rather than a hollow or weakened test. nil for every
// other decision, and when the stored check names no file — never a guess.
//
// MergeCommit and RenamedByPhase are not derivable from guard_json alone (the
// daemon does not stamp them there: Out of scope — no schema change); a caller
// with a git seam fills OwnCommitsTouch itself (ApplyChurnGit).
func churnFactsFromGuard(guardJSON string) *ChurnFacts {
	if !strings.Contains(guardJSON, store.DecisionTDDMarker) {
		return nil
	}
	var g struct {
		Check  string   `json:"check"`
		Commit string   `json:"commit"`
		Files  []string `json:"files"`
	}
	if json.Unmarshal([]byte(guardJSON), &g) != nil || g.Check != tddcheck.CheckChurn || len(g.Files) == 0 {
		return nil
	}
	return &ChurnFacts{File: g.Files[0], FileCommit: g.Commit}
}

// needsOf is the stored needs as the restore-access action shows them.
func needsOf(stored []phaserun.AccessNeed) []Need {
	if len(stored) == 0 {
		return nil
	}
	out := make([]Need, 0, len(stored))
	for i, n := range stored {
		out = append(out, Need{Index: i, Kind: n.Kind, Label: n.Label, Command: n.Command, Ref: n.Ref,
			Done: n.Done(), DoneBy: n.DoneBy, Note: n.Note})
	}
	return out
}

// decisionOptions are a decision's answers: an agent-declared stop's own options
// (with the guard's, phaserun.StopOptionsOf), else the stored option ids — the
// guard's allow/reject when a stop decision stored none, as the needs-you card
// does. A stop decision's options carry what each answer does to the branch.
func decisionOptions(source, optJSON, guardJSON string) []Option {
	var out []Option
	if stopOpts := phaserun.StopOptionsOf(guardJSON); len(stopOpts) > 0 {
		for _, o := range stopOpts {
			out = append(out, Option{ID: o.ID, Label: o.Label})
		}
	} else {
		var ids []string
		if json.Unmarshal([]byte(optJSON), &ids) != nil || len(ids) == 0 {
			if source == DecisionSourceStop {
				ids = phaserun.GuardOptions
			}
		}
		for _, id := range ids {
			out = append(out, Option{ID: id})
		}
	}
	for i := range out {
		if out[i].ID == phaserun.GuardOptionAllow && source == DecisionSourceStop {
			if paths, _ := phaserun.DecisionAllowPaths(guardJSON); len(paths) == 0 {
				out[i].NeedsPaths = true
			}
		}
		// raise-quality (phaserun/raise_quality.go) is the daemon's own answer:
		// labelled here, and — like relaunch — it discards the run's commits.
		if out[i].ID == phaserun.QualityOptionRaise {
			out[i].Label = phaserun.QualityLabelRaise
			out[i].Consequence = ConsequenceDropsBranch
		}
	}
	if source != DecisionSourceStop {
		return out
	}
	var g struct {
		ProtectedChanged []string `json:"protectedChanged"`
	}
	_ = json.Unmarshal([]byte(guardJSON), &g)
	if strings.Contains(guardJSON, store.DecisionTDDMarker) {
		// A test-first decision: relaunch is the one answer that discards the
		// run's commits; accept and tdd-off leave the branch as it is.
		for i := range out {
			out[i].Consequence = ConsequenceKeepsBranch
			if out[i].ID == phaserun.TDDOptionRelaunch || out[i].ID == phaserun.QualityOptionRaise {
				out[i].Consequence = ConsequenceDropsBranch
			}
		}
		return out
	}
	for i := range out {
		out[i].Consequence = ConsequenceDropsBranch
		if len(g.ProtectedChanged) == 0 || out[i].ID == phasediag.GuardOptionAllowID {
			out[i].Consequence = ConsequenceKeepsBranch
		}
	}
	return out
}

// loadStory reads the run count, the guard's refusals and the review stage's
// answer. Best-effort columns of decoration, but a broken query is still an
// error: a silently zero count would read as "never reviewed".
func (f *Facts) loadStory(db *sql.DB, runUUID string) error {
	if err := db.QueryRow(`SELECT COUNT(*) FROM phase_actuals WHERE phase_id = ?`, f.PhaseID).Scan(&f.Runs); err != nil {
		return fmt.Errorf("phasestate: runs of phase %d: %w", f.PhaseID, err)
	}
	if f.Runs == 0 && f.RunStartedAt != "" {
		f.Runs = 1 // actuals are optional wiring; a dispatched phase ran at least once
	}

	// The run's guard check: on its review row when the phase is reviewed, else
	// on the stop decision it raised during this run.
	var guardJSON string
	err := db.QueryRow(`
		SELECT guard_json FROM phase_reviews
		 WHERE scope = 'phase' AND phase_id = ? AND run_session_uuid = ? AND run_session_uuid <> ''
		 ORDER BY id DESC LIMIT 1`, f.PhaseID, runUUID).Scan(&guardJSON)
	if errors.Is(err, sql.ErrNoRows) && f.RunStartedAt != "" {
		err = db.QueryRow(`
			SELECT COALESCE(guard_json, '{}') FROM phase_decisions
			 WHERE phase_id = ? AND source = ? AND created_at >= ?
			 ORDER BY id DESC LIMIT 1`, f.PhaseID, DecisionSourceStop, f.RunStartedAt).Scan(&guardJSON)
	}
	switch {
	case err == nil:
		var g struct {
			GuardBlocksTotal int `json:"guardBlocksTotal"`
		}
		_ = json.Unmarshal([]byte(guardJSON), &g)
		f.GuardBlocks = g.GuardBlocksTotal
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("phasestate: guard check of phase %d: %w", f.PhaseID, err)
	}

	err = db.QueryRow(`
		SELECT verdict FROM phase_reviews
		 WHERE scope = 'phase' AND phase_id = ?
		 ORDER BY id DESC LIMIT 1`, f.PhaseID).Scan(&f.ReviewVerdict)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("phasestate: review of phase %d: %w", f.PhaseID, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM review_findings WHERE doc_path = ? AND resolved_by IS NULL`,
		f.DocPath).Scan(&f.ReviewFindings); err != nil {
		return fmt.Errorf("phasestate: review findings of phase %d: %w", f.PhaseID, err)
	}
	return nil
}
