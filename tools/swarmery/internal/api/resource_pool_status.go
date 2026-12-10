package api

// GET /api/resource-pool (shared-resource-pool plan, Phase 7): the run pool at
// one instant — the limits in force, what is reserved against each resource and
// what the sessions holding it actually use, who holds what, and what was
// recently turned away. The operator's answer to "why is nothing starting?".
//
// Behind requireDashboardSession like every /api/resource-pool route (README
// A-9): an agent session holding `swarmery api` must not read how the machine
// is shared out.
//
// Kept apart from resource_pool.go on purpose: those handlers only read and
// write the settings store, and their file is pinned to import no engine. This
// one reads the pool (runcore.Slots) and the watchdog's samples.

import (
	"net/http"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// runSlots is the daemon's one run pool, attached at start (nil ⇒ the status
// route answers 503).
var runSlots *runcore.Slots

// AttachRunSlots wires the daemon's run pool into the api layer.
func AttachRunSlots(s *runcore.Slots) { runSlots = s }

type poolLimitsDTO struct {
	MaxSessions int  `json:"maxSessions"`
	Workers     int  `json:"workers"`
	MemMB       int  `json:"memMb"`
	WorkersOff  bool `json:"workersOff"`
	MemOff      bool `json:"memOff"`
}

// poolSessionsDTO is the session cap: sessions have no measured "used".
type poolSessionsDTO struct {
	Limit    int `json:"limit"`
	Reserved int `json:"reserved"`
	Free     int `json:"free"`
}

// poolResourceDTO is one countable resource: workers, or memory in MB. Used is
// the sum of the holders' latest watchdog samples (0 when none is sampled).
type poolResourceDTO struct {
	Limit    int `json:"limit"`
	Reserved int `json:"reserved"`
	Used     int `json:"used"`
	Free     int `json:"free"`
}

// poolActualDTO is a holder's latest process-tree sample (internal/procbudget).
type poolActualDTO struct {
	Procs     int    `json:"procs"`
	Workers   int    `json:"workers"`
	RSSMB     int    `json:"rssMb"`
	SampledAt string `json:"sampledAt"`
}

// poolHolderDTO is one reservation: its share (workers, memMb), the budget its
// session was told, what it asked for when that differs (requested, from a phase
// document), where the share came from, and — when the watchdog has sampled the
// session — what its process tree actually uses (actual; null otherwise).
type poolHolderDTO struct {
	Key           string         `json:"key"`
	Engine        string         `json:"engine"`
	ID            int64          `json:"id"`
	UUID          string         `json:"uuid"`
	Kind          string         `json:"kind"`
	Workers       int            `json:"workers"`
	MemMB         int            `json:"memMb"`
	BudgetWorkers int            `json:"budgetWorkers"`
	BudgetMemMB   int            `json:"budgetMemMb"`
	Requested     *runcore.Share `json:"requested"`
	Source        string         `json:"source"`
	Since         string         `json:"since"`
	Actual        *poolActualDTO `json:"actual"`
}

// poolUnpooledDTO is one daemon-spawned session the pool does NOT govern (D-1,
// three-engines-inherit): a board task's verifier, a planner, a routine's
// ai-prompt step, a plan branch review. It reserves nothing and is never
// refused by the pool; it is listed so the operator sees every session the
// daemon runs and the budget each was told. actual is its latest watchdog
// sample (null when none — a routine session has no uuid to sample by); it is
// NOT added to workers.used / memory.used, which sum the holders only.
type poolUnpooledDTO struct {
	Key           string         `json:"key"`
	Kind          string         `json:"kind"`
	UUID          string         `json:"uuid"`
	BudgetWorkers int            `json:"budgetWorkers"`
	BudgetMemMB   int            `json:"budgetMemMb"`
	Source        string         `json:"source"`
	Since         string         `json:"since"`
	Actual        *poolActualDTO `json:"actual"`
}

// poolLeaseDTO is one active heavy-command lease (Phase 4, heavy-command-lease).
type poolLeaseDTO struct {
	ID          string `json:"id"`
	PID         int    `json:"pid"`
	SessionUUID string `json:"sessionUuid"`
	Workers     int    `json:"workers"`
	Since       string `json:"since"`
}

// poolLeaseQueueDTO is one blocked `swarmery lease acquire` call, in the FIFO
// order it will be granted.
type poolLeaseQueueDTO struct {
	Want        int    `json:"want"`
	Min         int    `json:"min"`
	PID         int    `json:"pid"`
	SessionUUID string `json:"sessionUuid"`
	Since       string `json:"since"`
}

type poolRefusalDTO struct {
	At        string `json:"at"`
	Key       string `json:"key"`
	Kind      string `json:"kind"`
	Resource  string `json:"resource"`
	Free      int    `json:"free"`
	Requested int    `json:"requested"`
	// Detail is the pressure hook's own reason ("machine busy (load
	// 41/24)"), carried verbatim; empty for a sessions/workers/memory
	// refusal, whose Free/Requested numbers already say everything.
	Detail string `json:"detail,omitempty"`
}

type resourcePoolDTO struct {
	Limits   poolLimitsDTO   `json:"limits"`
	Sessions poolSessionsDTO `json:"sessions"`
	Workers  poolResourceDTO `json:"workers"`
	Memory   poolResourceDTO `json:"memory"`
	// OverReserved: a reserved sum is above its limit — after a lowered limit or
	// an adoption over a full pool. Nothing is cancelled; new admissions are
	// refused until enough runs finish.
	OverReserved bool             `json:"overReserved"`
	Holders      []poolHolderDTO  `json:"holders"`
	Refusals     []poolRefusalDTO `json:"refusals"`
	Warnings     []string         `json:"warnings"`
	// Unpooled: sessions outside the pool, with their budgets (see
	// poolUnpooledDTO). Always a list, [] when none.
	Unpooled []poolUnpooledDTO `json:"unpooled"`
	// Leases / LeaseQueue (Phase 4, heavy-command-lease): the heavy-command
	// lease pool's active grants and its FIFO wait queue. Both are always a
	// list, [] when the lease pool is detached or empty — detached is not an
	// error here, unlike the lease routes themselves (503): this status
	// endpoint has plenty else to report.
	Leases     []poolLeaseDTO      `json:"leases"`
	LeaseQueue []poolLeaseQueueDTO `json:"leaseQueue"`
}

// GET /api/resource-pool → 200 resourcePoolDTO; 503 until the daemon attaches
// its run pool.
func (h *Handler) getResourcePool(w http.ResponseWriter, _ *http.Request) {
	slots := runSlots
	if slots == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "resource pool not attached")
		return
	}
	writeJSONStatus(w, http.StatusOK, resourcePoolStatus(slots))
}

// resourcePoolStatus snapshots slots, joins each holder's grant and its latest
// watchdog sample, and adds the settings' warnings.
func resourcePoolStatus(slots *runcore.Slots) resourcePoolDTO {
	u := slots.Usage()
	lim := u.Limits
	out := resourcePoolDTO{
		Limits: poolLimitsDTO{MaxSessions: lim.MaxSessions, Workers: lim.Workers, MemMB: lim.MemMB,
			WorkersOff: lim.WorkersOff, MemOff: lim.MemOff},
		Sessions: poolSessionsDTO{Limit: lim.MaxSessions, Reserved: u.Sessions, Free: max(0, lim.MaxSessions-u.Sessions)},
		Workers:  poolResourceDTO{Limit: lim.Workers, Reserved: u.Workers, Free: max(0, lim.Workers-u.Workers)},
		Memory:   poolResourceDTO{Limit: lim.MemMB, Reserved: u.MemMB, Free: max(0, lim.MemMB-u.MemMB)},
		OverReserved: u.Sessions > lim.MaxSessions ||
			(!lim.WorkersOff && u.Workers > lim.Workers) ||
			(!lim.MemOff && u.MemMB > lim.MemMB),
		Holders:    make([]poolHolderDTO, 0, len(u.Holders)),
		Refusals:   make([]poolRefusalDTO, 0, len(u.Refusals)),
		Warnings:   []string{},
		Unpooled:   make([]poolUnpooledDTO, 0, len(u.Unpooled)),
		Leases:     []poolLeaseDTO{},
		LeaseQueue: []poolLeaseQueueDTO{},
	}
	if runLeases != nil {
		active, queued := runLeases.Snapshot()
		for _, g := range active {
			out.Leases = append(out.Leases, poolLeaseDTO{
				ID: g.ID, PID: g.PID, SessionUUID: g.SessionUUID, Workers: g.Workers,
				Since: g.At.UTC().Format(time.RFC3339),
			})
		}
		for _, q := range queued {
			out.LeaseQueue = append(out.LeaseQueue, poolLeaseQueueDTO{
				Want: q.Want, Min: q.Min, PID: q.PID, SessionUUID: q.SessionUUID,
				Since: q.Since.UTC().Format(time.RFC3339),
			})
		}
	}
	for _, hi := range u.Holders {
		h := poolHolderDTO{
			Key: hi.Key, Engine: hi.Engine, ID: hi.ID, UUID: hi.UUID, Kind: hi.Kind,
			Workers: hi.Workers, MemMB: hi.MemMB, Since: hi.Since.UTC().Format(time.RFC3339),
		}
		// The grant carries what SlotInfo does not. A holder released between the
		// two reads keeps its snapshot fields and reports no budget.
		if g, ok := slots.GrantOf(hi.Key); ok {
			h.BudgetWorkers, h.BudgetMemMB = g.BudgetWorkers, g.BudgetMemMB
			h.Requested, h.Source = g.Requested, g.Source
		}
		if a := holderActual(hi.UUID); a != nil {
			h.Actual = a
			out.Workers.Used += a.Workers
			out.Memory.Used += a.RSSMB
		}
		out.Holders = append(out.Holders, h)
	}
	for _, g := range u.Unpooled {
		out.Unpooled = append(out.Unpooled, poolUnpooledDTO{
			Key: g.Key, Kind: g.Kind, UUID: g.UUID,
			BudgetWorkers: g.BudgetWorkers, BudgetMemMB: g.BudgetMemMB, Source: g.Source,
			Since: g.AdmittedAt.UTC().Format(time.RFC3339), Actual: holderActual(g.UUID),
		})
	}
	for _, r := range u.Refusals {
		out.Refusals = append(out.Refusals, poolRefusalDTO{At: r.At.UTC().Format(time.RFC3339), Key: r.Key,
			Kind: r.Kind, Resource: r.Resource, Free: r.Free, Requested: r.Requested, Detail: r.Detail})
	}
	if res := poolSettings; res != nil {
		out.Warnings = append(out.Warnings, res.Effective().Warnings...)
	}
	return out
}

// holderActual is the watchdog's latest sample of one session's tree; nil when
// no watchdog is attached, the holder has no uuid yet, or nothing is sampled.
func holderActual(uuid string) *poolActualDTO {
	src := watchdogStats
	if src == nil || uuid == "" {
		return nil
	}
	st, ok := src.Stats(uuid)
	if !ok {
		return nil
	}
	return &poolActualDTO{
		Procs: st.Procs, Workers: st.Workers, RSSMB: int(st.RSSBytes >> 20),
		SampledAt: st.SampledAt.UTC().Format(time.RFC3339),
	}
}
