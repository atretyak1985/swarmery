package landpoll

import (
	"context"
	"errors"
	"testing"
)

// A phase the operator returned keeps its change request. When that one is
// merged instead of the work being redone, the phase has landed: before, the
// poller read pr_open phases only and the phase stayed `returned` for good.
func TestRunOnceReturnedPhaseMergedOnTheHostLands(t *testing.T) {
	h := newHarness(t)
	id := h.phase(1, StateReturned, "github", 21, "")
	h.exec(`UPDATE epic_phases SET run_state = 'done' WHERE id = ?`, id)
	h.reply(21, reply{out: prJSON("MERGED", "2026-10-09T11:30:00Z", "APPROVED", runOK)})

	if checked, changed := h.runOnce(); checked != 1 || changed != 1 {
		t.Fatalf("checked=%d changed=%d, want 1/1", checked, changed)
	}
	if l := h.landing(id); l.state != StateMerged || l.landedAt.String != "2026-10-09T11:30:00Z" {
		t.Errorf("state=%q landed_at=%q, want merged at the host's time", l.state, l.landedAt.String)
	}
}

func TestRunOnceReturnedPhaseStillOpenStaysReturned(t *testing.T) {
	h := newHarness(t)
	id := h.phase(1, StateReturned, "github", 22, "")
	h.exec(`UPDATE epic_phases SET run_state = 'done' WHERE id = ?`, id)
	h.reply(22, reply{out: prJSON("OPEN", "", "REVIEW_REQUIRED", runOK)})

	h.runOnce()
	if l := h.landing(id); l.state != StateReturned {
		t.Errorf("state = %q, want returned: an open change request changes nothing", l.state)
	}
}

// While the returned run works on the branch nothing is read, and a merge never
// lands the phase under it; a returned phase without a change request has none
// to read.
func TestReturnedPhaseNotReadWhileRunningOrWithoutChangeRequest(t *testing.T) {
	h := newHarness(t)
	running := h.phase(1, StateReturned, "github", 23, "")
	h.exec(`UPDATE epic_phases SET run_state = 'running' WHERE id = ?`, running)
	bare := h.phase(2, StateReturned, "github", 0, "")
	h.reply(23, reply{out: prJSON("MERGED", "2026-10-09T11:30:00Z", "APPROVED", runOK)})

	if checked, _ := h.runOnce(); checked != 0 {
		t.Errorf("checked = %d, want 0; calls %v", checked, h.viewCalls())
	}
	for _, id := range []int64{running, bare} {
		if _, _, err := h.poller.RefreshOne(context.Background(), id); !errors.Is(err, ErrNoChangeRequest) {
			t.Errorf("RefreshOne(%d) = %v, want ErrNoChangeRequest", id, err)
		}
		if l := h.landing(id); l.state != StateReturned {
			t.Errorf("phase %d: state = %q, want returned", id, l.state)
		}
	}
}

func TestRefreshOneReturnedPhaseMergedLands(t *testing.T) {
	h := newHarness(t)
	id := h.phase(1, StateReturned, "github", 24, "")
	h.exec(`UPDATE epic_phases SET run_state = 'done' WHERE id = ?`, id)
	h.reply(24, reply{out: prJSON("MERGED", "2026-10-09T11:30:00Z", "APPROVED", runOK)})

	if _, state, err := h.poller.RefreshOne(context.Background(), id); err != nil || state != StateMerged {
		t.Fatalf("RefreshOne = %q, %v, want merged", state, err)
	}
}
