package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// schemaOf lists a database's schema objects and applied migrations, in a
// stable order, so two databases can be compared as text.
func schemaOf(t *testing.T, db *sql.DB) string {
	t.Helper()
	var b strings.Builder
	for _, q := range []string{
		`SELECT type || ' ' || name || ' ' || tbl_name || ' ' || COALESCE(sql, '') FROM sqlite_master ORDER BY type, name`,
		`SELECT version || ' ' || name FROM schema_migrations ORDER BY version`,
	} {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			b.WriteString(s)
			b.WriteByte('\n')
		}
		rows.Close()
	}
	return b.String()
}

// TestOpenSeedsFreshFileWithReplayedSchema: a fresh file opened through the
// template ends up with exactly the schema a full replay of the migrations
// builds, and its applied_at is the time of this Open.
func TestOpenSeedsFreshFileWithReplayedSchema(t *testing.T) {
	replay, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "replay.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer replay.Close()
	replay.SetMaxOpenConns(1)
	if err := Migrate(replay); err != nil {
		t.Fatal(err)
	}

	before := time.Now().UTC().Add(-time.Second)
	path := filepath.Join(t.TempDir(), "seeded.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if got, want := schemaOf(t, db), schemaOf(t, replay); got != want {
		t.Fatalf("seeded schema differs from a replay\n--- seeded\n%s\n--- replay\n%s", got, want)
	}
	var oldest string
	if err := db.QueryRow(`SELECT MIN(applied_at) FROM schema_migrations`).Scan(&oldest); err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, oldest)
	if err != nil {
		t.Fatal(err)
	}
	if at.Before(before.Truncate(time.Second)) {
		t.Errorf("oldest applied_at = %v, want this Open's time (≥ %v)", at, before)
	}
	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q, %v; want wal", mode, err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != privateFileMode {
		t.Errorf("seeded file mode = %v, %v; want %v", fi.Mode().Perm(), err, privateFileMode)
	}
}

// TestOpenNeverSeedsAnExistingDatabase: a database with content is reopened as
// is, so its rows and its original applied_at survive.
func TestOpenNeverSeedsAnExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE schema_migrations SET applied_at = '2020-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if isFreshFile(path) {
		t.Fatal("a migrated database reads as fresh")
	}

	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE applied_at <> '2020-01-01T00:00:00Z'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d schema_migrations rows were re-stamped on reopen; want 0", n)
	}
}

// TestIsFreshFile: only an empty on-disk file whose -wal sidecar is absent or
// empty is fresh.
func TestIsFreshFile(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.db")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	walFull := filepath.Join(dir, "walfull.db")
	if err := os.WriteFile(walFull, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(walFull+"-wal", []byte("frames"), 0o600); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(dir, "full.db")
	if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		empty:                            true,
		walFull:                          false,
		full:                             false,
		filepath.Join(dir, "missing.db"): false,
		":memory:":                       false,
	} {
		if got := isFreshFile(path); got != want {
			t.Errorf("isFreshFile(%s) = %t, want %t", path, got, want)
		}
	}
}
