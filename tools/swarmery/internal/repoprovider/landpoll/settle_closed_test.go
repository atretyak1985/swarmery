package landpoll

import (
	"context"
	"testing"
)

// A change request closed unmerged with its branch deleted may as well be work
// the operator gave up: only an explicit close settles it, never a tick.
func TestClosedChangeRequestSettlesOnlyOnAnExplicitClose(t *testing.T) {
	h := newHarness(t)
	id := h.finishedPhase(1, "done")
	h.exec(`UPDATE epic_phases SET landing_state = ?, pr_provider = 'github', pr_number = 31, pr_url = 'u',
		pr_status = '{"state":"closed"}' WHERE id = ?`, StatePROpen, id)
	h.reply(31, reply{out: prJSON("CLOSED", "", "", runOK)})
	fb := &fakeBranches{gone: map[int64]bool{id: true}}
	h.poller.Branches = fb

	h.runOnce()
	if ok, err := h.poller.SettleOne(context.Background(), id); ok || err != nil {
		t.Fatalf("SettleOne = %v, %v, want a no-op", ok, err)
	}
	if got := h.landing(id).state; got != StatePROpen {
		t.Fatalf("landing_state = %q after a tick, want pr_open", got)
	}

	fb.gone[id] = false
	if ok, err := h.poller.SettleClosed(context.Background(), id); ok || err != nil {
		t.Fatalf("SettleClosed with the branch still there = %v, %v, want a no-op", ok, err)
	}
	fb.gone[id] = true
	if ok, err := h.poller.SettleClosed(context.Background(), id); !ok || err != nil {
		t.Fatalf("SettleClosed = %v, %v, want settled", ok, err)
	}
	if l := h.landing(id); l.state != StateMerged || l.status.Valid || l.landedAt.Valid {
		t.Errorf("landing = %+v, want merged with no status and no merge time", l)
	}
}

func TestSettleClosedLeavesAnOpenChangeRequest(t *testing.T) {
	h := newHarness(t)
	id := h.finishedPhase(1, "done")
	h.exec(`UPDATE epic_phases SET landing_state = ?, pr_number = 32, pr_url = 'u', pr_status = '{"state":"open"}' WHERE id = ?`, StatePROpen, id)
	h.poller.Branches = &fakeBranches{gone: map[int64]bool{id: true}}
	if ok, err := h.poller.SettleClosed(context.Background(), id); ok || err != nil {
		t.Fatalf("SettleClosed = %v, %v, want a no-op", ok, err)
	}
}
