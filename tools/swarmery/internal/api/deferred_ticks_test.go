package api

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
)

const dtLine = "- [ ] The core exists."

type deferredTickWorld struct {
	*planStateWorld
	h       *Handler
	svc     *phaserun.Service
	task    int64
	phase   int64
	line    int
	release func()
}

// newDeferredTickWorld is a merged plan whose phase 1 has finished its work and
// is held by its verification until release.
func newDeferredTickWorld(t *testing.T) *deferredTickWorld {
	t.Helper()
	w := prMergedWorld(t)
	d := &deferredTickWorld{planStateWorld: w, h: &Handler{DB: w.db}, task: w.taskID(psMergedID)}
	d.phase = w.phaseID(d.task, 1)
	d.line = prLineIndex(t, prDoc1Body, dtLine)
	// The stub ticks nothing, so the criterion is still open for the operator.
	r := &phaseStubRunner{}
	d.svc = w.prAttachRuns(r, false)
	r.tickDB = nil
	if _, err := w.db.Exec(`UPDATE epic_phases SET verify_mode='strict' WHERE id=?`, d.phase); err != nil {
		t.Fatal(err)
	}
	v := &blockingVerifier{entered: make(chan struct{}), release: make(chan struct{})}
	d.svc.Verify = v
	released := false
	d.release = func() {
		if released {
			return
		}
		released = true
		close(v.release)
		deadline := time.Now().Add(15 * time.Second)
		for d.svc.InFlight(d.phase) {
			if time.Now().After(deadline) {
				t.Error("the run never released its slot")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	t.Cleanup(d.release)
	if status, body := w.prRunPhase(d.task, 1); status != http.StatusAccepted {
		t.Fatalf("fixture: run phase 1 = %d %v, want 202", status, body)
	}
	select {
	case <-v.entered:
	case <-time.After(15 * time.Second):
		t.Fatal("fixture: the verify stage never started")
	}
	return d
}

func (d *deferredTickWorld) tick(done bool) map[string]any {
	d.t.Helper()
	status, body := d.prDo(http.MethodPatch, prDocsPath(d.task, prDoc1), map[string]any{"line": d.line, "done": done})
	if status != http.StatusOK {
		d.t.Fatalf("tick done=%v = %d %v, want 200", done, status, body)
	}
	return body
}

func (d *deferredTickWorld) waiting() int {
	d.t.Helper()
	var n int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM deferred_plan_ticks`).Scan(&n); err != nil {
		d.t.Fatal(err)
	}
	return n
}

// ticked reports whether the plan's overlay holds the criterion ticked.
func (d *deferredTickWorld) ticked() bool {
	raw, err := os.ReadFile(d.prOverlayFile(psMergedID, prDoc1))
	return err == nil && strings.Contains(string(raw), "- [x] The core exists.")
}

func deferredLinesOf(body map[string]any) []any {
	lines, _ := body["deferredLines"].([]any)
	return lines
}

// A tick made while the verification holds the document is shown at once and
// written only after the run has let go.
func TestDeferredTick_ShownAtOnceWrittenAfterTheRunLetsGo(t *testing.T) {
	d := newDeferredTickWorld(t)
	body := d.tick(true)
	if content, _ := body["content"].(string); !strings.Contains(content, "- [x] The core exists.") {
		t.Errorf("the answer does not show the tick:\n%s", content)
	}
	if got := deferredLinesOf(body); len(got) != 1 || got[0] != float64(d.line) {
		t.Errorf("deferredLines = %v, want [%d]", got, d.line)
	}
	if _, got := d.prDo(http.MethodGet, prDocsPath(d.task, prDoc1), nil); len(deferredLinesOf(got)) != 1 {
		t.Errorf("GET does not name the waiting line: %v", got)
	}

	free := d.h.deferredTickPass(nil)
	free = d.h.deferredTickPass(free)
	if d.ticked() || d.waiting() != 1 {
		t.Fatal("the tick was written while the run held the document")
	}

	d.release()
	free = d.h.deferredTickPass(free)
	if d.ticked() {
		t.Fatal("the tick was written on the first free pass: a fix round may still take the slot")
	}
	d.h.deferredTickPass(free)
	if !d.ticked() || d.waiting() != 0 {
		t.Fatalf("after the run let go: ticked=%v waiting=%d, want true and 0", d.ticked(), d.waiting())
	}
	_, got := d.prDo(http.MethodGet, prDocsPath(d.task, prDoc1), nil)
	if content, _ := got["content"].(string); !strings.Contains(content, "- [x] The core exists.") || len(deferredLinesOf(got)) != 0 {
		t.Errorf("GET after the write = %v, want the tick and no waiting line", got)
	}
	d.prCheckoutUntouched()
}

// Taking the tick back while it waits leaves nothing to write.
func TestDeferredTick_TakenBack(t *testing.T) {
	d := newDeferredTickWorld(t)
	d.tick(true)
	body := d.tick(false)
	if content, _ := body["content"].(string); !strings.Contains(content, dtLine) || len(deferredLinesOf(body)) != 0 || d.waiting() != 0 {
		t.Errorf("after taking it back: %v, waiting=%d", body, d.waiting())
	}
}

// Work sent back to the executor is another run: the tick was made against code
// that has changed, so it is neither shown nor written.
func TestDeferredTick_DroppedWhenThePhaseRunsAgain(t *testing.T) {
	d := newDeferredTickWorld(t)
	d.tick(true)
	d.release()
	if _, err := d.db.Exec(`UPDATE epic_phases SET run_session_uuid='phase-uuid-2' WHERE id=?`, d.phase); err != nil {
		t.Fatal(err)
	}
	if content, _ := d.prGetDoc(d.task, prDoc1); strings.Contains(content, "- [x] The core exists.") {
		t.Error("the tick of the earlier run is still shown")
	}
	d.h.deferredTickPass(d.h.deferredTickPass(nil))
	if d.ticked() || d.waiting() != 0 {
		t.Errorf("ticked=%v waiting=%d, want false and 0", d.ticked(), d.waiting())
	}
}

// An un-tick made after the run let go, before the waiting tick was written,
// is the operator's last word.
func TestDeferredTick_LaterWriteWins(t *testing.T) {
	d := newDeferredTickWorld(t)
	d.tick(true)
	d.release()
	d.tick(false)
	d.h.deferredTickPass(d.h.deferredTickPass(nil))
	if d.ticked() || d.waiting() != 0 {
		t.Errorf("ticked=%v waiting=%d, want false and 0", d.ticked(), d.waiting())
	}
}

func TestCriterionKey_TellsEqualLinesApart(t *testing.T) {
	lines := []string{"- [ ] same", "text", "- [x] same", "- [ ] other"}
	text, nth, ok := criterionKey(lines, 2)
	if !ok || nth != 1 {
		t.Fatalf("criterionKey = %q %d %v, want nth 1", text, nth, ok)
	}
	if got := findCriterion(append([]string{"# added"}, lines...), text, nth); got != 3 {
		t.Errorf("findCriterion after an insertion = %d, want 3", got)
	}
	if got := findCriterion(lines[:2], text, nth); got != -1 {
		t.Errorf("findCriterion of a removed line = %d, want -1", got)
	}
}
