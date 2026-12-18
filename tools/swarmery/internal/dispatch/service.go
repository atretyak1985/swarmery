package dispatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/playbooks"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procwatch"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repopath"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskdir"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// tsFormat matches the millisecond-Z style the api package writes.
const tsFormat = "2006-01-02T15:04:05.000Z"

// WorktreeManager and Verifier are runcore's, re-exported here as ALIASES.
//
// Both were declared in this package because dispatch was the first engine to need
// them; phaserun and planrun then imported dispatch for nothing else, and verify
// satisfied a dispatch-declared interface. They now live in internal/runcore, which
// every engine already depends on, so those import edges are gone.
//
// Aliases rather than new names: `dispatch.WorktreeManager` appears in
// cmd/swarmery's wiring, in internal/api's reach-throughs and in several test
// stubs, and an alias keeps every one of them compiling against the same type
// instead of trading one coupling for a rename.
type (
	WorktreeManager = runcore.WorktreeManager
	Verifier        = runcore.Verifier
)

// Service owns the dispatch loop: candidate selection, admission gates, spawn,
// exit/sentinel handling, event-driven Poke + poll fallback, and startup heal.
type Service struct {
	DB     *sql.DB
	Cfg    Config
	Run    Runner
	Wt     WorktreeManager
	UUID   func() string      // session-uuid generator (test seam)
	now    func() time.Time   // clock (test seam)
	Go     func(func())       // async-spawn seam (nil ⇒ real `go`), mirrors improveGo
	Notify func(taskID int64) // emits task_updated (wired to api.publishTaskUpdated)
	// Verifier, when attached, is poked on a no-sentinel in_review landing so
	// auto-verification (fusion phase 6) grades the work while the worktree is
	// still live (before any terminal done/archived transition reclaims it via
	// RemoveWorktreeFor). nil ⇒ not attached (call is guarded); keeps dispatch
	// unit tests hermetic. The interface (Verifier, above) is declared in this
	// package and satisfied by *verify.Service, so verify imports dispatch's data
	// deps without dispatch importing verify — no import cycle.
	Verifier Verifier
	// Playbooks, when attached, resolves a task's execution recipe (fusion phase
	// 13): how many sequential stages to run in the task's single worktree and
	// which verify strictness to hand Phase 6. nil ⇒ every task runs the classic
	// single-stage flow (the `standard` recipe), so pre-playbook dispatch and all
	// existing dispatch unit tests are unchanged. Resolved per admission through
	// the candidate's project path (built-ins overlaid by project-local files).
	Playbooks *playbooks.Registry
	// FindRun locates the live process of a dispatched run by its session uuid
	// (adopt.go). nil ⇒ a ps scan. Test seam.
	FindRun func(sessionUUID string) (int, bool)
	// ProcAlive reports whether an adopted pid still exists. nil ⇒ signal-0 probe.
	ProcAlive func(pid int) bool
	// adoptPoll overrides runcore.AdoptPollInterval when > 0 (tests shrink it).
	adoptPoll time.Duration

	// WorkspaceRoot is the workspace tree a dispatched card materializes its
	// micro-plan into (wsingest.Root() — the daemon wires the same value both
	// packages use, so the writer and the scanner can never disagree about paths).
	// "" disables minting, as does SWARMERY_MICRO_PLANS=0: the run then proceeds
	// docless, exactly as it did before micro-plans existed.
	WorkspaceRoot string

	// Slots is the DAEMON-WIDE run registry and budget (internal/runcore): the
	// same-task single-flight gate, the input to MaxConcurrent, and — new — one
	// pool shared with phase and plan runs, so the three engines can no longer
	// each spawn up to their own cap against a total none of them could see.
	// NewService gives every Service its own pool (hermetic unit tests); the
	// daemon replaces it with the one instance all three engines hold.
	Slots *runcore.Slots

	// Requests sizes one admission from the live resource settings
	// (poolcfg.Snapshot.Request, wired by the daemon): the share of the pool a
	// board run reserves and the budget its session is told. A board run is
	// kind "default". nil — every unit test that never wires it — admits through
	// Slots.TryAcquire at the pool's default share, and the spawn carries no
	// grant (the landed per-spawn budget), exactly as before the pool existed.
	Requests func(kind string, override *runcore.Share) runcore.Request

	// QuotaCheck is the account-quota admission gate (runcore.CheckQuota): a
	// card whose account has a fresh reading below the floor stays in Todo, the
	// same posture as a full pool. nil ⇒ runcore.CheckQuota. Test seam, like UUID.
	QuotaCheck runcore.QuotaCheckFunc

	// AccountCheck is the account circuit-breaker gate (runcore.CheckAccount),
	// run right after QuotaCheck: a card whose account cannot run (its breaker is
	// open) stays in Todo. nil ⇒ runcore.CheckAccount. Test seam, like QuotaCheck.
	AccountCheck runcore.AccountCheckFunc

	scheduling atomic.Bool // re-entrance guard: one admission pass at a time
	// rerun records a poke that arrived while another pass held the guard. That
	// pass may already have loaded its candidates and cannot see the poker's
	// writes, so it loops once more instead of the poke being dropped.
	rerun atomic.Bool
}

// NewService builds a dispatcher. The caller wires DB, Cfg, Run (ClaudeRunner),
// Wt (worktree.Manager), and Notify; UUID/now/Go default to production impls.
func NewService(db *sql.DB, cfg Config, r Runner, wt WorktreeManager) *Service {
	return &Service{
		DB: db, Cfg: cfg, Run: r, Wt: wt,
		UUID:         runcore.NewUUID,
		now:          time.Now,
		Slots:        runcore.NewSlots(0),
		QuotaCheck:   runcore.CheckQuota,
		AccountCheck: runcore.CheckAccount,
	}
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}
func (s *Service) ts() string { return s.clock().UTC().Format(tsFormat) }

func (s *Service) spawn(fn func()) {
	wrapped := func() {
		// A panic in a dispatch goroutine must never take the daemon down —
		// recover + log (mirrors spawnImprove / spawnProvision). The task row
		// stays wherever it reached; startup heal reclaims a wedged in_progress.
		defer func() {
			if r := recover(); r != nil {
				log.Printf("error: dispatch: goroutine panic recovered: %v", r)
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

func (s *Service) notify(id int64) {
	if s.Notify != nil {
		s.Notify(id)
	}
}

// ── active-run tracking (in-memory; durable truth is board_column) ──

// Engine names dispatch in the shared slot registry: board runs are keyed
// "dispatch:<taskID>", so a board task and a phase that happen to share a numeric
// id are different runs.
const Engine = "dispatch"

func (s *Service) slotKey(id int64) string { return runcore.SlotKey(Engine, id) }

// markActive claims the task's run slot: the same-task single-flight gate AND a
// draw on the daemon-wide budget. Unlike the setter it replaces it can FAIL, and
// that is the point — a full pool must refuse an admission rather than over-spawn.
// runcore.ErrBusy means this task is already running (a duplicate); ErrNoSlot
// means the pool is full and the candidate should be retried next pass. Neither
// is a terminal state for the row.
//
// The uuid does not exist yet — admit mints it only after the worktree is
// acquired — so the slot is claimed with none and admit binds it (BindUUID).
func (s *Service) markActive(id int64) error {
	key := s.slotKey(id)
	if s.Requests == nil {
		_, err := s.Slots.TryAcquire(key, "", nil)
		return err
	}
	req := s.poolRequest()
	req.Key = key
	// Reject, not queue (README A-6): a refusal is answered at once, for the
	// reason runcore.Slots.TryAcquire's comment gives; the next pass retries.
	_, _, err := s.Slots.Reserve(req)
	return err
}

// poolKind is the profile a board run reserves: the default share.
const poolKind = poolcfg.KindDefault

// poolRequest is a board run's admission request, without a key. With no
// Requests seam it is the shape TryAcquire reserves (a session from the cap at
// the pool's default share) — an approximation only the advisory pre-check
// reads, since markActive then admits through TryAcquire itself.
func (s *Service) poolRequest() runcore.Request {
	if s.Requests == nil {
		return runcore.Request{Kind: runcore.KindDefault, CountsCap: true, Source: runcore.SourceDefault}
	}
	return s.Requests(poolKind, nil)
}

// bindUUID records a freshly minted session uuid on the task's grant — the
// first stage's at admission, every later stage's as it is minted — so the
// pool's holder (and its ledger row) names the session actually running.
func (s *Service) bindUUID(id int64, uuid string) {
	s.Slots.BindUUID(s.slotKey(id), uuid)
}

// spawnGrant is the grant a stage's spawn carries (runcore.Spec.Grant): the
// task's reservation, read after its uuid was bound. nil without a Requests
// seam: a TryAcquire grant records no budget, and reading its zeros as a
// budget would switch every rule off for the session — that spawn keeps the
// landed per-spawn resolution instead, the case runcore's adoptedBudget mirrors.
func (s *Service) spawnGrant(id int64) *runcore.Grant {
	if s.Requests == nil {
		return nil
	}
	g, ok := s.Slots.GrantOf(s.slotKey(id))
	if !ok {
		return nil
	}
	return &g
}

func (s *Service) clearActive(id int64) {
	s.Slots.Release(s.slotKey(id))
}

func (s *Service) isActive(id int64) bool {
	return s.Slots.IsActive(s.slotKey(id))
}

// IsActive is isActive for callers outside this package — the board's review
// exits (api/tasks_review.go), which must refuse to re-queue or archive a card
// the dispatcher still owns. The durable columns are the truth everywhere else,
// but they lag this set by the width of one exit path, and that window is
// precisely when a user staring at a card that "looks finished" clicks Re-run.
func (s *Service) IsActive(id int64) bool { return s.isActive(id) }

// activeCount counts DISPATCH's runs only: MaxConcurrent is the board's own cap
// and must keep meaning "board runs in flight", not "runs in flight anywhere".
// The daemon-wide total is s.Slots.Count().
func (s *Service) activeCount() int {
	return s.Slots.CountEngine(Engine)
}

// ── public API ──

// Poke requests a scheduling pass. Called from the event fast-path (task
// created, moved to todo, unpaused, run exit, pause toggle, dependency
// completion). It runs Schedule inline — a caller that must not wait pokes from
// a goroutine — and Schedule is re-entrance-guarded, so concurrent Pokes
// coalesce: a Poke that overlaps a running pass is not dropped, it makes that
// pass run one follow-up pass before it returns. Its cost is one indexed
// query plus a bounded admission loop — and, since the account gate, at most
// ONE account pre-flight probe per account per SWARMERY_PREFLIGHT_TTL (15m by
// default) inside that loop. A pass that lands on a stale verdict therefore
// blocks for the probe: a few seconds normally (`claude auth status`, then a
// one-turn ping), capped at runcore's 90s pre-flight timeout when the CLI
// hangs; every other pass inside the TTL reads the stored verdict and spawns
// nothing. A probe that cannot answer is remembered for one TTL too, so a
// machine with no CLI does not pay the timeout on every pass. That wait is why
// the api layer pokes from a goroutine (api.pokeDispatch), never inline in a
// request handler.
func (s *Service) Poke() {
	s.Schedule()
}

// StartScheduler launches the poll-fallback ticker and blocks until ctx is
// done. The daemon runs it in a goroutine (see cmd/swarmery). An initial
// Schedule runs immediately so a restart drains any Todo backlog without
// waiting a full interval.
func (s *Service) StartScheduler(ctx context.Context) {
	s.Schedule()
	t := time.NewTicker(s.Cfg.PollInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Schedule()
		}
	}
}

// Schedule runs admission passes: pick eligible Todo tasks in priority order
// and admit as many as the gates allow. Re-entrance-guarded — an overlapping
// call (concurrent Poke + tick, two runs finishing together) returns at once,
// but it is not dropped: it sets rerun, and the call holding the guard runs one
// more pass after its current one, so the poker's writes are seen. Any number
// of overlapping calls coalesce into that one follow-up pass.
//
// The guard is released between passes and re-acquired by CAS, so a poke that
// lands after the rerun check simply wins the guard itself.
func (s *Service) Schedule() {
	for {
		if !s.scheduling.CompareAndSwap(false, true) {
			s.rerun.Store(true) // the running pass will loop once more
			return
		}
		s.rerun.Store(false)
		s.schedulePass()
		s.scheduling.Store(false)
		if !s.rerun.Load() {
			return
		}
	}
}

// schedulePass is one admission pass; Schedule owns the guard around it. Nothing
// reachable from here may call Poke or Schedule synchronously — a pass that pokes
// itself would make Schedule's rerun loop spin. A spawned run's exitRun pokes from
// the run goroutine, which is the only way a pass's work asks for another pass.
func (s *Service) schedulePass() {
	// Gate 1: kill-switch / global pause.
	if !s.Cfg.Enabled || s.isPaused("global") {
		return
	}

	cands, err := s.candidates()
	if err != nil {
		log.Printf("error: dispatch: load candidates: %v", err)
		return
	}
	if len(cands) == 0 {
		return
	}

	// Active file scopes (in_progress tasks) form the overlap set. Re-read each
	// pass so admissions within the same pass are reflected for later candidates.
	activeScopes, err := s.activeScopes()
	if err != nil {
		log.Printf("error: dispatch: load active scopes: %v", err)
		return
	}
	liveWorktrees, err := s.liveWorktreeCount()
	if err != nil {
		log.Printf("error: dispatch: count worktrees: %v", err)
		return
	}
	// Which checkouts are already occupied. Re-read each pass for the same reason
	// activeScopes is, and extended in-loop on every admission below.
	heldWorktrees, err := s.liveWorktreeKeys()
	if err != nil {
		log.Printf("error: dispatch: load held worktrees: %v", err)
		return
	}

	for _, c := range cands {
		// Gate: permission preset (fusion phase 11). A locked-down project never
		// admits its Todo tasks — stamp the documented error and skip. Enforced
		// here at admission; the preset ALSO compiled zero auto-approve rules, so
		// even if this gate were bypassed nothing could auto-approve (defense in
		// depth). A read error is logged and treated as NOT locked (mirrors
		// isPaused) — the kill-switch/pause are the hard stops, and the missing
		// auto-approve rules keep a locked-down project safe regardless.
		if s.projectLockedDown(c.ProjectID) {
			s.stampLockedDown(c.ID)
			continue
		}
		// Gate: project pause.
		if s.isPaused(ProjectScope(c.ProjectID)) {
			continue
		}
		// Gate: concurrency cap — the BOARD's own cap, over board runs only.
		if s.activeCount() >= s.Cfg.MaxConcurrent {
			break // no point scanning further this pass
		}
		// Gate: the daemon-wide run budget, shared with phase and plan runs. A board
		// run is bounded by min(MaxConcurrent, what the pool can still grant): with a
		// free pool this is exactly the old behaviour, and while a plan run holds the
		// machine the board waits instead of piling on. Advisory — the Reserve inside
		// admit is the race-free authority — so winning this check cannot admit past
		// the budget. Every board run asks for the same share, so one that does not
		// fit now fits for no later candidate either: break. The request carries no
		// key, so a held key never reads as a full pool here — the same-task gate
		// below answers that case.
		if !s.Slots.CanAdmit(s.poolRequest()) {
			break
		}
		// Gate: same-task single-flight (Acquire is idempotent for a live task,
		// so WE must reject a re-dispatch — DESIGN handoff).
		if s.isActive(c.ID) {
			continue
		}
		// Gate: worktree single-flight. The gate above keys on the task ID; the
		// checkout is keyed on the external id, and Acquire warm-reuses rather than
		// refuses (see liveWorktreeKeys). Without this, two rows sharing an external
		// id — verify's fix task and its root — could put two headless agents in one
		// directory on one branch. Skipping only defers: the loser is still a Todo
		// candidate on the next pass, by which time the checkout is free.
		if c.ExternalID != "" && heldWorktrees[runcore.WorktreeKey{ProjectID: c.ProjectID, Branch: runcore.TaskBranch(c.ExternalID)}] {
			continue
		}
		// Gate: worktree cap.
		if liveWorktrees >= s.Cfg.MaxWorktrees {
			break
		}
		// Gate: dependencies all resolved (done|archived, verification not failed).
		// The reason is surfaced, not swallowed — an operator seeing a card sit still
		// with no explanation is what this gate used to produce.
		if c.depBlocker != nil {
			s.recordDepBlock(c.ID, *c.depBlocker)
			continue
		}
		// Gate: file-scope overlap vs every active task in the SAME project.
		if scopeConflicts(c, activeScopes) {
			continue
		}

		admitted := s.admit(c)
		if !admitted {
			continue // lost the CAS or a step failed; error already logged/surfaced
		}
		// Reflect the admission for the rest of this pass.
		activeScopes = append(activeScopes, activeScope{ProjectID: c.ProjectID, Scope: c.FileScope})
		liveWorktrees++
		if c.ExternalID != "" {
			heldWorktrees[runcore.WorktreeKey{ProjectID: c.ProjectID, Branch: runcore.TaskBranch(c.ExternalID)}] = true
		}
	}
}

// ── candidate model ──

// candidate is one eligible-or-nearly Todo task with the fields the gates need.
type candidate struct {
	ID          int64
	ExternalID  string
	Title       string // the card's title — the micro-plan's headings and table cell
	ProjectID   int64
	ProjectSlug string
	// ProjectPath is projects.path — the project ROOT, which for a multi-repo
	// project is an umbrella dir and NOT itself a git checkout. Never hand it to
	// worktree.Acquire directly; resolve it through runRoot first (mirrors
	// phaserun/planrun's ProjectPath vs RepoRoot split).
	ProjectPath string
	// WorkspaceRoot is the workspace namespace dir (workspaces.root_path), home of
	// overlay/project.json — one of runRoot's repo-hint sources — and one of the
	// legacy namespaces a card's EXISTING micro-plan is looked up in (new ones go
	// to the project's service tree). Picked by workspaceOnePerProject. "" when
	// unmapped.
	WorkspaceRoot string
	Prompt        string
	Model         sql.NullString
	Agent         sql.NullString // registry agent name (NULL ⇒ plain run, no mention)
	Playbook      sql.NullString // selected recipe name (NULL ⇒ default 'standard')
	Priority      int
	CreatedAt     string
	FileScope     []string
	Dependencies  []string
	// Provenance is the block appended to the task body of a CAPTURED card:
	// the session's opening prompt and the files it touched, read from the
	// origin_* columns (0066). "" for a manual card. It is added here, at
	// dispatch, and nowhere else — the card's own prompt no longer carries the
	// quote, so the run sees it exactly once.
	Provenance string
	depBlocker *DepBlocker // nil ⇒ every dependency clear
}

// buildDispatchPrompt assembles the task body a run is built from: the card's
// own prompt followed by, for a captured card, its provenance block. It feeds
// the {task_prompt} variable and the implicit single stage alike, so the two
// paths cannot disagree about what the runner is told, and it is the ONE place
// that decides what a dispatched card says.
//
// The card's TITLE is deliberately not part of it. For a captured card the
// title is a clipped prefix of the prompt (ingest/capture.go), and for a
// title-only manual card the intake contract already copied the title INTO the
// prompt ("empty prompt = title", NewTaskModal) — prepending it would repeat
// the same sentence back at the model. The title does reach the run, as the
// heading of the micro-plan doc the contract points at (mintMicroPlan). What
// the user wrote therefore stays first and verbatim, and a card with no
// provenance dispatches with a prompt byte-identical to the pre-0066 one.
func buildDispatchPrompt(c candidate) string { return c.Prompt + c.Provenance }

// provenanceBlock renders the dispatch-time provenance of a captured card.
// "" when there is nothing to say. The wording deliberately differs from the
// pre-0066 prose marker ("That session opened with:") so the text can never be
// mistaken for a card body that still needs the migration's backfill.
func provenanceBlock(quote string, files []string) string {
	quote = strings.TrimSpace(quote)
	if quote == "" && len(files) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n--- PROVENANCE (captured card) ---\n")
	if quote != "" {
		b.WriteString("The session this card was captured from was asked:\n")
		b.WriteString(quote)
		b.WriteString("\n")
	}
	if len(files) > 0 {
		b.WriteString("Files that session touched: ")
		b.WriteString(strings.Join(files, ", "))
		b.WriteString("\n")
	}
	b.WriteString("--- END PROVENANCE ---")
	return b.String()
}

// candidates returns Todo board tasks (source='queue', both pause flags clear)
// ordered by priority (urgent<high<normal<low ⇒ ascending int) then created_at
// then id, with per-candidate dependency satisfaction resolved in-memory.
func (s *Service) candidates() ([]candidate, error) {
	// LEFT JOIN workspaces: the overlay's project.json is a repo-hint source, and a
	// project with no workspace mapped must still be a candidate (the join is
	// advisory) — same posture as phaserun/planrun's loadPhase. Joined through
	// workspaceOnePerProject: workspaces.project_id is not UNIQUE, and a plain join
	// would list a card once per mapped workspace.
	rows, err := s.DB.Query(`
		SELECT t.id, COALESCE(t.external_id,''), COALESCE(t.title,''), t.project_id, p.slug, p.path,
		       w.root_path,
		       t.prompt, t.model, t.agent, t.playbook, t.priority, t.created_at, t.file_scope, t.dependencies,
		       COALESCE(t.origin_quote,''), COALESCE(t.origin_files,'')
		  FROM tasks t JOIN projects p ON p.id = t.project_id
		  LEFT JOIN ` + workspaceOnePerProject + ` w ON w.project_id = p.id
		 WHERE t.source='queue' AND t.board_column='todo'
		   AND t.paused=0 AND t.user_paused=0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cands []candidate
	for rows.Next() {
		var c candidate
		var scopeJSON, depsJSON, quote, filesJSON string
		var wsRoot sql.NullString
		if err := rows.Scan(&c.ID, &c.ExternalID, &c.Title, &c.ProjectID, &c.ProjectSlug,
			&c.ProjectPath, &wsRoot, &c.Prompt, &c.Model, &c.Agent, &c.Playbook, &c.Priority, &c.CreatedAt,
			&scopeJSON, &depsJSON, &quote, &filesJSON); err != nil {
			return nil, err
		}
		c.WorkspaceRoot = wsRoot.String
		if c.FileScope, err = decodeStringList(scopeJSON); err != nil {
			return nil, err
		}
		if c.Dependencies, err = decodeStringList(depsJSON); err != nil {
			return nil, err
		}
		// origin_files is best-effort provenance: an undecodable value drops the
		// file list rather than parking the card.
		files, _ := decodeStringList(filesJSON)
		c.Provenance = provenanceBlock(quote, files)
		cands = append(cands, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Order: priority asc (urgent=1 first) → created_at asc → id asc. Done in Go
	// so the closed set is unambiguous and unit-testable.
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].Priority != cands[j].Priority {
			return cands[i].Priority < cands[j].Priority
		}
		if cands[i].CreatedAt != cands[j].CreatedAt {
			return cands[i].CreatedAt < cands[j].CreatedAt
		}
		return cands[i].ID < cands[j].ID
	})

	// Resolve dependency satisfaction once, keeping the REASON: a dep is satisfied iff
	// its task is in done|archived and its verification did not explicitly fail.
	// Keyed by external_id — the card id used in the trailer and dependency arrays.
	for i := range cands {
		blocker, err := s.depBlocker(cands[i].Dependencies)
		if err != nil {
			return nil, err
		}
		cands[i].depBlocker = blocker
	}
	return cands, nil
}

// DepBlocker names WHY a dependency is not satisfied. A bool cannot be shown to an
// operator, and "not dispatching, no reason given" is a state this codebase has
// already paid for: four phase runs once launched on top of a 0/7 dependency because
// the gate accepted a board column as proof of completion. Fusion's
// getTaskMergeBlocker (packages/core/src/task-merge.ts:239) returns the reason for
// exactly this purpose.
type DepBlocker struct {
	Dep    string // external_id of the blocking dependency
	Reason string // "not found" | "not done (column=X)" | "verification failed"
}

func (b DepBlocker) String() string { return b.Dep + ": " + b.Reason }

// depBlocker returns the first unsatisfied dependency, or nil when every dependency
// is clear. Unknown ids block (a dangling dependency must not silently unblock).
//
// Rule order matters. The verdict check comes LAST and fires only on an explicit
// 'fail':
//
// NULL, ”, 'pass' and 'inconclusive' all pass the gate. This is not leniency — it
// is the invariant this codebase already keeps in internal/phasediag/outcome.go,
// where a missing baseline yields a zero delta and never a negative verdict, and the
// one Fusion keeps at packages/engine/src/reviewer.ts:50, where a provider error
// never becomes a verdict. Unavailability of a measurement is not a bad measurement.
//
// The practical stake: verify_verdict is NULL for 100% of tasks in the live database.
// A gate that blocked on NULL would make the board impassable on its first boot.
func (s *Service) depBlocker(deps []string) (*DepBlocker, error) {
	for _, dep := range deps {
		dep = strings.TrimSpace(dep)
		if dep == "" {
			continue
		}
		var col, verdict string
		err := s.DB.QueryRow(
			`SELECT board_column, COALESCE(verify_verdict,'') FROM tasks WHERE external_id=? LIMIT 1`,
			dep).Scan(&col, &verdict)
		if errors.Is(err, sql.ErrNoRows) {
			return &DepBlocker{Dep: dep, Reason: "not found"}, nil
		}
		if err != nil {
			return nil, err
		}
		if col != "done" && col != "archived" {
			return &DepBlocker{Dep: dep, Reason: "not done (column=" + col + ")"}, nil
		}
		if verdict == verdictFail {
			return &DepBlocker{Dep: dep, Reason: "verification failed"}, nil
		}
	}
	return nil, nil
}

// verdictFail is the only verify_verdict value that blocks. Named so the contrast
// with the values that do NOT block is explicit at the call site.
const verdictFail = "fail"

// depBlockPrefix marks a dispatch_error this gate wrote, so a later pass can
// recognise and refresh its own message without clobbering an error some other part
// of the dispatcher recorded.
const depBlockPrefix = "blocked by dependency "

// recordDepBlock surfaces the blocking reason on the task row.
//
// It only ever overwrites nothing or its OWN previous message. A real failure — a
// runner crash, a worktree error, a parked no-progress marker — carries information
// this gate does not have and must not be replaced by "waiting on a dependency",
// which would read as benign. Every scheduling pass re-evaluates the same blocked
// card, so without the prefix check the gate would overwrite such an error within
// seconds of it being written. The two account holds (a quota-wait stamp, an
// account-pause stamp) are the foreign messages it may replace: all three are
// benign holds, and a dependency block outlasts a quota window or a paused
// account, so stale account text must not hide it.
func (s *Service) recordDepBlock(id int64, b DepBlocker) {
	msg := depBlockPrefix + b.String()
	if _, err := s.DB.Exec(`
		UPDATE tasks SET dispatch_error=?
		 WHERE id=? AND (dispatch_error IS NULL OR dispatch_error='' OR dispatch_error LIKE ? OR dispatch_error LIKE ? OR dispatch_error LIKE ?)`,
		msg, id, depBlockPrefix+"%", quotaWaitPrefix+"%", breakerWaitPrefix+"%"); err != nil {
		log.Printf("error: dispatch: record dep block (task %d): %v", id, err)
	}
}

// quotaWaitPrefix marks a dispatch_error the quota gate wrote — the twin of
// depBlockPrefix: a card waiting on its account's quota must not read like a
// card whose run broke, and a later pass must be able to refresh its own
// message (the percent left moves) without clobbering a real error.
const quotaWaitPrefix = "waiting on quota: "

// recordQuotaWait stamps why a card is held back by the quota gate. Same guard
// as recordDepBlock: it only ever overwrites nothing or its OWN previous
// message, never a real failure. The row is written, and the board nudged, only
// when the text actually changes — the gate runs on every scheduling pass.
func (s *Service) recordQuotaWait(id int64, refusal error) {
	s.recordHold(id, quotaWaitPrefix+refusal.Error(), "quota wait")
}

// breakerWaitPrefix marks a dispatch_error the account-breaker gate wrote — the
// third benign hold, beside depBlockPrefix and quotaWaitPrefix: the card is not
// broken, its ACCOUNT is, and the text after the prefix is
// runcore.AccountBreakerError (account, kind, fixed reason, since when, and the
// reset time of a quota opening).
const breakerWaitPrefix = "account paused: "

// recordBreakerWait stamps why a card is held back by its account's open
// breaker. Same guard as recordQuotaWait.
func (s *Service) recordBreakerWait(id int64, refusal error) {
	s.recordHold(id, breakerWaitPrefix+refusal.Error(), "account pause")
}

// recordHold writes one of the two account holds (quota wait, account pause)
// onto the row. It only ever overwrites nothing, its own previous message, or
// the OTHER account hold — both are benign and about the same account, so
// whichever gate refused last is the current reason — and never a real failure.
// The row is written, and the board nudged, only when the text actually changes:
// the gates run on every scheduling pass.
func (s *Service) recordHold(id int64, msg, what string) {
	res, err := s.DB.Exec(`
		UPDATE tasks SET dispatch_error=?
		 WHERE id=? AND dispatch_error IS NOT ?
		   AND (dispatch_error IS NULL OR dispatch_error='' OR dispatch_error LIKE ? OR dispatch_error LIKE ?)`,
		msg, id, msg, quotaWaitPrefix+"%", breakerWaitPrefix+"%")
	if err != nil {
		log.Printf("error: dispatch: record %s (task %d): %v", what, id, err)
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		s.notify(id)
	}
}

// activeScope pairs an in-progress task's project with its declared file scope.
type activeScope struct {
	ProjectID int64
	Scope     []string
}

// activeScopes returns the file scopes of all in-progress queue tasks (the
// overlap set). Read from the DB (not the in-memory active map) so it reflects
// durable state including any run this daemon did not itself start.
func (s *Service) activeScopes() ([]activeScope, error) {
	rows, err := s.DB.Query(
		`SELECT project_id, file_scope FROM tasks
		  WHERE source='queue' AND board_column='in_progress'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []activeScope
	for rows.Next() {
		var a activeScope
		var scopeJSON string
		if err := rows.Scan(&a.ProjectID, &scopeJSON); err != nil {
			return nil, err
		}
		if a.Scope, err = decodeStringList(scopeJSON); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// scopeConflicts reports whether candidate c overlaps any active task in the
// SAME project. Cross-project tasks never conflict (separate repos/worktrees).
func scopeConflicts(c candidate, active []activeScope) bool {
	for _, a := range active {
		if a.ProjectID != c.ProjectID {
			continue
		}
		if pathsOverlap(c.FileScope, a.Scope) {
			return true
		}
	}
	return false
}

// liveWorktreeKeys returns the checkout identity of every run currently holding
// one — the set a candidate must not collide with. Delegated to runcore, which
// counts ALL THREE run surfaces (board, phase, plan); this used to read `tasks`
// alone, so a phase run's checkout was invisible to the gate that exists to
// arbitrate checkouts.
//
// The gate is needed because the same-task gate (isActive) keys on the task ID
// while the resource is keyed on the branch, and Acquire will NOT arbitrate the
// difference: a path whose branch already matches is warm-REUSED as-is
// (worktree.go invariant 4), deliberately, so a crashed run can be resumed rather
// than destroyed. Idempotent-for-a-live-run is exactly why admission has to do the
// rejecting.
//
// One shipped flow puts two board rows on one checkout: verify's fix task carries
// external_id=<root external id> so its own failure charges the root
// (verify/service.go createFixTask). Sharing the root's branch is the POINT there —
// the fix continues the work it is fixing — so the answer is not to split the key
// but to keep the two runs strictly sequential.
//
// The file-scope gate happens to cover that instance (a fix task inherits the
// root's scope, and identical scopes always overlap). That is incidental: it holds
// only while the two rows agree on file_scope, which an operator can patch apart
// via PATCH /api/board/tasks/{id}. This gate is keyed on the resource itself, so it
// does not depend on the coincidence.
func (s *Service) liveWorktreeKeys() (map[runcore.WorktreeKey]bool, error) {
	return runcore.WorktreeKeys(s.DB)
}

// liveWorktreeCount counts every live worktree the daemon holds, across board,
// phase and plan runs (runcore.WorktreeCount). MaxWorktrees used to be enforced
// against queue tasks alone: a machine running four phases and a plan reported ZERO
// worktrees to the cap that exists to bound them.
func (s *Service) liveWorktreeCount() (int, error) {
	return runcore.WorktreeCount(s.DB)
}

// ── admission ──

// workspaceOnePerProject is the workspaces relation with at most one row per
// project. workspaces.project_id carries no UNIQUE constraint, and joining the
// table directly would repeat a card once per workspace mapped to its project.
//
// The row kept is the most recently scanned one (last_scanned DESC, then the
// newest id, so the choice stays deterministic; a never-scanned NULL sorts
// last) — the best signal of which mapping wsingest currently considers live.
// It is THE single rule for "which workspace does this project use": runRoot
// reads its overlay project.json from it and mintMicroPlan mints into it, so a
// card's repo and its micro-plan can never come from two different workspace
// rows. (It used to be MIN(root_path), an arbitrary lexicographic pick that
// could name a stale namespace.)
const workspaceOnePerProject = `(SELECT w1.project_id, w1.root_path
		  FROM workspaces w1
		 WHERE w1.project_id IS NOT NULL
		   AND w1.id = (SELECT w2.id FROM workspaces w2
		                 WHERE w2.project_id = w1.project_id
		                 ORDER BY w2.last_scanned DESC, w2.id DESC LIMIT 1))`

// runRoot resolves the repository a dispatched card runs in: a board card
// declares no Repo cell of its own (unlike a phase doc), so the only hints are
// the workspace overlay's project.json and the checkout's own
// .claude/project.json — same two-tier fallback phaserun/planrun use, via the
// shared repopath.Cells order, ending in projectPath itself for a single-repo
// project (unchanged behaviour).
//
// Before this, admit() handed worktree.Acquire the raw project path — the
// umbrella directory of a multi-repo project, never a git checkout — so every
// hand-added card in such a project failed immediately with
// worktree.ErrNotARepo, regardless of project.json's mainApp (project Skygor,
// 2026-09-17).
func (s *Service) runRoot(projectPath, workspaceRoot string) (string, error) {
	cells := repopath.Cells(projectPath, workspaceRoot)
	// Registered projects are the trusted roots: a declared repo outside this
	// project is honoured only when it is one of them (mirrors phaserun/planrun).
	return repopath.ResolveTrusted(projectPath, runcore.RegisteredRoots(s.DB), cells...)
}

// resolvedRepoRoot is the repository a worktree-REMOVAL call site targets. The
// worktree's own `.git` file comes first: it names the repo the worktree was
// actually cut from, which re-resolving through runRoot would not if
// project.json's mainApp changed while the card ran. Then runRoot, then
// projectPath — best-effort by construction (removeWorktree already
// logs-and-continues on any failure), the same degraded answer every call site
// gave before runRoot existed.
func (s *Service) resolvedRepoRoot(projectPath, workspaceRoot, wtPath string) string {
	if repo, ok := repopath.WorktreeRepo(wtPath); ok {
		return repo
	}
	if repoRoot, err := s.runRoot(projectPath, workspaceRoot); err == nil {
		return repoRoot
	}
	return projectPath
}

// admit acquires a worktree, writes the explicit session link, moves the task
// todo→in_progress via a guarded CAS, and spawns the run goroutine. Returns
// true when the run was launched. Any failure is surfaced on the row's
// dispatch_error and the task is left in todo (no worktree leak — Acquire is
// idempotent and the next pass retries or a human intervenes).
func (s *Service) admit(c candidate) bool {
	// CAS FIRST is not possible before we have branch/worktree — but we must not
	// double-spawn. Claim the run slot up-front (in-memory) so a concurrent pass in
	// the same process cannot also pick this task; the guarded UPDATE below is the
	// durable CAS. If admission fails we release the slot.
	//
	// This is also where the daemon-wide budget is actually enforced — the gate in
	// Schedule is advisory, this claim is atomic. A refusal is NOT an error on the
	// row: the task stays a Todo candidate and the next pass retries, the same
	// posture as the file-scope and worktree gates.
	//
	// The account is resolved HERE, once, from the PROJECT path, and handed to the
	// run: the quota gate needs it before the slot, and runPlaybook's stages must
	// all run under the account the gate vouched for.
	resolution := claudeacct.Resolve(c.ProjectPath)
	// Gate: account quota. Before the slot, so a refusal takes nothing. Like a full
	// pool it leaves the card in Todo, but unlike a full pool the reason is about
	// THIS card's account and can last hours, so it is surfaced twice: stamped on
	// the row's dispatch_error (quotaWaitPrefix — the board renders it), and
	// recorded as a quota_wait run event once per reset window (the history).
	// Admission's CAS clears the stamp. Wall-clock time, not s.clock():
	// account_quota's fetched_at is the poller's wall time.
	if err := runcore.CheckQuotaWith(s.QuotaCheck, s.DB, resolution, time.Now()); err != nil {
		if errors.Is(err, runcore.ErrLowQuota) {
			s.recordQuotaWait(c.ID, err)
			if runcore.RecordQuotaWait(s.DB, Engine, c.ID, err, s.clock()) {
				log.Printf("dispatch: task=%d waiting on quota: %v", c.ID, err)
			}
			return false
		}
		// Any other failure of the check is UNKNOWN, and unknown admits.
		log.Printf("warning: dispatch: task=%d quota check failed, admitting: %v", c.ID, err)
	}
	// Gate: the account's circuit breaker. Same place and same posture as the
	// quota gate — before the slot, the card stays in Todo — for an account that
	// cannot run at all: its login is gone, its access was refused, it hit a usage
	// limit. Surfaced the same two ways: a breakerWaitPrefix dispatch_error the
	// board renders, and ONE account_breaker run event per opening. The check may
	// first probe the account (once per account per SWARMERY_PREFLIGHT_TTL,
	// single-flighted across the cards of one pass).
	if err := runcore.CheckAccountWith(context.Background(), s.AccountCheck, s.DB, resolution, time.Now()); err != nil {
		if errors.Is(err, runcore.ErrAccountBreaker) {
			s.recordBreakerWait(c.ID, err)
			if runcore.RecordBreakerWait(s.DB, Engine, c.ID, err, s.clock()) {
				log.Printf("dispatch: task=%d held: %v", c.ID, err)
			}
			return false
		}
		// Any other failure of the check is UNKNOWN, and unknown admits.
		log.Printf("warning: dispatch: task=%d account check failed, admitting: %v", c.ID, err)
	}
	if err := s.markActive(c.ID); err != nil {
		log.Printf("dispatch: task=%d not admitted: %v", c.ID, err)
		return false
	}

	repoRoot, err := s.runRoot(c.ProjectPath, c.WorkspaceRoot)
	if err != nil {
		s.clearActive(c.ID)
		s.failAdmission(c.ID, err.Error())
		return false
	}

	acq, err := s.Wt.Acquire(repoRoot, c.ProjectSlug, c.ExternalID)
	if err != nil {
		s.clearActive(c.ID)
		s.failAdmission(c.ID, "worktree acquire: "+err.Error())
		return false
	}

	uuid := s.UUID()
	s.bindUUID(c.ID, uuid)

	// Guarded CAS: only move a row that is STILL todo (a concurrent PATCH could
	// have moved/paused it since candidates() read). On 0 rows affected, back off.
	//
	// start_point is written HERE because this is the only place that knows it:
	// Acquired.StartPoint is the SHA the worktree was pinned to, and it is what
	// verification must diff against (0051). Acquire is idempotent warm-reuse, so
	// a re-dispatch REFRESHES start_point to whatever SHA the (possibly reused)
	// worktree is now pinned to — that is the correct base for the next run's
	// diff, not the first run's.
	res, err := s.DB.Exec(`
		UPDATE tasks
		   SET board_column='in_progress', status='running',
		       branch=?, worktree_path=?, start_point=?,
		       dispatch_error=NULL, column_moved_at=?, started_at=COALESCE(started_at, ?)
		 WHERE id=? AND source='queue' AND board_column='todo'
		   AND paused=0 AND user_paused=0`,
		acq.Branch, acq.Path, acq.StartPoint, s.ts(), s.ts(), c.ID)
	if err != nil {
		s.clearActive(c.ID)
		s.failAdmission(c.ID, "admit update: "+err.Error())
		return false
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Lost the race — the row changed under us. Release the in-memory slot;
		// the worktree stays (idempotent Acquire will reuse it if the task comes
		// back to todo).
		s.clearActive(c.ID)
		return false
	}

	// Record the explicit task↔session link. The sessions row does not exist yet
	// (the process creates it via ingest), and tasks.session_id/task_sessions are
	// INTEGER FKs — so the pre-generated uuid is parked on tasks.dispatch_session_uuid
	// now and reconciled into tasks.session_id + task_sessions(link_source='explicit')
	// once the transcript is ingested (see linkSession).
	if _, err := s.DB.Exec(
		`UPDATE tasks SET dispatch_session_uuid=? WHERE id=?`, uuid, c.ID); err != nil {
		log.Printf("error: dispatch: record dispatch session uuid (task %d): %v", c.ID, err)
	}

	// Materialize the card's micro-plan (execution-engine unification phase 4): a
	// single-phase plan dir in the workspace, so this card's outcome is evidence in a
	// doc rather than the column someone dragged it to. Non-fatal by construction —
	// a docless run is the pre-micro-plan behaviour, and refusing to run work because
	// a markdown file could not be written would be the worse trade.
	taskDoc := s.mintMicroPlan(c, repoRoot)

	s.notify(c.ID)

	// Complexity routing: score the card ONCE, before its playbook resolves,
	// because in active mode the router is a rung of the playbook ladder itself
	// (card → route → autoProfile) as well as of the model and effort ladders.
	// off ⇒ nothing computed; shadow ⇒ decided and recorded, never applied.
	rt := s.routeCard(c)

	// Resolve the playbook (fusion phase 13): NULL ⇒ the router (active) or an
	// auto-profile picks one and stamps it back on the card; unknown ⇒ the classic
	// single-stage flow. The resolved stage list drives how many sequential
	// headless runs execute in this one worktree; the recipe's model/permission
	// knobs — and the router's model/effort rungs — shape every spawn. The first
	// stage reuses the pre-generated uuid recorded above (so the task↔session link
	// already points at stage 1); later stages mint their own uuids inside
	// runPlaybook.
	pb := s.resolvePlaybook(c, rt.rungs.playbook)
	pb.route = rt.rungs

	// Record the decision beside what the ladders chose, before the first stage.
	s.recordRoute(c, pb, rt, uuid)

	// Spawn the run. The goroutine owns exit handling + slot release.
	s.spawn(func() { s.runPlaybook(c, acq, pb, uuid, taskDoc, repoRoot, resolution) })
	return true
}

// linkMicroPlanSession links a dispatched run's session to the WORKSPACE task row
// wsingest created from the card's micro-plan dir.
//
// Resolved by path (tasks.workspace_dir → task_artifacts.path of kind 'plan'),
// because the dir is the durable identity and the row is not: wsingest re-derives
// the row from the tree, so caching an id here would go stale on the first rename.
// A missing row is the normal case at the first stage exit — wsingest may not have
// scanned yet — and is silently skipped.
func (s *Service) linkMicroPlanSession(taskID int64, uuid string) {
	var wsTaskID int64
	err := s.DB.QueryRow(`
		SELECT ta.task_id
		  FROM tasks c
		  JOIN task_artifacts ta ON ta.kind='plan' AND ta.path = c.workspace_dir || '/plan'
		  JOIN tasks w ON w.id = ta.task_id AND w.source='workspace'
		 WHERE c.id = ? AND c.workspace_dir IS NOT NULL AND c.workspace_dir <> ''`,
		taskID).Scan(&wsTaskID)
	if errors.Is(err, sql.ErrNoRows) {
		return // no micro-plan, or wsingest has not indexed it yet
	}
	if err != nil {
		log.Printf("error: dispatch: resolve micro-plan task (card %d): %v", taskID, err)
		return
	}
	runcore.LinkSession(s.DB, Engine, wsTaskID, uuid)
}

// microPlansEnv is the escape hatch: SWARMERY_MICRO_PLANS=0 (or false/off) makes a
// dispatched card behave exactly as it did before micro-plans — no dir, no doc, no
// paragraph in the contract.
const microPlansEnv = "SWARMERY_MICRO_PLANS"

// microPlansEnabled reports whether dispatched cards materialize micro-plans.
// Default ON: the honesty contract is the point of the feature, and an operator who
// wants the old behaviour has to ask for it.
func microPlansEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(settings.Getenv(microPlansEnv))) {
	case "0", "false", "off", "no":
		return false
	}
	return true
}

// workspaceDirUnder reports whether dir is an existing directory inside root.
// Both are symlink-resolved first, so a symlinked workspace root (macOS /var →
// /private/var) neither false-rejects nor lets a symlink smuggle the write out.
func workspaceDirUnder(dir, root string) bool {
	rd, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	if fi, err := os.Stat(rd); err != nil || !fi.IsDir() {
		return false
	}
	rr, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rr, rd)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// mintMicroPlan writes the card's micro-plan and returns its phase-doc path, or ""
// when there is none (feature off, no workspace root wired, or a mint that failed).
//
// The dir is recorded on tasks.workspace_dir — the join between the card and the
// plan it materialized. No workspace task ROW is written here: wsingest discovers
// the dir on its next pass and stays the only writer of those rows, so there is one
// path from a dir to a row and no way for the two to disagree.
//
// A NEW micro-plan lands in the project's own service tree,
// <projects.path>/.swarmery/workspace/working/… (planhome.ServiceRoot), which
// git is told to ignore before the first write. The root is always derived from
// the project path recorded in the DB, never from a process cwd: an agent's
// worktree carries no service tree and must not grow one.
//
// A card whose micro-plan ALREADY exists in the legacy workspace tree keeps
// using it (legacyMicroPlan): moving existing plans is the migration's job, so
// that the move has one path and one dry run.
func (s *Service) mintMicroPlan(c candidate, repoRoot string) string {
	if s.WorkspaceRoot == "" || !microPlansEnabled() {
		return ""
	}
	now := s.clock()
	dir := s.legacyMicroPlan(c, now)
	if dir == "" {
		var err error
		dir, err = s.mintInServiceTree(c, repoRoot, now)
		if err != nil {
			// Logged, not surfaced on the card: the run is about to happen either way, and
			// a dispatch_error here would read as "your task failed" over a task that ran.
			log.Printf("warning: dispatch: task=%d micro-plan mint failed: %v", c.ID, err)
			return ""
		}
	}
	if _, err := s.DB.Exec(`UPDATE tasks SET workspace_dir=? WHERE id=?`, dir, c.ID); err != nil {
		log.Printf("error: dispatch: record workspace_dir (task %d): %v", c.ID, err)
	}
	return taskdir.PhaseDocPath(dir)
}

// mintInServiceTree mints the card's micro-plan under the project's service
// namespace. The project path must be an existing directory — a DB row whose
// path is gone is not recreated by a write. A .gitignore that cannot be
// updated stops the mint: an unignored service tree would sit in the project's
// git status, one `git add -A` away from its history.
func (s *Service) mintInServiceTree(c candidate, repoRoot string, now time.Time) (string, error) {
	if strings.TrimSpace(c.ProjectPath) == "" {
		return "", fmt.Errorf("project has no path")
	}
	if fi, err := os.Stat(c.ProjectPath); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("project path %q is not a directory", c.ProjectPath)
	}
	if err := planhome.EnsureIgnored(c.ProjectPath); err != nil {
		return "", fmt.Errorf("keep %s out of git: %w", planhome.ServiceDir, err)
	}
	return taskdir.MintMicroPlanIn(planhome.ServiceRoot(c.ProjectPath), taskdir.Card{
		ExternalID: c.ExternalID,
		Title:      c.Title,
		Prompt:     c.Prompt,
		RepoPath:   repoRoot,
	}, now)
}

// legacyMicroPlan returns the card's micro-plan in the legacy workspace tree
// when one already exists there, else "". It only ever FINDS a dir, never
// creates one, and every candidate is fenced inside s.WorkspaceRoot:
//
//   - the dir this card recorded on an earlier dispatch (tasks.workspace_dir),
//     when its leaf is still this card's slug — a re-dispatch on a later day
//     keeps the plan that already carries its ticks and report;
//   - today's dir in the namespace carved for the project (workspaces.root_path,
//     picked by workspaceOnePerProject), which is also how a verify fix task
//     sharing the root card's external id finds the root card's plan;
//   - today's dir under <WorkspaceRoot>/<registry slug>, where projects with no
//     workspace row used to get their micro-plans.
func (s *Service) legacyMicroPlan(c candidate, now time.Time) string {
	var recorded sql.NullString
	if err := s.DB.QueryRow(`SELECT workspace_dir FROM tasks WHERE id=?`, c.ID).Scan(&recorded); err == nil &&
		recorded.Valid && filepath.Base(recorded.String) == taskdir.Slug(c.ExternalID) &&
		workspaceDirUnder(recorded.String, s.WorkspaceRoot) {
		return recorded.String
	}
	var namespaces []string
	if c.WorkspaceRoot != "" {
		namespaces = append(namespaces, c.WorkspaceRoot)
	}
	if c.ProjectSlug != "" {
		namespaces = append(namespaces, filepath.Join(s.WorkspaceRoot, c.ProjectSlug))
	}
	for _, ns := range namespaces {
		dir := taskdir.DirIn(ns, c.ExternalID, now)
		if workspaceDirUnder(dir, s.WorkspaceRoot) {
			return dir
		}
	}
	return ""
}

// resolvedStage is one stage's rendered prompt plus its name (for a stage-fail
// dispatch_error). The execution contract is appended at spawn time so a stage
// body stays a pure template.
type resolvedStage struct {
	name string
	body string // the playbook stage body (template vars unresolved except per-stage ones)
}

// resolvedPlaybook is a candidate's recipe as the run needs it: the ordered
// stages plus the knobs that shape every spawn of the chain. Model and
// permission mode belong to the RECIPE, not to one step of it, so they are
// resolved once here and applied to each stage identically.
type resolvedPlaybook struct {
	name           string // the recipe that runs, as the registry names it ("" = implicit single stage)
	stages         []resolvedStage
	model          string // recipe's declared --model ("" = fall through to route/default)
	permissionMode string // recipe's --permission-mode ("" = inherit the global knob)
	// routed: the router's playbook rung chose this recipe (active mode, card
	// named none). Recorded as part of route_decisions.applied.
	routed bool
	// route: the router's model/effort rungs, "" unless active. Carried here,
	// beside the recipe's own knobs, because they shape EVERY stage of the chain
	// identically — the same reason the recipe's model is resolved once.
	route routeRungs
}

// resolvePlaybook returns the resolved recipe for a candidate. With no registry
// attached, or an unresolvable playbook name, it degrades to a single implicit
// stage whose body is the task's own prompt and no knobs — byte-for-byte the
// pre-playbook behavior. Stage bodies are returned unrendered; runPlaybook
// renders each with the per-run var map (incl. previous_stage_output).
//
// A card that never chose a playbook gets one auto-selected here and STAMPED
// back onto the row, so the board shows the recipe that actually ran. The
// ladder is card → routePlaybook (the router's pick, "" unless active) →
// autoProfile; a card's explicit choice always wins, and the router can only
// ever offer standard or plan-first (see activeRungs).
func (s *Service) resolvePlaybook(c candidate, routePlaybook string) resolvedPlaybook {
	single := resolvedPlaybook{stages: []resolvedStage{{name: "implement", body: buildDispatchPrompt(c)}}}
	if s.Playbooks == nil {
		return single
	}

	// An implicit default that is never written down is invisible: the playbook
	// column sat 99% NULL for its whole life while every one of those cards
	// silently ran 'standard'. Pick explicitly, then record the pick.
	name := strings.TrimSpace(c.Playbook.String)
	chosen := name == ""
	routed := false
	if chosen {
		if routePlaybook != "" {
			name, routed = routePlaybook, true
		} else {
			name = autoProfile(c.Prompt, c.Dependencies)
		}
	}

	pb, ok := s.Playbooks.Get(c.ProjectPath, name)
	if !ok || len(pb.Stages) == 0 {
		return single
	}
	if chosen {
		// pb.Name, not name: the registry canonicalizes (an alias resolves to the
		// recipe it points at), and the card must name what ran.
		s.stampPlaybook(c.ID, pb.Name)
	}

	out := make([]resolvedStage, 0, len(pb.Stages))
	for _, st := range pb.Stages {
		out = append(out, resolvedStage{name: st.Name, body: st.Body})
	}
	return resolvedPlaybook{name: pb.Name, stages: out, model: pb.Model, permissionMode: pb.PermissionMode, routed: routed}
}

// autoProfileThreshold is the prompt size above which a card is treated as
// plan-worthy. Deliberately a plain byte count: it is available before any model
// runs, costs nothing, and is reproducible — a card dispatched twice profiles
// the same way both times.
const autoProfileThreshold = 1500

// autoProfile picks a recipe for a card that never chose one. Deterministic and
// cheap on purpose: prompt size and declared dependencies are the two signals we
// have before any model runs. A big ask or one that lands on top of other work
// earns a planning stage first; everything else runs the single pass.
//
// review-heavy is NEVER auto-selected. It is a human opt-in: auto-escalating to
// strict verification would spend the verify budget on noise.
func autoProfile(prompt string, deps []string) string {
	if len(prompt) > autoProfileThreshold || len(deps) > 0 {
		return "plan-first"
	}
	return "standard"
}

// stampPlaybook records an auto-selected recipe on the card. The WHERE clause —
// not the caller — is the durable guarantee that an explicit choice is never
// overwritten: a concurrent PATCH that lands between resolution and this UPDATE
// wins, and the run simply keeps the recipe it already resolved. Best-effort;
// a failure to record must not fail the dispatch.
func (s *Service) stampPlaybook(id int64, name string) {
	res, err := s.DB.Exec(
		`UPDATE tasks SET playbook=? WHERE id=? AND (playbook IS NULL OR playbook='')`, name, id)
	if err != nil {
		log.Printf("error: dispatch: stamp auto-profiled playbook (task %d): %v", id, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return // an explicit choice landed first — nothing to announce
	}
	s.notify(id)
}

// failAdmission stamps dispatch_error on a task that could not be admitted,
// leaving it in todo. Best-effort.
func (s *Service) failAdmission(id int64, msg string) {
	if _, err := s.DB.Exec(
		`UPDATE tasks SET dispatch_error=? WHERE id=?`, msg, id); err != nil {
		log.Printf("error: dispatch: stamp admission error (task %d): %v", id, err)
		return
	}
	s.notify(id)
}

// ── run + exit handling (multi-stage, fusion phase 13) ──

// runPlaybook executes a task's resolved playbook stages SEQUENTIALLY in the
// one acquired worktree and always releases the slot. Each stage is a separate
// headless run with its own session UUID, all linked to the task via
// task_sessions (the task card shows the latest). Stage 1 reuses firstUUID (the
// pre-generated id already parked on dispatch_session_uuid); stages 2+ mint
// their own. The chain stops early on: a sentinel (BLOCKED/done — honest exit,
// authoritative), a stage start-failure, or a non-final stage's nonzero exit
// (dispatch_error='stage <name> failed'). Only after the FINAL stage lands
// cleanly does the classic no-sentinel routing run (in_review + pokeVerify).
//
// A single-stage playbook (the default) walks this loop exactly once, so its
// behavior is byte-for-byte the pre-playbook runAndHandle: link → sentinel →
// exit-code routing → pokeVerify.
func (s *Service) runPlaybook(c candidate, acq worktree.Acquired, pb resolvedPlaybook, firstUUID, taskDoc, repoRoot string, resolution claudeacct.Resolution) {
	// FIRST defer, so it runs LAST — after returnRunOutput below. It is the one
	// place every exit path frees the slot and then pokes, in that order: a poke
	// sent while the slot is still held starts a pass that sees a full board.
	defer s.exitRun(c.ID)

	// Lend the card's micro-plan doc INTO the worktree and quote it by its
	// relative path: the contract's first line makes this worktree the agent's
	// one root, and telling it to edit a file outside that root contradicts the
	// fence and is refused by the sandbox. A lend failure is non-fatal for the
	// same reason a mint failure is — a docless run is the pre-micro-plan
	// behaviour, and refusing to run work over a markdown file is the worse trade.
	docRel, lendErr := worktree.LendPlanDoc(acq.Path, taskDoc)
	if lendErr != nil {
		log.Printf("warning: dispatch: task=%d could not lend the plan doc into %s: %v", c.ID, acq.Path, lendErr)
	}
	// Returned on EVERY exit path — done, blocked, review, stage failure. The
	// dashboard renders the workspace copy's `## Completion Report` and nothing
	// else, so a report that stays in the worktree is work that shipped reading
	// as "no summary of the work written". The defer is what makes "every path"
	// true without auditing each return. A daemon restart is the one exit no defer
	// survives; adoption and the startup heal take the same trip through
	// returnOrphanOutput (adopt.go).
	defer s.returnRunOutput(c.ID, fmt.Sprintf("dispatch task=%d", c.ID), acq.Path, docRel, taskDoc)

	stages := pb.stages

	// resolution is what every stage of this task runs under — the Claude account
	// and the project's estate — resolved ONCE from the PROJECT path by admit (the
	// same value the quota gate checked). It is not resolved at the spawn site:
	// that runs with cwd=acq.Path (the worktree), which says nothing about the
	// project. An unbound project resolves to no account = no config-dir delta.
	// Read once rather than per stage: every stage of one playbook belongs to the
	// same project, and a re-read mid-chain could split one task across two
	// accounts if the operator rebinds while it runs.

	// SettingsFile lends the project's own .claude/settings.json when repoRoot
	// resolved this run into a SUB-repo of a multi-repo project: that worktree
	// carries no settings of its own, so the plugin stack — including whatever
	// ships c.Agent — would otherwise be silently unreachable and the run would
	// proceed as an unresolved @mention rather than fail (phaserun and planrun
	// guard the same case via repopath.InheritedSettings). "" in the common
	// single-repo case, where the worktree IS a checkout of the project.
	lent := repopath.InheritedSettings(c.ProjectPath, repoRoot, acq.Path)
	if lent != "" {
		log.Printf("dispatch: task=%d inheriting project settings %s (worktree is a checkout of %s)",
			c.ID, lent, repoRoot)
	}
	// The admitted estate's EstateKeys through --settings (internal/runsettings),
	// composed beside the resolution and for the same once-per-playbook reason:
	// a lent file goes verbatim and the estate fills only the keys it lacks. No
	// admitted estate ⇒ the lent value unchanged ("" in the common case), exactly
	// as before.
	settingsFile := runsettings.Compose("dispatch", resolution, runsettings.Inputs{Fallback: lent})
	note := repoNote(repoRoot, c.ProjectPath, acq.Path)

	var prevOutput string
	for i, st := range stages {
		last := i == len(stages)-1

		uuid := firstUUID
		if i > 0 {
			uuid = s.UUID()
			s.bindUUID(c.ID, uuid)
		}

		// Render this stage's body with the per-run var map, then append the
		// execution contract (appended to EVERY stage regardless of playbook).
		vars := playbooks.Vars{
			TaskPrompt:          buildDispatchPrompt(c),
			StartPoint:          acq.StartPoint,
			Branch:              acq.Branch,
			TaskID:              c.ExternalID,
			FileScope:           scopeText(c.FileScope),
			PreviousStageOutput: prevOutput,
			TaskDoc:             docRel,
		}
		prompt := note + BuildStagePromptDoc(playbooks.Render(st.body, vars), acq.Branch, c.ExternalID, docRel, c.FileScope)
		if i == 0 {
			// Record the exact text the runner is about to see, so the card can
			// answer "what was this task actually told?" — the body, the
			// provenance block, the rendered recipe stage and the contract, as
			// one string. First stage only: it is the one that carries the task.
			s.recordDispatchedPrompt(c.ID, prompt)
		}
		// Model precedence, most specific first: the card's own override, then the
		// recipe's declared model, then the router's pick (active mode only), then
		// the global default. The recipe step is what makes the `model:`
		// frontmatter knob real — it parsed and rendered as a UI chip since phase 13
		// while dispatch ignored it, so the chip named a model no run ever used.
		// stageModel owns the ladder so the route record names exactly the model
		// this spawn gets.
		model, _ := stageModel(c, pb)
		// Agent is carried, never applied: ClaudeRunner.agentPrompt owns the single
		// "@<agent>: " prefix site. Every stage of a playbook runs as the same agent
		// — the selection belongs to the card, not to one recipe step. The same
		// holds for the permission mode: it is the recipe's, so every stage of the
		// chain gets it ("" ⇒ the runner falls back to the global knob) — and for
		// the effort: the router's pick when active, else "" so the runner resolves
		// SWARMERY_DISPATCH_EFFORT → DefaultEffort exactly as before.
		//
		// Every stage spawns under the task's ONE reservation: the grant admit
		// reserved, read after this stage's uuid was bound to it.
		spec := RunSpec{Prompt: prompt, SessionUUID: uuid, Cwd: acq.Path, Model: model,
			Effort: stageEffort(pb),
			Agent:  c.Agent.String, Resolution: resolution, PermissionMode: pb.permissionMode,
			SettingsFile: settingsFile, Grant: s.spawnGrant(c.ID)}

		run, err := s.runStage(spec)
		if err != nil {
			// Process never ran (PATH miss / fork failure) on this stage → surface +
			// stop; keep the worktree for inspection. Name the stage on a multi-stage
			// playbook so the error points at where the chain broke.
			s.finishError(c.ID, s.stageErr(stages, st.name, "runner start: "+err.Error()))
			return
		}

		// Reconcile the explicit task↔session link for THIS stage's session (all
		// stage sessions land in task_sessions; the primary session_id sticks to
		// the first that ingests).
		s.linkSession(c.ID, uuid)
		// And to the card's MICRO-PLAN, which is a different task row: the Plans page
		// reads task_sessions for the workspace task, so without this second link the
		// micro-plan renders with no session that ever ran it — the same blindness
		// phase 3 fixed for phase and plan runs. Parks silently until wsingest has
		// ingested the dir; every later stage exit retries, and wsingest's own
		// reconcile pass converges the rest.
		s.linkMicroPlanSession(c.ID, uuid)

		// Sentinel classification runs FIRST on any stage exit — an honest BLOCKED /
		// PREMISE-STALE / NO-OP reply is authoritative regardless of exit code and
		// stops the chain immediately (no point running later stages).
		sentinel := s.classifyLastTurn(uuid)
		switch sentinel.Kind {
		case "done":
			// A done sentinel is a CLAIM, not proof. PREMISE STALE / NO-OP / DUPLICATE
			// (prompt.go doneSentinels) all mean "no work was needed" — the one path
			// where an agent closes a task without producing anything, and the cheapest
			// path available to it. On the live database 5 of 5 dispatched tasks took it
			// (all PREMISE STALE), which is exactly why verify_verdict was NULL for all
			// 74 tasks and verification_runs sat at 0 with the trigger enabled.
			//
			// BEFORE finishDone, not after: finishDone nulls tasks.worktree_path and
			// verification memoizes on the worktree tree hash, so the reverse order
			// grades nothing while looking correct. Pinned by
			// TestDoneSentinelPokesVerifyBeforeWorktreeCleared.
			s.pokeVerify(c.ID)
			s.finishDone(c, sentinel.Line)
			// exitRun's poke: a completed task may unblock dependents (FN-3895)
			return
		case "blocked":
			s.finishBlocked(c.ID, sentinel.Line)
			return
		}

		if !last {
			// A non-final stage must succeed before the next one runs. A nonzero exit
			// or timeout stops the chain with a stage-scoped error (the worktree is
			// kept for review). Verification is NOT poked — the work is incomplete.
			if run.ExitCode != 0 {
				s.finishReview(c.ID, s.stageErr(stages, st.name, stageExitMsg(run, s.Cfg.RunTimeout)))
				return
			}
			// Carry this stage's last assistant text into the next stage as
			// {previous_stage_output}. Missing transcript ⇒ empty (best-effort).
			prevOutput = s.lastAssistantText(uuid)
			continue
		}

		// FINAL stage, no sentinel: the classic exit-code routing. Exit 0 →
		// in_review clean; nonzero/timeout → in_review with the error surfaced.
		s.finishReview(c.ID, stageExitMsg(run, s.Cfg.RunTimeout))
		// A no-sentinel landing produced gradeable work on the swarm/<id> branch:
		// poke auto-verification NOW, while the worktree is still live. Non-blocking
		// + nil-safe; a nonzero exit still gets graded (verify → INCONCLUSIVE if
		// nothing gradeable). The verifier resolves this task's playbook verify knob
		// itself (strict/normal/off) from the tasks.playbook column at grade time.
		s.pokeVerify(c.ID)
		return
	}
}

// exitRun frees the run's slot and only then asks for a scheduling pass, so
// the pass sees the capacity this run just gave back.
func (s *Service) exitRun(id int64) { s.clearActive(id); s.Poke() }

// runStage runs one stage's headless process to completion, bounded by the
// per-run timeout, and returns its Run (a timeout is an outcome, not an error).
func (s *Service) runStage(spec RunSpec) (*Run, error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.Cfg.RunTimeout)
	defer cancel()
	return s.Run.Start(ctx, spec)
}

// stageErr scopes an error message to the failing stage's name ONLY for a
// multi-stage playbook — a single-stage run keeps the bare message so its
// dispatch_error is identical to pre-playbook behavior.
func (s *Service) stageErr(stages []resolvedStage, name, msg string) string {
	if len(stages) <= 1 {
		return msg
	}
	return "stage " + name + " failed: " + msg
}

// stageExitMsg renders the dispatch_error for a stage's exit ("" on clean exit 0,
// a timeout note, or "session exited N: <stderr>"). Shared by the mid-chain and
// final-stage routing so the wording matches the single-stage path exactly.
func stageExitMsg(run *Run, timeout time.Duration) string {
	if run.ExitCode == 0 {
		return ""
	}
	if run.TimedOut {
		return "run timed out after " + timeout.String()
	}
	msg := "session exited " + itoa(run.ExitCode)
	if run.Stderr != "" {
		msg += ": " + run.Stderr
	}
	return msg
}

// returnRunOutput brings a run's written summary home — the ONE return trip both
// the normal exit (runPlaybook's defer) and an orphan (returnOrphanOutput) take.
//
// With a lent plan doc (docRel != "") the worktree copy goes back over the
// workspace document via worktree.ReturnPlanDocLogged. A card WITHOUT one has no
// workspace file to return, so the contract points it at worktree.ReportPath
// instead and this reads that back onto the card. Both halves run on the blocked
// path too: the contract asks for a report there, and the report about why work
// stopped is the one most worth not losing. Instructing an agent to write a file
// nobody reads would be worse than saying nothing.
func (s *Service) returnRunOutput(id int64, what, wtPath, docRel, taskDoc string) {
	if docRel == "" {
		s.collectDoclessReport(id, wtPath)
		return
	}
	worktree.ReturnPlanDocLogged(what, wtPath, docRel, taskDoc)
}

// collectDoclessReport moves the worktree's report file onto the card's
// result_note — the field the board renders as the card's summary. Best-effort
// by construction: an agent that wrote no report still shipped its commits, and
// this must never be able to fail a run.
//
// An existing note is kept and the report appended below it, because the note
// may already hold an honest-exit sentinel line (NO-OP:, PREMISE STALE:) which
// is the more precise statement of what happened. The two are complementary:
// the sentinel says how the run ended, the report says what it did.
func (s *Service) collectDoclessReport(id int64, worktreePath string) {
	report := worktree.CollectReport(worktreePath)
	if report == "" {
		return
	}
	if _, err := s.DB.Exec(`
		UPDATE tasks
		   SET result_note = CASE
		         WHEN result_note IS NULL OR result_note = '' THEN ?
		         ELSE result_note || char(10) || char(10) || ?
		       END
		 WHERE id = ?`, report, report, id); err != nil {
		log.Printf("warning: dispatch: task=%d report not collected from %s: %v", id, worktreePath, err)
		return
	}
	log.Printf("dispatch: task %d — collected %d-byte report from %s", id, len(report), worktree.ReportPath)
}

// pokeVerify triggers auto-verification for a task when a Verifier is attached.
// A nil-safe wrapper so the exit path can call it unconditionally (nil ⇒ no-op,
// keeping dispatch unit tests hermetic).
func (s *Service) pokeVerify(id int64) {
	if s.Verifier != nil {
		s.Verifier.Poke(id)
	}
}

// finishReview moves a run to in_review (the normal end state), setting or
// clearing dispatch_error. The worktree is KEPT (verification + the user need
// it; removal happens on the done/archived transition via RemoveWorktreeFor).
func (s *Service) finishReview(id int64, errMsg string) {
	if _, err := s.DB.Exec(`
		UPDATE tasks SET board_column='in_review', status='needs_review',
		                 dispatch_error=NULLIF(?, ''), column_moved_at=?
		 WHERE id=? AND source='queue'`, errMsg, s.ts(), id); err != nil {
		log.Printf("error: dispatch: finish review (task %d): %v", id, err)
		return
	}
	s.notify(id)
}

// finishError is finishReview with a guaranteed error (start failure).
func (s *Service) finishError(id int64, errMsg string) { s.finishReview(id, errMsg) }

// finishDone moves a sentinel-done task straight to done, records the sentinel
// line as result_note, closes the card's micro-plan with that line as evidence
// (recordSentinelEvidence + TickCardMicroPlan), and removes the worktree (no
// review needed — the model declared no change).
func (s *Service) finishDone(c candidate, line string) {
	var branch, wtpath sql.NullString
	_ = s.DB.QueryRow(`SELECT branch, worktree_path FROM tasks WHERE id=?`, c.ID).
		Scan(&branch, &wtpath)
	if _, err := s.DB.Exec(`
		UPDATE tasks SET board_column='done', status='done',
		                 result_note=?, dispatch_error=NULL, finished_at=?, column_moved_at=?,
		                 worktree_path=NULL
		 WHERE id=? AND source='queue'`, line, s.ts(), s.ts(), c.ID); err != nil {
		log.Printf("error: dispatch: finish done (task %d): %v", c.ID, err)
		return
	}
	// The card's own micro-plan gets its evidence BEFORE the ticks: a no-change
	// close is only honest with the reason written down, and TickCardMicroPlan
	// refuses a blank report.
	doc := s.recordSentinelEvidence(c.ID, wtpath.String, line)
	// Board says done — check the phase doc's remaining acceptance boxes so plan
	// progress follows (a sentinel exit like PREMISE STALE never touched the doc).
	if n, err := wsingest.TickPhaseChecklist(s.DB, c.ID); err != nil {
		log.Printf("warn: dispatch: tick phase checklist (task %d): %v", c.ID, err)
	} else if n > 0 {
		log.Printf("dispatch: task %d done — ticked %d phase checkbox(es)", c.ID, n)
	}
	if n, err := wsingest.TickCardMicroPlan(s.DB, c.ID); err != nil {
		log.Printf("warn: dispatch: tick card micro-plan (task %d): %v", c.ID, err)
	} else if n > 0 {
		log.Printf("dispatch: task %d done — ticked %d micro-plan checkbox(es)", c.ID, n)
	}
	// Keep the lent copy in step with what was just written: runPlaybook's deferred
	// returnRunOutput copies it back over the workspace doc, and a worktree whose
	// removal failed would otherwise hand back the pre-tick text and erase both the
	// evidence and the ticks. A torn-down worktree holds no copy (a no-op).
	if doc != "" && wtpath.String != "" {
		if _, err := worktree.RelendPlanDoc(wtpath.String, doc); err != nil {
			log.Printf("warn: dispatch: relend micro-plan (task %d): %v", c.ID, err)
		}
	}
	s.removeWorktree(s.resolvedRepoRoot(c.ProjectPath, c.WorkspaceRoot, wtpath.String), wtpath.String, branch.String)
	s.notify(c.ID)
}

// recordSentinelEvidence writes a no-change sentinel into the card micro-plan's
// Completion Report when the executor left it blank, and returns the doc path
// ("" when the card has no micro-plan).
//
// The lent copy is brought home FIRST: finishDone runs before runPlaybook's
// deferred returnRunOutput and removes the worktree, so without this an executor
// that ticked boxes or wrote its own report in the lent copy would lose both —
// and the sentinel line would then stand in for a report that was written. Its
// report wins; the sentinel line is the fallback for the common case where a
// PREMISE STALE / NO-OP / DUPLICATE exit never touched the doc.
func (s *Service) recordSentinelEvidence(id int64, wtPath, line string) string {
	doc, err := wsingest.CardMicroPlanDoc(s.DB, id)
	if err != nil {
		log.Printf("warn: dispatch: resolve card micro-plan (task %d): %v", id, err)
		return ""
	}
	if doc == "" {
		return ""
	}
	if wtPath != "" {
		worktree.ReturnPlanDocLogged(fmt.Sprintf("dispatch task=%d (done)", id),
			wtPath, worktree.LentPlanDocRel(doc), doc)
	}
	blank, err := wsingest.CompletionReportBlank(doc)
	if err != nil {
		log.Printf("warn: dispatch: read card micro-plan report (task %d): %v", id, err)
		return doc
	}
	if !blank {
		return doc
	}
	evidence := "**Outcome: closed without a commit** — the executor ended with `" +
		strings.TrimSpace(line) + "`."
	if err := wsingest.AppendCompletionReport(doc, evidence); err != nil {
		log.Printf("warn: dispatch: write sentinel evidence (task %d): %v", id, err)
	}
	return doc
}

// finishBlocked routes a BLOCKED sentinel back to todo + paused with the line as
// dispatch_error. The worktree is kept (the user resumes after unblocking).
func (s *Service) finishBlocked(id int64, line string) {
	if _, err := s.DB.Exec(`
		UPDATE tasks SET board_column='todo', status='queued',
		                 paused=1, dispatch_error=?, column_moved_at=?
		 WHERE id=? AND source='queue'`, line, s.ts(), id); err != nil {
		log.Printf("error: dispatch: finish blocked (task %d): %v", id, err)
		return
	}
	s.notify(id)
}

// removeWorktree best-effort removes a task's worktree directory, KEEPING the
// swarm/<id> branch (its commits stay reachable for verification + the user). A
// failure is logged but never blocks the state transition. A blank path is a
// no-op (task never got a worktree).
func (s *Service) removeWorktree(repoRoot, wtPath, branch string) {
	if s.Wt == nil || strings.TrimSpace(wtPath) == "" {
		return
	}
	acq := worktree.Acquired{Path: wtPath, Branch: branch}
	if err := s.Wt.Remove(repoRoot, acq, true /* keepBranch */); err != nil {
		log.Printf("warning: dispatch: remove worktree %s: %v", wtPath, err)
	}
}

// RemoveWorktreeFor is the callback the api board-patch flow invokes when a task
// enters done/archived from the board (user-driven), so worktrees are reclaimed
// on the terminal transition the dispatcher does not itself perform. Best-effort;
// clears worktree_path so the row no longer counts as holding a live worktree.
func (s *Service) RemoveWorktreeFor(taskID int64) {
	var repoPath string
	var branch, wtpath, wsRoot sql.NullString
	err := s.DB.QueryRow(`
		SELECT p.path, t.branch, t.worktree_path, w.root_path
		  FROM tasks t JOIN projects p ON p.id=t.project_id
		  LEFT JOIN `+workspaceOnePerProject+` w ON w.project_id = p.id
		 WHERE t.id=? AND t.worktree_path IS NOT NULL`, taskID).Scan(&repoPath, &branch, &wtpath, &wsRoot)
	if errors.Is(err, sql.ErrNoRows) {
		return // no live worktree
	}
	if err != nil {
		log.Printf("error: dispatch: lookup worktree for removal (task %d): %v", taskID, err)
		return
	}
	s.removeWorktree(s.resolvedRepoRoot(repoPath, wsRoot.String, wtpath.String), wtpath.String, branch.String)
	if _, err := s.DB.Exec(`UPDATE tasks SET worktree_path=NULL WHERE id=?`, taskID); err != nil {
		log.Printf("error: dispatch: clear worktree_path (task %d): %v", taskID, err)
	}
}

// ── session link + sentinel read ──

// recordDispatchedPrompt stamps tasks.dispatched_prompt (0066) with the text
// handed to the runner. Best-effort: a failure to record what was said must
// not stop it being said, so the error is logged and the run proceeds.
func (s *Service) recordDispatchedPrompt(taskID int64, prompt string) {
	if _, err := s.DB.Exec(`UPDATE tasks SET dispatched_prompt=? WHERE id=?`, prompt, taskID); err != nil {
		log.Printf("warning: dispatch: task=%d could not record the dispatched prompt: %v", taskID, err)
	}
}

// linkSession reconciles the explicit task↔session link: once the dispatched
// session's transcript is ingested (a sessions row with our uuid exists), write
// task_sessions('explicit') and stamp tasks.session_id. Idempotent. If the row is
// not yet ingested this is a no-op; the next exit/heal pass or a verification run
// re-links. Best-effort — a missing link never blocks state.
//
// The mechanics are runcore's now, shared with phase and plan runs, which had no
// linking at all before. Two things that were local to dispatch stay dispatch's:
// stamping tasks.session_id (a board card has ONE session; an epic row does not),
// and calling this from the exit path at all.
func (s *Service) linkSession(taskID int64, uuid string) {
	sid, linked := runcore.LinkSession(s.DB, Engine, taskID, uuid)
	if !linked {
		return
	}
	runcore.StampPrimarySession(s.DB, Engine, taskID, sid)
}

// classifyLastTurn fetches the linked session's last assistant turn text (by
// uuid) and classifies its sentinel. Returns an empty Sentinel when the session
// or its text is not available (no transcript yet ⇒ fall through to exit-code
// routing).
func (s *Service) classifyLastTurn(uuid string) Sentinel {
	text := s.lastAssistantText(uuid)
	if sent := ClassifySentinel(text); text != "" && sent.Kind != "" {
		// The agent's OWN sentinel wins: it is the more specific account, and a
		// refusal that still managed to write `BLOCKED: …` routes identically.
		return sent
	}
	// No sentinel — but a stop_reason of `refusal` is one all the same
	// (migration 0078). An Opus 5.5 safeguard ends the turn with no sentinel,
	// frequently with no text at all, and `claude -p` still exits 0: the final
	// stage therefore landed in_review as a CLEAN run, and a non-final stage
	// carried an empty {previous_stage_output} into the next billed stage of a
	// chain that cannot progress. Route it to the blocked path the card already
	// has, through the same Sentinel the sentinel reader produces rather than a
	// parallel branch at the call site.
	if detail, ok := runcore.RefusalDetail(
		runcore.LastStopReason(s.DB, uuid), runcore.RefusalCategory(s.DB, uuid)); ok {
		return Sentinel{Kind: "blocked", Line: blockedSentinel + " " + detail}
	}
	return Sentinel{}
}

// lastAssistantText returns a session's final assistant turn text (by uuid), or
// "" when the session/transcript is not (yet) ingested. It feeds both sentinel
// classification and the {previous_stage_output} of the next playbook stage — a
// missing transcript degrades gracefully to an empty carry-forward.
//
// The query itself now lives in runcore.LastAssistantText: phaserun, planrun and
// verify all needed the same read for the completion loop (phase 3), and this
// was the copy they would otherwise have been cloned from. The method stays as a
// one-line adapter so dispatch's two call sites keep reading as dispatch code.
func (s *Service) lastAssistantText(uuid string) string {
	return runcore.LastAssistantText(s.DB, uuid)
}

// ── startup heal ──

// HealStale reclaims tasks left in_progress by a crashed/restarted daemon: move
// them back to todo with a marker so the next Schedule re-admits them
// (provision-heal idiom, scheduler FN semantics). The worktree is kept
// (idempotent re-Acquire reuses it).
//
// "Orphaned" is now PROVEN, not assumed: an executor in its own process group
// outlives a daemon restart, and requeuing its task would put a second executor
// into the worktree the first is still writing in. Survivors are adopted instead
// (adopt.go) — the slot is held until their process exits, and the existing
// evidence-based HealDeadProcess reclaims the task once procwatch sees it die.
func (s *Service) HealStale() error {
	adopted, err := s.adoptSurvivors()
	if err != nil {
		// Best-effort: a failed probe must not leave tasks stuck in_progress.
		log.Printf("error: swarmery dispatch: adoption probe: %v", err)
	}
	// A run that died WITH the previous daemon never ran runPlaybook's return
	// defer either, and the re-admission this requeue leads to lends the stale
	// workspace doc back over the report it left behind — so bring it home first.
	s.returnHealedOutput(adopted)
	// worktree_path IS NOT NULL is the dispatcher-OWNERSHIP guard, and it is load
	// bearing: source='queue' alone stopped meaning "a dispatcher run" once
	// internal/taskcap began minting captured session cards on the board with that
	// same source. A card the user ACCEPTED (triage → in_progress) has no worktree
	// and no run behind it, so requeuing it here would stamp a bogus
	// dispatch_error='daemon restart' on it AND hand it to candidates() — which
	// selects exactly source='queue' AND board_column='todo' — turning every daemon
	// restart into a silent auto-dispatch of work the user only agreed to look at.
	//
	// worktree_path, NOT origin, is the discriminator. origin is immutable by design
	// (api/tasks_board.go refuses to patch origin/capture_key/origin_session_id
	// because capture_key is 0048's permanent idempotency key), so a captured card
	// the user reworks (in_review → todo) and the dispatcher then re-admits is
	// genuinely dispatcher-owned while still reading origin='session'; guarding on
	// origin would strand that row in_progress forever after a crash. admit() writes
	// worktree_path in the SAME UPDATE as board_column='in_progress', so a
	// dispatcher-owned row is never transiently NULL here, and this predicate makes
	// the healed set exactly liveWorktreeCount's live set. It is the mirror of the
	// `worktree_path IS NULL` guard capture uses for the same disjointness.
	//
	// The survivors are excluded by runcore.HealExcluding, which owns the one rule
	// three engines each re-derived: `NOT IN ()` is invalid SQL and `x NOT IN (NULL)`
	// is never true, so the clause may only exist when there is something to exclude.
	n, err := runcore.HealExcluding(s.DB, `UPDATE tasks
		   SET board_column='todo', status='queued', dispatch_error='daemon restart',
		       column_moved_at=?
		 WHERE source='queue' AND board_column='in_progress'
		   AND worktree_path IS NOT NULL`, "id", adopted, s.ts())
	if err != nil {
		return err
	}
	if n > 0 {
		log.Printf("swarmery dispatch: healed %d stuck in_progress task(s) to todo", n)
	}
	return nil
}

// HealDeadProcess requeues a dispatcher-owned task whose process is PROVABLY gone.
//
// Deliberately narrower than HealStale in its evidence and wider in its reach.
// HealStale runs once at boot and cannot tell a long-lived run from a dead one, so
// it is restricted to in_progress and to that single moment. This one acts only on
// evidence — procwatch observed the process itself and wrote proc_state='dead'
// (internal/procwatch/ticker.go:82-85) — and can therefore also reclaim a task
// parked in 'triage', which is where every stuck task in the live database actually
// sits and which HealStale's predicate never sees.
//
// source='queue' is not a convenience filter. A workspace row's status is a
// projection of the workspace artifacts and is rewritten by internal/wsingest on
// the next scan, so writing it here would be a silent write-then-revert loop that
// reads as success in the data. Deriving a verdict for those rows is
// internal/staleness's job; acting on them is nobody's.
//
// NULL and 'unknown' proc_state are NOT evidence of death and must never match:
// Fusion's first stuck-task detector was "structurally blind to EPHEMERAL EXECUTOR
// agents" and killed everything running longer than ~30 minutes. Absence of a
// liveness signal is absence of evidence.
//
// Does not Poke: healing is a state change, scheduling is the caller's decision —
// the same split HealStale already keeps. Folding a Poke in here also made the
// reclaim untestable, because the scheduler ran the reclaimed task to completion
// before the assertion could observe the requeue.
func (s *Service) HealDeadProcess() error {
	rows, err := s.DB.Query(`
		SELECT t.id, t.external_id, p.path, t.retry_count, t.progress_high_water
		  FROM tasks t JOIN projects p ON p.id = t.project_id
		 WHERE t.source='queue' AND t.status='running'
		   AND t.dispatch_session_uuid IS NOT NULL
		   AND EXISTS (SELECT 1 FROM sessions ds
		                WHERE ds.session_uuid = t.dispatch_session_uuid
		                  AND ds.proc_state = ?)`, procwatch.StateDead)
	if err != nil {
		return err
	}
	type reclaim struct {
		id         int64
		externalID string
		repoRoot   string
		retryCount int
		highWater  int
	}
	var pending []reclaim
	for rows.Next() {
		var r reclaim
		var extID, path sql.NullString
		if err := rows.Scan(&r.id, &extID, &path, &r.retryCount, &r.highWater); err != nil {
			rows.Close()
			return err
		}
		r.externalID, r.repoRoot = extID.String, path.String
		pending = append(pending, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	var requeued, parked int
	for _, r := range pending {
		observed, ok := s.observedProgress(r.repoRoot, r.externalID)
		switch {
		case !ok:
			// git could not answer. NOT zero progress: treating an unreadable repo as
			// "nothing advanced" would burn the retry budget of a task that may be
			// progressing fine, and the budget's whole purpose is to be spent on
			// evidence. Leave the row exactly as it is and try again next tick.
			log.Printf("dispatch: task %d: progress unreadable, deferring reclaim", r.id)
			continue
		case observed > r.highWater:
			// Advanced since the last observation: record the new mark and give the
			// task another run without charging it a retry.
			if err := s.bumpProgress(r.id, observed); err != nil {
				log.Printf("error: dispatch: bump progress (task %d): %v", r.id, err)
				continue
			}
			if err := s.requeueDead(r.id); err != nil {
				log.Printf("error: dispatch: requeue (task %d): %v", r.id, err)
				continue
			}
			requeued++
		case s.Cfg.MaxNoProgressRetries > 0 && r.retryCount+1 >= s.Cfg.MaxNoProgressRetries:
			// Bound reached with nothing to show. Park rather than requeue — the same
			// terminal shape verify.pauseExhausted uses, and visible to the operator
			// through the existing pause surface. A fourth `status` value would need a
			// consumer in the board's closed column set and in every UI filter; the
			// cycle stopping and saying why is what terminal means here.
			if err := s.parkNoProgress(r.id); err != nil {
				log.Printf("error: dispatch: park no-progress (task %d): %v", r.id, err)
				continue
			}
			parked++
		default:
			if err := s.chargeRetry(r.id); err != nil {
				log.Printf("error: dispatch: charge retry (task %d): %v", r.id, err)
				continue
			}
			if err := s.requeueDead(r.id); err != nil {
				log.Printf("error: dispatch: requeue (task %d): %v", r.id, err)
				continue
			}
			requeued++
		}
	}
	if requeued > 0 || parked > 0 {
		log.Printf("swarmery dispatch: dead-process heal — %d requeued, %d parked without progress",
			requeued, parked)
	}
	return nil
}

// observedProgress counts commits carrying this task's trailer. The bool reports
// whether the count is TRUSTWORTHY: a git failure, a missing worktree manager or a
// blank repo path all yield (0, false), never (0, true). The distinction is the
// point — a zero that means "could not look" must never be spent as evidence that
// nothing happened.
func (s *Service) observedProgress(repoRoot, externalID string) (int, bool) {
	if s.Wt == nil || strings.TrimSpace(repoRoot) == "" || strings.TrimSpace(externalID) == "" {
		return 0, false
	}
	shas, err := s.Wt.CommitsForTask(repoRoot, externalID)
	if err != nil {
		return 0, false
	}
	return len(shas), true
}

// bumpProgress records observed as a high-water mark. MAX(), never assignment: a
// squash or branch reset lowers the observable count, and a mark that followed it
// down would read as fresh progress next pass (Fusion requeue-loop.ts:32).
func (s *Service) bumpProgress(id int64, observed int) error {
	_, err := s.DB.Exec(
		`UPDATE tasks SET progress_high_water = MAX(progress_high_water, ?) WHERE id=?`,
		observed, id)
	return err
}

func (s *Service) chargeRetry(id int64) error {
	_, err := s.DB.Exec(`UPDATE tasks SET retry_count = retry_count + 1 WHERE id=?`, id)
	return err
}

func (s *Service) requeueDead(id int64) error {
	if _, err := s.DB.Exec(`
		UPDATE tasks SET board_column='todo', status='queued',
		                 dispatch_error='dispatch process gone (procwatch: dead)',
		                 column_moved_at=?
		 WHERE id=? AND source='queue'`, s.ts(), id); err != nil {
		return err
	}
	s.notify(id)
	return nil
}

func (s *Service) parkNoProgress(id int64) error {
	marker := fmt.Sprintf("no progress after %d re-dispatch(es)", s.Cfg.MaxNoProgressRetries)
	if _, err := s.DB.Exec(`
		UPDATE tasks SET paused=1, dispatch_error=?, column_moved_at=?
		 WHERE id=? AND source='queue'`, marker, s.ts(), id); err != nil {
		return err
	}
	log.Printf("dispatch: task %d parked: %s", id, marker)
	s.notify(id)
	return nil
}

// ── pause flags ──

// isPaused reports whether a scope row exists and is paused. Absent ⇒ not
// paused. Any read error is treated as "not paused" but logged (a transient DB
// error should not silently park the dispatcher forever; the kill-switch is the
// hard stop).
func (s *Service) isPaused(scope string) bool {
	var paused int
	err := s.DB.QueryRow(`SELECT paused FROM dispatch_pause WHERE scope=?`, scope).Scan(&paused)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	if err != nil {
		log.Printf("error: dispatch: read pause scope %q: %v", scope, err)
		return false
	}
	return paused != 0
}

// lockedDownError is the documented dispatch_error a locked-down project's
// Todo tasks carry (DESIGN.md §2 item 11).
const lockedDownError = "project locked down"

// projectLockedDown reports whether a project's permission preset (fusion phase
// 11) is 'locked-down'. Read via inline SQL — dispatch must not import approvals
// (that package imports ingest/notify, and dispatch stays a leaf of the data
// layer). A missing row ⇒ not locked (the fail-closed default is
// approval-required, which does NOT block dispatch). A read error is logged and
// treated as not-locked (same posture as isPaused): the hard stops are the
// kill-switch/pause, and a locked-down project has zero compiled auto-approve
// rules so nothing can auto-approve regardless of this gate.
func (s *Service) projectLockedDown(projectID int64) bool {
	var preset string
	err := s.DB.QueryRow(
		`SELECT preset FROM project_permission_presets WHERE project_id = ?`, projectID).Scan(&preset)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	if err != nil {
		log.Printf("error: dispatch: read preset for project %d: %v", projectID, err)
		return false
	}
	return preset == "locked-down"
}

// stampLockedDown records the locked-down error on a Todo task — but only when
// it is not already set, so a locked project does not re-emit task_updated on
// every poll pass (the row is already parked in todo; nothing changed).
func (s *Service) stampLockedDown(id int64) {
	var cur sql.NullString
	if err := s.DB.QueryRow(`SELECT dispatch_error FROM tasks WHERE id=?`, id).Scan(&cur); err != nil {
		log.Printf("error: dispatch: read dispatch_error (task %d): %v", id, err)
		return
	}
	if cur.Valid && cur.String == lockedDownError {
		return // already stamped — stay quiet
	}
	s.failAdmission(id, lockedDownError)
}

// SetPause upserts a pause row for a scope. Exposed for the api pause endpoint.
func (s *Service) SetPause(scope string, paused bool) error {
	_, err := s.DB.Exec(`
		INSERT INTO dispatch_pause(scope, paused, updated_at) VALUES(?,?,?)
		ON CONFLICT(scope) DO UPDATE SET paused=excluded.paused, updated_at=excluded.updated_at`,
		scope, boolToInt(paused), s.ts())
	return err
}

// Status is the GET /api/dispatch snapshot.
type Status struct {
	Enabled       bool     `json:"enabled"`      // kill-switch state
	GlobalPaused  bool     `json:"globalPaused"` // durable global pause flag
	MaxConcurrent int      `json:"maxConcurrent"`
	MaxWorktrees  int      `json:"maxWorktrees"`
	ActiveRuns    int      `json:"activeRuns"`   // live BOARD runs in this process
	FreeSlots     int      `json:"freeSlots"`    // maxConcurrent - activeRuns (>=0)
	PausedScopes  []string `json:"pausedScopes"` // every currently-paused scope

	// MaxRuns/RunsInFlight/RunSlots describe the DAEMON-WIDE budget (the session
	// cap in force: the stored sessions.max, else SWARMERY_MAX_RUNS, else 4 — read
	// live, so a settings change shows on the next poll), which board, phase and
	// plan runs share; RunSlots carries each holder's kind and share of the pool
	// (GET /api/resource-pool has the whole pool). Without them the
	// board's own numbers explain nothing when admission stalls: activeRuns 0 and
	// freeSlots 2 while nothing starts is exactly what a machine full of phase runs
	// looks like from here. RunSlots lists every holder so the answer is visible
	// rather than inferable.
	MaxRuns      int                `json:"maxRuns"`
	RunsInFlight int                `json:"runsInFlight"`
	RunSlots     []runcore.SlotInfo `json:"runSlots"`
}

// Snapshot builds the status DTO.
func (s *Service) Snapshot() (Status, error) {
	active := s.activeCount()
	free := s.Cfg.MaxConcurrent - active
	if free < 0 {
		free = 0
	}
	st := Status{
		Enabled:       s.Cfg.Enabled,
		GlobalPaused:  s.isPaused("global"),
		MaxConcurrent: s.Cfg.MaxConcurrent,
		MaxWorktrees:  s.Cfg.MaxWorktrees,
		ActiveRuns:    active,
		FreeSlots:     free,
		PausedScopes:  []string{},
		MaxRuns:       s.Slots.Max(),
		RunsInFlight:  s.Slots.Count(),
		RunSlots:      s.Slots.Snapshot(),
	}
	rows, err := s.DB.Query(`SELECT scope FROM dispatch_pause WHERE paused=1 ORDER BY scope`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var scope string
		if err := rows.Scan(&scope); err != nil {
			return st, err
		}
		st.PausedScopes = append(st.PausedScopes, scope)
	}
	return st, rows.Err()
}

// ProjectScope renders the durable pause-scope key for a project id
// ("project:<id>"). Exported so the api pause endpoint builds the same key.
func ProjectScope(projectID int64) string { return "project:" + itoa64(projectID) }
