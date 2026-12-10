package poolcfg_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// SC-25 (shared-resource-pool Phase 13): each landed daemon env variable keeps
// its meaning end to end. A row sets one variable, resolves the settings with
// nothing stored, admits a phase run through the pool and checks three things:
// the key's Value says source env, the grant's session is told the expected
// value in its env, and the watchdog enforces the same number.
//
// TestPrecedencePerKey and TestOffForms already pin the Value.Source half for
// these keys; the env the child receives and the watchdog's rule are what this
// table adds.
func TestEnvCompat_EachVariableReachesTheSession(t *testing.T) {
	rows := []struct {
		name, env, raw string
		key, effective string
		check          func(t *testing.T, snap poolcfg.Snapshot, g runcore.Grant, child []string)
	}{
		{
			name: "max runs 3", env: "SWARMERY_MAX_RUNS", raw: "3",
			key: poolcfg.KeySessionsMax, effective: "3",
			check: func(t *testing.T, snap poolcfg.Snapshot, _ runcore.Grant, _ []string) {
				if got := snap.Limits().MaxSessions; got != 3 {
					t.Errorf("Limits().MaxSessions = %d, want 3", got)
				}
				admitUntilRefused(t, snap, 3)
			},
		},
		{
			name: "test workers 2", env: "SWARMERY_TEST_WORKERS", raw: "2",
			key: poolcfg.ProfileWorkersKey(poolcfg.KindDefault), effective: "2",
			check: func(t *testing.T, _ poolcfg.Snapshot, g runcore.Grant, child []string) {
				wantEnv(t, child, "SWARMERY_TEST_WORKERS", "2")
				if gf := envValue(child, "GOFLAGS"); !strings.Contains(gf, "-p=2") {
					t.Errorf("GOFLAGS = %q, want -p=2", gf)
				}
				// default is lease-managed (Phase 4, heavy-command-lease): the pool
				// reserves 0 workers for it at admission, while the watchdog still
				// enforces the full 2 it was told.
				if g.Share.Workers != 0 || runcore.GrantSessionBudget(g).Budgets().Workers != 2 {
					t.Errorf("share %d / watchdog %d workers, want 0 / 2", g.Share.Workers, runcore.GrantSessionBudget(g).Budgets().Workers)
				}
			},
		},
		{
			name: "test workers off", env: "SWARMERY_TEST_WORKERS", raw: "off",
			key: poolcfg.ProfileWorkersKey(poolcfg.KindDefault), effective: "off",
			check: func(t *testing.T, snap poolcfg.Snapshot, g runcore.Grant, child []string) {
				if !snap.WorkersOff || !snap.Limits().WorkersOff {
					t.Errorf("WorkersOff = %v, Limits().WorkersOff = %v, want both on", snap.WorkersOff, snap.Limits().WorkersOff)
				}
				// No worker budget is injected: the hook reads "off" instead of a
				// number, and neither go's -p nor the CPU cap is set.
				wantEnv(t, child, "SWARMERY_TEST_WORKERS", "off")
				if v := envValue(child, "SWARMERY_CPU_CAP"); v != "" {
					t.Errorf("SWARMERY_CPU_CAP = %q, want unset", v)
				}
				if gf := envValue(child, "GOFLAGS"); strings.Contains(gf, "-p=") {
					t.Errorf("GOFLAGS = %q, want no -p", gf)
				}
				if g.BudgetWorkers != 0 || g.Share.Workers != 0 || runcore.GrantSessionBudget(g).Budgets().Workers != 0 {
					t.Errorf("budget %d / share %d / watchdog %d workers, want the rule off (0 / 0 / 0)",
						g.BudgetWorkers, g.Share.Workers, runcore.GrantSessionBudget(g).Budgets().Workers)
				}
			},
		},
		{
			name: "session mem 4096", env: "SWARMERY_SESSION_MEM_MB", raw: "4096",
			key: poolcfg.ProfileMemKey(poolcfg.KindDefault), effective: "4096",
			check: func(t *testing.T, _ poolcfg.Snapshot, g runcore.Grant, child []string) {
				wantEnv(t, child, "SWARMERY_SESSION_MEM_MB", "4096")
				if g.Share.MemMB != 4096 || runcore.GrantSessionBudget(g).Budgets().MemMB != 4096 {
					t.Errorf("share %d / watchdog %d MB, want 4096 / 4096", g.Share.MemMB, runcore.GrantSessionBudget(g).Budgets().MemMB)
				}
			},
		},
		{
			name: "session mem off", env: "SWARMERY_SESSION_MEM_MB", raw: "off",
			key: poolcfg.ProfileMemKey(poolcfg.KindDefault), effective: "off",
			check: func(t *testing.T, snap poolcfg.Snapshot, g runcore.Grant, child []string) {
				if !snap.MemOff || !snap.Limits().MemOff {
					t.Errorf("MemOff = %v, Limits().MemOff = %v, want both on", snap.MemOff, snap.Limits().MemOff)
				}
				wantEnv(t, child, "SWARMERY_SESSION_MEM_MB", "off")
				if g.BudgetMemMB != 0 || runcore.GrantSessionBudget(g).Budgets().MemMB != 0 {
					t.Errorf("budget %d / watchdog %d MB, want the rule off", g.BudgetMemMB, runcore.GrantSessionBudget(g).Budgets().MemMB)
				}
			},
		},
		{
			name: "cmd timeout 10m", env: "SWARMERY_CMD_TIMEOUT", raw: "10m",
			key: poolcfg.KeyCmdTimeout, effective: "10m0s",
			check: func(t *testing.T, _ poolcfg.Snapshot, g runcore.Grant, child []string) {
				wantEnv(t, child, "SWARMERY_CMD_TIMEOUT", "10m0s")
				if g.CmdTimeout != 10*time.Minute || runcore.GrantSessionBudget(g).Budgets().CmdTimeout != 10*time.Minute {
					t.Errorf("grant %s / watchdog %s, want 10m", g.CmdTimeout, runcore.GrantSessionBudget(g).Budgets().CmdTimeout)
				}
			},
		},
		{
			name: "cmd timeout off", env: "SWARMERY_CMD_TIMEOUT", raw: "off",
			key: poolcfg.KeyCmdTimeout, effective: "off",
			check: func(t *testing.T, snap poolcfg.Snapshot, g runcore.Grant, child []string) {
				if !snap.CmdTimeoutOff {
					t.Error("CmdTimeoutOff = false, want true")
				}
				wantEnv(t, child, "SWARMERY_CMD_TIMEOUT", "off")
				if g.CmdTimeout != 0 || runcore.GrantSessionBudget(g).Budgets().CmdTimeout != 0 {
					t.Errorf("grant %s / watchdog %s, want the rule off", g.CmdTimeout, runcore.GrantSessionBudget(g).Budgets().CmdTimeout)
				}
			},
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			db := openDB(t)
			res := newResolver(t, db, m16x48, map[string]string{row.env: row.raw})
			snap := res.Effective()

			v, ok := snap.Value(row.key)
			if !ok || v.Source != poolcfg.SourceEnv || v.Effective != row.effective || v.EnvVar != row.env || v.Stored != nil {
				t.Fatalf("%s = %+v, want effective %q from env %s, nothing stored", row.key, v, row.effective, row.env)
			}

			slots := runcore.NewSlots(runcore.DefaultMaxRuns)
			slots.SetLimits(func() runcore.Limits { return res.Effective().Limits() })
			req := snap.Request(poolcfg.KindPhase, nil)
			req.Key, req.UUID = runcore.SlotKey("phaserun", 1), "uuid-1"
			g, release, err := slots.Reserve(req)
			if err != nil {
				t.Fatalf("phase run refused: %v", err)
			}
			defer release()

			// The daemon's own setting is in the env the spawn inherits; the
			// granted env must carry the grant's value, not echo the daemon's.
			inherited := []string{row.env + "=" + row.raw, "PATH=/usr/bin"}
			row.check(t, snap, g, runcore.GrantSessionBudget(g).Env(inherited, ""))
		})
	}
}

// admitUntilRefused reserves phase runs on a fresh pool sized by snap until
// want are held, then checks the next one is refused on the session cap.
func admitUntilRefused(t *testing.T, snap poolcfg.Snapshot, want int) {
	t.Helper()
	slots := runcore.NewSlots(runcore.DefaultMaxRuns)
	slots.SetLimits(snap.Limits)
	for i := range want + 1 {
		req := snap.Request(poolcfg.KindPhase, nil)
		req.Key, req.UUID = runcore.SlotKey("phaserun", int64(100+i)), "cap-uuid"
		_, _, err := slots.Reserve(req)
		if i < want {
			if err != nil {
				t.Fatalf("run %d refused: %v", i+1, err)
			}
			continue
		}
		var ns *runcore.NoSlotError
		if !errors.As(err, &ns) || ns.Resource != runcore.ResourceSessions {
			t.Fatalf("run %d: err = %v, want a refusal on sessions", i+1, err)
		}
	}
}

// envValue is what exec would pass for key: the last occurrence wins.
func envValue(env []string, key string) string {
	val := ""
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			val = v
		}
	}
	return val
}

func wantEnv(t *testing.T, env []string, key, want string) {
	t.Helper()
	if got := envValue(env, key); got != want {
		t.Errorf("child env %s = %q, want %q (env %v)", key, got, want, env)
	}
	if n := strings.Count("\n"+strings.Join(env, "\n"), "\n"+key+"="); n != 1 {
		t.Errorf("child env carries %s %d times, want once", key, n)
	}
}
