package loadsim

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// Template is a transcript fixture a synthetic session replays line by line.
type Template struct {
	Name  string        // the fixture's base name
	Lines [][]byte      // its JSONL lines, as written
	Span  time.Duration // first → last "timestamp"
	// sessionID is the fixture's own sessionId, replaced by the session's uuid.
	sessionID string
	// agentID is the fixture's agentId (subagent transcripts), replaced by the
	// session's own subagent id.
	agentID string
}

var (
	reTimestamp = regexp.MustCompile(`"timestamp":\s*"[^"]*"`)
	reCWD       = regexp.MustCompile(`"cwd":\s*"[^"]*"`)
	reUUID      = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	reToolUse   = regexp.MustCompile(`toolu_[A-Za-z0-9]+`)
	reSession   = regexp.MustCompile(`"sessionId":\s*"([^"]*)"`)
	reAgent     = regexp.MustCompile(`"agentId":\s*"([^"]*)"`)
	reNonAlnum  = regexp.MustCompile(`[^A-Za-z0-9]`)
)

// LoadTemplate reads a JSONL transcript fixture.
func LoadTemplate(path string) (*Template, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	t := &Template{Name: filepath.Base(path)}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<26)
	var first, last time.Time
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		t.Lines = append(t.Lines, []byte(line))
		if m := reTimestamp.FindString(line); m != "" {
			raw := m[strings.LastIndex(m[:len(m)-1], `"`)+1 : len(m)-1]
			if at, err := time.Parse(time.RFC3339Nano, raw); err == nil {
				if first.IsZero() || at.Before(first) {
					first = at
				}
				if at.After(last) {
					last = at
				}
			}
		}
		if t.sessionID == "" {
			if m := reSession.FindStringSubmatch(line); m != nil {
				t.sessionID = m[1]
			}
		}
		if t.agentID == "" {
			if m := reAgent.FindStringSubmatch(line); m != nil {
				t.agentID = m[1]
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(t.Lines) == 0 {
		return nil, fmt.Errorf("loadsim: template %s has no lines", path)
	}
	if !first.IsZero() {
		t.Span = last.Sub(first)
	}
	return t, nil
}

// LinesPerMin is the fixture's own pace: its lines over its timestamp span.
func (t *Template) LinesPerMin() float64 {
	if t == nil || t.Span <= 0 {
		return 0
	}
	return float64(len(t.Lines)) / t.Span.Minutes()
}

// EncodeProjectDir is Claude Code's projects-dir name for a cwd: every
// character that is not a letter or digit becomes '-'.
func EncodeProjectDir(cwd string) string {
	return reNonAlnum.ReplaceAllString(cwd, "-")
}

// Session is one synthetic Claude Code session: a main transcript and one
// subagent transcript under a scratch projects root, appended at a fixed rate
// with lines replayed from templates — fresh uuids, tool ids and timestamps
// on every pass, so the daemon ingests every line as a new event.
type Session struct {
	Root        string    // the scratch projects root
	UUID        string    // the session id
	CWD         string    // the session's working directory (its tree runs there)
	Main        *Template // the main transcript's template
	Subagent    *Template // nil: no subagent transcript
	LinesPerMin float64   // main lines per minute; a subagent line follows every second one
	// OnLine, when set, sees every line right after it is written (main: the
	// main transcript, else the subagent's) — the link mod's event source.
	OnLine func(main bool, line []byte)

	written atomic.Int64
}

// Written is the number of lines written so far (main + subagent).
func (s *Session) Written() int64 { return s.written.Load() }

func (s *Session) projectDir() string {
	return filepath.Join(s.Root, EncodeProjectDir(s.CWD))
}

// MainPath is <root>/<encoded cwd>/<uuid>.jsonl.
func (s *Session) MainPath() string {
	return filepath.Join(s.projectDir(), s.UUID+".jsonl")
}

// agentID is a 17-hex-digit subagent id derived from the session uuid.
func (s *Session) agentID() string {
	h := strings.ReplaceAll(s.UUID, "-", "")
	if len(h) > 17 {
		h = h[:17]
	}
	return h
}

// SubagentPath is <root>/<encoded cwd>/<uuid>/subagents/agent-<id>.jsonl.
func (s *Session) SubagentPath() string {
	return filepath.Join(s.projectDir(), s.UUID, "subagents", "agent-"+s.agentID()+".jsonl")
}

// replayer turns template lines into fresh ones, one template pass at a time.
type replayer struct {
	t       *Template
	s       *Session
	cwdJSON string
	next    int
	ids     map[string]string // template id → this pass's id
}

func newReplayer(t *Template, s *Session) *replayer {
	cwd, _ := json.Marshal(s.CWD)
	return &replayer{t: t, s: s, cwdJSON: string(cwd)}
}

func (r *replayer) line(now time.Time) []byte {
	if r.next%len(r.t.Lines) == 0 {
		r.ids = map[string]string{} // a new pass: every id is new again
	}
	src := string(r.t.Lines[r.next%len(r.t.Lines)])
	r.next++
	ts := now.UTC().Format("2006-01-02T15:04:05.000Z")
	out := reTimestamp.ReplaceAllString(src, `"timestamp": "`+ts+`"`)
	out = reCWD.ReplaceAllLiteralString(out, `"cwd": `+r.cwdJSON)
	if r.t.agentID != "" {
		out = strings.ReplaceAll(out, r.t.agentID, r.s.agentID())
	}
	out = reUUID.ReplaceAllStringFunc(out, func(id string) string {
		if strings.EqualFold(id, r.t.sessionID) || id == r.s.UUID {
			return r.s.UUID
		}
		return r.fresh(id, newUUID)
	})
	out = reToolUse.ReplaceAllStringFunc(out, func(id string) string {
		return r.fresh(id, func() string { return "toolu_" + randHex(12) })
	})
	return append([]byte(out), '\n')
}

func (r *replayer) fresh(id string, mint func() string) string {
	if v, ok := r.ids[id]; ok {
		return v
	}
	v := mint()
	r.ids[id] = v
	return v
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// newUUID is a random version-4 uuid.
func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// NewUUID is a random version-4 uuid (a synthetic session id).
func NewUUID() string { return newUUID() }

func openAppend(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

// Run appends lines at LinesPerMin — the first at once — until ctx is done or
// max main lines are written (max ≤ 0: no limit), and returns the lines
// written (main + subagent). Cancellation is not an error.
func (s *Session) Run(ctx context.Context, max int) (int64, error) {
	if s.Main == nil || len(s.Main.Lines) == 0 {
		return 0, errors.New("loadsim: session has no main template")
	}
	if s.LinesPerMin <= 0 {
		return 0, errors.New("loadsim: session rate must be positive")
	}
	interval := time.Duration(float64(time.Minute) / s.LinesPerMin)
	mainF, err := openAppend(s.MainPath())
	if err != nil {
		return 0, err
	}
	defer mainF.Close()
	mainR := newReplayer(s.Main, s)
	var subF *os.File
	var subR *replayer
	if s.Subagent != nil && len(s.Subagent.Lines) > 0 {
		if subF, err = openAppend(s.SubagentPath()); err != nil {
			return 0, err
		}
		defer subF.Close()
		subR = newReplayer(s.Subagent, s)
		meta, _ := json.Marshal(map[string]string{"agentType": "Explore", "description": "loadsim synthetic subagent"})
		_ = os.WriteFile(strings.TrimSuffix(s.SubagentPath(), ".jsonl")+".meta.json", meta, 0o644)
	}
	var written int64
	next := time.Now()
	for i := 0; max <= 0 || i < max; i++ {
		if i > 0 {
			next = next.Add(interval)
			if d := time.Until(next); d > 0 {
				t := time.NewTimer(d)
				select {
				case <-ctx.Done():
					t.Stop()
					return written, nil
				case <-t.C:
				}
			}
		}
		if ctx.Err() != nil {
			return written, nil
		}
		l := mainR.line(time.Now())
		if _, err := mainF.Write(l); err != nil {
			return written, err
		}
		written++
		s.written.Add(1)
		if s.OnLine != nil {
			s.OnLine(true, l)
		}
		if subR != nil && (i+1)%2 == 0 {
			l := subR.line(time.Now())
			if _, err := subF.Write(l); err != nil {
				return written, err
			}
			written++
			s.written.Add(1)
			if s.OnLine != nil {
				s.OnLine(false, l)
			}
		}
	}
	return written, nil
}

// TreeConfig is one synthetic session's process tree.
type TreeConfig struct {
	UUID     string // the env tag value (procreap.Entry)
	Dir      string // the tree's cwd — the session's cwd
	BinDir   string // where the "claude" and "node" links to the sleeper are made
	Children int    // sleeping children under the root
	// Sleeper is the executable the tree's processes run; "" = this process's
	// own binary, which sleeps when SleeperEnv is set (SleeperMain). It must
	// not be an Apple platform binary: macOS hides a platform binary's
	// environment from kern.procargs2, so procreap could never see its tag.
	Sleeper string
}

// SleeperEnv set to "1" turns a binary that calls SleeperMain first into a
// process that sleeps until it is killed.
const SleeperEnv = "LOADSIM_SLEEPER"

// SleeperMain sleeps forever when SleeperEnv is "1" and returns at once
// otherwise. The swarmery binary and this package's tests call it first thing,
// so either can be a synthetic tree's process.
func SleeperMain() {
	if os.Getenv(SleeperEnv) != "1" {
		return
	}
	for {
		time.Sleep(time.Hour)
	}
}

// Tree is a running synthetic process tree: a root named "claude" with
// sleeping "node" children, all in one process group and all carrying the
// session's env tag — the shape procwatch, the watchdog and procreap see in a
// real session.
type Tree struct {
	cmd  *exec.Cmd
	done chan struct{}
}

// sleeperLinks makes binDir/claude and binDir/node point at sleeper, once.
// A process exec'd through binDir/claude is named claude — what procwatch
// matches a session's process on; its children are named node, so exactly one
// process per session cwd looks like claude.
func sleeperLinks(binDir, sleeper string) (claude, node string, err error) {
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", "", err
	}
	claude, node = filepath.Join(binDir, "claude"), filepath.Join(binDir, "node")
	for _, l := range []string{claude, node} {
		if cur, err := os.Readlink(l); err == nil && cur == sleeper {
			continue
		}
		_ = os.Remove(l)
		if err := os.Symlink(sleeper, l); err != nil {
			return "", "", err
		}
	}
	return claude, node, nil
}

// SpawnTree starts the tree. The caller must Stop it.
func SpawnTree(cfg TreeConfig) (*Tree, error) {
	if !procreap.ValidUUID(cfg.UUID) {
		return nil, fmt.Errorf("loadsim: tree uuid %q is not a uuid", cfg.UUID)
	}
	sleeper := cfg.Sleeper
	if sleeper == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("loadsim: own binary for the sleeper: %w", err)
		}
		sleeper = exe
	}
	claude, node, err := sleeperLinks(cfg.BinDir, sleeper)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return nil, err
	}
	// $0 = claude, $1 = node: N children first, then the shell becomes the
	// root (same pid), so the children stay its children.
	script := `i=0; while [ "$i" -lt ` + strconv.Itoa(cfg.Children) + ` ]; do "$1" & i=$((i+1)); done; exec "$0"`
	cmd := exec.Command("/bin/sh", "-c", script, claude, node)
	cmd.Dir = cfg.Dir
	cmd.Env = procreap.WithTag(append(os.Environ(), SleeperEnv+"=1"), cfg.UUID)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	t := &Tree{cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(t.done)
	}()
	return t, nil
}

// PID is the root's pid (also the process group id).
func (t *Tree) PID() int { return t.cmd.Process.Pid }

// Stop kills the whole group and reaps the root.
func (t *Tree) Stop() error {
	pid := t.PID()
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	select {
	case <-t.done:
	case <-time.After(5 * time.Second):
		return fmt.Errorf("loadsim: tree %d did not exit", pid)
	}
	return nil
}
