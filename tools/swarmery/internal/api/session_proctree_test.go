package api

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// fakeTreeStats is the watchdog as the API reads it: a fixed table of samples.
type fakeTreeStats map[string]procbudget.TreeStats

func (f fakeTreeStats) Stats(uuid string) (procbudget.TreeStats, bool) {
	st, ok := f[uuid]
	return st, ok
}

// TestSessionProcTreeDTO pins sessionDTO.procTree on all three session read
// paths — GET /api/sessions, GET /api/sessions/{id} and sessionByID (the WS
// session_updated payload):
//
//	1 — active, sampled          → filled, budgets in workers and bytes
//	2 — active, no sample        → key omitted
//	3 — ended, still has a stat  → key omitted (a stale stat never lingers)
//	4 — awaiting_reply, sampled, stats-only (interactive) → filled, enforced false
func TestSessionProcTreeDTO(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "proctree.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range []string{
		`INSERT INTO projects (id, path, slug, name, first_seen) VALUES (1, '/work/p', '-work-p', 'P', '2026-12-01T00:00:00Z')`,
		`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, ended_at) VALUES
			(1, 1, 'u-sampled', 'active',         '2026-12-02T10:00:00.000Z', NULL),
			(2, 1, 'u-nosample','active',         '2026-12-02T09:00:00.000Z', NULL),
			(3, 1, 'u-ended',   'ended',          '2026-12-02T08:00:00.000Z', '2026-12-02T08:30:00.000Z'),
			(4, 1, 'u-asking',  'awaiting_reply', '2026-12-02T07:00:00.000Z', NULL)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}
	at := time.Date(2026, 12, 2, 10, 5, 0, 0, time.FixedZone("EET", 2*3600))
	AttachWatchdog(fakeTreeStats{
		"u-sampled": {Procs: 12, Workers: 3, RSSBytes: 4_400_000_000, SampledAt: at,
			Budgets: procbudget.Budgets{Workers: 2, MemMB: 4096, CmdTimeout: time.Minute}, Enforced: true},
		"u-ended":  {Procs: 9, Workers: 9, RSSBytes: 1, SampledAt: at, Enforced: true},
		"u-asking": {Procs: 3, Workers: 0, RSSBytes: 300 << 20, SampledAt: at, Budgets: procbudget.Budgets{Workers: 4}},
	})
	t.Cleanup(func() { AttachWatchdog(nil) })

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	type probe struct {
		ID       int64           `json:"id"`
		ProcTree json.RawMessage `json:"procTree"`
	}
	var page struct {
		Sessions []probe `json:"sessions"`
	}
	getJSON(t, srv.URL+"/api/sessions", &page)
	list := map[int64]json.RawMessage{}
	for _, s := range page.Sessions {
		list[s.ID] = s.ProcTree
	}
	if len(list) != 4 {
		t.Fatalf("list returned %d sessions, want 4", len(list))
	}

	ws := &Handler{DB: db}
	for id := int64(1); id <= 4; id++ {
		var detail probe
		getJSON(t, srv.URL+"/api/sessions/"+strconv.FormatInt(id, 10), &detail)
		viaWS, err := ws.sessionByID(id)
		if err != nil || viaWS == nil {
			t.Fatalf("sessionByID(%d) = %v, %v", id, viaWS, err)
		}
		wsRaw, err := json.Marshal(viaWS)
		if err != nil {
			t.Fatal(err)
		}
		var wsProbe probe
		if err := json.Unmarshal(wsRaw, &wsProbe); err != nil {
			t.Fatal(err)
		}
		for path, raw := range map[string]json.RawMessage{"list": list[id], "detail": detail.ProcTree, "ws": wsProbe.ProcTree} {
			checkProcTree(t, id, path, raw)
		}
	}
}

func checkProcTree(t *testing.T, id int64, path string, raw json.RawMessage) {
	t.Helper()
	if id == 2 || id == 3 {
		if raw != nil {
			t.Errorf("%s session %d procTree = %s, want the key omitted", path, id, raw)
		}
		return
	}
	if raw == nil {
		t.Fatalf("%s session %d procTree missing", path, id)
	}
	var got procTreeDTO
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%s session %d decode %s: %v", path, id, raw, err)
	}
	var want procTreeDTO
	switch id {
	case 1:
		want = procTreeDTO{Procs: 12, Workers: 3, RSSBytes: 4_400_000_000, SampledAt: "2026-12-02T08:05:00Z",
			WorkerBudget: 2, MemBudgetBytes: 4096 << 20, Enforced: true}
	case 4:
		want = procTreeDTO{Procs: 3, RSSBytes: 300 << 20, SampledAt: "2026-12-02T08:05:00Z", WorkerBudget: 4}
	}
	if got != want {
		t.Errorf("%s session %d procTree = %+v, want %+v", path, id, got, want)
	}
}

// No watchdog attached (the CLI, an older wiring): never a procTree.
func TestSessionProcTreeWithoutWatchdog(t *testing.T) {
	AttachWatchdog(nil)
	if got := sessionProcTree("u", "active"); got != nil {
		t.Errorf("sessionProcTree without a watchdog = %+v, want nil", got)
	}
}
