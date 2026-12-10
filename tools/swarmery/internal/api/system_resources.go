package api

// GET /api/system/resources (phase-2-host-metrics-api): how much of the
// machine Swarmery itself uses right now, and how much is free — host-wide
// CPU/memory/swap/disk, Swarmery's own share broken into the daemon, every
// tracked session and their totals, Swarmery's on-disk footprint, the run
// pool's limits, everything else on the host (top 5 by CPU%), and a rolling
// hour of history. Read-only monitoring, behind requireDashboardSession like
// every /api/resource-pool route (README A-9): an agent session holding
// `swarmery api` must not read how loaded the host is. Command lines never
// appear on the wire — hoststat.Group reports basenames only.

import (
	"net/http"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/hoststat"
)

// HostSampler is the hoststat sampler as the API reads it.
type HostSampler interface {
	Latest() (hoststat.Snapshot, bool)
	History() []hoststat.Snapshot
	Grouped() (hoststat.Grouped, time.Time, bool)
}

// hostSampler is the daemon's hoststat sampler; nil until attached, which the
// route answers with 503.
var hostSampler HostSampler

// hostStorage reports Swarmery's own DB/WAL and worktrees disk use; nil is a
// null "storage" key.
type HostStorage interface {
	Storage() hoststat.Storage
}

var hostStorage HostStorage

// AttachHostSampler wires the daemon's host-metrics sampler into the api
// layer. AttachHostStorage wires its storage sizer (both nil in tests that
// never call them).
func AttachHostSampler(s HostSampler) { hostSampler = s }
func AttachHostStorage(s HostStorage) { hostStorage = s }

type loadDTO [3]float64

type ramDTO struct {
	TotalMB int `json:"totalMb"`
	AvailMB int `json:"availMb"`
	UsedMB  int `json:"usedMb"`
}

type swapDTO struct {
	UsedMB  int `json:"usedMb"`
	TotalMB int `json:"totalMb"`
}

type diskDTO struct {
	FreeMB  int `json:"freeMb"`
	TotalMB int `json:"totalMb"`
}

type hostDTO struct {
	NumCPU     int     `json:"numCpu"`
	Load       loadDTO `json:"load"`
	CPUBusyPct float64 `json:"cpuBusyPct"`
	RAM        ramDTO  `json:"ram"`
	Swap       swapDTO `json:"swap"`
	Disk       diskDTO `json:"disk"`
}

type daemonUsageDTO struct {
	CPUPct float64 `json:"cpuPct"`
	RSSMB  int     `json:"rssMb"`
}

type sessionUsageDTO struct {
	UUID    string  `json:"uuid"`
	Kind    string  `json:"kind"`
	CPUPct  float64 `json:"cpuPct"`
	RSSMB   int     `json:"rssMb"`
	Procs   int     `json:"procs"`
	Workers int     `json:"workers"`
}

type totalsDTO struct {
	CPUPct float64 `json:"cpuPct"`
	RSSMB  int     `json:"rssMb"`
}

type storageDTO struct {
	DBMB               int    `json:"dbMb"`
	WALMB              int    `json:"walMb"`
	WorktreesMB        int    `json:"worktreesMb"`
	WorktreesSampledAt string `json:"worktreesSampledAt"`
}

type swarmeryDTO struct {
	Daemon   daemonUsageDTO    `json:"daemon"`
	Sessions []sessionUsageDTO `json:"sessions"`
	Totals   totalsDTO         `json:"totals"`
	Storage  *storageDTO       `json:"storage"`
	Pool     *resourcePoolDTO  `json:"pool"`
}

type otherGroupDTO struct {
	Name   string  `json:"name"`
	Count  int     `json:"count"`
	CPUPct float64 `json:"cpuPct"`
	RSSMB  int     `json:"rssMb"`
}

type historyPointDTO struct {
	At             string  `json:"at"`
	Load1          float64 `json:"load1"`
	CPUBusyPct     float64 `json:"cpuBusyPct"`
	RAMAvailMB     int     `json:"ramAvailMb"`
	SwarmeryCPUPct float64 `json:"swarmeryCpuPct"`
	SwarmeryRSSMB  int     `json:"swarmeryRssMb"`
}

type systemResourcesDTO struct {
	Host     hostDTO           `json:"host"`
	Swarmery swarmeryDTO       `json:"swarmery"`
	Other    []otherGroupDTO   `json:"other"`
	History  []historyPointDTO `json:"history"`
}

// sessionKindOf resolves one session uuid's kind from the run pool's holders,
// when the pool is attached; "" otherwise (a session the pool does not
// govern, or no pool attached).
func sessionKindOf(uuid string) string {
	slots := runSlots
	if slots == nil || uuid == "" {
		return ""
	}
	for _, h := range slots.Usage().Holders {
		if h.UUID == uuid {
			return h.Kind
		}
	}
	for _, g := range slots.Usage().Unpooled {
		if g.UUID == uuid {
			return g.Kind
		}
	}
	return ""
}

// getSystemResources answers GET /api/system/resources: 503 until the host
// sampler is attached (cmd/swarmery wires it next to the watchdog's own
// start).
func (h *Handler) getSystemResources(w http.ResponseWriter, _ *http.Request) {
	sampler := hostSampler
	if sampler == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "host metrics sampler not attached")
		return
	}
	snap, ok := sampler.Latest()
	if !ok {
		writeClientErr(w, http.StatusServiceUnavailable, "host metrics not sampled yet")
		return
	}

	out := systemResourcesDTO{
		Host: hostDTO{
			NumCPU:     snap.NumCPU,
			Load:       loadDTO{snap.Load1, snap.Load5, snap.Load15},
			CPUBusyPct: snap.CPUBusyPct,
			RAM:        ramDTO{TotalMB: snap.RAMTotalMB, AvailMB: snap.RAMAvailMB, UsedMB: snap.RAMUsedMB},
			Swap:       swapDTO{UsedMB: snap.SwapUsedMB, TotalMB: snap.SwapTotalMB},
			Disk:       diskDTO{FreeMB: snap.DiskFreeMB, TotalMB: snap.DiskTotalMB},
		},
		Other:   []otherGroupDTO{},
		History: []historyPointDTO{},
	}

	if g, _, ok := sampler.Grouped(); ok {
		out.Swarmery.Daemon = daemonUsageDTO{CPUPct: g.Daemon.CPUPct, RSSMB: g.Daemon.RSSMB}
		out.Swarmery.Sessions = make([]sessionUsageDTO, 0, len(g.Sessions))
		for _, su := range g.Sessions {
			out.Swarmery.Sessions = append(out.Swarmery.Sessions, sessionUsageDTO{
				UUID: su.UUID, Kind: sessionKindOf(su.UUID), CPUPct: su.CPUPct, RSSMB: su.RSSMB,
				Procs: su.Procs, Workers: su.Workers,
			})
		}
		out.Swarmery.Totals = totalsDTO{CPUPct: g.TotalCPUPct, RSSMB: g.TotalRSSMB}
		for _, og := range g.Other {
			out.Other = append(out.Other, otherGroupDTO{Name: og.Name, Count: og.Count, CPUPct: og.CPUPct, RSSMB: og.RSSMB})
		}
	} else {
		out.Swarmery.Sessions = []sessionUsageDTO{}
	}

	if hostStorage != nil {
		st := hostStorage.Storage()
		sampledAt := ""
		if !st.WorktreesSampledAt.IsZero() {
			sampledAt = st.WorktreesSampledAt.UTC().Format(time.RFC3339)
		}
		out.Swarmery.Storage = &storageDTO{DBMB: st.DBMB, WALMB: st.WALMB, WorktreesMB: st.WorktreesMB, WorktreesSampledAt: sampledAt}
	}

	if runSlots != nil {
		pool := resourcePoolStatus(runSlots)
		out.Swarmery.Pool = &pool
	}

	for _, p := range sampler.History() {
		out.History = append(out.History, historyPointDTO{
			At: p.At.UTC().Format(time.RFC3339), Load1: p.Load1, CPUBusyPct: p.CPUBusyPct,
			RAMAvailMB: p.RAMAvailMB, SwarmeryCPUPct: p.SwarmeryCPUPct, SwarmeryRSSMB: p.SwarmeryRSSMB,
		})
	}

	writeJSONStatus(w, http.StatusOK, out)
}
