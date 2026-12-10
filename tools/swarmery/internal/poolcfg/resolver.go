package poolcfg

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// Built-in defaults (runcore DefaultMaxRuns, DefaultCmdTimeout).
const (
	DefaultMaxSessions = 4
	DefaultCmdTimeout  = 30 * time.Minute
	// LeaseDefaultMaxSessions is the built-in sessions.max while lease.enabled
	// is on (phase-5-pressure-gate): raised from DefaultMaxSessions because the
	// pressure gate below now watches the machine's real load and memory before
	// admitting, instead of only a fixed count.
	LeaseDefaultMaxSessions = 6
)

// Pressure gate defaults (phase-5-pressure-gate).
const (
	DefaultPressureEnabled    = true
	DefaultPressureLoadFactor = 1.5
	DefaultPressureMinFreeMB  = 4096
)

// Profile is one kind's share of the pool. 0 workers reserves no worker; 0 MB
// with Snapshot.MemOff means the memory rule is off.
type Profile struct {
	Workers int
	MemMB   int
}

// Value is one key as the dashboard shows it: the value in force, where it
// comes from, what is stored, and the accepted range.
type Value struct {
	Key       string
	Effective string
	Source    string  // stored | env | default
	Stored    *string // nil = nothing stored
	EnvVar    string  // "" = no env form
	Min       string
	Max       string
	Unit      string
}

// Snapshot is every setting in force at one moment. It is immutable once
// published: callers must not modify its maps or slices.
type Snapshot struct {
	MaxSessions int
	// EnvMaxSessions is sessions.max as the env → default would give it,
	// ignoring a stored value: the heavy-session count the recommended preset
	// divides by, so applying the preset twice gives the same values.
	EnvMaxSessions int

	PoolWorkers int
	PoolMemMB   int // 0 only when RAM is unknown and nothing sets it
	WorkersOff  bool
	MemOff      bool

	CmdTimeout    time.Duration // 0 when off
	CmdTimeoutOff bool

	// LeaseEnabled (Phase 4, heavy-command-lease): true (the default) makes the
	// default/phase/verify kinds reserve 0 workers at admission — see
	// leaseManagedKind and Share/Request/Limits below.
	LeaseEnabled bool

	// Pressure gate (phase-5-pressure-gate): PressureEnabled on by default;
	// PressureLoadFactor and PressureMinFreeMB size the admission-time check
	// runcore.Slots.SetPressure installs. See Pressure() below.
	PressureEnabled    bool
	PressureLoadFactor float64
	PressureMinFreeMB  int

	Profiles map[string]Profile

	OverrideMaxWorkers int
	OverrideMaxMemMB   int

	Values   []Value
	Warnings []string
}

// Share is kind's profile, or the default profile for a kind it does not know.
func (s Snapshot) Share(kind string) Profile {
	if p, ok := s.Profiles[kind]; ok {
		return p
	}
	return s.Profiles[KindDefault]
}

// Share sources a Request records (runcore.Grant.Source, the ledger's
// share_source): where the reserved share came from.
const (
	// SourceProfilePrefix + kind: the share is that kind's profile.
	SourceProfilePrefix = "profile:"
	// SourcePhaseDoc: the share is a phase document's own request (Phase 8's
	// **Resources:** header), handed to Request as its override.
	SourcePhaseDoc = "phase-doc"
)

// Limits is the pool's capacity this snapshot puts in force, in the shape
// runcore.Slots reads at every admission (SetLimits). A pure read of the
// snapshot: the daemon installs `func() runcore.Limits { return
// resolver.Effective().Limits() }`, so an admission never touches the database
// and a settings write is seen by the very next one.
//
// DefaultShare is the default profile as it is reserved — TryAcquire and an
// adoption without a ledger row draw it — with a rule that is off reserving 0.
func (s Snapshot) Limits() runcore.Limits {
	p := s.Share(KindDefault)
	share := s.reserved(runcore.Share{Workers: p.Workers, MemMB: p.MemMB})
	share.Workers = s.reservedWorkers(KindDefault, share.Workers)
	return runcore.Limits{
		MaxSessions:  s.MaxSessions,
		Workers:      s.PoolWorkers,
		MemMB:        s.PoolMemMB,
		WorkersOff:   s.WorkersOff,
		MemOff:       s.MemOff,
		DefaultShare: share,
	}
}

// Pressure is this snapshot's pressure-gate configuration, in the shape
// runcore.Slots.SetPressure's hook reads (poolcfg owns the stored values; the
// hook itself lives in runcore so it can also read the host sampler).
func (s Snapshot) Pressure() runcore.PressureLimits {
	return runcore.PressureLimits{
		Enabled: s.PressureEnabled, LoadFactor: s.PressureLoadFactor, MinFreeMB: s.PressureMinFreeMB,
	}
}

// leaseManagedKind is the set of kinds the heavy-command lease governs: a
// session of one of these reserves 0 workers at admission while LeaseEnabled
// is true, because the lease (not the pool) hands it workers while a command
// actually runs. KindOrchestrator, KindPlanning and KindTDD are NOT in this
// set — the TDD check in particular is built to run alone, and keeps its one
// reserved worker regardless of the lease.
func leaseManagedKind(kind string) bool {
	switch kind {
	case KindDefault, KindPhase, KindVerify:
		return true
	default:
		return false
	}
}

// reservedWorkers is workers as the pool reserves it for kind: 0 while
// LeaseEnabled is true and kind is lease-managed, workers unchanged otherwise.
func (s Snapshot) reservedWorkers(kind string, workers int) int {
	if s.LeaseEnabled && leaseManagedKind(kind) {
		return 0
	}
	return workers
}

// Request is one admission of a session of kind, as this snapshot sizes it: the
// kind's profile (Share falls back to the default profile for a kind it does
// not know), or override when the caller has one — a phase document's request —
// recorded as Requested with source SourcePhaseDoc. The caller fills Key, UUID
// and Cancel; every request counts against the session cap.
//
// Reserved and enforced are deliberately not the same number (README A-5):
//
//   - Share is what the pool reserves. A resource whose rule is off reserves 0
//     of it, and a profile of 0 workers (a kind that runs no tests) reserves
//     none.
//   - BudgetWorkers is what the session is told and the watchdog enforces:
//     max(1, Share.Workers), never 0 while the worker rule is on, so a "no
//     tests" session that runs tests anyway is held to one unreserved worker;
//     0 (no env, no watchdog rule) when the rule is off.
//   - BudgetMemMB is the share's memory, 0 when the memory rule is off;
//     CmdTimeout the command limit, 0 when it is off.
//
// With nothing stored and no new env these are exactly the landed per-session
// numbers (runcore.ResolveSessionBudget) for every kind — the compatibility
// floor SC-24 rests on.
func (s Snapshot) Request(kind string, override *runcore.Share) runcore.Request {
	if kind == "" {
		kind = KindDefault
	}
	p := s.Share(kind)
	share := runcore.Share{Workers: p.Workers, MemMB: p.MemMB}
	req := runcore.Request{Kind: kind, CountsCap: true, Source: SourceProfilePrefix + kind}
	if override != nil {
		share = *override
		requested := *override // a copy: the caller may reuse its own value
		req.Requested = &requested
		req.Source = SourcePhaseDoc
	}
	req.Share = s.reserved(share)
	req.Share.Workers = s.reservedWorkers(kind, req.Share.Workers)
	if !s.WorkersOff {
		req.BudgetWorkers = max(1, share.Workers)
	}
	if !s.MemOff {
		req.BudgetMemMB = max(0, share.MemMB)
	}
	if !s.CmdTimeoutOff {
		req.CmdTimeout = s.CmdTimeout
	}
	return req
}

// reserved is sh as the pool reserves it: negatives read as none, and a
// resource whose rule is off reserves nothing of it.
func (s Snapshot) reserved(sh runcore.Share) runcore.Share {
	out := runcore.Share{Workers: max(0, sh.Workers), MemMB: max(0, sh.MemMB)}
	if s.WorkersOff {
		out.Workers = 0
	}
	if s.MemOff {
		out.MemMB = 0
	}
	return out
}

// value is the Value of key ("" fields when absent).
func (s *Snapshot) value(key string) Value {
	for _, v := range s.Values {
		if v.Key == key {
			return v
		}
	}
	return Value{Key: key}
}

// Value returns the Value of key and whether the key exists.
func (s Snapshot) Value(key string) (Value, bool) {
	v := s.value(key)
	return v, v.Source != ""
}

// setting is one key's configured value, before defaults.
type setting struct {
	p   parsed
	src string // stored | env | "" (not configured)
}

func (st setting) set() bool { return st.src != "" }

// Resolve computes the snapshot for machine m, the stored values (key →
// canonical text) and the daemon env. Pure: the same inputs give the same
// snapshot. Precedence per key: stored > env > built-in default.
func Resolve(m Machine, stored map[string]string, getenv func(string) string) Snapshot {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	var warn []string
	pick := func(key string) setting {
		s := specIndex[key]
		if raw, ok := stored[key]; ok {
			if p, ok := parseStored(s, raw, m); ok {
				return setting{p: p, src: SourceStored}
			}
			warn = append(warn, fmt.Sprintf("ignoring unusable stored %s=%q", key, raw))
		}
		if s.EnvVar == "" {
			return setting{}
		}
		raw := strings.TrimSpace(getenv(s.EnvVar))
		if raw == "" {
			return setting{}
		}
		if p, ok := parseEnv(s, raw); ok {
			return setting{p: p, src: SourceEnv}
		}
		warn = append(warn, fmt.Sprintf("ignoring invalid %s=%q; using the default for %s", s.EnvVar, raw, key))
		return setting{}
	}

	snap := Snapshot{Profiles: make(map[string]Profile, len(Kinds))}
	eff := map[string]string{}
	src := map[string]string{}
	record := func(key, value string, st setting) {
		eff[key] = value
		src[key] = SourceDefault
		if st.set() {
			src[key] = st.src
		}
	}

	// 0. the heavy-command lease, resolved FIRST: the built-in session cap
	// below depends on it (LeaseDefaultMaxSessions vs DefaultMaxSessions). The
	// change-log record() call for this key stays at its original place
	// (5b.) so the log keeps its historical row order; leaseSet is reused
	// there rather than picked twice (pick() would log a duplicate warning).
	leaseSet := pick(KeyLeaseEnabled)
	snap.LeaseEnabled = true
	if leaseSet.set() {
		snap.LeaseEnabled = leaseSet.p.b
	}

	// 1. the session cap
	defaultMaxSessions := DefaultMaxSessions
	if snap.LeaseEnabled {
		defaultMaxSessions = LeaseDefaultMaxSessions
	}
	capSet := pick(KeySessionsMax)
	snap.MaxSessions = defaultMaxSessions
	if capSet.set() {
		snap.MaxSessions = max(1, capSet.p.n)
	}
	record(KeySessionsMax, strconv.Itoa(snap.MaxSessions), capSet)
	sessions := snap.MaxSessions
	snap.EnvMaxSessions = snap.MaxSessions
	if capSet.src == SourceStored {
		snap.EnvMaxSessions = defaultMaxSessions
		if raw := strings.TrimSpace(getenv(EnvMaxRuns)); raw != "" {
			if p, ok := parseEnv(specIndex[KeySessionsMax], raw); ok {
				snap.EnvMaxSessions = p.n
			}
		}
	}

	// 2–4. workers: pool and default share
	poolW, defW := pick(KeyPoolWorkers), pick(ProfileWorkersKey(KindDefault))
	snap.WorkersOff = defW.set() && defW.p.off
	var shareW int
	if poolW.set() {
		snap.PoolWorkers = poolW.p.n
		switch {
		case snap.WorkersOff:
		case defW.set():
			shareW = defW.p.n
		default:
			shareW = max(1, snap.PoolWorkers/sessions)
		}
	} else {
		base := m.baseWorkers()
		switch {
		case snap.WorkersOff:
		case defW.set():
			shareW = defW.p.n
		default:
			shareW = max(1, base/sessions)
		}
		snap.PoolWorkers = max(base, shareW*sessions)
		if snap.PoolWorkers > m.cpus() {
			warn = append(warn, fmt.Sprintf(
				"worker pool lifted to %d (share %d × %d sessions) above the %d CPUs: the compatibility floor keeps today's per-session share",
				snap.PoolWorkers, shareW, sessions, m.cpus()))
		}
	}
	record(KeyPoolWorkers, strconv.Itoa(snap.PoolWorkers), poolW)
	record(ProfileWorkersKey(KindDefault), countOrOff(shareW, snap.WorkersOff), defW)

	// memory: the same shape, base floor(RAM × 0.75); unknown RAM turns the
	// derived rule off.
	poolM, defM := pick(KeyPoolMemMB), pick(ProfileMemKey(KindDefault))
	defMemOff := defM.set() && defM.p.off
	var shareM int
	switch {
	case poolM.set():
		snap.PoolMemMB = poolM.p.n
		switch {
		case defMemOff:
		case defM.set():
			shareM = defM.p.n
		default:
			shareM = max(1, snap.PoolMemMB/sessions)
		}
	case !m.ramKnown() && !(defM.set() && !defMemOff):
		snap.MemOff = true
		warn = append(warn, fmt.Sprintf(
			"total RAM unknown: the per-session memory rule is off (set %s or %s to enable it)", EnvSessionMem, KeyPoolMemMB))
	default:
		base := m.baseMemMB()
		if !defMemOff {
			if defM.set() {
				shareM = defM.p.n
			} else {
				shareM = max(1, base/sessions)
			}
		}
		snap.PoolMemMB = max(base, shareM*sessions)
		if m.ramKnown() && snap.PoolMemMB > m.RAMMB {
			warn = append(warn, fmt.Sprintf(
				"memory pool lifted to %d MB (share %d MB × %d sessions) above the machine's %d MB",
				snap.PoolMemMB, shareM, sessions, m.RAMMB))
		}
	}
	snap.MemOff = snap.MemOff || defMemOff
	record(KeyPoolMemMB, countOrOff(snap.PoolMemMB, snap.PoolMemMB == 0), poolM)
	record(ProfileMemKey(KindDefault), countOrOff(shareM, snap.MemOff), defM)
	snap.Profiles[KindDefault] = Profile{Workers: shareW, MemMB: shareM}

	// 5. kinds inherit the default share unless they store their own
	for _, k := range Kinds[1:] {
		p := snap.Profiles[KindDefault]
		wk, mk := ProfileWorkersKey(k), ProfileMemKey(k)
		w, mm := pick(wk), pick(mk)
		// A kind with a BUILT-IN worker default (kindWorkerDefaults: tdd) takes it
		// instead of the inherited share — but only while the worker rule is on,
		// because a rule that is off reserves nothing for anybody, and only when the
		// kind stores no value of its own, so the operator always outranks the
		// built-in. Memory is not special-cased: the check runs real tests, so it
		// needs the same memory a test-running session does.
		if d, ok := kindWorkerDefaults[k]; ok && !w.set() && !snap.WorkersOff {
			p.Workers = d
		}
		if w.set() {
			p.Workers = w.p.n
		}
		if mm.set() {
			p.MemMB = mm.p.n
		}
		snap.Profiles[k] = p
		record(wk, countOrOff(p.Workers, !w.set() && snap.WorkersOff), w)
		record(mk, countOrOff(p.MemMB, !mm.set() && snap.MemOff), mm)
	}

	ow, om := pick(KeyOverrideMaxWorkers), pick(KeyOverrideMaxMemMB)
	snap.OverrideMaxWorkers, snap.OverrideMaxMemMB = snap.PoolWorkers, snap.PoolMemMB
	if ow.set() {
		snap.OverrideMaxWorkers = ow.p.n
	}
	if om.set() {
		snap.OverrideMaxMemMB = om.p.n
	}
	record(KeyOverrideMaxWorkers, strconv.Itoa(snap.OverrideMaxWorkers), ow)
	record(KeyOverrideMaxMemMB, countOrOff(snap.OverrideMaxMemMB, snap.OverrideMaxMemMB == 0), om)

	// 5b. the heavy-command lease: on by default (D-set in the Phase 4 doc),
	// resolved up at step 0 already — this only logs it in its historical slot.
	record(KeyLeaseEnabled, strconv.FormatBool(snap.LeaseEnabled), leaseSet)

	// 5c. the pressure gate (phase-5-pressure-gate): on by default.
	peSet := pick(KeyPressureEnabled)
	snap.PressureEnabled = DefaultPressureEnabled
	if peSet.set() {
		snap.PressureEnabled = peSet.p.b
	}
	record(KeyPressureEnabled, strconv.FormatBool(snap.PressureEnabled), peSet)

	lfSet := pick(KeyPressureLoadFactor)
	snap.PressureLoadFactor = DefaultPressureLoadFactor
	if lfSet.set() {
		snap.PressureLoadFactor = lfSet.p.f
	}
	record(KeyPressureLoadFactor, formatFloat(snap.PressureLoadFactor), lfSet)

	mfSet := pick(KeyPressureMinFreeMB)
	snap.PressureMinFreeMB = DefaultPressureMinFreeMB
	if mfSet.set() {
		snap.PressureMinFreeMB = mfSet.p.n
	}
	record(KeyPressureMinFreeMB, strconv.Itoa(snap.PressureMinFreeMB), mfSet)

	// 6. the command time limit
	ct := pick(KeyCmdTimeout)
	snap.CmdTimeout = DefaultCmdTimeout
	switch {
	case ct.set() && ct.p.off:
		snap.CmdTimeout, snap.CmdTimeoutOff = 0, true
	case ct.set():
		snap.CmdTimeout = ct.p.d
	}
	record(KeyCmdTimeout, durationOrOff(snap.CmdTimeout), ct)

	snap.Values = make([]Value, 0, len(specs))
	for _, s := range specs {
		lo, hi := boundStrings(s, m)
		v := Value{Key: s.Key, Effective: eff[s.Key], Source: src[s.Key], EnvVar: s.EnvVar, Min: lo, Max: hi, Unit: s.Unit}
		if raw, ok := stored[s.Key]; ok && v.Source == SourceStored {
			v.Stored = &raw
		}
		snap.Values = append(snap.Values, v)
	}
	for _, v := range shareViolations(&snap) {
		warn = append(warn, fmt.Sprintf("%s (%d) is above %s (%d)", v.shareKey, v.share, v.poolKey, v.pool))
	}
	snap.Warnings = warn
	return snap
}

func countOrOff(n int, off bool) string {
	if off {
		return "off"
	}
	return strconv.Itoa(n)
}

func durationOrOff(d time.Duration) string {
	if d <= 0 {
		return "off"
	}
	return d.String()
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

// Resolver is the live settings store: reads are a lock-free snapshot, writes
// go to resource_settings + resource_settings_log in one transaction and then
// republish the snapshot.
type Resolver struct {
	db     *sql.DB
	m      Machine
	getenv func(string) string
	now    func() time.Time

	mu       sync.Mutex // serialises writers; guards stored and loadWarn
	stored   map[string]string
	loadWarn []string
	snap     atomic.Pointer[Snapshot]
}

// New loads the stored settings from db (migrated through 0140) and publishes
// the first snapshot. getenv nil means os.Getenv. A stored key outside the
// closed set is ignored with a warning (a newer daemon may have written it).
func New(db *sql.DB, m Machine, getenv func(string) string) (*Resolver, error) {
	if db == nil {
		return nil, errors.New("poolcfg: nil database")
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	r := &Resolver{db: db, m: m, getenv: getenv, now: time.Now, stored: map[string]string{}}
	rows, err := db.Query(`SELECT key, value FROM resource_settings`)
	if err != nil {
		return nil, fmt.Errorf("poolcfg: read resource_settings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("poolcfg: scan resource_settings: %w", err)
		}
		if _, ok := specIndex[k]; !ok {
			r.loadWarn = append(r.loadWarn, fmt.Sprintf("ignoring unknown stored setting %q", k))
			continue
		}
		r.stored[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("poolcfg: read resource_settings: %w", err)
	}
	snap := r.resolve(r.stored)
	r.snap.Store(&snap)
	return r, nil
}

// Machine is the machine the resolver computes defaults and bounds from.
func (r *Resolver) Machine() Machine { return r.m }

// Effective is the snapshot in force. It never touches the database.
func (r *Resolver) Effective() Snapshot { return *r.snap.Load() }

func (r *Resolver) resolve(stored map[string]string) Snapshot {
	s := Resolve(r.m, stored, r.getenv)
	if len(r.loadWarn) > 0 {
		s.Warnings = append(append([]string(nil), r.loadWarn...), s.Warnings...)
	}
	return s
}

// Set stores raw for key after validating it (bounds, then the cross-field
// rule against the snapshot the write would produce). A value equal to the
// stored one is a no-op and logs nothing.
func (r *Resolver) Set(key, raw, origin string) error {
	if err := checkOrigin(origin); err != nil {
		return err
	}
	v, err := Validate(key, raw, r.m)
	if err != nil {
		return err
	}
	return r.apply(map[string]*string{key: &v}, origin)
}

// Unset removes key's stored value: the env or the default applies again.
// Unsetting a key with nothing stored is a no-op.
func (r *Resolver) Unset(key, origin string) error {
	if err := checkOrigin(origin); err != nil {
		return err
	}
	if _, err := lookupSpec(key); err != nil {
		return err
	}
	return r.apply(map[string]*string{key: nil}, origin)
}

// ApplyRecommended stores the recommended preset in one transaction, origin
// preset, logging one row per key whose stored value changed.
func (r *Resolver) ApplyRecommended() error {
	changes := map[string]*string{}
	for k, raw := range r.Recommended() {
		v, err := Validate(k, raw, r.m)
		if err != nil {
			return fmt.Errorf("poolcfg: recommended preset: %w", err)
		}
		changes[k] = &v
	}
	return r.apply(changes, OriginPreset)
}

func checkOrigin(origin string) error {
	if origin != OriginAPI && origin != OriginPreset {
		return fmt.Errorf("poolcfg: origin %q: want %s or %s", origin, OriginAPI, OriginPreset)
	}
	return nil
}

// apply writes changes (key → canonical value, nil = unset): one transaction,
// one log row per key that actually moved, then the new snapshot.
func (r *Resolver) apply(changes map[string]*string, origin string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	before := r.snap.Load()
	next := maps.Clone(r.stored)
	written := map[string]bool{}
	for k, v := range changes {
		cur, had := next[k]
		switch {
		case v == nil && !had, v != nil && had && cur == *v:
			continue
		case v == nil:
			delete(next, k)
		default:
			next[k] = *v
		}
		written[k] = true
	}
	if len(written) == 0 {
		return nil
	}
	after := r.resolve(next)
	if err := crossCheck(before, &after, written, r.m); err != nil {
		return err
	}

	at := r.now().UTC().Format(time.RFC3339Nano)
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("poolcfg: begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	for _, s := range specs {
		k := s.Key
		if !written[k] {
			continue
		}
		oldV, newV := optional(r.stored, k), optional(next, k)
		if newV == nil {
			_, err = tx.Exec(`DELETE FROM resource_settings WHERE key = ?`, k)
		} else {
			_, err = tx.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES (?, ?, ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, k, *newV, at)
		}
		if err != nil {
			return fmt.Errorf("poolcfg: write %s: %w", k, err)
		}
		if _, err := tx.Exec(`INSERT INTO resource_settings_log
			(key, old_value, new_value, old_effective, new_effective, origin, changed_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			k, oldV, newV, before.value(k).Effective, after.value(k).Effective, origin, at); err != nil {
			return fmt.Errorf("poolcfg: log %s: %w", k, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("poolcfg: commit: %w", err)
	}
	r.stored = next
	r.snap.Store(&after)
	return nil
}

func optional(m map[string]string, k string) *string {
	if v, ok := m[k]; ok {
		return &v
	}
	return nil
}

// DefaultLogLimit is Log's row count for limit <= 0.
const DefaultLogLimit = 100

// Log returns the newest limit changes, newest first.
func (r *Resolver) Log(limit int) ([]Change, error) {
	if limit <= 0 {
		limit = DefaultLogLimit
	}
	rows, err := r.db.Query(`SELECT id, key, old_value, new_value, old_effective, new_effective, origin, changed_at
		FROM resource_settings_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("poolcfg: read change log: %w", err)
	}
	defer rows.Close()
	var out []Change
	for rows.Next() {
		var (
			c        Change
			old, nw  sql.NullString
			atString string
		)
		if err := rows.Scan(&c.ID, &c.Key, &old, &nw, &c.OldEffective, &c.NewEffective, &c.Origin, &atString); err != nil {
			return nil, fmt.Errorf("poolcfg: scan change log: %w", err)
		}
		if old.Valid {
			c.OldValue = &old.String
		}
		if nw.Valid {
			c.NewValue = &nw.String
		}
		c.ChangedAt, _ = time.Parse(time.RFC3339Nano, atString)
		out = append(out, c)
	}
	return out, rows.Err()
}
