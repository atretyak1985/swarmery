package api

import "time"

// procTreeDTO is sessionDTO.ProcTree: the process-tree watchdog's latest
// sample of a running session's tree (internal/procbudget), with the budgets
// it is judged by. Additive and optional — the key is omitted on a session
// that is not running, or that the watchdog has no sample for.
//
// WorkerBudget and MemBudgetBytes are 0 when that rule is off. Enforced is
// false for an interactive session without SWARMERY_WATCHDOG_INTERACTIVE=1:
// its budgets are the defaults it WOULD be held to, shown for comparison, and
// nothing is ever stopped in it.
type procTreeDTO struct {
	Procs          int    `json:"procs"`
	Workers        int    `json:"workers"`
	RSSBytes       int64  `json:"rssBytes"`
	SampledAt      string `json:"sampledAt"`
	WorkerBudget   int    `json:"workerBudget"`
	MemBudgetBytes int64  `json:"memBudgetBytes"`
	Enforced       bool   `json:"enforced"`
}

// procTreeRunning are the session statuses whose process tree is worth
// showing — the same set the watchdog samples (cmd/swarmery liveSessions). A
// stat for any other status is stale by definition and is dropped.
var procTreeRunning = map[string]bool{"active": true, "idle": true, "awaiting_reply": true}

// sessionProcTree reads the watchdog's latest sample for one session; nil
// when no watchdog is attached, the session is not running, or the watchdog
// has not sampled it.
func sessionProcTree(sessionUUID, status string) *procTreeDTO {
	src := watchdogStats
	if src == nil || !procTreeRunning[status] {
		return nil
	}
	st, ok := src.Stats(sessionUUID)
	if !ok {
		return nil
	}
	return &procTreeDTO{
		Procs:          st.Procs,
		Workers:        st.Workers,
		RSSBytes:       st.RSSBytes,
		SampledAt:      st.SampledAt.UTC().Format(time.RFC3339),
		WorkerBudget:   max(st.Budgets.Workers, 0),
		MemBudgetBytes: int64(max(st.Budgets.MemMB, 0)) << 20,
		Enforced:       st.Enforced,
	}
}
