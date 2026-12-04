package phaserun

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// The `**Resources:**` phase-doc override (shared-resource-pool plan, Phase 8):
// a phase doc asks for its own share of the pool; Start judges it against the
// daemon's bounds before anything is probed, reserved or stamped, and never
// clamps it.

// resSnap is a snapshot with a 14-worker / 36864 MB pool and a phase profile of
// 3 workers / 9216 MB.
func resSnap() poolcfg.Snapshot {
	return poolcfg.Snapshot{
		MaxSessions:        4,
		PoolWorkers:        14,
		PoolMemMB:          36864,
		OverrideMaxWorkers: 14,
		OverrideMaxMemMB:   36864,
		Profiles: map[string]poolcfg.Profile{
			poolcfg.KindDefault: {Workers: 3, MemMB: 9216},
			poolcfg.KindPhase:   {Workers: 3, MemMB: 9216},
		},
	}
}

func resDoc(row string) string {
	return "# Phase 4 — heavy gate\n**Effort:** high\n" + row + "\n\n## Agent prompt\n\n**Resources:** workers=99\n\n- [ ] x\n"
}

func TestResolveResources_NothingDeclared(t *testing.T) {
	for name, doc := range map[string]string{
		"no row":        "# Phase 4\n\n## Goal\n",
		"blank row":     resDoc("**Resources:** ``"),
		"quoted only":   resDoc(""),
		"empty pairs":   resDoc("**Resources:**   "),
		"table row nil": resDoc("| **Resources** | `` |"),
	} {
		got, err := resolveResources(doc, "/plan/phase-4.md", resSnap())
		if err != nil || got != nil {
			t.Errorf("%s: resolveResources = %+v, %v — want nil, nil (the profile applies)", name, got, err)
		}
	}
}

func TestResolveResources_InsideBounds(t *testing.T) {
	for _, tc := range []struct {
		row  string
		want runcore.Share
	}{
		{"**Resources:** workers=6 mem=16g", runcore.Share{Workers: 6, MemMB: 16384}},
		{"| **Resources** | workers=6 mem=16g |", runcore.Share{Workers: 6, MemMB: 16384}},
		// A key left out takes the phase profile's value.
		{"**Resources:** workers=1", runcore.Share{Workers: 1, MemMB: 9216}},
		{"**Resources:** mem=2048m", runcore.Share{Workers: 3, MemMB: 2048}},
		// The bounds are inclusive.
		{"**Resources:** workers=14 mem=36864", runcore.Share{Workers: 14, MemMB: 36864}},
		{"**Resources:** mem=512", runcore.Share{Workers: 3, MemMB: 512}},
	} {
		got, err := resolveResources(resDoc(tc.row), "/plan/phase-4.md", resSnap())
		if err != nil {
			t.Fatalf("%s: %v", tc.row, err)
		}
		if got == nil || *got != tc.want {
			t.Errorf("%s: share = %+v, want %+v", tc.row, got, tc.want)
		}
	}
}

func TestResolveResources_OutsideBoundsRefusesNeverClamps(t *testing.T) {
	for _, tc := range []struct {
		row, field    string
		value, lo, hi int
	}{
		{"workers=40", ResourceFieldWorkers, 40, 1, 14},
		{"workers=15", ResourceFieldWorkers, 15, 1, 14},
		{"workers=0", ResourceFieldWorkers, 0, 1, 14},
		{"mem=37g", ResourceFieldMem, 37 * 1024, 512, 36864},
		{"mem=511m", ResourceFieldMem, 511, 512, 36864},
		{"workers=6 mem=100", ResourceFieldMem, 100, 512, 36864},
	} {
		got, err := resolveResources(resDoc("**Resources:** "+tc.row), "/plan/phase-4.md", resSnap())
		var de *DocResourcesError
		if !errors.As(err, &de) {
			t.Fatalf("%s: share %+v err %v, want a *DocResourcesError", tc.row, got, err)
		}
		if got != nil {
			t.Errorf("%s: a share %+v came back with the refusal", tc.row, got)
		}
		if de.Doc != "/plan/phase-4.md" || de.Declared != tc.row || de.Field != tc.field ||
			de.Value != tc.value || de.Min != tc.lo || de.Max != tc.hi {
			t.Errorf("%s: error = %+v, want field %s value %d in %d..%d", tc.row, de, tc.field, tc.value, tc.lo, tc.hi)
		}
		msg := err.Error()
		for _, want := range []string{"/plan/phase-4.md", fmt.Sprintf("%q", tc.row), fmt.Sprintf("between %d and %d", tc.lo, tc.hi), "fix the line in the doc"} {
			if !strings.Contains(msg, want) {
				t.Errorf("%s: message %q does not name %q", tc.row, msg, want)
			}
		}
	}
	// The exact sentence, once.
	_, err := resolveResources(resDoc("**Resources:** workers=40"), "/plan/phase-4.md", resSnap())
	if want := `phase doc /plan/phase-4.md declares **Resources:** "workers=40", but workers must be between 1 and 14 — fix the line in the doc`; err == nil || err.Error() != want {
		t.Errorf("message = %v\nwant      %s", err, want)
	}
}

// override.max_* narrower than the pool is the bound that holds.
func TestResolveResources_OverrideMaxNarrowerThanPool(t *testing.T) {
	snap := resSnap()
	snap.OverrideMaxWorkers, snap.OverrideMaxMemMB = 8, 16384
	if _, err := resolveResources(resDoc("**Resources:** workers=8 mem=16g"), "/d.md", snap); err != nil {
		t.Errorf("at the override max: %v", err)
	}
	var de *DocResourcesError
	if _, err := resolveResources(resDoc("**Resources:** workers=9"), "/d.md", snap); !errors.As(err, &de) || de.Max != 8 {
		t.Errorf("workers=9 over override.max_workers=8: %v", err)
	}
	if _, err := resolveResources(resDoc("**Resources:** mem=17g"), "/d.md", snap); !errors.As(err, &de) || de.Max != 16384 {
		t.Errorf("mem=17g over override.max_mem_mb=16384: %v", err)
	}
	// …and the pool when it is the narrower one.
	snap = resSnap()
	snap.OverrideMaxWorkers, snap.PoolWorkers = 20, 10
	if _, err := resolveResources(resDoc("**Resources:** workers=11"), "/d.md", snap); !errors.As(err, &de) || de.Max != 10 {
		t.Errorf("workers=11 over pool.workers=10: %v", err)
	}
}

// A key whose pool rule is off reserves nothing either way: ignored, not refused.
func TestResolveResources_RuleOffIgnoresThatKey(t *testing.T) {
	snap := resSnap()
	snap.WorkersOff = true
	got, err := resolveResources(resDoc("**Resources:** workers=400 mem=4g"), "/d.md", snap)
	if err != nil || got == nil || *got != (runcore.Share{Workers: 3, MemMB: 4096}) {
		t.Errorf("workers off: %+v, %v — want the profile's workers and mem 4096", got, err)
	}
	snap = resSnap()
	snap.MemOff = true
	got, err = resolveResources(resDoc("**Resources:** mem=400g"), "/d.md", snap)
	if err != nil || got != nil {
		t.Errorf("mem off, only mem declared: %+v, %v — want nil, nil", got, err)
	}
}

func TestResolveResources_UnparseableRowRefuses(t *testing.T) {
	_, err := resolveResources(resDoc("**Resources:** cpus=4"), "/plan/phase-4.md", resSnap())
	var de *DocResourcesError
	if !errors.As(err, &de) || de.Field != "" || de.Declared != "cpus=4" {
		t.Fatalf("err = %v, want a parse *DocResourcesError", err)
	}
	if !strings.Contains(err.Error(), "does not parse") || !strings.Contains(err.Error(), "/plan/phase-4.md") {
		t.Errorf("message %q", err)
	}
}

// writeResourcesRow rewrites the phase's doc with a `**Resources:**` header row.
func writeResourcesRow(t *testing.T, db *sql.DB, id int64, row string) string {
	t.Helper()
	p := phaseDocPath(t, db, id)
	if err := os.WriteFile(p, []byte(resDoc(row)), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// SC-8: a doc asking workers=6 mem=16g inside the bounds is granted exactly
// that, and its ledger row holds the request and source phase-doc.
func TestStart_DocResourcesGrantedExactly(t *testing.T) {
	db, _, p1, _ := fixture(t)
	writeResourcesRow(t, db, p1, "**Resources:** workers=6 mem=16g")
	r := newGatedRunner()
	s := newTestService(db, r, &stubWt{})
	s.Go = nil
	seqUUIDs(s)
	res := wirePool(t, s, db)
	s.Pool = res.Effective
	snap := res.Effective()
	if min(snap.OverrideMaxWorkers, snap.PoolWorkers) < 6 || min(snap.OverrideMaxMemMB, snap.PoolMemMB) < 16384 {
		t.Fatalf("fixture pool too small for the request: %d workers / %d MB", snap.PoolWorkers, snap.PoolMemMB)
	}

	uuid, err := s.Start(p1, "", "")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	poolWait(t, "the run to spawn", func() bool { return r.started(uuid) })
	want := runcore.Share{Workers: 6, MemMB: 16384}
	g, ok := s.Slots.GrantOf(s.slotKey(p1))
	if !ok || g.Share != want || g.Requested == nil || *g.Requested != want || g.Source != poolcfg.SourcePhaseDoc {
		t.Fatalf("grant = %+v (ok %v), want share/requested %+v from %s", g, ok, want, poolcfg.SourcePhaseDoc)
	}
	if g.BudgetWorkers != 6 || g.BudgetMemMB != 16384 {
		t.Errorf("budget = %d workers / %d MB, want 6 / 16384", g.BudgetWorkers, g.BudgetMemMB)
	}
	if spec := r.spec(uuid); spec.Grant == nil || spec.Grant.Share != want {
		t.Errorf("Spec.Grant = %+v, want the doc's share", spec.Grant)
	}
	row, ok, err := runcore.NewLedger(db).ByKeyLatest(s.slotKey(p1), poolcfg.KindPhase)
	if err != nil || !ok {
		t.Fatalf("ledger: ok=%v err=%v", ok, err)
	}
	if row.Source != poolcfg.SourcePhaseDoc || row.Requested == nil || *row.Requested != want || row.Share != want {
		t.Errorf("ledger row = %+v, want requested %+v, share %+v, source phase-doc", row, want, want)
	}
	r.release(uuid)
	poolWait(t, "the slot to free", func() bool { return !s.InFlight(p1) })
	assertPoolEmpty(t, s.Slots, db)
}

// SC-9: a request outside the bounds refuses the start — before the account
// gates and the reservation — and leaves nothing behind.
func TestStart_DocResourcesOutOfBoundsRefusesBeforeReserving(t *testing.T) {
	for _, row := range []string{"**Resources:** workers=400", "**Resources:** mem=0", "**Resources:** gpus=1"} {
		t.Run(row, func(t *testing.T) {
			db, _, p1, _ := fixture(t)
			doc := writeResourcesRow(t, db, p1, row)
			r := &stubRunner{}
			s := newTestService(db, r, &stubWt{})
			res := wirePool(t, s, db)
			s.Pool = res.Effective
			probed := false
			s.QuotaCheck = func(*sql.DB, claudeacct.Resolution, time.Time) error { probed = true; return nil }

			_, err := s.Start(p1, "", "")
			var de *DocResourcesError
			if !errors.As(err, &de) {
				t.Fatalf("Start = %v, want a *DocResourcesError", err)
			}
			if de.Doc != doc || !strings.Contains(err.Error(), doc) {
				t.Errorf("refusal %q does not name the doc %s", err, doc)
			}
			if probed {
				t.Error("the account quota gate ran before the doc refusal")
			}
			if r.specCount() != 0 {
				t.Error("a run was spawned")
			}
			assertPoolEmpty(t, s.Slots, db)
			if rows := ledgerRows(t, db, s.slotKey(p1)); len(rows) != 0 {
				t.Errorf("ledger rows = %+v, want none", rows)
			}
			if got := phaseRunState(t, db, p1); got != "" && got != "idle" {
				t.Errorf("the refused phase was stamped %q", got)
			}
		})
	}
}

// A valid request the pool cannot cover right now is the ordinary no-free-run-slot
// refusal, carrying the request.
func TestStart_DocResourcesValidButPoolFull(t *testing.T) {
	db, taskID, p1, _ := fixture(t)
	others := addPhases(t, db, taskID, p1, 1)
	r := newGatedRunner()
	s := newTestService(db, r, &stubWt{})
	s.Go = nil
	seqUUIDs(s)
	res := wirePool(t, s, db)
	s.Pool = res.Effective
	snap := res.Effective()
	maxW := min(snap.OverrideMaxWorkers, snap.PoolWorkers)
	// One run already holds the profile share, so the pool's full width is no
	// longer free.
	uuids := startInFlight(t, s, r, others[0])
	writeResourcesRow(t, db, p1, fmt.Sprintf("**Resources:** workers=%d", maxW))

	_, err := s.Start(p1, "", "")
	ns := asNoSlot(t, err, runcore.ResourceWorkers)
	if ns.Requested != maxW {
		t.Errorf("refusal requested %d workers, want the doc's %d", ns.Requested, maxW)
	}
	releaseAll(t, s, r, others, uuids)
	assertPoolEmpty(t, s.Slots, db)
}

// Without a pool snapshot wired the declaration has nothing to override: the
// run starts on the pre-pool path.
func TestStart_DocResourcesIgnoredWithoutPool(t *testing.T) {
	db, _, p1, _ := fixture(t)
	writeResourcesRow(t, db, p1, "**Resources:** workers=400")
	s := newTestService(db, &stubRunner{}, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start without a pool: %v", err)
	}
}
