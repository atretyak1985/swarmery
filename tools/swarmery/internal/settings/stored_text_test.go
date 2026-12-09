package settings_test

// A stored value is kept in the text its read site reads with the meaning the
// operator chose (review R1-1). The site checks themselves live with the sites
// (cmd/swarmery stored_switch_test.go and its siblings); these tests pin the
// resolver side: one text per meaning, and the same rule on the load path a
// hand edit or another daemon's row goes through.

import (
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
)

// TestStoredSwitch_OneTextPerMeaning: every accepted spelling of on is stored
// as one text, every spelling of off as another, for every editable switch.
func TestStoredSwitch_OneTextPerMeaning(t *testing.T) {
	r := newResolver(t, openDB(t))
	for _, s := range settings.All() {
		if s.Kind != settings.KindDaemon || !s.Editable || s.PoolKey != "" || s.Type != settings.TypeBool {
			continue
		}
		texts := map[bool]map[string]bool{true: {}, false: {}}
		for want, words := range map[bool][]string{true: settingstest.On, false: settingstest.Off} {
			for _, w := range words {
				if err := r.Set(s.Env, w, "test"); err != nil {
					t.Fatalf("Set(%s, %q): %v", s.Env, w, err)
				}
				texts[want][r.Get(s.Env)] = true
			}
		}
		if len(texts[true]) != 1 || len(texts[false]) != 1 {
			t.Errorf("%s: on is stored as %v, off as %v; want one text each", s.Env, texts[true], texts[false])
			continue
		}
		for on := range texts[true] {
			if texts[false][on] {
				t.Errorf("%s: on and off are both stored as %q", s.Env, on)
			}
		}
	}
}

// TestStoredSwitch_LoadedRowIsRewritten: a row stored as "off" for a switch
// whose site turns off only on "0" reads as "0" once loaded.
func TestStoredSwitch_LoadedRowIsRewritten(t *testing.T) {
	const key = "SWARMERY_STALL"
	unsetEnv(t, key)
	db := openDB(t)
	storeRow(t, db, key, "off")
	r := newResolver(t, db)
	if got := r.Getenv(key); got != "0" {
		t.Errorf("Getenv(%s) with a stored off = %q, want 0 (the stall detector's off)", key, got)
	}
	if w := r.Warnings(); len(w) != 0 {
		t.Errorf("Warnings = %v, want none", w)
	}
}

// TestStoredOff_RefusedWhereTheSiteCannotReadIt: "off" is refused for a number
// whose site parses it as a malformed value — by Set, and on the load path.
func TestStoredOff_RefusedWhereTheSiteCannotReadIt(t *testing.T) {
	const key = "SWARMERY_MAX_CONCURRENT" // dispatch: a positive whole number, else the default
	unsetEnv(t, key)
	db := openDB(t)
	storeRow(t, db, key, "off")
	r := newResolver(t, db)
	if got := r.Getenv(key); got != "" {
		t.Errorf("Getenv(%s) with a stored off = %q, want the row ignored", key, got)
	}
	if w := r.Warnings(); len(w) != 1 || !strings.Contains(w[0], key) {
		t.Errorf("Warnings = %v, want one naming %s", w, key)
	}
	if err := r.Set(key, "off", "test"); err == nil {
		t.Errorf("Set(%s, off) = nil, want a refusal", key)
	}
	if err := r.Set(key, "3", "test"); err != nil {
		t.Errorf("Set(%s, 3): %v", key, err)
	}
}
