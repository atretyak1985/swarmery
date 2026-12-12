package runcore

// The resource pool — Slots counting more than sessions.
//
// Slots began as a count of runs: four may be in flight, the fifth is refused.
// A run is not only a process, though: it is a tree of test workers and a block
// of memory, and two runs that each fit the session cap can still exhaust the
// machine together. So an admission now asks for a SHARE of three resources —
// one session (when it counts against the cap), some test workers, some
// megabytes — and is admitted only when every enforced limit still has room.
//
// Three rules carry the whole design:
//
//   - The limits are read FRESH at every admission, through the function
//     SetLimits installs, so an operator can move them while runs are in flight.
//     A lowered limit never touches what is already held: nothing is cancelled,
//     nothing is evicted; admissions are refused until the held sum fits again.
//   - The sums are DERIVED, never stored. Each admission walks the active map
//     under the one mutex — the map is a handful of entries, and a sum computed
//     from the live grants cannot drift the way a running counter can after a
//     double release or a release that lost a race with a re-acquire.
//   - A refusal leaves no state behind except one line in the refusal ring, the
//     operator's answer to "why is nothing starting?".
//
// Nothing in this file reads the environment, and the database only through the
// Ledger the daemon hands it (SetLedger): the daemon owns where limits come from
// and where reservations are written down; the pool only enforces and records.

import (
	"context"
	"fmt"
	"log"
	"sort"
	"time"
)

// Resource names, as NoSlotError.Resource and Refusal.Resource carry them — the
// one word that tells an operator WHICH limit is short.
const (
	ResourceSessions = "sessions"
	ResourceWorkers  = "workers"
	ResourceMemory   = "memory"
	// ResourcePressure is the machine-health gate's refusal (SetPressure): the
	// host is too busy right now. It carries no Limit — Detail says why.
	ResourcePressure = "pressure"
)

// KindDefault is the kind TryAcquire and Adopt record: a caller that has not yet
// learned to ask for a typed share.
const KindDefault = "default"

// Grant sources: where a grant's share came from.
const (
	// SourceDefault — TryAcquire: the share is the limits' DefaultShare.
	SourceDefault = "default"
	// SourceAdoptedDefault — Adopt: a run this process did not admit and has no
	// open ledger row for (admitted by a daemon older than the ledger, or a pool
	// without one), tracked with the current default share because the one it was
	// admitted with is not known here. A run WITH a row keeps its recorded source.
	SourceAdoptedDefault = "adopted-default"
)

// RefusalRingSize is how many refusals Usage reports — the recent past, in
// memory only. A ring, not a log: the question it answers is "what has been
// turned away lately", and a daemon restart forgetting it is fine.
const RefusalRingSize = 20

// Share is what one run holds of the countable resources besides its session.
type Share struct {
	Workers int `json:"workers"` // test-worker processes
	MemMB   int `json:"memMb"`   // resident memory, MB
}

// clamped zeroes negative fields. A negative share would SUBTRACT from a sum and
// let a later admission past a limit it does not fit; refusing it outright would
// turn a caller's arithmetic slip into a stuck queue, so it is read as "none".
func (sh Share) clamped() Share {
	return Share{Workers: max(0, sh.Workers), MemMB: max(0, sh.MemMB)}
}

// Limits is the pool's capacity, as one admission sees it.
type Limits struct {
	MaxSessions int `json:"maxSessions"` // grants with CountsCap
	Workers     int `json:"workers"`     // sum of Share.Workers over every grant
	MemMB       int `json:"memMb"`       // sum of Share.MemMB over every grant
	// WorkersOff / MemOff switch that check off entirely: the share is still
	// recorded (Usage keeps reporting it), it just never refuses.
	WorkersOff bool `json:"workersOff"`
	MemOff     bool `json:"memOff"`
	// DefaultShare is what TryAcquire and Adopt reserve on a caller's behalf.
	DefaultShare Share `json:"defaultShare"`
}

// normalised clamps negatives to zero, so a bad limits source can make the pool
// stricter but never arithmetic-confused. MaxSessions 0 is honoured as "admit no
// run that counts against the cap".
func (l Limits) normalised() Limits {
	l.MaxSessions = max(0, l.MaxSessions)
	l.Workers = max(0, l.Workers)
	l.MemMB = max(0, l.MemMB)
	l.DefaultShare = l.DefaultShare.clamped()
	return l
}

// Request is one admission. Key is the single-flight key (SlotKey), UUID the
// run's session uuid ("" until known — see BindUUID), Kind what sort of run it
// is. CountsCap is false for a run that must not take a session from the cap
// (it still draws workers and memory). The Budget*/CmdTimeout/Requested/Source
// fields are carried into the Grant untouched: the pool records them, the caller
// that spawns the run applies them.
type Request struct {
	Key, UUID, Kind string
	Share           Share
	CountsCap       bool
	BudgetWorkers   int
	BudgetMemMB     int
	CmdTimeout      time.Duration
	Requested       *Share // the share asked for before any clamping by the caller; nil = same as Share
	Source          string
	Cancel          context.CancelFunc
}

// Grant is an admitted Request without its Cancel hook, plus when it was
// admitted and its ledger row (0 when the pool has no ledger).
type Grant struct {
	Key           string        `json:"key"`
	UUID          string        `json:"uuid"`
	Kind          string        `json:"kind"`
	Share         Share         `json:"share"`
	CountsCap     bool          `json:"countsCap"`
	BudgetWorkers int           `json:"budgetWorkers"`
	BudgetMemMB   int           `json:"budgetMemMb"`
	CmdTimeout    time.Duration `json:"cmdTimeout"`
	Requested     *Share        `json:"requested,omitempty"`
	Source        string        `json:"source"`
	AdmittedAt    time.Time     `json:"admittedAt"`
	LedgerID      int64         `json:"ledgerId"`
}

// grantFrom turns an admitted request into its grant. Requested is copied so a
// caller mutating its own *Share cannot rewrite what the pool recorded.
func grantFrom(req Request, at time.Time) Grant {
	return Grant{
		Key: req.Key, UUID: req.UUID, Kind: req.Kind, Share: req.Share,
		CountsCap: req.CountsCap, BudgetWorkers: req.BudgetWorkers, BudgetMemMB: req.BudgetMemMB,
		CmdTimeout: req.CmdTimeout, Requested: copyShare(req.Requested), Source: req.Source,
		AdmittedAt: at,
	}
}

// clone is the grant as handed OUT of the pool: same values, its own Requested.
func (g Grant) clone() Grant {
	g.Requested = copyShare(g.Requested)
	return g
}

func copyShare(p *Share) *Share {
	if p == nil {
		return nil
	}
	c := *p
	return &c
}

// Refusal is one admission turned away for a short resource.
type Refusal struct {
	At        time.Time `json:"at"`
	Key       string    `json:"key"`
	Kind      string    `json:"kind"`
	Resource  string    `json:"resource"`
	Free      int       `json:"free"`
	Requested int       `json:"requested"`
	// Detail is a human-readable reason, carried verbatim from the pressure
	// hook ("machine busy (load 41/24)"). Empty for sessions/workers/memory
	// refusals, whose Free/Requested numbers already say everything.
	Detail string `json:"detail,omitempty"`
}

// Usage is the pool at one instant: the limits in force, what is reserved
// against each, who holds it, and what was recently refused.
type Usage struct {
	Limits   Limits     `json:"limits"`
	Sessions int        `json:"sessions"` // grants with CountsCap
	Workers  int        `json:"workers"`
	MemMB    int        `json:"memMb"`
	Holders  []SlotInfo `json:"holders"`  // sorted by key
	Refusals []Refusal  `json:"refusals"` // newest first, at most RefusalRingSize
	// Unpooled are the sessions running OUTSIDE the pool (TrackUnpooled): each
	// with the budget it was told and nothing reserved. Never part of the sums
	// above. Sorted by key, then admission time.
	Unpooled []Grant `json:"unpooled"`
}

// Grant sources for grants the pool never admitted.
const (
	// SourceDerivedPrefix + the parent's key: Grant.Derive — a stage running
	// inside its parent's reservation.
	SourceDerivedPrefix = "derived:"
	// SourceUnpooledPrefix + the kind: UnpooledGrant — a session that stays
	// outside the pool (README D-1, three-engines-inherit).
	SourceUnpooledPrefix = "unpooled:"
)

// Derive is the grant of a stage that runs while g — its parent — still holds
// its reservation: a phase's review or verify stage inside the phase's slot.
//
// The child reserves nothing (zero share, not counted against the cap) and is
// never registered with the pool: the parent's reservation already accounts for
// the machine the stage uses, because the parent's own process has exited by
// the time its stages run and the slot stays held until they finish.
//
// Its budget is, per resource, the smaller of the parent's budget and profile —
// the kind's own enforced budget (a Request's BudgetWorkers/BudgetMemMB). A 0
// on either side is "this rule is off" (GrantSessionBudget), i.e. unbounded, so
// it never wins the comparison: the result is 0 only when both are off. The
// command timeout is the parent's. Source is "derived:<parent key>".
func (g Grant) Derive(kind, uuid string, profile Share) Grant {
	return Grant{
		Key:           g.Key,
		UUID:          uuid,
		Kind:          kind,
		BudgetWorkers: smallerBudget(g.BudgetWorkers, profile.Workers),
		BudgetMemMB:   smallerBudget(g.BudgetMemMB, profile.MemMB),
		CmdTimeout:    g.CmdTimeout,
		Source:        SourceDerivedPrefix + g.Key,
		AdmittedAt:    time.Now(),
	}
}

// smallerBudget is the tighter of two budgets where <= 0 means "off" (no bound).
func smallerBudget(a, b int) int {
	switch {
	case a <= 0:
		return max(0, b)
	case b <= 0:
		return a
	default:
		return min(a, b)
	}
}

// UnpooledGrant is the grant of a session that stays OUTSIDE the pool: the
// request's budget — what the session is told and the watchdog enforces — and
// no reservation (zero share, not counted against the cap). Source is
// "unpooled:<kind>". It is built, never admitted: nothing here can refuse it,
// and only TrackUnpooled makes it visible in Usage.
func UnpooledGrant(req Request) Grant {
	kind := req.Kind
	if kind == "" {
		kind = KindDefault
	}
	return Grant{
		Key: req.Key, UUID: req.UUID, Kind: kind,
		BudgetWorkers: max(0, req.BudgetWorkers), BudgetMemMB: max(0, req.BudgetMemMB),
		CmdTimeout: max(0, req.CmdTimeout), Requested: copyShare(req.Requested),
		Source: SourceUnpooledPrefix + kind, AdmittedAt: time.Now(),
	}
}

// TrackUnpooled lists g among the sessions running outside the pool until the
// returned untrack is called — Usage().Unpooled and GET /api/resource-pool show
// it there, with its budget. It reserves nothing and refuses nothing: it is
// bookkeeping only, so an operator can see every daemon-spawned session the
// pool does NOT govern. untrack is idempotent; two entries may share a key.
func (s *Slots) TrackUnpooled(g Grant) (untrack func()) {
	g = g.clone()
	g.Share, g.CountsCap = Share{}, false
	if g.AdmittedAt.IsZero() {
		g.AdmittedAt = time.Now()
	}
	s.mu.Lock()
	if s.unpooled == nil {
		s.unpooled = make(map[uint64]Grant)
	}
	s.unpooledSeq++
	id := s.unpooledSeq
	s.unpooled[id] = g
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.unpooled, id)
		s.mu.Unlock()
	}
}

// unpooledLocked is the unpooled list as a copy the caller may keep, sorted by
// key, then admission time, then insertion order.
func (s *Slots) unpooledLocked() []Grant {
	ids := make([]uint64, 0, len(s.unpooled))
	for id := range s.unpooled {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := s.unpooled[ids[i]], s.unpooled[ids[j]]
		if a.Key != b.Key {
			return a.Key < b.Key
		}
		if !a.AdmittedAt.Equal(b.AdmittedAt) {
			return a.AdmittedAt.Before(b.AdmittedAt)
		}
		return ids[i] < ids[j]
	})
	out := make([]Grant, 0, len(ids))
	for _, id := range ids {
		out = append(out, s.unpooled[id].clone())
	}
	return out
}

// SetLimits installs the pool's limits source. fn is called UNDER the pool
// mutex, exactly once per admission (Reserve, TryAcquire, CanAdmit, Adopt) and
// once per Usage/Max, so it must be cheap and must not call back into this
// Slots (that would deadlock): read a snapshot, do not compute one. A nil fn
// restores the limits NewSlots started with.
func (s *Slots) SetLimits(fn func() Limits) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limitsFn = fn
}

// Reserve is the one admission. It never blocks and never queues: the answer is
// immediate — a grant and its release, ErrBusy when the key is already held, or
// a *NoSlotError naming the first short resource, checked in this order:
// sessions (only when req.CountsCap), workers (unless WorkersOff), memory
// (unless MemOff). A refusal records nothing but a line in the refusal ring.
//
// The release is idempotent and generation-safe: calling it twice, or after the
// key was re-acquired by a later run, frees nothing that is not its own.
//
// With a ledger set (SetLedger) the admission is written down once it is held in
// memory, OUTSIDE the mutex; an admission that could not be written down is
// released again and refused with that error — it leaves nothing behind.
func (s *Slots) Reserve(req Request) (Grant, func(), error) {
	s.mu.Lock()
	sl, err := s.reserveLocked(req, s.limitsLocked())
	led := s.ledger
	s.mu.Unlock()
	if err != nil {
		return Grant{}, nil, err
	}
	return s.commit(led, sl)
}

// CanAdmit answers whether Reserve(req) would succeed right now, recording
// nothing — not even a refusal. Advisory by nature: a pre-check for a caller
// that scans candidates; the Reserve that follows is the race-free authority.
func (s *Slots) CanAdmit(req Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.active[req.Key]; busy {
		return false
	}
	req.Share = req.Share.clamped()
	_, short := s.shortLocked(req, s.limitsLocked())
	return !short
}

// GrantOf returns the grant held under key.
func (s *Slots) GrantOf(key string) (Grant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, ok := s.active[key]
	if !ok {
		return Grant{}, false
	}
	return sl.grant.clone(), true
}

// BindUUID records the session uuid of the run holding key — for a caller that
// must claim its slot before the uuid exists. Reports whether key was held.
//
// With a ledger the uuid is written to the grant's row too, outside the mutex. A
// failure there is logged, never returned: the restart rebuild keys on the slot
// key, never on the uuid.
func (s *Slots) BindUUID(key, uuid string) bool {
	s.mu.Lock()
	sl, ok := s.active[key]
	if !ok {
		s.mu.Unlock()
		return false
	}
	sl.grant.UUID = uuid
	id, led := sl.grant.LedgerID, s.ledger
	s.mu.Unlock()
	if led != nil && id != 0 {
		if err := led.BindUUID(id, uuid); err != nil {
			log.Printf("warning: runcore: pool: bind uuid %s: %v", key, err)
		}
	}
	return true
}

// SetPressure installs the admission's machine-health gate (phase-5
// pressure-gate): fn is called once per admission that counts against the
// session cap (req.CountsCap), under the pool mutex — same contract as
// SetLimits — and must be cheap and must not call back into this Slots.
//
// fn answers whether the machine has room for one more session right now;
// reason is the human-readable refusal ("machine busy (load 41/24)"), shown
// verbatim on the refusal (Refusal.Detail, NoSlotError.Detail); free and want
// are its evidence numbers (e.g. available RAM vs the floor), 0 when the
// refusal is about load rather than memory. A nil fn (the default) means no
// pressure gate at all, so a pool nobody wires one into behaves exactly as it
// did before this existed. Failing open on a stale or missing host sample,
// and the admit-again hysteresis at the load boundary, are fn's own job
// (NewPressureGate) — the pool only asks the question and acts on the
// answer.
func (s *Slots) SetPressure(fn func() (ok bool, reason string, free, want int)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pressure = fn
}

// SetLedger installs the durable reservation ledger. Set it once, at start-up,
// before any engine admits or adopts: from then on every grant is written down at
// admission and closed at release, and Adopt rebuilds a survivor from its open
// row. A pool without a ledger (every unit test that never calls this) records
// nothing and behaves exactly as before.
func (s *Slots) SetLedger(l *Ledger) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ledger = l
}

// SweepLedger closes every open ledger row whose key is not held in memory, with
// reason ReleaseRestartSweep, and returns how many it closed. Call it ONCE, after
// the LAST engine's start-up adoption: a row nobody adopted by then recorded a
// session that died while the daemon was down. Called earlier it still never
// closes a held row — it would close a survivor's row before its engine adopted
// it, which costs that survivor its recorded share. Without a ledger it does
// nothing.
func (s *Slots) SweepLedger() (int64, error) {
	s.mu.Lock()
	led := s.ledger
	keys := make([]string, 0, len(s.active))
	for k := range s.active {
		keys = append(keys, k)
	}
	s.mu.Unlock()
	if led == nil {
		return 0, nil
	}
	return led.CloseAllExcept(keys, ReleaseRestartSweep)
}

// commit is an admission's durable half, run OUTSIDE the mutex once sl is held in
// memory: it writes the ledger row or — when that fails — frees sl and refuses the
// admission. Without a ledger it only hands out the grant and its release.
func (s *Slots) commit(led *Ledger, sl *slot) (Grant, func(), error) {
	key := sl.grant.Key
	release := func() { s.releaseSlot(key, sl) }
	s.mu.Lock()
	g := sl.grant.clone()
	s.mu.Unlock()
	if led == nil {
		return g, release, nil
	}
	if err := s.record(led, sl, &g); err != nil {
		release()
		return Grant{}, nil, fmt.Errorf("runcore: pool: admission of %s refused, reservation not recorded: %w", key, err)
	}
	return g, release, nil
}

// record writes g (sl's grant) as an open ledger row and attaches its id to sl.
// The row is written outside the mutex, so the run may have moved on meanwhile:
// if sl was released while the row was being written, nobody else will ever close
// that row, so it is closed here; a uuid bound meanwhile is written through.
func (s *Slots) record(led *Ledger, sl *slot, g *Grant) error {
	if err := led.Open(g); err != nil {
		return err
	}
	key := g.Key
	s.mu.Lock()
	held := s.active[key] == sl
	if held {
		sl.grant.LedgerID = g.LedgerID
	}
	uuid := sl.grant.UUID
	s.mu.Unlock()
	switch {
	case !held:
		s.closeRow(led, key, g.LedgerID)
	case uuid != g.UUID:
		if err := led.BindUUID(g.LedgerID, uuid); err != nil {
			log.Printf("warning: runcore: pool: bind uuid %s: %v", key, err)
		}
		g.UUID = uuid
	}
	return nil
}

// closeRow closes a released grant's ledger row. A failure is logged, never
// returned: the session is gone either way, and the next start-up sweep closes
// the row.
func (s *Slots) closeRow(led *Ledger, key string, id int64) {
	if led == nil || id == 0 {
		return
	}
	if err := led.Close(id, ReleaseExit); err != nil {
		log.Printf("warning: runcore: pool: release %s: %v (the next start-up sweep closes it)", key, err)
	}
}

// Usage snapshots the pool. The sums are recomputed from the live grants, so
// they always equal what Holders adds up to.
func (s *Slots) Usage() Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := s.sumsLocked()
	return Usage{
		Limits:   s.limitsLocked(),
		Sessions: sum.sessions,
		Workers:  sum.workers,
		MemMB:    sum.memMB,
		Holders:  s.snapshotLocked(),
		Refusals: s.refusalsLocked(),
		Unpooled: s.unpooledLocked(),
	}
}

// limitsLocked is the one read of the limits per call site — never cached, so a
// change is seen by the very next admission.
func (s *Slots) limitsLocked() Limits {
	lim := s.base
	if s.limitsFn != nil {
		lim = s.limitsFn()
	}
	return lim.normalised()
}

// reserveLocked is an admission's in-memory half, against lim, the limits read
// once for this admission. The caller commits the returned slot after unlocking.
func (s *Slots) reserveLocked(req Request, lim Limits) (*slot, error) {
	if _, busy := s.active[req.Key]; busy {
		return nil, ErrBusy
	}
	req.Share = req.Share.clamped()
	// The pressure gate only governs admissions that count against the
	// session cap: a derived or unpooled grant reserves nothing extra on the
	// machine, so it has nothing to refuse.
	if req.CountsCap && s.pressure != nil {
		if ok, reason, free, want := s.pressure(); !ok {
			e := &NoSlotError{
				Max: lim.MaxSessions, Holders: s.snapshotLocked(),
				Resource: ResourcePressure, Free: free, Requested: want, Detail: reason,
			}
			s.recordRefusalLocked(Refusal{
				At: time.Now(), Key: req.Key, Kind: req.Kind,
				Resource: e.Resource, Free: e.Free, Requested: e.Requested, Detail: reason,
			})
			return nil, e
		}
	}
	if sh, short := s.shortLocked(req, lim); short {
		e := &NoSlotError{
			Max:       lim.MaxSessions,
			Holders:   s.snapshotLocked(),
			Resource:  sh.resource,
			Limit:     sh.limit,
			Reserved:  sh.reserved,
			Free:      max(0, sh.limit-sh.reserved),
			Requested: sh.requested,
		}
		s.recordRefusalLocked(Refusal{
			At: time.Now(), Key: req.Key, Kind: req.Kind,
			Resource: e.Resource, Free: e.Free, Requested: e.Requested,
		})
		return nil, e
	}
	return s.insertLocked(req), nil
}

// poolSums are the reserved totals, derived from the live grants.
type poolSums struct{ sessions, workers, memMB int }

func (s *Slots) sumsLocked() poolSums {
	var sum poolSums
	for _, sl := range s.active {
		if sl.grant.CountsCap {
			sum.sessions++
		}
		sum.workers += sl.grant.Share.Workers
		sum.memMB += sl.grant.Share.MemMB
	}
	return sum
}

// shortfall is the first resource req does not fit in.
type shortfall struct {
	resource                   string
	limit, reserved, requested int
}

// shortLocked checks req (share already clamped) against lim in the contract's
// order and reports the FIRST short resource. "Fits" means the sum after this
// admission stays within the limit — written as requested > limit − reserved so
// a huge request cannot overflow into a pass, and so an over-subscribed sum
// (an adoption, a lowered limit) refuses even a zero-share request.
func (s *Slots) shortLocked(req Request, lim Limits) (shortfall, bool) {
	sum := s.sumsLocked()
	switch {
	case req.CountsCap && sum.sessions >= lim.MaxSessions:
		return shortfall{ResourceSessions, lim.MaxSessions, sum.sessions, 1}, true
	case !lim.WorkersOff && req.Share.Workers > lim.Workers-sum.workers:
		return shortfall{ResourceWorkers, lim.Workers, sum.workers, req.Share.Workers}, true
	case !lim.MemOff && req.Share.MemMB > lim.MemMB-sum.memMB:
		return shortfall{ResourceMemory, lim.MemMB, sum.memMB, req.Share.MemMB}, true
	}
	return shortfall{}, false
}

// recordRefusalLocked appends to the ring, dropping the oldest past
// RefusalRingSize. Stored oldest-first; refusalsLocked reverses on the way out.
func (s *Slots) recordRefusalLocked(r Refusal) {
	if len(s.refusals) == RefusalRingSize {
		copy(s.refusals, s.refusals[1:])
		s.refusals = s.refusals[:RefusalRingSize-1]
	}
	s.refusals = append(s.refusals, r)
}

// refusalsLocked is the ring newest-first, as a copy the caller may keep.
func (s *Slots) refusalsLocked() []Refusal {
	out := make([]Refusal, len(s.refusals))
	for i, r := range s.refusals {
		out[len(out)-1-i] = r
	}
	return out
}
