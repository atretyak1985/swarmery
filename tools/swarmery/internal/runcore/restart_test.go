package runcore

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"syscall"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// child is a real process the test starts and reaps, standing in for a session
// that outlived the daemon.
type child struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func startChild(t *testing.T) *child {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	c := &child{cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait() // reaps it, so a signal-0 probe sees it gone
		close(c.done)
	}()
	t.Cleanup(c.kill)
	return c
}

func (c *child) pid() int { return c.cmd.Process.Pid }

// kill ends the child and waits until it is reaped.
func (c *child) kill() {
	_ = c.cmd.Process.Kill()
	select {
	case <-c.done:
	case <-time.After(10 * time.Second):
	}
}

// A daemon restart, end to end over one SQLite file: pool A admits three runs and
// dies without releasing; pool B adopts the two whose processes survived and
// holds exactly their recorded shares and budgets, the sweep closes the dead
// one's row, a survivor's exit closes its row, and a survivor admitted before the
// ledger existed (no row) is adopted at the default share.
func TestRestart_RebuildsReservationsFromTheLedger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restart.db")

	// --- daemon A: three admissions with different shares, then it dies. ---
	dbA, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	poolA := NewSlots(8)
	poolA.SetLimits(func() Limits {
		return Limits{MaxSessions: 8, Workers: 16, MemMB: 16384, DefaultShare: Share{Workers: 1, MemMB: 1024}}
	})
	poolA.SetLedger(NewLedger(dbA))
	admitted := map[string]Grant{}
	for _, req := range []Request{
		{Key: "faketest:1", UUID: "u1", Kind: "test-heavy", Share: Share{Workers: 4, MemMB: 4096}, CountsCap: true,
			BudgetWorkers: 3, BudgetMemMB: 3000, CmdTimeout: 20 * time.Minute,
			Requested: &Share{Workers: 4, MemMB: 4096}, Source: "phase-doc"},
		{Key: "faketest:2", UUID: "u2", Kind: "light", Share: Share{Workers: 1, MemMB: 512}, CountsCap: false,
			BudgetWorkers: 1, BudgetMemMB: 512, CmdTimeout: 5 * time.Minute, Source: SourceDefault},
		{Key: "faketest:3", UUID: "u3", Kind: KindDefault, Share: Share{Workers: 2, MemMB: 2048}, CountsCap: true,
			Source: SourceDefault},
	} {
		g, _, err := poolA.Reserve(req) // the release is never called: the daemon died
		if err != nil {
			t.Fatalf("pool A admit %s: %v", req.Key, err)
		}
		admitted[req.Key] = g
	}
	dbA.Close() // daemon A is gone; its in-memory pool with it

	// --- the sessions: 1 and 2 survived, 3 died while the daemon was down. ---
	survivor1, survivor2 := startChild(t), startChild(t)
	pids := map[string]int{"u1": survivor1.pid(), "u2": survivor2.pid()}

	// --- daemon B over the same file. Its limits are SMALLER than what the
	// survivors hold: adoption ignores every limit. ---
	dbB, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbB.Close() })
	defaultB := Share{Workers: 2, MemMB: 1536}
	poolB := NewSlots(1)
	poolB.SetLimits(func() Limits {
		return Limits{MaxSessions: 1, Workers: 2, MemMB: 2048, DefaultShare: defaultB}
	})
	ledgerB := NewLedger(dbB)
	poolB.SetLedger(ledgerB)

	rec := &reapRecorder{}
	adopter := func(cands ...Candidate) Adopter {
		return Adopter{
			Slots:   poolB,
			Tracked: &fakeTracked{candidates: cands},
			FindRun: func(uuid string) (int, bool) {
				pid, ok := pids[uuid]
				return pid, ok
			},
			ProcAlive: func(pid int) bool { return syscall.Kill(pid, 0) == nil },
			Poll:      5 * time.Millisecond,
			Go:        func(fn func()) { go fn() },
			// Real pids, but the teardown seams stay stubbed: the reap must never
			// signal anything this test did not start.
			Snapshot: rec.snapshot,
			Reap:     rec.reap,
		}
	}
	got, err := adopter(
		Candidate{ID: 1, UUID: "u1"},
		Candidate{ID: 2, UUID: "u2"},
		Candidate{ID: 3, UUID: "u3"},
	).AdoptSurvivors()
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	if !reflect.DeepEqual(got, []int64{1, 2}) {
		t.Fatalf("adopted %v, want [1 2]", got)
	}

	// (1) Usage holds exactly the two survivors, with their recorded shares and
	// budgets — not the default share, not daemon B's limits.
	u := poolB.Usage()
	keys := make([]string, 0, len(u.Holders))
	for _, h := range u.Holders {
		keys = append(keys, h.Key)
	}
	if !reflect.DeepEqual(keys, []string{"faketest:1", "faketest:2"}) {
		t.Fatalf("holders = %v, want the two survivors", keys)
	}
	if u.Workers != 5 || u.MemMB != 4608 || u.Sessions != 1 {
		t.Errorf("sums = workers %d mem %d sessions %d, want 5 / 4608 / 1", u.Workers, u.MemMB, u.Sessions)
	}
	for _, k := range []string{"faketest:1", "faketest:2"} {
		held, ok := poolB.GrantOf(k)
		if !ok {
			t.Fatalf("%s not held", k)
		}
		want := admitted[k]
		if !held.AdmittedAt.Equal(want.AdmittedAt) {
			t.Errorf("%s AdmittedAt = %v, want %v", k, held.AdmittedAt, want.AdmittedAt)
		}
		held.AdmittedAt = want.AdmittedAt
		if !reflect.DeepEqual(held, want) {
			t.Errorf("%s rebuilt as %+v\nwant           %+v", k, held, want)
		}
	}

	// (2) The sweep closes the one row nobody adopted — the dead session's.
	n, err := poolB.SweepLedger()
	if err != nil || n != 1 {
		t.Fatalf("SweepLedger = %d, %v; want 1", n, err)
	}
	if at, why := rowState(t, dbB, admitted["faketest:3"].LedgerID); at == "" || why != ReleaseRestartSweep {
		t.Errorf("dead session's row: released_at=%q reason=%q, want swept", at, why)
	}
	for _, k := range []string{"faketest:1", "faketest:2"} {
		if at, _ := rowState(t, dbB, admitted[k].LedgerID); at != "" {
			t.Errorf("%s: the sweep closed a survivor's row", k)
		}
	}

	// (3) A survivor that exits releases its reservation and closes its row.
	survivor1.kill()
	waitUntil(t, func() bool { return !poolB.IsActive("faketest:1") }, "the exited survivor to be released")
	waitUntil(t, func() bool {
		at, _ := rowState(t, dbB, admitted["faketest:1"].LedgerID)
		return at != ""
	}, "the exited survivor's row to close")
	if _, why := rowState(t, dbB, admitted["faketest:1"].LedgerID); why != ReleaseExit {
		t.Errorf("exited survivor's row reason = %q, want %q", why, ReleaseExit)
	}
	if u := poolB.Usage(); len(u.Holders) != 1 || u.Workers != 1 || u.MemMB != 512 {
		t.Errorf("after the exit: %+v, want only faketest:2", u)
	}

	// (4) A survivor admitted before the ledger existed has no row: it is adopted
	// at daemon B's default share, source adopted-default, and gets a row now.
	survivor4 := startChild(t)
	pids["u4"] = survivor4.pid()
	if got, err := adopter(Candidate{ID: 4, UUID: "u4"}).AdoptSurvivors(); err != nil || !reflect.DeepEqual(got, []int64{4}) {
		t.Fatalf("adopt row-less survivor = %v, %v", got, err)
	}
	g4, ok := poolB.GrantOf("faketest:4")
	if !ok || g4.Share != defaultB || g4.Source != SourceAdoptedDefault || !g4.CountsCap || g4.LedgerID == 0 {
		t.Errorf("row-less survivor = %+v (held %v), want default share %+v, %s, a new row",
			g4, ok, defaultB, SourceAdoptedDefault)
	}
	if row, ok, err := ledgerB.OpenByKey("faketest:4"); err != nil || !ok || row.Source != SourceAdoptedDefault || row.UUID != "u4" {
		t.Errorf("row-less survivor's new row = %+v, %v, %v", row, ok, err)
	}

	// Teardown: end every survivor and wait for the watchers to let go, so no
	// watcher writes to the ledger after the test has closed it.
	survivor2.kill()
	survivor4.kill()
	waitUntil(t, func() bool { return poolB.Count() == 0 }, "every watcher to release")
	waitUntil(t, func() bool { return openRows(t, dbB) == 0 }, "every row to close after every session ended")
}
