// Package selfupdate rebuilds a daemon that was built from source from the
// newest main, at the operator's request (Settings → Updates).
//
// It never touches the operator's checkout: it keeps a clone of its own under
// ~/.swarmery/source, with only the files the build reads. So uncommitted work
// and a checked-out feature branch are out of the picture, and the daemon can
// only ever be rebuilt from main.
//
// The rebuild is the ordinary `make install`: build first, then swap the binary
// and restart the service. A build that fails changes nothing.
//
// A daemon whose commit is not in main, or that was built with uncommitted
// changes, is not offered an update: it would lose that code.
package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procgroup"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// RepoURL is where new code comes from.
const RepoURL = "https://github.com/atretyak1985/swarmery.git"

// State says whether there is something to update to. Stable wire values.
type State string

const (
	// StateRelease: a release build; the desktop app updates it.
	StateRelease State = "release"
	// StateUnknown: main was never read.
	StateUnknown State = "unknown"
	// StateOwnCode: built from a commit main does not have, or with uncommitted
	// changes.
	StateOwnCode   State = "own_code"
	StateUpToDate  State = "up_to_date"
	StateAvailable State = "available"
)

// Cause says why the last update did not finish. Stable wire values.
type Cause string

const (
	CauseNetwork Cause = "network"
	CauseBuild   Cause = "build"
	CauseRestart Cause = "restart"
)

// Status is a snapshot for the dashboard.
type Status struct {
	State State
	// Commits is how many commits in main change the daemon since this build;
	// Subjects are the newest few of them.
	Commits     int
	Subjects    []string
	CheckedAt   time.Time
	CheckFailed bool
	Running     bool
	Cause       Cause
	LogPath     string
}

// ErrBusy and ErrNothing are Start's refusals.
var (
	ErrBusy    = errors.New("an update is already running")
	ErrNothing = errors.New("there is nothing to update to")
)

// The files the build reads. docs/ also holds hundreds of MB of video.
var sparsePatterns = []string{"/tools/swarmery/", "/scripts/", "/docs/*.md", "/docs/uk/"}

// Commits that change any of these change the daemon.
var daemonPaths = []string{
	"tools/swarmery", ":(glob)docs/*.md", "docs/uk",
	"scripts/tests/cc-channel-probe.sh", "scripts/tests/fixtures/cc-channel-probe",
}

const (
	maxSubjects    = 5
	checkTimeout   = 3 * time.Minute // the first check clones
	installTimeout = 30 * time.Minute
	restartGrace   = time.Minute
)

// Service owns the clone and at most one update at a time.
type Service struct {
	Repo    string // RepoURL outside tests
	Dir     string // the clone
	LogPath string
	Build   string // version.String() of the running daemon

	restartGrace time.Duration

	work sync.Mutex // held while git or make works in Dir
	mu   sync.Mutex // guards st
	st   Status
}

// New returns the service for a daemon reporting build, installed under home.
func New(home, build string) *Service {
	s := &Service{
		Repo:         RepoURL,
		Dir:          filepath.Join(home, ".swarmery", "source"),
		LogPath:      filepath.Join(home, ".swarmery", "logs", "update.log"),
		Build:        build,
		restartGrace: restartGrace,
	}
	s.st.State = StateUnknown
	if releaseBuild.MatchString(build) {
		s.st.State = StateRelease
	}
	return s
}

var (
	releaseBuild = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	buildCommit  = regexp.MustCompile(`[-+]g?([0-9a-f]{7,40})(-dirty)?$`)
)

// Status returns the current snapshot.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.st
	st.Subjects = append([]string(nil), s.st.Subjects...)
	st.LogPath = s.LogPath
	return st
}

func (s *Service) set(f func(*Status)) {
	s.mu.Lock()
	f(&s.st)
	s.mu.Unlock()
}

// Check reads main and compares it with this build. A failure is recorded in
// the status and leaves the last known answer in place.
func (s *Service) Check(ctx context.Context) Status {
	if cur := s.Status(); cur.State == StateRelease || cur.Running {
		return cur
	}
	s.work.Lock()
	defer s.work.Unlock()
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	state, commits, subjects, err := s.compare(ctx)
	s.set(func(st *Status) {
		st.CheckFailed = err != nil
		if err == nil {
			st.State, st.Commits, st.Subjects = state, commits, subjects
			st.CheckedAt = time.Now().UTC()
		}
	})
	return s.Status()
}

func (s *Service) compare(ctx context.Context) (State, int, []string, error) {
	if err := s.fetch(ctx); err != nil {
		return "", 0, nil, err
	}
	m := buildCommit.FindStringSubmatch(s.Build)
	if m == nil || m[2] != "" {
		return StateOwnCode, 0, nil, nil
	}
	commit := m[1]
	// Any failure here means main does not contain the commit.
	if _, err := s.git(ctx, "merge-base", "--is-ancestor", commit, "origin/main"); err != nil {
		if ctx.Err() != nil {
			return "", 0, nil, ctx.Err()
		}
		return StateOwnCode, 0, nil, nil
	}
	span := commit + "..origin/main"
	out, err := s.git(ctx, append([]string{"rev-list", "--count", span, "--"}, daemonPaths...)...)
	if err != nil {
		return "", 0, nil, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return "", 0, nil, fmt.Errorf("rev-list --count: %w", err)
	}
	if n == 0 {
		return StateUpToDate, 0, nil, nil
	}
	out, err = s.git(ctx, append([]string{"log", "--format=%s", "-n", strconv.Itoa(maxSubjects), span, "--"}, daemonPaths...)...)
	if err != nil {
		return "", 0, nil, err
	}
	return StateAvailable, n, strings.Split(strings.TrimSpace(out), "\n"), nil
}

// fetch brings origin/main up to date, cloning on first use. The clone is made
// beside Dir and renamed, so an interrupted one is never taken for a whole one.
func (s *Service) fetch(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(s.Dir, ".git")); err == nil {
		_, err := s.git(ctx, "fetch", "--quiet", "--tags", "origin", "main")
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Dir), 0o755); err != nil {
		return err
	}
	tmp := s.Dir + ".partial"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if _, err := s.gitIn(ctx, filepath.Dir(s.Dir), "clone", "--quiet", "--filter=blob:none", "--no-checkout",
		"--single-branch", "--branch", "main", s.Repo, tmp); err != nil {
		return err
	}
	if _, err := s.gitIn(ctx, tmp, append([]string{"sparse-checkout", "set", "--no-cone"}, sparsePatterns...)...); err != nil {
		return err
	}
	return os.Rename(tmp, s.Dir)
}

func (s *Service) git(ctx context.Context, args ...string) (string, error) {
	return s.gitIn(ctx, s.Dir, args...)
}

func (s *Service) gitIn(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := spawncount.CommandContext(ctx, "selfupdate.git", "git", args...)
	procgroup.Isolate(cmd, 0)
	cmd.Dir = dir
	cmd.Env = append(childEnv(os.Environ()), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			err = fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return string(out), nil
}

// childEnv drops what would change the build or the install. SWARMERY_ROUTE_*
// above all: `make install` would rewrite the service definition from them.
func childEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "SWARMERY_") || strings.HasPrefix(k, "GIT_") ||
			k == "MAKEFLAGS" || k == "MFLAGS" || k == "MAKELEVEL" || k == "NODE_ENV" {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// Start begins the update and returns at once. When it succeeds the service
// manager replaces this process, so success is never reported from here.
func (s *Service) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.Running {
		return ErrBusy
	}
	if s.st.State != StateAvailable {
		return ErrNothing
	}
	s.st.Running, s.st.Cause = true, ""
	go s.run()
	return nil
}

func (s *Service) run() {
	cause := s.install()
	if cause == "" {
		// The restart is under way and ends this process.
		time.Sleep(s.restartGrace)
		cause = CauseRestart
	}
	s.set(func(st *Status) { st.Running, st.Cause = false, cause })
}

func (s *Service) install() Cause {
	s.work.Lock()
	defer s.work.Unlock()
	// Not a request's context: the update outlives the click.
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	defer cancel()

	if err := os.MkdirAll(filepath.Dir(s.LogPath), 0o755); err != nil {
		return CauseBuild
	}
	// A file, not a pipe: the restart ends this process while make still writes.
	logf, err := os.Create(s.LogPath)
	if err != nil {
		return CauseBuild
	}
	defer logf.Close()

	if err := s.fetch(ctx); err != nil {
		fmt.Fprintln(logf, err)
		return CauseNetwork
	}
	// The checkout downloads the files main changed.
	if _, err := s.git(ctx, "checkout", "--quiet", "--force", "--detach", "origin/main"); err != nil {
		fmt.Fprintln(logf, err)
		return CauseNetwork
	}
	cmd := spawncount.CommandContext(ctx, "selfupdate.make", "make", "install")
	procgroup.Isolate(cmd, 0)
	cmd.Dir = filepath.Join(s.Dir, "tools", "swarmery")
	cmd.Env = childEnv(os.Environ())
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(logf, "make install:", err)
		return CauseBuild
	}
	return ""
}
