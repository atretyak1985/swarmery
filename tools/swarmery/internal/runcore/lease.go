package runcore

// The heavy-command lease — workers handed out while a command actually runs,
// not reserved by a session for its whole life (Phase 4, heavy-command-lease).
//
// A Leases pool has a fixed size (the daemon's pool.workers, poolcfg's
// Snapshot.PoolWorkers). Acquire asks for `want` workers but is granted as
// soon as `min` are free — min(want, free) — so a big request never stalls
// the FIFO queue behind it: every waiter in front of a request is granted
// before it, in the order Acquire was called.
//
// Nothing here reads the environment or an HTTP request: the API layer and
// the CLI translate a request into Acquire/Release; this file only tracks the
// pool and the queue.

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Lease is one grant: who holds it (PID + StartTime, so a recycled pid is
// never mistaken for its old holder), which session it belongs to, how many
// workers it was granted, and when.
type Lease struct {
	ID          string    `json:"id"`
	PID         int       `json:"pid"`
	StartTime   time.Time `json:"startTime"`
	SessionUUID string    `json:"sessionUuid"`
	Workers     int       `json:"workers"`
	At          time.Time `json:"at"`
}

// QueueEntry is one waiter in Snapshot's queue: what it asked for and when.
type QueueEntry struct {
	Want        int       `json:"want"`
	Min         int       `json:"min"`
	PID         int       `json:"pid"`
	SessionUUID string    `json:"sessionUuid"`
	Since       time.Time `json:"since"`
}

// waiter is one blocked Acquire call. grant delivers exactly once: either the
// lease it was given, or it is removed from the queue first and never
// receives anything.
type waiter struct {
	want, min int
	pid       int
	start     time.Time
	session   string
	since     time.Time
	grant     chan Lease
}

// Leases is the pool: size workers total, free the ones nobody holds, a FIFO
// queue of blocked waiters, and the active grants by ID.
type Leases struct {
	mu      sync.Mutex
	size    int
	free    int
	active  map[string]Lease
	queue   []*waiter
	timeout time.Duration
	now     func() time.Time
	seq     atomic.Uint64
}

// NewLeases builds a pool of size workers (clamped to >= 0). timeout <= 0
// turns off the force-release-by-age rule: a lease then only ever ends by
// Release or by Reap finding its pid dead or recycled.
func NewLeases(size int, timeout time.Duration) *Leases {
	return &Leases{
		size: max(0, size), free: max(0, size),
		active: make(map[string]Lease), timeout: timeout, now: time.Now,
	}
}

// Size is the pool's total worker count.
func (l *Leases) Size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.size
}

// Acquire asks for want workers (>= 1; a want <= 0 is read as 1), granted as
// soon as min (>= 1; <= 0 read as 1) are free: min(want, free) at grant time.
// It blocks FIFO — behind every waiter queued before it — until granted or ctx
// is done, in which case it is removed from the queue and returns ctx.Err()
// with a zero Lease; a grant that raced the cancellation is released again
// rather than leaked.
//
// min must never exceed size, or Acquire would block forever on an empty
// pool; callers ask for min(wantedMin, pool size) themselves if they must.
func (l *Leases) Acquire(ctx context.Context, want, min int, pid int, start time.Time, session string) (Lease, error) {
	if want <= 0 {
		want = 1
	}
	if min <= 0 {
		min = 1
	}
	w := &waiter{want: want, min: min, pid: pid, start: start, session: session, grant: make(chan Lease, 1)}

	l.mu.Lock()
	w.since = l.now()
	l.queue = append(l.queue, w)
	l.dispatchLocked()
	l.mu.Unlock()

	select {
	case g := <-w.grant:
		return g, nil
	case <-ctx.Done():
		l.mu.Lock()
		removed := l.removeWaiterLocked(w)
		l.mu.Unlock()
		if !removed {
			// Granted in the instant between ctx firing and the lock above:
			// take the lease we no longer want and hand it straight back.
			select {
			case g := <-w.grant:
				l.Release(g.ID)
			default:
			}
		}
		return Lease{}, ctx.Err()
	}
}

// removeWaiterLocked drops w from the queue, reporting whether it was still
// there (false means it was already dispatched and is no longer the caller's
// to remove).
func (l *Leases) removeWaiterLocked(w *waiter) bool {
	for i, q := range l.queue {
		if q == w {
			l.queue = append(l.queue[:i], l.queue[i+1:]...)
			return true
		}
	}
	return false
}

// dispatchLocked grants the head of the queue while it fits, in order: a
// waiter blocks everyone behind it until its min is free, which is exactly
// the point — the queue is FIFO, not "whoever fits first".
func (l *Leases) dispatchLocked() {
	for len(l.queue) > 0 {
		w := l.queue[0]
		if l.free < w.min {
			return
		}
		grantN := w.want
		if grantN > l.free {
			grantN = l.free
		}
		l.queue = l.queue[1:]
		l.free -= grantN
		g := Lease{
			ID: l.newID(), PID: w.pid, StartTime: w.start, SessionUUID: w.session,
			Workers: grantN, At: l.now(),
		}
		l.active[g.ID] = g
		w.grant <- g
	}
}

func (l *Leases) newID() string {
	return fmt.Sprintf("lease-%d", l.seq.Add(1))
}

// Release frees id's workers back to the pool and dispatches whatever that
// unblocks. Releasing an unknown or already-released id is a no-op: the
// caller's exit-time release racing a reaper's force-release is expected, not
// an error.
func (l *Leases) Release(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.releaseLocked(id)
}

func (l *Leases) releaseLocked(id string) {
	g, ok := l.active[id]
	if !ok {
		return
	}
	delete(l.active, id)
	l.free += g.Workers
	l.dispatchLocked()
}

// Reap force-releases every lease whose holder is no longer the one it was
// granted to — alive(pid, start) false, start being the start time the lease
// was granted with, so a pid the OS recycled for an unrelated process reads as
// dead too — and every lease older than the pool's timeout (off when timeout
// <= 0). It returns what it reaped, so a caller can log a limit event per
// entry; call it once per watchdog tick.
func (l *Leases) Reap(alive func(pid int, start time.Time) bool) []Lease {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var reaped []Lease
	for _, g := range l.active {
		dead := alive != nil && !alive(g.PID, g.StartTime)
		timedOut := l.timeout > 0 && now.Sub(g.At) > l.timeout
		if dead || timedOut {
			reaped = append(reaped, g)
		}
	}
	sort.Slice(reaped, func(i, j int) bool { return reaped[i].ID < reaped[j].ID })
	for _, g := range reaped {
		l.releaseLocked(g.ID)
	}
	return reaped
}

// Snapshot is the pool at one instant: every active lease (sorted by grant
// time, then ID) and every queued waiter (sorted by arrival — the order they
// will be granted in, barring a cancellation).
func (l *Leases) Snapshot() ([]Lease, []QueueEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	active := make([]Lease, 0, len(l.active))
	for _, g := range l.active {
		active = append(active, g)
	}
	sort.Slice(active, func(i, j int) bool {
		if !active[i].At.Equal(active[j].At) {
			return active[i].At.Before(active[j].At)
		}
		return active[i].ID < active[j].ID
	})
	queue := make([]QueueEntry, len(l.queue))
	for i, w := range l.queue {
		queue[i] = QueueEntry{Want: w.want, Min: w.min, PID: w.pid, SessionUUID: w.session, Since: w.since}
	}
	return active, queue
}

// Free is how many workers are unclaimed right now.
func (l *Leases) Free() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.free
}

// QueueLen is how many Acquire calls are currently blocked.
func (l *Leases) QueueLen() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.queue)
}
