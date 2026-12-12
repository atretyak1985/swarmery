package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// The page-cache and mmap pragmas every store DSN carries (daemon-cpu-under-load
// D-3). Under load almost half the daemon's CPU was sqlite re-reading the same
// pages of a ~4 GB file through pread: each connection kept sqlite's default
// 2 MB cache. These pin the two numbers on every kind of handle the daemon and
// its CLI open — the writer, the no-migrate CLI handle, and each reader of the
// pool (the pragma is per connection, so a reader that skipped it would quietly
// bring the default back).
const (
	wantCacheSize = -32768    // KiB when negative: 32 MB per connection
	wantMmapSize  = 268435456 // 256 MB
)

func assertCachePragmas(t *testing.T, label string, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) {
	t.Helper()
	var cache, mmap int64
	if err := q.QueryRowContext(context.Background(), `PRAGMA cache_size`).Scan(&cache); err != nil {
		t.Fatalf("%s: PRAGMA cache_size: %v", label, err)
	}
	if cache != wantCacheSize {
		t.Errorf("%s: cache_size = %d, want %d", label, cache, wantCacheSize)
	}
	if err := q.QueryRowContext(context.Background(), `PRAGMA mmap_size`).Scan(&mmap); err != nil {
		t.Fatalf("%s: PRAGMA mmap_size: %v", label, err)
	}
	if mmap != wantMmapSize {
		t.Errorf("%s: mmap_size = %d, want %d", label, mmap, wantMmapSize)
	}
}

func TestOpenSetsCacheAndMmapPragmas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "swarmery.db")
	w, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer w.Close()
	assertCachePragmas(t, "writer", w)
}

func TestOpenNoMigrateSetsCacheAndMmapPragmas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "swarmery.db")
	w, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	w.Close()
	db, err := OpenNoMigrate(path)
	if err != nil {
		t.Fatalf("OpenNoMigrate: %v", err)
	}
	defer db.Close()
	assertCachePragmas(t, "no-migrate", db)
}

func TestOpenReaderSetsCacheAndMmapPragmasOnEveryConn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "swarmery.db")
	w, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer w.Close()
	r, err := OpenReader(path)
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer r.Close()
	// Two connections held at once, so the pool has to open a second one: the
	// pragma must come from the DSN, not from a one-off Exec on the first conn.
	ctx := context.Background()
	c1, err := r.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := r.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	assertCachePragmas(t, "reader conn 1", c1)
	assertCachePragmas(t, "reader conn 2", c2)
}
