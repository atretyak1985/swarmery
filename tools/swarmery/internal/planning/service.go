// Package planning implements Planning Mode (fusion phase 8): "idea → structured
// plan". POST /api/projects/{id}/planning spawns a headless `claude -p
// --session-id <uuid>` planner run in the project's directory; it asks
// clarifying questions as reply text (the phase-8 spike proved AskUserQuestion
// does NOT fire the permission hook under `-p`), the user answers via the
// existing session-resume chat, and the run writes a plan into the private
// workspace which wsingest surfaces as a workspace task row the user can
// "activate" into board tasks.
//
// No new tables (phase-8 spec): the run IS a normal session (ingested normally),
// so single-flight state lives in-memory — a map[projectID]run keyed by project,
// guarded by one mutex, exactly the idiom of api/session_message.go's msgInFlight.
// A daemon restart clears in-flight planning (the orphaned claude process has
// either finished writing its plan or the user re-triggers). The pre-generated
// session uuid is reconciled to the ingested sessions row lazily (SessionID in
// the status snapshot), mirroring dispatch's dispatch_session_uuid → session_id.
package planning

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planrev"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

// Sentinel errors mapped to HTTP statuses by the api layer.
var (
	// ErrActive: a planner run is already in flight for this project (409).
	ErrActive = errors.New("a planning run is already active for this project")
	// ErrProjectNotFound: no project row for the given id (404).
	ErrProjectNotFound = errors.New("project not found")
	// ErrNoPath: the project has no filesystem path to run the planner in (409).
	ErrNoPath = errors.New("project has no known path to plan in")
	// ErrTaskNotFound: no workspace task row for the given id (404).
	ErrTaskNotFound = errors.New("workspace task not found")
	// ErrNoPlan: the task has no plan artifact — nothing to revise (409).
	ErrNoPlan = errors.New("task has no plan directory")
	// ErrPlanBusy: a phase of the plan (or the whole-plan run) is running —
	// revising mid-run would race the executor's own doc edits (409).
	ErrPlanBusy = errors.New("plan has a running phase or an active plan run")
	// ErrRevisionOpen: the plan already has a staged revision awaiting a
	// decision — one open revision per plan (409).
	ErrRevisionOpen = errors.New("a staged revision is already open for this plan")
	// ErrNoPlansHome: the project keeps no plans of its own — its root is not a
	// git repository and its .claude/project.json names no (valid) plansRepo —
	// so a new plan has no specs/ to go into (409 plans-home-missing). The
	// wrapped message names the setting.
	ErrNoPlansHome = errors.New("project has no plans home")
)

// run is one in-flight planner: its cancel (aborts the child claude), start
// time (drives the live "planning… (Ns)" indicator), and the pre-generated
// session uuid (the explicit task↔session link, reconciled lazily on read).
type run struct {
	cancel    context.CancelFunc
	startedAt time.Time
	uuid      string
}

// Service owns the planner-run lifecycle: single-flight admission, spawn, and
// the status snapshot. Notify (wired to api.publishSessionUpdated) is emitted at
// the run's edges so an open Planning page flips its Start button live — reusing
// the FROZEN session_updated frame, no new WS type.
type Service struct {
	DB   *sql.DB
	Run  Runner
	UUID func() string    // session-uuid generator (test seam; default runcore.NewUUID)
	now  func() time.Time // clock (test seam; default time.Now)
	Go   func(func())     // async-spawn seam (nil ⇒ real `go`)
	// Notify emits a session_updated for a project's in-flight change. The api
	// layer has no session id at spawn time (the row is minted later by ingest),
	// so this is keyed by PROJECT id; the api adapter republishes the project's
	// sessions. nil ⇒ no live nudge (guarded).
	Notify func(projectID int64)
	// ResumeInFlight reports whether the api layer is running a `claude -r`
	// resume for a session uuid — the second half of processAlive (the wizard's
	// raw-fallback parse and stale reconcile must not fire mid-resume). Wired by
	// api.AttachPlanning; nil ⇒ no resume tracking (bare unit tests).
	ResumeInFlight func(sessionUUID string) bool
	// FindRun locates a planner process by session uuid — the third liveness
	// source in processAlive, which is what makes a planner that outlived a daemon
	// restart still read as alive. nil ⇒ a ps scan (procfind). Test seam.
	FindRun func(sessionUUID string) (int, bool)
	// ScratchRoot is where revise sessions stage proposed plan files (one
	// subdir per session uuid). Wired by cmd/swarmery to <db dir>/revisions;
	// "" falls back to the OS temp dir (bare unit tests).
	ScratchRoot string
	// WorkspaceRoot is the workspace tree the SCANNER walks, handed to the
	// planner in its prompt so it writes the plan where wsingest will find it
	// instead of inferring a root from documentation. Wired by cmd/swarmery to
	// the same value wsingest gets (mirrors dispatch.Service.WorkspaceRoot); ""
	// leaves the prompt's placeholder in place.
	WorkspaceRoot string
	// Requests sizes a planner session from the live resource settings
	// (poolcfg.Snapshot.Request). Planning stays OUTSIDE the resource pool (D-1,
	// three-engines-inherit): its admission is still the per-project single
	// flight above and nothing else, and the session is told the "planning"
	// profile's budget through an unpooled grant. nil keeps the landed per-spawn
	// budget (bare unit tests).
	Requests func(kind string, override *runcore.Share) runcore.Request
	// Slots lists a running planner under the pool's unpooled sessions
	// (runcore.Slots.TrackUnpooled). nil lists nothing.
	Slots *runcore.Slots

	mu     sync.Mutex
	active map[int64]run // projectID → in-flight planner
	// triggers remembers the epic_phases.id a revise session was started FROM
	// (a phase-diagnosis "Revise plan" action), keyed by session uuid, so Stage
	// can stamp origin=phase_diagnosis + trigger_phase_id on the revision row.
	// In-memory only: a daemon restart mid-interview degrades the origin to
	// operator_revise, which is honest — nobody can prove the trigger anymore.
	triggers map[string]int64
	// reservations holds the plan number each plan-mode wizard was told to use,
	// keyed by session uuid, so two wizards started back to back never get the
	// same number before either has written its dir. A reservation is dropped
	// once its wizard is done, failed or cancelled (pruneReservations). In
	// memory only: after a daemon restart the wizard holds none, and
	// planDirAccepted falls back to the shape checks.
	reservations map[string]reservation
	// Fetch refreshes the remote refs of a plans repository before a number is
	// issued (best-effort; nil ⇒ fetchOrigin). Test seam.
	Fetch func(repoRoot string)
	// StageClosed is told about every stage of a staged wizard the planner
	// closed for review. It is called outside any transaction and only by the
	// writer whose compare-and-set moved the row to awaiting_review, so a
	// re-read transcript or a close that lost to a cancel reports nothing.
	// cmd/swarmery wires it (through api.AttachPlanCritic) to start the plan
	// critic; nil does nothing.
	StageClosed func(StageClose)
}

// StageClose is one stage a staged wizard's planner closed for review.
type StageClose struct {
	WizardID  int64  // planning_sessions.id
	ProjectID int64  // planning_sessions.project_id
	Stage     Stage  // the stage that closed
	PlanDir   string // the plan dir the closing reply named
}

// reservation is the specs/ dir and number a plan-mode wizard writes into.
type reservation struct {
	projectID int64
	specsDir  string
	number    int
}

// NewService builds a planning service. The caller wires DB + Run (ClaudeRunner);
// UUID/now/Go default to production impls.
func NewService(db *sql.DB, r Runner) *Service {
	return &Service{
		DB:     db,
		Run:    r,
		UUID:   runcore.NewUUID,
		now:    time.Now,
		active: make(map[int64]run),
	}
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Service) spawn(fn func()) {
	wrapped := func() {
		// A panic in a planner goroutine must never take the daemon down —
		// recover + log (mirrors dispatch.spawn).
		defer func() {
			if r := recover(); r != nil {
				log.Printf("error: planning: goroutine panic recovered: %v", r)
			}
		}()
		fn()
	}
	if s.Go != nil {
		s.Go(wrapped)
		return
	}
	go wrapped()
}

func (s *Service) notify(projectID int64) {
	if s.Notify != nil {
		s.Notify(projectID)
	}
}

// Status is one project's planner state (GET /api/projects/{id}/planning).
type Status struct {
	Active bool `json:"active"`
	// SessionUUID is the pre-generated planner session uuid (present while
	// active), so the page can link to /sessions/{uuid} and match the
	// transcript even before the numeric row is minted.
	SessionUUID string `json:"sessionUuid"`
	// SessionID is the numeric sessions row id once the transcript/hook has
	// minted it (null until then) — the page filters approvals + reads turns by
	// it. Resolved lazily from session_uuid, mirroring dispatch's link.
	SessionID *int64 `json:"sessionId"`
	// StartedAt is the RFC3339 start of the in-flight run, for a live timer.
	StartedAt *string `json:"startedAt"`
}

// Start admits a planner run for a project: single-flight (ErrActive when one is
// already in flight), project + path validation, then spawns the headless run
// and returns the pre-generated session uuid so the caller answers 202
// immediately. The run's own goroutine owns exit handling and slot release.
//
// model is the operator's choice (a Models short name or full ID; "" = the
// default). It is resolved BEFORE the slot is taken and stored on the wizard
// row, so the resume turns run on the same model as the first one.
//
// effort is the same decision about depth ("" = the default, resolved through
// SWARMERY_PLANNING_EFFORT to DefaultEffort). Stored resolved for the same
// reason as model, and with one extra edge: the caller's "" must never reach
// --effort as omission, because an unpinned claude run thinks at xhigh.
func (s *Service) Start(projectID int64, idea, model, effort string) (sessionUUID string, err error) {
	modelID, err := ResolveModel(model)
	if err != nil {
		return "", err
	}
	effortID, err := ResolveEffort(effort)
	if err != nil {
		return "", err
	}
	// Validate the project + resolve its path BEFORE taking a slot (a phantom
	// project or a pathless one is a clean client error, not a wedged slot).
	var path sql.NullString
	qerr := s.DB.QueryRow(`SELECT path FROM projects WHERE id = ?`, projectID).Scan(&path)
	if errors.Is(qerr, sql.ErrNoRows) {
		return "", ErrProjectNotFound
	}
	if qerr != nil {
		return "", qerr
	}
	if !path.Valid || path.String == "" {
		return "", ErrNoPath
	}
	// A new plan goes into the project's specs/: a root on this disk with no
	// plans home, or a broken plansRepo, is refused here — for every caller —
	// before a slot is taken. Only a root that is not on this disk keeps the
	// workspace prompt (no planner can run there; the spawn says so itself).
	home, hasHome, err := plansHome(path.String)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	if _, busy := s.active[projectID]; busy {
		s.mu.Unlock()
		return "", ErrActive
	}
	uuid := s.UUID()
	ctx, cancel := context.WithCancel(context.Background())
	s.active[projectID] = run{cancel: cancel, startedAt: s.clock(), uuid: uuid}
	s.mu.Unlock()

	// The plan's number, issued before the wizard row exists so a failure
	// leaves nothing behind but the released slot.
	var number int
	if hasHome {
		if number, err = s.reserveNumber(uuid, projectID, home); err != nil {
			cancel()
			s.mu.Lock()
			delete(s.active, projectID)
			s.mu.Unlock()
			return "", err
		}
	}

	// Durable wizard row (phase 2). Supersede any still-open previous wizard
	// first — the newest row IS the project's wizard (newestWizard), so leaving
	// an old awaiting_answer row open would resurrect it once this run ends.
	now := s.ts()
	if s.markCancelled(projectID) {
		log.Printf("planning: project=%d superseded an open wizard", projectID)
	}
	// mode='plan' explicitly, never via the column default — the two modes must
	// be distinguishable in the row itself, not by which code path inserted it.
	if _, err := s.DB.Exec(
		`INSERT INTO planning_sessions(project_id, session_uuid, status, idea, mode, model, effort, created_at, updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?)`,
		projectID, uuid, StatusGenerating, idea, ModePlan, modelID, effortID, now, now); err != nil {
		// Non-fatal: the run still executes; the wizard just has no durable row
		// (OnSessionTurns will no-op on the uuid miss).
		log.Printf("error: planning: insert wizard row project=%d uuid=%s: %v", projectID, uuid, err)
	}

	log.Printf("planning: start project=%d uuid=%s cwd=%q model=%s effort=%s (%d chars idea)", projectID, uuid, path.String, modelID, effortID, len(idea))
	s.notify(projectID) // active=true → page shows the run

	// The project facts the prompt adapts to: whether a `**TDD:** on` would be
	// checked at all, the `quality.level` the planner proposes against, and
	// whether PROCEED will run the staged wizard (read now; Proceed reads the
	// setting again, and the staged PHASE B covers a flip in between).
	projectJSON := filepath.Join(path.String, ".claude", "project.json")
	promptOpts := PromptOptions{TDDSuites: len(tddcheck.Suites(projectJSON)) > 0, Stages: StagesEnabled()}
	promptOpts.Quality, promptOpts.QualitySet = quality.ProjectLevel(projectJSON)
	if hasHome {
		promptOpts.SpecsDir, promptOpts.Number = home.SpecsDir, number
		promptOpts.Today = s.clock().Format("2006-01-02")
	}
	spec := RunSpec{Prompt: BuildPromptWith(idea, s.WorkspaceRoot, promptOpts), SessionUUID: uuid, Cwd: path.String, Model: modelID, Effort: effortID,
		WritableDirs: s.planWritable(uuid)}
	s.spawn(func() { s.runAndHandle(ctx, cancel, projectID, spec) })
	return uuid, nil
}

// plansHome resolves where a new plan of the project goes. A project root that
// is on disk but has no plans home is ErrNoPlansHome — a new plan goes into
// specs/, so there is nowhere to put it. A root that is not on this disk at all
// is no error (hasHome=false): no planner can run there either, and the spawn
// reports that itself.
func plansHome(projectPath string) (home planhome.Home, hasHome bool, err error) {
	h, err := planhome.Resolve(projectPath)
	switch {
	case err == nil:
		return h, true, nil
	case errors.Is(err, planhome.ErrNoHome):
		if _, statErr := os.Stat(projectPath); statErr != nil {
			return planhome.Home{}, false, nil
		}
		return planhome.Home{}, false, fmt.Errorf("%w: the project root is not a git repository and its .claude/project.json names no plansRepo — set plansRepo to the repository, relative to the project root, whose specs/ keeps the plans", ErrNoPlansHome)
	default:
		return planhome.Home{}, false, fmt.Errorf("%w: %v", ErrNoPlansHome, err)
	}
}

// fetchTimeout bounds the refresh before a number is issued: an unreachable
// remote must not hold the operator's Start for long.
const fetchTimeout = 5 * time.Second

// fetchOrigin refreshes origin's refs in repoRoot so NextNumber sees plans
// merged or pushed elsewhere. Best-effort: a failure (offline, no remote) is
// logged and numbering goes on from the refs already there.
func fetchOrigin(repoRoot string) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "fetch", "--quiet", "origin")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("planning: fetch origin in %s before numbering: %v %s (numbering from the refs already there)",
			repoRoot, err, strings.TrimSpace(string(out)))
	}
}

// reserveNumber issues the plan number for session uuid in home: one past the
// largest taken anywhere planhome.NextNumber looks and past every number still
// reserved in the same specs/ dir by a wizard that is not finished yet. The
// project's own earlier wizards hold nothing any more: Start supersedes them.
func (s *Service) reserveNumber(uuid string, projectID int64, home planhome.Home) (int, error) {
	fetch := s.Fetch
	if fetch == nil {
		fetch = fetchOrigin
	}
	fetch(home.RepoRoot)
	n, err := planhome.NextNumber(home)
	if err != nil {
		return 0, err
	}
	s.pruneReservations()

	s.mu.Lock()
	defer s.mu.Unlock()
	for id, r := range s.reservations {
		if r.projectID == projectID {
			delete(s.reservations, id)
			continue
		}
		if samePath(r.specsDir, home.SpecsDir) && r.number >= n {
			n = r.number + 1
		}
	}
	if s.reservations == nil {
		s.reservations = make(map[string]reservation)
	}
	s.reservations[uuid] = reservation{projectID: projectID, specsDir: home.SpecsDir, number: n}
	return n, nil
}

// pruneReservations drops the reservations of wizards that are done, failed
// or cancelled: their number is either on disk now or free again. A wizard
// whose row cannot be read keeps its reservation (a lost row only wastes a
// number; a dropped live one could hand the number out twice).
func (s *Service) pruneReservations() {
	s.mu.Lock()
	uuids := make([]string, 0, len(s.reservations))
	for uuid := range s.reservations {
		uuids = append(uuids, uuid)
	}
	s.mu.Unlock()

	var finished []string
	for _, uuid := range uuids {
		var status string
		if err := s.DB.QueryRow(`SELECT status FROM planning_sessions WHERE session_uuid = ?`, uuid).Scan(&status); err != nil {
			continue
		}
		switch status {
		case StatusDone, StatusFailed, StatusCancelled:
			finished = append(finished, uuid)
		}
	}
	if len(finished) == 0 {
		return
	}
	s.mu.Lock()
	for _, uuid := range finished {
		delete(s.reservations, uuid)
	}
	s.mu.Unlock()
}

// reservationOf returns the reservation of session uuid, if it holds one.
func (s *Service) reservationOf(uuid string) (reservation, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.reservations[uuid]
	return r, ok
}

// sessionSpecsDir is the specs/ dir of the plans home of the project behind a
// wizard, "" when the wizard or its project is unknown or the project has no
// plans home.
func (s *Service) sessionSpecsDir(uuid string) string {
	var path sql.NullString
	err := s.DB.QueryRow(`
		SELECT p.path FROM planning_sessions ps JOIN projects p ON p.id = ps.project_id
		 WHERE ps.session_uuid = ?`, uuid).Scan(&path)
	if err != nil || !path.Valid || path.String == "" {
		return ""
	}
	h, err := planhome.Resolve(path.String)
	if err != nil {
		return ""
	}
	return h.SpecsDir
}

// planWritable is what a PLAN-mode run may write under. A wizard holding a
// reservation writes its project's specs/ — the whole dir, because the slug,
// and so the plan's own dir, is the planner's to pick (the prompt confines it
// to its NNN-slug, planDirAccepted refuses any other dir and git status shows
// a stray write). A wizard holding none (started before plans moved into
// specs/, or after a daemon restart) gets its project's specs/ when there is
// one plus the workspace root this daemon scans. Nothing configured → nothing:
// a missing root must not widen the planner to the whole disk.
func (s *Service) planWritable(uuid string) []string {
	if r, ok := s.reservationOf(uuid); ok {
		return []string{r.specsDir}
	}
	var dirs []string
	if specs := s.sessionSpecsDir(uuid); specs != "" {
		dirs = append(dirs, specs)
	}
	if root := strings.TrimSpace(s.WorkspaceRoot); root != "" {
		dirs = append(dirs, root)
	}
	return dirs
}

// WritableDirs is the writable set of the wizard behind sessionUUID, for a
// resume of it: the PROCEED turn that writes the plan (or stages the revision)
// is a resume, so it must carry the same Edit rules as the first turn.
// plan-mode → planWritable; revise-mode → its scratch dir; an unknown uuid →
// none.
func (s *Service) WritableDirs(sessionUUID string) []string {
	var mode string
	err := s.DB.QueryRow(`SELECT mode FROM planning_sessions WHERE session_uuid = ?`, sessionUUID).Scan(&mode)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("error: planning: read mode uuid=%s: %v", sessionUUID, err)
		}
		return nil
	}
	if mode == ModeRevise {
		return []string{filepath.Join(s.scratchRoot(), sessionUUID)}
	}
	return s.planWritable(sessionUUID)
}

// scratchRoot resolves the staging root for revise sessions.
func (s *Service) scratchRoot() string {
	if s.ScratchRoot != "" {
		return s.ScratchRoot
	}
	return filepath.Join(os.TempDir(), "swarmery-revisions")
}

// StartRevise admits a revise-mode wizard for an existing plan: the SAME
// interview loop as Start, but seeded with the plan being revised plus the
// evidence of what its phases achieved, and ending in a staged revision
// (REVISION STAGED: sentinel → Stage) instead of a new plan dir. Nothing under
// the plan dir is written by this path — Apply is a later, separate decision.
//
// triggerPhaseID is the epic_phases.id of the diagnosis that prompted the
// revision (nil for a plain operator "Revise" action); it selects the staged
// revision's origin.
func (s *Service) StartRevise(taskID int64, reason string, triggerPhaseID *int64) (sessionUUID string, err error) {
	// Resolve the workspace task → project id/path + title. Same resolution the
	// api layer's epic endpoints perform; duplicated here (with the join pulled
	// in) because planning must not import internal/api.
	var (
		projectID int64
		projPath  sql.NullString
		title     string
	)
	qerr := s.DB.QueryRow(`
		SELECT t.project_id, p.path, t.title
		  FROM tasks t JOIN projects p ON p.id = t.project_id
		 WHERE t.id = ? AND t.source = 'workspace'`, taskID).
		Scan(&projectID, &projPath, &title)
	if errors.Is(qerr, sql.ErrNoRows) {
		return "", ErrTaskNotFound
	}
	if qerr != nil {
		return "", qerr
	}
	if !projPath.Valid || projPath.String == "" {
		return "", ErrNoPath
	}

	// Plan dir from the task's plan artifact — the exact SELECT of
	// api.Handler.resolveEpicDirs (do not drift: both must resolve the same dir).
	var planDir string
	qerr = s.DB.QueryRow(
		`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`,
		taskID).Scan(&planDir)
	if errors.Is(qerr, sql.ErrNoRows) {
		return "", ErrNoPlan
	}
	if qerr != nil {
		return "", qerr
	}

	// Refuse while the plan is executing: a phase run edits its own phase doc,
	// and a whole-plan run edits all of them — a revision staged against those
	// moving bytes would be stale before the operator could read it.
	var busy int
	if err := s.DB.QueryRow(`
		SELECT (SELECT COUNT(*) FROM epic_phases WHERE workspace_task_id = ? AND run_state = 'running')
		     + (SELECT COUNT(*) FROM plan_runs   WHERE workspace_task_id = ? AND run_state = 'running')`,
		taskID, taskID).Scan(&busy); err != nil {
		return "", err
	}
	if busy > 0 {
		return "", ErrPlanBusy
	}

	// One open revision per plan — a second staged proposal over the same base
	// would make Apply's base_hash checks meaningless.
	if rev, err := planrev.LatestStaged(s.DB, taskID); err != nil {
		return "", err
	} else if rev != nil {
		return "", ErrRevisionOpen
	}

	evidence, doneDocs, err := BuildEvidence(s.DB, taskID)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	if _, busyRun := s.active[projectID]; busyRun {
		s.mu.Unlock()
		return "", ErrActive
	}
	uuid := s.UUID()
	ctx, cancel := context.WithCancel(context.Background())
	s.active[projectID] = run{cancel: cancel, startedAt: s.clock(), uuid: uuid}
	if triggerPhaseID != nil {
		if s.triggers == nil {
			s.triggers = make(map[string]int64)
		}
		s.triggers[uuid] = *triggerPhaseID
	}
	s.mu.Unlock()

	release := func() {
		cancel()
		s.mu.Lock()
		delete(s.active, projectID)
		delete(s.triggers, uuid)
		s.mu.Unlock()
	}

	scratchDir := filepath.Join(s.scratchRoot(), uuid)
	if err := os.MkdirAll(scratchDir, 0o755); err != nil {
		release()
		return "", err
	}

	// Durable wizard row: mode='revise' + the task link. idea = the operator's
	// reason, so the existing history UI has something meaningful to show.
	now := s.ts()
	if s.markCancelled(projectID) {
		log.Printf("planning: project=%d superseded an open wizard (revise)", projectID)
	}
	// A revise has no picker of its own, so it takes the resolved default rather
	// than a literal — stamping "" here would make every resume of a revise fall
	// through to the resume site's generic depth instead of the planner's.
	// ResolveEffort("") cannot fail: the empty choice IS the default rung.
	reviseEffort, _ := ResolveEffort("")
	if _, err := s.DB.Exec(
		`INSERT INTO planning_sessions(project_id, session_uuid, status, idea, mode, revise_task_id, model, effort, created_at, updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?)`,
		projectID, uuid, StatusGenerating, reason, ModeRevise, taskID, DefaultModel, reviseEffort, now, now); err != nil {
		// Non-fatal, mirroring Start: the run still executes; OnSessionTurns
		// no-ops on the uuid miss and no revision can be staged for it.
		log.Printf("error: planning: insert revise wizard row task=%d uuid=%s: %v", taskID, uuid, err)
	}

	// Seed: the full current plan (README + every phase doc) travels in the
	// prompt so the agent starts from what IS, not from a re-read that could
	// race a concurrent edit.
	readme, _ := os.ReadFile(filepath.Join(planDir, "README.md")) // "" when absent
	prompt := BuildRevisePrompt(ReviseInput{
		Reason:     reason,
		PlanDir:    planDir,
		ScratchDir: scratchDir,
		PlanTitle:  title,
		Evidence:   evidence,
		DoneDocs:   doneDocs,
		Readme:     string(readme),
		Docs:       readSeedDocs(planDir),
	})

	log.Printf("planning: start revise task=%d project=%d uuid=%s plan=%q scratch=%q",
		taskID, projectID, uuid, planDir, scratchDir)
	s.notify(projectID)

	// The revise run stages into its scratch dir and writes nothing else — the
	// plan dir included (Apply is a later, separate decision).
	spec := RunSpec{Prompt: prompt, SessionUUID: uuid, Cwd: projPath.String, Model: DefaultModel, Effort: reviseEffort,
		WritableDirs: []string{scratchDir}}
	s.spawn(func() { s.runAndHandle(ctx, cancel, projectID, spec) })
	return uuid, nil
}

// Model returns the full model ID a wizard's resume turns must run on: the ID
// stamped on its planning_sessions row, or DefaultModel when the row predates
// the column or does not exist. Never "" — an empty --model would let a resume
// inherit the account default the first turn was pinned away from.
func (s *Service) Model(sessionUUID string) string {
	var model sql.NullString
	err := s.DB.QueryRow(`SELECT model FROM planning_sessions WHERE session_uuid = ?`, sessionUUID).Scan(&model)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("error: planning: read model uuid=%s: %v", sessionUUID, err)
	}
	if model.Valid && model.String != "" {
		return model.String
	}
	return DefaultModel
}

// Effort returns the reasoning depth a wizard's resume turns must run at: the
// rung stamped on its planning_sessions row, or the resolved planner default
// when the row predates the column (0076) or does not exist.
//
// Never "". That is the whole point of the function rather than a raw column
// read: "" reaches the spawn as NO --effort, and an unpinned claude run thinks
// at xhigh — the deepest, most expensive setting. A legacy row must therefore
// land on the planner's ladder (SWARMERY_PLANNING_EFFORT, then DefaultEffort),
// not on omission.
func (s *Service) Effort(sessionUUID string) string {
	var effort sql.NullString
	err := s.DB.QueryRow(`SELECT effort FROM planning_sessions WHERE session_uuid = ?`, sessionUUID).Scan(&effort)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("error: planning: read effort uuid=%s: %v", sessionUUID, err)
	}
	// Re-resolved rather than returned raw: a value written by an older build
	// (or hand-edited) must still be validated before it can reach the CLI, and
	// an unknown one degrades to the ladder instead of killing the spawn.
	resolved, rerr := ResolveEffort(effort.String)
	if rerr != nil {
		log.Printf("error: planning: stored effort uuid=%s: %v", sessionUUID, rerr)
		resolved, _ = ResolveEffort("")
	}
	return resolved
}

// readSeedDocs loads every phase/step doc of the plan dir (sorted, README
// excluded) for the revise prompt seed. Best-effort: an unreadable doc is
// skipped — the evidence table still names it.
func readSeedDocs(planDir string) []SeedDoc {
	var docs []SeedDoc
	for _, name := range listPlanDocNames(planDir) {
		b, err := os.ReadFile(filepath.Join(planDir, name))
		if err != nil {
			continue
		}
		docs = append(docs, SeedDoc{Name: name, Content: string(b)})
	}
	return docs
}

// runAndHandle executes the planner run to completion and always releases the
// slot. The transcript is the source of truth for the resulting turns/plan
// (ingested independently); here we only log the outcome and re-emit the frozen
// session_updated at the run's edges.
func (s *Service) runAndHandle(ctx context.Context, cancel context.CancelFunc, projectID int64, spec RunSpec) {
	// The session budget, built at the spawn (both a plan run and a revise run
	// pass through here) and listed under the pool's unpooled sessions until the
	// process has exited — whichever way it exits.
	grant, untrack := s.runGrant(projectID, spec.SessionUUID)
	spec.Grant = grant
	defer untrack()
	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.active, projectID)
		s.mu.Unlock()
		s.notify(projectID) // active=false → page re-enables Start
		// Settle pass (phase 2): ingest may have tailed the final transcript
		// lines BEFORE the process exited, in which case the raw-fallback path
		// was still gated on processAlive and no further bus notification will
		// arrive — re-run the parse now that the slot is released. Idempotent
		// (question turns / terminal states no-op).
		s.OnSessionTurns(spec.SessionUUID)
	}()

	run, err := s.Run.Start(ctx, spec)
	if err != nil {
		log.Printf("error: planning: run project=%d uuid=%s could not start: %v", projectID, spec.SessionUUID, err)
		s.markFailed(spec.SessionUUID)
		return
	}
	switch {
	case run.TimedOut:
		log.Printf("warning: planning: run project=%d uuid=%s timed out", projectID, spec.SessionUUID)
		s.markFailed(spec.SessionUUID) // guarded on 'generating' — never clobbers cancelled
	case run.ExitCode != 0:
		log.Printf("warning: planning: run project=%d uuid=%s exited %d: %s", projectID, spec.SessionUUID, run.ExitCode, run.Stderr)
		s.markFailed(spec.SessionUUID)
	default:
		log.Printf("planning: run project=%d uuid=%s completed in %s", projectID, spec.SessionUUID, run.Duration)
	}
}

// unpooledKey names a project's planner in the pool's unpooled list.
func unpooledKey(projectID int64) string {
	return "planning:" + strconv.FormatInt(projectID, 10)
}

// runGrant is a planner session's unpooled grant ("planning" profile, nothing
// reserved) and the untrack that ends its listing. (nil, a no-op) without the
// Requests seam: grant-less, the landed per-spawn budget, unlisted.
func (s *Service) runGrant(projectID int64, uuid string) (*runcore.Grant, func()) {
	if s.Requests == nil {
		return nil, func() {}
	}
	req := s.Requests(poolcfg.KindPlanning, nil)
	req.Key, req.UUID = unpooledKey(projectID), uuid
	g := runcore.UnpooledGrant(req)
	if s.Slots == nil {
		return &g, func() {}
	}
	return &g, s.Slots.TrackUnpooled(g)
}

// Cancel aborts the project's wizard: stamps every open planning_sessions row
// cancelled AND kills an in-flight child claude if one is running. Returns
// whether anything was cancelled (a process or an open row — an awaiting
// wizard with no live process is still dismissible). The stamp happens BEFORE
// the kill so runAndHandle's markFailed (guarded on status='generating')
// cannot race the cancellation into 'failed'.
func (s *Service) Cancel(projectID int64) bool {
	stamped := s.markCancelled(projectID)
	s.mu.Lock()
	r, ok := s.active[projectID]
	s.mu.Unlock()
	if ok {
		r.cancel()
	}
	if stamped {
		s.notify(projectID)
	}
	return ok || stamped
}

// Snapshot builds the status for a project: active flag, the pre-generated uuid,
// the numeric session id (resolved lazily from the uuid once ingest/the hook
// mints the row), and the start time.
func (s *Service) Snapshot(projectID int64) Status {
	s.mu.Lock()
	r, active := s.active[projectID]
	s.mu.Unlock()
	if !active {
		return Status{Active: false}
	}
	st := Status{Active: true, SessionUUID: r.uuid}
	started := r.startedAt.UTC().Format(time.RFC3339)
	st.StartedAt = &started
	// Lazily reconcile the numeric session id (the row is minted by ingest / the
	// permission hook after spawn). A miss just leaves SessionID nil — the page
	// falls back to the uuid until it resolves, same as dispatch's link.
	var sid int64
	if err := s.DB.QueryRow(`SELECT id FROM sessions WHERE session_uuid = ?`, r.uuid).Scan(&sid); err == nil {
		st.SessionID = &sid
	} else if !errors.Is(err, sql.ErrNoRows) {
		log.Printf("error: planning: resolve session id for uuid %s: %v", r.uuid, err)
	}
	return st
}
