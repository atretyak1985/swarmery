package runcore

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// budgetsRecorder is a fake watchdog keeping, per session, every budget it was
// registered with — a second Track for one session would show up as a second
// entry, which is how the immutability case proves nothing re-registers.
type budgetsRecorder struct {
	mu   sync.Mutex
	regs map[string][]procbudget.Budgets
}

func (r *budgetsRecorder) Track(uuid string, _ int, b procbudget.Budgets) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.regs == nil {
		r.regs = map[string][]procbudget.Budgets{}
	}
	r.regs[uuid] = append(r.regs[uuid], b)
}

func (r *budgetsRecorder) Untrack(string) {}

func (r *budgetsRecorder) of(uuid string) []procbudget.Budgets {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]procbudget.Budgets(nil), r.regs[uuid]...)
}

// pinMachine fixes the spawn-time machine seams (16 CPUs, 48 GB, an installed
// cap file) and clears the daemon's budget settings, so the landed resolution
// would give 3 workers / 9216 MB / 30m — numbers no grant below uses.
func pinMachine(t *testing.T) (capFile string) {
	t.Helper()
	prevCPU, prevRAM, prevCap := numCPU, totalRAMMB, capFilePath
	t.Cleanup(func() { numCPU, totalRAMMB, capFilePath = prevCPU, prevRAM, prevCap })
	numCPU = func() int { return 16 }
	totalRAMMB = func() (int, error) { return 48 * 1024, nil }
	capFile = filepath.Join(t.TempDir(), "cpu-cap.cjs")
	capFilePath = func() string { return capFile }
	for _, k := range []string{MaxRunsEnv, TestBudgetEnv, SessionMemEnv, CmdTimeoutEnv, CPUCapEnv, nodeOptionsEnv, goFlagsEnv} {
		t.Setenv(k, "")
		os.Unsetenv(k) // absent, not empty: setCapped/lookupEnv must see nothing inherited
	}
	return capFile
}

// envDump is a stub claude that writes its whole environment to out, one
// KEY=value per line.
func envDump(t *testing.T, out string) func() (string, error) {
	return fakeBin(t, "env > '"+out+"'\n")
}

func readEnvFile(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read child env: %v", err)
	}
	return envMap(strings.Split(strings.TrimRight(string(raw), "\n"), "\n"))
}

// budgetEntries keeps only the session-budget keys of a child env — absent
// keys stay absent from the result.
func budgetEntries(env map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range budgetKeys {
		if v, ok := env[k]; ok {
			out[k] = v
		}
	}
	return out
}

func spawnWith(t *testing.T, g *Grant, out string) string {
	t.Helper()
	uuid := NewUUID()
	res, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: uuid, Cwd: t.TempDir(), Timeout: 30 * time.Second,
		Bin: envDump(t, out), Grant: g,
	})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("Start = %+v, %v", res, err)
	}
	return uuid
}

// Cases 1, 2, 3 and 5: a grant's budget reaches the child whatever the daemon's
// env says, a zero rule is off, and the watchdog is registered with exactly the
// values that were injected.
func TestStart_GrantBudgetReachesChildAndWatchdog(t *testing.T) {
	cases := []struct {
		name      string
		daemonEnv map[string]string
		grant     Grant
		wantEnv   func(capFile string) map[string]string
		wantTrack procbudget.Budgets
	}{
		{
			name:  "1 grant values exactly",
			grant: Grant{BudgetWorkers: 5, BudgetMemMB: 12000, CmdTimeout: 20 * time.Minute},
			wantEnv: func(capFile string) map[string]string {
				return map[string]string{
					TestBudgetEnv: "5", goFlagsEnv: "-p=5", CPUCapEnv: "6",
					nodeOptionsEnv: "--require=" + capFile,
					SessionMemEnv:  "12000", CmdTimeoutEnv: "20m0s",
				}
			},
			wantTrack: procbudget.Budgets{Workers: 5, MemMB: 12000, CmdTimeout: 20 * time.Minute},
		},
		{
			name: "2 grant wins over the daemon env",
			daemonEnv: map[string]string{
				TestBudgetEnv: "2", CPUCapEnv: "3", SessionMemEnv: "100", CmdTimeoutEnv: "1m", MaxRunsEnv: "8",
			},
			grant: Grant{BudgetWorkers: 5, BudgetMemMB: 12000, CmdTimeout: 20 * time.Minute},
			wantEnv: func(capFile string) map[string]string {
				return map[string]string{
					TestBudgetEnv: "5", goFlagsEnv: "-p=5", CPUCapEnv: "6",
					nodeOptionsEnv: "--require=" + capFile,
					SessionMemEnv:  "12000", CmdTimeoutEnv: "20m0s",
				}
			},
			wantTrack: procbudget.Budgets{Workers: 5, MemMB: 12000, CmdTimeout: 20 * time.Minute},
		},
		{
			name:      "3 zero workers: worker rule off, limits present",
			daemonEnv: map[string]string{TestBudgetEnv: "2", CPUCapEnv: "3"},
			grant:     Grant{BudgetWorkers: 0, BudgetMemMB: 12000, CmdTimeout: 20 * time.Minute},
			wantEnv: func(string) map[string]string {
				// No -p, no CPU cap, no preload; the worker setting is carried as
				// "off" so the hook does not derive a number of its own.
				return map[string]string{TestBudgetEnv: "off", SessionMemEnv: "12000", CmdTimeoutEnv: "20m0s"}
			},
			wantTrack: procbudget.Budgets{Workers: 0, MemMB: 12000, CmdTimeout: 20 * time.Minute},
		},
		{
			name:  "3b every rule zero: everything off",
			grant: Grant{},
			wantEnv: func(string) map[string]string {
				return map[string]string{TestBudgetEnv: "off", SessionMemEnv: "off", CmdTimeoutEnv: "off"}
			},
			wantTrack: procbudget.Budgets{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			capFile := pinMachine(t)
			for k, v := range tc.daemonEnv {
				t.Setenv(k, v)
			}
			rec := &budgetsRecorder{}
			installTracker(t, rec)

			out := filepath.Join(t.TempDir(), "env")
			g := tc.grant
			uuid := spawnWith(t, &g, out)

			got := budgetEntries(readEnvFile(t, out))
			if want := tc.wantEnv(capFile); !reflect.DeepEqual(got, want) {
				t.Errorf("child budget entries =\n %v\nwant\n %v", got, want)
			}
			regs := rec.of(uuid)
			if len(regs) != 1 || regs[0] != tc.wantTrack {
				t.Errorf("watchdog registrations = %+v, want exactly [%+v]", regs, tc.wantTrack)
			}
		})
	}
}

// Case 4: a spec without a grant composes the env exactly as the landed code
// does — the golden budget entries, and every other entry the landed
// composition (spawnEnv + the ownership tag) hands the child.
func TestStart_NoGrantIsUnchanged(t *testing.T) {
	capFile := pinMachine(t)
	t.Setenv(nodeOptionsEnv, "--enable-source-maps")
	t.Setenv(goFlagsEnv, "-mod=mod")
	rec := &budgetsRecorder{}
	installTracker(t, rec)

	out := filepath.Join(t.TempDir(), "env")
	uuid := spawnWith(t, nil, out)
	child := readEnvFile(t, out)

	golden := map[string]string{
		TestBudgetEnv: "3", goFlagsEnv: "-mod=mod -p=3", CPUCapEnv: "4",
		nodeOptionsEnv: "--enable-source-maps --require=" + capFile,
		SessionMemEnv:  "9216", CmdTimeoutEnv: "30m0s",
	}
	if got := budgetEntries(child); !reflect.DeepEqual(got, golden) {
		t.Errorf("grant-less budget entries =\n %v\nwant (golden, landed behaviour)\n %v", got, golden)
	}
	if regs := rec.of(uuid); len(regs) != 1 || regs[0] != (procbudget.Budgets{Workers: 3, MemMB: 9216, CmdTimeout: DefaultCmdTimeout}) {
		t.Errorf("watchdog registrations = %+v, want the landed budget", regs)
	}

	// Everything else: the landed composition, entry for entry. The shell the
	// stub runs in sets PWD/OLDPWD/SHLVL/_ itself; multi-line values cannot
	// survive a line-based dump and are skipped.
	shellOwned := map[string]bool{"PWD": true, "OLDPWD": true, "SHLVL": true, "_": true}
	want := procreap.WithTag(spawnEnv(os.Environ(), claudeacct.Resolution{}, CurrentSessionBudget(), capFile, CurrentNodePin().Dir), uuid)
	wantMap := map[string]string{}
	for _, kv := range want {
		k, v, _ := strings.Cut(kv, "=")
		if strings.Contains(v, "\n") || shellOwned[k] {
			continue
		}
		wantMap[k] = v
	}
	for k, v := range wantMap {
		if got, ok := child[k]; !ok || got != v {
			t.Errorf("%s: child %q (present %v), landed composition %q", k, got, ok, v)
		}
	}
	wantKeys := envMap(want)
	for k := range child {
		if _, ok := wantKeys[k]; !ok && !shellOwned[k] {
			t.Errorf("child carries %s, which the landed composition does not", k)
		}
	}
}

// Case 6: once a session is registered with its grant, neither a change of the
// pool's limits, nor a change of the daemon's env, nor the caller mutating its
// own Grant afterwards moves what the session was told or what it is held to.
func TestStart_GrantBudgetIsImmutable(t *testing.T) {
	pinMachine(t)
	rec := &budgetsRecorder{}
	installTracker(t, rec)

	slots := NewSlots(4)
	slots.SetLimits(func() Limits {
		return Limits{MaxSessions: 4, Workers: 20, MemMB: 64000, DefaultShare: Share{Workers: 2, MemMB: 4096}}
	})
	g, release, err := slots.Reserve(Request{
		Key: SlotKey("phaserun", 7), Kind: "test-heavy", Share: Share{Workers: 5, MemMB: 12000}, CountsCap: true,
		BudgetWorkers: 5, BudgetMemMB: 12000, CmdTimeout: 20 * time.Minute, Source: "phase-doc",
	})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	defer release()

	dir := t.TempDir()
	first, second, gate := filepath.Join(dir, "env1"), filepath.Join(dir, "env2"), filepath.Join(dir, "go")
	// The stub dumps its env, waits for the test to change the world, then dumps
	// it again — a re-read of the child's environment after the change.
	// Each dump is written to a temp name and renamed into place: the test polls
	// for the file to exist, and `env > file` creates it before writing a byte,
	// so a direct redirect let the test read an empty "before" (flaked 2 in 5).
	body := "env > '" + first + ".tmp' && mv '" + first + ".tmp' '" + first + "'\n" +
		"i=0; while [ ! -f '" + gate + "' ] && [ $i -lt 300 ]; do sleep 0.05; i=$((i+1)); done\n" +
		"env > '" + second + "'\n"
	uuid := NewUUID()
	done := make(chan error, 1)
	go func() {
		_, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
			Prompt: "p", SessionUUID: uuid, Cwd: t.TempDir(), Timeout: 30 * time.Second,
			Bin: fakeBin(t, body), Grant: &g,
		})
		done <- err
	}()
	waitUntil(t, func() bool { _, err := os.Stat(first); return err == nil && len(rec.of(uuid)) == 1 },
		"the granted run to start and register")

	want := procbudget.Budgets{Workers: 5, MemMB: 12000, CmdTimeout: 20 * time.Minute}
	if regs := rec.of(uuid); regs[0] != want {
		t.Fatalf("registered %+v, want %+v", regs[0], want)
	}
	before := budgetEntries(readEnvFile(t, first))

	// Change everything a budget could have been read from.
	slots.SetLimits(func() Limits {
		return Limits{MaxSessions: 1, Workers: 1, MemMB: 512, DefaultShare: Share{Workers: 1, MemMB: 256}}
	})
	t.Setenv(TestBudgetEnv, "1")
	t.Setenv(SessionMemEnv, "256")
	t.Setenv(CmdTimeoutEnv, "1m")
	numCPU = func() int { return 2 }
	g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout = 1, 1, time.Second

	if err := os.WriteFile(gate, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Start: %v", err)
	}

	after := budgetEntries(readEnvFile(t, second))
	if !reflect.DeepEqual(before, after) || after[TestBudgetEnv] != "5" || after[SessionMemEnv] != "12000" || after[CmdTimeoutEnv] != "20m0s" {
		t.Errorf("child budget moved: before %v, after %v", before, after)
	}
	if regs := rec.of(uuid); len(regs) != 1 || regs[0] != want {
		t.Errorf("watchdog registrations after the change = %+v, want exactly [%+v]", regs, want)
	}
	if held, ok := slots.GrantOf(SlotKey("phaserun", 7)); !ok || held.BudgetWorkers != 5 {
		t.Errorf("pool's recorded grant = %+v (held %v), want the admitted budget", held, ok)
	}
}

// Adoption: a survivor with a recorded grant (an open ledger row) is registered
// with that grant's budget — not with the current settings — and stays so after
// the settings change.
func TestAdopt_RegistersTheRecordedGrantBudget(t *testing.T) {
	pinMachine(t)
	t.Setenv(TestBudgetEnv, "2") // the current setting: must NOT be what the survivor gets
	rec := &budgetsRecorder{}
	installTracker(t, rec)

	slots, db := ledgerPool(t)
	uuid := NewUUID()
	row := Grant{
		Key: SlotKey("faketest", 31), UUID: uuid, Kind: "test-heavy", Share: Share{Workers: 5, MemMB: 12000},
		CountsCap: true, BudgetWorkers: 5, BudgetMemMB: 12000, CmdTimeout: 20 * time.Minute,
		Source: "phase-doc", AdmittedAt: time.Now().Add(-time.Hour),
	}
	if err := NewLedger(db).Open(&row); err != nil {
		t.Fatalf("ledger open: %v", err)
	}

	tr := &fakeTracked{candidates: []Candidate{{ID: 31, UUID: uuid}}}
	var alive atomic.Bool
	alive.Store(true)
	a := Adopter{
		Slots: slots, Tracked: tr,
		FindRun:   func(string) (int, bool) { return 901, true },
		ProcAlive: func(int) bool { return alive.Load() },
		Poll:      time.Millisecond,
		Go:        func(fn func()) { go fn() },
		Snapshot:  func(int) []procreap.Proc { return nil },
		Reap:      func(string, string, []procreap.Proc) {},
	}
	if _, err := a.AdoptSurvivors(); err != nil {
		t.Fatal(err)
	}
	want := procbudget.Budgets{Workers: 5, MemMB: 12000, CmdTimeout: 20 * time.Minute}
	if regs := rec.of(uuid); len(regs) != 1 || regs[0] != want {
		t.Fatalf("adopted registrations = %+v, want exactly [%+v] (the recorded grant)", regs, want)
	}

	t.Setenv(TestBudgetEnv, "1")
	slots.SetLimits(func() Limits { return Limits{MaxSessions: 1, Workers: 1, MemMB: 1} })
	if regs := rec.of(uuid); len(regs) != 1 || regs[0] != want {
		t.Errorf("after a settings change: %+v, want unchanged [%+v]", regs, want)
	}

	alive.Store(false)
	waitUntil(t, func() bool { _, ended, _, _ := tr.snapshot(); return len(ended) == 1 }, "the adopted run to end")
}

// A grant that recorded no budget falls back to the landed resolution: reading
// its zeros as "every rule off" would switch the watchdog off for the run.
func TestAdoptedBudget_UnrecordedGrantsFallBack(t *testing.T) {
	pinMachine(t)
	landed := CurrentSessionBudget().Budgets()
	slots := NewSlots(4)

	release, err := slots.TryAcquire(SlotKey("faketest", 1), NewUUID(), nil) // SourceDefault, no budget
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if got := adoptedBudget(slots, SlotKey("faketest", 1)).Budgets(); got != landed {
		t.Errorf("TryAcquire grant: %+v, want the landed budget %+v", got, landed)
	}

	releaseAdopted, ok := slots.Adopt(SlotKey("faketest", 2), NewUUID(), nil) // no ledger: adopted-default
	if !ok {
		t.Fatal("adopt refused")
	}
	defer releaseAdopted()
	if got := adoptedBudget(slots, SlotKey("faketest", 2)).Budgets(); got != landed {
		t.Errorf("adopted-default grant: %+v, want the landed budget %+v", got, landed)
	}

	if got := adoptedBudget(slots, SlotKey("faketest", 3)).Budgets(); got != landed {
		t.Errorf("no grant held: %+v, want the landed budget %+v", got, landed)
	}
}

// The one construction: what Env injects and what Budgets registers are the
// same numbers, for every shape of grant.
func TestGrantSessionBudget_EnvAndBudgetsAgree(t *testing.T) {
	for _, g := range []Grant{
		{BudgetWorkers: 5, BudgetMemMB: 12000, CmdTimeout: 20 * time.Minute},
		{BudgetWorkers: 0, BudgetMemMB: 12000, CmdTimeout: 20 * time.Minute},
		{BudgetWorkers: 3, BudgetMemMB: 0, CmdTimeout: 0},
		{BudgetWorkers: -1, BudgetMemMB: -5, CmdTimeout: -time.Second},
	} {
		b := GrantSessionBudget(g)
		env := envMap(b.Env([]string{"HOME=/h", "SWARMERY_TEST_WORKERS=1", "SWARMERY_CPU_CAP=2"}, "/lib/cpu-cap.cjs"))
		bud := b.Budgets()
		wantWorkers, wantMem, wantTimeout := "off", "off", "off"
		if bud.Workers > 0 {
			wantWorkers = strconv.Itoa(bud.Workers)
		}
		if bud.MemMB > 0 {
			wantMem = strconv.Itoa(bud.MemMB)
		}
		if bud.CmdTimeout > 0 {
			wantTimeout = bud.CmdTimeout.String()
		}
		if env[TestBudgetEnv] != wantWorkers || env[SessionMemEnv] != wantMem || env[CmdTimeoutEnv] != wantTimeout {
			t.Errorf("grant %+v: env %v disagrees with budgets %+v", g, env, bud)
		}
		if _, capped := env[CPUCapEnv]; capped != (bud.Workers > 0) {
			t.Errorf("grant %+v: CPU cap present=%v with workers %d", g, capped, bud.Workers)
		}
	}
}
