package settings_test

// The resolver's contract (settings resolver plan, phase 2, D-1): a registered
// daemon key resolves stored → env → default; a stored value applies only to
// an Editable key, and a stored row for any other key is ignored and reported;
// before a store-backed resolver is installed, every read is env → default.

import (
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// openDB is a fresh, fully migrated store.
func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/settings.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// storeRow writes a daemon_settings row behind the resolver's back, as an
// older or newer daemon (or a hand edit) could have left it.
func storeRow(t *testing.T, db *sql.DB, key, value string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO daemon_settings (key, value, origin, updated_at) VALUES (?, ?, 'api', '2026-12-09T00:00:00Z')`,
		key, value); err != nil {
		t.Fatalf("store %s: %v", key, err)
	}
}

func newResolver(t *testing.T, db *sql.DB) *settings.Resolver {
	t.Helper()
	r, err := settings.NewResolver(db)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	return r
}

// unsetEnv clears key for this test and restores it afterwards.
func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	os.Unsetenv(key)
}

// useDefault installs r as settings.Default for this test only.
func useDefault(t *testing.T, r *settings.Resolver) {
	t.Helper()
	settings.SetDefault(r)
	t.Cleanup(func() { settings.SetDefault(nil) })
}

const editableKey = "SWARMERY_DISPATCH_TIMEOUT_MIN" // daemon, editable, int, default 45

func TestResolver_Precedence(t *testing.T) {
	spec, ok := settings.Lookup(editableKey)
	if !ok || spec.Kind != settings.KindDaemon || !spec.Editable || spec.Default != "45" {
		t.Fatalf("fixture drifted: %s = %+v", editableKey, spec)
	}

	// default: nothing stored, env unset
	unsetEnv(t, editableKey)
	r := newResolver(t, openDB(t))
	if got := r.Get(editableKey); got != "45" {
		t.Errorf("default: Get = %q, want 45", got)
	}
	v := r.Value(editableKey)
	if v.Effective != "45" || v.Source != settings.SourceDefault || v.Stored != nil || v.EnvRaw != "" {
		t.Errorf("default: Value = %+v", v)
	}
	if got := r.Getenv(editableKey); got != "" {
		t.Errorf("default: Getenv = %q, want \"\" (no default applied)", got)
	}
	if _, ok := r.LookupEnv(editableKey); ok {
		t.Error("default: LookupEnv ok = true, want false")
	}

	// env beats default
	t.Setenv(editableKey, "60")
	if got := r.Get(editableKey); got != "60" {
		t.Errorf("env: Get = %q, want 60", got)
	}
	if v := r.Value(editableKey); v.Source != settings.SourceEnv || v.EnvRaw != "60" || v.Stored != nil {
		t.Errorf("env: Value = %+v", v)
	}
	if got := r.Int(editableKey); got != 60 {
		t.Errorf("env: Int = %d, want 60", got)
	}

	// stored beats env
	db := openDB(t)
	storeRow(t, db, editableKey, "90")
	r = newResolver(t, db)
	if got := r.Get(editableKey); got != "90" {
		t.Errorf("stored: Get = %q, want 90", got)
	}
	v = r.Value(editableKey)
	if v.Effective != "90" || v.Source != settings.SourceStored || v.Stored == nil || *v.Stored != "90" || v.EnvRaw != "60" {
		t.Errorf("stored: Value = %+v", v)
	}
	if got := r.Getenv(editableKey); got != "90" {
		t.Errorf("stored: Getenv = %q, want 90", got)
	}
	if got, ok := r.LookupEnv(editableKey); !ok || got != "90" {
		t.Errorf("stored: LookupEnv = %q, %v; want 90, true", got, ok)
	}
	if got := r.Int(editableKey); got != 90 {
		t.Errorf("stored: Int = %d, want 90", got)
	}
}

func TestResolver_NonEditableStoredRowIgnored(t *testing.T) {
	for _, key := range []string{
		"SWARMERY_PORT",     // daemon, env-only (read before the store opens)
		"SWARMERY_MAX_RUNS", // daemon, owned by poolcfg
		"SWARMERY_PPROF",    // dev
		"SWARMERY_CPU_CAP",  // child
	} {
		if s, ok := settings.Lookup(key); !ok || s.Editable {
			t.Fatalf("fixture drifted: %s = %+v, want a registered non-editable key", key, s)
		}
	}
	db := openDB(t)
	storeRow(t, db, "SWARMERY_PORT", "9999")
	storeRow(t, db, "SWARMERY_MAX_RUNS", "12")
	storeRow(t, db, "SWARMERY_PPROF", "127.0.0.1:1")
	storeRow(t, db, "SWARMERY_CPU_CAP", "3")
	storeRow(t, db, "SWARMERY_NOT_A_SETTING", "x")
	unsetEnv(t, "SWARMERY_PORT")
	unsetEnv(t, "SWARMERY_MAX_RUNS")
	unsetEnv(t, "SWARMERY_PPROF")
	unsetEnv(t, "SWARMERY_CPU_CAP")
	r := newResolver(t, db)

	if got := r.Get("SWARMERY_PORT"); got != "7777" {
		t.Errorf("Get(PORT) = %q, want the default 7777 (stored row ignored)", got)
	}
	if v := r.Value("SWARMERY_PORT"); v.Source != settings.SourceDefault || v.Stored != nil {
		t.Errorf("Value(PORT) = %+v, want source default and no stored value", v)
	}
	for _, key := range []string{"SWARMERY_PORT", "SWARMERY_MAX_RUNS", "SWARMERY_PPROF", "SWARMERY_CPU_CAP", "SWARMERY_NOT_A_SETTING"} {
		if got := r.Getenv(key); got != "" {
			t.Errorf("Getenv(%s) = %q, want \"\" (stored row ignored, env unset)", key, got)
		}
		found := false
		for _, w := range r.Warnings() {
			if strings.Contains(w, key) {
				found = true
			}
		}
		if !found {
			t.Errorf("Warnings() = %q, want one naming the ignored row %s", r.Warnings(), key)
		}
	}

	t.Setenv("SWARMERY_PORT", "8888")
	if got := r.Get("SWARMERY_PORT"); got != "8888" {
		t.Errorf("Get(PORT) with env = %q, want 8888", got)
	}
	if got := r.Getenv("SWARMERY_PORT"); got != "8888" {
		t.Errorf("Getenv(PORT) with env = %q, want 8888", got)
	}
}

func TestResolver_PreStoreReadsEnvThenDefault(t *testing.T) {
	settings.SetDefault(nil)
	if settings.Default() == nil {
		t.Fatal("Default() = nil before a store-backed resolver is set; want the env-only resolver")
	}
	unsetEnv(t, editableKey)
	if got := settings.Get(editableKey); got != "45" {
		t.Errorf("pre-store Get = %q, want the default 45", got)
	}
	if got := settings.Getenv(editableKey); got != "" {
		t.Errorf("pre-store Getenv = %q, want \"\"", got)
	}
	t.Setenv(editableKey, "61")
	if got := settings.Get(editableKey); got != "61" {
		t.Errorf("pre-store Get with env = %q, want 61", got)
	}
	if got := settings.Getenv(editableKey); got != "61" {
		t.Errorf("pre-store Getenv with env = %q, want 61", got)
	}
	if got, ok := settings.LookupEnv(editableKey); !ok || got != "61" {
		t.Errorf("pre-store LookupEnv = %q, %v; want 61, true", got, ok)
	}
	if v := settings.Default().Value(editableKey); v.Source != settings.SourceEnv {
		t.Errorf("pre-store Value = %+v, want source env", v)
	}
}

func TestResolver_SetDefaultInstallsTheStore(t *testing.T) {
	t.Setenv(editableKey, "61")
	db := openDB(t)
	storeRow(t, db, editableKey, "75")
	useDefault(t, newResolver(t, db))
	if got := settings.Get(editableKey); got != "75" {
		t.Errorf("Get after SetDefault = %q, want the stored 75", got)
	}
	if got := settings.Getenv(editableKey); got != "75" {
		t.Errorf("Getenv after SetDefault = %q, want the stored 75", got)
	}
	settings.SetDefault(nil)
	if got := settings.Get(editableKey); got != "61" {
		t.Errorf("Get after SetDefault(nil) = %q, want env 61 again", got)
	}
}

func TestResolver_UnregisteredKeysPassThrough(t *testing.T) {
	r := newResolver(t, openDB(t))
	t.Setenv("SWARMERY_NOT_A_SETTING", "raw")
	if got := r.Get("SWARMERY_NOT_A_SETTING"); got != "raw" {
		t.Errorf("Get(unregistered) = %q, want the env value", got)
	}
	t.Setenv("SWARMERY_RESOLVER_TEST_OTHER", "plain")
	if got := r.Getenv("SWARMERY_RESOLVER_TEST_OTHER"); got != "plain" {
		t.Errorf("Getenv(unregistered) = %q, want the env value", got)
	}
	if got := r.Getenv("HOME"); got != os.Getenv("HOME") {
		t.Errorf("Getenv(HOME) = %q, want os.Getenv's %q", got, os.Getenv("HOME"))
	}
	unsetEnv(t, "SWARMERY_RESOLVER_TEST_UNSET")
	if _, ok := r.LookupEnv("SWARMERY_RESOLVER_TEST_UNSET"); ok {
		t.Error("LookupEnv(unset, unregistered) ok = true")
	}
	t.Setenv("SWARMERY_RESOLVER_TEST_EMPTY", "")
	if got, ok := r.LookupEnv("SWARMERY_RESOLVER_TEST_EMPTY"); !ok || got != "" {
		t.Errorf("LookupEnv(set empty) = %q, %v; want \"\", true (os.LookupEnv semantics)", got, ok)
	}
}

func TestResolver_SetAndUnset(t *testing.T) {
	unsetEnv(t, editableKey)
	db := openDB(t)
	r := newResolver(t, db)

	if err := r.Set(editableKey, "50", "api"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got := r.Get(editableKey); got != "50" {
		t.Errorf("Get after Set = %q, want 50 (live, no reload)", got)
	}
	var value, origin string
	if err := db.QueryRow(`SELECT value, origin FROM daemon_settings WHERE key = ?`, editableKey).Scan(&value, &origin); err != nil {
		t.Fatalf("stored row: %v", err)
	}
	if value != "50" || origin != "api" {
		t.Errorf("stored row = %q/%q, want 50/api", value, origin)
	}
	// a fresh resolver over the same store sees it
	if got := newResolver(t, db).Get(editableKey); got != "50" {
		t.Errorf("reloaded Get = %q, want 50", got)
	}
	// same value again: no second log row
	if err := r.Set(editableKey, "50", "api"); err != nil {
		t.Fatalf("Set same: %v", err)
	}
	if err := r.Unset(editableKey, "api"); err != nil {
		t.Fatalf("Unset: %v", err)
	}
	if got := r.Get(editableKey); got != "45" {
		t.Errorf("Get after Unset = %q, want the default 45", got)
	}
	rows, err := db.Query(`SELECT old_value, new_value, old_effective, new_effective FROM daemon_settings_log WHERE key = ? ORDER BY id`, editableKey)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type logRow struct {
		old, new       sql.NullString
		oldEff, newEff string
	}
	var got []logRow
	for rows.Next() {
		var lr logRow
		if err := rows.Scan(&lr.old, &lr.new, &lr.oldEff, &lr.newEff); err != nil {
			t.Fatal(err)
		}
		got = append(got, lr)
	}
	if len(got) != 2 {
		t.Fatalf("log rows = %d (%+v), want 2: set, unset (the repeated set logs nothing)", len(got), got)
	}
	if got[0].old.Valid || got[0].new.String != "50" || got[0].oldEff != "45" || got[0].newEff != "50" {
		t.Errorf("set log row = %+v", got[0])
	}
	if got[1].old.String != "50" || got[1].new.Valid || got[1].oldEff != "50" || got[1].newEff != "45" {
		t.Errorf("unset log row = %+v", got[1])
	}

	for _, bad := range []struct{ key, value string }{
		{"SWARMERY_PORT", "8080"},           // not editable
		{"SWARMERY_MAX_RUNS", "3"},          // poolcfg owns it
		{"SWARMERY_NOT_A_SETTING", "1"},     // unregistered
		{editableKey, "soon"},               // not an int
		{editableKey, ""},                   // empty: use Unset
		{"SWARMERY_DISPATCH_EFFORT", "big"}, // not in the enum
		{"SWARMERY_PHASERUN_TIMEOUT", "4"},  // not a duration
		{"SWARMERY_STALL", "maybe"},         // not a bool
	} {
		if err := r.Set(bad.key, bad.value, "api"); err == nil {
			t.Errorf("Set(%s, %q) = nil, want an error", bad.key, bad.value)
		}
	}
	if err := r.Set("SWARMERY_DISPATCH_EFFORT", "high", ""); err == nil {
		t.Error("Set with an empty origin = nil, want an error")
	}
}

func TestResolver_Typed(t *testing.T) {
	r := newResolver(t, openDB(t))

	unsetEnv(t, "SWARMERY_STALL") // bool, default on
	if !r.Bool("SWARMERY_STALL") {
		t.Error("Bool(STALL) unset = false, want the default on")
	}
	for _, off := range []string{"0", "off", "false", "no", "OFF"} {
		t.Setenv("SWARMERY_STALL", off)
		if r.Bool("SWARMERY_STALL") {
			t.Errorf("Bool(STALL=%q) = true", off)
		}
	}
	t.Setenv("SWARMERY_STALL", "garbage")
	if !r.Bool("SWARMERY_STALL") {
		t.Error("Bool(STALL=garbage) = false, want the default on")
	}

	unsetEnv(t, "SWARMERY_PHASERUN_TIMEOUT") // duration, default 4h
	if got := r.Duration("SWARMERY_PHASERUN_TIMEOUT"); got != 4*time.Hour {
		t.Errorf("Duration unset = %s, want 4h", got)
	}
	t.Setenv("SWARMERY_PHASERUN_TIMEOUT", "90s")
	if got := r.Duration("SWARMERY_PHASERUN_TIMEOUT"); got != 90*time.Second {
		t.Errorf("Duration(90s) = %s", got)
	}
	t.Setenv("SWARMERY_PHASERUN_TIMEOUT", "later")
	if got := r.Duration("SWARMERY_PHASERUN_TIMEOUT"); got != 4*time.Hour {
		t.Errorf("Duration(invalid) = %s, want the default 4h", got)
	}

	t.Setenv(editableKey, "lots")
	if got := r.Int(editableKey); got != 45 {
		t.Errorf("Int(invalid) = %d, want the default 45", got)
	}
}

func TestResolver_PoolKeysDelegateValue(t *testing.T) {
	const key = "SWARMERY_MAX_RUNS"
	spec, _ := settings.Lookup(key)
	if spec.PoolKey == "" {
		t.Fatalf("fixture drifted: %s has no PoolKey", key)
	}
	t.Setenv(key, "5")
	r := newResolver(t, openDB(t))
	if v := r.Value(key); v.Effective != "5" || v.Source != settings.SourceEnv {
		t.Errorf("Value without a delegate = %+v, want env 5", v)
	}
	stored := "7"
	var asked string
	r.DelegatePool(func(poolKey string) (settings.Value, bool) {
		asked = poolKey
		return settings.Value{Effective: "7", Source: settings.SourceStored, Stored: &stored}, true
	})
	v := r.Value(key)
	if asked != spec.PoolKey {
		t.Errorf("delegate asked for %q, want %q", asked, spec.PoolKey)
	}
	if v.Effective != "7" || v.Source != settings.SourceStored || v.Stored == nil || *v.Stored != "7" || v.EnvRaw != "5" {
		t.Errorf("delegated Value = %+v, want the pool's stored 7 with EnvRaw 5", v)
	}
	// display only: reads keep poolcfg's semantics (env → default, never a stored row here)
	if got := r.Getenv(key); got != "5" {
		t.Errorf("Getenv(%s) = %q, want the env 5 (poolcfg owns stored values)", key, got)
	}
}
