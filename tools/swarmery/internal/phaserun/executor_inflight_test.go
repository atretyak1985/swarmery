package phaserun

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestExecutorInFlight_FalseAfterDocReturned: the run slot is held for the whole
// run — executor, settle, guard, review, verify — but the executor only owns the
// phase doc until its lent copy has been returned. ExecutorInFlight is the
// narrower answer the decision endpoint needs: true while the executor runs,
// false once the doc is back, even while the verify stage still holds the slot.
func TestExecutorInFlight_FalseAfterDocReturned(t *testing.T) {
	db, _, p1, _ := fixture(t)
	setVerifyMode(t, db, p1, "strict")

	var s *Service
	executorSaw := make(chan bool, 1)
	r := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		executorSaw <- s.ExecutorInFlight(p1)
		tickEveryPhaseDoc(db)
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	s = newTestService(db, r, &stubWt{})
	done := make(chan struct{})
	s.Go = func(fn func()) {
		go func() {
			defer close(done)
			fn()
		}()
	}

	verifying := make(chan struct{})
	release := make(chan struct{})
	s.Verify = &stubVerifier{onVerify: func() {
		close(verifying)
		<-release
	}}

	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case saw := <-executorSaw:
		if !saw {
			t.Error("ExecutorInFlight = false while the executor was running")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the executor never ran")
	}
	select {
	case <-verifying:
	case <-time.After(10 * time.Second):
		t.Fatal("the verify stage never started")
	}
	if !s.InFlight(p1) {
		t.Error("InFlight = false during the verify stage — the slot must stay held until the worktree is gone")
	}
	if s.ExecutorInFlight(p1) {
		t.Error("ExecutorInFlight = true during the verify stage — the doc is already back, an answer must be accepted")
	}
	close(release)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the run never finished")
	}
	if s.InFlight(p1) || s.ExecutorInFlight(p1) {
		t.Error("run still reported in flight after it finished")
	}
}

// TestExecutorInFlight_TrueDuringContinuation: settle returns the doc before it
// decides, then may RESUME the executor, which edits its lent copy again and whose
// next copy-back overwrites the workspace doc. The executor is in flight again for
// that whole continuation.
func TestExecutorInFlight_TrueDuringContinuation(t *testing.T) {
	db, _, p1, _ := fixture(t)
	var s *Service
	var mu sync.Mutex
	var saw []bool
	r := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		mu.Lock()
		saw = append(saw, s.ExecutorInFlight(p1))
		mu.Unlock()
		if spec.Resume {
			tickEveryPhaseDoc(db) // the continuation finishes the work
		}
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	s = newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(saw) < 2 {
		t.Fatalf("executor spawns = %d, want the first run and a continuation", len(saw))
	}
	for i, v := range saw {
		if !v {
			t.Errorf("spawn %d: ExecutorInFlight = false while the executor ran", i)
		}
	}
	if s.ExecutorInFlight(p1) {
		t.Error("ExecutorInFlight still true after the run finished")
	}
}

// TestLockDoc_SerializesWriters: every writer of the workspace phase doc goes
// through rewriteDoc, whose read-modify-write is held under the doc's lock. Without
// it two writers both read the same body and the second write drops the first's
// line.
func TestLockDoc_SerializesWriters(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "phase-1.md")
	if err := os.WriteFile(doc, []byte("# Phase 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const writers = 2
	const rounds = 50
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				line := fmt.Sprintf("- writer %d line %d\n", w, i)
				// Equivalent spellings of one path share one lock.
				path := doc
				if i%2 == 1 {
					path = filepath.Join(filepath.Dir(doc), ".", filepath.Base(doc))
				}
				if err := rewriteDoc(path, func(body string) (string, error) {
					return body + line, nil
				}); err != nil {
					t.Errorf("rewriteDoc: %v", err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	b, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for w := 0; w < writers; w++ {
		for i := 0; i < rounds; i++ {
			if line := fmt.Sprintf("- writer %d line %d\n", w, i); !strings.Contains(got, line) {
				t.Fatalf("lost write %q — the writers were not serialized:\n%s", line, got)
			}
		}
	}
}

// rewriteDoc leaves the doc untouched when the edit fails.
func TestRewriteDoc_EditErrorLeavesDoc(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "phase-1.md")
	if err := os.WriteFile(doc, []byte("# Phase 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := context.Canceled
	if err := rewriteDoc(doc, func(string) (string, error) { return "", want }); err != want {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if b, _ := os.ReadFile(doc); string(b) != "# Phase 1\n" {
		t.Fatalf("doc changed: %q", b)
	}
}
