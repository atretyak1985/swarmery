// Package settingstest drives a read site through the store-backed resolver —
// a stored value, the way the dashboard will write one — rather than through
// the environment. A test that uses it changes settings.Default and the
// process environment, so it must not run in parallel.
package settingstest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// Origin is the writer name the helpers store values under.
const Origin = "test"

// On and Off are the switch spellings the resolver accepts for a stored bool,
// case and surrounding space included.
var (
	On  = []string{"on", "1", "true", "yes", "ON", " Yes "}
	Off = []string{"off", "0", "false", "no", "OFF", " No "}
)

// Install opens a fresh, fully migrated store under t.TempDir, installs a
// resolver over it as settings.Default until the test ends, and returns it.
func Install(t testing.TB) *settings.Resolver {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatalf("settingstest: open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	r, err := settings.NewResolver(db)
	if err != nil {
		t.Fatalf("settingstest: NewResolver: %v", err)
	}
	settings.SetDefault(r)
	t.Cleanup(func() { settings.SetDefault(nil) })
	return r
}

// UnsetEnv removes key from the environment for the rest of the test.
func UnsetEnv(t testing.TB, key string) {
	t.Helper()
	t.Setenv(key, "")
	os.Unsetenv(key)
}

// Switch stores every spelling in On and then in Off for key, with key unset
// in the environment so only the stored value can decide, and fails t unless
// on — the read site's own view of the switch — reports true after each On
// spelling and false after each Off spelling.
func Switch(t *testing.T, key string, on func() bool) {
	t.Helper()
	UnsetEnv(t, key)
	r := Install(t)
	for _, want := range []bool{true, false} {
		words := Off
		if want {
			words = On
		}
		for _, w := range words {
			if err := r.Set(key, w, Origin); err != nil {
				t.Errorf("Set(%s, %q): %v", key, w, err)
				continue
			}
			if got := on(); got != want {
				t.Errorf("%s stored as %q (read back %q): the site reads it as on=%v, want %v",
					key, w, settings.Getenv(key), got, want)
			}
		}
	}
}

// StoredOff stores "off" for key, with key unset in the environment, and fails t
// unless the resolver accepts it and off — the read site's own view — reports
// that the key's feature is disabled.
func StoredOff(t *testing.T, key string, off func() bool) {
	t.Helper()
	UnsetEnv(t, key)
	r := Install(t)
	if err := r.Set(key, "off", Origin); err != nil {
		t.Fatalf("Set(%s, off): %v", key, err)
	}
	if !off() {
		t.Errorf("%s stored as off (read back %q): the site does not read it as off", key, settings.Getenv(key))
	}
}
