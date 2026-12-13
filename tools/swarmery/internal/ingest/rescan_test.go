package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

// fakeClock is the pipeline's injected clock: tests move it past the rescan
// and full-sweep thresholds without waiting for wall time.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// statCounter wraps os.Stat and counts calls per path, so a test can say
// exactly which transcripts a rescan touched.
type statCounter struct {
	mu    sync.Mutex
	calls map[string]int
}

func newStatCounter() *statCounter { return &statCounter{calls: map[string]int{}} }

func (s *statCounter) Stat(name string) (os.FileInfo, error) {
	s.mu.Lock()
	s.calls[name]++
	s.mu.Unlock()
	return os.Stat(name)
}

func (s *statCounter) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = map[string]int{}
}

func (s *statCounter) Total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.calls {
		n += c
	}
	return n
}

func (s *statCounter) Count(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[name]
}

// rescanPipeline builds a pipeline with an injected clock and stat over root,
// with NO fsnotify watcher: nothing but the rescan can see a change.
func rescanPipeline(t *testing.T, root string) (*Pipeline, *fakeClock, *statCounter) {
	t.Helper()
	db := testDB(t)
	p := NewPipeline(db, Config{ProjectsRoots: []string{root}}, nil)
	clk := &fakeClock{t: time.Now()}
	st := newStatCounter()
	p.now = clk.Now
	p.stat = st.Stat
	return p, clk, st
}

// ingestedOffset is the persisted byte offset of path (-1: never ingested).
func ingestedOffset(t *testing.T, p *Pipeline, path string) int64 {
	t.Helper()
	var off int64
	err := p.db.QueryRow(`SELECT byte_offset FROM file_offsets WHERE file_path = ?`, path).Scan(&off)
	if err != nil {
		return -1
	}
	return off
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

// makeIdle backdates a transcript's mtime past the default idle window (30m).
func makeIdle(t *testing.T, path string) {
	t.Helper()
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func uuidN(prefix string, n int) string {
	return fmt.Sprintf("%s-0000-4000-8000-%012d", prefix, n)
}

func TestRescanDefaults(t *testing.T) {
	c := Config{}.withDefaults()
	if c.RescanInterval != 30*time.Second {
		t.Errorf("RescanInterval default = %s, want 30s", c.RescanInterval)
	}
	if c.FullRescanInterval != 5*time.Minute {
		t.Errorf("FullRescanInterval default = %s, want 5m", c.FullRescanInterval)
	}
	if DefaultRescanInterval != 30*time.Second || DefaultFullRescanInterval != 5*time.Minute {
		t.Errorf("exported defaults = %s/%s, want 30s/5m", DefaultRescanInterval, DefaultFullRescanInterval)
	}
	// Configurable: the simulator and tests set their own cadence.
	c = Config{RescanInterval: time.Second, FullRescanInterval: 7 * time.Second}.withDefaults()
	if c.RescanInterval != time.Second || c.FullRescanInterval != 7*time.Second {
		t.Errorf("explicit intervals overridden: %s/%s", c.RescanInterval, c.FullRescanInterval)
	}
}

// TestTargetedRescanPicksUpMissedEvent: lines appended to a live transcript
// while no fsnotify event arrives are ingested by the next targeted rescan
// (30 s later), long before the 5-min full sweep is due.
func TestTargetedRescanPicksUpMissedEvent(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "-tmp-missed-proj", "session.jsonl")
	mustWrite(t, path, line(uuidN("aaaaaaaa", 1), "2026-12-12T10:00:00.000Z", "first"))

	p, clk, _ := rescanPipeline(t, root)
	p.Backfill(context.Background())
	if got, want := ingestedOffset(t, p, path), fileSize(t, path); got != want {
		t.Fatalf("after backfill offset = %d, want %d", got, want)
	}

	// The "dropped" event: lines land, nobody tells the pipeline.
	mustAppend(t, path, line(uuidN("aaaaaaaa", 2), "2026-12-12T10:00:05.000Z", "second"))
	mustAppend(t, path, line(uuidN("aaaaaaaa", 3), "2026-12-12T10:00:06.000Z", "third"))

	clk.Advance(31 * time.Second)
	p.rescan()
	if got, want := ingestedOffset(t, p, path), fileSize(t, path); got != want {
		t.Fatalf("targeted rescan missed the appended lines: offset = %d, want %d", got, want)
	}
}

// TestTargetedRescanStatsOnlyRecentFiles: the targeted pass stats the
// transcripts written within the idle window, not every file under the root.
func TestTargetedRescanStatsOnlyRecentFiles(t *testing.T) {
	root := t.TempDir()
	recent := filepath.Join(root, "-tmp-recent-proj", "live.jsonl")
	mustWrite(t, recent, line(uuidN("bbbbbbbb", 1), "2026-12-12T10:00:00.000Z", "live"))
	var idle []string
	for i := 0; i < 40; i++ {
		f := filepath.Join(root, fmt.Sprintf("-tmp-idle-proj-%02d", i), "old.jsonl")
		mustWrite(t, f, line(uuidN("cccccccc", i), "2026-12-01T10:00:00.000Z", "old"))
		makeIdle(t, f)
		idle = append(idle, f)
	}

	p, clk, st := rescanPipeline(t, root)
	p.Backfill(context.Background())

	st.Reset()
	clk.Advance(31 * time.Second)
	p.rescan()
	if n := st.Count(recent); n != 1 {
		t.Errorf("recent transcript stat'ed %d time(s), want 1", n)
	}
	for _, f := range idle {
		if n := st.Count(f); n != 0 {
			t.Errorf("idle transcript %s stat'ed %d time(s) by the targeted rescan, want 0", f, n)
		}
	}
	if n := st.Total(); n != 1 {
		t.Errorf("targeted rescan made %d stat call(s), want 1", n)
	}

	// The full sweep, once due, visits everything again.
	st.Reset()
	clk.Advance(5 * time.Minute)
	p.rescan()
	if n := st.Total(); n < len(idle)+1 {
		t.Errorf("full sweep made %d stat call(s), want ≥ %d", n, len(idle)+1)
	}
}

// TestFullSweepPicksUpIdleFile: a transcript outside the idle window — an old
// file appended without an fsnotify event, and a brand-new file that arrives
// with an old mtime — is skipped by the targeted pass and picked up by the
// 5-min full sweep.
func TestFullSweepPicksUpIdleFile(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "-tmp-old-proj", "old.jsonl")
	mustWrite(t, old, line(uuidN("dddddddd", 1), "2026-12-01T10:00:00.000Z", "old"))
	makeIdle(t, old)

	p, clk, _ := rescanPipeline(t, root)
	p.Backfill(context.Background())

	mustAppend(t, old, line(uuidN("dddddddd", 2), "2026-12-01T10:00:01.000Z", "late"))
	makeIdle(t, old)
	fresh := filepath.Join(root, "-tmp-old-proj", "copied.jsonl")
	mustWrite(t, fresh, line(uuidN("dddddddd", 3), "2026-12-01T10:00:02.000Z", "copied"))
	makeIdle(t, fresh)

	clk.Advance(31 * time.Second)
	p.rescan()
	if got, want := ingestedOffset(t, p, old), fileSize(t, old); got == want {
		t.Fatalf("targeted rescan read an idle file (offset %d) — it should wait for the full sweep", got)
	}
	if got := ingestedOffset(t, p, fresh); got != -1 {
		t.Fatalf("targeted rescan found an unseen idle file (offset %d) — it should wait for the full sweep", got)
	}

	clk.Advance(5 * time.Minute)
	p.rescan()
	if got, want := ingestedOffset(t, p, old), fileSize(t, old); got != want {
		t.Errorf("full sweep missed the idle file's appended line: offset = %d, want %d", got, want)
	}
	if got, want := ingestedOffset(t, p, fresh), fileSize(t, fresh); got != want {
		t.Errorf("full sweep missed the new idle file: offset = %d, want %d", got, want)
	}
}

// TestTargetedRescanCoversDirWithFSEvent: a directory that had an fsnotify
// event since the last rescan is re-listed by the targeted pass, so a sibling
// whose own event was lost is found even when its mtime is old.
func TestTargetedRescanCoversDirWithFSEvent(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "-tmp-evdir-proj")
	seen := filepath.Join(dir, "seen.jsonl")
	mustWrite(t, seen, line(uuidN("eeeeeeee", 1), "2026-12-12T10:00:00.000Z", "seen"))

	p, clk, _ := rescanPipeline(t, root)
	p.Backfill(context.Background())

	sibling := filepath.Join(dir, "sibling.jsonl")
	mustWrite(t, sibling, line(uuidN("eeeeeeee", 2), "2026-12-01T10:00:00.000Z", "sibling"))
	makeIdle(t, sibling)
	p.noteFSEvent(seen) // an event in the directory arrived; the sibling's did not

	clk.Advance(31 * time.Second)
	p.rescan()
	if got, want := ingestedOffset(t, p, sibling), fileSize(t, sibling); got != want {
		t.Errorf("targeted rescan skipped a file in a directory with an fsnotify event: offset = %d, want %d", got, want)
	}
}

// TestOverflowTriggersFullSweep: the fsnotify forwarder's burst-overflow branch
// signals the loop, and the next rescan is a full sweep even though the 5-min
// cadence is not due.
func TestOverflowTriggersFullSweep(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "-tmp-ovf-proj", "live.jsonl")
	mustWrite(t, live, line(uuidN("ffffffff", 1), "2026-12-12T10:00:00.000Z", "live"))

	p, clk, st := rescanPipeline(t, root)
	p.Backfill(context.Background())

	// The burst: the loop's queue is full (unbuffered, nobody receiving), so
	// the forwarder must drop the event and raise the overflow signal.
	in := make(chan fsnotify.Event, 1)
	errs := make(chan error)
	out := make(chan fsnotify.Event)
	in <- fsnotify.Event{Name: live, Op: fsnotify.Write}
	close(in)
	done := make(chan struct{})
	go func() { p.forwardEvents(in, errs, out); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("forwardEvents did not return after its input closed")
	}
	select {
	case <-p.overflow:
	default:
		t.Fatal("burst overflow raised no full-sweep signal")
	}

	// The loop answers the signal with a rescan; it must be a full sweep.
	idleNew := filepath.Join(root, "-tmp-ovf-proj", "lost.jsonl")
	mustWrite(t, idleNew, line(uuidN("ffffffff", 2), "2026-12-01T10:00:00.000Z", "lost"))
	makeIdle(t, idleNew)
	st.Reset()
	clk.Advance(time.Second)
	p.rescan()
	if got, want := ingestedOffset(t, p, idleNew), fileSize(t, idleNew); got != want {
		t.Errorf("rescan after overflow was not a full sweep: idle file offset = %d, want %d", got, want)
	}
	if st.Count(idleNew) == 0 {
		t.Errorf("rescan after overflow did not stat the idle file")
	}

	// The signal is one-shot: the following rescan is targeted again.
	st.Reset()
	clk.Advance(31 * time.Second)
	p.rescan()
	if n := st.Count(idleNew); n != 0 {
		t.Errorf("rescan after the overflow sweep stat'ed the idle file %d time(s), want 0 (targeted)", n)
	}
}

// TestRunOverflowSweepsOnNextIteration: inside Run (no watcher, hour-long
// cadences) an overflow signal makes the loop run a full sweep at once rather
// than at the next tick.
func TestRunOverflowSweepsOnNextIteration(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "-tmp-runovf-proj", "live.jsonl")
	mustWrite(t, live, line(uuidN("abababab", 1), "2026-12-12T10:00:00.000Z", "live"))

	db := testDB(t)
	bus := NewBus()
	ch, cancel := bus.Subscribe(64)
	defer cancel()
	p := NewPipeline(db, Config{ProjectsRoots: []string{root},
		RescanInterval: time.Hour, FullRescanInterval: time.Hour}, bus)
	p.newWatcher = func() (*fsnotify.Watcher, error) { return nil, errors.New("disabled by test") }

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	runDone := make(chan struct{})
	go func() { _ = p.Run(ctx); close(runDone) }()
	defer func() { stop(); <-runDone }()
	waitFor(t, ch, NoteSessionStarted, 5*time.Second) // backfill done

	idleNew := filepath.Join(root, "-tmp-runovf-proj", "lost.jsonl")
	mustWrite(t, idleNew, line(uuidN("abababab", 2), "2026-12-01T10:00:00.000Z", "lost"))
	makeIdle(t, idleNew)
	p.noteOverflow()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ingestedOffset(t, p, idleNew) == fileSize(t, idleNew) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("overflow signal did not trigger a full sweep in the running loop")
}
