package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
)

// The daemon-settings operator API (settings registry plan, Phase 3): read
// every daemon setting with its value in force, change or reset an editable
// one, read the change log, and read the project/phase catalogue. Every route
// is behind requireDashboardSession and goes through settings.Default().

// Raw secret values the test daemon's environment holds. No response body any
// test below receives may contain them (dsServer's cleanup asserts it).
const (
	dsSecretURL  = "https://hooks.example/bot123456:SECRET-token-ZZ9/sendMessage"
	dsSecretChat = "chat-secret-77781"
)

// Keys the cases use, by the property they stand for.
const (
	dsLiveInt     = "SWARMERY_AUTOMODE_ALERT_MIN"   // daemon, int, live, editable
	dsRestartInt  = "SWARMERY_DISPATCH_TIMEOUT_MIN" // daemon, int, restart, editable
	dsNotEditable = "SWARMERY_CLAUDE_BIN"           // daemon, Editable: false
	dsPoolKey     = "SWARMERY_MAX_RUNS"             // PoolKey sessions.max
	dsSecretKey   = "SWARMERY_NOTIFY_URL"           // Secret
)

type dsValue struct {
	Env            string   `json:"env"`
	Group          string   `json:"group"`
	Type           string   `json:"type"`
	Enum           []string `json:"enum"`
	Description    string   `json:"description"`
	Effective      string   `json:"effective"`
	Source         string   `json:"source"`
	Stored         *string  `json:"stored"`
	EnvSet         bool     `json:"envSet"`
	Editable       bool     `json:"editable"`
	Secret         bool     `json:"secret"`
	Set            bool     `json:"set"`
	Reload         string   `json:"reload"`
	PendingRestart bool     `json:"pendingRestart"`
	PoolKey        string   `json:"poolKey"`
}

type dsList struct {
	Values   []dsValue `json:"values"`
	Warnings []string  `json:"warnings"`
}

type dsChange struct {
	ID           int64   `json:"id"`
	Key          string  `json:"key"`
	OldValue     *string `json:"oldValue"`
	NewValue     *string `json:"newValue"`
	OldEffective string  `json:"oldEffective"`
	NewEffective string  `json:"newEffective"`
	Origin       string  `json:"origin"`
	ChangedAt    string  `json:"changedAt"`
}

type dsRefusal struct {
	Error string `json:"error"`
	Code  string `json:"code"`
	Key   string `json:"key"`
}

type dsCatalogEntry struct {
	Key         string   `json:"key"`
	Group       string   `json:"group"`
	Type        string   `json:"type"`
	Enum        []string `json:"enum"`
	Description string   `json:"description"`
	Default     string   `json:"default"`
	Link        string   `json:"link"`
}

// dsHarness is a test daemon with a store-backed settings resolver installed
// as settings.Default, the secret env set, and a dashboard session. Every
// response body it sees is recorded and checked for the secrets at cleanup.
type dsHarness struct {
	t       *testing.T
	srv     *httptest.Server
	session string

	mu     sync.Mutex
	bodies []string
}

// dsServer builds the harness. env is applied (and the keys the cases touch
// are cleared) BEFORE the resolver is installed, so its startup snapshot sees
// exactly this environment.
func dsServer(t *testing.T, env map[string]string) *dsHarness {
	t.Helper()
	for _, k := range []string{dsLiveInt, dsRestartInt, dsNotEditable, dsPoolKey, "SWARMERY_NOTIFY_TELEGRAM_CHAT"} {
		settingstest.UnsetEnv(t, k)
	}
	t.Setenv(dsSecretKey, dsSecretURL)
	t.Setenv("SWARMERY_NOTIFY_TELEGRAM_CHAT", dsSecretChat)
	for k, v := range env {
		t.Setenv(k, v)
	}
	srv, _ := testServerWithDB(t)
	settingstest.Install(t)
	_, session := mintTestSession(t)
	h := &dsHarness{t: t, srv: srv, session: session}
	t.Cleanup(h.assertNoSecrets)
	return h
}

func (h *dsHarness) assertNoSecrets() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.bodies) == 0 {
		h.t.Errorf("no response bodies recorded: the secret assertion would pass vacuously")
	}
	for _, b := range h.bodies {
		for _, secret := range []string{dsSecretURL, dsSecretChat, "SECRET-token-ZZ9"} {
			if strings.Contains(b, secret) {
				h.t.Errorf("a response body echoes a secret's raw value %q: %s", secret, b)
			}
		}
	}
}

// do sends one request with the given Origin and Authorization ("" = none) and
// the harness session.
func (h *dsHarness) do(method, path, body, origin, auth string) (int, string) {
	h.t.Helper()
	status, out := originDo(h.t, h.srv, method, path, body, origin, h.session, auth)
	h.mu.Lock()
	h.bodies = append(h.bodies, out)
	h.mu.Unlock()
	return status, out
}

func (h *dsHarness) dashboard(method, path, body string) (int, string) {
	h.t.Helper()
	return h.do(method, path, body, "", "")
}

func (h *dsHarness) list() dsList {
	h.t.Helper()
	status, body := h.dashboard(http.MethodGet, "/api/settings/daemon", "")
	if status != http.StatusOK {
		h.t.Fatalf("GET /api/settings/daemon = %d %s", status, body)
	}
	return poolDecode[dsList](h.t, body)
}

func (h *dsHarness) value(env string) dsValue {
	h.t.Helper()
	for _, v := range h.list().Values {
		if v.Env == env {
			return v
		}
	}
	h.t.Fatalf("GET /api/settings/daemon has no %s", env)
	return dsValue{}
}

func (h *dsHarness) put(env, value string) (int, string) {
	h.t.Helper()
	b, _ := json.Marshal(map[string]string{"value": value})
	return h.dashboard(http.MethodPut, "/api/settings/daemon/"+env, string(b))
}

func (h *dsHarness) log() []dsChange {
	h.t.Helper()
	status, body := h.dashboard(http.MethodGet, "/api/settings/daemon/log", "")
	if status != http.StatusOK {
		h.t.Fatalf("GET /api/settings/daemon/log = %d %s", status, body)
	}
	return poolDecode[struct {
		Changes []dsChange `json:"changes"`
	}](h.t, body).Changes
}

func expectRefusal(t *testing.T, status int, body string, wantStatus int, wantCode, wantKey string) {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("status = %d, want %d (%s)", status, wantStatus, body)
	}
	r := poolDecode[dsRefusal](t, body)
	if r.Code != wantCode || r.Key != wantKey || r.Error == "" {
		t.Errorf("refusal = %+v, want code %q key %q and an error", r, wantCode, wantKey)
	}
}

// 1. List shape: every daemon and family spec, and nothing else, each with
// the registry's own metadata and its value in force.
func TestDaemonSettingsListShape(t *testing.T) {
	h := dsServer(t, nil)
	got := h.list()
	want := map[string]settings.Spec{}
	for _, s := range settings.All() {
		if s.Kind == settings.KindDaemon || s.Kind == settings.KindFamily {
			want[s.Env] = s
		}
	}
	if len(got.Values) != len(want) {
		t.Fatalf("values = %d, want %d (every daemon|family spec)", len(got.Values), len(want))
	}
	if got.Warnings == nil {
		t.Errorf("warnings is null; want an array")
	}
	for _, v := range got.Values {
		s, ok := want[v.Env]
		if !ok {
			t.Errorf("%s listed but is not a daemon|family spec", v.Env)
			continue
		}
		if v.Group != s.Group || v.Type != s.Type || v.Description != s.Description || v.Reload != s.Reload ||
			v.Editable != s.Editable || v.Secret != s.Secret || v.PoolKey != s.PoolKey {
			t.Errorf("%s metadata = %+v, want the registry's %+v", v.Env, v, s)
		}
		if s.Type == settings.TypeEnum && len(v.Enum) != len(s.Enum) {
			t.Errorf("%s enum = %v, want %v", v.Env, v.Enum, s.Enum)
		}
		if v.Source == "" {
			t.Errorf("%s has no source", v.Env)
		}
	}
	live := h.value(dsLiveInt)
	if live.Effective != "3" || live.Source != settings.SourceDefault || live.Stored != nil || live.EnvSet ||
		live.PendingRestart || !live.Editable {
		t.Errorf("%s = %+v, want the default 3, nothing stored, no env, no pending restart", dsLiveInt, live)
	}
	pool := h.value(dsPoolKey)
	if pool.PoolKey != "sessions.max" || pool.Editable {
		t.Errorf("%s = %+v, want poolKey sessions.max and not editable", dsPoolKey, pool)
	}
}

// 2. A secret is never echoed: effective and stored are empty, set says
// whether it has a value, and neither the list, a refused PUT nor the log
// carries the raw value (dsServer's cleanup checks every body).
func TestDaemonSettingsSecretNeverEchoed(t *testing.T) {
	h := dsServer(t, nil)
	v := h.value(dsSecretKey)
	if !v.Secret || v.Effective != "" || (v.Stored != nil && *v.Stored != "") || !v.Set || !v.EnvSet {
		t.Errorf("%s = %+v, want secret, effective \"\", no stored value, set and envSet true", dsSecretKey, v)
	}
	unset := h.value("SWARMERY_NOTIFY_TELEGRAM_CHAT")
	if !unset.Secret || unset.Effective != "" || !unset.Set {
		t.Errorf("telegram chat = %+v, want secret, effective \"\", set", unset)
	}
	status, body := h.put(dsSecretKey, dsSecretURL)
	expectRefusal(t, status, body, http.StatusForbidden, "setting_not_editable", dsSecretKey)
	_ = h.log()
}

// 3. A PUT of a live key changes the value in force at once — through the
// API and through the resolver every read site uses — and logs origin api.
func TestDaemonSettingsPutLiveKeyAppliesImmediately(t *testing.T) {
	h := dsServer(t, nil)
	status, body := h.put(dsLiveInt, "7")
	if status != http.StatusOK {
		t.Fatalf("PUT %s = %d %s", dsLiveInt, status, body)
	}
	row := poolDecode[dsValue](t, body)
	if row.Env != dsLiveInt || row.Effective != "7" || row.Source != settings.SourceStored ||
		row.Stored == nil || *row.Stored != "7" || row.PendingRestart {
		t.Errorf("PUT answer = %+v, want effective 7 from stored, no pending restart (live)", row)
	}
	if got := settings.Int(dsLiveInt); got != 7 {
		t.Errorf("settings.Int(%s) = %d right after the PUT, want 7", dsLiveInt, got)
	}
	if v := h.value(dsLiveInt); v.Effective != "7" || v.Source != settings.SourceStored {
		t.Errorf("GET after PUT = %+v, want 7 from stored", v)
	}
	changes := h.log()
	if len(changes) != 1 {
		t.Fatalf("log = %+v, want one change", changes)
	}
	c := changes[0]
	if c.Key != dsLiveInt || c.OldValue != nil || c.NewValue == nil || *c.NewValue != "7" ||
		c.OldEffective != "3" || c.NewEffective != "7" || c.Origin != "api" || c.ChangedAt == "" {
		t.Errorf("log row = %+v, want unset→7, 3→7, origin api", c)
	}
}

// 4. A non-editable key is refused, the store and the value untouched.
func TestDaemonSettingsPutNotEditable(t *testing.T) {
	h := dsServer(t, nil)
	status, body := h.put(dsNotEditable, "/tmp/evil-claude")
	expectRefusal(t, status, body, http.StatusForbidden, "setting_not_editable", dsNotEditable)
	if got := settings.Getenv(dsNotEditable); got != "" {
		t.Errorf("%s reads %q after a refused PUT, want unchanged \"\"", dsNotEditable, got)
	}
	status, body = h.dashboard(http.MethodDelete, "/api/settings/daemon/"+dsNotEditable, "")
	expectRefusal(t, status, body, http.StatusForbidden, "setting_not_editable", dsNotEditable)
	if n := len(h.log()); n != 0 {
		t.Errorf("log has %d rows after refused writes, want 0", n)
	}
}

// 5. A poolcfg-owned key is refused with 409: its home is Resources.
func TestDaemonSettingsPutPoolKey(t *testing.T) {
	h := dsServer(t, nil)
	status, body := h.put(dsPoolKey, "6")
	expectRefusal(t, status, body, http.StatusConflict, "setting_owned_by_pool", dsPoolKey)
	if n := len(h.log()); n != 0 {
		t.Errorf("log has %d rows after a refused PUT, want 0", n)
	}
}

// 6. A value that does not parse as the key's type is a 400; an unknown key
// is a 404; a malformed body is a 400.
func TestDaemonSettingsPutInvalid(t *testing.T) {
	h := dsServer(t, nil)
	status, body := h.put(dsLiveInt, "seven")
	expectRefusal(t, status, body, http.StatusBadRequest, "setting_invalid", dsLiveInt)
	if got := settings.Int(dsLiveInt); got != 3 {
		t.Errorf("settings.Int(%s) = %d after a refused PUT, want the default 3", dsLiveInt, got)
	}
	status, body = h.put("SWARMERY_NO_SUCH_KNOB", "1")
	expectRefusal(t, status, body, http.StatusNotFound, "setting_unknown", "SWARMERY_NO_SUCH_KNOB")
	status, body = h.dashboard(http.MethodPut, "/api/settings/daemon/"+dsLiveInt, `{"value":`)
	if status != http.StatusBadRequest {
		t.Errorf("malformed body = %d %s, want 400", status, body)
	}
	big := `{"value":"` + strings.Repeat("9", maxSettingBody) + `"}`
	status, body = h.dashboard(http.MethodPut, "/api/settings/daemon/"+dsLiveInt, big)
	if status != http.StatusBadRequest {
		t.Errorf("oversized body = %d %s, want 400", status, body)
	}
	if n := len(h.log()); n != 0 {
		t.Errorf("log has %d rows after refused PUTs, want 0", n)
	}
}

// 7. The operator fence: an Authorization header or a foreign Origin is a
// 403 on every route, and nothing is written.
func TestDaemonSettingsFence(t *testing.T) {
	h := dsServer(t, nil)
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/api/settings/daemon", ""},
		{http.MethodPut, "/api/settings/daemon/" + dsLiveInt, `{"value":"9"}`},
		{http.MethodDelete, "/api/settings/daemon/" + dsLiveInt, ""},
		{http.MethodGet, "/api/settings/daemon/log", ""},
		{http.MethodGet, "/api/settings/catalog", ""},
	}
	for _, r := range routes {
		status, body := h.do(r.method, r.path, r.body, "", "Bearer whatever")
		if status != http.StatusForbidden || !strings.Contains(body, codeOperatorOnly) {
			t.Errorf("%s %s with Authorization = %d %s, want 403 %s", r.method, r.path, status, body, codeOperatorOnly)
		}
		status, body = h.do(r.method, r.path, r.body, "http://evil.example", "")
		if status != http.StatusForbidden {
			t.Errorf("%s %s with a foreign Origin = %d %s, want 403", r.method, r.path, status, body)
		}
	}
	if got := settings.Int(dsLiveInt); got != 3 {
		t.Errorf("settings.Int(%s) = %d after fenced writes, want the default 3", dsLiveInt, got)
	}
	if n := len(h.log()); n != 0 {
		t.Errorf("log has %d rows after fenced writes, want 0", n)
	}
}

// 8. DELETE drops the stored value: the env applies again where one is set,
// the default where none is.
func TestDaemonSettingsDeleteRestores(t *testing.T) {
	h := dsServer(t, map[string]string{dsRestartInt: "60"})
	for _, c := range []struct{ env, stored, after, source string }{
		{dsLiveInt, "9", "3", settings.SourceDefault},
		{dsRestartInt, "90", "60", settings.SourceEnv},
	} {
		if status, body := h.put(c.env, c.stored); status != http.StatusOK {
			t.Fatalf("PUT %s = %d %s", c.env, status, body)
		}
		status, body := h.dashboard(http.MethodDelete, "/api/settings/daemon/"+c.env, "")
		if status != http.StatusOK {
			t.Fatalf("DELETE %s = %d %s", c.env, status, body)
		}
		row := poolDecode[dsValue](t, body)
		if row.Effective != c.after || row.Source != c.source || row.Stored != nil {
			t.Errorf("DELETE %s answer = %+v, want %s from %s, nothing stored", c.env, row, c.after, c.source)
		}
		if got := settings.Get(c.env); got != c.after {
			t.Errorf("settings.Get(%s) = %q after DELETE, want %q", c.env, got, c.after)
		}
	}
	changes := h.log()
	if len(changes) != 4 {
		t.Fatalf("log = %+v, want 4 changes", changes)
	}
	last := changes[0] // newest first
	if last.Key != dsRestartInt || last.NewValue != nil || last.OldValue == nil || *last.OldValue != "90" ||
		last.NewEffective != "60" || last.Origin != "api" {
		t.Errorf("newest log row = %+v, want the %s unset 90→env 60", last, dsRestartInt)
	}
}

// 9. A restart key changed since the daemon started is pendingRestart; a live
// key never is; setting it back to the startup value clears the flag.
func TestDaemonSettingsRestartKeyPending(t *testing.T) {
	h := dsServer(t, nil)
	if v := h.value(dsRestartInt); v.PendingRestart {
		t.Fatalf("%s pendingRestart before any write: %+v", dsRestartInt, v)
	}
	status, body := h.put(dsRestartInt, "90")
	if status != http.StatusOK {
		t.Fatalf("PUT %s = %d %s", dsRestartInt, status, body)
	}
	if row := poolDecode[dsValue](t, body); !row.PendingRestart || row.Reload != settings.ReloadRestart {
		t.Errorf("PUT answer = %+v, want pendingRestart true for a restart key", row)
	}
	if v := h.value(dsRestartInt); !v.PendingRestart {
		t.Errorf("GET %s = %+v, want pendingRestart true", dsRestartInt, v)
	}
	if status, body := h.put(dsLiveInt, "8"); status != http.StatusOK || poolDecode[dsValue](t, body).PendingRestart {
		t.Errorf("PUT live key = %d %s, want 200 and no pendingRestart", status, body)
	}
	if status, body := h.put(dsRestartInt, "45"); status != http.StatusOK || poolDecode[dsValue](t, body).PendingRestart {
		t.Errorf("PUT %s back to its startup value = %d %s, want pendingRestart false", dsRestartInt, status, body)
	}
}

// 10. The catalogue lists the read-only project keys and phase header rows,
// with links and defaults and no values; the `tdd` project key and the
// `**TDD:**` phase row are among them.
func TestDaemonSettingsCatalog(t *testing.T) {
	h := dsServer(t, nil)
	seedCoreCatalog(t)
	status, body := h.dashboard(http.MethodGet, "/api/settings/catalog", "")
	if status != http.StatusOK {
		t.Fatalf("GET /api/settings/catalog = %d %s", status, body)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{`"effective"`, `"stored"`, `"value"`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("catalogue carries %s: it must hold no values: %s", forbidden, body)
		}
	}
	cat := poolDecode[struct {
		Project  []dsCatalogEntry `json:"project"`
		Phase    []dsCatalogEntry `json:"phase"`
		Warnings []string         `json:"warnings"`
	}](t, body)
	find := func(list []dsCatalogEntry, key string) (dsCatalogEntry, bool) {
		for _, e := range list {
			if e.Key == key {
				return e, true
			}
		}
		return dsCatalogEntry{}, false
	}
	tdd, ok := find(cat.Project, "tdd")
	if !ok {
		t.Fatalf("project catalogue has no tdd key: %+v", cat.Project)
	}
	if tdd.Link != settings.ProjectLinkPrefix+"tdd" || tdd.Description == "" {
		t.Errorf("tdd = %+v, want link %q and a description", tdd, settings.ProjectLinkPrefix+"tdd")
	}
	row, ok := find(cat.Phase, "**TDD:**")
	if !ok {
		t.Fatalf("phase catalogue has no **TDD:** row: %+v", cat.Phase)
	}
	if row.Link != settings.PhaseLink || row.Default != "off" || row.Description == "" {
		t.Errorf("**TDD:** = %+v, want link %q, default off and a description", row, settings.PhaseLink)
	}
	for _, e := range append(append([]dsCatalogEntry{}, cat.Project...), cat.Phase...) {
		if e.Link == "" {
			t.Errorf("catalogue entry %q has no link", e.Key)
		}
	}
	if len(cat.Warnings) != 0 {
		t.Errorf("warnings = %v, want none with the core pack in place", cat.Warnings)
	}
}

// With no marketplace on the machine the catalogue still answers, empty, with
// a warning that says why.
func TestDaemonSettingsCatalogNoMarketplace(t *testing.T) {
	h := dsServer(t, nil)
	AttachPluginCatalog(t.TempDir())
	t.Cleanup(func() { AttachPluginCatalog("") })
	status, body := h.dashboard(http.MethodGet, "/api/settings/catalog", "")
	if status != http.StatusOK {
		t.Fatalf("GET /api/settings/catalog = %d %s", status, body)
	}
	cat := poolDecode[struct {
		Project  []dsCatalogEntry `json:"project"`
		Phase    []dsCatalogEntry `json:"phase"`
		Warnings []string         `json:"warnings"`
	}](t, body)
	if cat.Project == nil || cat.Phase == nil || len(cat.Project)+len(cat.Phase) != 0 || len(cat.Warnings) == 0 {
		t.Errorf("catalogue = %+v, want empty arrays and a warning", cat)
	}
}

// seedCoreCatalog installs a marketplace whose core pack carries this repo's
// own requirements.json and plan-format.md.
func seedCoreCatalog(t *testing.T) {
	t.Helper()
	claudeDir := seedPluginCatalog(t, `{"name":"swarmery","plugins":[{"name":"core","source":"./plugins/core"}]}`)
	core := filepath.Join(claudeDir, "plugins", "marketplaces", "swarmery", "plugins", "core")
	for _, f := range []string{"requirements.json", filepath.Join("skills", "workspace-plans", "resources", "plan-format.md")} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "plugins", "core", f))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(core, f)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
