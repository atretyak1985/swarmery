package plancritic

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// perRunGates blocks the n-th Run on the n-th gate, so a test can release one
// run while a later one keeps waiting.
type perRunGates struct {
	mu    sync.Mutex
	gates []chan struct{}
	ctxs  []context.Context
	reply *verify.Run
}

func (r *perRunGates) Run(ctx context.Context, _ verify.RunSpec) (*verify.Run, error) {
	r.mu.Lock()
	n := len(r.ctxs)
	r.ctxs = append(r.ctxs, ctx)
	gate := r.gates[n]
	r.mu.Unlock()
	<-gate
	return r.reply, nil
}

func (r *perRunGates) waitCalls(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		n := len(r.ctxs)
		r.mu.Unlock()
		if n >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("runner reached fewer than %d calls", want)
}

// SC-3 (review R1-1): a cancelled run that settles after a restart of the
// critic must not drop the new run's cancel, or Cancel stamps the row but
// leaves the new process running.
func TestCancelAfterRestartStopsTheNewRun(t *testing.T) {
	r := &perRunGates{
		gates: []chan struct{}{make(chan struct{}), make(chan struct{})},
		reply: &verify.Run{Output: goodReply},
	}
	f := newFixture(t, &stubRunner{})
	f.svc.Run = r
	var done []chan struct{}
	var wg sync.WaitGroup
	f.svc.Go = func(fn func()) {
		ch := make(chan struct{})
		done = append(done, ch)
		wg.Add(1)
		go func() { defer wg.Done(); defer close(ch); fn() }()
	}

	if _, err := f.svc.Start(f.wizardID); err != nil {
		t.Fatalf("first Start: %v", err)
	}
	r.waitCalls(t, 1)
	if !f.svc.Cancel(f.wizardID) {
		t.Fatal("first Cancel reported nothing to cancel")
	}
	if _, err := f.svc.Start(f.wizardID); err != nil {
		t.Fatalf("second Start: %v", err)
	}
	r.waitCalls(t, 2)

	// The first, cancelled run settles late, while the second is running.
	close(r.gates[0])
	select {
	case <-done[0]:
	case <-time.After(5 * time.Second):
		t.Fatal("the first run never returned")
	}

	if !f.svc.Cancel(f.wizardID) {
		t.Error("second Cancel reported nothing to cancel")
	}
	r.mu.Lock()
	second := r.ctxs[1]
	r.mu.Unlock()
	if second.Err() == nil {
		t.Error("the second run's context was not cancelled: the first run's cleanup dropped its cancel")
	}
	close(r.gates[1])
	wg.Wait()
	if v := f.latest(t); v.Status != StatusCancelled {
		t.Errorf("status = %q, want cancelled", v.Status)
	}
}
