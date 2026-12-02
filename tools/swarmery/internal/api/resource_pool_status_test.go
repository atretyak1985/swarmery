package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// poolLimits is a fixed pool for the refusal and status tests: 3 sessions,
// 6 workers, 6000 MB.
var poolLimits = runcore.Limits{MaxSessions: 3, Workers: 6, MemMB: 6000, DefaultShare: runcore.Share{Workers: 2, MemMB: 2000}}

func fixedPool(lim runcore.Limits) *runcore.Slots {
	s := runcore.NewSlots(1)
	s.SetLimits(func() runcore.Limits { return lim })
	return s
}

func holdShare(t *testing.T, s *runcore.Slots, key, uuid, kind string, share runcore.Share) {
	t.Helper()
	if _, _, err := s.Reserve(runcore.Request{Key: key, UUID: uuid, Kind: kind, Share: share, CountsCap: true,
		BudgetWorkers: max(1, share.Workers), BudgetMemMB: share.MemMB, Source: "profile:" + kind}); err != nil {
		t.Fatalf("hold %s: %v", key, err)
	}
}

type noSlotBody struct {
	Error     string `json:"error"`
	Code      string `json:"code"`
	Max       int    `json:"max"`
	Resource  string `json:"resource"`
	Limit     int    `json:"limit"`
	Reserved  int    `json:"reserved"`
	Free      int    `json:"free"`
	Requested int    `json:"requested"`
	Holders   []struct {
		Engine  string `json:"engine"`
		ID      int64  `json:"id"`
		Since   string `json:"since"`
		Kind    string `json:"kind"`
		Workers int    `json:"workers"`
		MemMB   int    `json:"memMb"`
		UUID    string `json:"uuid"`
	} `json:"holders"`
}

// The 409 names the short resource with its numbers and who holds it, for each
// of the three resources; the code is unchanged.
func TestNoRunSlotBodyPerResource(t *testing.T) {
	cases := []struct {
		resource                         string
		holders                          []runcore.Share
		ask                              runcore.Share
		limit, reserved, free, requested int
		msg                              string
	}{
		{runcore.ResourceSessions, []runcore.Share{{Workers: 1, MemMB: 100}, {Workers: 1, MemMB: 100}, {Workers: 1, MemMB: 100}},
			runcore.Share{Workers: 1, MemMB: 100}, 3, 3, 0, 1, "as many agents as it is allowed to (3 of 3 sessions)"},
		{runcore.ResourceWorkers, []runcore.Share{{Workers: 5, MemMB: 100}},
			runcore.Share{Workers: 3, MemMB: 100}, 6, 5, 1, 3, "the shared pool has 1 test workers free, this run asked for 3"},
		{runcore.ResourceMemory, []runcore.Share{{Workers: 1, MemMB: 5000}},
			runcore.Share{Workers: 1, MemMB: 2000}, 6000, 5000, 1000, 2000, "the shared pool has 1000 MB of memory free, this run asked for 2000 MB"},
	}
	for _, c := range cases {
		t.Run(c.resource, func(t *testing.T) {
			s := fixedPool(poolLimits)
			for i, sh := range c.holders {
				holdShare(t, s, runcore.SlotKey("phaserun", int64(10+i)), "u-"+string(rune('a'+i)), runcore.KindPhase, sh)
			}
			_, _, err := s.Reserve(runcore.Request{Key: "planrun:1", Kind: runcore.KindPhase, Share: c.ask, CountsCap: true})
			var ns *runcore.NoSlotError
			if !errors.As(err, &ns) {
				t.Fatalf("err = %v, want a NoSlotError", err)
			}
			rec := httptest.NewRecorder()
			writeNoRunSlot(rec, ns)
			if rec.Code != http.StatusConflict {
				t.Fatalf("status %d, want 409", rec.Code)
			}
			raw := rec.Body.String()
			t.Logf("409 body (%s): %s", c.resource, raw)
			var b noSlotBody
			if err := json.Unmarshal([]byte(raw), &b); err != nil {
				t.Fatal(err)
			}
			if b.Code != codeNoRunSlot || b.Resource != c.resource || b.Limit != c.limit || b.Reserved != c.reserved ||
				b.Free != c.free || b.Requested != c.requested || b.Max != 3 {
				t.Errorf("body %+v", b)
			}
			if !strings.Contains(b.Error, c.msg) || strings.Contains(b.Error, "SWARMERY_MAX_RUNS") {
				t.Errorf("error %q, want it to contain %q and not name SWARMERY_MAX_RUNS", b.Error, c.msg)
			}
			if len(b.Holders) != len(c.holders) {
				t.Fatalf("holders %+v, want %d", b.Holders, len(c.holders))
			}
			h := b.Holders[0]
			if h.Engine != "phaserun" || h.ID != 10 || h.Kind != runcore.KindPhase || h.Workers != c.holders[0].Workers ||
				h.MemMB != c.holders[0].MemMB || h.UUID != "u-a" || h.Since == "" {
				t.Errorf("holder %+v", h)
			}
		})
	}
}

type fakeStats map[string]procbudget.TreeStats

func (f fakeStats) Stats(uuid string) (procbudget.TreeStats, bool) { s, ok := f[uuid]; return s, ok }

// GET /api/resource-pool: the payload over a dashboard session; refused without
// one (401) and to a link-signed client (403); 503 until a pool is attached.
func TestResourcePoolStatusRoute(t *testing.T) {
	srv, key, session := poolServer(t, nil)

	if status, _ := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool", ""); status != http.StatusServiceUnavailable {
		t.Errorf("no pool attached: %d, want 503", status)
	}

	var lim atomic.Pointer[runcore.Limits]
	l0 := poolLimits
	lim.Store(&l0)
	s := runcore.NewSlots(1)
	s.SetLimits(func() runcore.Limits { return *lim.Load() })
	AttachRunSlots(s)
	t.Cleanup(func() { AttachRunSlots(nil) })
	prevStats := watchdogStats
	AttachWatchdog(fakeStats{"u-phase": {Procs: 4, Workers: 2, RSSBytes: 700 << 20, SampledAt: time.Unix(1_800_000_000, 0)}})
	t.Cleanup(func() { watchdogStats = prevStats })

	holdShare(t, s, runcore.SlotKey("phaserun", 7), "u-phase", runcore.KindPhase, runcore.Share{Workers: 3, MemMB: 3000})
	holdShare(t, s, runcore.SlotKey("planrun", 2), "u-orch", runcore.KindOrchestrator, runcore.Share{Workers: 0, MemMB: 1000})
	_, _, _ = s.Reserve(runcore.Request{Key: "dispatch:9", Kind: runcore.KindDefault, Share: runcore.Share{Workers: 4, MemMB: 100}, CountsCap: true})

	status, raw := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool", "")
	if status != http.StatusOK {
		t.Fatalf("GET = %d %s", status, raw)
	}
	t.Logf("status payload: %s", raw)
	p := poolDecode[poolStatusDTO](t, raw)
	if p.Limits != (poolLimitsDTO{MaxSessions: 3, Workers: 6, MemMB: 6000}) {
		t.Errorf("limits %+v", p.Limits)
	}
	if p.Sessions != (poolSessionsDTO{Limit: 3, Reserved: 2, Free: 1}) ||
		p.Workers != (poolResourceDTO{Limit: 6, Reserved: 3, Used: 2, Free: 3}) ||
		p.Memory != (poolResourceDTO{Limit: 6000, Reserved: 4000, Used: 700, Free: 2000}) || p.OverReserved {
		t.Errorf("sums sessions %+v workers %+v memory %+v over %v", p.Sessions, p.Workers, p.Memory, p.OverReserved)
	}
	if len(p.Holders) != 2 {
		t.Fatalf("holders %+v", p.Holders)
	}
	ph := p.Holders[0] // sorted by key: phaserun:7, planrun:2
	if ph.Key != "phaserun:7" || ph.Kind != runcore.KindPhase || ph.Workers != 3 || ph.MemMB != 3000 || ph.BudgetWorkers != 3 ||
		ph.BudgetMemMB != 3000 || ph.Source != "profile:phase" || ph.UUID != "u-phase" || ph.Actual == nil ||
		ph.Actual.Workers != 2 || ph.Actual.RSSMB != 700 || ph.Actual.Procs != 4 {
		t.Errorf("phase holder %+v actual %+v", ph, ph.Actual)
	}
	if oh := p.Holders[1]; oh.Kind != runcore.KindOrchestrator || oh.Workers != 0 || oh.BudgetWorkers != 1 || oh.Actual != nil {
		t.Errorf("orchestrator holder %+v", oh)
	}
	if len(p.Refusals) != 1 || p.Refusals[0].Resource != runcore.ResourceWorkers || p.Refusals[0].Key != "dispatch:9" ||
		p.Refusals[0].Requested != 4 || p.Refusals[0].Free != 3 {
		t.Errorf("refusals %+v", p.Refusals)
	}

	// Lowered below what is held: over-reserved, with a warning.
	l1 := poolLimits
	l1.MaxSessions = 1
	lim.Store(&l1)
	_, raw = poolDo(t, srv, session, http.MethodGet, "/api/resource-pool", "")
	p = poolDecode[poolStatusDTO](t, raw)
	if !p.OverReserved || len(p.Warnings) == 0 || !strings.Contains(strings.Join(p.Warnings, "\n"), "over-reserved") {
		t.Errorf("after a lowered cap: over %v warnings %v", p.OverReserved, p.Warnings)
	}

	// The fence.
	if status, body := originDo(t, srv, http.MethodGet, "/api/resource-pool", "", "", "", ""); status != http.StatusUnauthorized {
		t.Errorf("no session = %d %s, want 401", status, body)
	}
	auth := signedAuth(t, key, http.MethodGet, "/api/resource-pool", "")
	if status, body := originDo(t, srv, http.MethodGet, "/api/resource-pool", "", "", "", auth); status != http.StatusForbidden || errorCode(body) != codeOperatorOnly {
		t.Errorf("link-signed = %d %s, want 403 %s", status, body, codeOperatorOnly)
	}
}
