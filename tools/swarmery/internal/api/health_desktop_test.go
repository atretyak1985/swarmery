package api

// Plan 097-desktop-app, phase 3 (AD-6): /api/health announces the desktop
// bridge version, and it equals the SPA's DESKTOP_BRIDGE_VERSION.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

func TestHealthAnnouncesDesktopBridge(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "health.db"))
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
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v (%s)", err, body)
	}
	v, ok := got["desktopBridge"].(float64)
	if !ok || int(v) != DesktopBridgeVersion || DesktopBridgeVersion < 1 {
		t.Fatalf("desktopBridge = %v, want %d (>= 1)", got["desktopBridge"], DesktopBridgeVersion)
	}
}

func TestDesktopBridgeVersionMatchesSPA(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "lib", "desktopBridge.ts"))
	if err != nil {
		t.Fatalf("read desktopBridge.ts: %v", err)
	}
	m := regexp.MustCompile(`export const DESKTOP_BRIDGE_VERSION = (\d+);`).FindSubmatch(src)
	if m == nil {
		t.Fatal("DESKTOP_BRIDGE_VERSION not found in web/src/lib/desktopBridge.ts")
	}
	spa, _ := strconv.Atoi(string(m[1]))
	if spa != DesktopBridgeVersion {
		t.Fatalf("SPA bridge %d != daemon DesktopBridgeVersion %d", spa, DesktopBridgeVersion)
	}
}
