package phaserun

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// A phase's review and verify stages under the pool's D-1 answer
// (three-engines-inherit, shared-resource-pool Phase 9): each runs INSIDE the
// phase's own reservation with a grant derived from it — kind "verify", a budget
// no larger than the phase's, nothing reserved on top — and the phase's slot is
// still held, unchanged, while the stage runs. The plan branch review runs after
// every slot is released, so it has no parent: it is unpooled.

// stageView is what a stage saw of the pool at the moment it spawned.
type stageView struct {
	grant    *runcore.Grant
	uuid     string
	usage    runcore.Usage
	parent   runcore.Grant
	parentOK bool
	slotHeld bool
}

func (s *Service) viewStage(phaseID int64, g *runcore.Grant, uuid string) stageView {
	v := stageView{grant: g, uuid: uuid, usage: s.Slots.Usage(), slotHeld: s.Slots.IsActive(s.slotKey(phaseID))}
	v.parent, v.parentOK = s.Slots.GrantOf(s.slotKey(phaseID))
	return v
}

// setVerifyProfile stores the "verify" kind's profile.
func setVerifyProfile(t *testing.T, res *poolcfg.Resolver, workers, memMB int) {
	t.Helper()
	if err := res.Set(poolcfg.ProfileWorkersKey(poolcfg.KindVerify), fmt.Sprint(workers), poolcfg.OriginAPI); err != nil {
		t.Fatalf("set verify workers: %v", err)
	}
	if err := res.Set(poolcfg.ProfileMemKey(poolcfg.KindVerify), fmt.Sprint(memMB), poolcfg.OriginAPI); err != nil {
		t.Fatalf("set verify mem: %v", err)
	}
}

// runStages starts p1 with review on and verify strict and returns what the
// reviewer and the verifier saw, and the phase's own grant at its spawn.
func runStages(t *testing.T, wire func(*Service) *poolcfg.Resolver, profile func(*poolcfg.Resolver)) (review, ver stageView, phase *runcore.Grant, s *Service) {
	t.Helper()
	db, _, p1, _ := fixture(t)
	setReviewMode(t, db, p1, "on")
	setVerifyMode(t, db, p1, "strict")
	r := &stubRunner{}
	s = newTestService(db, r, &stubWt{})
	s.treeFingerprint = func(string) (string, error) { return "tree-1", nil }
	if wire != nil {
		if res := wire(s); profile != nil {
			profile(res)
		}
	}
	var reviewed, verified bool
	s.Review = &fakeReviewer{onRun: func(spec verify.RunSpec) {
		review, reviewed = s.viewStage(p1, spec.Grant, spec.SessionUUID), true
	}}
	v := &stubVerifier{}
	v.onVerify = func() {
		calls := v.calls()
		ver, verified = s.viewStage(p1, calls[len(calls)-1].Grant, ""), true
	}
	s.Verify = v

	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !reviewed || !verified {
		t.Fatalf("stages ran: review %v, verify %v — want both", reviewed, verified)
	}
	return review, ver, r.firstSpec().Grant, s
}

// assertDerived: the stage's grant is derived from the phase's (kind verify,
// source derived:<key>, nothing reserved) with budget want, no larger than the
// phase's; the phase's slot is held, its grant unchanged, and the pool holds the
// phase's reservation and nothing else.
func assertDerived(t *testing.T, stage string, v stageView, phase *runcore.Grant, key string, want runcore.Share) {
	t.Helper()
	g := v.grant
	if g == nil {
		t.Fatalf("%s: spawned without a grant, want one derived from the phase's", stage)
	}
	if g.Kind != poolcfg.KindVerify || g.Source != "derived:"+key || g.Key != key || g.UUID != v.uuid {
		t.Errorf("%s grant = %+v, want kind verify, source derived:%s, uuid %q", stage, *g, key, v.uuid)
	}
	if g.Share != (runcore.Share{}) || g.CountsCap || g.LedgerID != 0 {
		t.Errorf("%s grant reserves %+v (countsCap %v, ledger row %d), want nothing", stage, g.Share, g.CountsCap, g.LedgerID)
	}
	if g.BudgetWorkers != want.Workers || g.BudgetMemMB != want.MemMB {
		t.Errorf("%s budget = %d workers / %d MB, want %d / %d", stage, g.BudgetWorkers, g.BudgetMemMB, want.Workers, want.MemMB)
	}
	if g.BudgetWorkers > phase.BudgetWorkers || g.BudgetMemMB > phase.BudgetMemMB {
		t.Errorf("%s budget %d/%d is larger than the phase's %d/%d", stage, g.BudgetWorkers, g.BudgetMemMB, phase.BudgetWorkers, phase.BudgetMemMB)
	}
	if g.CmdTimeout != phase.CmdTimeout {
		t.Errorf("%s command timeout = %s, want the phase's %s", stage, g.CmdTimeout, phase.CmdTimeout)
	}
	if !v.slotHeld || !v.parentOK || !reflect.DeepEqual(v.parent, *phase) {
		t.Errorf("%s ran with the phase slot held=%v, parent %+v, want held and unchanged %+v", stage, v.slotHeld, v.parent, *phase)
	}
	u := v.usage
	if len(u.Holders) != 1 || u.Holders[0].Key != key || u.Sessions != 1 ||
		u.Workers != phase.Share.Workers || u.MemMB != phase.Share.MemMB || len(u.Unpooled) != 0 {
		t.Errorf("%s: pool = %d sessions, %d workers, %d MB, holders %+v, unpooled %+v — want only the phase's %+v",
			stage, u.Sessions, u.Workers, u.MemMB, u.Holders, u.Unpooled, phase.Share)
	}
}

// A verify profile SMALLER than the phase's share: the stages get the profile.
func TestStageGrant_ProfileSmallerThanThePhase(t *testing.T) {
	review, ver, phase, s := runStages(t, func(s *Service) *poolcfg.Resolver { return wirePool(t, s, s.DB) },
		func(res *poolcfg.Resolver) { setVerifyProfile(t, res, 1, 2048) })
	if phase == nil || phase.Kind != poolcfg.KindPhase || phase.BudgetWorkers != landedWorkers || phase.BudgetMemMB != landedMemMB {
		t.Fatalf("phase grant = %+v, want the phase profile %d/%d", phase, landedWorkers, landedMemMB)
	}
	key := review.parent.Key
	assertDerived(t, "review", review, phase, key, runcore.Share{Workers: 1, MemMB: 2048})
	assertDerived(t, "verify", ver, phase, key, runcore.Share{Workers: 1, MemMB: 2048})
	assertPoolEmpty(t, s.Slots, s.DB)
}

// A verify profile LARGER than the phase's share: the stages are capped at the
// phase's budget — a stage never gets more than the reservation it runs in.
func TestStageGrant_ProfileLargerThanThePhaseIsCapped(t *testing.T) {
	review, ver, phase, s := runStages(t, func(s *Service) *poolcfg.Resolver { return wirePool(t, s, s.DB) },
		func(res *poolcfg.Resolver) { setVerifyProfile(t, res, landedWorkers+5, landedMemMB+4096) })
	key := review.parent.Key
	want := runcore.Share{Workers: phase.BudgetWorkers, MemMB: phase.BudgetMemMB}
	assertDerived(t, "review", review, phase, key, want)
	assertDerived(t, "verify", ver, phase, key, want)
	assertPoolEmpty(t, s.Slots, s.DB)
}

// The default configuration (nothing stored): the verify profile is the default
// share, so a stage is told exactly what the phase was.
func TestStageGrant_DefaultConfigurationMatchesThePhase(t *testing.T) {
	review, ver, phase, s := runStages(t, func(s *Service) *poolcfg.Resolver { return wirePool(t, s, s.DB) }, nil)
	key := review.parent.Key
	want := runcore.Share{Workers: landedWorkers, MemMB: landedMemMB}
	assertDerived(t, "review", review, phase, key, want)
	assertDerived(t, "verify", ver, phase, key, want)
	assertPoolEmpty(t, s.Slots, s.DB)
}

// Without the Requests seam (every older test's shape) the stages spawn
// grant-less, on the landed per-spawn budget, exactly as before the pool.
func TestStageGrant_NoSeamSpawnsWithoutAGrant(t *testing.T) {
	review, ver, phase, _ := runStages(t, nil, nil)
	if phase != nil || review.grant != nil || ver.grant != nil {
		t.Errorf("grants without the seam: phase %+v, review %+v, verify %+v — want all nil", phase, review.grant, ver.grant)
	}
}

// A re-verification derives the judge's grant from the "verify" reservation it
// was admitted with, and reserves nothing beyond it.
func TestStageGrant_ReverifyDerivesFromItsOwnReservation(t *testing.T) {
	db, _, p1, _ := fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	s, _, v := newReverifyService(t, db)
	res := wirePool(t, s, db)
	setVerifyProfile(t, res, 2, 4096)
	var seen stageView
	v.onVerify = func() {
		calls := v.calls()
		seen = s.viewStage(p1, calls[len(calls)-1].Grant, "")
	}

	start, err := s.AdmitReverify(p1)
	if err != nil {
		t.Fatalf("AdmitReverify: %v", err)
	}
	start()

	parent := seen.parent
	if !seen.parentOK || parent.Kind != poolcfg.KindVerify {
		t.Fatalf("reservation while the judge ran = %+v (held %v), want the verify one", parent, seen.parentOK)
	}
	assertDerived(t, "reverify", seen, &parent, s.slotKey(p1), runcore.Share{Workers: 2, MemMB: 4096})
	assertPoolEmpty(t, s.Slots, db)
}

// The plan branch review runs after every phase's slot is released, so there is
// no reservation to derive from: it carries an unpooled "verify" grant, is
// listed under the pool's unpooled sessions while it runs, reserves nothing,
// and is gone from the list once it finishes.
func TestStageGrant_PlanReviewIsUnpooled(t *testing.T) {
	s, db, taskID, _, p2, doc2, _, rv, _ := planReviewFixture(t)
	res := wirePool(t, s, db)
	setVerifyProfile(t, res, 2, 4096)
	var (
		grant *runcore.Grant
		uuid  string
		usage runcore.Usage
	)
	rv.onRun = func(spec verify.RunSpec) { grant, uuid, usage = spec.Grant, spec.SessionUUID, s.Slots.Usage() }

	s.stamp(p2, doc2, "done", "")

	if grant == nil {
		t.Fatal("the plan review spawned without a grant")
	}
	key := fmt.Sprintf("planreview:%d", taskID)
	if grant.Kind != poolcfg.KindVerify || grant.Source != "unpooled:verify" || grant.Key != key || grant.UUID != uuid ||
		grant.BudgetWorkers != 2 || grant.BudgetMemMB != 4096 || grant.Share != (runcore.Share{}) || grant.CountsCap {
		t.Errorf("plan review grant = %+v, want unpooled verify 2/4096 under %s", *grant, key)
	}
	if usage.Sessions != 0 || usage.Workers != 0 || usage.MemMB != 0 || len(usage.Holders) != 0 {
		t.Errorf("pool while the plan review ran = %+v, want nothing reserved", usage)
	}
	if len(usage.Unpooled) != 1 || usage.Unpooled[0].Key != key || usage.Unpooled[0].BudgetWorkers != 2 {
		t.Errorf("unpooled while the plan review ran = %+v, want exactly the review", usage.Unpooled)
	}
	if after := s.Slots.Usage(); len(after.Unpooled) != 0 {
		t.Errorf("unpooled after the plan review = %+v, want empty", after.Unpooled)
	}
}
