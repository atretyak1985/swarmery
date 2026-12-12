package runcore

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// ledgerDB is a migrated store for ledger tests.
func ledgerDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// rowState reads a ledger row's release columns ("" for NULL).
func rowState(t *testing.T, db *sql.DB, id int64) (releasedAt, reason string) {
	t.Helper()
	var at, why sql.NullString
	if err := db.QueryRow(`SELECT released_at, release_reason FROM session_reservations WHERE id = ?`, id).
		Scan(&at, &why); err != nil {
		t.Fatalf("read row %d: %v", id, err)
	}
	return at.String, why.String
}

func openRows(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_reservations WHERE released_at IS NULL`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func sampleGrant(key string) Grant {
	return Grant{
		Key:           key,
		UUID:          "uuid-" + key,
		Kind:          "test-heavy",
		Share:         Share{Workers: 3, MemMB: 3072},
		CountsCap:     true,
		BudgetWorkers: 2,
		BudgetMemMB:   2048,
		CmdTimeout:    20 * time.Minute,
		Requested:     &Share{Workers: 4, MemMB: 4096},
		Source:        "phase-doc",
		AdmittedAt:    time.Date(2026, 12, 2, 10, 0, 0, 123456789, time.UTC),
	}
}

// Open sets LedgerID and a row read back by key is the grant verbatim.
func TestLedger_OpenSetsIDAndOpenByKeyRoundTrips(t *testing.T) {
	l := NewLedger(ledgerDB(t))
	g := sampleGrant("phaserun:1")
	if err := l.Open(&g); err != nil {
		t.Fatal(err)
	}
	if g.LedgerID == 0 {
		t.Fatal("Open did not set LedgerID")
	}
	got, ok, err := l.OpenByKey("phaserun:1")
	if err != nil || !ok {
		t.Fatalf("OpenByKey = %v, %v", ok, err)
	}
	if !got.AdmittedAt.Equal(g.AdmittedAt) {
		t.Errorf("AdmittedAt = %v, want %v", got.AdmittedAt, g.AdmittedAt)
	}
	got.AdmittedAt = g.AdmittedAt
	if !reflect.DeepEqual(got, g) {
		t.Errorf("OpenByKey = %+v\nwant        %+v", got, g)
	}

	// No requested share round-trips as nil; an unknown key is not found.
	g2 := sampleGrant("planrun:2")
	g2.Requested = nil
	if err := l.Open(&g2); err != nil {
		t.Fatal(err)
	}
	got2, ok, err := l.OpenByKey("planrun:2")
	if err != nil || !ok || got2.Requested != nil {
		t.Errorf("no-request row: ok=%v err=%v requested=%v, want found and nil", ok, err, got2.Requested)
	}
	if _, ok, err := l.OpenByKey("dispatch:404"); ok || err != nil {
		t.Errorf("unknown key: ok=%v err=%v, want not found", ok, err)
	}
}

// One open row per key: the partial unique index refuses a second raw insert, and
// Open closes an orphaned open row for its key ('superseded') in the same
// transaction instead of failing on it.
func TestLedger_OneOpenRowPerKey(t *testing.T) {
	db := ledgerDB(t)
	l := NewLedger(db)
	a := sampleGrant("phaserun:1")
	if err := l.Open(&a); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO session_reservations
		(slot_key, kind, workers, mem_mb, budget_workers, budget_mem_mb, cmd_timeout_s, share_source, admitted_at)
		VALUES ('phaserun:1', 'default', 0, 0, 0, 0, 0, 'default', '2026-12-02T00:00:00Z')`); err == nil {
		t.Fatal("the partial unique index accepted a second open row for one key")
	}
	b := sampleGrant("phaserun:1")
	if err := l.Open(&b); err != nil {
		t.Fatalf("Open over an orphaned open row refused: %v", err)
	}
	if at, why := rowState(t, db, a.LedgerID); at == "" || why != ReleaseSuperseded {
		t.Errorf("orphaned row: released_at=%q reason=%q, want %s", at, why, ReleaseSuperseded)
	}
	if got, ok, _ := l.OpenByKey("phaserun:1"); !ok || got.LedgerID != b.LedgerID {
		t.Errorf("open row = %d (%v), want the new row %d", got.LedgerID, ok, b.LedgerID)
	}
	if n := openRows(t, db); n != 1 {
		t.Errorf("%d open rows, want 1", n)
	}
}

// Close is idempotent: the first released_at and reason stick, and a closed row
// is no longer found by key.
func TestLedger_CloseIsIdempotent(t *testing.T) {
	db := ledgerDB(t)
	l := NewLedger(db)
	g := sampleGrant("phaserun:1")
	if err := l.Open(&g); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(g.LedgerID, ReleaseExit); err != nil {
		t.Fatal(err)
	}
	at1, why1 := rowState(t, db, g.LedgerID)
	if at1 == "" || why1 != ReleaseExit {
		t.Fatalf("after close: released_at=%q reason=%q", at1, why1)
	}
	time.Sleep(2 * time.Millisecond)
	if err := l.Close(g.LedgerID, ReleaseRestartSweep); err != nil {
		t.Fatal(err)
	}
	at2, why2 := rowState(t, db, g.LedgerID)
	if at2 != at1 || why2 != why1 {
		t.Errorf("second close rewrote the row: (%q,%q) → (%q,%q)", at1, why1, at2, why2)
	}
	if _, ok, _ := l.OpenByKey("phaserun:1"); ok {
		t.Error("a closed row is still found as open")
	}
}

// BindUUID fills a row admitted without a uuid; ByUUID returns the latest row
// for a uuid, open or closed.
func TestLedger_BindUUIDAndByUUID(t *testing.T) {
	l := NewLedger(ledgerDB(t))
	first := sampleGrant("dispatch:7")
	first.UUID = ""
	if err := l.Open(&first); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := l.ByUUID("sess-7"); ok {
		t.Fatal("found by a uuid never bound")
	}
	if err := l.BindUUID(first.LedgerID, "sess-7"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := l.ByUUID("sess-7")
	if err != nil || !ok || got.LedgerID != first.LedgerID || got.Key != "dispatch:7" {
		t.Fatalf("ByUUID = %+v, %v, %v; want row %d", got, ok, err, first.LedgerID)
	}

	// Closed rows are still found — and the LATEST row wins.
	if err := l.Close(first.LedgerID, ReleaseExit); err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := l.ByUUID("sess-7"); !ok || got.LedgerID != first.LedgerID {
		t.Errorf("closed row not found by uuid: %+v %v", got, ok)
	}
	second := sampleGrant("dispatch:7")
	second.UUID = "sess-7"
	second.Share = Share{Workers: 1, MemMB: 256}
	if err := l.Open(&second); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := l.ByUUID("sess-7"); got.LedgerID != second.LedgerID || got.Share != second.Share {
		t.Errorf("ByUUID = row %d %+v, want the latest row %d", got.LedgerID, got.Share, second.LedgerID)
	}
}

// CloseAllExcept closes exactly the open rows whose key is not listed, leaves
// closed rows alone, and with no keys closes every open row.
func TestLedger_CloseAllExcept(t *testing.T) {
	db := ledgerDB(t)
	l := NewLedger(db)
	ids := map[string]int64{}
	for _, k := range []string{"phaserun:1", "planrun:2", "dispatch:3"} {
		g := sampleGrant(k)
		if err := l.Open(&g); err != nil {
			t.Fatal(err)
		}
		ids[k] = g.LedgerID
	}
	n, err := l.CloseAllExcept([]string{"phaserun:1"}, ReleaseRestartSweep)
	if err != nil || n != 2 {
		t.Fatalf("CloseAllExcept = %d, %v; want 2", n, err)
	}
	if at, _ := rowState(t, db, ids["phaserun:1"]); at != "" {
		t.Error("the kept key's row was closed")
	}
	for _, k := range []string{"planrun:2", "dispatch:3"} {
		if at, why := rowState(t, db, ids[k]); at == "" || why != ReleaseRestartSweep {
			t.Errorf("%s: released_at=%q reason=%q, want closed by the sweep", k, at, why)
		}
	}
	n, err = l.CloseAllExcept(nil, ReleaseRestartSweep)
	if err != nil || n != 1 {
		t.Errorf("CloseAllExcept(nil) = %d, %v; want the last open row", n, err)
	}
	if got := openRows(t, db); got != 0 {
		t.Errorf("%d open rows left", got)
	}
}

// R1-1 regression: an orphaned open row (a Close or sweep that failed) must not
// refuse every later admission of its key until a restart.
func TestPoolLedger_OrphanedOpenRowDoesNotBlockAdmission(t *testing.T) {
	s, db := ledgerPool(t)
	orphan := sampleGrant("phaserun:1")
	if err := NewLedger(db).Open(&orphan); err != nil { // no in-memory holder
		t.Fatal(err)
	}
	if _, err := s.TryAcquire("phaserun:1", "u", nil); err != nil {
		t.Fatalf("TryAcquire over an orphaned row refused: %v", err)
	}
	g, ok := s.GrantOf("phaserun:1")
	if !ok || g.LedgerID == 0 || g.LedgerID == orphan.LedgerID {
		t.Fatalf("admitted grant = %+v (held %v), want a new ledger row", g, ok)
	}
	if at, why := rowState(t, db, orphan.LedgerID); at == "" || why != ReleaseSuperseded {
		t.Errorf("orphaned row: released_at=%q reason=%q, want %s", at, why, ReleaseSuperseded)
	}
}

// pool with a ledger: every admission path writes a row, every release closes it.
func ledgerPool(t *testing.T) (*Slots, *sql.DB) {
	t.Helper()
	db := ledgerDB(t)
	s := NewSlots(4)
	s.SetLedger(NewLedger(db))
	return s, db
}

// A grant is written down at admission with its LedgerID, and the row closes at
// release — once, however often the release runs.
func TestPoolLedger_ReserveWritesAndDoubleReleaseClosesOnce(t *testing.T) {
	s, db := ledgerPool(t)
	g, release, err := s.Reserve(Request{
		Key: "phaserun:1", UUID: "u1", Kind: "test-heavy", Share: Share{Workers: 0, MemMB: 0},
		CountsCap: true, BudgetWorkers: 2, BudgetMemMB: 1024, CmdTimeout: 5 * time.Minute, Source: "phase-doc",
	})
	if err != nil {
		t.Fatal(err)
	}
	if g.LedgerID == 0 {
		t.Fatal("Reserve returned no LedgerID")
	}
	if held, _ := s.GrantOf("phaserun:1"); held.LedgerID != g.LedgerID {
		t.Errorf("held grant LedgerID = %d, want %d", held.LedgerID, g.LedgerID)
	}
	rec, ok, err := NewLedger(db).OpenByKey("phaserun:1")
	if err != nil || !ok || rec.BudgetMemMB != 1024 || rec.CmdTimeout != 5*time.Minute || rec.Source != "phase-doc" {
		t.Fatalf("recorded row = %+v, %v, %v", rec, ok, err)
	}

	release()
	at1, why := rowState(t, db, g.LedgerID)
	if at1 == "" || why != ReleaseExit {
		t.Fatalf("after release: released_at=%q reason=%q", at1, why)
	}
	// A new generation of the same key, then the OLD release again: it must close
	// neither its own row twice nor the new one.
	g2, release2, err := s.Reserve(Request{Key: "phaserun:1", UUID: "u2", CountsCap: true})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	release()
	if at2, _ := rowState(t, db, g.LedgerID); at2 != at1 {
		t.Errorf("double release rewrote released_at: %q → %q", at1, at2)
	}
	if at, _ := rowState(t, db, g2.LedgerID); at != "" {
		t.Error("the old generation's release closed the new generation's row")
	}
	release2()
	if got := openRows(t, db); got != 0 {
		t.Errorf("%d open rows after every release", got)
	}
}

// TryAcquire is the engines' admission: it writes a row too, and Release(key)
// closes it.
func TestPoolLedger_TryAcquireAndReleaseByKey(t *testing.T) {
	s, db := ledgerPool(t)
	if _, err := s.TryAcquire("dispatch:9", "", nil); err != nil {
		t.Fatal(err)
	}
	g, _ := s.GrantOf("dispatch:9")
	if g.LedgerID == 0 {
		t.Fatal("TryAcquire wrote no ledger row")
	}
	// BindUUID reaches the row.
	if !s.BindUUID("dispatch:9", "sess-9") {
		t.Fatal("BindUUID found no holder")
	}
	if rec, ok, _ := NewLedger(db).ByUUID("sess-9"); !ok || rec.LedgerID != g.LedgerID {
		t.Errorf("BindUUID did not reach the row: %+v %v", rec, ok)
	}
	if !s.Release("dispatch:9") {
		t.Fatal("Release found no holder")
	}
	if at, why := rowState(t, db, g.LedgerID); at == "" || why != ReleaseExit {
		t.Errorf("Release(key): released_at=%q reason=%q", at, why)
	}
}

// An admission that could not be written down is refused and leaves nothing
// behind — not in memory, not as a refusal of the pool's own making.
func TestPoolLedger_FailedInsertRefusesAndLeavesPoolEmpty(t *testing.T) {
	s, db := ledgerPool(t)
	db.Close()
	g, release, err := s.Reserve(Request{Key: "phaserun:1", CountsCap: true, Share: Share{Workers: 1}})
	if err == nil {
		t.Fatal("Reserve admitted with an unwritable ledger")
	}
	if release != nil || g.Key != "" {
		t.Errorf("refused Reserve returned grant %+v / a release", g)
	}
	if errors.Is(err, ErrNoSlot) || errors.Is(err, ErrBusy) {
		t.Errorf("ledger failure reported as a pool answer: %v", err)
	}
	if _, err := s.TryAcquire("planrun:2", "u", nil); err == nil {
		t.Error("TryAcquire admitted with an unwritable ledger")
	}
	u := s.Usage()
	if len(u.Holders) != 0 || u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 {
		t.Errorf("Usage after refused admissions = %+v, want empty", u)
	}
	if s.IsActive("phaserun:1") || s.IsActive("planrun:2") {
		t.Error("a refused admission is still held")
	}
}

// A release whose ledger close fails is not an error to anyone: the slot is free.
func TestPoolLedger_FailedCloseStillReleases(t *testing.T) {
	s, db := ledgerPool(t)
	_, release, err := s.Reserve(Request{Key: "phaserun:1", CountsCap: true})
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	release()
	if s.IsActive("phaserun:1") {
		t.Error("a failed ledger close kept the slot held")
	}
}

// A pool without a ledger is the Phase 4 pool: no LedgerID, nothing to sweep.
func TestPoolLedger_NoLedgerIsUnchanged(t *testing.T) {
	s := NewSlots(2)
	g, release, err := s.Reserve(Request{Key: "phaserun:1", CountsCap: true})
	if err != nil || g.LedgerID != 0 {
		t.Fatalf("Reserve without a ledger = %+v, %v", g, err)
	}
	release()
	release()
	if s.Count() != 0 {
		t.Error("release without a ledger left the slot held")
	}
	if n, err := s.SweepLedger(); n != 0 || err != nil {
		t.Errorf("SweepLedger without a ledger = %d, %v", n, err)
	}
	if _, ok := s.Adopt("phaserun:2", "u", nil); !ok {
		t.Fatal("Adopt without a ledger refused")
	}
	if g, _ := s.GrantOf("phaserun:2"); g.Source != SourceAdoptedDefault || g.LedgerID != 0 {
		t.Errorf("adopted without a ledger: %+v", g)
	}
}

// Sweeping early (before an engine adopted) closes only rows nobody holds — never
// a held one.
func TestPoolLedger_SweepNeverClosesAHeldRow(t *testing.T) {
	s, db := ledgerPool(t)
	if _, err := s.TryAcquire("phaserun:1", "u1", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TryAcquire("planrun:2", "u2", nil); err != nil {
		t.Fatal(err)
	}
	stale := sampleGrant("dispatch:3")
	if err := NewLedger(db).Open(&stale); err != nil {
		t.Fatal(err)
	}
	n, err := s.SweepLedger()
	if err != nil || n != 1 {
		t.Fatalf("SweepLedger = %d, %v; want the one unheld row", n, err)
	}
	for _, k := range []string{"phaserun:1", "planrun:2"} {
		g, _ := s.GrantOf(k)
		if at, _ := rowState(t, db, g.LedgerID); at != "" {
			t.Errorf("%s: the sweep closed a held row", k)
		}
	}
	if at, why := rowState(t, db, stale.LedgerID); at == "" || why != ReleaseRestartSweep {
		t.Errorf("stale row: released_at=%q reason=%q", at, why)
	}
}

// ByKeyLatest reads the newest row for a key, open or closed, optionally
// narrowed to one kind (a phase run and its re-verification share the key).
func TestLedger_ByKeyLatest(t *testing.T) {
	l := NewLedger(ledgerDB(t))
	if _, ok, err := l.ByKeyLatest("phaserun:1", ""); ok || err != nil {
		t.Fatalf("empty ledger: ok=%v err=%v, want not found", ok, err)
	}
	first := sampleGrant("phaserun:1")
	first.Kind = "phase"
	if err := l.Open(&first); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(first.LedgerID, ReleaseExit); err != nil {
		t.Fatal(err)
	}
	second := sampleGrant("phaserun:1")
	second.Kind, second.UUID = "phase", "uuid-second"
	if err := l.Open(&second); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(second.LedgerID, ReleaseExit); err != nil {
		t.Fatal(err)
	}
	verify := sampleGrant("phaserun:1")
	verify.Kind, verify.UUID, verify.Requested, verify.Source = "verify", "uuid-verify", nil, "profile:verify"
	if err := l.Open(&verify); err != nil {
		t.Fatal(err)
	}
	if g, ok, err := l.ByKeyLatest("phaserun:1", ""); err != nil || !ok || g.LedgerID != verify.LedgerID {
		t.Errorf("any kind: %+v ok=%v err=%v, want the verify row %d", g, ok, err, verify.LedgerID)
	}
	g, ok, err := l.ByKeyLatest("phaserun:1", "phase")
	if err != nil || !ok || g.LedgerID != second.LedgerID || g.UUID != "uuid-second" {
		t.Fatalf("kind phase: %+v ok=%v err=%v, want the second phase row %d", g, ok, err, second.LedgerID)
	}
	if g.Requested == nil || *g.Requested != (Share{Workers: 4, MemMB: 4096}) || g.Source != "phase-doc" {
		t.Errorf("kind phase: requested %+v source %q, want 4/4096 from phase-doc", g.Requested, g.Source)
	}
	if _, ok, _ := l.ByKeyLatest("phaserun:2", "phase"); ok {
		t.Error("another key's rows leaked into phaserun:2")
	}
}

// LatestByKeys answers exactly what ByKeyLatest(key, kind) answers, for many
// keys in one read: the newest row of the kind per key, keys without one absent.
func TestLedger_LatestByKeysMatchesByKeyLatest(t *testing.T) {
	db := ledgerDB(t)
	l := NewLedger(db)
	if got, err := l.LatestByKeys(nil, "phase"); err != nil || len(got) != 0 {
		t.Fatalf("no keys: %v err=%v, want empty", got, err)
	}
	open := func(key, kind, uuid string) Grant {
		g := sampleGrant(key)
		g.Kind, g.UUID = kind, uuid
		if err := l.Open(&g); err != nil {
			t.Fatal(err)
		}
		if err := l.Close(g.LedgerID, ReleaseExit); err != nil {
			t.Fatal(err)
		}
		return g
	}
	open("phaserun:1", "phase", "a")
	newest1 := open("phaserun:1", "phase", "b")
	open("phaserun:1", "verify", "c") // newer, other kind: not the answer
	newest2 := open("phaserun:2", "phase", "d")
	open("phaserun:3", "verify", "e") // no phase row at all
	open("phaserun:9", "phase", "f")  // not asked for

	keys := []string{"phaserun:1", "phaserun:2", "phaserun:3", "phaserun:4"}
	got, err := l.LatestByKeys(keys, "phase")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		want, wantOK, err := l.ByKeyLatest(k, "phase")
		if err != nil {
			t.Fatal(err)
		}
		g, ok := got[k]
		if ok != wantOK || (ok && (g.LedgerID != want.LedgerID || g.UUID != want.UUID ||
			g.Share != want.Share || !g.AdmittedAt.Equal(want.AdmittedAt) || g.Source != want.Source)) {
			t.Errorf("%s: LatestByKeys %+v ok=%v, ByKeyLatest %+v ok=%v", k, g, ok, want, wantOK)
		}
	}
	if got["phaserun:1"].LedgerID != newest1.LedgerID || got["phaserun:2"].LedgerID != newest2.LedgerID {
		t.Errorf("want the newest phase rows %d/%d, got %+v", newest1.LedgerID, newest2.LedgerID, got)
	}
	if len(got) != 2 {
		t.Errorf("want exactly phaserun:1 and phaserun:2, got %d keys: %+v", len(got), got)
	}

	// One seek per key on the 0151 index, never a scan of the ledger.
	rows, err := db.Query(`EXPLAIN QUERY PLAN SELECT `+grantCols+` FROM session_reservations
		WHERE kind = ? AND slot_key IN (?,?) ORDER BY id DESC`, "phase", "a", "b")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	if p := plan.String(); strings.Contains(p, "SCAN session_reservations") || !strings.Contains(p, "idx_session_reservations_key_kind") {
		t.Errorf("want a SEARCH on idx_session_reservations_key_kind — plan:\n%s", p)
	}
}
