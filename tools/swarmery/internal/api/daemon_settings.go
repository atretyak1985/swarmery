package api

// Daemon settings (settings registry plan, Phase 3): the operator's view of
// every SWARMERY_* setting the daemon reads, with the value in force and where
// it comes from; one-key writes and resets of the editable ones; the change
// log; and the read-only catalogue of project- and phase-scope settings.
//
// Every route — reads included — sits behind requireDashboardSession
// (session.go): the operator's dashboard only, never a link-signed client,
// because an agent session may hold `swarmery api`. A write goes through
// settings.Default(), the resolver every read site reads, so a live key takes
// effect on its next read; a restart key reports pendingRestart until the
// daemon restarts. There is no restart route (D-3).
//
// A secret's value never leaves the daemon: effective is "", stored is null,
// and `set` says whether it has one. Secrets are never editable.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/marketplace"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// Refusal codes of a daemon-settings write. Stable wire values: the dashboard
// switches on them.
const (
	codeDaemonSettingUnknown     = "setting_unknown"       // 404: not a registered setting
	codeDaemonSettingNotEditable = "setting_not_editable"  // 403: Editable: false (incl. secrets)
	codeDaemonSettingPoolOwned   = "setting_owned_by_pool" // 409: edited on Settings → Resources
	codeDaemonSettingInvalid     = "setting_invalid"       // 400: the value does not parse as its type
)

// daemonSettingsOrigin is the origin every write through these routes is
// logged under.
const daemonSettingsOrigin = "api"

// Bounds of GET /api/settings/daemon/log?limit.
const daemonSettingsLogMax = 200

// Where the catalogue reads the project and phase scopes from, inside the
// installed core pack.
const (
	corePackName       = "core"
	coreRequirementsMD = "requirements.json"
)

var corePlanFormat = filepath.Join("skills", "workspace-plans", "resources", "plan-format.md")

type daemonSettingDTO struct {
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

type daemonSettingsDTO struct {
	Values   []daemonSettingDTO `json:"values"`
	Warnings []string           `json:"warnings"`
}

type daemonSettingRefusal struct {
	Error string `json:"error"`
	Code  string `json:"code"`
	Key   string `json:"key"`
}

type settingCatalogEntryDTO struct {
	Key         string   `json:"key"`
	Group       string   `json:"group"`
	Type        string   `json:"type"`
	Enum        []string `json:"enum"`
	Description string   `json:"description"`
	Default     string   `json:"default"`
	Link        string   `json:"link"`
}

type settingCatalogDTO struct {
	Project  []settingCatalogEntryDTO `json:"project"`
	Phase    []settingCatalogEntryDTO `json:"phase"`
	Warnings []string                 `json:"warnings"`
}

// listedDaemonSetting reports whether s belongs on GET /api/settings/daemon:
// the keys the daemon itself reads (child and dev keys are not its settings).
func listedDaemonSetting(s settings.Spec) bool {
	return s.Kind == settings.KindDaemon || s.Kind == settings.KindFamily
}

// daemonSettingRow is s's row as the dashboard sees it, a secret's value
// withheld.
func daemonSettingRow(r *settings.Resolver, s settings.Spec) daemonSettingDTO {
	v := r.Value(s.Env)
	row := daemonSettingDTO{
		Env: s.Env, Group: s.Group, Type: s.Type, Enum: s.Enum, Description: s.Description,
		Effective: v.Effective, Source: v.Source, Stored: v.Stored, EnvSet: v.EnvRaw != "",
		Editable: s.Editable, Secret: s.Secret, Set: v.Effective != "", Reload: s.Reload,
		PendingRestart: r.PendingRestart(s.Env), PoolKey: s.PoolKey,
	}
	if row.Enum == nil {
		row.Enum = []string{}
	}
	if s.Secret {
		row.Effective, row.Stored = "", nil
	}
	return row
}

// writeDaemonSettingRefusal maps a resolver write error to its answer. The
// error text never carries a secret: a secret is refused as not editable
// before its value is parsed.
func writeDaemonSettingRefusal(w http.ResponseWriter, key string, err error) {
	refuse := func(status int, code string) {
		writeJSONStatus(w, status, daemonSettingRefusal{Error: err.Error(), Code: code, Key: key})
	}
	switch {
	case errors.Is(err, settings.ErrUnknown):
		refuse(http.StatusNotFound, codeDaemonSettingUnknown)
	case errors.Is(err, settings.ErrPoolOwned):
		refuse(http.StatusConflict, codeDaemonSettingPoolOwned)
	case errors.Is(err, settings.ErrNotEditable):
		refuse(http.StatusForbidden, codeDaemonSettingNotEditable)
	case errors.Is(err, settings.ErrInvalid):
		refuse(http.StatusBadRequest, codeDaemonSettingInvalid)
	case errors.Is(err, settings.ErrNoStore):
		writeClientErr(w, http.StatusServiceUnavailable, "daemon settings store not attached")
	default:
		writeErr(w, err)
	}
}

// writeDaemonSettingValue answers 200 with env's row after a write.
func writeDaemonSettingValue(w http.ResponseWriter, r *settings.Resolver, env string) {
	s, ok := settings.Lookup(env)
	if !ok {
		writeErr(w, errors.New("daemon settings: no spec for "+env+" after a write"))
		return
	}
	s.Env = env
	writeJSONStatus(w, http.StatusOK, daemonSettingRow(r, s))
}

// GET /api/settings/daemon → 200 {values, warnings}: every daemon and family
// spec, sorted by env.
func (h *Handler) getDaemonSettings(w http.ResponseWriter, _ *http.Request) {
	r := settings.Default()
	out := daemonSettingsDTO{Values: []daemonSettingDTO{}, Warnings: r.Warnings()}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	for _, s := range settings.All() {
		if listedDaemonSetting(s) {
			out.Values = append(out.Values, daemonSettingRow(r, s))
		}
	}
	writeJSONStatus(w, http.StatusOK, out)
}

// PUT /api/settings/daemon/{env} {"value":"…"} → 200 the row; 400 for a body
// that is not {"value":…} or a value of the wrong type; 403 / 404 / 409 for a
// key that may not be written here.
func (h *Handler) putDaemonSetting(w http.ResponseWriter, req *http.Request) {
	env := req.PathValue("env")
	var body struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, maxSettingBody)).Decode(&body); err != nil || body.Value == nil {
		writeClientErr(w, http.StatusBadRequest, `invalid body: want {"value":"<string>"}`)
		return
	}
	r := settings.Default()
	if err := r.Set(env, rawScalar(body.Value), daemonSettingsOrigin); err != nil {
		writeDaemonSettingRefusal(w, env, err)
		return
	}
	writeDaemonSettingValue(w, r, env)
}

// DELETE /api/settings/daemon/{env} → 200 the row, now from the env or the
// default; the same refusals as PUT.
func (h *Handler) deleteDaemonSetting(w http.ResponseWriter, req *http.Request) {
	env := req.PathValue("env")
	r := settings.Default()
	if err := r.Unset(env, daemonSettingsOrigin); err != nil {
		writeDaemonSettingRefusal(w, env, err)
		return
	}
	writeDaemonSettingValue(w, r, env)
}

// GET /api/settings/daemon/log?limit=N (1–200, default 200) → 200
// {changes:[…]}, newest first; 400 for any other limit.
func (h *Handler) getDaemonSettingsLog(w http.ResponseWriter, req *http.Request) {
	limit := daemonSettingsLogMax
	if s := req.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > daemonSettingsLogMax {
			writeClientErr(w, http.StatusBadRequest, fmt.Sprintf("limit must be an integer from 1 to %d", daemonSettingsLogMax))
			return
		}
		limit = n
	}
	changes, err := settings.Default().Log(limit)
	if errors.Is(err, settings.ErrNoStore) {
		writeClientErr(w, http.StatusServiceUnavailable, "daemon settings store not attached")
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]resourceChangeDTO, 0, len(changes))
	for _, c := range changes {
		row := resourceChangeDTO{ID: c.ID, Key: c.Key, OldValue: c.OldValue, NewValue: c.NewValue,
			OldEffective: c.OldEffective, NewEffective: c.NewEffective, Origin: c.Origin,
			ChangedAt: c.ChangedAt.UTC().Format(time.RFC3339Nano)}
		// A secret is never stored, so it has no log rows; should a hand-made
		// row exist, its values stay in the daemon all the same.
		if s, ok := settings.Lookup(c.Key); ok && s.Secret {
			row.OldValue, row.NewValue, row.OldEffective, row.NewEffective = nil, nil, "", ""
		}
		out = append(out, row)
	}
	writeJSONStatus(w, http.StatusOK, map[string]any{"changes": out})
}

// GET /api/settings/catalog → 200 {project, phase, warnings}: the read-only
// project- and phase-scope specs, built from the installed core pack's
// requirements.json and plan-format.md. No values: a project's values are
// served by the project config route, a phase's live in its doc. A missing
// marketplace or file is a warning, never an error.
func (h *Handler) getSettingsCatalog(w http.ResponseWriter, _ *http.Request) {
	out := settingCatalogDTO{Project: []settingCatalogEntryDTO{}, Phase: []settingCatalogEntryDTO{}, Warnings: []string{}}
	dir, warn := corePackDir()
	if warn != "" {
		out.Warnings = append(out.Warnings, warn)
		writeJSONStatus(w, http.StatusOK, out)
		return
	}
	read := func(rel string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			out.Warnings = append(out.Warnings, "core pack: cannot read "+filepath.ToSlash(rel)+": "+err.Error())
			return nil
		}
		return b
	}
	if b := read(coreRequirementsMD); b != nil {
		out.Project = catalogEntries(settings.ProjectSpecs(b))
	}
	if b := read(corePlanFormat); b != nil {
		out.Phase = catalogEntries(settings.PhaseSpecs(b))
	}
	writeJSONStatus(w, http.StatusOK, out)
}

// corePackDir is the installed core pack's directory, or a warning saying why
// there is none.
func corePackDir() (string, string) {
	cdir, err := catalogDir()
	if err != nil {
		return "", "cannot locate the Claude Code config dir: " + err.Error()
	}
	cat, err := marketplace.Read(cdir, pluginMarketplace)
	if err != nil {
		return "", "swarmery marketplace is not installed on this machine: " + err.Error()
	}
	for _, p := range cat.Plugins {
		if p.Name != corePackName {
			continue
		}
		if dir := packDir(cat, p); dir != "" {
			return dir, ""
		}
	}
	return "", "the swarmery marketplace lists no core pack"
}

func catalogEntries(specs []settings.Spec) []settingCatalogEntryDTO {
	out := make([]settingCatalogEntryDTO, 0, len(specs))
	for _, s := range specs {
		e := settingCatalogEntryDTO{Key: s.Env, Group: s.Group, Type: s.Type, Enum: s.Enum,
			Description: s.Description, Default: s.Default, Link: s.Link}
		if e.Enum == nil {
			e.Enum = []string{}
		}
		out = append(out, e)
	}
	return out
}

// rawScalar turns a JSON string or number into its plain text ("" for null/absent).
func rawScalar(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	t := strings.TrimSpace(string(raw))
	if t == "null" {
		return ""
	}
	return t
}
