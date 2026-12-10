package settings

// The resolver: the one place the daemon reads a SWARMERY_* setting from.
//
// Precedence per key, highest first (D-1, the same order internal/poolcfg uses
// for the resource limits):
//
//	stored  — a daemon_settings row (migration 0146), honoured only for an
//	          Editable daemon key; a row for any other key is ignored, logged
//	          and reported by Warnings
//	env     — the daemon's environment, read live on every call
//	default — Spec.Default
//
// Two read shapes, because the call sites have two shapes:
//
//   - Get / Int / Bool / Duration / Value apply the registry default: for a
//     site whose own fallback IS Spec.Default (the golden test pins the two
//     equal for every daemon key).
//   - Getenv / LookupEnv are drop-ins for os.Getenv / os.LookupEnv — stored →
//     env, nothing else — for a site that keeps its own fallback logic: a
//     home-relative path, a chain of knobs (claudeflags' site → cross-site
//     permission mode), "unset means something different from the default"
//     (worktree lending), or an explicitly empty value. With nothing stored they
//     are os.Getenv / os.LookupEnv exactly.
//
// The package-level functions read through Default(): the env-only resolver
// until the daemon installs its store-backed one with SetDefault, right after
// the store opens. A read before that (a flag default, the port) is env →
// default, which is correct for every key the registry marks env-only; a key
// that is read only once at startup is Reload: restart, so a stored change to
// it applies on the next start.
//
// poolcfg-owned keys (Spec.PoolKey) are never stored here: their stored values
// live in resource_settings, edited through internal/poolcfg. Value delegates to
// poolcfg for display (DelegatePool); every read stays env → default here.

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Write refusals. Set and Unset wrap exactly one of them, so a caller can map
// a refusal to its answer with errors.Is.
var (
	// ErrNoStore: the env-only resolver (no database) cannot be written.
	ErrNoStore = errors.New("no store (the env-only resolver is read-only)")
	// ErrUnknown: the key is not a registered setting.
	ErrUnknown = errors.New("unknown setting")
	// ErrNotEditable: a registered key that may never be stored — a non-daemon
	// kind, a secret, or one of the AD-3 keys (binaries, paths, trust).
	ErrNotEditable = errors.New("setting is not editable")
	// ErrPoolOwned: the key's stored value lives in the resource settings
	// (Spec.PoolKey), edited through internal/poolcfg.
	ErrPoolOwned = errors.New("setting is owned by the resource settings")
	// ErrInvalid: the value does not parse as the key's type.
	ErrInvalid = errors.New("invalid setting value")
)

// Sources: where a Value's Effective comes from (the poolcfg vocabulary).
const (
	SourceStored  = "stored"
	SourceEnv     = "env"
	SourceDefault = "default"
)

// Value is one key as the dashboard shows it.
type Value struct {
	Env       string
	Effective string  // the value in force
	Source    string  // SourceStored | SourceEnv | SourceDefault
	Stored    *string // nil = nothing stored (or the key cannot be stored)
	EnvRaw    string  // the daemon env's value, "" when unset
}

// Resolver resolves settings against one store. Reads are lock-free: the
// stored values are an immutable map behind an atomic pointer, republished by
// every write.
type Resolver struct {
	db  *sql.DB
	now func() time.Time

	mu       sync.Mutex // serialises writers
	stored   atomic.Pointer[map[string]string]
	warnings []string // set once by NewResolver
	// startup is the effective value of every daemon key as NewResolver saw
	// it (nil for the env-only resolver): what a Reload: restart key's read
	// site took at start, for PendingRestart.
	startup map[string]string
	pool    atomic.Pointer[func(poolKey string) (Value, bool)]
}

// envOnly is the resolver in force before SetDefault: no store, env → default.
var envOnly = &Resolver{}

var current atomic.Pointer[Resolver]

// SetDefault installs r as the resolver every package-level read goes through.
// nil restores the env-only resolver.
func SetDefault(r *Resolver) { current.Store(r) }

// Default is the resolver in force; never nil.
func Default() *Resolver {
	if r := current.Load(); r != nil {
		return r
	}
	return envOnly
}

// Get is Default().Get.
func Get(env string) string { return Default().Get(env) }

// Getenv is Default().Getenv: the drop-in for os.Getenv.
func Getenv(env string) string { return Default().Getenv(env) }

// LookupEnv is Default().LookupEnv: the drop-in for os.LookupEnv.
func LookupEnv(env string) (string, bool) { return Default().LookupEnv(env) }

// Int is Default().Int.
func Int(env string) int { return Default().Int(env) }

// Bool is Default().Bool.
func Bool(env string) bool { return Default().Bool(env) }

// Duration is Default().Duration.
func Duration(env string) time.Duration { return Default().Duration(env) }

// NewResolver loads the stored settings from db (migrated through 0146). A row
// for a key that is not an editable daemon setting, or whose value no longer
// validates, is skipped with a logged warning — a newer daemon or a hand edit
// may have written it — and never reaches a read.
func NewResolver(db *sql.DB) (*Resolver, error) {
	if db == nil {
		return nil, errors.New("settings: nil database")
	}
	r := &Resolver{db: db, now: time.Now}
	rows, err := db.Query(`SELECT key, value FROM daemon_settings ORDER BY key`)
	if err != nil {
		return nil, fmt.Errorf("settings: read daemon_settings: %w", err)
	}
	defer rows.Close()
	stored := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("settings: scan daemon_settings: %w", err)
		}
		s, err := editableSpec(k)
		if err != nil {
			r.warn(fmt.Sprintf("ignoring stored %s=%q: %v", k, v, err))
			continue
		}
		canon, err := validate(s, v)
		if err != nil {
			r.warn(fmt.Sprintf("ignoring stored %s=%q: %v", k, v, err))
			continue
		}
		stored[k] = canon
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("settings: read daemon_settings: %w", err)
	}
	r.stored.Store(&stored)
	r.startup = make(map[string]string, len(machine))
	for _, s := range machine {
		if s.Kind == KindDaemon {
			r.startup[s.Env] = r.Get(s.Env)
		}
	}
	return r, nil
}

// StartupSnapshot is a copy of the effective value of every daemon key when
// the resolver was built — at daemon start, the values its Reload: restart
// read sites took. Writes never move it. nil for the env-only resolver.
func (r *Resolver) StartupSnapshot() map[string]string {
	if r.startup == nil {
		return nil
	}
	return maps.Clone(r.startup)
}

// PendingRestart reports whether env is a Reload: restart key whose value in
// force differs from the one the daemon started with: a change the daemon
// will apply only on its next start. Always false for a live key, an unknown
// key and the env-only resolver.
func (r *Resolver) PendingRestart(env string) bool {
	s, ok := exactSpec(env)
	if !ok || s.Reload != ReloadRestart || r.startup == nil {
		return false
	}
	was, ok := r.startup[env]
	return ok && r.Get(env) != was
}

func (r *Resolver) warn(msg string) {
	r.warnings = append(r.warnings, msg)
	log.Printf("warning: settings: %s", msg)
}

// Warnings are the stored rows NewResolver ignored, one line each.
func (r *Resolver) Warnings() []string { return slices.Clone(r.warnings) }

// DelegatePool hands Value of a poolcfg-owned key (Spec.PoolKey) to f, the
// resource-settings resolver, for display. nil removes the delegate.
func (r *Resolver) DelegatePool(f func(poolKey string) (Value, bool)) {
	if f == nil {
		r.pool.Store(nil)
		return
	}
	r.pool.Store(&f)
}

func (r *Resolver) storedValue(env string) (string, bool) {
	m := r.stored.Load()
	if m == nil {
		return "", false
	}
	v, ok := (*m)[env]
	return v, ok
}

// exactSpec is env's own registry entry (a family member has none).
func exactSpec(env string) (Spec, bool) {
	i, ok := index[env]
	if !ok {
		return Spec{}, false
	}
	return machine[i], true
}

func defaultOf(env string) string {
	if s, ok := exactSpec(env); ok {
		return s.Default
	}
	return ""
}

// Get is env's effective value: stored → env (non-empty) → Spec.Default ("" for
// an unregistered key).
func (r *Resolver) Get(env string) string {
	if v, ok := r.storedValue(env); ok {
		return v
	}
	if v := os.Getenv(env); v != "" {
		return v
	}
	return defaultOf(env)
}

// Getenv is the drop-in for os.Getenv: the stored value of an editable key,
// else os.Getenv(env). No registry default is applied.
func (r *Resolver) Getenv(env string) string {
	if v, ok := r.storedValue(env); ok {
		return v
	}
	return os.Getenv(env)
}

// LookupEnv is the drop-in for os.LookupEnv: the stored value of an editable
// key, else os.LookupEnv(env) — an env set to "" is present.
func (r *Resolver) LookupEnv(env string) (string, bool) {
	if v, ok := r.storedValue(env); ok {
		return v, true
	}
	return os.LookupEnv(env)
}

// Value is env as the dashboard shows it. A poolcfg-owned key asks the pool
// delegate when one is installed.
func (r *Resolver) Value(env string) Value {
	v := Value{Env: env, EnvRaw: os.Getenv(env)}
	s, exact := exactSpec(env)
	if exact && s.PoolKey != "" {
		if f := r.pool.Load(); f != nil {
			if pv, ok := (*f)(s.PoolKey); ok {
				pv.Env, pv.EnvRaw = env, v.EnvRaw
				return pv
			}
		}
	}
	if sv, ok := r.storedValue(env); ok {
		v.Effective, v.Source, v.Stored = sv, SourceStored, &sv
		return v
	}
	if v.EnvRaw != "" {
		v.Effective, v.Source = v.EnvRaw, SourceEnv
		return v
	}
	v.Effective, v.Source = defaultOf(env), SourceDefault
	return v
}

// Int is Get parsed as a whole number ("off" reads as 0); an unparsable value
// falls back to the parsed default, and that to 0.
func (r *Resolver) Int(env string) int {
	if n, ok := parseInt(r.Get(env)); ok {
		return n
	}
	n, _ := parseInt(defaultOf(env))
	return n
}

// Bool is Get as a switch: on/1/true/yes and off/0/false/no, any case; an
// unrecognised value falls back to the default, and that to false.
func (r *Resolver) Bool(env string) bool {
	if b, ok := parseBool(r.Get(env)); ok {
		return b
	}
	b, _ := parseBool(defaultOf(env))
	return b
}

// Duration is Get parsed as a Go duration ("off" reads as 0); an unparsable
// value falls back to the parsed default, and that to 0.
func (r *Resolver) Duration(env string) time.Duration {
	if d, ok := parseDuration(r.Get(env)); ok {
		return d
	}
	d, _ := parseDuration(defaultOf(env))
	return d
}

func isOff(s string) bool { return strings.EqualFold(s, "off") }

func parseInt(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if isOff(s) {
		return 0, true
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func parseBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "on", "1", "true", "yes":
		return true, true
	case "off", "0", "false", "no":
		return false, true
	}
	return false, false
}

func parseDuration(raw string) (time.Duration, bool) {
	s := strings.TrimSpace(raw)
	if isOff(s) {
		return 0, true
	}
	d, err := time.ParseDuration(s)
	return d, err == nil
}

// editableSpec is env's spec when a stored value may apply to it.
func editableSpec(env string) (Spec, error) {
	s, ok := exactSpec(env)
	switch {
	case !ok:
		if fam, member := Lookup(env); member {
			return Spec{}, fmt.Errorf("%w: %s is a member of the %s* family, built at runtime", ErrNotEditable, env, fam.Env)
		}
		return Spec{}, fmt.Errorf("%w: %s is not a registered setting", ErrUnknown, env)
	case s.PoolKey != "":
		return Spec{}, fmt.Errorf("%w: %s is owned by the resource settings (%s)", ErrPoolOwned, env, s.PoolKey)
	case s.Kind != KindDaemon:
		return Spec{}, fmt.Errorf("%w: %s is a %s key, not a daemon setting", ErrNotEditable, env, s.Kind)
	case !s.Editable:
		return Spec{}, fmt.Errorf("%w: %s is not editable", ErrNotEditable, env)
	}
	return s, nil
}

// A stored value is kept in the text its read site reads with the meaning the
// operator chose. Every site keeps the parse it had before the registry — an
// env value reads exactly as it did — and the sites disagree on spellings, so
// validate cannot simply keep what the resolver's own parsers accept:
//
//   - a switch (TypeBool) takes on/1/true/yes or off/0/false/no in any case,
//     and is stored as its key's switchText: "on"/"off" unless the site reads
//     only another spelling;
//   - "off" for a number or a duration is taken only for a key in offAccepted,
//     whose site reads "off" as disabled; every other numeric site parses "off"
//     as a malformed number and falls back to its default, so storing it would
//     silently mean something else.
//
// cmd/swarmery stored_switch_test.go and its siblings in the site packages
// store each spelling and ask the site itself; they also fail for a new
// editable switch, or a number that takes "off", without such a check.

// switchSpelling is the text a stored switch is written as, per meaning.
type switchSpelling struct{ on, off string }

var defaultSwitchSpelling = switchSpelling{on: "on", off: "off"}

// switchText lists the switches whose site does not read "on" and "off".
var switchText = map[string]switchSpelling{
	// cmd/swarmery channelProbeEnabled: anything but "0" keeps the probe on.
	"SWARMERY_CHANNEL_PROBE": {on: "on", off: "0"},
	// cmd/swarmery stallEnabled: anything but "0" keeps the detector on.
	"SWARMERY_STALL": {on: "on", off: "0"},
	// sysedit readonly, api memoryReadOnly: only "1" or "true" turns it on.
	"SWARMERY_SYSTEM_READONLY": {on: "1", off: "off"},
}

func switchSpellingOf(env string) switchSpelling {
	if sp, ok := switchText[env]; ok {
		return sp
	}
	return defaultSwitchSpelling
}

// offAccepted lists the numbers and durations whose site reads "off" (any
// case) as disabled.
var offAccepted = map[string]bool{
	"SWARMERY_LESSON_AUTO_RETIRE_DAYS": true, // lessons.VerifyConfigFromEnv
	"SWARMERY_LESSON_BUDGET_TOKENS":    true, // lessons.BudgetFromEnv
	"SWARMERY_QUOTA_INTERVAL":          true, // quota.ParseInterval
	"SWARMERY_SURPRISE_AUTOVERIFY_AT":  true, // surprise.ConfigFromEnv
	"SWARMERY_SURPRISE_NOTIFY":         true, // surprise.ConfigFromEnv
}

// validate checks raw against s's type and returns the text to store: the
// canonical text its read site reads with the meaning raw has.
func validate(s Spec, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", fmt.Errorf("%w: %s: empty value (unset it instead)", ErrInvalid, s.Env)
	}
	bad := func(want string) (string, error) {
		return "", fmt.Errorf("%w: %s=%q: want %s", ErrInvalid, s.Env, raw, want)
	}
	orOff := ""
	if offAccepted[s.Env] {
		orOff = " or off"
	}
	switch s.Type {
	case TypeInt, TypeFloat, TypeDuration:
		if isOff(v) {
			if !offAccepted[s.Env] {
				return bad(numericWant(s.Type) + " (off is not read here)")
			}
			return "off", nil
		}
		if !parsesAs(s.Type, v) {
			return bad(numericWant(s.Type) + orOff)
		}
	case TypeBool:
		on, ok := parseBool(v)
		if !ok {
			return bad("on or off")
		}
		sp := switchSpellingOf(s.Env)
		if on {
			return sp.on, nil
		}
		return sp.off, nil
	case TypeEnum:
		// Every editable enum's site reads "off" in any case: claudeflags'
		// effort and permission-mode knobs as their omit hatch, and the router
		// modes list it among their values.
		if isOff(v) {
			return "off", nil
		}
		for _, e := range s.Enum {
			if strings.EqualFold(e, v) {
				return e, nil
			}
		}
		return bad("one of " + strings.Join(append(slices.Clone(s.Enum), "off"), ", "))
	}
	return v, nil
}

// numericWant names what a number or duration key accepts, for an error.
func numericWant(typ string) string {
	switch typ {
	case TypeInt:
		return "a whole number"
	case TypeFloat:
		return "a number"
	}
	return "a Go duration (e.g. 90s, 15m)"
}

// parsesAs reports whether v parses as a number or duration of typ.
func parsesAs(typ, v string) bool {
	var err error
	switch typ {
	case TypeInt:
		_, err = strconv.Atoi(v)
	case TypeFloat:
		_, err = strconv.ParseFloat(v, 64)
	default:
		_, err = time.ParseDuration(v)
	}
	return err == nil
}

// Set stores value for env, an editable daemon key, after validating it
// against the key's type; reads see it at once. Storing the value already
// stored is a no-op and logs nothing. origin names the writer (e.g. "api").
func (r *Resolver) Set(env, value, origin string) error {
	s, err := r.checkWrite(env, origin)
	if err != nil {
		return err
	}
	canon, err := validate(s, value)
	if err != nil {
		return err
	}
	return r.apply(env, &canon, origin)
}

// Unset removes env's stored value: the env, then the default, applies again.
// Unsetting a key with nothing stored is a no-op.
func (r *Resolver) Unset(env, origin string) error {
	if _, err := r.checkWrite(env, origin); err != nil {
		return err
	}
	return r.apply(env, nil, origin)
}

func (r *Resolver) checkWrite(env, origin string) (Spec, error) {
	if r.db == nil {
		return Spec{}, fmt.Errorf("settings: %w", ErrNoStore)
	}
	if strings.TrimSpace(origin) == "" {
		return Spec{}, errors.New("settings: empty origin")
	}
	s, err := editableSpec(env)
	if err != nil {
		return Spec{}, fmt.Errorf("settings: %w", err)
	}
	return s, nil
}

// apply writes one change (nil = unset) and its log row in one transaction,
// then republishes the stored values.
func (r *Resolver) apply(env string, value *string, origin string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	cur := map[string]string{}
	if m := r.stored.Load(); m != nil {
		cur = *m
	}
	old, had := cur[env]
	if (value == nil && !had) || (value != nil && had && old == *value) {
		return nil
	}
	oldEff := r.Get(env)
	next := maps.Clone(cur)
	var newEff string
	if value == nil {
		delete(next, env)
		newEff = os.Getenv(env)
		if newEff == "" {
			newEff = defaultOf(env)
		}
	} else {
		next[env] = *value
		newEff = *value
	}
	var oldV *string
	if had {
		oldV = &old
	}

	at := r.now().UTC().Format(time.RFC3339Nano)
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("settings: begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if value == nil {
		_, err = tx.Exec(`DELETE FROM daemon_settings WHERE key = ?`, env)
	} else {
		_, err = tx.Exec(`INSERT INTO daemon_settings (key, value, origin, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, origin = excluded.origin, updated_at = excluded.updated_at`,
			env, *value, origin, at)
	}
	if err != nil {
		return fmt.Errorf("settings: write %s: %w", env, err)
	}
	if _, err := tx.Exec(`INSERT INTO daemon_settings_log
		(key, old_value, new_value, old_effective, new_effective, origin, changed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, env, oldV, value, oldEff, newEff, origin, at); err != nil {
		return fmt.Errorf("settings: log %s: %w", env, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("settings: commit: %w", err)
	}
	r.stored.Store(&next)
	return nil
}

// Change is one daemon_settings_log row.
type Change struct {
	ID           int64
	Key          string
	OldValue     *string // nil = nothing was stored
	NewValue     *string // nil = unset
	OldEffective string
	NewEffective string
	Origin       string
	ChangedAt    time.Time
}

// Log returns the last limit changes (limit ≥ 1), newest first.
func (r *Resolver) Log(limit int) ([]Change, error) {
	if r.db == nil {
		return nil, fmt.Errorf("settings: %w", ErrNoStore)
	}
	if limit < 1 {
		return nil, fmt.Errorf("settings: log limit %d, want at least 1", limit)
	}
	rows, err := r.db.Query(`SELECT id, key, old_value, new_value, old_effective, new_effective, origin, changed_at
		FROM daemon_settings_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("settings: read log: %w", err)
	}
	defer rows.Close()
	var out []Change
	for rows.Next() {
		var c Change
		var oldV, newV sql.NullString
		var at string
		if err := rows.Scan(&c.ID, &c.Key, &oldV, &newV, &c.OldEffective, &c.NewEffective, &c.Origin, &at); err != nil {
			return nil, fmt.Errorf("settings: scan log: %w", err)
		}
		if oldV.Valid {
			c.OldValue = &oldV.String
		}
		if newV.Valid {
			c.NewValue = &newV.String
		}
		if c.ChangedAt, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, fmt.Errorf("settings: log row %d: changed_at %q: %w", c.ID, at, err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("settings: read log: %w", err)
	}
	return out, nil
}
