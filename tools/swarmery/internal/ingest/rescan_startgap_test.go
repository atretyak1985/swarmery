package ingest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

// TestRunSweepsTranscriptsCreatedBeforeWatch: a transcript created after
// Backfill listed the roots but before the fsnotify watches took hold sends
// no event, and it is in no recent set. On a big root the backfill takes
// tens of seconds, so a session that starts inside it and then goes quiet
// must still be ingested at once, not at the next full sweep.
func TestRunSweepsTranscriptsCreatedBeforeWatch(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "-tmp-startgap-proj", "first.jsonl")
	mustWrite(t, first, line(uuidN("cdcdcdcd", 1), "2026-12-12T10:00:00.000Z", "first"))

	db := testDB(t)
	bus := NewBus()
	ch, cancel := bus.Subscribe(64)
	defer cancel()
	p := NewPipeline(db, Config{ProjectsRoots: []string{root},
		RescanInterval: time.Hour, FullRescanInterval: time.Hour}, bus)

	// The gap: the watcher factory runs right after Backfill; a transcript
	// written there predates every watch.
	gap := filepath.Join(root, "-tmp-startgap-proj", "gap.jsonl")
	p.newWatcher = func() (*fsnotify.Watcher, error) {
		mustWrite(t, gap, line(uuidN("cdcdcdcd", 2), "2026-12-12T10:00:01.000Z", "gap"))
		return fsnotify.NewWatcher()
	}

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	runDone := make(chan struct{})
	go func() { _ = p.Run(ctx); close(runDone) }()
	defer func() { stop(); <-runDone }()
	waitFor(t, ch, NoteSessionStarted, 5*time.Second) // backfill done

	// The note can precede the watcher factory; poll until gap exists and is
	// fully ingested.
	var want int64 = -2
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if fi, err := os.Stat(gap); err == nil {
			want = fi.Size()
			if ingestedOffset(t, p, gap) == want {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("transcript created between backfill and the watches was not ingested: offset = %d, want %d",
		ingestedOffset(t, p, gap), want)
}
