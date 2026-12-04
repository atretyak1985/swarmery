package runcore_test

// End-to-end admission through the settings resolver and the pool
// (shared-resource-pool Phase 13, SC-24). An external test package: poolcfg
// imports runcore, so runcore's own package cannot import it back.
//
// phaserun's TestPool_CompatibilityDefaultAdmitsFourRefusesTheFifth proves the
// default cell (SWARMERY_MAX_RUNS unset = 4, 16 CPUs / 48 GB) through a real
// engine; this file proves the rest of the grid at the pool seam the engines
// share.

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// SC-24: with an empty resource_settings table and only SWARMERY_MAX_RUNS in
// the daemon's env, the pool admits exactly sessions.max runs, refuses the next
// on the session cap, and every grant — whatever its kind — carries the landed
// test-worker-budget numbers and injects the same env the landed resolution
// would.
func TestPoolIntegration_NoSettingsMatchesLandedBudget(t *testing.T) {
	machines := []poolcfg.Machine{
		{NumCPU: 4, RAMMB: 8 * 1024},
		{NumCPU: 16, RAMMB: 48 * 1024},
	}
	for _, m := range machines {
		for _, runs := range []int{1, 4, 8} {
			t.Run(fmt.Sprintf("%dc-%dGB-runs%d", m.NumCPU, m.RAMMB/1024, runs), func(t *testing.T) {
				env := map[string]string{runcore.MaxRunsEnv: strconv.Itoa(runs)}
				getenv := func(k string) string { return env[k] }

				db, err := store.Open(t.TempDir() + "/pool.db")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { db.Close() })
				var stored int
				if err := db.QueryRow(`SELECT COUNT(*) FROM resource_settings`).Scan(&stored); err != nil || stored != 0 {
					t.Fatalf("resource_settings rows = %d (%v), want an empty table", stored, err)
				}
				res, err := poolcfg.New(db, m, getenv)
				if err != nil {
					t.Fatal(err)
				}
				slots := runcore.NewSlots(runcore.DefaultMaxRuns)
				slots.SetLimits(func() runcore.Limits { return res.Effective().Limits() })

				wantW, wOff := runcore.TestWorkerBudget(m.NumCPU, runs, "")
				wantM, mOff := runcore.SessionMemBudgetMB(m.RAMMB, runs, "")
				wantT, tOff := runcore.CmdTimeout("")
				if wOff || mOff || tOff {
					t.Fatalf("landed budget is off: workers %v mem %v timeout %v", wOff, mOff, tOff)
				}
				landed := runcore.ResolveSessionBudget(getenv, m.NumCPU, runs, m.RAMMB)
				landedEnv := sortedEnv(landed.Env(nil, ""))

				snap := res.Effective()
				for i := range runs {
					kind := poolcfg.Kinds[i%len(poolcfg.Kinds)]
					req := snap.Request(kind, nil)
					req.Key, req.UUID = runcore.SlotKey("phaserun", int64(i)), fmt.Sprintf("uuid-%d", i)
					g, _, err := slots.Reserve(req)
					if err != nil {
						t.Fatalf("run %d (%s) refused: %v", i+1, kind, err)
					}
					if g.BudgetWorkers != wantW || g.BudgetMemMB != wantM || g.CmdTimeout != wantT {
						t.Errorf("run %d (%s) budget = %d / %d MB / %s, want the landed %d / %d MB / %s",
							i+1, kind, g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout, wantW, wantM, wantT)
					}
					if got := sortedEnv(runcore.GrantSessionBudget(g).Env(nil, "")); !slices.Equal(got, landedEnv) {
						t.Errorf("run %d (%s) injects %v, the landed resolution injects %v", i+1, kind, got, landedEnv)
					}
				}

				over := snap.Request(poolcfg.KindPhase, nil)
				over.Key, over.UUID = runcore.SlotKey("phaserun", int64(runs)), "uuid-over"
				_, _, err = slots.Reserve(over)
				var ns *runcore.NoSlotError
				if !errors.As(err, &ns) {
					t.Fatalf("run %d: err = %v, want a NoSlotError", runs+1, err)
				}
				if ns.Resource != runcore.ResourceSessions || ns.Limit != runs || ns.Reserved != runs {
					t.Errorf("run %d refusal = %s %d/%d, want sessions %d/%d", runs+1, ns.Resource, ns.Reserved, ns.Limit, runs, runs)
				}
				if u := slots.Usage(); u.Sessions != runs || u.Workers > u.Limits.Workers || u.MemMB > u.Limits.MemMB {
					t.Errorf("usage %+v: want %d sessions within the worker and memory limits", u, runs)
				}
			})
		}
	}
}

// sortedEnv is env in a stable order, so two compositions compare by content.
func sortedEnv(env []string) []string {
	out := slices.Clone(env)
	slices.Sort(out)
	return out
}
