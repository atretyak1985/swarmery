package api

import (
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// GET /api/resource-pool lists the sessions the pool does NOT govern
// (shared-resource-pool Phase 9, D-1 three-engines-inherit): each with its
// budget, its source and — when the watchdog has sampled it — what it uses.
// Nothing about them is counted against the pool: sessions, reserved and used
// stay the holders' alone.
func TestResourcePoolStatusUnpooled(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	slots := attachPoolSlots(t)
	sampled := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	AttachWatchdog(fakeTreeStats{"u-verify": {Procs: 3, Workers: 1, RSSBytes: 700 << 20, SampledAt: sampled}})
	t.Cleanup(func() { AttachWatchdog(nil) })

	phase := reserveKind(t, slots, runcore.SlotKey("phaserun", 21), "u-phase", poolcfg.KindPhase, nil)

	unpooled := func(kind, key, uuid string) runcore.Grant {
		req := poolSettings.Effective().Request(kind, nil)
		req.Key, req.UUID = key, uuid
		return runcore.UnpooledGrant(req)
	}
	verifyG := unpooled(poolcfg.KindVerify, "verify:task:7", "u-verify")
	untrackV := slots.TrackUnpooled(verifyG)
	defer untrackV()
	untrackP := slots.TrackUnpooled(unpooled(poolcfg.KindPlanning, "planning:3", "u-plan"))
	defer untrackP()
	untrackR := slots.TrackUnpooled(unpooled(poolcfg.KindDefault, "routines:R-abc", ""))

	got, raw := getPoolStatus(t, srv, session)
	t.Logf("GET /api/resource-pool → %s", raw)

	// Counted: the phase alone.
	if got.Sessions.Reserved != 1 || got.Workers.Reserved != phase.Share.Workers || got.Memory.Reserved != phase.Share.MemMB {
		t.Errorf("reserved = %d sessions / %d workers / %d MB, want only the phase's %+v",
			got.Sessions.Reserved, got.Workers.Reserved, got.Memory.Reserved, phase.Share)
	}
	if got.Workers.Used != 0 || got.Memory.Used != 0 {
		t.Errorf("used = %d workers / %d MB, want 0 — an unpooled sample is not the pool's use", got.Workers.Used, got.Memory.Used)
	}
	if len(got.Holders) != 1 || got.Holders[0].Key != "phaserun:21" {
		t.Errorf("holders = %+v, want only the phase", got.Holders)
	}

	// Listed: the three unpooled sessions, sorted by key.
	if len(got.Unpooled) != 3 {
		t.Fatalf("unpooled = %+v, want 3", got.Unpooled)
	}
	keys := []string{got.Unpooled[0].Key, got.Unpooled[1].Key, got.Unpooled[2].Key}
	if strings.Join(keys, ",") != "planning:3,routines:R-abc,verify:task:7" {
		t.Errorf("unpooled order = %v", keys)
	}
	v := got.Unpooled[2]
	if v.Kind != poolcfg.KindVerify || v.UUID != "u-verify" || v.Source != "unpooled:verify" ||
		v.BudgetWorkers != verifyG.BudgetWorkers || v.BudgetMemMB != verifyG.BudgetMemMB || v.Since == "" {
		t.Errorf("verify entry = %+v, want its kind, uuid, source and budget %d/%d", v, verifyG.BudgetWorkers, verifyG.BudgetMemMB)
	}
	if v.Actual == nil || *v.Actual != (poolActualDTO{Procs: 3, Workers: 1, RSSMB: 700, SampledAt: "2026-12-04T09:00:00Z"}) {
		t.Errorf("verify entry actual = %+v, want the watchdog's sample", v.Actual)
	}
	if r := got.Unpooled[1]; r.UUID != "" || r.Actual != nil || r.Kind != poolcfg.KindDefault {
		t.Errorf("routine entry = %+v, want kind default, no uuid and no sample", r)
	}
	for _, k := range []string{`"unpooled":[`, `"budgetWorkers"`, `"source":"unpooled:planning"`} {
		if !strings.Contains(raw, k) {
			t.Errorf("body lacks %s", k)
		}
	}

	// Gone once untracked; an empty list is [], never null.
	untrackR()
	untrackP()
	untrackV()
	_, raw = getPoolStatus(t, srv, session)
	if !strings.Contains(raw, `"unpooled":[]`) {
		t.Errorf("body after every unpooled session ended lacks \"unpooled\":[]: %s", raw)
	}
}
