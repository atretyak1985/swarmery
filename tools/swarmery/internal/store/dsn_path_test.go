package store

import (
	"os"
	"path/filepath"
	"testing"
)

// TestOpenPathWithURIChars: a database under a directory whose name holds `#`,
// `?` or `%` opens THAT file — migrated, writable, readable through
// OpenReader and OpenNoMigrate — instead of the path cut at the character a
// SQLite URI reads as a fragment or a query.
func TestOpenPathWithURIChars(t *testing.T) {
	for _, dir := range []string{"case#00", "what?", "100%", "a%23b"} {
		t.Run(dir, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), dir, "s.db")
			db, err := Open(path)
			if err != nil {
				t.Fatalf("Open(%q): %v", path, err)
			}
			defer db.Close()
			var n int
			if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil || n == 0 {
				t.Fatalf("schema_migrations: n=%d err=%v", n, err)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("the database is not at %q: %v", path, err)
			}
			for name, open := range map[string]func(string) (interface{ Close() error }, error){
				"reader":     func(p string) (interface{ Close() error }, error) { return OpenReader(p) },
				"no-migrate": func(p string) (interface{ Close() error }, error) { return OpenNoMigrate(p) },
			} {
				h, err := open(path)
				if err != nil {
					t.Fatalf("%s(%q): %v", name, path, err)
				}
				h.Close()
			}
		})
	}
}

func TestDSNPath(t *testing.T) {
	for in, want := range map[string]string{
		"/plain/s.db":      "/plain/s.db",
		"/a#b/s.db":        "/a%23b/s.db",
		"/a?b/s.db":        "/a%3Fb/s.db",
		"/100%/s.db":       "/100%25/s.db",
		"/a%23b/s.db":      "/a%2523b/s.db",
		"/sp ace/ünï/s.db": "/sp ace/ünï/s.db",
	} {
		if got := dsnPath(in); got != want {
			t.Errorf("dsnPath(%q) = %q, want %q", in, got, want)
		}
	}
}
