package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const enableUUID = "5e000000-0000-4000-8000-00000000000a"

func enablePath(id int64) string { return fmt.Sprintf("/api/sessions/%d/link/enable-control", id) }

// The option goes into the settings of the account the session runs under,
// not into the default account's, and a second press writes nothing.
func TestLinkEnableControlWritesTheSessionsAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude-work", "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := newCmdTestEnv(t)
	id := e.session(t, enableUUID)
	if _, err := e.db.Exec(`UPDATE sessions SET account = 'work', launch_account = '' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}

	code, body := e.spa(t, enablePath(id), "", "")
	if code != http.StatusOK {
		t.Fatalf("POST: %d %s", code, body)
	}
	var got linkControlEnabled
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".claude-work", "settings.json")
	if got.Account != "work" || !got.Changed || filepath.Clean(got.SettingsFile) != want {
		t.Fatalf("answer = %+v, want account work, changed, file %s", got, want)
	}
	raw, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		PluginConfigs map[string]struct {
			Options map[string]any `json:"options"`
		} `json:"pluginConfigs"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	if root.PluginConfigs["swarmery-link@swarmery"].Options["control"] != true {
		t.Fatalf("control is not on in %s: %s", want, raw)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("the default account's settings were written (%v)", err)
	}

	code, body = e.spa(t, enablePath(id), "", "")
	if code != http.StatusOK || !strings.Contains(body, `"changed":false`) {
		t.Fatalf("second POST: %d %s, want 200 with changed false", code, body)
	}
}

func TestLinkEnableControlRefusals(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	e := newCmdTestEnv(t)
	id := e.session(t, enableUUID)

	if code, _ := e.spa(t, enablePath(id), "https://evil.example", ""); code != http.StatusForbidden {
		t.Errorf("foreign origin: %d, want 403", code)
	}
	if code, _ := e.spa(t, "/api/sessions/x/link/enable-control", "", ""); code != http.StatusBadRequest {
		t.Errorf("non-integer id: %d, want 400", code)
	}
	if code, _ := e.spa(t, enablePath(id+999), "", ""); code != http.StatusNotFound {
		t.Errorf("unknown session: %d, want 404", code)
	}

	// A settings file that does not parse is reported and left as it was.
	settings := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`UPDATE sessions SET account = '', launch_account = '' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	code, body := e.spa(t, enablePath(id), "", "")
	if code != http.StatusConflict || !strings.Contains(body, "not valid JSON") {
		t.Errorf("unparseable settings: %d %s, want 409 naming the reason", code, body)
	}
	if raw, _ := os.ReadFile(settings); string(raw) != "{not json" {
		t.Error("the unparseable file was rewritten")
	}
}
