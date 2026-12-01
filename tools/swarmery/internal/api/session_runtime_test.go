package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// TestSessionDetailCarriesRuntime: the detail omits `runtime` for a session
// the daemon did not spawn, and returns the session_runtime row when there is
// one — by numeric id and by uuid alike.
func TestSessionDetailCarriesRuntime(t *testing.T) {
	srv, db := testServerWithDB(t)
	id, uuid := fixtureSession(t, db)

	raw := func(path string) map[string]json.RawMessage {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("GET %s: %d %s", path, resp.StatusCode, b)
		}
		var m map[string]json.RawMessage
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	if _, has := raw("/api/sessions/" + strconv.FormatInt(id, 10))["runtime"]; has {
		t.Fatal("runtime present for a session without a session_runtime row")
	}

	if err := store.UpsertSessionRuntime(db, store.SessionRuntime{
		SessionUUID: uuid, NodePath: "/opt/homebrew/bin/node", NodeVersion: "v24.22.2",
		PathSource: "override", PathHead: "/opt/homebrew/bin:/usr/bin",
	}); err != nil {
		t.Fatal(err)
	}
	type rt struct {
		NodePath    string `json:"nodePath"`
		NodeVersion string `json:"nodeVersion"`
		PathSource  string `json:"pathSource"`
	}
	want := rt{"/opt/homebrew/bin/node", "v24.22.2", "override"}
	for _, path := range []string{"/api/sessions/" + strconv.FormatInt(id, 10), "/api/sessions/" + uuid} {
		var d struct {
			Runtime *rt `json:"runtime"`
		}
		getJSON(t, srv.URL+path, &d)
		if d.Runtime == nil || *d.Runtime != want {
			t.Errorf("GET %s runtime = %+v, want %+v", path, d.Runtime, want)
		}
	}

	// node missing at boot: the row exists with node_path '' — still returned.
	if err := store.UpsertSessionRuntime(db, store.SessionRuntime{SessionUUID: uuid, PathSource: "spawnpath"}); err != nil {
		t.Fatal(err)
	}
	var d struct {
		Runtime *rt `json:"runtime"`
	}
	getJSON(t, srv.URL+"/api/sessions/"+uuid, &d)
	if d.Runtime == nil || *d.Runtime != (rt{PathSource: "spawnpath"}) {
		t.Errorf("no-node runtime = %+v", d.Runtime)
	}
}
