package api

// Resource-pool settings (shared-resource-pool plan, Phase 3): read every
// setting with the value in force and where it comes from, change one, reset
// one, list the change log, and apply the machine's recommended preset.
//
// Every route — reads included — sits behind requireDashboardSession
// (session.go): the operator's dashboard only, never a link-signed client,
// because an agent session may hold `swarmery api`.
//
// A write changes the store and the resolver's snapshot; the run pool and the
// engines read that snapshot at their next admission (Phase 7), never a session
// already running. Every settings route answers 503 until the daemon attaches
// the resolver.
//
// GET /api/resource-pool (Phase 7) is the pool's state and lives in
// resource_pool_status.go: this file stays free of runcore, so the settings
// handlers cannot reach the pool except through the resolver.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
)

// Refusal codes of a settings write, the `code` of a 422. Stable wire values:
// the dashboard switches on them.
const (
	// codeSettingUnknown: the key is not in poolcfg's closed set.
	codeSettingUnknown = "setting-unknown"
	// codeSettingInvalid: the value does not parse as the key's type (an
	// integer, a duration, or "off" where the key allows it).
	codeSettingInvalid = "setting-invalid"
	// codeSettingOutOfBounds: the value parses but is outside the key's
	// bounds on this machine (`min`, `max`, `unit` in the body).
	codeSettingOutOfBounds = "setting-out-of-bounds"
	// codeSettingConflict: the value is in bounds but would put a profile
	// share above its pool; `error` names both keys.
	codeSettingConflict = "setting-conflict"
)

// boundsReasonOutOfRange is the BoundsError reason poolcfg.Validate gives a
// value that parses but falls outside the key's bounds; every other reason
// from Validate is a parse failure. Pinned by the out-of-bounds test.
const boundsReasonOutOfRange = "out of range"

// Bounds of GET …/settings/log?limit.
const (
	resourceLogDefaultLimit = 50
	resourceLogMaxLimit     = 500
)

// maxSettingBody bounds a PUT …/settings/{key} body.
const maxSettingBody = 4 << 10

// poolSettings is attached once at daemon start (nil ⇒ the routes answer 503).
var poolSettings *poolcfg.Resolver

// AttachResourcePool wires the settings resolver into the api layer.
func AttachResourcePool(r *poolcfg.Resolver) { poolSettings = r }

func poolSettingsReady(w http.ResponseWriter) (*poolcfg.Resolver, bool) {
	r := poolSettings
	if r == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "resource settings not attached")
		return nil, false
	}
	return r, true
}

type resourceMachineDTO struct {
	NumCPU int `json:"numCPU"`
	RAMMB  int `json:"ramMb"`
}

type resourceValueDTO struct {
	Key       string  `json:"key"`
	Effective string  `json:"effective"`
	Source    string  `json:"source"`
	Stored    *string `json:"stored"`
	EnvVar    string  `json:"envVar"`
	Min       string  `json:"min"`
	Max       string  `json:"max"`
	Unit      string  `json:"unit"`
}

type resourceSettingsDTO struct {
	Machine  resourceMachineDTO `json:"machine"`
	Values   []resourceValueDTO `json:"values"`
	Warnings []string           `json:"warnings"`
}

type resourceChangeDTO struct {
	ID           int64   `json:"id"`
	Key          string  `json:"key"`
	OldValue     *string `json:"oldValue"`
	NewValue     *string `json:"newValue"`
	OldEffective string  `json:"oldEffective"`
	NewEffective string  `json:"newEffective"`
	Origin       string  `json:"origin"`
	ChangedAt    string  `json:"changedAt"`
}

type resourceRecommendedDTO struct {
	Values  map[string]string `json:"values"`
	Differs []string          `json:"differs"`
}

// settingRefusal is the 422 body.
type settingRefusal struct {
	Error string `json:"error"`
	Code  string `json:"code"`
	Key   string `json:"key"`
	Min   string `json:"min"`
	Max   string `json:"max"`
	Unit  string `json:"unit"`
}

func valueDTO(v poolcfg.Value) resourceValueDTO {
	return resourceValueDTO{Key: v.Key, Effective: v.Effective, Source: v.Source, Stored: v.Stored,
		EnvVar: v.EnvVar, Min: v.Min, Max: v.Max, Unit: v.Unit}
}

func settingsDTO(r *poolcfg.Resolver) resourceSettingsDTO {
	snap := r.Effective()
	m := r.Machine()
	out := resourceSettingsDTO{
		Machine:  resourceMachineDTO{NumCPU: m.NumCPU, RAMMB: m.RAMMB},
		Values:   make([]resourceValueDTO, 0, len(snap.Values)),
		Warnings: append([]string{}, snap.Warnings...),
	}
	for _, v := range snap.Values {
		out.Values = append(out.Values, valueDTO(v))
	}
	return out
}

// writeSettingValue answers 200 with key's row from the snapshot in force.
func writeSettingValue(w http.ResponseWriter, r *poolcfg.Resolver, key string) {
	v, ok := r.Effective().Value(key)
	if !ok {
		writeErr(w, errors.New("resource settings: no value for "+key+" after a write"))
		return
	}
	writeJSONStatus(w, http.StatusOK, valueDTO(v))
}

// writeSettingRefusal maps a resolver error to its answer. err passed
// poolcfg.Validate already when it reaches here from a PUT, so a BoundsError
// is the cross-field rule; anything else is a 500.
func writeSettingRefusal(w http.ResponseWriter, key string, err error) {
	if errors.Is(err, poolcfg.ErrUnknownKey) {
		writeJSONStatus(w, http.StatusUnprocessableEntity, settingRefusal{
			Error: "unknown resource setting: " + key, Code: codeSettingUnknown, Key: key})
		return
	}
	var be *poolcfg.BoundsError
	if errors.As(err, &be) {
		writeBoundsRefusal(w, be, codeSettingConflict)
		return
	}
	writeErr(w, err)
}

func writeBoundsRefusal(w http.ResponseWriter, be *poolcfg.BoundsError, code string) {
	writeJSONStatus(w, http.StatusUnprocessableEntity, settingRefusal{
		Error: be.Error(), Code: code, Key: be.Key, Min: be.Min, Max: be.Max, Unit: be.Unit})
}

// GET /api/resource-pool/settings → 200 {machine, values, warnings}.
func (h *Handler) getResourceSettings(w http.ResponseWriter, _ *http.Request) {
	r, ok := poolSettingsReady(w)
	if !ok {
		return
	}
	writeJSONStatus(w, http.StatusOK, settingsDTO(r))
}

// PUT /api/resource-pool/settings/{key} {"value":"…"} → 200 the value row;
// 400 for a body that is not {"value":…}; 422 {error, code, key, min, max,
// unit} for a refused value.
func (h *Handler) putResourceSetting(w http.ResponseWriter, req *http.Request) {
	r, ok := poolSettingsReady(w)
	if !ok {
		return
	}
	key := req.PathValue("key")
	// Value stays raw so {"value":8} reads like {"value":"8"} (rawScalar).
	var body struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, maxSettingBody)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, `invalid body: want {"value":"<string>"}`)
		return
	}
	raw := rawScalar(body.Value)
	// Validate first, so a parse failure and an out-of-bounds value get their
	// own codes; a BoundsError from Set is then only the cross-field rule.
	if _, err := poolcfg.Validate(r.Machine(), key, raw); err != nil {
		var be *poolcfg.BoundsError
		switch {
		case errors.As(err, &be) && be.Reason == boundsReasonOutOfRange:
			writeBoundsRefusal(w, be, codeSettingOutOfBounds)
		case errors.As(err, &be):
			writeBoundsRefusal(w, be, codeSettingInvalid)
		default:
			writeSettingRefusal(w, key, err)
		}
		return
	}
	if err := r.Set(key, raw, poolcfg.OriginAPI); err != nil {
		writeSettingRefusal(w, key, err)
		return
	}
	writeSettingValue(w, r, key)
}

// DELETE /api/resource-pool/settings/{key} → 200 the value row, now from the
// env or the default; 422 setting-unknown, or setting-conflict when the
// fallback would put a profile above its pool.
func (h *Handler) deleteResourceSetting(w http.ResponseWriter, req *http.Request) {
	r, ok := poolSettingsReady(w)
	if !ok {
		return
	}
	key := req.PathValue("key")
	if err := r.Unset(key, poolcfg.OriginAPI); err != nil {
		writeSettingRefusal(w, key, err)
		return
	}
	writeSettingValue(w, r, key)
}

// GET /api/resource-pool/settings/log?limit=N (1–500, default 50) → 200
// {changes:[…]}, newest first; 400 for any other limit.
func (h *Handler) getResourceSettingsLog(w http.ResponseWriter, req *http.Request) {
	r, ok := poolSettingsReady(w)
	if !ok {
		return
	}
	limit := resourceLogDefaultLimit
	if s := req.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > resourceLogMaxLimit {
			writeClientErr(w, http.StatusBadRequest, "limit must be an integer from 1 to 500")
			return
		}
		limit = n
	}
	changes, err := r.Log(limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]resourceChangeDTO, 0, len(changes))
	for _, c := range changes {
		out = append(out, resourceChangeDTO{ID: c.ID, Key: c.Key, OldValue: c.OldValue, NewValue: c.NewValue,
			OldEffective: c.OldEffective, NewEffective: c.NewEffective, Origin: c.Origin,
			ChangedAt: c.ChangedAt.UTC().Format(time.RFC3339Nano)})
	}
	writeJSONStatus(w, http.StatusOK, map[string]any{"changes": out})
}

// GET /api/resource-pool/settings/recommended → 200 {values, differs}: the
// preset for this machine, and the preset keys whose value in force would
// change when it is applied.
func (h *Handler) getResourceRecommended(w http.ResponseWriter, _ *http.Request) {
	r, ok := poolSettingsReady(w)
	if !ok {
		return
	}
	rec := r.Recommended()
	snap := r.Effective()
	differs := []string{}
	for _, k := range poolcfg.Keys() {
		want, in := rec[k]
		if !in {
			continue
		}
		cur, _ := snap.Value(k)
		if canon, err := poolcfg.Validate(r.Machine(), k, want); err != nil || canon != cur.Effective {
			differs = append(differs, k)
		}
	}
	writeJSONStatus(w, http.StatusOK, resourceRecommendedDTO{Values: rec, Differs: differs})
}

// POST /api/resource-pool/settings/recommended → 200 the settings payload
// after the preset is stored (one log row per changed key, origin preset);
// 422 setting-conflict when the preset contradicts a share it leaves alone.
func (h *Handler) applyResourceRecommended(w http.ResponseWriter, _ *http.Request) {
	r, ok := poolSettingsReady(w)
	if !ok {
		return
	}
	if err := r.ApplyRecommended(); err != nil {
		writeSettingRefusal(w, "", err)
		return
	}
	writeJSONStatus(w, http.StatusOK, settingsDTO(r))
}
