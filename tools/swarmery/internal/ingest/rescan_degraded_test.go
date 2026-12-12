package ingest

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// TestTargetedRescanListsUnwatchedDirs: a directory fsnotify refused to watch
// never produces an event, so every targeted rescan re-lists it — a new
// transcript there is found within RescanInterval, not at the full sweep.
func TestTargetedRescanListsUnwatchedDirs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "-tmp-unwatched-proj")
	mustWrite(t, filepath.Join(dir, "a.jsonl"), line(uuidN("cdcdcdcd", 1), "2026-12-12T10:00:00.000Z", "a"))

	p, clk, _ := rescanPipeline(t, root)
	p.Backfill(context.Background())
	p.unwatched[dir] = struct{}{}

	fresh := filepath.Join(dir, "b.jsonl")
	mustWrite(t, fresh, line(uuidN("cdcdcdcd", 2), "2026-12-01T10:00:00.000Z", "b"))
	makeIdle(t, fresh)

	clk.Advance(31 * time.Second)
	p.rescan()
	if got, want := ingestedOffset(t, p, fresh), fileSize(t, fresh); got != want {
		t.Errorf("targeted rescan skipped a transcript in an unwatched dir: offset = %d, want %d", got, want)
	}
	// Excluded/non-transcript files in the dir are not swept in.
	if isTranscriptUnder(root, filepath.Join(dir, "x", "y.jsonl")) {
		t.Error("a companion-dir file outside subagents/ counted as a transcript")
	}
	if !isTranscriptUnder(root, filepath.Join(dir, "s", "subagents", "agent-1.jsonl")) {
		t.Error("a sidechain transcript was not recognised")
	}
}

// TestRescanOnlyModeAlwaysFullSweeps: with no fsnotify watcher at all, the
// targeted set can never learn of a new file, so every rescan is a full sweep.
func TestRescanOnlyModeAlwaysFullSweeps(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "-tmp-noinotify-proj", "a.jsonl"),
		line(uuidN("dededede", 1), "2026-12-12T10:00:00.000Z", "a"))

	p, clk, _ := rescanPipeline(t, root)
	p.Backfill(context.Background())
	p.rescanOnly = true

	fresh := filepath.Join(root, "-tmp-noinotify-new", "b.jsonl")
	mustWrite(t, fresh, line(uuidN("dededede", 2), "2026-12-01T10:00:00.000Z", "b"))
	makeIdle(t, fresh)

	clk.Advance(31 * time.Second)
	p.rescan()
	if got, want := ingestedOffset(t, p, fresh), fileSize(t, fresh); got != want {
		t.Errorf("rescan-only mode did not full-sweep: offset = %d, want %d", got, want)
	}
}
