package loadsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite" // the scratch copy is sanitized through database/sql

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/hoststat"
)

// Scratch is one isolated daemon instance (AD-1): its own port, DB copy,
// projects root, run dir, HOME and pprof listener, so nothing it does reaches
// the live daemon, its DB, ~/.claude/projects or the real worktree root.
//
// Isolation, layer by layer:
//   - the DB is an online read-only `.backup` of the live file, never the file
//     itself (`swarmery backup` would migrate the source);
//   - the copy is sanitized (Sanitize): no stored setting overrides the env
//     below, no run is left 'running' to be adopted, no phase is left for the
//     TDD / verify sweeps to check out;
//   - HOME points into the scratch dir: the link token, the worktree root, the
//     run settings and every other ~/.swarmery path are the scratch's own;
//   - every engine that spawns a paid run or touches a repository is switched
//     off by its kill switch, and SWARMERY_CLAUDE_BIN is a stub that logs and
//     fails, so a run nothing anticipated costs nothing.
//
// The real ~/.claude (sysscan, read-only) and the real workspace root
// (wsingest, read-only) stay in view: they are part of the load being measured.
type Scratch struct {
	Dir       string // <out>/scratch
	Home      string
	Projects  string
	RunDir    string
	BinDir    string
	DBPath    string
	StubLog   string
	DaemonLog string
	Port      int
	PprofPort int

	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

// NewScratch lays out the scratch tree under dir and picks two free ports.
func NewScratch(dir string) (*Scratch, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	s := &Scratch{
		Dir:       abs,
		Home:      filepath.Join(abs, "home"),
		Projects:  filepath.Join(abs, "projects"),
		RunDir:    filepath.Join(abs, "run"),
		BinDir:    filepath.Join(abs, "bin"),
		DBPath:    filepath.Join(abs, "swarmery.db"),
		StubLog:   filepath.Join(abs, "claude-stub.log"),
		DaemonLog: filepath.Join(abs, "daemon.log"),
	}
	for _, d := range []string{s.Home, s.Projects, s.RunDir, s.BinDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	if s.Port, err = FreePort(); err != nil {
		return nil, err
	}
	if s.PprofPort, err = FreePort(); err != nil {
		return nil, err
	}
	stub := "#!/bin/sh\n# loadsim: the scratch daemon must never start a real (paid) claude run.\n" +
		"echo \"$(date -u +%Y-%m-%dT%H:%M:%SZ) $*\" >> '" + s.StubLog + "'\nexit 1\n"
	if err := os.WriteFile(s.stubPath(), []byte(stub), 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Scratch) stubPath() string { return filepath.Join(s.BinDir, "claude-stub") }

// BaseURL is the scratch daemon's API root.
func (s *Scratch) BaseURL() string { return "http://127.0.0.1:" + strconv.Itoa(s.Port) }

// PprofURL is the scratch daemon's pprof listener.
func (s *Scratch) PprofURL() string { return "http://127.0.0.1:" + strconv.Itoa(s.PprofPort) }

// FreePort asks the kernel for an unused loopback port.
func FreePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// BackupDB takes an online, read-only copy of src at dst with the sqlite3
// CLI's `.backup` (the backup API: page for page, a consistent snapshot even
// while the live daemon writes). src is opened read-only and never migrated.
func BackupDB(ctx context.Context, src, dst string) error {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return fmt.Errorf("loadsim: the sqlite3 CLI is needed for the online backup: %w", err)
	}
	_ = os.Remove(dst)
	cmd := exec.CommandContext(ctx, bin, "-readonly", src, ".backup '"+strings.ReplaceAll(dst, "'", "''")+"'")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("loadsim: sqlite3 .backup %s: %w: %s", src, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// sanitizeSQL neutralises what a copy of a live DB would otherwise make a
// daemon do to the outside world. Each statement is best effort: a table or
// column an older schema lacks is reported, not fatal.
var sanitizeSQL = []string{
	// The stored settings layer outranks the environment; the scratch daemon's
	// kill switches live in its environment.
	`DELETE FROM daemon_settings`,
	// Nothing is left 'running' for the engines' start-up adoption to Track
	// (a live run's pid would be adopted — and budget-enforced — by the copy).
	`UPDATE epic_phases SET run_state = 'failed', run_error = 'loadsim: scratch copy' WHERE run_state = 'running'`,
	`UPDATE plan_runs SET run_state = 'failed' WHERE run_state = 'running'`,
	// The TDD and verify sweeps check out real repositories and start runs.
	`UPDATE epic_phases SET tdd_mode = 'off' WHERE COALESCE(tdd_mode, 'off') <> 'off'`,
	`UPDATE epic_phases SET verify_mode = 'off' WHERE COALESCE(verify_mode, '') IN ('normal', 'strict')`,
}

// Sanitize applies sanitizeSQL to the scratch copy and returns one line per
// statement (rows changed, or the error).
func Sanitize(dbPath string) ([]string, error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(30000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("loadsim: open scratch copy: %w", err)
	}
	var notes []string
	for _, q := range sanitizeSQL {
		res, err := db.Exec(q)
		short := strings.Join(strings.Fields(q), " ")
		if len(short) > 70 {
			short = short[:70] + "…"
		}
		if err != nil {
			notes = append(notes, "sanitize: "+short+": "+err.Error())
			continue
		}
		n, _ := res.RowsAffected()
		notes = append(notes, fmt.Sprintf("sanitize: %s: %d row(s)", short, n))
	}
	return notes, nil
}

// BusiestProject is the slug of the copy's project with the most sessions,
// leaving out the System dir (<home>/.swarmery, where the daemon's own
// headless helpers run) and the idle seeds — the project a burst of phase
// runs lands in. Its history is what per-project reads walk.
func BusiestProject(dbPath string) (string, error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(30000)&_pragma=query_only(1)")
	if err != nil {
		return "", err
	}
	defer db.Close()
	var slug string
	err = db.QueryRow(`SELECT p.slug FROM projects p JOIN sessions s ON s.project_id = p.id
		WHERE p.path NOT LIKE '%/.swarmery' AND p.path NOT LIKE '/loadsim/%'
		GROUP BY p.id ORDER BY COUNT(*) DESC, p.id LIMIT 1`).Scan(&slug)
	if err != nil {
		return "", fmt.Errorf("loadsim: busiest project in the copy: %w", err)
	}
	return slug, nil
}

// killSwitches are the scratch daemon's environment: every engine that would
// spawn a run, call a model, touch a repository or post a notification is off.
var killSwitches = []string{
	"SWARMERY_DISPATCH=0",
	"SWARMERY_ROUTINES=0",
	"SWARMERY_AUTOVERIFY=0",
	"SWARMERY_WTJANITOR=0",
	"SWARMERY_LANDPOLL_INTERVAL=0",
	"SWARMERY_HANDOFF=off",
	"SWARMERY_PLAIN_FILL=off",
	"SWARMERY_TRAJJUDGE_CAP=0",
	"SWARMERY_CHANNEL_PROBE=0",
	"SWARMERY_PREFLIGHT_TTL=0",
	"SWARMERY_QUOTA_INTERVAL=0",
	"SWARMERY_LESSONS=off",
	"SWARMERY_MICRO_PLANS=0",
	// The retention prune's first pass lands 5 min after boot — inside the
	// measured window — while a long-running daemon prunes once a day.
	"SWARMERY_RETENTION_DAYS=0",
}

// Env is the scratch daemon's environment: base minus every SWARMERY_* and
// CLAUDE* variable (the operator's and this session's), plus the scratch paths
// and the kill switches.
func (s *Scratch) Env(base []string) []string {
	out := make([]string, 0, len(base)+len(killSwitches)+8)
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "SWARMERY_") || strings.HasPrefix(k, "CLAUDE") ||
			k == "HOME" || k == "AGENT_WORKSPACE_ROOT" || k == SleeperEnv {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"HOME="+s.Home,
		"SWARMERY_PROJECTS_ROOTS="+s.Projects,
		"SWARMERY_RUN_DIR="+s.RunDir,
		"SWARMERY_PPROF=127.0.0.1:"+strconv.Itoa(s.PprofPort),
		"SWARMERY_CLAUDE_BIN="+s.stubPath(),
	)
	return append(out, killSwitches...)
}

// DaemonOptions are the paths the scratch daemon still reads from the real
// machine, read-only.
type DaemonOptions struct {
	Binary        string // the swarmery binary to serve with
	ClaudeDir     string // the real ~/.claude (sysscan)
	WorkspaceRoot string // the real workspace root (wsingest)
}

// Start launches `swarmery serve` on the scratch copy.
func (s *Scratch) Start(o DaemonOptions) error {
	logf, err := os.OpenFile(s.DaemonLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	args := []string{"serve",
		"--db", s.DBPath,
		"--port", strconv.Itoa(s.Port),
		"--bind", "127.0.0.1",
		"--plugin-drift-interval", "0",
	}
	if o.ClaudeDir != "" {
		args = append(args, "--claude-dir", o.ClaudeDir)
	}
	if o.WorkspaceRoot != "" {
		args = append(args, "--workspace-root", o.WorkspaceRoot)
	}
	cmd := exec.Command(o.Binary, args...)
	cmd.Env = s.Env(os.Environ())
	cmd.Dir = s.Dir
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		logf.Close()
		return err
	}
	s.cmd, s.done = cmd, make(chan struct{})
	go func() {
		s.err = cmd.Wait()
		logf.Close()
		close(s.done)
	}()
	return nil
}

// PID is the scratch daemon's pid (0 before Start).
func (s *Scratch) PID() int {
	if s.cmd == nil || s.cmd.Process == nil {
		return 0
	}
	return s.cmd.Process.Pid
}

// Exited reports whether the daemon has exited, with its wait error.
func (s *Scratch) Exited() (bool, error) {
	select {
	case <-s.done:
		return true, s.err
	default:
		return false, nil
	}
}

// WaitHealthy polls GET /api/health until it answers 200, the daemon exits or
// ctx ends.
func (s *Scratch) WaitHealthy(ctx context.Context) error {
	client := &http.Client{Timeout: 5 * time.Second}
	for {
		if ex, err := s.Exited(); ex {
			return fmt.Errorf("loadsim: scratch daemon exited during start (%v); see %s", err, s.DaemonLog)
		}
		resp, err := client.Get(s.BaseURL() + "/api/health")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("loadsim: scratch daemon not healthy: %w (see %s)", ctx.Err(), s.DaemonLog)
		case <-time.After(time.Second):
		}
	}
}

// Stop sends SIGTERM, waits up to grace, then SIGKILLs the daemon's group,
// and returns its lifetime CPU (user+sys) from the kernel's rusage.
func (s *Scratch) Stop(grace time.Duration) (float64, error) {
	if s.cmd == nil {
		return 0, errors.New("loadsim: scratch daemon not started")
	}
	_ = s.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-s.done:
	case <-time.After(grace):
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
		<-s.done
	}
	st := s.cmd.ProcessState
	if st == nil {
		return 0, nil
	}
	return (st.UserTime() + st.SystemTime()).Seconds(), nil
}

// ClaudeStubCalls is how many times the scratch daemon tried to run claude.
func (s *Scratch) ClaudeStubCalls() int {
	b, err := os.ReadFile(s.StubLog)
	if err != nil {
		return 0
	}
	return strings.Count(string(b), "\n")
}

// HostLoad1 reads the host's 1-minute load average (darwin: `sysctl -n
// vm.loadavg`, linux: /proc/loadavg). 0 when it cannot be read: the field is
// context for a reader, never a gate.
func HostLoad1() float64 {
	var (
		l1  float64
		err error
	)
	if b, rerr := os.ReadFile("/proc/loadavg"); rerr == nil {
		l1, _, _, err = hoststat.ParseLoadavgLinux(b)
	} else {
		out, xerr := exec.Command("sysctl", "-n", "vm.loadavg").Output()
		if xerr != nil {
			return 0
		}
		l1, _, _, err = hoststat.ParseLoadavgDarwin(out)
	}
	if err != nil {
		return 0
	}
	return round2(l1)
}

// ProcessCPUSec reads pid's cumulative CPU (user+sys) with `ps -o time=`.
func ProcessCPUSec(pid int) (float64, error) {
	out, err := exec.Command("ps", "-o", "time=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, fmt.Errorf("loadsim: ps time of %d: %w", pid, err)
	}
	return ParsePSTime(string(out))
}
