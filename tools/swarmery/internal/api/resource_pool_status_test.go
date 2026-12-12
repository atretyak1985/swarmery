package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// The admission answer (shared-resource-pool plan, Phase 7): the 409 a full pool
// returns names the short resource with the pool's numbers, and GET
// /api/resource-pool shows the whole pool to the operator — and only to them.

// attachPoolSlots wires a run pool whose limits are read live from the resolver
// poolServer attached, the way the daemon does, and detaches it afterwards.
func attachPoolSlots(t *testing.T) *runcore.Slots {
	t.Helper()
	res := poolSettings
	if res == nil {
		t.Fatal("attachPoolSlots needs poolServer first")
	}
	slots := runcore.NewSlots(runcore.DefaultMaxRuns)
	slots.SetLimits(func() runcore.Limits { return res.Effective().Limits() })
	AttachRunSlots(slots)
	t.Cleanup(func() { AttachRunSlots(nil) })
	return slots
}

// reserveKind reserves one run of kind under key, bound to uuid.
func reserveKind(t *testing.T, slots *runcore.Slots, key, uuid, kind string, override *runcore.Share) runcore.Grant {
	t.Helper()
	req := poolSettings.Effective().Request(kind, override)
	req.Key, req.UUID = key, uuid
	g, _, err := slots.Reserve(req)
	if err != nil {
		t.Fatalf("reserve %s: %v", key, err)
	}
	return g
}

func getPoolStatus(t *testing.T, srv *httptest.Server, session string) (resourcePoolDTO, string) {
	t.Helper()
	status, body := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool", "")
	if status != http.StatusOK {
		t.Fatalf("GET /api/resource-pool = %d %s", status, body)
	}
	return poolDecode[resourcePoolDTO](t, body), body
}

// The payload: limits, each resource's reserved/used/free, every holder with its
// share, budget, origin and actual use, the recent refusals, and the settings'
// warnings.
func TestResourcePoolStatusPayload(t *testing.T) {
	// 8000 MB × 4 sessions lifts the memory pool above the machine's 16 GiB: the
	// settings warn, and the route must carry that warning.
	srv, _, session := poolServer(t, map[string]string{poolcfg.EnvSessionMem: "8000"})
	slots := attachPoolSlots(t)
	sampled := time.Date(2026, 12, 3, 21, 0, 0, 0, time.UTC)
	AttachWatchdog(fakeTreeStats{"u-phase": {Procs: 7, Workers: 2, RSSBytes: 1500 << 20, SampledAt: sampled}})
	t.Cleanup(func() { AttachWatchdog(nil) })

	phase := reserveKind(t, slots, runcore.SlotKey("phaserun", 11), "u-phase", poolcfg.KindPhase, nil)
	asked := runcore.Share{Workers: 1, MemMB: 500}
	planGrant := reserveKind(t, slots, runcore.SlotKey("planrun", 12), "u-plan", poolcfg.KindPhase, &asked)
	// One refusal: more workers than the pool has. orchestrator, unlike phase,
	// is not lease-managed (Phase 4, heavy-command-lease): its worker share is
	// still reserved at admission, so an oversized ask is still refused.
	big := poolSettings.Effective().Request(poolcfg.KindOrchestrator, &runcore.Share{Workers: 1000})
	big.Key = runcore.SlotKey("phaserun", 13)
	if _, _, err := slots.Reserve(big); err == nil {
		t.Fatal("a 1000-worker run was admitted")
	}

	got, raw := getPoolStatus(t, srv, session)
	lim := poolSettings.Effective().Limits()
	t.Logf("GET /api/resource-pool → %s", raw)

	if got.Limits != (poolLimitsDTO{MaxSessions: lim.MaxSessions, Workers: lim.Workers, MemMB: lim.MemMB}) {
		t.Errorf("limits = %+v, want %+v", got.Limits, lim)
	}
	// lim.MaxSessions is 6, not runcore.DefaultMaxRuns (4): lease.enabled
	// defaults to true (Phase 4), which raises poolcfg's built-in session cap
	// (phase-5-pressure-gate, LeaseDefaultMaxSessions).
	if got.Sessions != (poolSessionsDTO{Limit: lim.MaxSessions, Reserved: 2, Free: lim.MaxSessions - 2}) {
		t.Errorf("sessions = %+v, want %d / 2 reserved / %d free", got.Sessions, lim.MaxSessions, lim.MaxSessions-2)
	}
	// phase is lease-managed (Phase 4, heavy-command-lease): both grants'
	// reserved worker share is 0 regardless of what either asked for — derive
	// wantW from the actual grants, not from the raw override, so this stays
	// true under either default.
	wantW := phase.Share.Workers + planGrant.Share.Workers
	if got.Workers != (poolResourceDTO{Limit: lim.Workers, Reserved: wantW, Used: 2, Free: lim.Workers - wantW}) {
		t.Errorf("workers = %+v, want reserved %d, used 2 (the sampled holder)", got.Workers, wantW)
	}
	wantM := phase.Share.MemMB + asked.MemMB
	if got.Memory != (poolResourceDTO{Limit: lim.MemMB, Reserved: wantM, Used: 1500, Free: lim.MemMB - wantM}) {
		t.Errorf("memory = %+v, want reserved %d, used 1500", got.Memory, wantM)
	}
	if got.OverReserved {
		t.Error("overReserved with free room on every resource")
	}
	if len(got.Holders) != 2 {
		t.Fatalf("holders = %+v, want 2", got.Holders)
	}
	byKey := map[string]poolHolderDTO{}
	for _, h := range got.Holders {
		byKey[h.Key] = h
	}
	ph := byKey["phaserun:11"]
	if ph.Engine != "phaserun" || ph.ID != 11 || ph.UUID != "u-phase" || ph.Kind != poolcfg.KindPhase ||
		ph.Workers != phase.Share.Workers || ph.MemMB != phase.Share.MemMB ||
		ph.BudgetWorkers != phase.BudgetWorkers || ph.BudgetMemMB != phase.BudgetMemMB ||
		ph.Requested != nil || ph.Source != "profile:phase" || ph.Since == "" {
		t.Errorf("phase holder = %+v, want its profile share and budget", ph)
	}
	if ph.Actual == nil || *ph.Actual != (poolActualDTO{Procs: 7, Workers: 2, RSSMB: 1500, SampledAt: "2026-12-03T21:00:00Z"}) {
		t.Errorf("phase holder actual = %+v, want the watchdog's sample", ph.Actual)
	}
	pl := byKey["planrun:12"]
	// Workers reserved is 0 (phase is lease-managed), even though Requested
	// still carries the asked-for 1 and BudgetWorkers still tells the session 1.
	if pl.Source != poolcfg.SourcePhaseDoc || pl.Requested == nil || *pl.Requested != asked ||
		pl.Workers != 0 || pl.MemMB != 500 || pl.BudgetWorkers != 1 || pl.Actual != nil {
		t.Errorf("phase-doc holder = %+v, want the asked share, requested set, no sample", pl)
	}
	if len(got.Refusals) != 1 || got.Refusals[0].Resource != runcore.ResourceWorkers ||
		got.Refusals[0].Key != "phaserun:13" || got.Refusals[0].Requested != 1000 {
		t.Errorf("refusals = %+v, want the 1000-worker refusal", got.Refusals)
	}
	if len(got.Warnings) == 0 || !strings.Contains(strings.Join(got.Warnings, "\n"), "memory pool lifted") {
		t.Errorf("warnings = %q, want the settings' lifted-pool warning", got.Warnings)
	}
}

// An empty pool still answers arrays, never null — a client iterates them.
func TestResourcePoolStatusEmptyPoolHasArrays(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	attachPoolSlots(t)
	_, raw := getPoolStatus(t, srv, session)
	for _, k := range []string{`"holders":[]`, `"refusals":[]`, `"warnings":[]`} {
		if !strings.Contains(raw, k) {
			t.Errorf("body %s lacks %s", raw, k)
		}
	}
}

// A lowered limit below what is reserved cancels nothing and shows as
// overReserved, with free floored at zero.
func TestResourcePoolStatusOverReserved(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	slots := attachPoolSlots(t)
	for i := range 3 {
		reserveKind(t, slots, runcore.SlotKey("phaserun", int64(20+i)), "", poolcfg.KindPhase, nil)
	}
	if err := poolSettings.Set(poolcfg.KeySessionsMax, "2", poolcfg.OriginAPI); err != nil {
		t.Fatalf("sessions.max=2: %v", err)
	}
	got, _ := getPoolStatus(t, srv, session)
	if !got.OverReserved || got.Sessions != (poolSessionsDTO{Limit: 2, Reserved: 3, Free: 0}) || len(got.Holders) != 3 {
		t.Errorf("after lowering sessions.max: overReserved=%v sessions=%+v holders=%d, want true / 2-3-0 / 3",
			got.OverReserved, got.Sessions, len(got.Holders))
	}
}

// The route is the operator's: a link-signed request (what `swarmery api` sends
// from inside an agent session) is refused, and so is one with no dashboard
// session.
func TestResourcePoolStatusFenced(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		t.Run("originlessAuthRequired="+strconv.FormatBool(legacy), func(t *testing.T) {
			setOriginlessAuth(t, legacy)
			srv, key, _ := poolServer(t, nil)
			attachPoolSlots(t)
			const path = "/api/resource-pool"
			auth := signedAuth(t, key, http.MethodGet, path, "")
			if status, body := originDo(t, srv, http.MethodGet, path, "", "", "", auth); status != http.StatusForbidden || errorCode(body) != codeOperatorOnly {
				t.Errorf("link-signed = %d %s, want 403 operator_only", status, body)
			}
			if status, body := originDo(t, srv, http.MethodGet, path, "", srv.URL, "", ""); status != http.StatusUnauthorized || errorCode(body) != "dashboard_locked" {
				t.Errorf("without a session = %d %s, want 401 dashboard_locked", status, body)
			}
		})
	}
}

func TestResourcePoolStatusNotAttached(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	AttachRunSlots(nil)
	if status, body := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool", ""); status != http.StatusServiceUnavailable {
		t.Errorf("GET without a pool = %d %s, want 503", status, body)
	}
}

// noRunSlotBody is the 409 as a client decodes it.
type noRunSlotBody struct {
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
		UUID    string `json:"uuid"`
		Kind    string `json:"kind"`
		Workers int    `json:"workers"`
		MemMB   int    `json:"memMb"`
	} `json:"holders"`
}

// The refusal names the short resource, in the order the pool checks them, with
// the pool's own numbers; the code and the old fields stay.
func TestNoRunSlotBodyNamesTheShortResource(t *testing.T) {
	limits := runcore.Limits{MaxSessions: 2, Workers: 4, MemMB: 4096}
	cases := []struct {
		name      string
		holder    runcore.Share
		asked     runcore.Share
		holders   int // how many runs of holder hold the pool
		resource  string
		limit     int
		reserved  int
		free      int
		requested int
		message   string
	}{
		{"sessions", runcore.Share{Workers: 1, MemMB: 100}, runcore.Share{Workers: 1, MemMB: 100}, 2,
			runcore.ResourceSessions, 2, 2, 0, 1, "the daemon is already running as many agents as it is allowed to (2)."},
		{"workers", runcore.Share{Workers: 3, MemMB: 100}, runcore.Share{Workers: 2, MemMB: 100}, 1,
			runcore.ResourceWorkers, 4, 3, 1, 2, "not enough test workers: the shared pool has 1 free, this run asked for 2."},
		{"memory", runcore.Share{Workers: 1, MemMB: 3000}, runcore.Share{Workers: 1, MemMB: 2000}, 1,
			runcore.ResourceMemory, 4096, 3000, 1096, 2000, "not enough memory: the shared pool has 1096 MB free, this run asked for 2000 MB."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			slots := runcore.NewSlots(limits.MaxSessions)
			slots.SetLimits(func() runcore.Limits { return limits })
			for i := range tc.holders {
				req := runcore.Request{Key: runcore.SlotKey("phaserun", int64(i+1)), UUID: "u-" + strconv.Itoa(i+1),
					Kind: poolcfg.KindPhase, Share: tc.holder, CountsCap: true}
				if _, _, err := slots.Reserve(req); err != nil {
					t.Fatal(err)
				}
			}
			_, _, err := slots.Reserve(runcore.Request{Key: runcore.SlotKey("planrun", 9), Kind: poolcfg.KindPhase,
				Share: tc.asked, CountsCap: true})
			var ns *runcore.NoSlotError
			if !errors.As(err, &ns) {
				t.Fatalf("err = %v, want a NoSlotError", err)
			}
			rec := httptest.NewRecorder()
			writeNoRunSlot(rec, ns)
			t.Logf("409 %s", rec.Body.String())
			if rec.Code != http.StatusConflict {
				t.Fatalf("status = %d, want 409", rec.Code)
			}
			var b noRunSlotBody
			if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
				t.Fatal(err)
			}
			// The wire value, literally: the code must not move with the constant.
			if b.Code != "no-free-run-slot" || b.Max != limits.MaxSessions {
				t.Errorf("code %q max %d, want no-free-run-slot and max %d", b.Code, b.Max, limits.MaxSessions)
			}
			if b.Resource != tc.resource || b.Limit != tc.limit || b.Reserved != tc.reserved || b.Free != tc.free || b.Requested != tc.requested {
				t.Errorf("resource=%s limit=%d reserved=%d free=%d requested=%d, want %s %d %d %d %d",
					b.Resource, b.Limit, b.Reserved, b.Free, b.Requested, tc.resource, tc.limit, tc.reserved, tc.free, tc.requested)
			}
			if !strings.HasPrefix(b.Error, tc.message) || strings.Contains(b.Error, "SWARMERY_MAX_RUNS") {
				t.Errorf("error = %q, want it to open with %q and not name SWARMERY_MAX_RUNS", b.Error, tc.message)
			}
			if len(b.Holders) != tc.holders {
				t.Fatalf("holders = %+v, want %d", b.Holders, tc.holders)
			}
			h := b.Holders[0]
			if h.Engine != "phaserun" || h.ID != 1 || h.Since == "" || h.UUID != "u-1" || h.Kind != poolcfg.KindPhase ||
				h.Workers != tc.holder.Workers || h.MemMB != tc.holder.MemMB {
				t.Errorf("holder = %+v, want phaserun:1 with its share %+v", h, tc.holder)
			}
		})
	}
}

// A refusal built without the pool's numbers (an older caller) still answers a
// whole sessions body, derived from max and the holders.
func TestNoRunSlotBodyFallsBackToSessions(t *testing.T) {
	since := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
	ns := &runcore.NoSlotError{Max: 2, Holders: []runcore.SlotInfo{
		{Engine: "planrun", ID: 1, Since: since}, {Engine: "dispatch", ID: 2, Since: since},
	}}
	rec := httptest.NewRecorder()
	writeNoRunSlot(rec, ns)
	var b noRunSlotBody
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusConflict || b.Code != codeNoRunSlot || b.Resource != runcore.ResourceSessions ||
		b.Limit != 2 || b.Reserved != 2 || b.Free != 0 || b.Requested != 1 || len(b.Holders) != 2 {
		t.Errorf("fallback body = %d %+v, want 409 sessions 2/2/0/1 with both holders", rec.Code, b)
	}
}

// The HTTP path end to end: a phase run refused by a pool short on workers
// answers the 409 with the pool's numbers and leaves the phase idle.
func TestNoRunSlotOverHTTPNamesWorkers(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	svc := attachPhaseRun(t, db, &phaseStubRunner{}, true)
	limits := runcore.Limits{MaxSessions: 4, Workers: 4, MemMB: 8192}
	svc.Slots = runcore.NewSlots(limits.MaxSessions)
	svc.Slots.SetLimits(func() runcore.Limits { return limits })
	svc.Requests = func(kind string, _ *runcore.Share) runcore.Request {
		return runcore.Request{Kind: kind, Share: runcore.Share{Workers: 3, MemMB: 1024}, CountsCap: true,
			BudgetWorkers: 3, BudgetMemMB: 1024, Source: poolcfg.SourceProfilePrefix + kind}
	}
	if _, _, err := svc.Slots.Reserve(runcore.Request{Key: runcore.SlotKey("planrun", 77), UUID: "u-plan",
		Kind: poolcfg.KindOrchestrator, Share: runcore.Share{Workers: 2, MemMB: 1024}, CountsCap: true}); err != nil {
		t.Fatal(err)
	}

	resp := postPhase(t, phaseRunURL(srv, taskID, p1))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}
	var b noRunSlotBody
	if err := json.NewDecoder(resp.Body).Decode(&b); err != nil {
		t.Fatal(err)
	}
	if b.Code != codeNoRunSlot || b.Resource != runcore.ResourceWorkers || b.Limit != 4 || b.Reserved != 2 ||
		b.Free != 2 || b.Requested != 3 || b.Max != 4 {
		t.Errorf("body = %+v, want workers 4 limit / 2 reserved / 2 free / 3 requested", b)
	}
	if len(b.Holders) != 1 || b.Holders[0].Kind != poolcfg.KindOrchestrator || b.Holders[0].Workers != 2 || b.Holders[0].MemMB != 1024 {
		t.Errorf("holders = %+v, want the orchestrator with its share", b.Holders)
	}
	var state string
	if err := db.QueryRow(`SELECT run_state FROM epic_phases WHERE id=?`, p1).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "idle" {
		t.Errorf("run_state = %q, want idle — a short pool is not a failed phase", state)
	}
}

// procbudget is imported for the watchdog fixture's type; keep the compiler
// honest if fakeTreeStats ever moves.
var _ TreeStatser = fakeTreeStats(map[string]procbudget.TreeStats{})

// A refusal by the machine-pressure gate is about the HOST, not the session
// cap: it carries no Limit, so rendering it as the cap's sentence read "the
// daemon is already running as many agents as it is allowed to (0)" while 8
// sessions were allowed and one was running (2026-12-12). The gate's own
// reason must reach the operator, in `error` and as `detail`.
func TestNoRunSlotBodyNamesMachinePressure(t *testing.T) {
	slots := runcore.NewSlots(8)
	slots.SetPressure(func() (bool, string, int, int) { return false, "machine busy (load 38.2/24.0)", 0, 0 })
	_, _, err := slots.Reserve(runcore.Request{Key: runcore.SlotKey("phaserun", 4), Kind: poolcfg.KindPhase,
		Share: runcore.Share{Workers: 1, MemMB: 100}, CountsCap: true})
	var ns *runcore.NoSlotError
	if !errors.As(err, &ns) {
		t.Fatalf("err = %v, want a NoSlotError", err)
	}
	rec := httptest.NewRecorder()
	writeNoRunSlot(rec, ns)
	var b struct {
		noRunSlotBody
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusConflict || b.Code != codeNoRunSlot || b.Resource != runcore.ResourcePressure {
		t.Fatalf("body = %d %s, want 409 no-free-run-slot resource pressure", rec.Code, rec.Body.String())
	}
	if strings.Contains(b.Error, "as many agents") || !strings.Contains(b.Error, "machine busy (load 38.2/24.0)") {
		t.Errorf("error = %q, want the gate's reason and not the session-cap sentence", b.Error)
	}
	if b.Detail != "machine busy (load 38.2/24.0)" || b.Max != 8 {
		t.Errorf("detail %q max %d, want the gate's reason and max 8", b.Detail, b.Max)
	}
}
