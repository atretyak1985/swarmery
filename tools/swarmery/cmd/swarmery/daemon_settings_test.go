package main

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// TestAttachDaemonSettings_InstallsTheStore: once serve has opened the store,
// a stored editable value wins over the env for every package-level read.
func TestAttachDaemonSettings_InstallsTheStore(t *testing.T) {
	const key = "SWARMERY_DISPATCH_TIMEOUT_MIN"
	db, err := store.Open(t.TempDir() + "/settings.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	t.Cleanup(func() { settings.SetDefault(nil) })
	t.Setenv(key, "50")
	if _, err := db.Exec(`INSERT INTO daemon_settings (key, value, origin, updated_at)
		VALUES (?, '77', 'api', '2026-12-09T00:00:00Z')`, key); err != nil {
		t.Fatal(err)
	}

	r := attachDaemonSettings(db)
	if r == nil || settings.Default() != r {
		t.Fatalf("attachDaemonSettings = %p, Default() = %p; want the store-backed resolver installed", r, settings.Default())
	}
	if got := settings.Get(key); got != "77" {
		t.Errorf("settings.Get = %q, want the stored 77", got)
	}
	if got := settings.Getenv(key); got != "77" {
		t.Errorf("settings.Getenv = %q, want the stored 77", got)
	}
}

// TestAttachDaemonSettings_FailureKeepsTheEnv: a store whose daemon_settings
// table cannot be read leaves the env-only resolver in force.
func TestAttachDaemonSettings_FailureKeepsTheEnv(t *testing.T) {
	const key = "SWARMERY_DISPATCH_TIMEOUT_MIN"
	db, err := store.Open(t.TempDir() + "/bare.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DROP TABLE daemon_settings`); err != nil {
		t.Fatal(err)
	}
	settings.SetDefault(nil)
	t.Cleanup(func() { settings.SetDefault(nil) })
	t.Setenv(key, "50")

	if r := attachDaemonSettings(db); r != nil {
		t.Fatalf("attachDaemonSettings over an unmigrated store = %p, want nil", r)
	}
	if got := settings.Get(key); got != "50" {
		t.Errorf("settings.Get = %q, want the env 50", got)
	}
}

// TestPoolSettingValue: a poolcfg-owned key shows the resource-settings value.
func TestPoolSettingValue(t *testing.T) {
	db, err := store.Open(t.TempDir() + "/pool.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	t.Setenv(poolcfg.EnvMaxRuns, "")
	pool, err := poolcfg.New(db, poolcfg.DetectMachine(func() (int, error) { return 16384, nil }), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Set(poolcfg.KeySessionsMax, "3", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	r, err := settings.NewResolver(db)
	if err != nil {
		t.Fatal(err)
	}
	r.DelegatePool(poolSettingValue(pool))
	v := r.Value(poolcfg.EnvMaxRuns)
	if v.Effective != "3" || v.Source != settings.SourceStored || v.Stored == nil || *v.Stored != "3" || v.Env != poolcfg.EnvMaxRuns {
		t.Errorf("Value(%s) = %+v, want the pool's stored 3", poolcfg.EnvMaxRuns, v)
	}
}
