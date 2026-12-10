package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// A brand-new database file is seeded with a copy of a fully migrated one
// instead of replaying every migration on it.
//
// Replaying is the expensive part of Open: well over a hundred migrations,
// each its own transaction, several of them table rebuilds, run by a pure-Go
// SQLite. That costs hundreds of milliseconds of CPU per fresh database. The
// daemon pays it once in its life. A test binary pays it once per store it
// opens, and a package with hundreds of fresh stores pushed `go test`
// past its default ten-minute bound on a loaded machine.
//
// The template is built ONCE per process by running exactly Migrate on a
// scratch file, and its bytes are copied verbatim into each fresh file. The
// copy is byte-exact (no VACUUM, so implicit rowids and AUTOINCREMENT counters
// are whatever the migrations left). Every schema_migrations row is then
// re-stamped with the time of THIS Open. applied_at is read as a cutoff
// (MigrationAppliedAt), so it must stay "when this database was migrated",
// never "when the process built its template". Migrate still runs afterwards
// and finds every version applied, so a template that fell behind the embedded
// set could only leave work for Migrate to finish, never skip it.
//
// An existing database (any byte on disk, or a -wal sidecar holding data) is
// never touched. If the template cannot be built, Open falls back to
// replaying the migrations, which surfaces the same error the template build
// hit.

var migratedTemplate struct {
	once sync.Once
	data []byte
	err  error
}

// templateBytes returns the process's migrated template, building it on first
// use.
func templateBytes() ([]byte, error) {
	migratedTemplate.once.Do(func() {
		migratedTemplate.data, migratedTemplate.err = buildTemplate()
	})
	return migratedTemplate.data, migratedTemplate.err
}

// buildTemplate migrates a scratch database and returns its file's bytes. The
// scratch file uses a rollback journal (so all of it lives in the one file)
// without fsync, because it is deleted right after it is read.
func buildTemplate() ([]byte, error) {
	dir, err := os.MkdirTemp("", "swarmery-store-template-")
	if err != nil {
		return nil, fmt.Errorf("template dir: %w", err)
	}
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "template.db")
	db, err := sql.Open("sqlite", "file:"+p+"?_pragma=journal_mode(DELETE)&_pragma=synchronous(OFF)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("open template: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := Migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := db.Close(); err != nil {
		return nil, fmt.Errorf("close template: %w", err)
	}
	return os.ReadFile(p)
}

// isFreshFile reports whether path is an on-disk database file with no content
// yet: zero bytes, and no -wal sidecar holding frames (a WAL database can keep
// all of its content in the sidecar until a checkpoint).
func isFreshFile(path string) bool {
	if !onDisk(path) {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() != 0 {
		return false
	}
	wal, err := os.Stat(path + "-wal")
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	return err == nil && wal.Size() == 0
}

// seedFromTemplate writes the migrated template into path when path is a
// fresh file. It reports whether it seeded. A false with a nil error means
// "not seeded, replay the migrations as before".
func seedFromTemplate(path string) (bool, error) {
	if !isFreshFile(path) {
		return false, nil
	}
	data, err := templateBytes()
	if err != nil || len(data) == 0 {
		return false, nil // Migrate reports the real error on the replay path
	}
	// O_TRUNC on the existing file keeps the 0600 mode createPrivate gave it.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return false, fmt.Errorf("seed db file: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return false, fmt.Errorf("seed db file: %w", err)
	}
	if err := f.Close(); err != nil {
		return false, fmt.Errorf("seed db file: %w", err)
	}
	return true, nil
}

// restampApplied sets every migration's applied_at to now, the format
// Migrate writes, so a seeded database reads as migrated by this Open.
func restampApplied(db *sql.DB) error {
	if _, err := db.Exec(`UPDATE schema_migrations SET applied_at = ?`,
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("stamp seeded migrations: %w", err)
	}
	return nil
}
