package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// getHealthQualityGates reads /api/health's qualityGates field, failing the
// test when the key is absent.
func getHealthQualityGates(t *testing.T) string {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "health-quality.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(body, &keys); err != nil {
		t.Fatalf("decode: %v", err)
	}
	raw, ok := keys["qualityGates"]
	if !ok {
		t.Fatalf("missing qualityGates in %s", body)
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("qualityGates = %s, want a string", raw)
	}
	return v
}

// TestHealthQualityGates pins the kill switch on /api/health (proportional
// quality gates, phase 9): "on" unless SWARMERY_QUALITY_GATES is off — the same
// reading quality.GatesDisabled gives every run start — so the dashboard can
// say the gates are off without reading the daemon's environment itself.
func TestHealthQualityGates(t *testing.T) {
	for _, c := range []struct {
		env, want string
	}{
		{"", "on"},
		{"on", "on"},
		{"off", "off"},
		{" OFF ", "off"},
		{"bogus", "on"},
	} {
		t.Run(c.env, func(t *testing.T) {
			t.Setenv(quality.EnvGates, c.env)
			if got := getHealthQualityGates(t); got != c.want {
				t.Errorf("%s=%q: qualityGates = %q, want %q", quality.EnvGates, c.env, got, c.want)
			}
		})
	}
}
