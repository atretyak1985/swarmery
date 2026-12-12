package procbudget

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// One tick looks up every due run's tag in ONE process-table pass: the batch
// seam is called once with all due uuids, the per-uuid seam not at all, and
// interactive sessions (untagged) are never in the batch.
func TestWatchdog_TagScanIsOneBatchPerTick(t *testing.T) {
	const (
		u1 = "11111111-1111-4111-8111-111111111111"
		u2 = "22222222-2222-4222-8222-222222222222"
		u3 = "33333333-3333-4333-8333-333333333333"
	)
	var calls [][]string
	tags := map[string][]int{u1: {101}, u2: {201, 202}}
	h := newHarness(t, func(c *Config) {
		c.FindTaggedMany = func(uuids []string) (map[string][]int, error) {
			calls = append(calls, append([]string(nil), uuids...))
			out := map[string][]int{}
			for _, u := range uuids {
				if p, ok := tags[u]; ok {
					out[u] = p
				}
			}
			return out, nil
		}
		c.Sessions = func() []Live { return []Live{{UUID: "interactive", PID: 900, Start: "s"}} }
	})
	h.table.set(
		p(101, 1, 101, 1000, time.Hour, "claude"),
		p(201, 1, 201, 1000, time.Hour, "claude"),
		p(301, 1, 301, 1000, time.Hour, "claude"),
	)
	h.w.Track(u3, 301, Budgets{})
	h.w.Track(u1, 101, Budgets{})
	h.w.Track(u2, 201, Budgets{})

	h.tick()
	if len(calls) != 1 || !reflect.DeepEqual(calls[0], []string{u1, u2, u3}) {
		t.Fatalf("batch calls after one tick = %v, want one call with [%s %s %s]", calls, u1, u2, u3)
	}
	if h.scans != 0 {
		t.Errorf("per-uuid seam ran %d times beside the batch, want 0", h.scans)
	}
	h.w.mu.Lock()
	got := fmt.Sprint(h.w.sessions[u1].tagged, h.w.sessions[u2].tagged, len(h.w.sessions[u3].tagged))
	h.w.mu.Unlock()
	if got != "[101] [201 202] 0" {
		t.Errorf("tagged after the batch = %s, want [101] [201 202] 0", got)
	}

	// Inside TagScanEvery nothing is due: no call at all.
	h.tick()
	if len(calls) != 1 {
		t.Errorf("batch calls inside TagScanEvery = %d, want still 1", len(calls))
	}
	// Past it: one more call for all three.
	h.now = h.now.Add(DefaultTagScanEvery)
	h.tick()
	if len(calls) != 2 || len(calls[1]) != 3 {
		t.Errorf("batch calls after TagScanEvery = %v, want a second call with 3 uuids", calls)
	}
}

// A failed batch is logged once for the tick and keeps the earlier tag lists;
// the next tick retries.
func TestWatchdog_TagBatchFailureKeepsLastLists(t *testing.T) {
	const u = "44444444-4444-4444-8444-444444444444"
	fail := false
	calls := 0
	h := newHarness(t, func(c *Config) {
		c.FindTaggedMany = func(uuids []string) (map[string][]int, error) {
			calls++
			if fail {
				return nil, errors.New("scan failed")
			}
			return map[string][]int{u: {101}}, nil
		}
	})
	h.table.set(p(101, 1, 101, 1000, time.Hour, "claude"))
	h.w.Track(u, 101, Budgets{})
	h.tick()
	fail = true
	h.now = h.now.Add(DefaultTagScanEvery)
	h.tick()
	if !h.logged("tag scan") {
		t.Error("a failed batch was not logged")
	}
	h.w.mu.Lock()
	tagged := fmt.Sprint(h.w.sessions[u].tagged)
	h.w.mu.Unlock()
	if tagged != "[101]" {
		t.Errorf("tagged after a failed batch = %s, want the last good [101]", tagged)
	}
	fail = false
	h.tick()
	if calls != 3 {
		t.Errorf("batch calls = %d, want 3 (a failed scan is retried on the next tick)", calls)
	}
}

// The per-uuid seam alone still works: a caller that only sets FindTagged gets
// it called once per due run, as before.
func TestWatchdog_PerUUIDSeamStillHonoured(t *testing.T) {
	h := newHarness(t, nil)
	h.table.set(p(claudePID, 1, claudePID, 1000, time.Hour, "claude"))
	h.tags[testUUID] = []int{claudePID}
	h.w.Track(testUUID, claudePID, Budgets{})
	h.tick()
	if h.scans != 1 {
		t.Errorf("per-uuid scans = %d, want 1", h.scans)
	}
}
