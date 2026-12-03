package runcore

import (
	"database/sql"
	"path/filepath"
	"reflect"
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
