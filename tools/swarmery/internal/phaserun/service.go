// Package phaserun executes ONE plan phase directly from its phase doc
// (interactive planning v2 phase 5): a headless `claude -p` run in an isolated
// git worktree, state tracked on epic_phases (run_state / run_session_uuid /
// run_started_at / run_ended_at / run_error, plus the run's measurement interval
// run_checkboxes_before → run_checkboxes_after). No `tasks` row, no board
// involvement — progress
// (checkbox ticks) keeps flowing through wsingest as the executor edits the
// phase docs in the private workspace.
//
// Modeled on internal/planning's service (single-flight map + spawn seam +
// Notify) and reusing internal/dispatch's WorktreeManager + internal/worktree
// mechanics — nothing is duplicated.
package phaserun

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/decide"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repopath"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Sentinel errors mapped to HTTP statuses by the api layer.
var (
	// ErrPhaseNotFound: no epic_phases row for the given id (404).
	ErrPhaseNotFound = errors.New("phase not found")
	// ErrRunning: this phase already has a run in flight (409).
	ErrRunning = errors.New("a run is already active for this phase")
	// ErrDepsUnmet: one or more dependsOn phases are not complete (409).
	// Returned as a *DepsUnmetError, which errors.Is-matches this sentinel.
	ErrDepsUnmet = errors.New("phase has unmet dependencies")
	// ErrNoDoc: the phase doc could not be read (409).
	ErrNoDoc = errors.New("phase doc is unreadable")
	// ErrNoPath: the project has no filesystem path to run in (409).
	ErrNoPath = errors.New("project has no known path to run in")
	// ErrBranchDirty: the previous run's branch still exists and holds commits, so
	// the deterministic branch name cannot be reclaimed automatically. Returned as
	// a *BranchDirtyError, which errors.Is-matches this sentinel.
	ErrBranchDirty = errors.New("run branch has unmerged commits")
	// ErrPlanRunning: a run of the WHOLE plan this phase belongs to is in flight
	// (409). The mirror of planrun.ErrPhaseRunning, and the reason it exists is the
	// same in both directions: a plan run and a phase run of the same plan edit the
	// same docs from two different worktrees, so whichever starts second is
	// overwriting the first's work. Only planrun checked before this; the asymmetry
	// meant a phase started DURING a live plan run put two orchestrators on one plan.
	ErrPlanRunning = errors.New("a plan run is active for this plan")
	// ErrNoRunBranch: the phase has no recorded run_branch (0043), so there is no
	// branch this service is willing to name — either it never ran, or it ran before
	// the column existed and the backfill did not reach it. Deliberately NOT a
	// fallback to the derived "swarm/phase-<id>": after a doc rename that name is a
	// branch that does not exist, and deleting it would report success while the
	// branch actually holding the commits survives (409).
	ErrNoRunBranch = errors.New("phase has no recorded run branch")
	// ErrNoWorktrees: the service was built without a worktree manager (the api's
	// DB-only fallback), so it cannot ask git about a run branch.
	ErrNoWorktrees = errors.New("phase runs have no worktree manager attached")
	// ErrPhaseMerged: an automatic fix run (ReviewFix or TDDFix) was asked for on a
	// phase whose change request is already merged — new commits on its run branch
	// would land nowhere (409). Operator-started plain and returned runs are not
	// refused with it.
	ErrPhaseMerged = errors.New("the phase's change request is already merged — a fix run would land nowhere")
)

// ErrManualOnly: every criterion of the phase that is still open is a
// `[MANUAL]` one (decision D3) — only a human can close what is left, so a run
// would spend a full spawn reaching PHASE BLOCKED (409 manual-only). Returned as
// a *ManualOnlyError, which errors.Is-matches this sentinel.
var ErrManualOnly = errors.New("only [MANUAL] criteria are open")

// ManualOnlyError names how many [MANUAL] criteria are open.
type ManualOnlyError struct {
	ManualOpen int
}

func (e *ManualOnlyError) Error() string {
	return fmt.Sprintf("every open criterion of this phase is [MANUAL] (%d left) — only a human can close them: "+
		"do the check and tick them in the phase doc", e.ManualOpen)
}

func (e *ManualOnlyError) Is(target error) bool { return target == ErrManualOnly }

// ErrOperatorOnly: every open criterion of the phase is the operator's —
// [MANUAL], [LAND] or operator-worded (a screenshot, an API key) — and at least
// one is an unmarked operator-worded one (AD-6). A headless run can close none
// of them (409 operator-only). Returned as an *OperatorOnlyError.
var ErrOperatorOnly = errors.New("only operator criteria are open")

// OperatorOnlyError lists the open criteria, marker kept.
type OperatorOnlyError struct {
	Criteria []string
}

func (e *OperatorOnlyError) Error() string {
	return "every open criterion of this phase is the operator's, so a headless run can close none of them: " +
		strings.Join(e.Criteria, "; ") +
		" — do them yourself and tick them, or reword a criterion an agent can close"
}

func (e *OperatorOnlyError) Is(target error) bool { return target == ErrOperatorOnly }

// ErrNotYetEarliest: the phase doc declares an `Earliest:` date that has not
// come yet (409 not-yet-earliest). Returned as a *NotYetEarliestError, which
// errors.Is-matches this sentinel.
var ErrNotYetEarliest = errors.New("the phase's Earliest date has not come yet")

// NotYetEarliestError carries the declared date (YYYY-MM-DD, verbatim).
type NotYetEarliestError struct {
	Earliest string
}

func (e *NotYetEarliestError) Error() string {
	return fmt.Sprintf("this phase may not start before %s (its doc's Earliest: line) — "+
		"run it on or after that date, or edit the line if the gate no longer applies", e.Earliest)
}

func (e *NotYetEarliestError) Is(target error) bool { return target == ErrNotYetEarliest }

// ErrNoRepoRoot: the project has a path, but neither it nor the repo this phase
// declares is a git repository (409). Distinct from ErrNoPath ("no path at all"):
// the fix here is a `Repo` header in the phase doc or project.json's mainApp, and
// the wrapped repopath error names every candidate that was checked.
var ErrNoRepoRoot = repopath.ErrNoRepoRoot

// ErrRepoOutsideProject: the phase doc declares a repo that IS a git checkout but
// lies outside the project and is not a registered project (409). Refused at
// admission on purpose — before this, the declaration was silently dropped and the
// phase ran in the project checkout, where its instructions matched nothing.
var ErrRepoOutsideProject = repopath.ErrRepoOutsideProject

// BranchDirtyError names the blocking branch and how many commits would be lost, so
// the api's 409 body and the UI can offer an explicit delete-or-merge decision
// instead of silently destroying work.
type BranchDirtyError struct {
	Branch       string
	CommitsAhead int
	// Base is the branch CommitsAhead was measured against — the repo's current
	// checkout, because worktree.ReclaimEmptyBranch counts against the same start
	// point Acquire pins to. The same branch is "3 commits ahead" of dev and "0
	// ahead" of a feature branch that already contains them, so a 409 that does not
	// name its base cannot be told apart from base skew. Empty when the base could
	// not be named (no Git seam wired, detached HEAD, git failure) — never guessed.
	Base string
}

func (e *BranchDirtyError) Error() string {
	return fmt.Sprintf("run branch %s has %d unmerged commit(s)", e.Branch, e.CommitsAhead)
}

func (e *BranchDirtyError) Is(target error) bool { return target == ErrBranchDirty }

// DepsUnmetError carries WHICH dependency seqs are unmet so the api's 409 body
// can name them. errors.Is(err, ErrDepsUnmet) matches.
type DepsUnmetError struct {
	Unmet []int // dependency seq numbers not yet satisfied
}

func (e *DepsUnmetError) Error() string {
	return fmt.Sprintf("phase has unmet dependencies: phases %v", e.Unmet)
}

func (e *DepsUnmetError) Is(target error) bool { return target == ErrDepsUnmet }

// Service owns the phase-run lifecycle: gate checks, worktree acquisition,
// spawn, exit stamping, and startup heal. Notify (wired to the api layer's
// plan_updated publisher) is keyed by the WORKSPACE task id so the Plans page
// refetches on run edges.
type Service struct {
	// Decide is the local decision classifier (learning-loop phase 9, D1). It is
	// consulted ONLY on the ambiguous branch of settle — a clean exit, criteria
	// unticked, no blocked line, stop_reason end_turn — AFTER the rules ran, and
	// only an ACTIVE answer changes anything. nil, no SWARMERY_DECIDE_URL, or
	// shadow mode ⇒ settle behaves exactly as it did without it.
	Decide *decide.Engine

	DB  *sql.DB
	Wt  runcore.WorktreeManager // shared worktree mechanics (runcore's seam)
	Run Runner
	// Git is an OPTIONAL seam with two readers. It names the branch a commits-ahead
	// count was measured against (BranchDirtyError.Base), and it is what base
	// resolution asks whether a dependency's run branch has merged (base.go). nil ⇒
	// the base is reported as unknown and NOTHING is stacked or refused for unmerged
	// dependencies: every run starts on the repo's current branch tip, as it did
	// before base resolution existed. The daemon always wires it.
	Git worktree.Git
	// gitCaps remembers what the git behind Git can do — today one thing: whether
	// it has `merge-tree --write-tree` (git ≥ 2.38), which base resolution decides
	// once from `git version` instead of inferring from a failing probe. The zero
	// value is ready; it answers for whichever Git was wired when first asked.
	gitCaps gitCapability
	// shuttingDown is set by BeginShutdown; see daemonStopReason.
	shuttingDown atomic.Bool
	// RepoRoot resolves the git repository a run executes in from the project path
	// and the repo the phase declares. nil ⇒ repopath.Resolve. A seam because the
	// production resolver stats the filesystem, and the run gates have to be
	// testable without a real checkout on disk.
	RepoRoot func(projectPath string, cells ...string) (string, error)
	UUID     func() string    // session-uuid generator (test seam; default runcore.NewUUID)
	now      func() time.Time // clock (test seam; default time.Now)
	Go       func(func())     // async-spawn seam (nil ⇒ real `go`); mirrors planning.Go
	// Notify emits plan_updated for the phase's workspace task at run edges.
	// nil ⇒ no live nudge (guarded).
	Notify func(taskID int64)
	// FindRun locates the live process of a run by its session uuid (adopt.go).
	// nil ⇒ a ps scan. Test seam: adoption must be exercisable without spawning.
	FindRun func(sessionUUID string) (int, bool)
	// ProcAlive reports whether an adopted pid still exists. nil ⇒ signal-0 probe.
	ProcAlive func(pid int) bool

	// Verify grades a finished run whose doc opted in (`**Verify:** strict`), through
	// the same engine board cards go through. nil ⇒ phase verification not wired,
	// which is both the unit tests' state and a valid production state (the daemon
	// wires it from the verify service). See verifyRun for the ordering contract: it
	// runs BEFORE the worktree is reclaimed, because the worktree is the subject.
	Verify runcore.PhaseVerifier
	// Review spawns the independent, read-only code review of a finished run whose
	// doc opted in (`**Review:** on`) — the SAME runner the verifier spawns
	// through, with Bash denied on top of the verifier's read-only tool set (see
	// reviewRun). nil ⇒ the review stage is not wired: every unit test's state, and
	// a valid production state. Runs BEFORE verifyRun, both before removeWorktree.
	Review verify.Runner
	// ReviewTimeout is the hard timeout Review runs under, named in every review
	// prompt so the reviewer can finish in time. The runner enforces its own; this
	// is only what the reviewer is told, and 0 tells it nothing.
	ReviewTimeout time.Duration
	// LiveCheck runs the live check of a finished plan (live_check.go); nil turns
	// the stage off. LiveShotsDir is where its screenshots live, one folder per
	// check session.
	LiveCheck    verify.Runner
	LiveShotsDir string
	// TDD is the DETERMINISTIC test-first check of a finished run whose doc opted
	// in (`**TDD:** on`) — git and the project's own test suites, no agent
	// (internal/tddcheck). Runs BEFORE the review and the verifier — see tdd.go
	// for why.
	//
	// An OVERRIDE, not the wiring: nil means the stage builds the production
	// checker from this service's own Git seam (tddChecker → NewTDDRunner), so a
	// daemon that can run git runs the check whether or not anything assigns this
	// field. Unlike Verify and Review — both of which need a Claude session this
	// package cannot construct — this check needs nothing the service does not
	// already hold, and making it depend on a remembered assignment is what left
	// the first cut stamping no verdict at all on every real run. Tests set it to
	// observe the stage without a git fixture.
	TDD TDDChecker
	// TestWriter spawns the strict test-writer stage (testwriter.go): at an
	// effective quality of strict with `**TDD:** on`, an independent session
	// that writes the phase's failing tests and commits them BEFORE the executor
	// starts — through the reviewer's runner, on its own writable allow-list. nil
	// ⇒ the stage is not wired (every unit test that does not set it, and a valid
	// production state): the executor writes its own tests, as below strict.
	TestWriter verify.Runner
	// ReviewDecisions opens the operator decision a review cycle that could not
	// settle on its own asks for — an incomplete review, or one still failing
	// after the automatic rounds (D20/D42; review_rounds.go). nil ⇒ the daemon's
	// own: a source='review' phase_decisions row (raiseReviewDecision). Tests
	// replace it to observe the hand-over.
	ReviewDecisions ReviewDecider
	// DaemonPort is the port this daemon's HTTP API listens on. Reviewers (phase and
	// plan branch) are denied curl/wget/http to it and told not to call it, like the
	// verifier. 0 ⇒ verify.DefaultDaemonPort.
	DaemonPort int
	// treeFingerprint overrides worktreeFingerprint (review.go) when set — a test
	// seam for harness worktrees that are not git checkouts.
	treeFingerprint func(dir string) (string, error)
	// planReviewMu guards planReviewsInFlight: per plan (tasks.id), the plan branch
	// review (plan_review.go) in flight and the latest trigger that arrived while it
	// ran. One review per plan at a time: two phases stamped `done` close together,
	// or a fix re-run moving a tip mid-review, leave a trigger the running review
	// takes up when it finishes, instead of starting a second review that would
	// share its throwaway worktree.
	planReviewMu        sync.Mutex
	planReviewsInFlight map[int64]*planReviewFlight
	// executing holds the phase ids (int64 → struct{}) whose executor owns the
	// phase doc right now: set once the run slot is acquired, held through settle's
	// continuations (each resumes the executor on its lent copy), cleared by
	// runAndHandle's stampRun — the point after the last copy-back — and,
	// idempotently, by the run's defer or an admission refusal. ExecutorInFlight
	// reads it. The zero value works.
	executing sync.Map
	// reverifyMu guards reverifyBranches: the run branches a re-verification
	// (reverify.go) is grading right now. The run slot is keyed on the row id, and a
	// re-key mid-grading moves the row to a new id whose slot is free — this set is
	// what still sees the branch as taken. Lazily initialised; the zero value works.
	reverifyMu       sync.Mutex
	reverifyBranches map[string]struct{}
	// sweepRefused is the missing-verdict sweeps' once-per-reason log key set
	// ("<kind>/<phaseID>/<refusal code>", tdd_sweep.go), held in memory: a restart logs
	// each refusal once more. The zero value works.
	sweepRefused sync.Map
	// tddReran holds "<phaseID>@<branch tip>" for every tip the test-first check
	// was already re-run at automatically (tddFollowUp, tdd_rounds.go): one
	// re-run per tip, in memory — a restart allows at most one more. The zero
	// value works.
	tddReran sync.Map
	// autopilotDue holds the phase ids (int64 → struct{}) a daemon autopilot
	// answer pass is owed for once the flow holding the phase's slot ends
	// (autoanswer.go: autopilotAnswerSoon, fireAutopilotDue). The zero value works.
	autopilotDue sync.Map
	// Actuals records what a finished run actually did — files, lines, cost,
	// outcome, verdict (internal/actuals, learning-loop phase 12). Called from the
	// run's exit path AFTER stamp and verifyRun, so the row it reads carries this
	// run's terminal state and verdict, and BEFORE the slot is released, so no new
	// run can overwrite the row (or clear its run_events) mid-measurement. nil ⇒
	// not wired: the unit tests' state, and a daemon that never records actuals.
	// ADVISORY: the callee must never fail or block the run — it logs and returns.
	Actuals func(phaseID int64, sessionUUID, repoRoot string)
	// SurpriseVerify asks, after Actuals has measured and scored the run, whether
	// the run surprised the learning loop enough to be verified even though its
	// doc never asked (internal/surprise, learning-loop phase 13), and with what
	// focus hint. nil, or ok=false, ⇒ no auto-verification — the default: the
	// daemon's scorer answers false unless SWARMERY_SURPRISE_AUTOVERIFY_AT is set.
	// ADVISORY like the scorer: the verdict it produces is information on the
	// phase, and phasegate never gates on a verdict for a doc whose own mode is off.
	SurpriseVerify func(phaseID int64, sessionUUID string) (focusHint string, ok bool)
	// InjectLessons returns the text appended to the run's prompt: the active
	// lessons whose areas overlap the phase's prior forecast, within the token
	// budget, each already recorded in lesson_uses (internal/lessons, learning-loop
	// phase 15). "" ⇒ nothing appended, so the prompt is byte-identical to a run
	// without injection. nil ⇒ not wired (the unit tests' state).
	InjectLessons func(phaseID int64, sessionUUID string) string
	// LessonCitations marks, after the run, the injected lessons the executor
	// cited ("[L-12]") in its transcript or in the returned doc's Completion
	// Report. ADVISORY: it logs and returns, never failing the run. nil ⇒ off.
	LessonCitations func(phaseID int64, sessionUUID, docPath string)
	// CheckFirst returns the reviewer's «Check first» list: the active lessons
	// whose areas overlap the phase's forecasts (internal/lessons ForReviewer,
	// verify-not-trust phase 8), inserted into the review prompt after the
	// workaround hits. "" ⇒ no section. nil ⇒ not wired (the unit tests' state).
	CheckFirst func(phaseID int64) string
	// ReviewRecorded is told, after every phase review is recorded and written
	// into the doc, that review findings may have changed — the daemon wires the
	// lessons proposer's Kick, which groups repeated findings into candidates once
	// the next workspace scan has projected the new block. ADVISORY and
	// non-blocking. nil ⇒ off.
	ReviewRecorded func(phaseID int64)
	// Slots is the DAEMON-WIDE run registry and budget (internal/runcore): the
	// per-phase single-flight gate AND — new — a bound this engine never had. A
	// phase run used to be limited by nothing at all: ten phases started from the
	// UI were ten `claude` processes. NewService gives every Service its own pool
	// (hermetic unit tests); the daemon replaces it with the one instance dispatch
	// and planrun also hold.
	Slots *runcore.Slots
	// Requests sizes one admission from the live resource settings
	// (poolcfg.Snapshot.Request, wired by the daemon): the share of the pool a
	// run reserves and the budget its session is told. A phase run is kind
	// "phase", a re-verification or repeated review of a finished branch kind
	// "verify". nil — every unit test that never wires it — admits through
	// Slots.TryAcquire at the pool's default share, and the spawn carries no
	// grant (the landed per-spawn budget), exactly as before the pool existed.
	Requests func(kind string, override *runcore.Share) runcore.Request
	// Pool is the live resource-settings snapshot (poolcfg.Resolver.Effective,
	// wired by the daemon beside Requests). Start reads it to judge a phase doc's
	// `**Resources:**` request against the daemon's bounds (resolveResources).
	// nil — no pool wired — ignores the request with a log line: nothing reserves
	// a share then, so there is nothing for it to override.
	Pool func() poolcfg.Snapshot
	// adoptPoll overrides runcore.AdoptPollInterval when > 0 (tests shrink it).
	adoptPoll time.Duration
	// QuotaCheck is the account-quota admission gate (runcore.CheckQuota), run
	// before the slot: a fresh reading below the floor refuses Start with a
	// *runcore.LowQuotaError and stamps nothing. nil ⇒ runcore.CheckQuota.
	QuotaCheck runcore.QuotaCheckFunc
	// AccountCheck is the account circuit-breaker gate (runcore.CheckAccount), run
	// right after QuotaCheck and before the slot: an account whose breaker is open
	// refuses Start with a *runcore.AccountBreakerError and stamps nothing.
	// nil ⇒ runcore.CheckAccount.
	AccountCheck runcore.AccountCheckFunc
}

// NewService builds a phase-run service. The caller wires DB + Run
// (ClaudeRunner) + Wt (the shared worktree.Manager); UUID/now/Go default to
// production impls.
func NewService(db *sql.DB, r Runner, wt runcore.WorktreeManager) *Service {
	return &Service{
		DB:           db,
		Run:          r,
		Wt:           wt,
		UUID:         runcore.NewUUID,
		now:          time.Now,
		Slots:        runcore.NewSlots(0),
		QuotaCheck:   runcore.CheckQuota,
		AccountCheck: runcore.CheckAccount,
	}
}

// Engine names phase runs in the shared slot registry: "phaserun:<epic_phases.id>".
const Engine = "phaserun"

func (s *Service) slotKey(phaseID int64) string { return runcore.SlotKey(Engine, phaseID) }

// reserve admits one run of kind under key: a typed reservation from the
// Requests seam, or — with none wired — TryAcquire, the pre-pool admission.
// Both answer at once (ErrBusy, a *runcore.NoSlotError, or a ledger failure);
// neither ever waits for room.
//
// The returned grant is what the spawn carries (runcore.Spec.Grant). It is nil
// on the TryAcquire path: that grant records no budget, and reading its zeros
// as one would switch every rule off for the session — runcore's adoptedBudget
// treats it the same way.
//
// override is the share a phase doc asked for (resolveResources), already judged
// inside the daemon's bounds; nil takes the kind's profile.
func (s *Service) reserve(key, uuid, kind string, override *runcore.Share, cancel context.CancelFunc) (release func(), grant *runcore.Grant, err error) {
	if s.Requests == nil {
		release, err = s.Slots.TryAcquire(key, uuid, cancel)
		return release, nil, err
	}
	req := s.Requests(kind, override)
	req.Key, req.UUID, req.Cancel = key, uuid, cancel
	g, release, err := s.Slots.Reserve(req)
	if err != nil {
		return nil, nil, err
	}
	return release, &g, nil
}

// stageGrant is the grant of a stage session — the phase reviewer or the
// verifier — that runs while this phase's slot is still held: runAndHandle's
// defer releases the slot only after its review and verify stages, and a
// re-verification or repeated review holds the slot it was admitted with for
// as long as its judge runs. The stage runs INSIDE that reservation (resource
// pool D-1, three-engines-inherit): Grant.Derive, kind "verify", a budget no
// larger than the phase's and nothing reserved on top.
//
// nil — grant-less, the landed per-spawn budget — when the Requests seam is not
// wired (the holder was admitted through TryAcquire and records no budget), or
// when no reservation is held under the phase's key (nothing to derive from).
func (s *Service) stageGrant(phaseID int64, uuid string) *runcore.Grant {
	if s.Requests == nil || s.Slots == nil {
		return nil
	}
	parent, ok := s.Slots.GrantOf(s.slotKey(phaseID))
	if !ok {
		return nil
	}
	p := s.Requests(poolcfg.KindVerify, nil)
	g := parent.Derive(poolcfg.KindVerify, uuid, runcore.Share{Workers: p.BudgetWorkers, MemMB: p.BudgetMemMB})
	return &g
}

// planReviewUnpooledKey names a plan branch review in the pool's unpooled list.
func planReviewUnpooledKey(taskID int64) string {
	return "planreview:" + strconv.FormatInt(taskID, 10)
}

// unpooledGrant is the grant of a session this service spawns OUTSIDE any
// reservation — the plan branch review — and the untrack that ends its listing
// in the pool's status: the kind's profile budget, nothing reserved. (nil, a
// no-op) without the Requests seam: the landed per-spawn budget, unlisted.
func (s *Service) unpooledGrant(kind, key, uuid string) (*runcore.Grant, func()) {
	if s.Requests == nil {
		return nil, func() {}
	}
	req := s.Requests(kind, nil)
	req.Key, req.UUID = key, uuid
	g := runcore.UnpooledGrant(req)
	if s.Slots == nil {
		return &g, func() {}
	}
	return &g, s.Slots.TrackUnpooled(g)
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Service) ts() string { return s.clock().UTC().Format(time.RFC3339) }

func (s *Service) spawn(fn func()) { runcore.Go(Engine, s.Go, fn) }

func (s *Service) notify(taskID int64) {
	if s.Notify != nil {
		s.Notify(taskID)
	}
}

// phaseInfo is the Start admission read: the phase joined to its epic task and
// project.
type phaseInfo struct {
	// ID is the epic_phases row id loadPhase was asked for.
	ID              int64
	WorkspaceTaskID int64
	Seq             int
	DocPath         string
	DependsOn       []int
	RunState        string
	// ProjectPath is projects.path — the project ROOT, which for a multi-repo
	// project is an umbrella dir and NOT a checkout. Never hand it to git; hand it
	// to runRoot.
	ProjectPath string
	ProjectSlug string
	// WorkspaceRoot is the workspace namespace dir (workspaces.root_path), home of
	// overlay/project.json — one of the repo-hint sources. "" when unmapped.
	WorkspaceRoot string
	// Repo is the RAW declared Repo cell from epic_phases.repo (migration 0046);
	// "" when the phase doc declares nothing.
	Repo string
	// RepoRoot is the resolved repository this run executes in, set by Start before
	// the worktree is acquired. Every Wt call must use it.
	RepoRoot string
	// RunBranch is the branch a previous run committed to, as STAMPED at spawn
	// (migration 0043) — never re-derived from the row id. epic_phases identity is
	// doc_path, so a renamed or regenerated phase doc replaces the row and mints a
	// new id; a derived name would then point at a branch that does not exist while
	// the real one, holding the run's commits, became unreachable. Empty only for a
	// phase that has never run.
	RunBranch string
	// Name is the phase's title, which is what the verifier is told it is grading.
	Name string
	// LentDoc is the doc's text as Start lent it into the worktree — the guard
	// check's canonical copy (guardcheck.go). "" for a run Start did not lend.
	// In the branch mode it is the worktree's own copy as the run started.
	LentDoc string
	// DocMode is how this run holds its document (doc_mode.go); "" for a phase
	// Start has not opened a run for (read as the lend mode).
	DocMode DocMode
	// DocRel is the document's path in the worktree in the branch mode
	// (specs/<id>/<doc>); "" in the lend mode.
	DocRel string
	// PlanDocPath is epic_phases.doc_path when Start moved DocPath to the run's
	// own copy of the document — the worktree file in the branch mode, the
	// overlay copy for a merged plan's lend-mode phase; "" otherwise.
	PlanDocPath string
	// FinalPhase: the phase has its plan's highest seq, so a branch-mode run may
	// write the plan's SUMMARY.md beside its document. Set by Start in the branch
	// mode only.
	FinalPhase bool
	// QualityLevel is the run's effective quality level, resolved and stamped by
	// Start (quality.go). The copy-back freezes the criteria at standard and above
	// (criteria_freeze.go). "" (off) for a run Start did not open.
	QualityLevel quality.Level
	// VerifyMode is the phase DOC's opt-in to post-run verification
	// (`**Verify:** strict`, wsingest.ParseDocVerify), off|normal|strict. Read at
	// ADMISSION, not at exit: the mode that was in effect when the operator pressed
	// Run is the contract this run answers to, and a doc rescan mid-run must not
	// retroactively decide the run should (or should not) have been graded.
	VerifyMode string
	// ReviewMode is the phase DOC's opt-in to the review stage (`**Review:** on`,
	// wsingest.ParseDocReview; epic_phases.review_mode, migration 0106), on|off.
	// Read at admission for the reason VerifyMode is.
	ReviewMode string
	// TDDMode is the phase DOC's opt-in to the deterministic test-first check
	// (`**TDD:** on`, wsingest.ParseTDD; epic_phases.tdd_mode, migration 0142),
	// on|off, and TDDAllow the red-commit tests the doc nevertheless releases
	// (`**TDD allow:**`). TDDMode is read at admission for the reason VerifyMode
	// is: the contract in force when the operator pressed Run is the one this run
	// answers to. TDDAllow is the admission copy too, but the check prefers the
	// doc as the run returned it (tddAllowNow).
	TDDMode  string
	TDDAllow []string
	// TestWriter is the strict test-writer stage's run-start decision
	// (testWriterApplies), made ONCE by Start from the level it resolved — `auto`
	// included — and TestWriterSuites the suites it was made with, which the stage
	// writes for and checks against. false for a run Start did not open.
	TestWriter       bool
	TestWriterSuites []tddcheck.Suite
	// TestWriterPrior is why the previous run's stage failed ("" when it did not):
	// a relaunched run's first test-writer session is told, so an operator's
	// relaunch is not a blind reroll.
	TestWriterPrior string
	// DocModel is the RAW model the phase DOC declares (`**Model:** opus`,
	// wsingest.ParseModel; epic_phases.doc_model, migration 0069) — rung 2 of the
	// model ladder. "" when the doc declares nothing. Unvalidated on the way in:
	// resolveModel is the one place that judges it, and it fails the run rather than
	// dropping it.
	DocModel string
	// RunStartPoint is the SHA the PREVIOUS run's worktree was pinned to
	// (run_start_point, migration 0057); "" for a phase that never ran. Start hands
	// it to the branch reclaim: a leftover branch that was stacked on a dependency
	// carries that dependency's commits, and without the start point they would be
	// counted as this phase's own unmerged work.
	RunStartPoint string
	// RunError, RunEndedAt and RunBlockedFingerprint describe how the previous run
	// ended. They are read for one decision — the blocked re-run guard (blocked.go)
	// — and are all "" for a phase that never ran. RunError is the blocked run's
	// reason; RunEndedAt (RFC 3339) is when it blocked; RunBlockedFingerprint
	// (migration 0092) is the situation it blocked in.
	RunError              string
	RunEndedAt            string
	RunBlockedFingerprint string
	// LandingState is epic_phases.landing_state (migration 0103), read for one
	// decision: a phase the operator RETURNED (landingReturned) is admitted as a
	// returned run whoever starts it — see StartWith.
	LandingState string
}

// landingReturned is the landing state POST …/land {action:"return"} stamps and
// the end of the returned run clears (landingAfterReturnedRun).
const landingReturned = "returned"

// StartOptions are the operator's choices for one run. The zero value is a plain
// "Run phase": no model or effort picked, no override of any guard.
type StartOptions struct {
	// Model and Effort are the request rungs of their ladders ("" = not chosen);
	// see resolveModel and resolveEffort.
	Model  string
	Effort string
	// Force runs a phase the blocked re-run guard would refuse: its last run ended
	// blocked and nothing has changed since. It overrides that ONE refusal and no
	// other — a forced run still answers to every other gate.
	Force bool
	// Returned: the operator sent the phase back with feedback (POST …/land
	// {action:"return"}, which has just appended a `## Operator feedback` section
	// to the doc). It bypasses the blocked re-run guard only, like Force, and asks
	// the prompt to point at the feedback section (ReturnedNote). It also lets the
	// run continue on the phase's own run branch when that branch holds the
	// previous run's commits — the work being returned — instead of refusing it as
	// a dirty branch (see continueOwnBranch).
	//
	// StartWith also sets it on its own for a phase whose landing_state is still
	// `returned`, so the run the feedback asked for is the one a later plain start
	// gets when the return endpoint's own start was refused.
	Returned bool
	// ReviewFix: this run is the ONE fix re-run the review stage starts after a
	// FAIL verdict (reviewRun). It implies Returned — the same continuation of the
	// phase's own branch and the same blocked-guard bypass — but points the prompt
	// at the doc's latest `kind: review` block (ReviewFixNote) instead of the
	// operator's feedback, and it is the only kind of run that keeps
	// review_fix_round: every other run resets it to 0 when it opens, so a later
	// review may again start one fix.
	ReviewFix bool
	// TDDFix: this run is an automatic fix round the test-first stage starts
	// after a fixable verdict (tdd_rounds.go). Like ReviewFix it implies Returned
	// — the phase's own branch is continued, which is the point: the fix is new
	// commits on top of the history that failed — and its prompt opens with what
	// the check found (TDDFixNote). It is the only kind of run that keeps
	// tdd_fix_round; every other run resets it, so a later failure earns its
	// rounds again.
	TDDFix bool
}

// runRoot resolves the repository this phase runs in: what the phase doc declares
// first, then the workspace overlay's project.json, then the checkout's own
// .claude/project.json. repopath.Resolve appends ProjectPath as the last
// candidate, which is what keeps every single-repo project resolving as before.
func (s *Service) runRoot(info phaseInfo) (string, error) {
	cells := repopath.Cells(info.ProjectPath, info.WorkspaceRoot, info.Repo)

	resolve := s.RepoRoot
	if resolve == nil {
		// Registered projects are the trusted roots: a declared repo outside this
		// project is honoured only when it is one of them (runcore.RegisteredRoots).
		resolve = func(projectPath string, cells ...string) (string, error) {
			return repopath.ResolveTrusted(projectPath, runcore.RegisteredRoots(s.DB), cells...)
		}
	}
	return resolve(info.ProjectPath, cells...)
}

// RunRoot resolves the repository a phase's runs execute in, by the same rules
// Start applies — so a reader measuring a past run (internal/actuals' backfill)
// looks for its branch where the run actually committed it.
func (s *Service) RunRoot(phaseID int64) (string, error) {
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return "", err
	}
	if info.ProjectPath == "" {
		return "", ErrNoPath
	}
	return s.runRoot(info)
}

// DocModelError: the phase DOC declares a `**Model:**` this daemon does not know.
// Rung 2's failure, and deliberately NOT rung 1's: a bad value in a document is a
// defect in the plan, not a bad HTTP request, so it names the document the author
// has to edit instead of the closed set the operator never typed. The api layer
// answers it 409 `doc-model-unknown` (runconflict.go), above the 400 arm, because
// it wraps planning.ErrUnknownModel and would otherwise be swallowed by it.
type DocModelError struct {
	// Doc is the phase doc's absolute path — the whole point of this error type.
	Doc string
	// Declared is what the doc actually says, verbatim, so the author can grep for
	// the line. (The line NUMBER is not carried: epic_phases stores the value, not
	// its position, and one greppable string beats a second doc-owned column that a
	// checkbox flip would have to keep in sync.)
	Declared string
	err      error
}

func (e *DocModelError) Error() string {
	return fmt.Sprintf("phase doc %s declares **Model:** %q, which is not a known model "+
		"(opus, sonnet, fable) — fix the line in the doc: %v", e.Doc, e.Declared, e.err)
}

// Unwrap keeps errors.Is(err, planning.ErrUnknownModel) true through this type.
func (e *DocModelError) Unwrap() error { return e.err }

// resolveModel walks the phase-run model ladder and returns what reaches
// --model ("" ⇒ no flag at all, today's behaviour).
//
//  1. an operator choice on the request — VALIDATED through planning.ResolveModel,
//     so a typo is a 400 before anything is acquired or stamped;
//  2. otherwise the phase DOC's own `**Model:** opus` header (epic_phases.doc_model,
//     wsingest.ParseModel, migration 0069) — VALIDATED too, because it is authored
//     text, but failing DIFFERENTLY: a *DocModelError naming the document, so the
//     run does not start and the author learns which file to edit. Never silently
//     ignored — internal/dispatch/service.go:979 records exactly that bug for
//     playbooks, where a `model:` chip named a model no run ever used;
//  3. otherwise SWARMERY_PHASERUN_MODEL — passed through VERBATIM, deliberately
//     unvalidated. The env knob is pinned by whoever runs the daemon and legitimately
//     holds full IDs outside planning.Models (a "[1m]" context-window suffix, say);
//     routing it through the validator would reject it and silently drop every phase
//     run back to the account default — the exact failure this ladder exists to remove;
//  4. otherwise planning.DefaultModel.
//
// Between rungs 2 and 3 sits the complexity router's pick: routed is its FULL
// model ID (route.ModelID owns the alias map — haiku is deliberately not in
// planning.Models, so this rung must NOT pass through planning.ResolveModel)
// and is "" unless SWARMERY_ROUTE_PHASERUN=active, which leaves the ladder
// above exactly as it was. It is not re-validated here: the policy it came
// from was validated at load, through the same map. An explicit request or doc
// model always beats it; it beats the env knob and the default.
//
// Rung 4 used to be "" — no --model flag at all — which did NOT mean "some sensible
// house default": it meant the ACCOUNT default, and on these accounts that is Fable,
// at roughly twice the Opus price. So the one rung an operator never chooses, the one
// every un-picked "Run phase" lands on, was the most expensive of the four. Every
// other engine in this daemon already pins a full model ID for exactly that reason;
// this rung brings phase runs in line with them.
//
// Rungs 1–3 are unchanged: a request model still wins outright, and a doc that
// declares nothing (docModel == "") falls straight through to the env knob.
func resolveModel(choice, docModel, docPath, routed string) (string, error) {
	if strings.TrimSpace(choice) != "" {
		id, err := planning.ResolveModel(choice)
		if err != nil {
			// planning.ResolveModel already wraps ErrUnknownModel, so errors.Is
			// still matches through this second wrap at the api layer.
			return "", fmt.Errorf("phase run model: %w", err)
		}
		return id, nil
	}
	if declared := strings.TrimSpace(docModel); declared != "" {
		id, err := planning.ResolveModel(declared)
		if err != nil {
			return "", &DocModelError{Doc: docPath, Declared: declared, err: err}
		}
		return id, nil
	}
	if r := strings.TrimSpace(routed); r != "" {
		return r, nil
	}
	if env := strings.TrimSpace(settings.Getenv(modelEnv)); env != "" {
		return env, nil
	}
	return planning.DefaultModel, nil
}

// DocEffortError: the phase DOC declares an `**Effort:**` outside the CLI's
// closed set. Rung 2's failure, and — exactly like DocModelError, for the same
// reason — deliberately NOT rung 3's: a bad value in a DOCUMENT is a defect in
// the plan and must name the file its author has to edit, while a bad value in
// an ENV knob is an operator's typo that must degrade with a warning rather than
// wedge every phase run on the machine.
//
// It also cannot be ignored: `claude --effort bogus` rejects the flag and the
// process dies before the run starts, so a doc typo passed through verbatim
// would surface as an unexplained dead phase instead of a named line to fix.
type DocEffortError struct {
	// Doc is the phase doc's absolute path — the whole point of this error type.
	Doc string
	// Declared is what the doc actually says, verbatim, so the author can grep
	// for the line.
	Declared string
}

func (e *DocEffortError) Error() string {
	return fmt.Sprintf("phase doc %s declares **Effort:** %q, which is not a known effort (%s) — fix the line in the doc",
		e.Doc, e.Declared, strings.Join(claudeflags.ValidEfforts(), ", "))
}

// resolveEffort walks the phase-run effort ladder and returns what reaches
// --effort. It mirrors resolveModel rung for rung:
//
//  1. an operator choice on the request — validated, so a typo is a 400 before
//     anything is acquired or stamped;
//  2. otherwise the phase DOC's own `**Effort:** high` header
//     (wsingest.ParseEffort) — validated too, failing as a *DocEffortError that
//     names the document;
//  3. otherwise SWARMERY_PHASERUN_EFFORT, then DefaultEffort — both through
//     internal/claudeflags, which degrades an env typo with a warning.
//
// Between rungs 2 and 3 sits the complexity router's effort (routed; "" unless
// SWARMERY_ROUTE_PHASERUN=active), mirroring the model ladder: the request and
// the doc beat it, it beats the env knob and the default. It is normalised like
// every other rung; a value that does not normalise to a real effort simply
// falls through to rung 3 rather than failing a run the operator never asked
// the router to own.
//
// The one structural difference from the model ladder: the doc rung reads the
// doc BODY the service already loaded, not a stamped column. doc_model exists
// because the dashboard renders that chip on the plans page without opening the
// file; nothing renders an effort chip yet, and adding a second doc-derived
// column (plus the migration and the rescan that keeps it in sync) to serve one
// reader that is already holding the bytes would be storage for its own sake.
// If a chip ever needs it, ParseEffort is the same parser a scanner would call.
func resolveEffort(choice, doc, docPath, routed string) (string, error) {
	if canonical, ok := claudeflags.NormalizeEffort(choice); !ok {
		return "", fmt.Errorf("phase run effort: %w: %q (valid: %s)",
			planning.ErrUnknownEffort, choice, strings.Join(claudeflags.ValidEfforts(), ", "))
	} else if canonical != "" {
		return canonical, nil
	}
	if declared := strings.TrimSpace(wsingest.ParseEffort(doc)); declared != "" {
		canonical, ok := claudeflags.NormalizeEffort(declared)
		if !ok {
			return "", &DocEffortError{Doc: docPath, Declared: declared}
		}
		if canonical != "" {
			return canonical, nil
		}
	}
	if canonical, ok := claudeflags.NormalizeEffort(routed); ok && canonical != "" {
		return canonical, nil
	}
	return claudeflags.Effort(effortEnv, DefaultEffort), nil
}

// Resource fields a DocResourcesError names.
const (
	ResourceFieldWorkers = "workers"
	ResourceFieldMem     = "mem"
)

// minDocMemMB is the smallest memory share a phase doc may ask for, in MB.
const minDocMemMB = 512

// DocResourcesError: the phase DOC's `**Resources:**` row cannot be granted —
// it does not parse, or one of its values is outside the daemon's bounds. The
// twin of DocEffortError: a defect in the plan, refused at admission naming the
// document, the value and the range, so nobody silently gets less than they
// asked for. Never clamped.
type DocResourcesError struct {
	// Doc is the phase doc's absolute path.
	Doc string
	// Declared is the row's value, verbatim.
	Declared string
	// Field is the out-of-bounds key (ResourceFieldWorkers | ResourceFieldMem);
	// "" when the row does not parse.
	Field string
	// Value is what the doc asks for that field (workers, or MB); Min..Max the
	// range it must sit in. All 0 when the row does not parse.
	Value, Min, Max int
	// parseErr is the grammar's complaint when the row does not parse.
	parseErr error
}

func (e *DocResourcesError) Error() string {
	if e.parseErr != nil {
		return fmt.Sprintf("phase doc %s declares **Resources:** %q, which does not parse: %v — fix the line in the doc",
			e.Doc, e.Declared, e.parseErr)
	}
	unit := ""
	if e.Field == ResourceFieldMem {
		unit = " MB"
	}
	return fmt.Sprintf("phase doc %s declares **Resources:** %q, but %s must be between %d and %d%s — fix the line in the doc",
		e.Doc, e.Declared, e.Field, e.Min, e.Max, unit)
}

// resolveResources judges a phase doc's `**Resources:**` request against the
// daemon's bounds in snap and returns the share the run reserves instead of the
// phase profile — nil when the doc declares nothing (or nothing that applies).
//
// A key the doc leaves out takes the phase profile's value. Bounds: workers
// 1 … min(override.max_workers, pool.workers); mem 512 … min(override.max_mem_mb,
// pool.mem_mb) MB. Outside them, or a row that does not parse, is a
// *DocResourcesError — never clamped. A key whose pool rule is off
// (WorkersOff / MemOff) reserves nothing either way: it is ignored, with one
// log line naming what was ignored.
func resolveResources(doc, docPath string, snap poolcfg.Snapshot) (*runcore.Share, error) {
	declared := strings.TrimSpace(wsingest.ParseResources(doc))
	if declared == "" {
		return nil, nil
	}
	asked, err := wsingest.ParseResourcesValue(declared)
	if err != nil {
		return nil, &DocResourcesError{Doc: docPath, Declared: declared, parseErr: err}
	}
	p := snap.Share(poolcfg.KindPhase)
	share := runcore.Share{Workers: p.Workers, MemMB: p.MemMB}
	applied := false
	var ignored []string
	check := func(field string, v, lo, hi int) error {
		if v < lo || v > hi {
			return &DocResourcesError{Doc: docPath, Declared: declared, Field: field, Value: v, Min: lo, Max: hi}
		}
		return nil
	}
	if asked.Workers != nil {
		if snap.WorkersOff {
			ignored = append(ignored, "workers (the worker rule is off)")
		} else {
			if err := check(ResourceFieldWorkers, *asked.Workers, 1, min(snap.OverrideMaxWorkers, snap.PoolWorkers)); err != nil {
				return nil, err
			}
			share.Workers, applied = *asked.Workers, true
		}
	}
	if asked.MemMB != nil {
		if snap.MemOff {
			ignored = append(ignored, "mem (the memory rule is off)")
		} else {
			if err := check(ResourceFieldMem, *asked.MemMB, minDocMemMB, min(snap.OverrideMaxMemMB, snap.PoolMemMB)); err != nil {
				return nil, err
			}
			share.MemMB, applied = *asked.MemMB, true
		}
	}
	if len(ignored) > 0 {
		log.Printf("phaserun: phase doc %s: **Resources:** %q: ignored %s", docPath, declared, strings.Join(ignored, ", "))
	}
	if !applied {
		return nil, nil
	}
	return &share, nil
}

// docResources is resolveResources against the live pool settings. With no pool
// wired nothing reserves a share, so a declaration has nothing to override: it
// is ignored with a log line rather than refused.
func (s *Service) docResources(doc, docPath string) (*runcore.Share, error) {
	if s.Pool == nil || s.Requests == nil {
		if declared := wsingest.ParseResources(doc); declared != "" {
			log.Printf("phaserun: phase doc %s: **Resources:** %q ignored — no resource pool is wired", docPath, declared)
		}
		return nil, nil
	}
	return resolveResources(doc, docPath, s.Pool())
}

// Start admits a run for a phase: gates (single-flight, deps, doc, path), then
// acquires a worktree, stamps run_state='running', and spawns the headless
// executor. Returns the pre-generated session uuid so the caller answers 202
// immediately. The run's own goroutine owns exit stamping, worktree removal
// (branch kept), and slot release.
//
// model and effort are the operator's choices for THIS run ("" = none, for
// either). resolveModel and resolveEffort above own the two ladders and both run
// before anything is acquired or stamped, so a bad value in either costs nothing.
//
// It is StartWith without the force override — what every caller that is not the
// operator pressing "run anyway" wants.
func (s *Service) Start(phaseID int64, model, effort string) (sessionUUID string, err error) {
	return s.StartWith(phaseID, StartOptions{Model: model, Effort: effort})
}

// StartWith is Start with every per-run choice the operator can make, including
// Force (see StartOptions). Start's contract above is this function's.
func (s *Service) StartWith(phaseID int64, opts StartOptions) (sessionUUID string, err error) {
	model, effort := opts.Model, opts.Effort
	// loadPhase is a pure READ — one SELECT, no stamp, no acquire — and rung 2 of
	// the ladder lives on the row it returns (epic_phases.doc_model), so model
	// resolution cannot precede it. It sits right after the already-running gates
	// (a live run outranks a bad model as the thing to report) and before
	// everything that leaves a trace: the single-flight slot, the worktree,
	// run_state='running'. An unknown model (rung 1 or rung 2) is an admission
	// verdict that must leave none.
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return "", err
	}
	if info.RunState == "running" {
		return "", ErrRunning
	}
	// A fix run exists to put commits on the run branch for its change request; once
	// that request merged they would reach nothing. The rule holds here, for every
	// caller, not only in the review and test-first stages that decide to ask.
	if (opts.ReviewFix || opts.TDDFix) && info.LandingState == landingMerged {
		return "", ErrPhaseMerged
	}
	// A phase still marked returned is waiting for the run its operator's feedback
	// asked for: the start the return endpoint made may have been refused (no free
	// slot, a quota gate, …) after the feedback was written and the phase stamped.
	// Whoever starts it next (a plain Run, a retry) starts THAT run — the prompt
	// points at the feedback, the blocked guard is bypassed and the own branch is
	// continued — exactly as if the return endpoint's own start had been admitted.
	// Force is untouched.
	if info.LandingState == landingReturned {
		opts.Returned = true
	}
	if opts.ReviewFix || opts.TDDFix {
		opts.Returned = true
	}
	// The mirror of planrun's phaseRunActive gate: refuse while the whole plan is
	// being run. Both directions are needed — one of them alone is not "mostly
	// safe", it is a gate that only closes if the operator happens to press the
	// buttons in one particular order.
	if busy, err := s.planRunActive(info.WorkspaceTaskID); err != nil {
		return "", err
	} else if busy {
		return "", ErrPlanRunning
	}
	// After the two "something is already running" gates, before anything else:
	// a live run is the operator's real blocker and must be the answer even when
	// the doc's **Model:** line was broken in the meantime — otherwise the client
	// is told to edit a document while the actual reason is "wait". Still ahead
	// of every step that leaves a trace (slot, worktree, run_state), so an
	// unknown model is an admission verdict and nothing else.
	//
	// The complexity router is consulted first because in active mode it is a
	// rung of both ladders below (request → doc → ROUTE → env → default). Pure
	// reads only — scoring leaves no trace, so a refused Start still leaves none;
	// off consults nothing at all.
	rt := s.routePhase(phaseID)
	runModel, err := resolveModel(model, info.DocModel, info.DocPath, rt.model)
	if err != nil {
		return "", err
	}
	if info.ProjectPath == "" {
		return "", ErrNoPath
	}
	if unmet, err := s.unmetDeps(info); err != nil {
		return "", err
	} else if len(unmet) > 0 {
		return "", &DepsUnmetError{Unmet: unmet}
	}
	doc, err := os.ReadFile(info.DocPath)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrNoDoc, info.DocPath)
	}
	// Effort is resolved HERE rather than beside the model above only because its
	// rung 2 reads the doc's BODY (the model's reads a stamped column), and this
	// is the first line that has the bytes. It is still an admission verdict: no
	// slot has been taken, no worktree acquired and nothing stamped yet, so a
	// typo on the request or in the document costs exactly what a bad model does.
	runEffort, err := resolveEffort(effort, string(doc), info.DocPath, rt.effort)
	if err != nil {
		return "", err
	}
	// A re-run after a failed check thinks at least as hard as the retry floor,
	// whatever the doc or the router picked for the first attempt. The operator's
	// own choice on this request stands.
	if effort == "" && isRetry(info.RunState, opts) {
		if raised := retryEffort(runEffort); raised != runEffort {
			log.Printf("phaserun: phase=%d re-run after a failed check: effort %s raised to %s", phaseID, runEffort, raised)
			runEffort = raised
		}
	}
	// The doc's `**Resources:**` request, judged beside effort for the same
	// reason: it reads the body, and a bad row must cost nothing — no account
	// probe, no slot, no worktree, no stamp. nil = the kind's profile applies.
	resources, err := s.docResources(string(doc), info.DocPath)
	if err != nil {
		return "", err
	}
	// The two doc-declared gates a run cannot get past by working (phase-run
	// outcomes plan, phase 3): a date that has not come, and criteria only a human
	// can close. Together they were 16 of the 24 repeated no-progress runs the
	// review counted — each one a full spawn ending PHASE BLOCKED. Admission
	// verdicts like the model/effort ones: read from the doc already in hand,
	// before the slot, the worktree and any stamp. Force does NOT lift them (it
	// overrides the blocked re-run guard and nothing else); the operator edits the
	// doc instead — the gate is IN the doc.
	if err := admitDocGates(string(doc), opts.Returned, s.clock); err != nil {
		return "", err
	}
	// Resolve the repository BEFORE anything hands a path to git: projects.path is
	// the project ROOT, which for a multi-repo project is not a checkout at all, and
	// handing it to the branch probe is what made every run in such a project die
	// during admission with git's "fatal: not a git repository". Still ahead of the
	// single-flight slot — a resolution failure is an admission verdict and must
	// leave no state behind.
	info.RepoRoot, err = s.runRoot(info)
	if err != nil {
		return "", err
	}
	sandbox, err := sandboxFor(projectJSONPaths(info))
	if err != nil {
		return "", err
	}
	// How the run holds its document (doc_mode.go): lent, or edited in the
	// branch for a merged plan whose phase runs in the plans home's repository.
	// Read-only, like every admission read here; with the setting off it reads
	// nothing at all.
	place := s.resolveDocPlace(info)
	// A branch-mode run whose document has an edit the default branch does not
	// have yet — in the plan's overlay, or on its record branch whose PR is not
	// merged — would work from a stale text (plan_write.go): refused as
	// plan-record-unmerged, read-only like every admission verdict here.
	if err := s.admitRecord(info, place); err != nil {
		return "", err
	}
	// Where the run starts. The dependency gate above accepts TICKED criteria, and
	// a dependency can be fully ticked on a run branch nobody merged — so the tree
	// this run would get from the repo's branch tip may not contain the work it
	// depends on. Base resolution answers with a dependency branch to stack on, or
	// refuses (*DepsUnmergedError) when the unmerged branches diverged and there is
	// no single commit to start from. Still an admission verdict: read-only, ahead
	// of the slot, the worktree and every stamp. It sits here because it is the
	// first line that knows the repository, and ahead of the two account gates
	// because those can spend a probe on an account this run would never use.
	base, err := s.resolveRunBase(info)
	if err != nil {
		return "", err
	}
	// The decision hold (verify-not-trust phase 2): a phase whose doc declares
	// `**Depends on decisions:**` on a decision still undecided AND expensive to
	// change must not be built on a guess. Right after deps-unmerged — both answer
	// "is what this phase stands on settled?" — and, like it, read-only and ahead of
	// the slot, the worktree and every stamp. (The model gate cannot come after it:
	// resolveModel runs first by design, see above.) Force does not lift it.
	if hold, err := DecisionHold(s.DB, phaseID); err != nil {
		return "", err
	} else if hold != nil {
		return "", hold
	}
	// The blocked re-run guard: a phase whose last run ended blocked, re-run with
	// nothing changed, reaches the same block at the price of a full run. Refused
	// here — after base resolution, because where the run would start is one of the
	// things that may have changed — unless the operator forces it or the cooldown
	// has lapsed (blocked.go).
	// A returned phase bypasses it like a forced one: the operator's feedback IS
	// the change since the block.
	if err := s.checkBlockedUnchanged(info, base, string(doc), opts.Force || opts.Returned); err != nil {
		return "", err
	}
	// Account quota: the last admission verdict before the slot. A fresh reading
	// below the floor is refused as itself (*runcore.LowQuotaError — the API
	// renders 429 with the reset time); unknown headroom admits. Nothing is
	// stamped and no slot is taken, exactly like ErrNoSlot. Wall-clock time, not
	// s.clock(): account_quota's fetched_at is the poller's wall time, and the
	// service clock is the run's stamp source (budget.Started reads it below).
	account := runcore.AccountFor(info.ProjectPath)
	if err := runcore.CheckQuotaWith(s.QuotaCheck, s.DB, account, time.Now()); err != nil {
		return "", err
	}
	// Account circuit breaker: the same posture one gate later. An account that
	// cannot run — its login is gone, its access was refused, it hit a usage
	// limit — is refused as itself (*runcore.AccountBreakerError — the API
	// renders 409 account-breaker), before the slot and the worktree, so a phase
	// is never spent on it. It may first probe the account (once per account per
	// SWARMERY_PREFLIGHT_TTL); an account it cannot judge is admitted.
	if err := runcore.CheckAccountWith(context.Background(), s.AccountCheck, s.DB, account, time.Now()); err != nil {
		return "", err
	}

	// Run slot BEFORE the (slow, git-touching) Acquire so a concurrent Start cannot
	// double-spawn; released on any admission failure below. The slot is now
	// daemon-wide (runcore.Slots), so this is also where a phase run finally
	// respects a budget: it used to be bounded by nothing, and ten phases started
	// from the UI were ten `claude` processes on one machine.
	//
	// A phase run reserves the "phase" share of the pool. Reject, not queue
	// (README A-6): a full pool is answered at once, for the reason
	// runcore.Slots.TryAcquire's comment gives.
	uuid := s.UUID()
	ctx, cancel := context.WithCancel(context.Background())
	releaseSlot, grant, err := s.reserve(s.slotKey(phaseID), uuid, poolcfg.KindPhase, resources, cancel)
	if err != nil {
		cancel()
		// ErrBusy is this phase already running — the sentinel the API already
		// renders as "already-running". ErrNoSlot is a FULL POOL, a different answer
		// that travels as itself (it names the short resource and its holders) and
		// must never be reported as a failed run: nothing was stamped, and the caller
		// may simply retry.
		if errors.Is(err, runcore.ErrBusy) {
			return "", ErrRunning
		}
		return "", err
	}

	// The executor owns the phase doc from here until the run's exit is stamped
	// (ExecutorInFlight): set with the slot, so an answer can never slip in between
	// the slot and the spawn. Every admission refusal below clears it with the slot.
	s.executing.Store(phaseID, struct{}{})
	release := func() {
		cancel()
		s.executing.Delete(phaseID)
		releaseSlot()
	}

	// Every teardown removes the worktree with keepBranch=true, so the PREVIOUS
	// run's swarm/phase-<id> is still there and Acquire would fail ErrBranchExists.
	// Reclaim it first when it is empty; refuse loudly when it holds work.
	//
	// The name comes from runcore, which owns the one derivation worktree.Acquire
	// performs (taskName ⇒ swarm/<taskName>): the pair below must agree, and when the
	// literals were spelled out here that agreement was a comment rather than code.
	//
	// Both reclaims below measure against the start point the previous run RECORDED
	// (run_start_point), when there is one. A previous run that was stacked on a
	// dependency branch left a branch carrying that dependency's commits; counted
	// against the repo's base branch alone they read as this phase's unmerged work,
	// and a retry of a run that committed nothing is refused as a dirty branch.
	taskName := runcore.PhaseTaskName(phaseID)
	branch := runcore.PhaseBranch(phaseID)
	ahead, err := s.reclaimEmptyBranch(info.RepoRoot, branch, info.RunStartPoint)
	if err != nil {
		release()
		return "", fmt.Errorf("reclaim run branch: %w", err)
	}
	// A RETURNED phase's branch holding commits is not a collision: those commits
	// are the work the operator reviewed and sent back, and the run continues on
	// them (continueOwnBranch). Every other run still refuses. No Git seam ⇒ no tip
	// to continue from ⇒ the refusal stands.
	//
	// The same holds for the re-run of a phase whose blocked run's stop the operator
	// has since answered (stopdecision.go): the stopped run's partial commits are
	// what the answer lets the next run finish.
	ownTip := ""
	if ahead > 0 && (opts.Returned || s.stopAnsweredSinceBlock(phaseID, info)) {
		ownTip = s.branchTip(info.RepoRoot, branch)
	}
	if ahead > 0 && ownTip == "" {
		release()
		return "", &BranchDirtyError{Branch: branch, CommitsAhead: ahead, Base: s.baseBranch(info.RepoRoot)}
	}

	// A run this phase performed under a PREVIOUS row id left its commits on a branch
	// the deterministic name above no longer reaches (epic_phases identity is doc_path,
	// so a renamed doc mints a new id). run_branch is the only record of it. Reclaim it
	// too: empty ⇒ a harmless leftover name, deleted; non-empty ⇒ real work that this
	// run would strand for ever, so refuse and let the operator decide — the same
	// contract the deterministic branch gets, applied to the branch that actually holds
	// the commits.
	if prev := info.RunBranch; prev != "" && prev != branch {
		prevAhead, err := s.reclaimEmptyBranch(info.RepoRoot, prev, info.RunStartPoint)
		if err != nil {
			release()
			return "", fmt.Errorf("reclaim previous run branch %s: %w", prev, err)
		}
		if prevAhead > 0 {
			release()
			return "", &BranchDirtyError{Branch: prev, CommitsAhead: prevAhead, Base: s.baseBranch(info.RepoRoot)}
		}
	}

	// Pinned to the dependency tip base resolution chose, or to the repo's current
	// branch tip when it chose none (StartRef "" — exactly the old Acquire).
	// A returned run continuing on its own branch starts at that branch's tip
	// instead — which already contains whatever it was stacked on.
	startRef := base.StartRef
	var acq worktree.Acquired
	if ownTip != "" {
		startRef = ownTip
		acq, err = s.continueOwnBranch(info.RepoRoot, info.ProjectSlug, taskName, branch, ownTip)
	} else {
		acq, err = s.acquire(info.RepoRoot, info.ProjectSlug, taskName, startRef)
	}
	if err != nil {
		release()
		return "", fmt.Errorf("worktree acquire: %w", err)
	}
	// A FRESH worktree is cut from base.StartRef, so its start point is that SHA.
	// A different start point means the manager WARM-REUSED a leftover worktree of
	// this phase (a crashed run's), whose branch forks from the dependency earlier
	// than the dependency's current tip — AcquireAt reports that fork point. The
	// tree is then missing dependency work the run was resolved to start on, and
	// the prompt below would call it "stacked" regardless. Refuse instead.
	//
	// The worktree is deliberately NOT removed: this call did not create it, and it
	// may hold the only copy of the crashed run's uncommitted work. The slot is
	// released and nothing is stamped, exactly as for every refusal above.
	if startRef != "" && acq.StartPoint != startRef {
		release()
		return "", fmt.Errorf("worktree acquire: %w",
			s.staleWorktreeError(info.RepoRoot, acq.Path, acq.Branch, base.StackedOn, acq.StartPoint, startRef))
	}
	// A branch-mode run edits the document the worktree holds: a worktree cut
	// from a commit that predates the plan has none, and the run is refused as
	// plan-unmerged before anything is stamped. A worktree this call cut fresh is
	// removed again (its branch, with nothing on it, is reclaimed by the next
	// start); a continued one is left as it is.
	if place.mode == DocBranch && !docInWorktree(acq.Path, place.rel) {
		release()
		if ownTip == "" {
			s.keepThenRemove(phaseID, info.RepoRoot, acq, uuid)
		}
		return "", fmt.Errorf("%w: %s is not in the worktree cut from %s", ErrPlanUnmerged, place.rel, shortSHA(acq.StartPoint))
	}
	// A write that waited for this run (a relaunch's attempt entry) is its
	// first commit.
	s.applyDeferredDoc(phaseID, info, place, acq.Path)
	// The continued run's own start point is the one the phase's work started
	// after — the previous run's recorded start, not the tip it continues from —
	// so the verifier, the review diff and the landing body keep measuring the
	// WHOLE phase rather than only what this run adds.
	if ownTip != "" && info.RunStartPoint != "" {
		acq.StartPoint = info.RunStartPoint
	}
	if ownTip != "" {
		log.Printf("phaserun: phase=%d returned or stop answered by the operator: continuing on its own branch %s at %s (%d commit(s) of earlier work)",
			phaseID, branch, ownTip, ahead)
	}

	// run_checkboxes_before=checkboxes_done snapshots the ticked-criteria baseline
	// in the SAME statement — no extra round trip, and no race with a concurrent
	// wsingest rescan. The delta against it is what proves work actually landed.
	// Opening the interval resets BOTH edges: run_checkboxes_after must not keep
	// the PREVIOUS run's stamp, or a running phase's diagnosis quotes a right edge
	// belonging to a different run — and a daemon crash mid-run freezes that
	// mismatch in place (stamp() would otherwise heal it at exit).
	// run_branch is stamped in the SAME statement that opens the run: the branch must
	// be recorded before anything can commit to it, or a crash between the two writes
	// leaves commits on a branch nothing names (migration 0043).
	//
	// run_start_point joins it for the same reason and is recorded rather than
	// re-derived (migration 0057, mirroring tasks.start_point from 0051): it is the SHA
	// Acquire actually pinned this worktree to, and it is the ONLY honest base for the
	// verifier's `diff base...HEAD`. Re-deriving it at exit would read whatever the
	// repo's HEAD has moved to since — and falling back to the branch would diff the
	// branch against itself, which is empty by construction and grades landed work as
	// "nothing was done".
	// The run's wall clock, resolved ONCE and from the SAME instant run_started_at
	// records: the prompt states it (so the executor can see how long it has,
	// which is what stops a 4-hour window being spent re-deriving context), every
	// continuation message quotes the elapsed side of it, and settle uses it as
	// the deadline for the whole loop rather than giving each continuation a fresh
	// full window. Reading the clock a second time would put the prompt's
	// "started" a tick after the column's, for no gain.
	//
	// run_blocked_fingerprint is cleared in the same statement: it describes the
	// situation the PREVIOUS run blocked in, and a row that is running has no
	// blocked run to guard against. stamp() writes a new one if this run blocks too.
	budget := runcore.Budget{Timeout: timeoutFromEnv(), Started: s.clock()}
	// The phase's effective quality level, stamped with the run that it describes
	// (quality.go). Resolved here, after admission, so a refused start stamps
	// nothing.
	qres := s.resolveQuality(phaseID, info, string(doc))
	if _, err := s.DB.Exec(`
		UPDATE epic_phases
		   SET run_state='running', run_session_uuid=?, run_started_at=?,
		       run_error=NULL, run_ended_at=NULL, run_branch=?,
		       run_start_point=NULLIF(?, ''),
		       run_checkboxes_before=checkboxes_done, run_checkboxes_after=NULL,
		       run_effort=NULLIF(?, ''), run_blocked_fingerprint=NULL,
		       review_fix_round=CASE WHEN ? = 1 THEN review_fix_round ELSE 0 END,
		       tdd_fix_round=CASE WHEN ? = 1 THEN tdd_fix_round ELSE 0 END,
		       tdd_verdict=CASE WHEN ? = 1 THEN tdd_verdict ELSE '' END,
		       tdd_detail=CASE WHEN ? = 1 THEN tdd_detail ELSE '' END,
		       tdd_head=CASE WHEN ? = 1 THEN tdd_head ELSE '' END,
		       quality_level=?, quality_source=?
		 WHERE id=?`, uuid, budget.Started.UTC().Format(time.RFC3339), branch, acq.StartPoint, runEffort,
		boolInt(opts.ReviewFix), boolInt(opts.TDDFix),
		// The test-first verdict describes ONE run's history. Every run but a TDD
		// fix round — which is answering that very verdict and whose prompt quotes
		// it — clears it as it opens, so a run that then ends short of `done` (and
		// is never checked) cannot leave an older `pass` standing for a branch that
		// has changed since.
		boolInt(opts.TDDFix), boolInt(opts.TDDFix), boolInt(opts.TDDFix),
		string(qres.Level), qres.Source, phaseID); err != nil {
		// Worktree FIRST, slot LAST — the same invariant runAndHandle's defer
		// enforces. Releasing the slot while the worktree still exists lets a
		// concurrent Start warm-reuse (worktree invariant 4) the deterministic
		// phase-<id> path we are about to delete; the failed UPDATE is precisely
		// the write that would have closed the DB gate, so nothing else holds it.
		s.keepThenRemove(phaseID, info.RepoRoot, acq, uuid)
		release()
		return "", err
	}

	// Attach this run's session to the PLAN it serves (epic_phases.workspace_task_id
	// — the epic's own tasks row). Almost always a no-op here: the process has not
	// started, so its transcript cannot be ingested yet. The call belongs at the
	// start anyway, because a daemon that dies mid-run leaves the link to wsingest's
	// reconcile pass, and that pass reads the same run_session_uuid this write has
	// already stamped. runAndHandle links again at exit.
	runcore.LinkSession(s.DB, Engine, info.WorkspaceTaskID, uuid)

	log.Printf("phaserun: start phase=%d task=%d uuid=%s worktree=%q quality=%s/%s", phaseID, info.WorkspaceTaskID, uuid, acq.Path,
		qres.Level, qres.Source)
	info.QualityLevel = qres.Level
	// The strict test-writer stage (testwriter.go), decided ONCE per run start
	// from the level just resolved and logged with its inputs. A run that starts
	// a fresh branch forgets the previous run's stage: its commit is not on this
	// branch. A continued branch keeps its record — its first commit is still the
	// stage's.
	if ownTip == "" {
		info.TestWriterPrior = s.failedTestWriterReason(phaseID)
		s.clearTestWriter(phaseID)
	}
	if info.TDDMode == TDDOn || qres.Level == quality.Strict {
		suites := tddcheck.Suites(projectJSONPaths(info)...)
		applies, why := testWriterApplies(qres.Level, info.TDDMode, suites, ownTip == "")
		if applies && s.TestWriter == nil {
			log.Printf("warning: phaserun: phase=%d the test-writer stage applies (%s) but is not wired — the executor writes its own tests", phaseID, why)
			applies = false
		}
		info.TestWriter, info.TestWriterSuites = applies, suites
		log.Printf("phaserun: phase=%d test-writer=%v (%s source=%s)", phaseID, applies, why, qres.Source)
	}
	s.notify(info.WorkspaceTaskID)

	// Lend the phase doc INTO the worktree and quote it by its relative path.
	// The contract's first line makes this worktree the agent's one root; an
	// instruction to edit the workspace copy by absolute path contradicts that
	// and is refused by the sandbox. A lend failure is not fatal — the run still
	// has the doc's CONTENT inlined in the prompt below, so it degrades to the
	// old "read-only view of the doc" rather than to no run at all.
	//
	// The branch mode lends nothing (doc_mode.go): the document is a tracked file
	// of the worktree, and the run reads, ticks and commits it there — DocPath
	// moves to that file for the run, so every reader of "the doc as it stands"
	// (the completion loop, the stamp, the review, the verifier) reads the run's
	// own copy. A lend-mode phase of a merged plan returns into the overlay.
	var docRel string
	if place.mode == DocBranch {
		docRel = place.rel
		// The report and guard-log paths are still lent into every worktree, so
		// git must still be told to ignore them (a docless lend lends nothing).
		_, _ = worktree.LendPlanDoc(acq.Path, "")
		info = s.inBranch(info, docRel, acq.Path)
		if own, err := worktree.ReadDoc(acq.Path, docRel); err == nil {
			info.LentDoc, doc = string(own), own
		}
		log.Printf("phaserun: phase=%d plan %s is merged: the doc is edited in the branch at %s", phaseID, place.planID, docRel)
	} else {
		info.DocMode = DocLend
		lendSrc := info.DocPath
		if overlay := seedOverlay(place, doc); overlay != "" {
			// The overlay copy is the document from now on: lent from, returned to.
			lendSrc, info.PlanDocPath = overlay, info.DocPath
			info.DocPath = overlay
			if b, err := os.ReadFile(overlay); err == nil {
				doc = b
			}
		}
		var lendErr error
		docRel, lendErr = worktree.LendPlanDoc(acq.Path, lendSrc)
		if lendErr != nil {
			log.Printf("warning: phaserun: phase=%d could not lend the plan doc into %s: %v", phaseID, acq.Path, lendErr)
		} else if lent, err := os.ReadFile(filepath.Join(acq.Path, docRel)); err == nil {
			info.LentDoc = string(lent)
		}
	}
	if base.StackedOn != "" {
		log.Printf("phaserun: phase=%d stacked on %s at %s (its dependency is not merged into %q)",
			phaseID, base.StackedOn, acq.StartPoint, base.BaseBranch)
	}
	runNote := s.runNoteFor(phaseID, info, opts)
	if catchUp := CatchUpNote(base.CatchUp); catchUp != "" {
		log.Printf("phaserun: phase=%d base %s lacks %s, where a dependency landed: the executor is told to merge it first",
			phaseID, shortSHA(acq.StartPoint), base.CatchUp)
		if runNote != "" {
			catchUp += "\n\n"
		}
		runNote = catchUp + runNote
	}
	// The decisions this run builds on (stopdecision.go): the cheap ones its doc
	// depends on that nobody answered, and the operator's answers to this phase's
	// earlier stops. "" for most phases, which keeps their prompt unchanged.
	prompt := buildPromptLeveled(info.QualityLevel, docRel, filepath.Base(info.DocPath), string(doc), info.RepoRoot, info.ProjectPath, acq.Path, base.StackedOn, runNote,
		s.decisionsNoteFor(phaseID, info.WorkspaceTaskID), budget)
	if info.DocMode == DocBranch {
		prompt = branchDocPrompt(prompt, info)
	}
	prompt += sandboxNote(sandbox)
	if sandbox != nil {
		sandbox.AllowWrite = append(sandbox.AllowWrite, worktree.LentCaches(acq.Path)...)
	}
	// After run_session_uuid is stamped (so every lesson_uses row names a run the
	// pending-session registry already answers for) and before the spawn.
	if s.InjectLessons != nil {
		prompt += s.InjectLessons(phaseID, uuid)
	}
	spec := RunSpec{
		Prompt:       prompt,
		SessionUUID:  uuid,
		Cwd:          acq.Path,
		SettingsFile: repopath.InheritedSettings(info.ProjectPath, info.RepoRoot, acq.Path),
		ProjectPath:  info.ProjectPath,
		// The ladder, already walked by resolveModel at the top of Start: the
		// request's model (validated) → the phase DOC's **Model:** (validated) →
		// the router's pick (active only, full ID) → SWARMERY_PHASERUN_MODEL
		// (verbatim) → planning.DefaultModel.
		Model: runModel,
		// The effort ladder, walked by resolveEffort once the doc was read: the
		// request's effort → the doc's **Effort:** → the router's pick (active
		// only) → SWARMERY_PHASERUN_EFFORT → DefaultEffort. Never empty unless an
		// operator asked for "off". Continuations copy this whole spec, so they
		// inherit both picks.
		Effort: runEffort,
		// The operator sent this phase back; the prompt above already says so.
		Returned: opts.Returned,
		// The admission grant: the session budget fixed at the reservation above.
		// Continuations copy the spec, so a resumed session keeps it too.
		Grant: grant,
		// The SAME path just lent above, so phase-guard.sh can scope itself to
		// this run's own doc (phase 2). "" when the lend failed — the runner
		// then omits the flag and the hook falls back to its pre-phase-2 scan.
		PhaseDocRel: docRel,
		MaxUSD:      maxRunUSD(),
		Sandbox:     sandbox,
	}
	if spec.SettingsFile != "" {
		log.Printf("phaserun: phase=%d inheriting project settings %s (worktree is a checkout of %s)",
			phaseID, spec.SettingsFile, info.RepoRoot)
	}
	// A retry's timeline must show THIS run's decisions, not the previous
	// attempt's — the same reason the checkbox interval resets both edges above.
	runcore.ClearRunEvents(s.DB, Engine, phaseID)
	// Complexity routing: recorded HERE, once the run is admitted and its
	// model/effort ladders have been walked, so a refused Start leaves no row and
	// the record names exactly what spec carries. Never changes spec; off ⇒
	// nothing computed or written.
	s.recordRoute(phaseID, model, info, spec, rt)
	s.spawn(func() { s.runAndHandle(ctx, cancel, releaseSlot, phaseID, info, acq, spec, docRel, budget) })
	return uuid, nil
}

// runAndHandle executes the run to completion, stamps the exit state, optionally
// verifies the work, removes the worktree (branch kept), and always releases the slot.
func (s *Service) runAndHandle(ctx context.Context, cancel context.CancelFunc, releaseSlot func(), phaseID int64, info phaseInfo, acq worktree.Acquired, spec RunSpec, docRel string, budget runcore.Budget) {
	// The terminal state, read by the defer below. Only a run that ENDED CLEANLY is
	// worth grading: a cancelled or crashed executor may have left the tree mid-edit,
	// and a verdict on that measures the interruption, not the work.
	endState := ""
	// How the run settled, beyond its state: the stamped reason and whether D1
	// read a `partial` run as asking the operator a question. The stop stage
	// turns every run that ends waiting on the operator into a decision.
	endDetail, endAsked := "", false
	// The executor ticks and writes its report in the LENT copy inside the
	// worktree; returnDoc copies that back over the workspace document. It runs
	// once, as early as the run's exit allows, because two readers downstream
	// both claim to read what the executor wrote and neither can until it has:
	//
	//   - stamp() counts the ticked criteria to close the run's measurement
	//     interval. Reading the workspace copy first stamps run_checkboxes_after
	//     at the PRE-run count, and phasediag.OutcomeFromRow prefers that stamped
	//     edge over the live count forever — so a phase whose work landed is
	//     chipped `noop` permanently. Observed on every phase run of both plans
	//     on 2026-09-18, including one that ticked eight criteria.
	//   - verifyRun() reads info.DocPath to grade "the doc as it stands NOW",
	//     which before this was the doc as it stood BEFORE the run.
	//
	// The defer still calls it, guarded, so a panic between here and the switch
	// cannot lose the report — the one artifact most worth not losing.
	docReturned := false
	// returnDocNow always copies. The completion loop needs a REPEATABLE
	// copy-back: a continuation ticks further criteria inside the worktree, and
	// the next iteration decides from the workspace copy, so a once-only closure
	// would make every continuation invisible to the very check that ordered it.
	//
	// The copy-back is held under the doc's lock, so it never interleaves with a
	// daemon-side rewrite of the same doc (rewriteDoc).
	//
	// At quality standard and above it freezes the acceptance criteria
	// (criteria_freeze.go): the lent labels come back, the executor's ticks stay,
	// and what was undone is recorded on the run for the reviewer. nil below
	// standard, where the copy-back is byte for byte what it always was.
	freeze := newCriteriaFreeze(info)
	// The copy-back merges (doc_conflict.go): the doc as lent is the first base,
	// and each copy-back advances it. It reports whether the returned copy
	// conflicted with edits made to the workspace doc during the run — nothing
	// was written then, and a doc-conflict decision is open.
	dr := &docReturn{base: info.LentDoc}
	returnDocNow := func() (conflict bool) {
		docReturned = true
		// The branch mode copies nothing back: the document is committed where
		// it is, and its frozen criteria are restored by a commit (doc_mode.go).
		if info.DocMode == DocBranch {
			s.syncBranchDoc(phaseID, info, spec.SessionUUID, acq.Path, freeze)
			return false
		}
		conflict = s.copyBack(phaseID, info, spec.SessionUUID, acq.Path, docRel, freeze, dr)
		// The final phase may also write the plan's SUMMARY.md beside its lent
		// doc (phase-guard.sh lends exactly that path); carry it into the plan
		// directory. A no-op for every phase that wrote none.
		if info.DocPath != "" {
			worktree.ReturnPlanSummaryLogged(fmt.Sprintf("phaserun phase=%d", phaseID), acq.Path, filepath.Dir(info.DocPath))
		}
		return conflict
	}
	returnDoc := func() {
		if docReturned {
			return
		}
		returnDocNow()
	}
	// The plan branch review (plan_review.go) must read the tips this phase hands
	// over, so a run never fires it from the stamp: it fires from the tail of the
	// defer, after the review stage, the verifier and releaseSlot. Two reasons.
	// A `**Review:** on` phase waits for its own review — and, on a FAIL, for the
	// fix re-run, whose completion triggers it instead — or the plan review would
	// read a tip the phase reviewer may reject and fire again on the re-run. And
	// planComplete treats a sibling whose slot is still held as in flight, so a
	// phase that fired while holding its own slot through a minutes-long verify
	// could leave two siblings each seeing the other busy and nobody firing: the
	// last one to release its slot fires instead. Stamps outside a run (an adopted
	// orphan, an operator's own stamp) keep the hook in stamp.
	planReviewDue := false
	// The strict test-writer stage's session (testwriter.go), "" when it did not
	// run: linked to the plan at the exit, like the run's own, so its cost counts.
	twSession := ""
	stampRun := func(state, runError string) {
		// The executor has handed the doc back for good: every arm stamps only
		// after its last copy-back, and settle stamps only once it has decided not
		// to resume the session again (a continuation edits the lent copy, and the
		// copy-back after it would overwrite an answer written in between — which
		// is why the copy-back itself does not clear this). From here an answer to a
		// phase decision is accepted while review/verify still hold the slot.
		s.executing.Delete(phaseID)
		planReviewDue = s.stampRow(phaseID, info.DocPath, state, runError) && state == "done"
	}
	defer func() {
		cancel()
		// Safety net only: the normal path already returned the doc before
		// stamping. Must stay AHEAD of reviewRun, verifyRun and removeWorktree.
		returnDoc()
		// Idempotent: stampRun has normally cleared it; a panic before the stamp
		// must not leave the phase looking executor-owned for ever.
		s.executing.Delete(phaseID)
		// The independent review FIRST, then the verifier: both read the worktree,
		// and the review may leave it dirty only if the reviewer broke its
		// read-only contract, in which case reviewRun has already restored it so
		// the verifier grades the tree the executor left. A FAIL that asks for a
		// fix re-run is acted on at the very END of this defer — the re-run needs
		// this run's slot, which is released only below.
		// The guard check before the review: the reviewer's prompt opens with what
		// it found, and a run that touched protected paths raises its decision
		// whatever it reported (D25 — no kill mid-run, the decision comes after).
		// The run branch follows the executor's commits (AD-5) before anything
		// reads it: the guard diff, the review, the verifier and landing.
		s.branchDriftStage(phaseID, info, spec.SessionUUID, acq)
		guard := s.guardStage(phaseID, info, acq.StartPoint, acq.Path)
		// An agent-declared stop (a blocked run's `kind: stop` block) becomes its
		// decision right after the guard check, so a protected-path stop and the
		// guard's own finding on the same run share one open decision.
		s.stopStage(phaseID, info, runEnd{State: endState, Detail: endDetail, Asked: endAsked, StartPoint: acq.StartPoint}, spec.SessionUUID, acq.Path, guard)
		// The deterministic test-first check BEFORE the two agent stages: a phase
		// whose history is not test-first already has its answer from git, and
		// grading it first would spend two sessions on a verdict the operator is
		// going to act on anyway. It reads its own temp worktree, never this one —
		// see tdd.go.
		tddVerdict, tddRan := s.tddStage(phaseID, info, acq, endState)
		// A `**TDD:** off` phase has no red commit; its trace reads the tagged
		// test files the run changed instead (spectrace.go). A TDD-on phase was
		// traced inside the check, from the verdict it stamped.
		if !tddRan {
			s.specTraceUntested(phaseID, info, acq, endState)
		}
		// What the verdict leads to: nothing, the operator's decision, or one more
		// round for the executor. A round that is going back to the executor is not
		// graded — the review and the verifier would each spend a session on a
		// tree the next round is about to change.
		// An automatic re-check of the same tip (tddNextRerun) is not a round going
		// back to the executor: the tree is graded as it stands, since a re-check
		// that passes starts nothing that would grade it later.
		tddNext := s.tddFollowUp(phaseID, info, tddVerdict, tddRan)
		tddFix := tddNext == tddNextFix
		reviewFix := false
		if !tddFix {
			_, reviewFix = s.guardedReviewRun(phaseID, info, acq, endState, guard)
		}
		// Verify BEFORE the worktree goes away — the worktree IS the thing being
		// graded, and removeWorktree below deletes the only copy of it. This is the
		// same ordering argument as worktree-before-slot, one step earlier in the
		// sequence, and it is why verification lives in the defer at all rather than
		// after the switch: every exit path has to pass through it in this order.
		if !tddFix {
			s.verifyRun(phaseID, info, acq, endState)
		}
		// After the verdict, before the slot: see the Actuals field. The branch
		// survives removeWorktree (keepBranch), so the order against it is free.
		if s.Actuals != nil {
			s.Actuals(phaseID, spec.SessionUUID, info.RepoRoot)
		}
		// Next to the actuals recorder: the doc has been returned, so its
		// Completion Report is the executor's.
		if s.LessonCitations != nil {
			s.LessonCitations(phaseID, spec.SessionUUID, info.DocPath)
		}
		// After the score (Actuals computes it), before the worktree goes: an
		// auto-verification grades the worktree exactly as verifyRun does.
		if !tddFix {
			s.surpriseVerifyRun(phaseID, spec.SessionUUID, info, acq, endState)
		}
		// Worktree FIRST, slot LAST. stamp() has already moved the row off
		// 'running', so the DB gate in Start is open; releasing the single-flight
		// slot before the (git shell-out, tens of ms) removal opens a window where a
		// re-Start re-acquires the SAME deterministic worktree path (worktree
		// invariant-4 reuse) and this defer then rips the new run's worktree out
		// from under it.
		// The daemon's own writes into a branch-mode doc after the executor was
		// done (the review block) ride the branch too.
		s.commitBranchDocTail(phaseID, info, acq.Path)
		// What the run left uncommitted outlives its checkout in a wip ref (never
		// on the run branch), and the stored detail says where to find it.
		s.noteWipRef(phaseID, spec.SessionUUID, s.keepThenRemove(phaseID, info.RepoRoot, acq, spec.SessionUUID))
		releaseSlot()
		// The reconcile arm: by now the transcript exists, so this is where the link
		// usually actually lands. Still not guaranteed — ingest is a separate pipeline
		// with its own lag — which is why wsingest converges the rest.
		runcore.LinkSession(s.DB, Engine, info.WorkspaceTaskID, spec.SessionUUID)
		runcore.LinkSession(s.DB, Engine, info.WorkspaceTaskID, twSession)
		s.notify(info.WorkspaceTaskID)
		// After releaseSlot, never before: StartWith takes this phase's
		// single-flight slot, and from inside the slot it would be refused as
		// already running.
		// The held plan review, last of all: the phase review has settled and the
		// worktree is gone (the branch, which is what it reads, is kept). A FAIL
		// that started a fix re-run hands it to that re-run's own `done`.
		// An automatic test-first re-check goes ahead of the plan review (which
		// spawns on its own and holds no phase slot), and gives way to a review
		// fix round: that round ends with a check of its own, and the re-check
		// would only hold the slot the round needs.
		switch {
		case tddFix:
			s.startTDDFix(phaseID)
		case reviewFix:
			if tddNext == tddNextRerun {
				s.forgetTDDRerun(phaseID, info, tddVerdict)
			}
			s.startReviewFix(phaseID)
		default:
			if tddNext == tddNextRerun {
				s.startTDDRerun(phaseID, info, tddVerdict)
			}
			if planReviewDue {
				s.maybePlanReview(phaseID, info.planDocPath())
			}
		}
		// Last: a decision this run's stages raised under autopilot is answered
		// now, after the follow-up above has taken the slot it needed.
		s.fireAutopilotDue(phaseID)
	}()

	// The strict test-writer stage, BEFORE the executor (testwriter.go): in this
	// worktree, inside this run's slot. A failed stage hands the phase to the
	// operator — the run is stamped blocked with cause test-writer, the defer's
	// stop stage turns that into the operator's decision — and the executor never
	// starts. A successful one leaves the failing tests as the branch's first
	// commit, and the executor's prompt says they are frozen.
	if info.TestWriter {
		tw := s.testWriterStage(ctx, phaseID, info, acq, spec.Model, spec.Effort)
		twSession = tw.SessionUUID
		if !tw.OK {
			returnDoc()
			if errors.Is(ctx.Err(), context.Canceled) {
				log.Printf("phaserun: phase=%d uuid=%s cancelled during the test-writer stage", phaseID, spec.SessionUUID)
				endState = "failed"
				stampRun("failed", "cancelled")
				return
			}
			endState, endDetail = "blocked", HandoverTestWriter+": "+tw.Reason
			stampRun(endState, endDetail)
			return
		}
		spec.Prompt = withTestWriterNote(spec.Prompt, testFirstNote(info.TestWriterSuites), TestWriterNote(tw.Commit))
	}

	res, err := s.Run.Start(ctx, spec)
	// Before the switch: every arm below stamps, and stamp counts the ticks in the
	// workspace copy.
	returnDoc()
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		// Cancel() beat the exit — whatever the child reported, the outcome is a
		// user cancellation.
		log.Printf("phaserun: phase=%d uuid=%s cancelled", phaseID, spec.SessionUUID)
		endState = "failed"
		stampRun("failed", "cancelled")
	case err != nil:
		log.Printf("error: phaserun: phase=%d uuid=%s could not start: %v", phaseID, spec.SessionUUID, err)
		endState = "failed"
		stampRun("failed", err.Error())
	case res.TimedOut:
		log.Printf("warning: phaserun: phase=%d uuid=%s timed out", phaseID, spec.SessionUUID)
		endState = "failed"
		stampRun("failed", "timeout")
	case res.BudgetHit:
		// Waits on the operator like any other stop: the defer's stop stage raises
		// the decision (budget_usd.go).
		endState, endDetail = "blocked", s.budgetStopDetail(spec.SessionUUID, spec.MaxUSD)
		s.event(phaseID, spec.SessionUUID, runcore.EventBlocked, 0, endDetail)
		log.Printf("warning: phaserun: phase=%d uuid=%s %s", phaseID, spec.SessionUUID, endDetail)
		stampRun(endState, endDetail)
	case res.ExitCode != 0:
		// The log keeps the full stderr; the stored detail is the real cause
		// (runend.go), without the CLI's unrelated plugin warnings.
		log.Printf("warning: phaserun: phase=%d uuid=%s exited %d (signal %q): %s", phaseID, spec.SessionUUID, res.ExitCode, res.Signal, res.Stderr)
		endState = "failed"
		stampRun("failed", runEndError(res, s.daemonStopReason()))
	default:
		// A clean exit is the START of the decision, not the end of it. settle
		// reads the doc and the transcript, may resume the session, and hands back
		// the state that is actually true: done, blocked, or partial.
		log.Printf("phaserun: phase=%d uuid=%s exited 0 in %s, settling", phaseID, spec.SessionUUID, res.Duration)
		state, detail, asked := s.settle(ctx, phaseID, info, spec, budget, returnDocNow)
		endState, endDetail, endAsked = state, detail, asked
		stampRun(state, detail)
	}
}

// verifyRun grades a finished phase run when its doc opted in (`**Verify:** strict`),
// via the SAME engine that grades board cards (internal/verify.VerifyTarget behind the
// runcore.PhaseVerifier seam). The verdict lands on epic_phases as an INPUT to the
// phase's diagnosis — phasediag turns a fail into a `verify-failed` blocker — never as
// a second status: the checkboxes remain the only truth about progress (decision D5).
//
// BLOCKING, on purpose, and called from runAndHandle's defer before removeWorktree:
// the run's slot stays held for the duration, which is exactly right. The slot is what
// keeps a retry from warm-reusing the deterministic worktree path out from under the
// verifier that is reading it.
//
// Skipped when: verification is not wired (no seam), the doc did not opt in, the run
// did not end cleanly, or the worktree is unknown. Every skip is silent except an
// actual verification error, which is logged and dropped — a failed grade must never
// turn a phase run that DID land work into a reported failure.
func (s *Service) verifyRun(phaseID int64, info phaseInfo, acq worktree.Acquired, endState string) {
	// `done` OR `partial`: both are exit-0 runs whose worktree is intact and whose
	// diff is exactly what the verifier grades. `partial` only exists because the
	// completion loop now distinguishes "finished" from "stopped with work left" —
	// before it, that same run WAS `done` and was graded, and refusing to grade it
	// now would silently drop verification from every run that needed a nudge.
	// `blocked` and `failed` are excluded for the original reason: a run that
	// stopped mid-edit is measuring the interruption, not the work.
	if s.Verify == nil || acq.Path == "" || (endState != "done" && endState != "partial") {
		return
	}
	// `off` (and the empty string a pre-0057 row carries) is the default: a plan that
	// never asked keeps today's behaviour exactly. Checked here as well as inside the
	// verifier so an opted-out phase does not even pay a doc read.
	if info.VerifyMode == "" || info.VerifyMode == wsingest.VerifyOff {
		return
	}
	// The doc as it stands NOW: the executor's ticks are part of what is being
	// graded, and the criteria list is the contract the verifier judges against —
	// handed over through verifierContract, without the executor's report, its
	// posterior or the review rounds (grader_doc.go).
	// Unreadable ⇒ nothing to grade against, so skip rather than send an empty
	// contract the verifier would have to guess at.
	doc, err := os.ReadFile(info.DocPath)
	if err != nil {
		log.Printf("warning: phaserun: phase=%d verify skipped, doc %q unreadable: %v", phaseID, info.DocPath, err)
		return
	}
	log.Printf("phaserun: phase=%d verifying (%s) worktree=%q", phaseID, info.VerifyMode, acq.Path)
	// context.Background(), not the run's ctx: the defer's cancel() has already fired,
	// and this is a NEW read-only run with its own timeout — reusing the dead child's
	// cancelled context would kill the verifier before it started.
	if err := s.Verify.VerifyPhase(context.Background(), runcore.PhaseVerifyRequest{
		PhaseID:          phaseID,
		WorkspaceTaskID:  info.WorkspaceTaskID,
		Mode:             info.VerifyMode,
		WorktreePath:     acq.Path,
		Branch:           acq.Branch,
		StartPoint:       s.verifyBaseFor(phaseID, acq.Path, acq.StartPoint, acq.Branch),
		Title:            info.Name,
		Prompt:           verifierContract(string(doc)),
		CompletionReport: wsingest.ParseCompletionReport(string(doc)),
		ProjectPath:      info.ProjectPath,
		ExtraDenied:      docDenials(info),
		Inputs:           verifierInputs(string(doc), ""),
		// Inside the phase's own reservation, still held here (see stageGrant).
		Grant: s.stageGrant(phaseID, ""),
	}); err != nil {
		log.Printf("error: phaserun: phase=%d verify: %v", phaseID, err)
	}
}

// surpriseVerifyRun is the opt-in auto-verification of a SURPRISING run (learning
// loop phase 13.5): a run whose surprise score reached SWARMERY_SURPRISE_AUTOVERIFY_AT
// is graded by the same read-only verifier verifyRun uses, with the surprise summary
// as a focus hint, even though its doc did not ask. Same ordering contract as
// verifyRun (blocking, before removeWorktree — the worktree is the subject) and the
// same skips, plus one: a doc that opted into verification was already graded by
// verifyRun, and grading the same tree twice would buy nothing.
//
// The verdict lands on the phase like any verdict. For a doc whose own verify mode is
// off, phasegate never gates on it — the grade is information, not a fence.
func (s *Service) surpriseVerifyRun(phaseID int64, sessionUUID string, info phaseInfo, acq worktree.Acquired, endState string) {
	if s.Verify == nil || s.SurpriseVerify == nil || acq.Path == "" || (endState != "done" && endState != "partial") {
		return
	}
	if info.VerifyMode != "" && info.VerifyMode != wsingest.VerifyOff {
		return
	}
	hint, ok := s.SurpriseVerify(phaseID, sessionUUID)
	if !ok {
		return
	}
	doc, err := os.ReadFile(info.DocPath)
	if err != nil {
		log.Printf("warning: phaserun: phase=%d surprise verify skipped, doc %q unreadable: %v", phaseID, info.DocPath, err)
		return
	}
	log.Printf("phaserun: phase=%d surprise auto-verify worktree=%q", phaseID, acq.Path)
	if err := s.Verify.VerifyPhase(context.Background(), runcore.PhaseVerifyRequest{
		PhaseID:          phaseID,
		WorkspaceTaskID:  info.WorkspaceTaskID,
		Mode:             wsingest.VerifyNormal,
		WorktreePath:     acq.Path,
		Branch:           acq.Branch,
		StartPoint:       s.verifyBaseFor(phaseID, acq.Path, acq.StartPoint, acq.Branch),
		Title:            info.Name,
		Prompt:           verifierContract(string(doc)),
		CompletionReport: wsingest.ParseCompletionReport(string(doc)),
		ProjectPath:      info.ProjectPath,
		FocusHint:        hint,
		ExtraDenied:      docDenials(info),
		Inputs:           verifierInputs(string(doc), hint),
		Grant:            s.stageGrant(phaseID, ""),
	}); err != nil {
		log.Printf("error: phaserun: phase=%d surprise verify: %v", phaseID, err)
	}
}

// tickedInDoc counts the acceptance criteria ticked in the phase doc as it stands
// on disk right now, through the SAME parser that defines
// epic_phases.checkboxes_done (wsingest.CountCheckboxes) — never a second copy of
// the format, which would drift and make the two counts disagree about one file.
// ok=false when there is no readable doc.
func tickedInDoc(docPath string) (int, bool) {
	if docPath == "" {
		return 0, false
	}
	body, err := os.ReadFile(docPath)
	if err != nil {
		return 0, false
	}
	done, _ := wsingest.CountCheckboxes(string(body))
	return done, true
}

// criteria is what the phase doc says about its own completion at one instant:
// how many acceptance checkboxes are ticked, how many there are, how many of the
// open ones are `[LAND]` / `[MANUAL]` (wsingest.CriteriaCounts, decision D3), and
// the LABELS of the open ones the executor can still close. ok=false when the doc
// cannot be read, and then the completion loop refuses to conclude anything from it.
type criteria struct {
	wsingest.CriteriaCounts
	// Unticked is wsingest.UntickedExecutable: the [LAND] / [MANUAL] criteria are
	// never in it, so a continuation never asks the executor to push a branch or
	// check a production console.
	Unticked []string
}

// classDetail is the run_error a `done` run carries when classed criteria are
// still open: they are what is left, and they are not the executor's. "" when
// none are open. The [LAND] half is what makes the card read "ready to land"
// (landing_state 'ready' is derived from run_state='done', decision D2).
func (c criteria) classDetail() string {
	var parts []string
	if c.LandOpen > 0 {
		parts = append(parts, fmt.Sprintf("%d [LAND] criteria left for landing", c.LandOpen))
	}
	if c.ManualOpen > 0 {
		parts = append(parts, fmt.Sprintf("%d [MANUAL] criteria left for the operator", c.ManualOpen))
	}
	return strings.Join(parts, "; ")
}

// criteriaInDoc reads the phase doc as it stands on disk right now. Same parser
// as tickedInDoc — wsingest owns the format — so the number the loop decides on
// and the number stamped into run_checkboxes_after can never disagree.
//
// It must be called AFTER the lent copy has been returned: the executor ticks
// inside the worktree, so reading info.DocPath before the copy-back measures the
// state the run STARTED in and would continue a phase that is already finished.
func criteriaInDoc(docPath string) (criteria, bool) {
	if docPath == "" {
		return criteria{}, false
	}
	body, err := os.ReadFile(docPath)
	if err != nil {
		return criteria{}, false
	}
	return criteria{
		CriteriaCounts: wsingest.CountCriteria(string(body)),
		Unticked:       wsingest.UntickedExecutable(string(body)),
	}, true
}

// admitDocGates refuses a start the phase doc itself says cannot succeed now:
// *NotYetEarliestError while the doc's `Earliest:` date is in the future, and
// *ManualOnlyError when no open criterion is the executor's and at least one is
// [MANUAL], and *OperatorOnlyError when every open criterion is the operator's
// (wsingest.OperatorOnlyOpen). A RETURNED run skips both gates: the operator's feedback is
// the work that run is for, whatever the checkboxes say.
//
// now is read only when the doc declares a date, so an ungated doc costs no
// clock read (the service clock is also the run's stamp source).
func admitDocGates(doc string, returned bool, now func() time.Time) error {
	if wsingest.ParseEarliest(doc) != "" {
		if date, gated := wsingest.EarliestNotReached(doc, now()); gated {
			return &NotYetEarliestError{Earliest: date}
		}
	}
	if returned {
		return nil
	}
	if c := wsingest.CountCriteria(doc); c.ManualOpen > 0 && len(wsingest.UntickedExecutable(doc)) == 0 {
		return &ManualOnlyError{ManualOpen: c.ManualOpen}
	}
	if open, ok := wsingest.OperatorOnlyOpen(doc); ok {
		return &OperatorOnlyError{Criteria: open}
	}
	return nil
}

// blockedSentinel is the ending this engine's prompt asks for, echoed back in
// every continuation so a nudged run is pointed at the vocabulary it was given
// rather than at a second one invented by the harness.
const blockedSentinel = "PHASE BLOCKED"

// settle is the completion loop: it decides what a CLEANLY EXITED phase run
// actually achieved, and resumes the same session when the answer is "not yet".
//
// The rule it replaces was `exit 0 ⇒ run_state='done'`. That rule is wrong for
// the same reason on every run: `claude -p` exits 0 whenever the model ends its
// turn, and a model running unattended ends its turn to report a milestone, to
// name the next step, or to list decisions it made — all of which are exit 0 with
// the work unfinished. The endings this engine's own prompt demands
// (`PHASE DONE` / `PHASE BLOCKED:`) were written to the transcript and read by
// nothing.
//
// Order of operations per iteration, all three load bearing:
//
//  1. Return the lent doc. The executor's ticks live in the worktree copy; every
//     decision below is made from the workspace copy, so reading before the
//     copy-back measures the PREVIOUS state.
//  2. Read the criteria from the doc and the ending from the TRANSCRIPT
//     (runcore.LastAssistantText). Neither alone is enough: the ticks cannot
//     express "blocked", and the sentinel cannot be trusted about "done".
//  3. Classify, and either settle or resume.
//
// Returns the run_state to stamp; the caller stamps it, because stamping is also
// what every other exit path does and the two must stay in one place. asked is
// true only for a `partial` run D1 handed to the operator because it asked a
// question (decide.D1Outcome.Asked): the stop stage raises it as a decision so
// the question is not lost.
//
// A run that ends `blocked` or `partial` gets one more look (decision D-4,
// autoland.go): when every criterion it left open and unmarked is worded as a
// landing step it could never take, those criteria are marked `[LAND]` with an
// `(auto: land)` D-n and the run settles `done`. The doc is copied back once more
// first — a continuation that failed to start or timed out returns here without
// the loop's own copy-back, and the pass must judge what the executor wrote. A
// run that asked a question skips the pass: the question must reach the operator,
// not be settled away as `done`.
func (s *Service) settle(ctx context.Context, phaseID int64, info phaseInfo, spec RunSpec, budget runcore.Budget, returnDocNow func() bool) (state, detail string, asked bool) {
	state, detail, asked = s.settleLoop(ctx, phaseID, info, spec, budget, returnDocNow)
	if asked || (state != "blocked" && state != "partial") || isBudgetStop(detail) {
		return state, detail, asked
	}
	if why, owned := s.endingOwnedByAgent(spec.SessionUUID); owned {
		log.Printf("phaserun: phase=%d uuid=%s auto-[LAND] skipped: %s", phaseID, spec.SessionUUID, why)
		return state, detail, false
	}
	if returnDocNow() {
		// The doc did not come back (a doc conflict): the pass would judge — and
		// rewrite — a workspace doc the operator has yet to reconcile.
		return state, detail, false
	}
	if st, d, ok := s.settleAutoLand(phaseID, info, spec.SessionUUID); ok {
		log.Printf("phaserun: phase=%d uuid=%s %s → done after the auto-[LAND] pass (was: %s)",
			phaseID, spec.SessionUUID, state, detail)
		return st, d, false
	}
	return state, detail, false
}

// settleLoop is settle's completion loop proper (see settle).
func (s *Service) settleLoop(ctx context.Context, phaseID int64, info phaseInfo, spec RunSpec, budget runcore.Budget, returnDocNow func() bool) (state, detail string, asked bool) {
	// D1 ground truth (phase 9.3): what a continuation achieved, recorded
	// against the decision taken just before it. No-op without a classifier.
	d1 := s.Decide.Tracker()
	for attempt := 0; ; attempt++ {
		docConflict := returnDocNow()

		// The TRANSCRIPT is read first and classified first. A `PHASE BLOCKED:`
		// ending is evidence in its own right and must win even when the document
		// it refers to can no longer be read — the doc being renamed or rewritten
		// mid-run (an operator edit, a plan revision) is exactly when a run is
		// likeliest to end blocked, and it was precisely then that the old order
		// returned `done` with a NULL run_error over `PHASE BLOCKED: <reason>`.
		text := runcore.LastAssistantText(s.DB, spec.SessionUUID)

		// The turn's stop_reason (migration 0078) is read from the same
		// transcript and weighed beside the sentinel, not in a second machine:
		// an Opus 5.5 safeguard ends the turn with stop_reason=refusal and the
		// process still exits 0, so without this a refused run classifies as
		// `continue` and the loop resumes the session straight back into the
		// classifier — twice, at this run's pinned effort.
		stop := runcore.LastStopReason(s.DB, spec.SessionUUID)
		refusalCat := runcore.RefusalCategory(s.DB, spec.SessionUUID)

		c, ok := criteriaInDoc(info.DocPath)
		if !ok {
			if reason, blocked := runcore.BlockedOrRefused(text, stop, refusalCat); blocked {
				s.event(phaseID, spec.SessionUUID, runcore.EventBlocked, 0, reason)
				log.Printf("phaserun: phase=%d uuid=%s blocked (doc %q unreadable): %s",
					phaseID, spec.SessionUUID, info.DocPath, reason)
				return "blocked", reason, false
			}
			// No doc and no blocked line: the tick count is UNKNOWN, and an unknown
			// tick count is not evidence of completion. Continuing is impossible too
			// (the unticked list would be empty — "0 criteria are still unticked,
			// continue with them"), so the honest state is `partial` with the cause
			// named, not the green stamp the exit code used to buy.
			detail := fmt.Sprintf("phase doc unreadable at exit: %s", info.DocPath)
			s.event(phaseID, spec.SessionUUID, runcore.EventPartial, attempt, detail)
			log.Printf("warning: phaserun: phase=%d uuid=%s partial: %s", phaseID, spec.SessionUUID, detail)
			return "partial", detail, false
		}

		// The EFFECTIVE total: open [LAND] / [MANUAL] criteria are not the run's to
		// close (decision D3), so a run that ticked everything else is done.
		end, reason := runcore.ClassifyRunEnd(text, stop, refusalCat, c.Done, c.Executable())
		d1.Observe(string(end), c.Done)
		switch end {
		case runcore.EndBlocked:
			s.event(phaseID, spec.SessionUUID, runcore.EventBlocked, 0, reason)
			log.Printf("phaserun: phase=%d uuid=%s blocked: %s", phaseID, spec.SessionUUID, reason)
			return "blocked", reason, false
		case runcore.EndDone:
			// Recorded only when the loop actually intervened. A run that finished
			// on its first turn has no timeline worth showing, and writing one event
			// per uneventful run would bury the continuations this table exists to
			// surface.
			if attempt > 0 {
				s.event(phaseID, spec.SessionUUID, runcore.EventDone, attempt, fmt.Sprintf("%d/%d criteria ticked after %d continuations", c.Done, c.Total, attempt))
			}
			return "done", c.classDetail(), false
		}

		// The copy-back conflicted with edits made to the workspace doc during
		// the run (doc_conflict.go): the doc shows none of the executor's ticks,
		// so a continuation could only repeat work already done. The run settles
		// partial and waits on the operator's doc-conflict decision.
		if docConflict {
			detail := "the phase doc was edited during the run in the same section as the run's copy; " +
				"nothing was copied back — answer the doc-conflict decision"
			s.event(phaseID, spec.SessionUUID, runcore.EventPartial, attempt, detail)
			log.Printf("warning: phaserun: phase=%d uuid=%s partial: %s", phaseID, spec.SessionUUID, detail)
			return "partial", detail, false
		}

		// Measured BEFORE the classifier: its latency (up to the local backend's
		// timeout) must never count against the time-left guard below, or a shadow
		// call could turn a continuation into `partial`.
		elapsed := budget.Elapsed(s.clock())

		// D1 (phase 9): the rules reached `continue` — the one branch they leave
		// ambiguous. The classifier may hand the run to the operator or stamp it
		// blocked; any other answer (and every shadow/unconfigured call) lets the
		// rules' continuation stand.
		switch o := d1.Decide(ctx, decide.D1Input{Engine: Engine, SubjectID: phaseID, SessionUUID: spec.SessionUUID,
			LastText: text, StopReason: stop, Done: c.Done, Total: c.Executable(), Attempt: attempt}); o.Action {
		case decide.StampBlocked:
			s.event(phaseID, spec.SessionUUID, runcore.EventBlocked, 0, o.Detail)
			log.Printf("phaserun: phase=%d uuid=%s blocked by classifier: %s", phaseID, spec.SessionUUID, o.Detail)
			return "blocked", o.Detail, false
		case decide.NotifyOperator:
			s.event(phaseID, spec.SessionUUID, runcore.EventPartial, attempt, o.Detail)
			log.Printf("phaserun: phase=%d uuid=%s handed to operator by classifier: %s", phaseID, spec.SessionUUID, o.Detail)
			return "partial", o.Detail, o.Asked
		}

		// From here the run stopped with work left. Three things can stop us
		// continuing, and each is a different honest answer.
		switch {
		case attempt >= runcore.MaxContinuations:
			detail := fmt.Sprintf("%d of %d criteria ticked after %d continuations", c.Done, c.Total, attempt)
			s.event(phaseID, spec.SessionUUID, runcore.EventPartial, attempt, detail)
			log.Printf("phaserun: phase=%d uuid=%s partial: %s", phaseID, spec.SessionUUID, detail)
			return "partial", detail, false
		case budget.Timeout > 0 && budget.Timeout-elapsed < runcore.MinContinuationWindow:
			// Not enough wall clock left to be worth a billed turn. The guard used to
			// be `elapsed >= budget.Timeout`, which let a run with seconds left spawn
			// a continuation the deadline killed immediately — a spawn that cannot
			// finish anything is pure spend. See runcore.MinContinuationWindow.
			detail := fmt.Sprintf("%d of %d criteria ticked with less than %s left of the %s budget",
				c.Done, c.Total, runcore.MinContinuationWindow, budget.Timeout)
			s.event(phaseID, spec.SessionUUID, runcore.EventPartial, attempt, detail)
			return "partial", detail, false
		}

		// The dollar cap is the run's, not the spawn's: a continuation gets what
		// the session has left of it.
		left, capped := s.remainingUSD(spec)
		if capped && left < minContinuationUSD {
			detail := s.budgetStopDetail(spec.SessionUUID, spec.MaxUSD)
			s.event(phaseID, spec.SessionUUID, runcore.EventBlocked, attempt, detail)
			log.Printf("warning: phaserun: phase=%d uuid=%s %s", phaseID, spec.SessionUUID, detail)
			return "blocked", detail, false
		}

		msg := runcore.ContinuationMessage(c.Unticked, blockedSentinel, elapsed, budget.Timeout)
		s.event(phaseID, spec.SessionUUID, runcore.EventContinuation, attempt+1, msg)
		log.Printf("phaserun: phase=%d uuid=%s continuation %d/%d (%d/%d criteria ticked)",
			phaseID, spec.SessionUUID, attempt+1, runcore.MaxContinuations, c.Done, c.Total)

		// The continuation inherits the ENTIRE original spec — model, effort,
		// permission mode, settings file, account, cwd — and changes exactly two
		// fields. Re-deriving those values would be a second copy of the ladder
		// phase 2 built, and an omitted --effort on a resume is not a cheap default
		// but the CLI's xhigh.
		cont := spec
		cont.Resume = true
		cont.Prompt = msg
		cont.MaxUSD = left

		// The deadline is the ORIGINAL run's, not a fresh window per continuation:
		// the runner applies its own per-spawn timeout on top, and without this the
		// worst case would be (1 + MaxContinuations) × the phase timeout.
		cctx, ccancel := s.continuationContext(ctx, budget)
		res, err := s.Run.Start(cctx, cont)
		ccancel()
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return "failed", "cancelled", false
		case err != nil:
			log.Printf("error: phaserun: phase=%d uuid=%s continuation could not start: %v", phaseID, spec.SessionUUID, err)
			return "partial", "continuation could not start: " + err.Error(), false
		case res == nil:
			return "partial", "continuation returned no result", false
		case res.TimedOut:
			return "partial", "continuation timed out", false
		case res.BudgetHit:
			detail := s.budgetStopDetail(spec.SessionUUID, spec.MaxUSD)
			s.event(phaseID, spec.SessionUUID, runcore.EventBlocked, attempt+1, detail)
			log.Printf("warning: phaserun: phase=%d uuid=%s %s", phaseID, spec.SessionUUID, detail)
			return "blocked", detail, false
		case res.ExitCode != 0:
			return "partial", fmt.Sprintf("continuation exited %d: %s", res.ExitCode, runcore.Tail(res.Stderr, 512)), false
		}
	}
}

// continuationContext bounds a continuation by the ORIGINAL run's wall clock. A
// zero/unknown budget leaves the parent ctx alone (a no-op cancel is returned so
// the caller's defer shape stays uniform), and an already-expired budget is
// handled by settle before it gets here.
func (s *Service) continuationContext(ctx context.Context, budget runcore.Budget) (context.Context, context.CancelFunc) {
	if budget.Timeout <= 0 || budget.Started.IsZero() {
		return ctx, func() {}
	}
	return context.WithDeadline(ctx, budget.Started.Add(budget.Timeout))
}

// event appends one completion-loop decision to run_events (migration 0077), so
// the operator can see that a `partial` phase was nudged twice rather than
// guessing from a single state column. Best-effort — see runcore.RecordRunEvent.
func (s *Service) event(phaseID int64, uuid, kind string, attempt int, detail string) {
	runcore.RecordRunEvent(s.DB, Engine, phaseID, uuid, kind, attempt, detail, s.ts())
}

// landingAfterReturnedRun is the SET fragment every terminal write of a phase run
// carries (stamp, HealStale): a phase the operator RETURNED leaves `returned` once
// the run its feedback started is over, however it ended. It goes back to where
// its landing actually stands — `pr_open` when a change request was opened before
// the return (pr_url survives the return; a re-push of the new commits updates that
// same change request, so a second `land pr` must not try to open another), `none`
// otherwise (which reads `ready` again when the run finished: a previously pushed
// branch now carries commits the remote has not seen, so it needs a re-push).
// Every other landing state is left alone.
const landingAfterReturnedRun = `landing_state = CASE WHEN landing_state = 'returned'
		       THEN CASE WHEN pr_url IS NOT NULL AND pr_url <> '' THEN 'pr_open' ELSE 'none' END
		       ELSE landing_state END`

// stamp writes the terminal run state; runError "" ⇒ NULL. run_ended_at is set on
// every terminal transition so the UI can show a duration, and
// run_checkboxes_after closes the measurement interval opened by
// run_checkboxes_before at spawn, so the right edge is pinned at the instant the
// run ends rather than drifting with every later writer of checkboxes_done.
//
// The right edge is counted from the DOC, not from checkboxes_done. That column is
// owned by internal/wsingest, which rescans on a 500 ms debounce and is triggered by
// nothing at run end: an executor whose final tick lands inside that window exits
// while the column still holds the pre-tick count, and the interval closes on it.
// phasediag.OutcomeFromRow then prefers the stamped edge over the live count
// FOREVER, so a phase whose work actually landed is chipped 'noop' permanently and
// silently. Reading the artifact the executor wrote has no such window.
//
// COALESCE keeps the fallback explicit: a doc that cannot be read (workspace moved,
// plan rescan mid-run) still closes the interval on the live count, because leaving
// run_checkboxes_after NULL would hand the outcome back to the column that keeps
// moving.
//
// run_blocked_fingerprint (migration 0092) is written in the same statement: the
// situation's fingerprint when state is `blocked`, NULL on every other terminal
// state. One statement, so there is never a row that says `blocked` with a stale
// fingerprint or `done` with a leftover one. It is computed BEFORE the write and
// after the lent doc came home (every caller returns the doc first), because the
// doc body and its ticks are two of the things it hashes.
func (s *Service) stamp(phaseID int64, docPath, state, runError string) {
	// The plan branch review (plan_review.go): a `done` that may have finished the
	// plan. Here rather than in runAndHandle so every path that settles a phase
	// run — the operator's own Start, a plan's next phase, an adopted orphan —
	// reaches it. It only spawns; it never runs inside the caller's slot. The one
	// exception is a run through runAndHandle: it writes its stamp with stampRow and
	// holds the hook until its review stage has settled and its slot is released
	// (see the comment at stampRun).
	if s.stampRow(phaseID, docPath, state, runError) && state == "done" {
		s.maybePlanReview(phaseID, docPath)
	}
}

// stampRow is stamp's write without the plan review hook. It reports whether the
// row was written; false when the write failed or the row vanished mid-run.
func (s *Service) stampRow(phaseID int64, docPath, state, runError string) bool {
	var re any
	if runError != "" {
		re = runError
	}
	var after any // NULL ⇒ COALESCE falls back to checkboxes_done
	if n, ok := tickedInDoc(docPath); ok {
		after = n
	} else {
		log.Printf("warning: phaserun: stamp phase=%d: phase doc %q unreadable, closing the run interval on the live count instead",
			phaseID, docPath)
	}
	var fingerprint any // NULL unless the run blocked AND its situation could be read
	if state == "blocked" {
		if fp := s.fingerprintForStamp(phaseID, docPath); fp != "" {
			fingerprint = fp
		}
	}
	// landing_state 'returned' (migration 0103) lasts exactly as long as the run
	// the operator's feedback started: once that run reaches ANY terminal state the
	// phase leaves `returned` in the same statement (landingAfterReturnedRun), so
	// no reader sees a settled run still marked returned.
	res, err := s.DB.Exec(`
		UPDATE epic_phases
		   SET run_state=?, run_error=?, run_ended_at=?,
		       run_checkboxes_after=COALESCE(?, checkboxes_done),
		       run_blocked_fingerprint=?,
		       `+landingAfterReturnedRun+`
		 WHERE id=?`, state, re, s.ts(), after, fingerprint, phaseID)
	if err != nil {
		log.Printf("error: phaserun: stamp phase=%d state=%s: %v", phaseID, state, err)
		return false
	}
	// Zero rows means the phase row vanished mid-run — historically a rescan
	// deleting and re-inserting it. Silent data loss; log it loudly. The driver
	// error is handled rather than discarded: this branch exists precisely to catch
	// a lost write, and swallowing the one error that says "I cannot tell you
	// whether the write landed" defeats it.
	n, err := res.RowsAffected()
	switch {
	case err != nil:
		log.Printf("error: phaserun: stamp phase=%d state=%s: rows affected unavailable: %v", phaseID, state, err)
	case n == 0:
		log.Printf("error: phaserun: stamp phase=%d state=%s: row vanished mid-run", phaseID, state)
		return false
	}
	return true
}

// baseBranch names the repo's current checkout — the branch
// worktree.ReclaimEmptyBranch's commit count is relative to (it resolves its start
// point from the same symbolic HEAD Acquire does). Purely descriptive: any failure,
// a detached HEAD, or no Git seam yields "" and the consumer omits the base rather
// than naming one that was not measured.
func (s *Service) baseBranch(repoRoot string) string {
	if s.Git == nil || repoRoot == "" {
		return ""
	}
	out, err := s.Git.Run(repoRoot, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// branchTip is the commit refs/heads/<branch> points at, or "" when it cannot be
// read (no Git seam, missing branch, git failure) — and "" keeps the caller on its
// refusing path.
func (s *Service) branchTip(repoRoot, branch string) string {
	if s.Git == nil || repoRoot == "" {
		return ""
	}
	out, err := s.Git.Run(repoRoot, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// continueOwnBranch gives a RETURNED run a worktree on its own run branch, which
// still holds the previous run's commits — the work the operator sent back.
//
// A manager that can check an existing branch out (ExistingBranchWorktrees —
// *worktree.Manager can) does exactly that: no ref is deleted or re-created, so
// there is no moment at which the returned work is unnamed.
//
// A manager that only ever cuts a branch fresh (`worktree add -b`) gets the
// fallback: the ref is released and re-cut AT ITS OWN TIP (tip, read before the
// release), so the branch ends up naming the same commit and the run builds on
// top. Branch and tip are logged BEFORE the release — the daemon log then always
// holds the recovery command, even if the process dies between the delete and
// the re-cut — and a failed acquire restores the ref at tip (logged loudly with
// the recovery command if even that fails).
func (s *Service) continueOwnBranch(repoRoot, projectSlug, taskName, branch, tip string) (worktree.Acquired, error) {
	if ex, ok := s.Wt.(ExistingBranchWorktrees); ok {
		return ex.AcquireExisting(repoRoot, projectSlug, taskName)
	}
	log.Printf("warning: phaserun: releasing %s (tip %s) to re-cut it at the same commit for a returned run — "+
		"if it is missing afterwards, recover it with `git branch %s %s`", branch, tip, branch, tip)
	if _, err := s.Wt.DeleteBranch(repoRoot, branch); err != nil {
		return worktree.Acquired{}, fmt.Errorf("release %s to continue on it: %w", branch, err)
	}
	acq, err := s.acquire(repoRoot, projectSlug, taskName, tip)
	if err != nil {
		if _, rerr := s.Git.Run(repoRoot, "branch", branch, tip); rerr != nil {
			log.Printf("error: phaserun: could not restore %s at %s after a failed acquire (%v): %v — recover it with `git branch %s %s`",
				branch, tip, err, rerr, branch, tip)
		}
		return worktree.Acquired{}, err
	}
	return acq, nil
}

// removeWorktree best-effort removes the run's worktree, KEEPING the branch
// (its commits stay reachable for the user — mirrors dispatch.removeWorktree).
func (s *Service) removeWorktree(repoRoot string, acq worktree.Acquired) {
	if s.Wt == nil {
		return
	}
	if err := s.Wt.Remove(repoRoot, acq, true /* keepBranch */); err != nil {
		log.Printf("warning: phaserun: remove worktree %s: %v", acq.Path, err)
	}
}

// InFlight reports whether the service still holds the phase's run slot: a run
// is executing, or its teardown (doc return, verification, actuals, worktree
// removal) has not finished yet. run_state turns terminal BEFORE that teardown, so
// a caller about to change what the next run will read — the phase doc, the
// landing state — must ask this rather than trust run_state alone.
func (s *Service) InFlight(phaseID int64) bool {
	return s.Slots.IsActive(s.slotKey(phaseID))
}

// ExecutorInFlight is the narrower InFlight: the run's EXECUTOR still owns the
// phase doc — it is running, or settle may still resume it for a continuation
// whose copy-back would overwrite the workspace doc. Once the run's exit state is
// stamped, the rest of the run (guard, review, verify, actuals) only reads the
// doc or writes it under lockDoc, so an operator's answer to a phase decision can
// land then without a copy-back clobbering it.
func (s *Service) ExecutorInFlight(phaseID int64) bool {
	if !s.InFlight(phaseID) {
		return false
	}
	_, ok := s.executing.Load(phaseID)
	return ok
}

// Cancel aborts an in-flight run: the context cancel kills the child claude,
// and the run goroutine's exit path stamps failed/cancelled. Returns whether a
// run was actually in flight.
// BeginShutdown marks the daemon as stopping: a run that ends with a non-zero
// exit from here on is stored as stopped by the daemon, not with whatever its
// stderr happened to hold. Called from the daemon's shutdown path.
func (s *Service) BeginShutdown() {
	s.shuttingDown.Store(true)
}

// daemonStopReason names why the daemon itself stopped a run, "" when it did
// not. An operator's Cancel is not here: it cancels the run's context, and
// the context.Canceled arm stamps it `cancelled` before any exit is read.
func (s *Service) daemonStopReason() string {
	if s.shuttingDown.Load() {
		return "daemon shutdown"
	}
	return ""
}

func (s *Service) Cancel(phaseID int64) bool {
	// Slots.Cancel invokes the run's cancel and leaves the slot held: the run
	// goroutine's own exit path releases it, so a Retry cannot get in before the
	// dying run has let go of its worktree.
	return s.Slots.Cancel(s.slotKey(phaseID))
}

// DeleteRunBranch force-deletes a phase's run branch, INCLUDING one that holds
// commits — the explicit user decision behind a BranchDirtyError. Refuses while the
// branch is checked out or a run is in flight for this phase.
//
// existed reports whether the branch was actually there: worktree.DeleteBranch is
// idempotent (a missing branch is a silent nil), so a caller with only an error to
// read cannot tell a real deletion from a no-op and would claim "deleted" either
// way — the UI then clears its dirty-branch banner on nothing. Same shape as
// planrun.DeleteRunBranch, so the two run surfaces never disagree.
func (s *Service) DeleteRunBranch(phaseID int64) (branch string, existed bool, err error) {
	if s.Wt == nil {
		return "", false, ErrNoWorktrees
	}
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return "", false, err
	}
	if info.ProjectPath == "" {
		return "", false, ErrNoPath
	}
	// A live run owns the branch; deleting it underneath would strand its commits.
	if s.Slots.IsActive(s.slotKey(phaseID)) {
		return "", false, ErrRunning
	}
	// The branch STAMPED at spawn (0043) — never re-derived from the row id. Deriving
	// it here would name swarm/phase-<current id>, which after a doc rename is a branch
	// that does not exist, while the one holding the run's commits survives untouched:
	// a delete that reports success and destroys nothing. No fallback for the same
	// reason — a fallback reinstates exactly that failure.
	branch = info.RunBranch
	if branch == "" {
		return "", false, ErrNoRunBranch
	}
	// The branch lives in the repository the run resolved to, not at the project
	// root — deleting it anywhere else finds nothing and reports a no-op deletion
	// as success.
	root, err := s.runRoot(info)
	if err != nil {
		return "", false, err
	}
	tip := "<unknown>"
	if tipper, ok := s.Wt.(branchTipper); ok {
		if t, tErr := tipper.BranchTip(root, branch); tErr == nil && t != "" {
			tip = t
		}
	}
	if tip != "<unknown>" {
		s.archiveLandedTip(phaseID, root, branch, tip)
	}
	existed, err = s.Wt.DeleteBranch(root, branch)
	if err != nil {
		return "", false, err
	}
	if existed {
		log.Printf("phaserun: deleted run branch %s at %s (phase=%d)", branch, tip, phaseID)
	}
	return branch, existed, nil
}

// branchTipper is the optional part of the worktree manager DeleteRunBranch
// uses to name a deleted branch's last commit in its log line. Optional
// rather than a runcore.WorktreeManager method so the read-only probe does
// not widen every engine's seam — the same posture branchProber below takes.
type branchTipper interface {
	BranchTip(repoRoot, branch string) (string, error)
}

// branchProber is the optional part of the worktree manager RunBranchGone needs
// (*worktree.Manager implements it). Optional rather than a runcore.WorktreeManager
// method so the read-only probe does not widen every engine's seam.
type branchProber interface {
	BranchPresent(repoRoot, branch string) (bool, error)
}

// RunBranchGone reports whether a phase's stamped run branch is absent from the
// repository its run resolved to — neither a local branch nor origin/<branch>.
// The landing poller reads it to settle a phase whose work reached the base by
// another road (a hand-made PR, a local merge): the same rule resolveBase uses,
// a deleted run branch is the operator saying its work is accounted for.
// ErrNoWorktrees without a worktree manager that can probe branches
// (branchProber); ErrNoRunBranch when none is stamped.
func (s *Service) RunBranchGone(phaseID int64) (bool, error) {
	prober, ok := s.Wt.(branchProber)
	if !ok {
		return false, ErrNoWorktrees
	}
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return false, err
	}
	if info.RunBranch == "" {
		return false, ErrNoRunBranch
	}
	root, err := s.runRoot(info)
	if err != nil {
		return false, err
	}
	present, err := prober.BranchPresent(root, info.RunBranch)
	if err != nil {
		return false, err
	}
	return !present, nil
}

// HealStale settles every epic_phases row left 'running' by a crashed or
// restarted daemon. It does NOT assume they are all dead: a run spawned in its
// own process group survives a daemon restart and keeps working, so each row is
// probed first — a run whose process is still there is re-adopted (state stays
// 'running', slot held, watcher stamps its exit; see adopt.go), and only rows
// with no live process are failed. Called from cmd/swarmery before serving.
//
// CAVEAT for any consumer deriving a duration: run_ended_at here is the RESTART
// time, not the moment the run actually died — the daemon has no record of that.
// A run orphaned for three days therefore reports a three-day duration. Callers
// building a duration DTO must suppress or flag it when run_error='daemon restart'.
//
// run_checkboxes_after is stamped alongside run_ended_at for the same reason
// stamp() does it: admission opens the interval by resetting the right edge to
// NULL, and a terminal transition that leaves it open leaves the run measured
// against the LIVE count (phasediag.OutcomeFromRow's fallback), which every later
// wsingest rescan and checklist tick moves. Healing is terminal, so it closes the
// interval — the count as of the restart is the last honest right edge available.
func (s *Service) HealStale() error {
	adopted, err := s.adoptSurvivors()
	if err != nil {
		// Adoption is best-effort: a probe that fails must not leave rows stuck
		// 'running' forever, so fall through to the heal below.
		log.Printf("error: swarmery phaserun: adoption probe: %v", err)
	}
	// The survivors are excluded by runcore.HealExcluding, which owns the one rule
	// three engines each re-derived: `NOT IN ()` is invalid SQL and `id NOT IN
	// (NULL)` is never true, so the clause may only exist when there is something to
	// exclude.
	// Healing is a terminal write like stamp(), so a RETURNED phase whose run the
	// restart orphaned leaves `returned` here too (landingAfterReturnedRun).
	n, err := runcore.HealExcluding(s.DB, `UPDATE epic_phases
		   SET run_state='failed', run_error='daemon restart', run_ended_at=?,
		       run_checkboxes_after=checkboxes_done,
		       `+landingAfterReturnedRun+`
		 WHERE run_state='running'`, "id", adopted, s.ts())
	if err != nil {
		return err
	}
	if n > 0 {
		log.Printf("swarmery phaserun: healed %d orphaned running phase(s) to failed", n)
	}
	// A test-writer stage the restart cut short (testwriter.go) stays `running`
	// on its row for ever otherwise: its run was just healed to failed (the
	// executor never started, so there was nothing to adopt). An adopted survivor
	// is still running and keeps its record.
	if _, err := s.DB.Exec(`UPDATE epic_phases
		   SET testwriter_state = ?, testwriter_reason = 'the daemon restarted during the test-writer stage',
		       testwriter_finished_at = ?
		 WHERE testwriter_state = ? AND run_state <> 'running'`, TestWriterFailed, s.ts(), TestWriterRunning); err != nil {
		log.Printf("warning: swarmery phaserun: heal orphaned test-writer stages: %v", err)
	}
	// A `blocked` whose criteria were all ticked or whose branch was merged after
	// the run is stale (D-7, heal_blocked.go). After the orphan heal: a row it
	// just moved to `failed` is not `blocked`, and adopted survivors hold a slot.
	s.HealResolvedBlocked(0)
	return nil
}

// planRunActive reports whether the plan this phase belongs to has a whole-plan
// run in flight — the exact mirror of planrun.phaseRunActive, reading the other
// table. DB, not the slot registry: a plan run started by a PREVIOUS daemon and
// adopted after a restart is 'running' in plan_runs, and the honest answer to
// "is something already driving this plan" must include it.
//
// An ORCHESTRATED plan run (mode 'orchestrate', planrun.ModeOrchestrate) is not
// counted: it edits no docs and has no worktree — its whole job is to start
// this plan's phase runs, so refusing them would make it unable to do anything.
// The literal mirrors planrun.ModeOrchestrate; phaserun does not import planrun.
func (s *Service) planRunActive(workspaceTaskID int64) (bool, error) {
	var n int
	err := s.DB.QueryRow(
		`SELECT COUNT(*) FROM plan_runs
		  WHERE workspace_task_id = ? AND run_state = 'running' AND mode <> 'orchestrate'`,
		workspaceTaskID).Scan(&n)
	return n > 0, err
}

// loadPhase reads the phase + its epic task + project for admission.
func (s *Service) loadPhase(phaseID int64) (phaseInfo, error) {
	var (
		info      phaseInfo
		depsJSON  string
		path      sql.NullString
		runBranch sql.NullString
		repo      sql.NullString
		wsRoot    sql.NullString
		// NULL for every phase whose doc declares no `**Model:**` — which is every
		// phase predating migration 0069.
		docModel sql.NullString
		// The previous run's facts; NULL for a phase that never ran (and the
		// fingerprint for one that never blocked).
		startPoint, runError, endedAt, fingerprint sql.NullString
		// The doc's `**TDD allow:**` as the scan stored it (0142), '[]' when none.
		tddAllowJSON string
	)
	// LEFT JOIN workspaces: the overlay's project.json is a repo-hint source, and a
	// project with no workspace mapped must still load (the join is advisory).
	err := s.DB.QueryRow(`
		SELECT e.workspace_task_id, e.seq, e.name, e.doc_path, e.depends_on, e.run_state,
		       e.run_branch, e.repo, e.verify_mode, e.doc_model, p.path, p.slug, w.root_path,
		       e.run_start_point, e.run_error, e.run_ended_at, e.run_blocked_fingerprint,
		       COALESCE(e.landing_state, ''), COALESCE(e.review_mode, 'off'),
		       COALESCE(e.tdd_mode, 'off'), COALESCE(e.tdd_allow, '[]')
		  FROM epic_phases e
		  JOIN tasks t ON t.id = e.workspace_task_id
		  JOIN projects p ON p.id = t.project_id
		  LEFT JOIN workspaces w ON w.project_id = p.id
		 WHERE e.id = ?`, phaseID).Scan(
		&info.WorkspaceTaskID, &info.Seq, &info.Name, &info.DocPath, &depsJSON,
		&info.RunState, &runBranch, &repo, &info.VerifyMode, &docModel, &path, &info.ProjectSlug, &wsRoot,
		&startPoint, &runError, &endedAt, &fingerprint, &info.LandingState, &info.ReviewMode,
		&info.TDDMode, &tddAllowJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return info, ErrPhaseNotFound
	}
	if err != nil {
		return info, err
	}
	info.ID = phaseID
	info.ProjectPath = path.String
	info.WorkspaceRoot = wsRoot.String
	info.Repo = repo.String
	info.DocModel = docModel.String
	info.RunBranch = runBranch.String
	info.RunStartPoint = startPoint.String
	info.RunError = runError.String
	info.RunEndedAt = endedAt.String
	info.RunBlockedFingerprint = fingerprint.String
	if err := json.Unmarshal([]byte(depsJSON), &info.DependsOn); err != nil {
		info.DependsOn = nil // garbage depends_on ⇒ no gate (same posture as epics.go decodeIntList)
	}
	if err := json.Unmarshal([]byte(tddAllowJSON), &info.TDDAllow); err != nil {
		// Same posture, and the conservative direction: an unreadable allow list
		// releases NOTHING, so a broken column cannot widen what a phase may edit.
		info.TDDAllow = nil
	}
	return info, nil
}

// unmetDeps returns the dependency seqs of info that are NOT yet satisfied. A
// dep seq is satisfied when a sibling phase row with that seq passes
// phasegate.DependencySatisfied: every checkbox a run can close is ticked
// (total>0, open [MANUAL] hand checks allowed — D-3) and its grade is not owed;
// or it is a legacy activated board task that is done/archived.
func (s *Service) unmetDeps(info phaseInfo) ([]int, error) {
	var unmet []int
	for _, dep := range info.DependsOn {
		ok, err := s.depSatisfied(info.WorkspaceTaskID, dep)
		if err != nil {
			return nil, err
		}
		if !ok {
			unmet = append(unmet, dep)
		}
	}
	return unmet, nil
}

// depSatisfied reports whether the sibling phase at seq is far enough along for
// a dependent to start on top of it. That is proven by TICKED ACCEPTANCE
// CRITERIA — every one a run can close, with only [MANUAL] hand checks allowed to
// stay open (D-3) — never by run_state: a headless run that
// exits 0 without ticking anything (failed precondition, refused work) is not a
// completed phase, and treating it as one let phases start on top of empty
// dependencies. Legacy activated board tasks still count via their column.
//
// The question itself is phasegate.DependencySatisfied's, not this function's —
// Check's verification and review rules, the same gate the Plans page and the
// diagnosis modal go through, so a dependency
// cannot read as satisfied here while reading as unverified there. Concretely: a
// phase that ASKED to be graded and carries no verdict (the verifier never
// started; the store holds such rows) no longer unblocks its dependents. A phase
// that never opted into verification is unaffected.
func (s *Service) depSatisfied(taskID int64, seq int) (bool, error) {
	rows, err := s.DB.Query(`
		SELECT e.checkboxes_done, e.checkboxes_total, COALESCE(e.criteria_manual_open, 0),
		       COALESCE(e.verify_mode,''), COALESCE(e.verify_verdict,''),
		       COALESCE(e.completion_report,''), e.run_started_at IS NOT NULL,
		       COALESCE(bt.board_column,''), bt.archived_at IS NOT NULL,
		       EXISTS (SELECT 1 FROM retro_lessons l
		                 JOIN task_retros r ON r.id = l.retro_id
		                WHERE r.task_id = e.workspace_task_id),
		       `+phasegate.ReviewHoldSQL+`, e.legacy_review, `+phasegate.ReviewDecisionSQL+`,
		       `+phasegate.SkipReleasedSQL+`,
		       COALESCE(e.tdd_mode, 'off'), COALESCE(e.tdd_verdict, ''), `+phasegate.TDDDecisionSQL+`,
		       e.verify_accepted_at IS NOT NULL
		  FROM epic_phases e
		  LEFT JOIN tasks bt ON bt.id = e.activated_board_task_id
		 WHERE e.workspace_task_id = ? AND e.seq = ?`, taskID, seq)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			boardCol            string
			verifyMode, verdict string
			report              string
			done, total         int
			manualOpen          int
			dispatched          bool
			archived, lesson    bool
			reviewHold          string
			legacyReview        bool
			reviewDecision      string
			skipReleased        bool
			tddMode, tddVerdict string
			tddDecision         string
			verifyAccepted      bool
		)
		if err := rows.Scan(&done, &total, &manualOpen, &verifyMode, &verdict, &report, &dispatched,
			&boardCol, &archived, &lesson, &reviewHold, &legacyReview, &reviewDecision, &skipReleased,
			&tddMode, &tddVerdict, &tddDecision, &verifyAccepted); err != nil {
			return false, err
		}
		// ClosureRequired is deliberately FALSE here, and this is the one place
		// the two halves of the gate are scoped differently.
		//
		// The closure conditions (a written Completion Report, a recorded lesson)
		// gate what is RECORDED as complete — the dashboard, the plan's status.
		// They must not gate what may START. A dependency whose work landed and was
		// verified is technically finished; refusing to open the next phase because
		// its predecessor's paperwork is unwritten stalls the DAG for a
		// documentation reason, which is precisely the deadlock this plan warns
		// against. Verification is different and does gate here: building on top of
		// work nobody could confirm is a technical risk, not a bookkeeping one.
		//
		// report and lesson are still SELECTed above so this decision is visible
		// beside the data it declines to use, rather than hidden as an absent column.
		_, _ = report, lesson
		openDecision, accepted := phasegate.ParseReviewDecision(reviewDecision)
		tddOpen, tddAccepted := phasegate.ParseTDDDecision(tddDecision)
		// D-3: the dependency's open [MANUAL] hand checks do not hold this
		// phase back; an open [LAND] still does (DependencySatisfied).
		satisfied := phasegate.DependencySatisfied(phasegate.Input{
			CriteriaDone:  done,
			CriteriaTotal: total,
			ManualOpen:    manualOpen,
			// D-5: a skipped dependency whose dependents were released.
			SkipReleased:    skipReleased,
			VerifyMode:      verifyMode,
			VerifyVerdict:   verdict,
			VerifyAccepted:  verifyAccepted,
			Dispatched:      dispatched,
			LegacyDone:      boardCol == "done" || archived,
			ClosureRequired: false,
			// An incomplete review is unconfirmed work, like a missing verdict:
			// it gates what may start on top of it.
			ReviewHold:         reviewHold,
			ReviewAccepted:     accepted,
			ReviewDecisionOpen: openDecision,
			LegacyReview:       legacyReview,
			// The test-first check gates what may start on top of the phase for the
			// same reason a missing verdict does: a claim nobody could confirm.
			TDDMode:         tddMode,
			TDDVerdict:      tddVerdict,
			TDDAccepted:     tddAccepted,
			TDDDecisionOpen: tddOpen,
		})
		if satisfied {
			return true, nil
		}
	}
	return false, rows.Err()
}
