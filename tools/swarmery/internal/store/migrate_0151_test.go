package store

import (
	"strings"
	"testing"
)

// Migration 0151 — the two per-phase lookups GET /api/epics ran as full table
// scans (daemon-cpu-under-load phase 2). The Plans page polls the endpoint every
// 5 s while a phase run is live, and each statement below runs once PER PHASE
// of every plan (431 phases on the live store), so a SCAN here is a scan × 431
// on every poll: together they held ≈ 45 % of the daemon's sqlite samples in
// the N = 8 loadsim profile.
//
// Pinned on the consequence (the plan), not the DDL.

// The resource-grant read behind phaseResources: runcore.(*Ledger).ByKeyLatest
// with a kind (internal/runcore/ledger.go).
const ledgerByKeyKindLatest = `SELECT id, slot_key, session_uuid, kind, workers, mem_mb,
	budget_workers, budget_mem_mb, cmd_timeout_s, requested_workers, requested_mem_mb,
	share_source, counts_cap, admitted_at
	FROM session_reservations WHERE slot_key = 'phaserun:1' AND kind = 'phase' ORDER BY id DESC LIMIT 1`

// The latest review / test-first decision of a phase: the correlated subqueries
// phasegate.ReviewDecisionSQL and phasegate.TDDDecisionSQL put in epicPhases'
// main SELECT (one per phase row).
const latestReviewDecision = `SELECT d.decision_id FROM phase_decisions d
	 WHERE d.phase_id = 7 AND d.source = 'review'
	 ORDER BY d.seq DESC LIMIT 1`

const latestTDDDecision = `SELECT d.decision_id FROM phase_decisions d
	 WHERE d.phase_id = 7 AND d.source = 'stop' AND d.guard_json LIKE '%"tdd":true%'
	 ORDER BY d.seq DESC LIMIT 1`

func TestMigrate0151IndexesThePerPhaseEpicsLookups(t *testing.T) {
	db := openRaw(t)
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 151`).Scan(&name); err != nil {
		t.Fatalf("migration 151 not recorded: %v", err)
	}
	if name != "0151_epics_per_phase_indexes.sql" {
		t.Errorf("migration 151 name: want 0151_epics_per_phase_indexes.sql, got %s", name)
	}

	cases := []struct {
		name, q, table, alias string
	}{
		{"ledger ByKeyLatest(kind)", ledgerByKeyKindLatest, "session_reservations", "session_reservations"},
		{"latest review decision", latestReviewDecision, "phase_decisions", "d"},
		{"latest tdd decision", latestTDDDecision, "phase_decisions", "d"},
	}
	for _, c := range cases {
		plan := queryPlan(t, db, c.q)
		if strings.Contains(plan, "SCAN "+c.alias) || !strings.Contains(plan, "USING") {
			t.Errorf("%s: %s is scanned, want an index SEARCH — plan:\n%s", c.name, c.table, plan)
		}
		// The ORDER BY … LIMIT 1 must come off the index too: a temp b-tree
		// would sort every matching row to keep one.
		if strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s: sorts in a temp b-tree, want the index order — plan:\n%s", c.name, plan)
		}
	}
}
