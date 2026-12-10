package api

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// poolTestMachine is the machine every pool test sizes from: 8 CPUs, 16 GiB.
var poolTestMachine = poolcfg.Machine{NumCPU: 8, RAMMB: 16384}

// poolServer is a test daemon with a resource-settings resolver attached on
// poolTestMachine under env, a link token, and a dashboard session valid under
// it. The resolver reads the server's own database.
func poolServer(t *testing.T, env map[string]string) (srv *httptest.Server, key, session string) {
	t.Helper()
	srv, db := testServerWithDB(t)
	res, err := poolcfg.New(db, poolTestMachine, func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("poolcfg.New: %v", err)
	}
	AttachResourcePool(res)
	t.Cleanup(func() { AttachResourcePool(nil) })
	key, session = mintTestSession(t)
	return srv, key, session
}

// poolDo sends one dashboard request: no Origin, the given session.
func poolDo(t *testing.T, srv *httptest.Server, session, method, path, body string) (int, string) {
	t.Helper()
	return originDo(t, srv, method, path, body, "", session, "")
}

func poolDecode[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return v
}

func valueOf(t *testing.T, s resourceSettingsDTO, key string) resourceValueDTO {
	t.Helper()
	for _, v := range s.Values {
		if v.Key == key {
			return v
		}
	}
	t.Fatalf("no value %q in %+v", key, s.Values)
	return resourceValueDTO{}
}

func getPoolSettings(t *testing.T, srv *httptest.Server, session string) resourceSettingsDTO {
	t.Helper()
	status, body := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool/settings", "")
	if status != http.StatusOK {
		t.Fatalf("GET settings = %d %s", status, body)
	}
	return poolDecode[resourceSettingsDTO](t, body)
}

func getPoolLog(t *testing.T, srv *httptest.Server, session, query string) []resourceChangeDTO {
	t.Helper()
	status, body := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool/settings/log"+query, "")
	if status != http.StatusOK {
		t.Fatalf("GET log%s = %d %s", query, status, body)
	}
	return poolDecode[struct {
		Changes []resourceChangeDTO `json:"changes"`
	}](t, body).Changes
}

// setOriginlessAuth sets the legacy Origin-less switch for one test and puts
// the previous value back.
func setOriginlessAuth(t *testing.T, on bool) {
	t.Helper()
	prev := originlessAuthRequired
	originlessAuthRequired = on
	t.Cleanup(func() { originlessAuthRequired = prev })
}

// The fence's refusal matrix, on a fenced handler called the way the daemon's
// listener hands it a request, with the legacy switch on and off.
func TestDashboardSessionFenceMatrix(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		t.Run("originlessAuthRequired="+strconv.FormatBool(legacy), func(t *testing.T) {
			setOriginlessAuth(t, legacy)
			key, session := mintTestSession(t)
			reached := 0
			fenced := requireDashboardSession(func(w http.ResponseWriter, _ *http.Request) {
				reached++
				w.WriteHeader(http.StatusNoContent)
			})
			const self = "http://127.0.0.1:7777"
			cases := []struct {
				name     string
				method   string
				listen   string
				exposed  bool
				origin   string
				session  string
				auth     bool
				want     int
				wantCode string
			}{
				{name: "valid session read", method: http.MethodGet, session: session, want: http.StatusNoContent},
				{name: "valid session write, own origin", method: http.MethodPut, origin: self, session: session, want: http.StatusNoContent},
				{name: "no session read", method: http.MethodGet, want: http.StatusUnauthorized, wantCode: "dashboard_locked"},
				{name: "no session write, own origin", method: http.MethodPut, origin: self, want: http.StatusUnauthorized, wantCode: "dashboard_locked"},
				{name: "forged session", method: http.MethodGet, session: "v1.0.bogus", want: http.StatusUnauthorized, wantCode: "dashboard_locked"},
				{name: "link-signed read", method: http.MethodGet, auth: true, want: http.StatusForbidden, wantCode: codeOperatorOnly},
				{name: "link-signed write", method: http.MethodPut, auth: true, want: http.StatusForbidden, wantCode: codeOperatorOnly},
				{name: "link-signed with a session too", method: http.MethodGet, session: session, auth: true, want: http.StatusForbidden, wantCode: codeOperatorOnly},
				{name: "untrusted origin", method: http.MethodPut, origin: "http://evil.example", session: session, want: http.StatusForbidden},
				{name: "untrusted origin read", method: http.MethodGet, origin: "http://localhost:5173", session: session, want: http.StatusForbidden},
				{name: "exposed listener", method: http.MethodGet, listen: "10.1.2.3:7777", session: session, want: http.StatusForbidden, wantCode: codeOperatorOnly},
				{name: "exposed bind", method: http.MethodGet, exposed: true, session: session, want: http.StatusForbidden, wantCode: codeOperatorOnly},
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					AttachExposedBind(c.exposed)
					t.Cleanup(func() { AttachExposedBind(false) })
					listen := c.listen
					if listen == "" {
						listen = "127.0.0.1:7777"
					}
					const path = "/api/resource-pool/settings"
					req := listenerRequest(t, c.method, path, listen, nil)
					if c.origin != "" {
						req.Header.Set("Origin", c.origin)
					}
					if c.session != "" {
						req.Header.Set(SessionHeader, c.session)
					}
					if c.auth {
						req.Header.Set("Authorization", signedAuth(t, key, c.method, path, ""))
					}
					before := reached
					rec := httptest.NewRecorder()
					fenced(rec, req)
					if rec.Code != c.want {
						t.Fatalf("status = %d %s, want %d", rec.Code, rec.Body.String(), c.want)
					}
					if c.wantCode != "" && errorCode(rec.Body.String()) != c.wantCode {
						t.Errorf("code = %q (%s), want %q", errorCode(rec.Body.String()), rec.Body.String(), c.wantCode)
					}
					if passed := reached > before; passed != (c.want == http.StatusNoContent) {
						t.Errorf("handler reached = %v for a %d answer", passed, rec.Code)
					}
				})
			}
		})
	}
}

// The same fence on the real route table: a link-signed request (what
// `swarmery api` sends) is refused on every one of the six routes, reads
// included, and leaves the store untouched; a session-less one is locked.
func TestResourcePoolRoutesFenced(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		t.Run("originlessAuthRequired="+strconv.FormatBool(legacy), func(t *testing.T) {
			setOriginlessAuth(t, legacy)
			srv, key, session := poolServer(t, nil)
			routes := []struct{ method, path, body string }{
				{http.MethodGet, "/api/resource-pool/settings", ""},
				{http.MethodPut, "/api/resource-pool/settings/sessions.max", `{"value":"6"}`},
				{http.MethodDelete, "/api/resource-pool/settings/sessions.max", ""},
				{http.MethodGet, "/api/resource-pool/settings/log", ""},
				{http.MethodGet, "/api/resource-pool/settings/recommended", ""},
				{http.MethodPost, "/api/resource-pool/settings/recommended", ""},
			}
			for _, rt := range routes {
				auth := signedAuth(t, key, rt.method, rt.path, rt.body)
				if status, body := originDo(t, srv, rt.method, rt.path, rt.body, "", "", auth); status != http.StatusForbidden || errorCode(body) != codeOperatorOnly {
					t.Errorf("%s %s link-signed = %d %s, want 403 operator_only", rt.method, rt.path, status, body)
				}
				if status, body := originDo(t, srv, rt.method, rt.path, rt.body, srv.URL, "", ""); status != http.StatusUnauthorized || errorCode(body) != "dashboard_locked" {
					t.Errorf("%s %s without a session = %d %s, want 401 dashboard_locked", rt.method, rt.path, status, body)
				}
			}
			if n := len(getPoolLog(t, srv, session, "")); n != 0 {
				t.Errorf("refused requests wrote %d change-log row(s)", n)
			}
		})
	}
}

func TestResourcePoolSettingsGetListsEveryKey(t *testing.T) {
	srv, _, session := poolServer(t, map[string]string{poolcfg.EnvMaxRuns: "3"})
	s := getPoolSettings(t, srv, session)
	if s.Machine != (resourceMachineDTO{NumCPU: 8, RAMMB: 16384}) {
		t.Errorf("machine = %+v", s.Machine)
	}
	// Every key poolcfg declares, in its order — derived rather than a literal,
	// because the literal only ever says "a kind was added" and this assertion is
	// about the ENDPOINT echoing the key set, not about how large that set is.
	if len(poolcfg.Keys()) == 0 || len(s.Values) != len(poolcfg.Keys()) {
		t.Fatalf("values = %d, keys = %d, want the same non-zero count", len(s.Values), len(poolcfg.Keys()))
	}
	for i, k := range poolcfg.Keys() {
		v := s.Values[i]
		if v.Key != k || v.Effective == "" || v.Source == "" || v.Min == "" || v.Max == "" || v.Unit == "" {
			t.Errorf("value %d = %+v, want key %s with effective, source, min, max, unit", i, v, k)
		}
	}
	if v := valueOf(t, s, poolcfg.KeySessionsMax); v.Source != poolcfg.SourceEnv || v.Effective != "3" || v.EnvVar != poolcfg.EnvMaxRuns || v.Stored != nil {
		t.Errorf("sessions.max = %+v, want env 3", v)
	}
	if v := valueOf(t, s, poolcfg.KeyPoolWorkers); v.Source != poolcfg.SourceDefault || v.Min != "1" || v.Max != "8" || v.Unit != poolcfg.UnitWorkers {
		t.Errorf("pool.workers = %+v, want default 1–8 workers", v)
	}
	if s.Warnings == nil {
		t.Error("warnings is null, want a list")
	}
}

func TestResourcePoolSettingsPutThenDelete(t *testing.T) {
	srv, _, session := poolServer(t, map[string]string{poolcfg.EnvMaxRuns: "3"})

	status, body := poolDo(t, srv, session, http.MethodPut, "/api/resource-pool/settings/sessions.max", `{"value":"5"}`)
	if status != http.StatusOK {
		t.Fatalf("PUT = %d %s", status, body)
	}
	if v := poolDecode[resourceValueDTO](t, body); v.Source != poolcfg.SourceStored || v.Effective != "5" || v.Stored == nil || *v.Stored != "5" {
		t.Errorf("PUT answer = %+v, want stored 5", v)
	}
	if v := valueOf(t, getPoolSettings(t, srv, session), poolcfg.KeySessionsMax); v.Source != poolcfg.SourceStored || v.Effective != "5" {
		t.Errorf("GET after PUT = %+v, want stored 5", v)
	}
	// A JSON number reads like the string.
	if status, body := poolDo(t, srv, session, http.MethodPut, "/api/resource-pool/settings/pool.workers", `{"value":7}`); status != http.StatusOK {
		t.Fatalf("PUT number = %d %s", status, body)
	}

	// DELETE falls back to the env …
	status, body = poolDo(t, srv, session, http.MethodDelete, "/api/resource-pool/settings/sessions.max", "")
	if status != http.StatusOK {
		t.Fatalf("DELETE = %d %s", status, body)
	}
	if v := poolDecode[resourceValueDTO](t, body); v.Source != poolcfg.SourceEnv || v.Effective != "3" || v.Stored != nil {
		t.Errorf("DELETE answer = %+v, want env 3", v)
	}
	// … or to the default for a key with no env value.
	status, body = poolDo(t, srv, session, http.MethodDelete, "/api/resource-pool/settings/pool.workers", "")
	if status != http.StatusOK {
		t.Fatalf("DELETE pool.workers = %d %s", status, body)
	}
	if v := poolDecode[resourceValueDTO](t, body); v.Source != poolcfg.SourceDefault || v.Effective != "6" {
		t.Errorf("DELETE pool.workers answer = %+v, want default 6", v)
	}

	if status, body := poolDo(t, srv, session, http.MethodPut, "/api/resource-pool/settings/sessions.max", `not json`); status != http.StatusBadRequest {
		t.Errorf("PUT malformed body = %d %s, want 400", status, body)
	}
}

func TestResourcePoolSettingsRefusals(t *testing.T) {
	srv, _, session := poolServer(t, map[string]string{poolcfg.EnvMaxRuns: "3"})
	cases := []struct {
		name, method, key, body   string
		code                      string
		wantMin, wantMax, wantKey string
		errHas                    []string
	}{
		{name: "unknown key", method: http.MethodPut, key: "pool.cores", body: `{"value":"4"}`,
			code: codeSettingUnknown, wantKey: "pool.cores"},
		{name: "unknown key delete", method: http.MethodDelete, key: "pool.cores",
			code: codeSettingUnknown, wantKey: "pool.cores"},
		{name: "not a number", method: http.MethodPut, key: poolcfg.KeySessionsMax, body: `{"value":"many"}`,
			code: codeSettingInvalid, wantKey: poolcfg.KeySessionsMax, wantMin: "1", wantMax: "64"},
		{name: "not a duration", method: http.MethodPut, key: poolcfg.KeyCmdTimeout, body: `{"value":"soon"}`,
			code: codeSettingInvalid, wantKey: poolcfg.KeyCmdTimeout, wantMin: "1m", wantMax: "24h"},
		{name: "off where not allowed", method: http.MethodPut, key: poolcfg.KeyPoolWorkers, body: `{"value":"off"}`,
			code: codeSettingInvalid, wantKey: poolcfg.KeyPoolWorkers, wantMin: "1", wantMax: "8"},
		{name: "above the maximum", method: http.MethodPut, key: poolcfg.KeySessionsMax, body: `{"value":"65"}`,
			code: codeSettingOutOfBounds, wantKey: poolcfg.KeySessionsMax, wantMin: "1", wantMax: "64"},
		{name: "below the minimum", method: http.MethodPut, key: poolcfg.KeyPoolMemMB, body: `{"value":"100"}`,
			code: codeSettingOutOfBounds, wantKey: poolcfg.KeyPoolMemMB, wantMin: "512", wantMax: "16384"},
		// The default pool is 6 workers here; a phase share of 8 is in bounds
		// (1–8 CPUs) but above the pool.
		{name: "share above the pool", method: http.MethodPut, key: poolcfg.ProfileWorkersKey(poolcfg.KindPhase), body: `{"value":"8"}`,
			code: codeSettingConflict, wantKey: poolcfg.ProfileWorkersKey(poolcfg.KindPhase), wantMin: "1", wantMax: "8",
			errHas: []string{poolcfg.ProfileWorkersKey(poolcfg.KindPhase), poolcfg.KeyPoolWorkers}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, body := poolDo(t, srv, session, c.method, "/api/resource-pool/settings/"+c.key, c.body)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d %s, want 422", status, body)
			}
			got := poolDecode[settingRefusal](t, body)
			if got.Code != c.code || got.Key != c.wantKey || got.Min != c.wantMin || got.Max != c.wantMax || got.Error == "" {
				t.Errorf("body = %+v, want code %s key %s min %q max %q", got, c.code, c.wantKey, c.wantMin, c.wantMax)
			}
			for _, s := range c.errHas {
				if !strings.Contains(got.Error, s) {
					t.Errorf("error %q does not name %s", got.Error, s)
				}
			}
			for _, field := range []string{`"key"`, `"min"`, `"max"`, `"unit"`} {
				if !strings.Contains(body, field) {
					t.Errorf("body %s lacks %s", body, field)
				}
			}
		})
	}
	if n := len(getPoolLog(t, srv, session, "")); n != 0 {
		t.Errorf("refused writes logged %d change(s)", n)
	}
}

// boundsReasonOutOfRange must be the reason poolcfg gives an out-of-range
// value, or every out-of-bounds refusal would be answered setting-invalid.
func TestResourcePoolOutOfRangeReasonPinned(t *testing.T) {
	_, err := poolcfg.Validate(poolcfg.KeySessionsMax, "65", poolTestMachine)
	be, ok := err.(*poolcfg.BoundsError)
	if !ok || be.Reason != boundsReasonOutOfRange {
		t.Fatalf("Validate(65) = %v, want a BoundsError with reason %q", err, boundsReasonOutOfRange)
	}
}

func TestResourcePoolSettingsLog(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	for _, v := range []string{"2", "3", "5"} {
		if status, body := poolDo(t, srv, session, http.MethodPut, "/api/resource-pool/settings/sessions.max", `{"value":"`+v+`"}`); status != http.StatusOK {
			t.Fatalf("PUT %s = %d %s", v, status, body)
		}
	}
	// A value equal to the stored one is a no-op and logs nothing.
	if status, body := poolDo(t, srv, session, http.MethodPut, "/api/resource-pool/settings/sessions.max", `{"value":"5"}`); status != http.StatusOK {
		t.Fatalf("PUT same = %d %s", status, body)
	}
	if status, body := poolDo(t, srv, session, http.MethodDelete, "/api/resource-pool/settings/sessions.max", ""); status != http.StatusOK {
		t.Fatalf("DELETE = %d %s", status, body)
	}

	all := getPoolLog(t, srv, session, "")
	if len(all) != 4 {
		t.Fatalf("log = %d rows, want 4: %+v", len(all), all)
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].ID <= all[i].ID {
			t.Errorf("log not newest first: ids %d then %d", all[i-1].ID, all[i].ID)
		}
	}
	newest := all[0]
	// The built-in default is 6, not 4 (LeaseDefaultMaxSessions,
	// phase-5-pressure-gate): lease.enabled defaults to true and nothing
	// here stores it false.
	if newest.Key != poolcfg.KeySessionsMax || newest.OldValue == nil || *newest.OldValue != "5" || newest.NewValue != nil ||
		newest.OldEffective != "5" || newest.NewEffective != "6" || newest.Origin != poolcfg.OriginAPI || newest.ChangedAt == "" {
		t.Errorf("newest = %+v, want the reset 5 → default 6 by api", newest)
	}
	if oldest := all[3]; oldest.OldValue != nil || oldest.NewValue == nil || *oldest.NewValue != "2" {
		t.Errorf("oldest = %+v, want unset → 2", oldest)
	}

	two := getPoolLog(t, srv, session, "?limit=2")
	if len(two) != 2 || two[0].ID != all[0].ID || two[1].ID != all[1].ID {
		t.Errorf("limit=2 = %+v, want the two newest", two)
	}
	for _, q := range []string{"?limit=0", "?limit=501", "?limit=x"} {
		if status, body := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool/settings/log"+q, ""); status != http.StatusBadRequest {
			t.Errorf("GET log%s = %d %s, want 400", q, status, body)
		}
	}
	if n := len(getPoolLog(t, srv, session, "?limit=500")); n != 4 {
		t.Errorf("limit=500 = %d rows, want 4", n)
	}
}

func TestResourcePoolRecommended(t *testing.T) {
	// lease.enabled defaults to true (Phase 4): the preset sizes sessions.max
	// from the machine's RAM (phase-5-pressure-gate), ignoring
	// SWARMERY_MAX_RUNS entirely — clamp(floor(12288/4096), 2, 10) = 3 on
	// poolTestMachine, independent of the env cap below.
	env := map[string]string{poolcfg.EnvMaxRuns: "2"}
	srv, _, session := poolServer(t, env)

	status, body := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool/settings/recommended", "")
	if status != http.StatusOK {
		t.Fatalf("GET recommended = %d %s", status, body)
	}
	rec := poolDecode[resourceRecommendedDTO](t, body)
	want := poolcfg.Recommend(poolTestMachine, poolcfg.Resolve(poolTestMachine, nil, func(k string) string { return env[k] }))
	if len(rec.Values) != len(want) || rec.Values[poolcfg.KeySessionsMax] != "3" {
		t.Fatalf("values = %v, want %v", rec.Values, want)
	}
	differs := map[string]bool{}
	for _, k := range rec.Differs {
		differs[k] = true
	}
	// Env cap 2 → preset 3 (RAM-derived); the orchestrator share, inherited
	// from the default profile with nothing stored, drops from 3 to the
	// preset's explicit 0.
	for _, k := range []string{poolcfg.KeySessionsMax, poolcfg.ProfileWorkersKey(poolcfg.KindOrchestrator)} {
		if !differs[k] {
			t.Errorf("differs %v lacks %s", rec.Differs, k)
		}
	}
	// pool.workers is 6 both before and after: not a difference.
	if differs[poolcfg.KeyPoolWorkers] {
		t.Errorf("differs %v lists pool.workers, whose value does not change", rec.Differs)
	}

	status, body = poolDo(t, srv, session, http.MethodPost, "/api/resource-pool/settings/recommended", "")
	if status != http.StatusOK {
		t.Fatalf("POST recommended = %d %s", status, body)
	}
	after := poolDecode[resourceSettingsDTO](t, body)
	for k, v := range want {
		if got := valueOf(t, after, k); got.Source != poolcfg.SourceStored || got.Effective != v {
			t.Errorf("%s after preset = %+v, want stored %s", k, got, v)
		}
	}
	logRows := getPoolLog(t, srv, session, "")
	if len(logRows) != len(want) {
		t.Errorf("preset logged %d rows, want one per changed key (%d)", len(logRows), len(want))
	}
	seen := map[string]bool{}
	for _, c := range logRows {
		if c.Origin != poolcfg.OriginPreset || seen[c.Key] {
			t.Errorf("log row %+v: want origin preset, one row per key", c)
		}
		seen[c.Key] = true
	}

	// Applied: nothing differs any more, and a second apply logs nothing.
	status, body = poolDo(t, srv, session, http.MethodGet, "/api/resource-pool/settings/recommended", "")
	if status != http.StatusOK || len(poolDecode[resourceRecommendedDTO](t, body).Differs) != 0 {
		t.Errorf("GET recommended after apply = %d %s, want no differences", status, body)
	}
	if status, body := poolDo(t, srv, session, http.MethodPost, "/api/resource-pool/settings/recommended", ""); status != http.StatusOK {
		t.Fatalf("POST recommended again = %d %s", status, body)
	}
	if n := len(getPoolLog(t, srv, session, "")); n != len(want) {
		t.Errorf("second apply: log has %d rows, want %d", n, len(want))
	}
}

func TestResourcePoolNotAttached(t *testing.T) {
	srv := testServer(t)
	AttachResourcePool(nil)
	session := testDashboardSession(t)
	if status, body := poolDo(t, srv, session, http.MethodGet, "/api/resource-pool/settings", ""); status != http.StatusServiceUnavailable {
		t.Errorf("GET without a resolver = %d %s, want 503", status, body)
	}
}

// A settings write changes the store and the resolver snapshot only: the run
// budget's slot registry neither changes nor reads it.
func TestResourcePoolWriteLeavesSlotsUntouched(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	slots := runcore.NewSlots(0)
	before := slots.Max()
	release, err := slots.TryAcquire("phase:1", "uuid-1", func() {})
	if err != nil {
		t.Fatalf("TryAcquire: %v", err)
	}
	defer release()

	if status, body := poolDo(t, srv, session, http.MethodPut, "/api/resource-pool/settings/sessions.max", `{"value":"`+strconv.Itoa(before+5)+`"}`); status != http.StatusOK {
		t.Fatalf("PUT = %d %s", status, body)
	}
	if status, body := poolDo(t, srv, session, http.MethodPost, "/api/resource-pool/settings/recommended", ""); status != http.StatusOK {
		t.Fatalf("POST recommended = %d %s", status, body)
	}
	if slots.Max() != before || slots.Count() != 1 || !slots.IsActive("phase:1") {
		t.Errorf("slots after writes: max %d (was %d), count %d, want unchanged", slots.Max(), before, slots.Count())
	}
	if fresh := runcore.NewSlots(0).Max(); fresh != before {
		t.Errorf("a new registry reads max %d after the writes, want %d: the store must not reach runcore", fresh, before)
	}

	// And by construction: the handlers' file imports no engine and no runcore.
	f, err := parser.ParseFile(token.NewFileSet(), "resource_pool.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		for _, banned := range []string{"/internal/runcore", "/internal/dispatch", "/internal/phaserun", "/internal/planrun", "/internal/procbudget"} {
			if strings.Contains(p, banned) {
				t.Errorf("resource_pool.go imports %s", p)
			}
		}
	}
}
