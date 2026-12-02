package runcore

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// The pool counts three things at admission: the number of pooled sessions, test
// workers and memory. A session asks for a Share of the two resources; the cap
// is a separate, independent limit (SC-2). Nothing here reads the environment or
// the database — the limits come from the function SetLimits installs.

// Resource names, as a refusal reports them and the API serialises them.
const (
	ResourceSessions = "sessions"
	ResourceWorkers  = "workers"
	ResourceMemory   = "memory"
)

// KindDefault is the kind TryAcquire and Adopt record: the one share every
// session took before kinds existed.
const KindDefault = "default"

// Grant sources: where a grant's share came from.
const (
	// SourceDefault is TryAcquire's grant — the current Limits.DefaultShare.
	SourceDefault = "default"
	// SourceAdoptedDefault is Adopt's grant until the reservation ledger
	// (Phase 5) replaces it with the share the run was really admitted with.
	SourceAdoptedDefault = "adopted-default"
)

// refusalRingSize is how many refusals Usage keeps, newest first.
const refusalRingSize = 20

// Share is what one session reserves from the pool.
type Share struct {
	Workers int `json:"workers"`
	MemMB   int `json:"memMb"`
}

// Limits is the pool as read at one admission. Workers/MemMB are the pool sizes;
// an Off flag skips that resource's check entirely (the reservation is still
// recorded). DefaultShare is what TryAcquire and Adopt reserve.
//
// Limits are taken literally: bounds are the settings layer's job, not the
// pool's. A MaxSessions of 0 admits no capped session.
type Limits struct {
	MaxSessions  int   `json:"maxSessions"`
	Workers      int   `json:"workers"`
	MemMB        int   `json:"memMb"`
	WorkersOff   bool  `json:"workersOff"`
	MemOff       bool  `json:"memOff"`
	DefaultShare Share `json:"defaultShare"`
}

// Request is one admission. CountsCap says whether the session counts against
// MaxSessions. The Budget* fields and CmdTimeout are the ENFORCED budget the
// session gets (A-5: it may differ from the reserved Share); Requested is what a
// phase document asked for, nil when it asked for nothing. Cancel is the run's
// abort hook, nil when the engine has none.
type Request struct {
	Key           string
	UUID          string
	Kind          string
	Share         Share
	CountsCap     bool
	BudgetWorkers int
	BudgetMemMB   int
	CmdTimeout    time.Duration
	Requested     *Share
	Source        string
	Cancel        context.CancelFunc
}

// Grant is a recorded admission: the Request minus its Cancel hook, plus when it
// was admitted and its ledger row (zero until Phase 5 records one).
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

// Refusal is one refused admission, kept in memory for the dashboard (A-6).
type Refusal struct {
	At        time.Time `json:"at"`
	Key       string    `json:"key"`
	Kind      string    `json:"kind"`
	Resource  string    `json:"resource"`
	Free      int       `json:"free"`
	Requested int       `json:"requested"`
}

// Usage is the pool at one instant: the limits read for it, the reserved sums,
// who holds what, and the recent refusals (newest first).
type Usage struct {
	Limits   Limits     `json:"limits"`
	Sessions int        `json:"sessions"`
	Workers  int        `json:"workers"`
	MemMB    int        `json:"memMb"`
	Holders  []SlotInfo `json:"holders"`
	Refusals []Refusal  `json:"refusals"`
}

// SetLimits installs the live limits. fn is called UNDER THE POOL MUTEX at every
// admission (Reserve, CanAdmit, TryAcquire, Adopt), every Usage() and every Max(),
// exactly once per call — so it must be cheap and must never call back into the
// pool (a snapshot read, not a database query). A nil fn restores the limits
// NewSlots built.
//
// A lowered limit changes nothing for held reservations: no cancel is invoked and
// no entry is removed; admissions are refused until the sums fit again. A raised
// limit is seen by the very next admission.
func (s *Slots) SetLimits(fn func() Limits) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limits = fn
}

// Reserve is the one admission. It never blocks or queues (A-6). Checks, in
// order: a duplicate key → ErrBusy; sessions (only when req.CountsCap); workers
// (skipped when WorkersOff); memory (skipped when MemOff). The first short
// resource is reported as a *NoSlotError; a refusal records nothing but the
// refusal ring.
//
// The returned release is idempotent and generation-safe: it frees this grant
// only while the key still holds it.
func (s *Slots) Reserve(req Request) (Grant, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reserveLocked(req, s.limitsLocked())
}

// CanAdmit reports whether Reserve(req) would succeed right now, recording
// nothing — not even a refusal. Advisory only: Reserve is the race-free
// authority.
func (s *Slots) CanAdmit(req Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.active[req.Key]; busy {
		return false
	}
	return s.shortLocked(normalize(req), s.limitsLocked()) == nil
}

// GrantOf returns the grant held under key.
func (s *Slots) GrantOf(key string) (Grant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, ok := s.active[key]
	if !ok {
		return Grant{}, false
	}
	return copyGrant(sl.grant), true
}

// BindUUID records the session uuid of the run holding key, for engines that
// admit before the uuid is known. It reports whether key was held.
func (s *Slots) BindUUID(key, uuid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, ok := s.active[key]
	if !ok {
		return false
	}
	sl.info.UUID = uuid
	sl.grant.UUID = uuid
	return true
}

// Usage snapshots the pool: the limits as read now, the sums over live grants,
// the holders sorted by key, and the refusal ring newest first.
func (s *Slots) Usage() Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := s.sumLocked()
	refusals := make([]Refusal, len(s.refusals))
	copy(refusals, s.refusals)
	return Usage{
		Limits:   s.limitsLocked(),
		Sessions: sum.sessions,
		Workers:  sum.workers,
		MemMB:    sum.memMB,
		Holders:  s.snapshotLocked(),
		Refusals: refusals,
	}
}

// limitsLocked reads the live limits once. Callers hold s.mu.
func (s *Slots) limitsLocked() Limits {
	if s.limits != nil {
		return s.limits()
	}
	return s.base
}

// reserveLocked is Reserve against limits already read for this admission.
func (s *Slots) reserveLocked(req Request, lim Limits) (Grant, func(), error) {
	if _, busy := s.active[req.Key]; busy {
		return Grant{}, nil, ErrBusy
	}
	req = normalize(req)
	if short := s.shortLocked(req, lim); short != nil {
		s.recordRefusalLocked(Refusal{
			At:        time.Now(),
			Key:       req.Key,
			Kind:      req.Kind,
			Resource:  short.Resource,
			Free:      short.Free,
			Requested: short.Requested,
		})
		return Grant{}, nil, short
	}
	g, release := s.insertLocked(req)
	return g, release, nil
}

// reserved is the sum over live grants, derived by walking the active map: a
// derived sum cannot drift the way a running counter can.
type reserved struct {
	sessions, workers, memMB int
}

func (s *Slots) sumLocked() reserved {
	var r reserved
	for _, sl := range s.active {
		if sl.grant.CountsCap {
			r.sessions++
		}
		r.workers += sl.grant.Share.Workers
		r.memMB += sl.grant.Share.MemMB
	}
	return r
}

// shortLocked returns the first resource req does not fit into, or nil.
func (s *Slots) shortLocked(req Request, lim Limits) *NoSlotError {
	sum := s.sumLocked()
	refuse := func(resource string, limit, held, requested int) *NoSlotError {
		return &NoSlotError{
			Max:       lim.MaxSessions,
			Holders:   holdersFor(resource, s.snapshotLocked()),
			Resource:  resource,
			Limit:     limit,
			Reserved:  held,
			Free:      max(0, limit-held),
			Requested: requested,
		}
	}
	if req.CountsCap && sum.sessions+1 > lim.MaxSessions {
		return refuse(ResourceSessions, lim.MaxSessions, sum.sessions, 1)
	}
	// Compared as "requested > limit − held", never "held + requested > limit": the
	// sum form wraps on an oversized share and would admit it (over-grant).
	if !lim.WorkersOff && req.Share.Workers > lim.Workers-sum.workers {
		return refuse(ResourceWorkers, lim.Workers, sum.workers, req.Share.Workers)
	}
	if !lim.MemOff && req.Share.MemMB > lim.MemMB-sum.memMB {
		return refuse(ResourceMemory, lim.MemMB, sum.memMB, req.Share.MemMB)
	}
	return nil
}

// recordRefusalLocked prepends r to the ring, keeping the newest refusalRingSize.
func (s *Slots) recordRefusalLocked(r Refusal) {
	n := min(len(s.refusals)+1, refusalRingSize)
	ring := make([]Refusal, n)
	ring[0] = r
	copy(ring[1:], s.refusals)
	s.refusals = ring
}

// maxShare caps one share of any resource. Far above any real machine, and low
// enough that the sum over every live grant cannot overflow int, so a share that
// skipped the limit check (Off flag, Adopt) can never wrap the sum negative.
const maxShare = 1 << 30

// normalize clamps shares into [0, maxShare] — a negative share would shrink a
// sum and let a later admission past the limit, an oversized one could wrap it —
// and fills an empty kind.
func normalize(req Request) Request {
	req.Share.Workers = min(max(0, req.Share.Workers), maxShare)
	req.Share.MemMB = min(max(0, req.Share.MemMB), maxShare)
	if req.Kind == "" {
		req.Kind = KindDefault
	}
	return req
}

// copyGrant detaches the Requested pointer so a caller can never mutate a held
// grant.
func copyGrant(g Grant) Grant {
	if g.Requested != nil {
		r := *g.Requested
		g.Requested = &r
	}
	return g
}

// holderList renders holders for an error message: keys for the session cap,
// key=amount for a resource, so the refusal names who holds the rest.
func holderList(resource string, holders []SlotInfo) string {
	names := make([]string, 0, len(holders))
	for _, h := range holders {
		switch resource {
		case ResourceWorkers:
			names = append(names, fmt.Sprintf("%s=%d", h.Key, h.Workers))
		case ResourceMemory:
			names = append(names, fmt.Sprintf("%s=%dMB", h.Key, h.MemMB))
		default:
			names = append(names, h.Key)
		}
	}
	return strings.Join(names, ", ")
}

// holdersFor narrows a refusal's holder list to the sessions that actually hold
// the short resource: cap-counted sessions for a sessions refusal, sessions with a
// non-zero share of it for workers or memory (SC-17 names who holds the rest).
func holdersFor(resource string, all []SlotInfo) []SlotInfo {
	out := make([]SlotInfo, 0, len(all))
	for _, h := range all {
		switch resource {
		case ResourceSessions:
			if !h.CountsCap {
				continue
			}
		case ResourceWorkers:
			if h.Workers == 0 {
				continue
			}
		case ResourceMemory:
			if h.MemMB == 0 {
				continue
			}
		}
		out = append(out, h)
	}
	return out
}
