package api

// GET /api/resource-pool (shared-resource-pool plan, Phase 7): the pool's
// state — the limits, what is reserved and actually used, who holds it and the
// recent refusals — for the dashboard only (requireDashboardSession). It answers
// 503 until the daemon attaches the run pool (AttachRunSlots).

import (
	"fmt"
	"net/http"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// ── GET /api/resource-pool: the pool's state ──

// poolSlots is the daemon's run pool (runcore.Slots); nil ⇒ GET
// /api/resource-pool answers 503.
var poolSlots *runcore.Slots

// AttachRunSlots wires the daemon's one run pool into the api layer.
func AttachRunSlots(s *runcore.Slots) { poolSlots = s }

type poolLimitsDTO struct {
	MaxSessions int  `json:"maxSessions"`
	Workers     int  `json:"workers"`
	MemMB       int  `json:"memMb"`
	WorkersOff  bool `json:"workersOff"`
	MemOff      bool `json:"memOff"`
}

type poolSessionsDTO struct {
	Limit    int `json:"limit"`
	Reserved int `json:"reserved"`
	Free     int `json:"free"`
}

// poolResourceDTO is one pool resource: Used is what the holders' process
// trees actually hold at their last watchdog sample (0 without a watchdog).
type poolResourceDTO struct {
	Limit    int `json:"limit"`
	Reserved int `json:"reserved"`
	Used     int `json:"used"`
	Free     int `json:"free"`
}

type poolActualDTO struct {
	Procs     int    `json:"procs"`
	Workers   int    `json:"workers"`
	RSSMB     int    `json:"rssMb"`
	SampledAt string `json:"sampledAt"`
}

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
	// Actual is the session's last process-tree sample; nil when the watchdog
	// has none (no watchdog, no uuid yet, or not sampled yet).
	Actual *poolActualDTO `json:"actual"`
}

type poolRefusalDTO struct {
	At        string `json:"at"`
	Key       string `json:"key"`
	Kind      string `json:"kind"`
	Resource  string `json:"resource"`
	Free      int    `json:"free"`
	Requested int    `json:"requested"`
}

type poolStatusDTO struct {
	Limits   poolLimitsDTO   `json:"limits"`
	Sessions poolSessionsDTO `json:"sessions"`
	Workers  poolResourceDTO `json:"workers"`
	Memory   poolResourceDTO `json:"memory"`
	// OverReserved: a reserved sum is above its limit — after a lowered limit or
	// an adoption at restart. New admissions are refused until it fits again.
	OverReserved bool             `json:"overReserved"`
	Holders      []poolHolderDTO  `json:"holders"`
	Refusals     []poolRefusalDTO `json:"refusals"`
	Warnings     []string         `json:"warnings"`
}

// poolStatus builds the payload from one pool snapshot, the watchdog's samples
// (nil-safe) and the settings resolver (nil when none is attached).
func poolStatus(u runcore.Usage, stats TreeStatser, settings *poolcfg.Resolver) poolStatusDTO {
	lim := u.Limits
	free := func(limit, reserved int) int { return max(0, limit-reserved) }
	out := poolStatusDTO{
		Limits: poolLimitsDTO{MaxSessions: lim.MaxSessions, Workers: lim.Workers, MemMB: lim.MemMB,
			WorkersOff: lim.WorkersOff, MemOff: lim.MemOff},
		Sessions: poolSessionsDTO{Limit: lim.MaxSessions, Reserved: u.Sessions, Free: free(lim.MaxSessions, u.Sessions)},
		Workers:  poolResourceDTO{Limit: lim.Workers, Reserved: u.Workers, Free: free(lim.Workers, u.Workers)},
		Memory:   poolResourceDTO{Limit: lim.MemMB, Reserved: u.MemMB, Free: free(lim.MemMB, u.MemMB)},
		Holders:  make([]poolHolderDTO, 0, len(u.Holders)),
		Refusals: make([]poolRefusalDTO, 0, len(u.Refusals)),
		Warnings: []string{},
	}
	out.OverReserved = u.Sessions > lim.MaxSessions ||
		(!lim.WorkersOff && u.Workers > lim.Workers) ||
		(!lim.MemOff && u.MemMB > lim.MemMB)
	for i, h := range u.Holders {
		d := poolHolderDTO{Key: h.Key, Engine: h.Engine, ID: h.ID, UUID: h.UUID, Kind: h.Kind,
			Workers: h.Workers, MemMB: h.MemMB, Since: h.Since.UTC().Format(time.RFC3339)}
		if i < len(u.Grants) && u.Grants[i].Key == h.Key {
			g := u.Grants[i]
			d.BudgetWorkers, d.BudgetMemMB, d.Requested, d.Source = g.BudgetWorkers, g.BudgetMemMB, g.Requested, g.Source
		}
		if stats != nil && h.UUID != "" {
			if st, ok := stats.Stats(h.UUID); ok {
				rss := int(st.RSSBytes >> 20)
				d.Actual = &poolActualDTO{Procs: st.Procs, Workers: st.Workers, RSSMB: rss,
					SampledAt: st.SampledAt.UTC().Format(time.RFC3339)}
				out.Workers.Used += st.Workers
				out.Memory.Used += rss
			}
		}
		out.Holders = append(out.Holders, d)
	}
	for _, r := range u.Refusals {
		out.Refusals = append(out.Refusals, poolRefusalDTO{At: r.At.UTC().Format(time.RFC3339), Key: r.Key,
			Kind: r.Kind, Resource: r.Resource, Free: r.Free, Requested: r.Requested})
	}
	if out.OverReserved {
		out.Warnings = append(out.Warnings, fmt.Sprintf(
			"the pool is over-reserved (sessions %d/%d, workers %d/%d, memory %d/%d MB) after a lowered limit or a restart: new runs are refused until enough sessions exit",
			u.Sessions, lim.MaxSessions, u.Workers, lim.Workers, u.MemMB, lim.MemMB))
	}
	if settings != nil {
		snap := settings.Effective()
		out.Warnings = append(out.Warnings, snap.Warnings...)
		for _, kind := range poolcfg.Kinds {
			p := snap.Share(kind)
			if !lim.WorkersOff && p.Workers > lim.Workers {
				out.Warnings = append(out.Warnings, fmt.Sprintf(
					"profile %s reserves %d workers, more than the pool's %d: every %s run is refused", kind, p.Workers, lim.Workers, kind))
			}
			if !lim.MemOff && p.MemMB > lim.MemMB {
				out.Warnings = append(out.Warnings, fmt.Sprintf(
					"profile %s reserves %d MB, more than the pool's %d MB: every %s run is refused", kind, p.MemMB, lim.MemMB, kind))
			}
		}
	}
	return out
}

// GET /api/resource-pool → 200 the pool's state (poolStatusDTO); 503 until the
// run pool is attached. Dashboard session only (requireDashboardSession).
func (h *Handler) getResourcePool(w http.ResponseWriter, _ *http.Request) {
	slots := poolSlots
	if slots == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "run pool not attached")
		return
	}
	writeJSONStatus(w, http.StatusOK, poolStatus(slots.Usage(), watchdogStats, poolSettings))
}
