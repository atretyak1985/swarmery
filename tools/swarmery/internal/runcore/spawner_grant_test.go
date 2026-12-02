package runcore

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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

// grantTracker is a fake watchdog that keeps, per session, every budget it was
// registered with — a re-registration would show up as a second entry — and
// whether the session is still tracked.
type grantTracker struct {
	mu      sync.Mutex
	budgets map[string][]procbudget.Budgets
	live    map[string]bool
}

func newGrantTracker(t *testing.T) *grantTracker {
	t.Helper()
	g := &grantTracker{budgets: map[string][]procbudget.Budgets{}, live: map[string]bool{}}
	installTracker(t, g)
	return g
}

func (g *grantTracker) Track(uuid string, _ int, b procbudget.Budgets) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.budgets[uuid] = append(g.budgets[uuid], b)
	g.live[uuid] = true
}

func (g *grantTracker) Untrack(uuid string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.live[uuid] = false
}

func (g *grantTracker) registered(uuid string) []procbudget.Budgets {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.budgets[uuid])
}

func (g *grantTracker) tracked(uuid string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.live[uuid]
}

// pinMachine fixes the machine (16 CPUs, 48 GB, an installed cap file) and
// clears every daemon-side budget input, so the landed derivation is
// deterministic: 3 workers, 9216 MB, 30m.
func pinMachine(t *testing.T) (capFile string) {
	t.Helper()
	prevCPU, prevRAM, prevCap := numCPU, totalRAMMB, capFilePath
	t.Cleanup(func() { numCPU, totalRAMMB, capFilePath = prevCPU, prevRAM, prevCap })
	numCPU = func() int { return 16 }
	totalRAMMB = func() (int, error) { return 48 * 1024, nil }
	capFile = filepath.Join(t.TempDir(), "cpu-cap.cjs")
	capFilePath = func() string { return capFile }
	for _, k := range []string{MaxRunsEnv, TestBudgetEnv, SessionMemEnv, CmdTimeoutEnv, CPUCapEnv, goFlagsEnv, nodeOptionsEnv, procreap.Tag} {
		unsetEnv(t, k)
	}
	t.Setenv(ScrubVCSTokensEnv, "")
	return capFile
}

// unsetEnv removes k for the test and restores it afterwards.
func unsetEnv(t *testing.T, k string) {
	t.Helper()
	t.Setenv(k, "") // registers the restore
	if err := os.Unsetenv(k); err != nil {
		t.Fatal(err)
	}
}

// envDumpBin is a stub claude that writes its whole environment to path (via a
// temp file + rename, so a reader never sees half a dump).
func envDumpBin(t *testing.T, path string) func() (string, error) {
	t.Helper()
	return fakeBin(t, "env > '"+path+".tmp' && mv '"+path+".tmp' '"+path+"'\n")
}

// readEnvFile returns the dump's lines.
func readEnvFile(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read child env: %v", err)
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

// budgetEntries picks the budget entries out of an env, as key → value; an
// absent key is absent from the map.
func budgetEntries(env []string) map[string]string {
	m := envMap(env)
	out := map[string]string{}
	for _, k := range budgetKeys {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	return out
}

// childBudgets reads the budget the child was TOLD, in the watchdog's shape:
// an absent worker entry is 0, "off" memory/time is 0.
func childBudgets(t *testing.T, env map[string]string) procbudget.Budgets {
	t.Helper()
	var b procbudget.Budgets
	if v, ok := env[TestBudgetEnv]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatalf("%s=%q", TestBudgetEnv, v)
		}
		b.Workers = n
	}
	if v := env[SessionMemEnv]; v != "off" {
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatalf("%s=%q", SessionMemEnv, v)
		}
		b.MemMB = n
	}
	if v := env[CmdTimeoutEnv]; v != "off" {
		d, err := time.ParseDuration(v)
		if err != nil {
			t.Fatalf("%s=%q", CmdTimeoutEnv, v)
		}
		b.CmdTimeout = d
	}
	return b
}

// spawnDump runs spec through ClaudeRunner.Start with the env-dumping stub and
// returns the child's environment.
func spawnDump(t *testing.T, spec Spec) []string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "env")
	spec.Prompt, spec.Cwd, spec.Timeout = "p", t.TempDir(), 30*time.Second
	spec.Bin = envDumpBin(t, out)
	res, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), spec)
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("Start = %+v, %v", res, err)
	}
	return readEnvFile(t, out)
}

func phaseGrant(workers, memMB int, timeout time.Duration) *Grant {
	return &Grant{
		Key: "phaserun:61", Kind: "phase", Share: Share{Workers: workers, MemMB: memMB}, CountsCap: true,
		BudgetWorkers: workers, BudgetMemMB: memMB, CmdTimeout: timeout, Source: "profile:phase",
	}
}

// Cases 1, 2 and 5: a granted run's child carries exactly the grant's worker,
// memory and time values — and everything the landed helper derives from the
// worker number — whatever the daemon's env and the machine say; the watchdog
// is registered with the same values.
func TestStart_GrantIsTheBudget(t *testing.T) {
	capFile := pinMachine(t)
	want := map[string]string{
		TestBudgetEnv:  "5",
		goFlagsEnv:     "-p=5",
		CPUCapEnv:      "6",
		nodeOptionsEnv: "--require=" + capFile,
		SessionMemEnv:  "12000",
		CmdTimeoutEnv:  "20m0s",
	}
	wantBudgets := procbudget.Budgets{Workers: 5, MemMB: 12000, CmdTimeout: 20 * time.Minute}

	t.Run("case 1: exactly the grant", func(t *testing.T) {
		tr := newGrantTracker(t)
		// The daemon's settings and the machine disagree with the grant on every
		// value; none of them may reach the child.
		t.Setenv(SessionMemEnv, "4000")
		t.Setenv(CmdTimeoutEnv, "5m")
		t.Setenv(MaxRunsEnv, "2")
		numCPU = func() int { return 64 }
		uuid := NewUUID()
		env := spawnDump(t, Spec{SessionUUID: uuid, Grant: phaseGrant(5, 12000, 20*time.Minute)})
		got := budgetEntries(env)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("child budget entries =\n %v\nwant\n %v", got, want)
		}
		// case 5
		if reg := tr.registered(uuid); len(reg) != 1 || reg[0] != wantBudgets || reg[0] != childBudgets(t, got) {
			t.Errorf("watchdog registrations = %+v, want exactly one equal to the injected %+v", reg, childBudgets(t, got))
		}
	})

	t.Run("case 2: daemon says 2, grant says 5", func(t *testing.T) {
		tr := newGrantTracker(t)
		t.Setenv(TestBudgetEnv, "2")
		t.Setenv(CPUCapEnv, "3")
		uuid := NewUUID()
		got := budgetEntries(spawnDump(t, Spec{SessionUUID: uuid, Grant: phaseGrant(5, 12000, 20*time.Minute)}))
		if got[TestBudgetEnv] != "5" || got[CPUCapEnv] != "6" || !reflect.DeepEqual(got, want) {
			t.Errorf("child budget entries = %v, want the grant's %v", got, want)
		}
		if reg := tr.registered(uuid); len(reg) != 1 || reg[0] != wantBudgets {
			t.Errorf("watchdog registrations = %+v, want [%+v]", reg, wantBudgets)
		}
	})
}

// Cases 3 and 5: a zero worker budget leaves every worker entry out — as the
// landed "off" does — while memory and time are still carried; the watchdog's
// worker rule is off too.
func TestStart_GrantZeroWorkersIsOff(t *testing.T) {
	capFile := pinMachine(t)
	tr := newGrantTracker(t)
	t.Setenv(TestBudgetEnv, "2") // the daemon's setting must not leak in as the session's
	uuid := NewUUID()
	env := spawnDump(t, Spec{SessionUUID: uuid, Grant: phaseGrant(0, 12000, 20*time.Minute)})
	got := budgetEntries(env)
	want := map[string]string{SessionMemEnv: "12000", CmdTimeoutEnv: "20m0s"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("child budget entries = %v, want only %v", got, want)
	}
	if strings.Contains(envMap(env)[nodeOptionsEnv], capFile) {
		t.Error("the cpu-cap preload was injected for a grant with the worker rule off")
	}
	wantBudgets := procbudget.Budgets{Workers: 0, MemMB: 12000, CmdTimeout: 20 * time.Minute}
	if reg := tr.registered(uuid); len(reg) != 1 || reg[0] != wantBudgets || reg[0] != childBudgets(t, got) {
		t.Errorf("watchdog registrations = %+v, want [%+v] (= the injected values)", reg, wantBudgets)
	}

	// Memory and time off in the grant render as the landed "off".
	uuid = NewUUID()
	got = budgetEntries(spawnDump(t, Spec{SessionUUID: uuid, Grant: phaseGrant(0, 0, 0)}))
	if want := map[string]string{SessionMemEnv: "off", CmdTimeoutEnv: "off"}; !reflect.DeepEqual(got, want) {
		t.Errorf("all-off grant: child budget entries = %v, want %v", got, want)
	}
	if reg := tr.registered(uuid); len(reg) != 1 || !reg[0].Off() {
		t.Errorf("all-off grant: watchdog registrations = %+v, want one all-off budget", reg)
	}
}

// Case 4: without a grant the child's environment is the one the landed code
// produces — the budget entries pinned as a golden list, and every other entry
// byte-identical to the landed composition. A default-share grant that records
// no budget (TryAcquire's) is the same as no grant: its zeros mean "never set".
func TestStart_NoGrantIsUnchanged(t *testing.T) {
	capFile := pinMachine(t)
	golden := map[string]string{
		TestBudgetEnv:  "3",
		goFlagsEnv:     "-p=3",
		CPUCapEnv:      "4",
		nodeOptionsEnv: "--require=" + capFile,
		SessionMemEnv:  "9216",
		CmdTimeoutEnv:  "30m0s",
	}
	goldenBudgets := procbudget.Budgets{Workers: 3, MemMB: 9216, CmdTimeout: DefaultCmdTimeout}
	// Variables the stub's /bin/sh itself sets; nothing the spawner composes.
	shellOwn := []string{"PWD", "OLDPWD", "SHLVL", "_"}
	withoutShell := func(lines []string) []string {
		out := make([]string, 0, len(lines))
		for _, l := range lines {
			k, _, _ := strings.Cut(l, "=")
			if !slices.Contains(shellOwn, k) {
				out = append(out, l)
			}
		}
		slices.Sort(out)
		return out
	}

	for name, grant := range map[string]*Grant{
		"nil grant":             nil,
		"default-share grant":   {Key: "dispatch:1", Kind: KindDefault, Share: Share{Workers: 3, MemMB: 9216}, CountsCap: true, Source: SourceDefault},
		"adopted-default grant": {Key: "dispatch:2", Kind: KindDefault, CountsCap: true, Source: SourceAdoptedDefault},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newGrantTracker(t)
			uuid := NewUUID()
			env := spawnDump(t, Spec{SessionUUID: uuid, Grant: grant})
			if got := budgetEntries(env); !reflect.DeepEqual(got, golden) {
				t.Errorf("child budget entries =\n %v\nwant the landed golden\n %v", got, golden)
			}
			landed := procreap.WithTag(spawnEnv(os.Environ(), claudeacct.Resolution{}, CurrentSessionBudget(), capFile, CurrentNodePin().Dir), uuid)
			wantLines := withoutShell(strings.Split(strings.Join(landed, "\n"), "\n"))
			if gotLines := withoutShell(env); !reflect.DeepEqual(gotLines, wantLines) {
				t.Errorf("child env differs from the landed composition:\n got %d lines\nwant %d lines\n only in child: %v\n only in landed: %v",
					len(gotLines), len(wantLines), diffLines(gotLines, wantLines), diffLines(wantLines, gotLines))
			}
			if reg := tr.registered(uuid); len(reg) != 1 || reg[0] != goldenBudgets {
				t.Errorf("watchdog registrations = %+v, want [%+v]", reg, goldenBudgets)
			}
		})
	}

	// The landed "keep a smaller value already there" rule still holds for a run
	// without a grant: the daemon's SWARMERY_TEST_WORKERS=2 is its setting.
	t.Run("daemon setting still applies without a grant", func(t *testing.T) {
		t.Setenv(TestBudgetEnv, "2")
		got := budgetEntries(spawnDump(t, Spec{SessionUUID: NewUUID()}))
		if got[TestBudgetEnv] != "2" || got[goFlagsEnv] != "-p=2" || got[CPUCapEnv] != "3" {
			t.Errorf("child budget entries = %v, want the daemon's 2 workers", got)
		}
	})
}

func diffLines(a, b []string) []string {
	var out []string
	for _, l := range a {
		if !slices.Contains(b, l) {
			out = append(out, l)
		}
	}
	return out
}

// Case 6: immutability. A run admitted through the pool is registered with its
// grant; then the pool's limits function and the daemon's env change while it
// runs. The watchdog's stored budgets for the session (no re-registration), the
// grant the pool holds, and the child's env — read at start and again after the
// change — are all unchanged.
func TestStart_GrantedBudgetIsImmutable(t *testing.T) {
	capFile := pinMachine(t)
	tr := newGrantTracker(t)

	pool := NewSlots(4)
	before := Limits{MaxSessions: 4, Workers: 14, MemMB: 36864, DefaultShare: Share{Workers: 3, MemMB: 9216}}
	pool.SetLimits(func() Limits { return before })
	uuid := NewUUID()
	const key = "phaserun:66"
	_, release, err := pool.Reserve(Request{
		Key: key, UUID: uuid, Kind: "phase", Share: Share{Workers: 3, MemMB: 8960}, CountsCap: true,
		BudgetWorkers: 3, BudgetMemMB: 8960, CmdTimeout: 25 * time.Minute, Source: "profile:phase",
	})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	defer release()
	grant, ok := pool.GrantOf(key)
	if !ok {
		t.Fatal("GrantOf: no grant held")
	}

	dir := t.TempDir()
	atStart, atEnd, gate := filepath.Join(dir, "env-start"), filepath.Join(dir, "env-end"), filepath.Join(dir, "go")
	body := "env > '" + atStart + ".tmp' && mv '" + atStart + ".tmp' '" + atStart + "'\n" +
		"while [ ! -f '" + gate + "' ]; do sleep 0.02; done\n" +
		"env > '" + atEnd + "'\n"
	done := make(chan error, 1)
	go func() {
		g := grant
		_, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
			Prompt: "p", SessionUUID: uuid, Cwd: t.TempDir(), Timeout: 30 * time.Second,
			Bin: fakeBin(t, body), Grant: &g,
		})
		done <- err
	}()
	waitUntil(t, func() bool {
		_, err := os.Stat(atStart)
		return err == nil && tr.tracked(uuid)
	}, "the granted run to start and be registered")

	want := map[string]string{
		TestBudgetEnv: "3", goFlagsEnv: "-p=3", CPUCapEnv: "4", nodeOptionsEnv: "--require=" + capFile,
		SessionMemEnv: "8960", CmdTimeoutEnv: "25m0s",
	}
	wantBudgets := procbudget.Budgets{Workers: 3, MemMB: 8960, CmdTimeout: 25 * time.Minute}
	startEnv := readEnvFile(t, atStart)
	if got := budgetEntries(startEnv); !reflect.DeepEqual(got, want) {
		t.Fatalf("child budget entries at start = %v, want %v", got, want)
	}
	if reg := tr.registered(uuid); len(reg) != 1 || reg[0] != wantBudgets {
		t.Fatalf("registration at start = %+v, want [%+v]", reg, wantBudgets)
	}

	// The operator changes the pool and the daemon's env under the live run.
	after := Limits{MaxSessions: 2, Workers: 2, MemMB: 1024, DefaultShare: Share{Workers: 1, MemMB: 512}}
	pool.SetLimits(func() Limits { return after })
	t.Setenv(TestBudgetEnv, "1")
	t.Setenv(SessionMemEnv, "256")
	t.Setenv(CmdTimeoutEnv, "1m")
	t.Setenv(MaxRunsEnv, "1")
	if got := pool.Usage().Limits; !reflect.DeepEqual(got, after) {
		t.Fatalf("the limits change did not take: %+v", got)
	}

	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Start: %v", err)
	}

	if reg := tr.registered(uuid); len(reg) != 1 || reg[0] != wantBudgets {
		t.Errorf("watchdog registrations after the change = %+v, want the original [%+v] only", reg, wantBudgets)
	}
	if got, _ := pool.GrantOf(key); !reflect.DeepEqual(got, grant) {
		t.Errorf("held grant changed: %+v, was %+v", got, grant)
	}
	if reread := readEnvFile(t, atStart); !reflect.DeepEqual(reread, startEnv) {
		t.Error("the child's start-time env file changed")
	}
	if got := budgetEntries(readEnvFile(t, atEnd)); !reflect.DeepEqual(got, want) {
		t.Errorf("child budget entries after the change = %v, want the original %v", got, want)
	}
}

// Adopted runs are registered from Slots.GrantOf: a survivor with a ledger row
// is held to the budget it was admitted with, not to the daemon's current one.
func TestAdopt_RegistersTheRecordedGrant(t *testing.T) {
	pinMachine(t)
	t.Setenv(TestBudgetEnv, "2") // the current budget the adopted run must NOT get
	tr := newGrantTracker(t)

	pool, db := ledgerPool(t)
	uuid := NewUUID()
	key := SlotKey("faketest", 41)
	recorded := Grant{
		Key: key, UUID: uuid, Kind: "phase", Share: Share{Workers: 5, MemMB: 12000}, CountsCap: true,
		BudgetWorkers: 5, BudgetMemMB: 12000, CmdTimeout: 20 * time.Minute, Source: "profile:phase",
		AdmittedAt: time.Now().Add(-time.Hour),
	}
	if err := NewLedger(db).Open(&recorded); err != nil {
		t.Fatal(err)
	}

	var alive atomic.Bool
	alive.Store(true)
	a := Adopter{
		Slots:     pool,
		Tracked:   &fakeTracked{candidates: []Candidate{{ID: 41, UUID: uuid}}},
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
	if reg := tr.registered(uuid); len(reg) != 1 || reg[0] != want {
		t.Errorf("adopted registration = %+v, want the recorded grant's [%+v]", reg, want)
	}
	alive.Store(false)
	waitUntil(t, func() bool { return !tr.tracked(uuid) }, "the adopted run to be untracked")
}
