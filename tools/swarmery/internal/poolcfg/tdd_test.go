package poolcfg

import (
	"slices"
	"strconv"
	"testing"
)

// tddMachine is a plain 16-CPU / 48 GB box, big enough that no bound clamps the
// values under test.
func tddMachine() Machine { return Machine{NumCPU: 16, RAMMB: 48 << 10} }

// The new kind is part of the closed key set, so the settings page, the
// validator and the resolver all see it without any of them being told.
func TestKindTDDIsAKnownKind(t *testing.T) {
	if !slices.Contains(Kinds, KindTDD) {
		t.Fatalf("Kinds = %v, want it to carry %q", Kinds, KindTDD)
	}
	for _, key := range []string{ProfileWorkersKey(KindTDD), ProfileMemKey(KindTDD)} {
		if !slices.Contains(Keys(), key) {
			t.Fatalf("Keys() does not carry %q", key)
		}
		if _, err := EnvVar(key); err != nil {
			t.Fatalf("EnvVar(%q): %v", key, err)
		}
	}
}

// profile.tdd.workers defaults to ONE: the check runs a project's whole suite
// twice, and the point of the kind is that those runs are serialized rather
// than sized like an executor's share.
func TestProfileTDDWorkersDefaultsToOne(t *testing.T) {
	snap := Resolve(tddMachine(), nil, nil)
	if got := snap.Share(KindTDD).Workers; got != 1 {
		t.Fatalf("tdd workers = %d, want 1", got)
	}
	v, ok := valueOf(snap, ProfileWorkersKey(KindTDD))
	if !ok {
		t.Fatalf("snapshot carries no %s value", ProfileWorkersKey(KindTDD))
	}
	if v.Effective != "1" || v.Source != SourceDefault {
		t.Fatalf("value = %+v, want effective 1 from the default", v)
	}
	// Memory is NOT special-cased: the check runs real tests, so it inherits the
	// default share like every other test-running kind.
	if got, want := snap.Share(KindTDD).MemMB, snap.Share(KindDefault).MemMB; got != want {
		t.Fatalf("tdd mem = %d, want the default share %d", got, want)
	}
}

// A stored value beats the built-in default, as it does for every other key.
func TestProfileTDDWorkersStoredWins(t *testing.T) {
	snap := Resolve(tddMachine(), map[string]string{ProfileWorkersKey(KindTDD): "3"}, nil)
	if got := snap.Share(KindTDD).Workers; got != 3 {
		t.Fatalf("tdd workers = %d, want the stored 3", got)
	}
	v, _ := valueOf(snap, ProfileWorkersKey(KindTDD))
	if v.Source != SourceStored {
		t.Fatalf("source = %q, want %q", v.Source, SourceStored)
	}
}

// The worker rule switched off reserves nothing, for tdd as for every kind that
// has no stored value of its own.
func TestProfileTDDWorkersOffReservesNone(t *testing.T) {
	snap := Resolve(tddMachine(), map[string]string{ProfileWorkersKey(KindDefault): "off"}, nil)
	if got := snap.Share(KindTDD).Workers; got != 0 {
		t.Fatalf("tdd workers = %d with the worker rule off, want 0", got)
	}
}

// tdd runs tests, so it may not reserve zero workers explicitly — the same bound
// every test-running kind has.
func TestValidateTDDWorkerBounds(t *testing.T) {
	m := tddMachine()
	if _, err := Validate(ProfileWorkersKey(KindTDD), "0", m); err == nil {
		t.Fatal("profile.tdd.workers = 0 must be refused: the check runs tests")
	}
	if got, err := Validate(ProfileWorkersKey(KindTDD), "2", m); err != nil || got != "2" {
		t.Fatalf("Validate(2) = %q, %v", got, err)
	}
	if _, err := Validate(ProfileWorkersKey(KindTDD), strconv.Itoa(m.NumCPU+1), m); err == nil {
		t.Fatal("a share above the machine's CPUs must be refused")
	}
	if _, err := Validate(ProfileMemKey(KindTDD), "128", m); err == nil {
		t.Fatal("a memory share below the floor must be refused")
	}
}

// The recommended preset names the kind explicitly, so applying it does not
// leave tdd on an inherited share that contradicts its one-worker default.
func TestRecommendIncludesTDD(t *testing.T) {
	m := tddMachine()
	rec := Recommend(m, Resolve(m, nil, nil))
	if got := rec[ProfileWorkersKey(KindTDD)]; got != "1" {
		t.Fatalf("recommended tdd workers = %q, want \"1\"", got)
	}
	if _, ok := rec[ProfileMemKey(KindTDD)]; !ok {
		t.Fatalf("recommended preset carries no %s", ProfileMemKey(KindTDD))
	}
}

// valueOf finds one key in a snapshot's Values.
func valueOf(snap Snapshot, key string) (Value, bool) {
	for _, v := range snap.Values {
		if v.Key == key {
			return v, true
		}
	}
	return Value{}, false
}
