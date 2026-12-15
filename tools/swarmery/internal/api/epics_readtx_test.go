package api

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// countingDriver wraps the sqlite driver and counts, per connection, the
// statements prepared outside a transaction (each one an autocommit read that
// takes the WAL read lock on its own) and the transactions begun. It does not
// implement QueryerContext, so database/sql prepares every query through it.
type countingDriver struct {
	inner      driver.Driver
	autocommit atomic.Int64
	txs        atomic.Int64
}

func (d *countingDriver) Open(name string) (driver.Conn, error) {
	c, err := d.inner.Open(name)
	if err != nil {
		return nil, err
	}
	return &countingConn{Conn: c, d: d}, nil
}

type countingConn struct {
	driver.Conn
	d    *countingDriver
	inTx bool
}

func (c *countingConn) Prepare(q string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), q)
}

func (c *countingConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	if !c.inTx {
		c.d.autocommit.Add(1)
	}
	if p, ok := c.Conn.(driver.ConnPrepareContext); ok {
		return p.PrepareContext(ctx, q)
	}
	return c.Conn.Prepare(q)
}

func (c *countingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	b, ok := c.Conn.(driver.ConnBeginTx)
	if !ok {
		return nil, driver.ErrSkip
	}
	tx, err := b.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	c.d.txs.Add(1)
	c.inTx = true
	return &countingTx{Tx: tx, c: c}, nil
}

type countingTx struct {
	driver.Tx
	c *countingConn
}

func (t *countingTx) Commit() error   { t.c.inTx = false; return t.Tx.Commit() }
func (t *countingTx) Rollback() error { t.c.inTx = false; return t.Tx.Rollback() }

var registerCounting sync.Once
var countingDrv *countingDriver

// openCountingReader opens a read-only pool on path through the counting
// driver, with the reader's query_only pragma.
func openCountingReader(t *testing.T, writer *sql.DB, path string) (*sql.DB, *countingDriver) {
	t.Helper()
	registerCounting.Do(func() {
		countingDrv = &countingDriver{inner: writer.Driver()}
		sql.Register("sqlite-counting-epics", countingDrv)
	})
	ro, err := sql.Open("sqlite-counting-epics",
		"file:"+path+"?_pragma=busy_timeout(5000)&_pragma=query_only(1)")
	if err != nil {
		t.Fatal(err)
	}
	ro.SetMaxOpenConns(store.ReaderConns)
	t.Cleanup(func() { ro.Close() })
	return ro, countingDrv
}

func epicsDBPath(t *testing.T, db *sql.DB) string {
	t.Helper()
	var path string
	if err := db.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	return path
}

func epicsBody(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d %s", url, resp.StatusCode, b)
	}
	return string(b)
}

// TestEpicsListReadsInOneTransaction: with the read pool attached, GET
// /api/epics runs every read inside one read transaction, so the WAL read
// lock is taken once per request instead of once per statement — the
// per-plan statements were 71 % of the idle daemon's API CPU, 40 % of it the
// lock (daemon-cpu-under-load, phase 6).
func TestEpicsListReadsInOneTransaction(t *testing.T) {
	_, db, _, _ := epicFixture(t)
	ro, cnt := openCountingReader(t, db, epicsDBPath(t, db))
	AttachReader(ro)
	t.Cleanup(func() { AttachReader(nil) })
	h, err := NewServer(db, false)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	for _, p := range []string{"/api/epics", "/api/epics?projectId=1"} {
		cnt.autocommit.Store(0)
		cnt.txs.Store(0)
		epicsBody(t, srv.URL+p)
		if got := cnt.txs.Load(); got != 1 {
			t.Errorf("GET %s began %d read transactions, want 1", p, got)
		}
		if got := cnt.autocommit.Load(); got != 0 {
			t.Errorf("GET %s ran %d statements outside the read transaction, want 0", p, got)
		}
	}
}

// TestEpicsListSameBodyWithReadPool: the read transaction changes how the
// list is read, never what it says — the body with the read pool attached is
// byte-identical to the body read straight off the writer.
func TestEpicsListSameBodyWithReadPool(t *testing.T) {
	_, db, _, _ := epicFixture(t)
	plain, err := NewServer(db, false)
	if err != nil {
		t.Fatal(err)
	}
	plainSrv := httptest.NewServer(plain)
	t.Cleanup(plainSrv.Close)

	ro, err := store.OpenReader(epicsDBPath(t, db))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ro.Close() })
	AttachReader(ro)
	t.Cleanup(func() { AttachReader(nil) })
	pooled, err := NewServer(db, false)
	if err != nil {
		t.Fatal(err)
	}
	pooledSrv := httptest.NewServer(pooled)
	t.Cleanup(pooledSrv.Close)

	for _, p := range []string{"/api/epics", "/api/epics?projectId=1", "/api/epics?reportsFor="} {
		want := epicsBody(t, plainSrv.URL+p)
		if got := epicsBody(t, pooledSrv.URL+p); got != want {
			t.Errorf("GET %s differs with the read pool attached:\n got %s\nwant %s", p, got, want)
		}
	}
}
