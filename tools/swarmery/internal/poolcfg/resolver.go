package poolcfg

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// Profile is one kind's share of the pool. 0 is "reserve none" for a kind that
// may (orchestrator, planning), or "rule off" when the snapshot says so.
type Profile struct {
	Workers int
	MemMB   int
}

// Value is one key as the settings page shows it: the value in force, where it
// comes from, what is stored, its env form and its bounds on this machine.
type Value struct {
	Key       string
	Effective string
	Source    string  // SourceStored | SourceEnv | SourceDefault
	Stored    *string // nil when nothing is stored
	EnvVar    string  // "" when the key has no env form
	Min, Max  string
	Unit      string
}

// Snapshot is every value in force at one moment. It is immutable once built:
// callers must not write to its maps or slices.
type Snapshot struct {
	MaxSessions int
	PoolWorkers int
	PoolMemMB   int
	// WorkersOff / MemOff / CmdTimeoutOff: that rule is switched off (an "off"
	// value; MemOff also when total RAM is unknown and nothing sets a size).
	WorkersOff    bool
	MemOff        bool
	CmdTimeout    time.Duration
	CmdTimeoutOff bool

	Profiles           map[string]Profile
	OverrideMaxWorkers int
	OverrideMaxMemMB   int

	Values   []Value
	Warnings []string
}

// Share is kind's profile, or the default one for a kind without its own.
func (s Snapshot) Share(kind string) Profile {
	if p, ok := s.Profiles[kind]; ok {
		return p
	}
	return s.Profiles[KindDefault]
}

// Limits is the snapshot as the pool reads it at every admission
// (runcore.Slots.SetLimits): the session cap, both pool sizes with their Off
// flags, and the default kind's share — what TryAcquire and Adopt reserve.
// Pure: it reads the snapshot and nothing else.
func (s Snapshot) Limits() runcore.Limits {
	def := s.Share(KindDefault)
	return runcore.Limits{
		MaxSessions:  s.MaxSessions,
		Workers:      s.PoolWorkers,
		MemMB:        s.PoolMemMB,
		WorkersOff:   s.WorkersOff,
		MemOff:       s.MemOff,
		DefaultShare: runcore.Share{Workers: offOr(s.WorkersOff, def.Workers), MemMB: offOr(s.MemOff, def.MemMB)},
	}
}

// Source labels of a request built here: the kind's profile, or a phase
// document's own **Resources:** ask.
const (
	sourceProfilePrefix = "profile:"
	SourcePhaseDoc      = "phase-doc"
)

// Request is one admission for kind (runcore.RequestFunc): the share it
// reserves — kind's profile, or override when a phase document asked for its
// own — and the budget it is held to. A resource whose rule is off reserves
// none of it and enforces none of it. The worker budget is never below one
// while the rule is on: a profile that reserves no worker (orchestrator,
// planning) still runs with one, unreserved (README A-5). Key, UUID and Cancel
// are left for the engine.
func (s Snapshot) Request(kind string, override *runcore.Share) runcore.Request {
	share := runcore.Share(s.Share(kind))
	source := sourceProfilePrefix + kind
	var requested *runcore.Share
	if override != nil {
		share = *override
		source = SourcePhaseDoc
		r := *override
		requested = &r
	}
	share.Workers = offOr(s.WorkersOff, share.Workers)
	share.MemMB = offOr(s.MemOff, share.MemMB)
	req := runcore.Request{
		Kind:        kind,
		Share:       share,
		CountsCap:   true,
		BudgetMemMB: share.MemMB,
		Requested:   requested,
		Source:      source,
	}
	if !s.WorkersOff {
		req.BudgetWorkers = max(1, share.Workers)
	}
	if !s.CmdTimeoutOff {
		req.CmdTimeout = s.CmdTimeout
	}
	return req
}

// offOr is 0 when the rule is off, n otherwise.
func offOr(off bool, n int) int {
	if off {
		return 0
	}
	return n
}

// Value returns key's row.
func (s Snapshot) Value(key string) (Value, bool) {
	for _, v := range s.Values {
		if v.Key == key {
			return v, true
		}
	}
	return Value{}, false
}

// lookup is one key's explicit value: from the store, from the env, or none
// (src == "").
type lookup struct {
	p      parsed
	src    string
	stored *string
}

func (l lookup) set() bool { return l.src != "" }

// resolution holds one resolution's inputs and the warnings it collects.
type resolution struct {
	m        Machine
	stored   map[string]string
	getenv   func(string) string
	warnings []string
}

// look reads key: a stored value wins when it parses and is not below the
// key's minimum (a row edited by hand must not mean "zero sessions"); then the
// env, when it parses and is "off" or positive — runcore's stance, which takes
// any positive env value literally and ignores the rest with a warning.
func (r *resolution) look(key string) lookup {
	s := specByKey[key]
	var l lookup
	if raw, ok := r.stored[key]; ok {
		v := raw
		l.stored = &v
		p, reason := parseRaw(s, raw)
		lo, _ := s.bounds(r.m)
		if reason == "" && !p.off && p.n < lo {
			reason = "below the minimum"
		}
		if reason == "" {
			l.p, l.src = p, SourceStored
			return l
		}
		r.warnings = append(r.warnings, fmt.Sprintf("ignoring stored %s = %q (%s)", key, raw, reason))
	}
	if s.envVar == "" {
		return l
	}
	raw := r.getenv(s.envVar)
	if raw == "" {
		return l
	}
	p, reason := parseRaw(s, raw)
	if reason == "" && !p.off && p.n <= 0 {
		reason = "not positive"
	}
	if reason != "" {
		r.warnings = append(r.warnings, fmt.Sprintf("ignoring invalid %s=%q (%s); using the default", s.envVar, raw, reason))
		return l
	}
	l.p, l.src = p, SourceEnv
	return l
}

// resolve computes the snapshot for stored values on m under getenv. Pure.
func resolve(m Machine, stored map[string]string, getenv func(string) string) Snapshot {
	r := &resolution{m: m, stored: stored, getenv: getenv}
	ls := make(map[string]lookup, len(specs))
	for _, s := range specs {
		ls[s.key] = r.look(s.key)
	}

	snap := Snapshot{MaxSessions: DefaultMaxSessions, Profiles: make(map[string]Profile, len(Kinds))}
	if l := ls[KeySessionsMax]; l.set() {
		snap.MaxSessions = int(l.p.n)
	}
	sessions := snap.MaxSessions

	// Workers. An explicit pool is taken literally; otherwise the compatibility
	// floor (README A-3) keeps today's share × cap admissible.
	defW := 0
	poolL, shareL := ls[KeyPoolWorkers], ls[ProfileWorkersKey(KindDefault)]
	snap.WorkersOff = shareL.set() && shareL.p.off
	switch {
	case poolL.set():
		snap.PoolWorkers = int(poolL.p.n)
		if !snap.WorkersOff {
			defW = max(1, snap.PoolWorkers/sessions)
			if shareL.set() {
				defW = int(shareL.p.n)
			}
		}
	case snap.WorkersOff:
		snap.PoolWorkers = m.baseWorkers()
	default:
		base := m.baseWorkers()
		defW = max(1, base/sessions)
		if shareL.set() {
			defW = int(shareL.p.n)
		}
		snap.PoolWorkers = max(base, defW*sessions)
		if snap.PoolWorkers > m.NumCPU {
			r.warnings = append(r.warnings, fmt.Sprintf(
				"worker pool lifted to %d (%d per session × %d sessions) above the %d CPUs to keep today's admissions; set %s to size it",
				snap.PoolWorkers, defW, sessions, m.NumCPU, KeyPoolWorkers))
		}
	}

	// Memory: the same rules on floor(RAM × 0.75); unknown RAM turns the
	// derived rule off unless a size is given (runcore.SessionMemBudgetMB).
	defM := 0
	mPoolL, mShareL := ls[KeyPoolMemMB], ls[ProfileMemKey(KindDefault)]
	snap.MemOff = mShareL.set() && mShareL.p.off
	baseM := m.baseMemMB()
	switch {
	case snap.MemOff:
		snap.PoolMemMB = baseM
		if mPoolL.set() {
			snap.PoolMemMB = int(mPoolL.p.n)
		}
	case mPoolL.set():
		snap.PoolMemMB = int(mPoolL.p.n)
		defM = max(1, snap.PoolMemMB/sessions)
		if mShareL.set() {
			defM = int(mShareL.p.n)
		}
	case !mShareL.set() && baseM <= 0:
		snap.MemOff = true
		r.warnings = append(r.warnings, fmt.Sprintf(
			"total RAM unreadable: per-session memory budget off (set %s or %s to enable it)", KeyPoolMemMB, ProfileMemKey(KindDefault)))
	default:
		defM = max(1, baseM/sessions)
		if mShareL.set() {
			defM = int(mShareL.p.n)
		}
		snap.PoolMemMB = max(baseM, defM*sessions)
		if m.RAMMB > 0 && snap.PoolMemMB > m.RAMMB {
			r.warnings = append(r.warnings, fmt.Sprintf(
				"memory pool lifted to %d MB (%d MB per session × %d sessions) above the machine's %d MB; set %s to size it",
				snap.PoolMemMB, defM, sessions, m.RAMMB, KeyPoolMemMB))
		}
	}

	for _, k := range Kinds {
		p := Profile{Workers: defW, MemMB: defM}
		if l := ls[ProfileWorkersKey(k)]; l.set() && !l.p.off {
			p.Workers = int(l.p.n)
		}
		if l := ls[ProfileMemKey(k)]; l.set() && !l.p.off {
			p.MemMB = int(l.p.n)
		}
		snap.Profiles[k] = p
	}

	snap.OverrideMaxWorkers = snap.PoolWorkers
	if l := ls[KeyOverrideMaxWorkers]; l.set() {
		snap.OverrideMaxWorkers = int(l.p.n)
	}
	snap.OverrideMaxMemMB = snap.PoolMemMB
	if l := ls[KeyOverrideMaxMemMB]; l.set() {
		snap.OverrideMaxMemMB = int(l.p.n)
	}

	snap.CmdTimeout = DefaultCmdTimeout
	if l := ls[KeyCmdTimeout]; l.set() {
		snap.CmdTimeoutOff = l.p.off
		snap.CmdTimeout = time.Duration(l.p.n)
	}

	bad := violations(snap)
	for _, k := range Keys() {
		if reason, ok := bad[k]; ok {
			r.warnings = append(r.warnings, "contradictory settings: "+reason)
		}
	}

	snap.Values = make([]Value, 0, len(specs))
	for _, s := range specs {
		l := ls[s.key]
		lo, hi := s.boundsStrings(m)
		v := Value{Key: s.key, Effective: effective(snap, s.key), Source: SourceDefault,
			Stored: l.stored, EnvVar: s.envVar, Min: lo, Max: hi, Unit: s.unit}
		if l.set() {
			v.Source = l.src
		}
		snap.Values = append(snap.Values, v)
	}
	snap.Warnings = r.warnings
	return snap
}

// effective is key's value in force, formatted as the key's values are.
func effective(s Snapshot, key string) string {
	count := func(n int, off bool) string {
		if off && n == 0 {
			return "off"
		}
		return strconv.Itoa(n)
	}
	switch key {
	case KeySessionsMax:
		return strconv.Itoa(s.MaxSessions)
	case KeyPoolWorkers:
		return strconv.Itoa(s.PoolWorkers)
	case KeyPoolMemMB:
		return count(s.PoolMemMB, s.MemOff)
	case KeyCmdTimeout:
		if s.CmdTimeoutOff {
			return "off"
		}
		return s.CmdTimeout.String()
	case KeyOverrideMaxWorkers:
		return strconv.Itoa(s.OverrideMaxWorkers)
	case KeyOverrideMaxMemMB:
		return count(s.OverrideMaxMemMB, s.MemOff)
	}
	for _, k := range Kinds {
		switch key {
		case ProfileWorkersKey(k):
			return count(s.Profiles[k].Workers, s.WorkersOff)
		case ProfileMemKey(k):
			return count(s.Profiles[k].MemMB, s.MemOff)
		}
	}
	return ""
}

// Change is one row of the change log.
type Change struct {
	ID           int64
	Key          string
	OldValue     *string // nil = was unset
	NewValue     *string // nil = now unset
	OldEffective string
	NewEffective string
	Origin       string
	ChangedAt    time.Time
}

// Resolver owns the stored settings and the snapshot in force. Reads go to an
// atomic snapshot and never touch the database; writes are serialized, written
// in one transaction with their log rows, and swap the snapshot after commit.
type Resolver struct {
	db     *sql.DB
	m      Machine
	getenv func(string) string
	now    func() time.Time

	mu     sync.Mutex        // serializes writes; guards stored
	stored map[string]string // canonical stored values
	snap   atomic.Pointer[Snapshot]
}

// New loads the stored settings from db (migrated: resource_settings exists)
// and resolves them on m under getenv (nil = os.Getenv). A stored row with an
// unknown key is ignored with a warning in the snapshot.
func New(db *sql.DB, m Machine, getenv func(string) string) (*Resolver, error) {
	if db == nil {
		return nil, errors.New("poolcfg: nil database")
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	rows, err := db.Query(`SELECT key, value FROM resource_settings ORDER BY key`)
	if err != nil {
		return nil, fmt.Errorf("poolcfg: read resource_settings: %w", err)
	}
	defer rows.Close()
	stored := map[string]string{}
	var unknown []string
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("poolcfg: read resource_settings: %w", err)
		}
		if !Known(k) {
			unknown = append(unknown, k)
			continue
		}
		stored[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("poolcfg: read resource_settings: %w", err)
	}
	r := &Resolver{db: db, m: m, getenv: getenv, now: time.Now, stored: stored}
	snap := resolve(m, stored, getenv)
	for _, k := range unknown {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("ignoring stored setting with unknown key %q", k))
	}
	r.snap.Store(&snap)
	return r, nil
}

// Effective is the snapshot in force. It never touches the database.
func (r *Resolver) Effective() Snapshot { return *r.snap.Load() }

// Attach makes slots read its limits from the snapshot in force at every
// admission and returns the request builder the engines admit through
// (runcore.RequestFunc): both read the snapshot live, so a stored change
// applies to the next admission and never to a grant already held. Neither
// touches the database.
func (r *Resolver) Attach(slots *runcore.Slots) runcore.RequestFunc {
	slots.SetLimits(func() runcore.Limits { return r.Effective().Limits() })
	return func(kind string, override *runcore.Share) runcore.Request {
		return r.Effective().Request(kind, override)
	}
}

// Machine is the machine the resolver sizes from.
func (r *Resolver) Machine() Machine { return r.m }

// Set stores raw for key after validation (bounds, then the cross-field rule
// against the snapshot the write would produce). A value equal to the stored
// one is a no-op and logs nothing.
func (r *Resolver) Set(key, raw, origin string) error {
	if err := validOrigin(origin); err != nil {
		return err
	}
	canon, err := Validate(r.m, key, raw)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.apply(map[string]*string{key: &canon}, raw, origin)
}

// Unset removes key's stored value; the env or the default applies again.
// Unsetting a key with nothing stored is a no-op.
func (r *Resolver) Unset(key, origin string) error {
	if err := validOrigin(origin); err != nil {
		return err
	}
	if !Known(key) {
		return fmt.Errorf("%w: %q", ErrUnknownKey, key)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.apply(map[string]*string{key: nil}, "", origin)
}

// Recommended is the preset for this machine and the env/default session cap.
func (r *Resolver) Recommended() map[string]string {
	return Recommended(r.m, envSessionCap(r.getenv))
}

// ApplyRecommended stores the preset in one transaction, origin preset, one
// log row per key whose stored value changes.
func (r *Resolver) ApplyRecommended() error {
	rec := r.Recommended()
	want := make(map[string]*string, len(rec))
	for k, raw := range rec {
		canon, err := Validate(r.m, k, raw)
		if err != nil {
			return fmt.Errorf("poolcfg: recommended preset: %w", err)
		}
		want[k] = &canon
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.apply(want, "", OriginPreset)
}

// apply writes want (key → canonical value, nil = unset) with mu held. Keys
// whose stored value already matches are dropped; nothing left is a no-op.
// raw names the value in a cross-field error ("" for an unset or a preset).
func (r *Resolver) apply(want map[string]*string, raw, origin string) error {
	next := maps.Clone(r.stored)
	var changed []string
	for _, k := range Keys() {
		v, ok := want[k]
		if !ok {
			continue
		}
		old, had := r.stored[k]
		switch {
		case v == nil && !had, v != nil && had && old == *v:
			continue
		case v == nil:
			delete(next, k)
		default:
			next[k] = *v
		}
		changed = append(changed, k)
	}
	if len(changed) == 0 {
		return nil
	}
	cur := *r.snap.Load()
	snap := resolve(r.m, next, r.getenv)
	if bad, reason, found := newViolation(cur, snap); found {
		// One write blames the key written; a preset blames the profile.
		blame := bad
		if len(changed) == 1 {
			blame = changed[0]
		}
		if raw == "" && next[blame] != "" {
			raw = next[blame]
		}
		return specByKey[blame].boundsError(r.m, raw, reason)
	}
	if err := r.write(changed, next, cur, snap, origin); err != nil {
		return err
	}
	r.stored = next
	r.snap.Store(&snap)
	return nil
}

// write persists the changed keys and their log rows in one transaction.
func (r *Resolver) write(changed []string, next map[string]string, cur, snap Snapshot, origin string) error {
	now := r.now().UTC().Format(time.RFC3339Nano)
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("poolcfg: begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	for _, k := range changed {
		var oldV, newV sql.NullString
		if v, ok := r.stored[k]; ok {
			oldV = sql.NullString{String: v, Valid: true}
		}
		if v, ok := next[k]; ok {
			newV = sql.NullString{String: v, Valid: true}
			if _, err := tx.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES (?, ?, ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, k, v, now); err != nil {
				return fmt.Errorf("poolcfg: store %s: %w", k, err)
			}
		} else if _, err := tx.Exec(`DELETE FROM resource_settings WHERE key = ?`, k); err != nil {
			return fmt.Errorf("poolcfg: unset %s: %w", k, err)
		}
		if _, err := tx.Exec(`INSERT INTO resource_settings_log
			(key, old_value, new_value, old_effective, new_effective, origin, changed_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			k, oldV, newV, effective(cur, k), effective(snap, k), origin, now); err != nil {
			return fmt.Errorf("poolcfg: log %s: %w", k, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("poolcfg: commit: %w", err)
	}
	return nil
}

// DefaultLogLimit and MaxLogLimit bound Log.
const (
	DefaultLogLimit = 50
	MaxLogLimit     = 1000
)

// Log returns the newest changes first; limit <= 0 means DefaultLogLimit.
func (r *Resolver) Log(limit int) ([]Change, error) {
	if limit <= 0 {
		limit = DefaultLogLimit
	}
	limit = min(limit, MaxLogLimit)
	rows, err := r.db.Query(`SELECT id, key, old_value, new_value, old_effective, new_effective, origin, changed_at
		FROM resource_settings_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("poolcfg: read log: %w", err)
	}
	defer rows.Close()
	var out []Change
	for rows.Next() {
		var (
			c          Change
			oldV, newV sql.NullString
			at         string
		)
		if err := rows.Scan(&c.ID, &c.Key, &oldV, &newV, &c.OldEffective, &c.NewEffective, &c.Origin, &at); err != nil {
			return nil, fmt.Errorf("poolcfg: read log: %w", err)
		}
		if oldV.Valid {
			c.OldValue = &oldV.String
		}
		if newV.Valid {
			c.NewValue = &newV.String
		}
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, fmt.Errorf("poolcfg: change log row %d: changed_at %q: %w", c.ID, at, err)
		}
		c.ChangedAt = t
		out = append(out, c)
	}
	return out, rows.Err()
}

// envSessionCap is sessions.max from the env or the default, ignoring a stored
// value — runcore.MaxRunsFromEnv without the log line.
func envSessionCap(getenv func(string) string) int {
	r := &resolution{getenv: getenv}
	if l := r.look(KeySessionsMax); l.set() {
		return int(l.p.n)
	}
	return DefaultMaxSessions
}
