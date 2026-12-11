package loadsim

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

const (
	mainFixture     = "../../testdata/fixtures/tool-heavy-session.jsonl"
	subagentFixture = "../../testdata/fixtures/subagent-session/subagents/agent-ab12cd34ef56ab78d.jsonl"
	testUUID        = "6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b"
)

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<24)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTemplateRateFromFixture(t *testing.T) {
	tm, err := LoadTemplate(mainFixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(tm.Lines) != 29 {
		t.Errorf("Lines = %d, want 29", len(tm.Lines))
	}
	if tm.Span != 63*time.Second {
		t.Errorf("Span = %v, want 63s (first → last timestamp)", tm.Span)
	}
	// 29 lines over 63 s.
	if got := tm.LinesPerMin(); !near(got, 27.619, 0.01) {
		t.Errorf("LinesPerMin = %v, want 27.619", got)
	}
	if tm.Name != "tool-heavy-session.jsonl" {
		t.Errorf("Name = %q, want the fixture's base name", tm.Name)
	}
}

func TestEncodeProjectDir(t *testing.T) {
	cases := map[string]string{
		"/Users/user/work/example-app":       "-Users-user-work-example-app",
		"/tmp/loadsim.x/cwd/abc_def":         "-tmp-loadsim-x-cwd-abc-def",
		"/Volumes/Work/swarmery-workspace/a": "-Volumes-Work-swarmery-workspace-a",
	}
	for in, want := range cases {
		if got := EncodeProjectDir(in); got != want {
			t.Errorf("EncodeProjectDir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSessionWritesLinesAtRate(t *testing.T) {
	mainT, err := LoadTemplate(mainFixture)
	if err != nil {
		t.Fatal(err)
	}
	subT, err := LoadTemplate(subagentFixture)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cwd := filepath.Join(t.TempDir(), "cwd", testUUID)
	s := &Session{Root: root, UUID: testUUID, CWD: cwd, Main: mainT, Subagent: subT, LinesPerMin: 6000}

	const n = 25 // > one template pass: the replay wraps
	start := time.Now()
	written, err := s.Run(context.Background(), n)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// 6000 lines/min = one main line per 10 ms; the first is immediate.
	if elapsed < (n-1)*10*time.Millisecond {
		t.Errorf("Run took %v for %d lines at 6000/min, want ≥ %v: the rate is not honoured", elapsed, n, (n-1)*10*time.Millisecond)
	}
	wantMain := filepath.Join(root, EncodeProjectDir(cwd), testUUID+".jsonl")
	if s.MainPath() != wantMain {
		t.Errorf("MainPath = %q, want %q", s.MainPath(), wantMain)
	}
	mainLines := readLines(t, wantMain)
	if len(mainLines) != n {
		t.Fatalf("main transcript has %d lines, want %d", len(mainLines), n)
	}
	if !strings.HasPrefix(s.SubagentPath(), filepath.Join(root, EncodeProjectDir(cwd), testUUID, "subagents", "agent-")) ||
		!strings.HasSuffix(s.SubagentPath(), ".jsonl") {
		t.Errorf("SubagentPath = %q, want <root>/<project>/<uuid>/subagents/agent-<id>.jsonl", s.SubagentPath())
	}
	subLines := readLines(t, s.SubagentPath())
	if len(subLines) != n/2 {
		t.Errorf("subagent transcript has %d lines, want %d (one per two main lines)", len(subLines), n/2)
	}
	if written != int64(n+n/2) {
		t.Errorf("Run returned %d lines, want %d (main + subagent)", written, n+n/2)
	}

	seen := map[string]bool{}
	for i, l := range append(append([]string{}, mainLines...), subLines...) {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("line %d is not JSON: %v\n%s", i, err, l)
		}
		if sid, ok := m["sessionId"]; ok && sid != testUUID {
			t.Errorf("line %d sessionId = %v, want %s", i, sid, testUUID)
		}
		if c, ok := m["cwd"]; ok && c != cwd {
			t.Errorf("line %d cwd = %v, want %s", i, c, cwd)
		}
		if ts, ok := m["timestamp"].(string); ok {
			at, err := time.Parse(time.RFC3339Nano, ts)
			if err != nil {
				t.Errorf("line %d timestamp %q: %v", i, ts, err)
			} else if at.Before(start.Add(-time.Second)) || at.After(time.Now().Add(time.Second)) {
				t.Errorf("line %d timestamp %s is not 'now' (run started %s)", i, ts, start.UTC().Format(time.RFC3339))
			}
		}
		if u, ok := m["uuid"].(string); ok {
			if seen[u] {
				t.Errorf("line %d repeats uuid %s: replayed lines must be fresh events", i, u)
			}
			seen[u] = true
		}
	}
	if len(seen) < n {
		t.Errorf("only %d distinct line uuids across %d main lines", len(seen), n)
	}
}

func TestSessionRunStopsOnCancel(t *testing.T) {
	mainT, err := LoadTemplate(mainFixture)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{Root: t.TempDir(), UUID: testUUID, CWD: "/tmp/x", Main: mainT, LinesPerMin: 60}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	written, err := s.Run(ctx, 0)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("Run ignored cancellation for %v", time.Since(start))
	}
	// One line immediately, the next only after a second.
	if written != 1 {
		t.Errorf("written = %d, want 1", written)
	}
}

// The synthetic session's process tree: a root whose command name contains
// "claude" (procwatch matches on it) with sleeping children, every process
// carrying the session's env tag so procreap — the watchdog's tag scan — finds
// them all.
func TestSpawnTreeIsFoundByTag(t *testing.T) {
	dir := t.TempDir()
	tree, err := SpawnTree(TreeConfig{UUID: testUUID, Dir: dir, BinDir: t.TempDir(), Children: 3})
	if err != nil {
		t.Fatalf("SpawnTree: %v", err)
	}
	t.Cleanup(func() { _ = tree.Stop() })

	var found []procreap.Proc
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		found, err = procreap.Find(testUUID)
		if err != nil {
			t.Fatalf("procreap.Find: %v", err)
		}
		if len(found) >= 4 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(found) != 4 {
		t.Fatalf("procreap.Find(%s) = %d processes, want 4 (root + 3 children)", testUUID, len(found))
	}
	rootSeen, children := false, 0
	for _, p := range found {
		if p.PID == tree.PID() {
			rootSeen = true
		} else if p.PPID == tree.PID() {
			children++
		}
	}
	if !rootSeen || children != 3 {
		t.Errorf("tree = root seen %v, %d children of pid %d; want the root and 3 children", rootSeen, children, tree.PID())
	}
	out, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(tree.PID())).Output()
	if err != nil {
		t.Fatalf("ps comm: %v", err)
	}
	if !strings.Contains(strings.ToLower(string(out)), "claude") {
		t.Errorf("root comm = %q, want it to contain \"claude\" (procwatch matches on it)", strings.TrimSpace(string(out)))
	}
	cwdOK := false
	if out, err := exec.Command("lsof", "-a", "-p", strconv.Itoa(tree.PID()), "-d", "cwd", "-F", "n").Output(); err == nil {
		cwdOK = strings.Contains(string(out), dir)
	} else if link, err := os.Readlink("/proc/" + strconv.Itoa(tree.PID()) + "/cwd"); err == nil {
		cwdOK = link == dir || strings.HasSuffix(link, dir)
	}
	if !cwdOK {
		t.Errorf("root cwd is not %s: procwatch binds a session to its process by cwd", dir)
	}

	if err := tree.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		found, _ = procreap.Find(testUUID)
		if len(found) == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(found) != 0 {
		t.Errorf("after Stop, %d tagged processes survive", len(found))
	}
}
