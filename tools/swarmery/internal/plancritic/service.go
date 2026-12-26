package plancritic

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// DefaultTimeout is one critic run's wall clock when Service.Timeout is unset.
const DefaultTimeout = 10 * time.Minute

// Start errors.
var (
	// ErrRunning: the wizard already has a running critic (the database's
	// unique partial index said so).
	ErrRunning = errors.New("a critic is already running for this wizard")
	// ErrWizardNotFound: no planning_sessions row (or no project) for the id.
	ErrWizardNotFound = errors.New("planning wizard not found")
	// ErrNoPlanDir: the wizard has not written a plan dir yet.
	ErrNoPlanDir = errors.New("the wizard has no plan dir yet")
)

// View is the newest critique with whether its plan files changed since it
// started (SC-7).
type View struct {
	Row
	Stale bool `json:"stale"`
}

// Service starts critics, cancels them and reads their outcome. Every field but
// DB and Run is optional.
type Service struct {
	DB   *sql.DB
	Run  verify.Runner
	UUID func() string    // session uuid (nil ⇒ runcore.NewUUID)
	Go   func(func())     // async seam (nil ⇒ a goroutine)
	Now  func() time.Time // clock (nil ⇒ time.Now)
	// Notify is called with the wizard id when a critique starts or settles.
	Notify func(wizardID int64)
	// Requests and Slots give the run an unpooled grant listed under the pool's
	// unpooled sessions, as the planner's own run gets (planning.Service.runGrant).
	Requests func(kind string, override *runcore.Share) runcore.Request
	Slots    *runcore.Slots
	// DaemonPort is the port the daemon-API rule and deny patterns name.
	DaemonPort int
	// Timeout is one run's wall clock (0 ⇒ DefaultTimeout).
	Timeout time.Duration

	mu     sync.Mutex
	active map[int64]activeRun // wizard id → its running critic
}

// activeRun is a running critic's cancel, tagged with its critique id so a run
// that settles late removes only its own entry, never a newer run's.
type activeRun struct {
	id     int64
	cancel context.CancelFunc
}

// Start begins a critique of the wizard's plan dir and returns its running row.
// The run itself happens through Go; its outcome lands on the row.
func (s *Service) Start(wizardID int64) (Row, error) {
	root, planDir, err := s.target(wizardID)
	if err != nil {
		return Row{}, err
	}
	hash, _ := hashDir(planDir) // an unreadable dir hashes "" and reads stale later
	uuid := s.uuid()
	now := s.ts()
	id, err := insertRunning(s.DB, wizardID, uuid, planDir, hash, now)
	if err != nil {
		return Row{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.active == nil {
		s.active = map[int64]activeRun{}
	}
	s.active[wizardID] = activeRun{id: id, cancel: cancel}
	s.mu.Unlock()
	s.notify(wizardID)

	spec := s.spec(root, planDir, uuid)
	s.spawn(func() { s.run(ctx, cancel, id, wizardID, spec) })
	return Row{ID: id, WizardID: wizardID, SessionUUID: uuid, Status: StatusRunning,
		PlanDir: planDir, PlanHash: hash, Taken: []int{}, CreatedAt: now}, nil
}

// Cancel stamps the wizard's running critique cancelled, then stops its process.
// The stamp comes first so the run's finish (a compare-and-set on running)
// cannot overwrite it. It reports whether anything was cancelled.
func (s *Service) Cancel(wizardID int64) bool {
	stamped, err := cancelRunning(s.DB, wizardID, s.ts())
	if err != nil {
		log.Printf("warning: plancritic: cancel wizard=%d: %v", wizardID, err)
	}
	s.mu.Lock()
	a, ok := s.active[wizardID]
	s.mu.Unlock()
	if ok {
		a.cancel()
	}
	if stamped {
		s.notify(wizardID)
	}
	return stamped
}

// Latest is the wizard's newest critique, nil when it has none. Stale is true
// when the plan dir's files differ from those the critic started on, or the dir
// can no longer be read.
func (s *Service) Latest(wizardID int64) (*View, error) {
	r, err := newest(s.DB, wizardID)
	if err != nil || r == nil {
		return nil, err
	}
	now, err := hashDir(r.PlanDir)
	return &View{Row: *r, Stale: err != nil || r.PlanHash == "" || now != r.PlanHash}, nil
}

// FailInterrupted fails every critique still marked running. The daemon calls
// it at startup, when no critic process of its own can be alive.
func (s *Service) FailInterrupted() (int64, error) {
	return failInterrupted(s.DB, s.ts())
}

// target resolves the wizard's project root and absolute plan dir.
func (s *Service) target(wizardID int64) (root, planDir string, err error) {
	var dir, path sql.NullString
	err = s.DB.QueryRow(`SELECT w.plan_dir, p.path FROM planning_sessions w
		JOIN projects p ON p.id = w.project_id WHERE w.id = ?`, wizardID).Scan(&dir, &path)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrWizardNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("read wizard %d: %w", wizardID, err)
	}
	root = strings.TrimSpace(path.String)
	if root == "" {
		return "", "", ErrWizardNotFound
	}
	planDir = strings.TrimSpace(dir.String)
	if planDir == "" {
		return "", "", ErrNoPlanDir
	}
	if !filepath.IsAbs(planDir) {
		planDir = filepath.Join(root, planDir)
	}
	return root, filepath.Clean(planDir), nil
}

// spec is the read-only run of one critic, shaped like the plan branch review's
// (internal/phaserun/plan_review.go): a new session, read tools only, Bash and
// the daemon's API denied.
func (s *Service) spec(root, planDir, uuid string) verify.RunSpec {
	resolution := claudeacct.Resolve(root)
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return verify.RunSpec{
		Prompt:          BuildPrompt(root, planDir, s.DaemonPort),
		SessionUUID:     uuid,
		Cwd:             root,
		Model:           verify.DefaultModel,
		Resolution:      resolution,
		SettingsFile:    runsettings.Compose("review", resolution, runsettings.Inputs{}),
		AllowedTools:    verify.ReadOnlyTools(),
		PermissionEnv:   verify.ReviewPermEnv,
		DisallowedTools: append([]string{"Bash"}, verify.DaemonDenyPatterns(s.DaemonPort)...),
		Timeout:         timeout,
	}
}

// run spawns the critic, maps its end onto an outcome and settles the row.
func (s *Service) run(ctx context.Context, cancel context.CancelFunc, id, wizardID int64, spec verify.RunSpec) {
	o := outcome{status: StatusFailed}
	defer func() {
		if p := recover(); p != nil {
			o = outcome{status: StatusFailed, detail: fmt.Sprintf("the critic run panicked: %v", p)}
			log.Printf("error: plancritic: wizard=%d critique=%d panicked: %v", wizardID, id, p)
		}
		cancel()
		s.mu.Lock()
		if a, ok := s.active[wizardID]; ok && a.id == id {
			delete(s.active, wizardID)
		}
		s.mu.Unlock()
		changed, err := finish(s.DB, id, o, s.ts())
		if err != nil {
			log.Printf("error: plancritic: wizard=%d critique=%d: %v", wizardID, id, err)
		}
		if changed {
			s.notify(wizardID)
		}
	}()

	grant, untrack := s.grant(wizardID, spec.SessionUUID)
	spec.Grant = grant
	defer untrack()
	run, err := s.Run.Run(ctx, spec)
	o = conclude(run, err)
}

// conclude maps a finished run onto the row's outcome.
func conclude(run *verify.Run, err error) outcome {
	switch {
	case err != nil:
		return outcome{status: StatusFailed, detail: "the critic could not run: " + err.Error()}
	case run == nil:
		return outcome{status: StatusFailed, detail: "the critic could not run: no result"}
	case run.TimedOut:
		return outcome{status: StatusFailed, rawReply: run.Output, detail: "the critic timed out after " + run.Duration.Round(time.Second).String()}
	case run.ExitCode != 0:
		return outcome{status: StatusFailed, rawReply: run.Output,
			detail: "the critic exited " + strconv.Itoa(run.ExitCode) + ": " + strings.TrimSpace(run.Stderr)}
	}
	c, perr := Parse(run.Output)
	if perr != nil {
		return outcome{status: StatusFailed, rawReply: run.Output, detail: "the critic's reply is unreadable: " + perr.Error()}
	}
	return outcome{status: StatusDone, critique: c, rawReply: run.Output}
}

// grant copies planning.Service.runGrant: an unpooled "planning" grant keyed
// plan-critic:<wizard id>, listed while the run lasts.
func (s *Service) grant(wizardID int64, uuid string) (*runcore.Grant, func()) {
	if s.Requests == nil {
		return nil, func() {}
	}
	req := s.Requests(poolcfg.KindPlanning, nil)
	req.Key, req.UUID = "plan-critic:"+strconv.FormatInt(wizardID, 10), uuid
	g := runcore.UnpooledGrant(req)
	if s.Slots == nil {
		return &g, func() {}
	}
	return &g, s.Slots.TrackUnpooled(g)
}

func (s *Service) uuid() string {
	if s.UUID != nil {
		return s.UUID()
	}
	return runcore.NewUUID()
}

func (s *Service) ts() string {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	return now().UTC().Format(time.RFC3339)
}

func (s *Service) spawn(fn func()) {
	if s.Go != nil {
		s.Go(fn)
		return
	}
	go fn()
}

func (s *Service) notify(wizardID int64) {
	if s.Notify != nil {
		s.Notify(wizardID)
	}
}

// hashDir is sha256 over the sorted relative paths and contents of the regular
// files under dir. Symlinks and other non-regular entries are skipped.
func hashDir(dir string) (string, error) {
	if dir == "" {
		return "", errors.New("no plan dir")
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			return "", err
		}
		body, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), len(body))
		h.Write(body)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
