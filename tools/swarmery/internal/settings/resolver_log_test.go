package settings_test

import (
	"errors"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
)

// Log returns the changes newest first, bounded by limit, with both values
// and both effective values of each.
func TestResolverLogNewestFirst(t *testing.T) {
	const key = "SWARMERY_AUTOMODE_ALERT_MIN" // int, default 3
	settingstest.UnsetEnv(t, key)
	r := settingstest.Install(t)
	for _, v := range []string{"5", "6"} {
		if err := r.Set(key, v, "api"); err != nil {
			t.Fatalf("Set %s: %v", v, err)
		}
	}
	if err := r.Unset(key, "api"); err != nil {
		t.Fatal(err)
	}
	all, err := r.Log(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("Log(10) = %+v, want 3 changes", all)
	}
	newest := all[0]
	if newest.Key != key || newest.OldValue == nil || *newest.OldValue != "6" || newest.NewValue != nil ||
		newest.OldEffective != "6" || newest.NewEffective != "3" || newest.Origin != "api" || newest.ChangedAt.IsZero() {
		t.Errorf("newest = %+v, want the unset 6→default 3", newest)
	}
	if all[0].ID <= all[1].ID || all[1].ID <= all[2].ID {
		t.Errorf("ids not newest first: %d %d %d", all[0].ID, all[1].ID, all[2].ID)
	}
	two, err := r.Log(2)
	if err != nil || len(two) != 2 || two[0].ID != all[0].ID {
		t.Errorf("Log(2) = %+v, %v; want the two newest", two, err)
	}
	if _, err := settings.Default().Log(0); err == nil {
		t.Errorf("Log(0) succeeded; want an error for a limit below 1")
	}
}

// The env-only resolver has no log.
func TestResolverLogEnvOnly(t *testing.T) {
	settings.SetDefault(nil)
	if _, err := settings.Default().Log(10); !errors.Is(err, settings.ErrNoStore) {
		t.Errorf("env-only Log err = %v, want ErrNoStore", err)
	}
}

// StartupSnapshot is the effective value of every daemon key as NewResolver
// saw it; later writes do not move it, and PendingRestart compares against it
// for restart keys only.
func TestResolverStartupSnapshot(t *testing.T) {
	const restart = "SWARMERY_DISPATCH_TIMEOUT_MIN" // restart, default 45
	const live = "SWARMERY_AUTOMODE_ALERT_MIN"      // live, default 3
	t.Setenv(restart, "50")
	settingstest.UnsetEnv(t, live)
	r := settingstest.Install(t)
	snap := r.StartupSnapshot()
	if snap[restart] != "50" || snap[live] != "3" {
		t.Fatalf("snapshot = %s:%q %s:%q, want 50 (env) and 3 (default)", restart, snap[restart], live, snap[live])
	}
	snap[restart] = "mutated"
	if r.StartupSnapshot()[restart] != "50" {
		t.Errorf("StartupSnapshot returned its own map, not a copy")
	}
	if r.PendingRestart(restart) || r.PendingRestart(live) {
		t.Errorf("pending before any write")
	}
	if err := r.Set(restart, "90", "api"); err != nil {
		t.Fatal(err)
	}
	if err := r.Set(live, "9", "api"); err != nil {
		t.Fatal(err)
	}
	if !r.PendingRestart(restart) {
		t.Errorf("PendingRestart(%s) = false after a change, want true", restart)
	}
	if r.PendingRestart(live) {
		t.Errorf("PendingRestart(%s) = true, want false for a live key", live)
	}
	if r.StartupSnapshot()[restart] != "50" {
		t.Errorf("a write moved the startup snapshot")
	}
	if err := r.Unset(restart, "api"); err != nil {
		t.Fatal(err)
	}
	if r.PendingRestart(restart) {
		t.Errorf("PendingRestart(%s) = true after returning to the startup value", restart)
	}
}

// Write refusals carry sentinels the API maps to its status codes.
func TestResolverWriteSentinels(t *testing.T) {
	r := settingstest.Install(t)
	cases := []struct {
		env, value string
		want       error
	}{
		{"SWARMERY_NO_SUCH_KNOB", "1", settings.ErrUnknown},
		{"SWARMERY_CLAUDE_BIN", "/x", settings.ErrNotEditable},
		{"SWARMERY_NOTIFY_URL", "https://x", settings.ErrNotEditable},
		{"SWARMERY_MAX_RUNS", "6", settings.ErrPoolOwned},
		{"SWARMERY_AUTOMODE_ALERT_MIN", "seven", settings.ErrInvalid},
	}
	for _, c := range cases {
		if err := r.Set(c.env, c.value, "api"); !errors.Is(err, c.want) {
			t.Errorf("Set(%s, %q) err = %v, want %v", c.env, c.value, err, c.want)
		}
	}
	if err := r.Unset("SWARMERY_MAX_RUNS", "api"); !errors.Is(err, settings.ErrPoolOwned) {
		t.Errorf("Unset pool key err = %v, want ErrPoolOwned", err)
	}
}
