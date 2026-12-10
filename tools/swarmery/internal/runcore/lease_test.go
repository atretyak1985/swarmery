package runcore

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestLeasesPropertyNeverOverCommits runs 50 concurrent acquirers against a
// small pool and checks, at every observed instant, that the sum of granted
// workers never exceeds the pool size. Run with -race.
func TestLeasesPropertyNeverOverCommits(t *testing.T) {
	const size = 6
	l := NewLeases(size, 0)

	var (
		wg      sync.WaitGroup
		watchWG sync.WaitGroup
		stop    = make(chan struct{})
		maxSeen atomic.Int64
	)

	// A watcher goroutine samples the live sum continuously while acquirers
	// come and go, so the property is checked under real contention, not only
	// at quiescence. It is tracked separately from the acquirers: it only
	// exits once `stop` closes, which must happen AFTER the acquirers are
	// done, so it cannot share their WaitGroup.
	watchWG.Add(1)
	go func() {
		defer watchWG.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			active, _ := l.Snapshot()
			sum := 0
			for _, g := range active {
				sum += g.Workers
			}
			if int64(sum) > maxSeen.Load() {
				maxSeen.Store(int64(sum))
			}
			if sum > size {
				t.Errorf("observed %d workers granted, pool size %d", sum, size)
			}
			time.Sleep(100 * time.Microsecond)
		}
	}()

	const n = 50
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			want := 1 + i%3
			g, err := l.Acquire(ctx, want, 1, 1000+i, time.Unix(0, 0), "sess")
			if err != nil {
				return // a slow scheduler timing it out is not the property under test
			}
			time.Sleep(time.Millisecond)
			l.Release(g.ID)
		}(i)
	}
	wg.Wait()
	close(stop)
	watchWG.Wait()

	active, queue := l.Snapshot()
	if len(active) != 0 {
		t.Fatalf("leases still active after every acquirer released: %+v", active)
	}
	if len(queue) != 0 {
		t.Fatalf("waiters still queued: %+v", queue)
	}
	if l.Free() != size {
		t.Fatalf("free = %d, want %d", l.Free(), size)
	}
}

// TestLeasesFIFOOrder checks that waiters queued while the pool is exhausted
// are granted strictly in arrival order, one release at a time.
func TestLeasesFIFOOrder(t *testing.T) {
	l := NewLeases(1, 0)

	first, err := l.Acquire(context.Background(), 1, 1, 1, time.Unix(0, 0), "s0")
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}

	const n = 5
	results := make(chan int, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			g, err := l.Acquire(context.Background(), 1, 1, 100+i, time.Unix(0, 0), "s")
			if err != nil {
				t.Errorf("acquire %d: %v", i, err)
				return
			}
			results <- i
			l.Release(g.ID)
		}(i)
		// Give the goroutine time to reach the queue before we queue the next,
		// so arrival order is deterministic.
		for {
			_, q := l.Snapshot()
			if len(q) == i+1 {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}

	l.Release(first.ID)

	for i := 0; i < n; i++ {
		select {
		case got := <-results:
			if got != i {
				t.Fatalf("grant order: got waiter %d at position %d, want FIFO order", got, i)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for waiter %d", i)
		}
	}
}

// TestLeasesAcquireMinUnblocksQueue checks that a large `want` queued ahead of
// smaller requests does not stall them: it is granted min(want, free) as soon
// as `min` workers are free, so later waiters are not starved behind it.
func TestLeasesAcquireMinUnblocksQueue(t *testing.T) {
	l := NewLeases(4, 0)

	// Exhaust the pool with two 2-worker leases.
	a, err := l.Acquire(context.Background(), 2, 1, 1, time.Unix(0, 0), "a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := l.Acquire(context.Background(), 2, 1, 2, time.Unix(0, 0), "b")
	if err != nil {
		t.Fatal(err)
	}

	// A big request (8 workers) with min 1 queues behind nothing and, once ANY
	// worker frees, should be granted min(8, free) rather than waiting for 8
	// to exist.
	got := make(chan Lease, 1)
	go func() {
		g, err := l.Acquire(context.Background(), 8, 1, 3, time.Unix(0, 0), "c")
		if err != nil {
			t.Errorf("big acquire: %v", err)
			return
		}
		got <- g
	}()

	l.Release(a.ID) // frees 2
	select {
	case g := <-got:
		if g.Workers != 2 {
			t.Fatalf("big request granted %d workers, want min(8, free=2)=2", g.Workers)
		}
		l.Release(g.ID)
	case <-time.After(2 * time.Second):
		t.Fatal("big request never granted after a worker freed")
	}
	l.Release(b.ID)
}

// TestLeasesAcquireContextCancel checks that a waiter removed by context
// cancellation returns ctx.Err() and leaves the pool consistent: a later
// acquirer still sees the freed worker.
func TestLeasesAcquireContextCancel(t *testing.T) {
	l := NewLeases(1, 0)
	held, err := l.Acquire(context.Background(), 1, 1, 1, time.Unix(0, 0), "s0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := l.Acquire(ctx, 1, 1, 2, time.Unix(0, 0), "s1")
		errc <- err
	}()
	for {
		if l.QueueLen() == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-errc; err == nil {
		t.Fatal("cancelled acquire returned no error")
	}
	if l.QueueLen() != 0 {
		t.Fatalf("queue not drained after cancel: %d", l.QueueLen())
	}

	l.Release(held.ID)
	g, err := l.Acquire(context.Background(), 1, 1, 3, time.Unix(0, 0), "s2")
	if err != nil {
		t.Fatalf("pool not usable after a cancelled waiter: %v", err)
	}
	l.Release(g.ID)
}

// TestLeasesReapDeadPid checks that Reap force-releases a lease whose pid is
// no longer alive, within one call.
func TestLeasesReapDeadPid(t *testing.T) {
	l := NewLeases(2, 0)
	g, err := l.Acquire(context.Background(), 1, 1, 4242, time.Unix(100, 0), "s")
	if err != nil {
		t.Fatal(err)
	}

	alive := func(pid int, start time.Time) bool { return false } // nothing is alive
	reaped := l.Reap(alive)
	if len(reaped) != 1 || reaped[0].ID != g.ID {
		t.Fatalf("Reap() = %+v, want [%v]", reaped, g.ID)
	}
	if l.Free() != 2 {
		t.Fatalf("free = %d after reaping a dead pid, want 2", l.Free())
	}
}

// TestLeasesReapRecycledPid checks that a lease is reaped when its pid is
// alive but belongs to a DIFFERENT process now (a different start time) — the
// watchdog's own pid-reuse guard, applied to leases.
func TestLeasesReapRecycledPid(t *testing.T) {
	l := NewLeases(2, 0)
	const pid = 777
	grantedStart := time.Unix(100, 0)
	g, err := l.Acquire(context.Background(), 1, 1, pid, grantedStart, "s")
	if err != nil {
		t.Fatal(err)
	}

	// The OS reused pid for an unrelated process that started later: alive()
	// only recognises the CURRENT occupant's start time.
	currentStart := time.Unix(200, 0)
	alive := func(p int, start time.Time) bool {
		return p == pid && start.Equal(currentStart)
	}
	reaped := l.Reap(alive)
	if len(reaped) != 1 || reaped[0].ID != g.ID {
		t.Fatalf("Reap() did not reclaim the recycled pid's lease: %+v", reaped)
	}
}

// TestLeasesReapLeavesLiveLeaseAlone checks that Reap does not touch a lease
// whose pid is still the one it was granted to.
func TestLeasesReapLeavesLiveLeaseAlone(t *testing.T) {
	l := NewLeases(2, 0)
	start := time.Unix(100, 0)
	g, err := l.Acquire(context.Background(), 1, 1, 555, start, "s")
	if err != nil {
		t.Fatal(err)
	}
	alive := func(pid int, st time.Time) bool { return pid == 555 && st.Equal(start) }
	reaped := l.Reap(alive)
	if len(reaped) != 0 {
		t.Fatalf("Reap() reclaimed a live lease: %+v", reaped)
	}
	if l.Free() != 1 {
		t.Fatalf("free = %d, want 1 (one lease still held)", l.Free())
	}
	l.Release(g.ID)
}

// TestLeasesReapTimeout checks the age-based force release, independent of
// liveness: a lease older than the pool's timeout is reaped even if its pid
// is still the right one.
func TestLeasesReapTimeout(t *testing.T) {
	l := NewLeases(1, 10*time.Millisecond)
	start := time.Unix(100, 0)
	g, err := l.Acquire(context.Background(), 1, 1, 1, start, "s")
	if err != nil {
		t.Fatal(err)
	}
	stillAlive := func(pid int, st time.Time) bool { return true }
	if reaped := l.Reap(stillAlive); len(reaped) != 0 {
		t.Fatalf("reaped before the timeout elapsed: %+v", reaped)
	}
	time.Sleep(20 * time.Millisecond)
	reaped := l.Reap(stillAlive)
	if len(reaped) != 1 || reaped[0].ID != g.ID {
		t.Fatalf("Reap() did not force-release an aged lease: %+v", reaped)
	}
}

func TestLeasesSnapshotSortedAndQueueVisible(t *testing.T) {
	l := NewLeases(1, 0)
	held, err := l.Acquire(context.Background(), 1, 1, 1, time.Unix(0, 0), "a")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = l.Acquire(context.Background(), 1, 1, 2, time.Unix(0, 0), "b") }()
	for l.QueueLen() != 1 {
		time.Sleep(time.Millisecond)
	}
	active, queue := l.Snapshot()
	if len(active) != 1 || active[0].ID != held.ID {
		t.Fatalf("Snapshot active = %+v", active)
	}
	if len(queue) != 1 || queue[0].SessionUUID != "b" {
		t.Fatalf("Snapshot queue = %+v", queue)
	}
	l.Release(held.ID)
}
