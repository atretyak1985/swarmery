package runcore

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

// The reservation ledger (A-8). Sessions outlive a daemon restart — each runs in
// its own process group — but the pool's in-memory map does not. Every admission
// therefore writes one session_reservations row the moment it is granted and
// closes it when the session lets go; on start-up Slots.Adopt reads the OPEN row
// for a survivor's key back, so the survivor keeps exactly the share and budget it
// was admitted with, and Slots.SweepLedger closes the rows nobody adopted.
//
// Closed rows are history: nothing here ever deletes one.

// Ledger release reasons.
const (
	// ReleaseExit is a session that let go of its reservation (its release ran).
	ReleaseExit = "exit"
	// ReleaseRestartSweep is an open row no engine adopted after a restart: the
	// session it recorded died while the daemon was down.
	ReleaseRestartSweep = "restart-sweep"
	// ReleaseSuperseded is an orphaned open row (its Close or sweep failed) closed
	// by the next Open for the same key.
	ReleaseSuperseded = "superseded"
)

// Ledger is the durable record of pool reservations, over the daemon's store.
// Every method is one statement; none is ever called under the pool mutex.
type Ledger struct {
	db *sql.DB
}

// NewLedger returns the ledger over db (migrated through 0141 (store.Migrate)).
func NewLedger(db *sql.DB) *Ledger { return &Ledger{db: db} }

// ledgerTime is how admitted_at / released_at are written: UTC, nanoseconds kept
// so a rebuilt grant carries the admission instant it was given.
func ledgerTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// Open records g as an open reservation and sets g.LedgerID.
//
// Callers only Open for a key the pool holds in memory, so an open row already
// there for that key is an orphan: a Close or a sweep that failed. It is closed
// with ReleaseSuperseded in the same transaction as the insert. Otherwise the
// partial unique index (one open row per key) would refuse every later
// admission of the key until a restart swept the row.
func (l *Ledger) Open(g *Grant) error {
	var reqW, reqM any
	if g.Requested != nil {
		reqW, reqM = g.Requested.Workers, g.Requested.MemMB
	}
	admitted := g.AdmittedAt
	if admitted.IsZero() {
		admitted = time.Now()
	}
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("ledger: open %s: %w", g.Key, err)
	}
	defer tx.Rollback() // a no-op once committed
	if _, err := tx.Exec(`UPDATE session_reservations SET released_at = ?, release_reason = ?
		WHERE slot_key = ? AND released_at IS NULL`,
		ledgerTime(time.Now()), ReleaseSuperseded, g.Key); err != nil {
		return fmt.Errorf("ledger: open %s: supersede: %w", g.Key, err)
	}
	res, err := tx.Exec(`INSERT INTO session_reservations
		(slot_key, session_uuid, kind, workers, mem_mb, budget_workers, budget_mem_mb,
		 cmd_timeout_s, requested_workers, requested_mem_mb, share_source, counts_cap, admitted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.Key, g.UUID, g.Kind, g.Share.Workers, g.Share.MemMB, g.BudgetWorkers, g.BudgetMemMB,
		int64(g.CmdTimeout/time.Second), reqW, reqM, g.Source, boolInt(g.CountsCap), ledgerTime(admitted))
	if err != nil {
		return fmt.Errorf("ledger: open %s: %w", g.Key, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("ledger: open %s: %w", g.Key, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ledger: open %s: commit: %w", g.Key, err)
	}
	g.LedgerID = id
	return nil
}

// Close marks row id released with reason. Idempotent: a row already closed keeps
// its first released_at and reason.
func (l *Ledger) Close(id int64, reason string) error {
	if _, err := l.db.Exec(`UPDATE session_reservations SET released_at = ?, release_reason = ?
		WHERE id = ? AND released_at IS NULL`, ledgerTime(time.Now()), reason, id); err != nil {
		return fmt.Errorf("ledger: close %d: %w", id, err)
	}
	return nil
}

// BindUUID records the session uuid on row id, for engines that admit before the
// uuid is known.
func (l *Ledger) BindUUID(id int64, uuid string) error {
	if _, err := l.db.Exec(`UPDATE session_reservations SET session_uuid = ? WHERE id = ?`, uuid, id); err != nil {
		return fmt.Errorf("ledger: bind uuid %d: %w", id, err)
	}
	return nil
}

// OpenByKey returns the open reservation for key, if there is one.
func (l *Ledger) OpenByKey(key string) (Grant, bool, error) {
	return l.one(`WHERE slot_key = ? AND released_at IS NULL`, key)
}

// ByUUID returns the latest reservation recorded for a session uuid, open or
// closed — what the session was admitted with, after the fact.
func (l *Ledger) ByUUID(uuid string) (Grant, bool, error) {
	return l.one(`WHERE session_uuid = ? ORDER BY id DESC LIMIT 1`, uuid)
}

// ByKeyLatest returns the latest reservation recorded for key, open or closed —
// what the last admission under that key was granted. kind narrows it to one
// session kind ("" = any): a phase run and its re-verification share the
// phaserun:<id> key, and only the former is "the phase's grant".
func (l *Ledger) ByKeyLatest(key, kind string) (Grant, bool, error) {
	if kind == "" {
		return l.one(`WHERE slot_key = ? ORDER BY id DESC LIMIT 1`, key)
	}
	return l.one(`WHERE slot_key = ? AND kind = ? ORDER BY id DESC LIMIT 1`, key, kind)
}

// CloseAllExcept closes every open row whose key is not in keys, with reason, and
// returns how many it closed. An empty keys closes every open row.
func (l *Ledger) CloseAllExcept(keys []string, reason string) (int64, error) {
	q := `UPDATE session_reservations SET released_at = ?, release_reason = ? WHERE released_at IS NULL`
	args := []any{ledgerTime(time.Now()), reason}
	if len(keys) > 0 {
		q += ` AND slot_key NOT IN (?` + strings.Repeat(",?", len(keys)-1) + `)`
		for _, k := range keys {
			args = append(args, k)
		}
	}
	res, err := l.db.Exec(q, args...)
	if err != nil {
		return 0, fmt.Errorf("ledger: sweep: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("ledger: sweep: %w", err)
	}
	return n, nil
}

// grantCols is the column list one and LatestByKeys scan, in scanGrant's order.
const grantCols = `id, slot_key, session_uuid, kind, workers, mem_mb,
		budget_workers, budget_mem_mb, cmd_timeout_s, requested_workers, requested_mem_mb,
		share_source, counts_cap, admitted_at`

// one reads a single row selected by where into a Grant.
func (l *Ledger) one(where string, args ...any) (Grant, bool, error) {
	g, err := scanGrant(l.db.QueryRow(`SELECT `+grantCols+`
		FROM session_reservations `+where, args...).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Grant{}, false, nil
	}
	if err != nil {
		return Grant{}, false, fmt.Errorf("ledger: read: %w", err)
	}
	return g, true, nil
}

// LatestByKeys is ByKeyLatest(key, kind) for many keys in ONE read: per key,
// its newest row of kind; a key with no such row is absent from the map.
//
// Why it exists (daemon-cpu-under-load phase 2): GET /api/epics asked
// ByKeyLatest once per phase — 431 statements per poll on the live store — and
// in the N = 8 loadsim profile nearly all of that time was not the lookup but
// the WAL read-lock syscalls each statement's read transaction pays to begin
// (walTryBeginRead → unixShmLock → fcntl). One statement per plan pays them
// once. idx_session_reservations_key_kind (0151) serves each key's seek.
func (l *Ledger) LatestByKeys(keys []string, kind string) (map[string]Grant, error) {
	return LatestGrantsByKeys(l.db, keys, kind)
}

// LatestGrantsByKeys is Ledger.LatestByKeys over any querier, a read
// transaction included.
func LatestGrantsByKeys(q RowQuerier, keys []string, kind string) (map[string]Grant, error) {
	out := make(map[string]Grant, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(keys)+1)
	args = append(args, kind)
	for _, k := range keys {
		args = append(args, k)
	}
	// Newest first, so the first row seen for a key is its latest.
	rows, err := q.Query(`SELECT `+grantCols+`
		FROM session_reservations
		WHERE kind = ? AND slot_key IN (?`+strings.Repeat(",?", len(keys)-1)+`)
		ORDER BY id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("ledger: read: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		g, err := scanGrant(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("ledger: read: %w", err)
		}
		if _, seen := out[g.Key]; !seen {
			out[g.Key] = g
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ledger: read: %w", err)
	}
	return out, nil
}

// scanGrant decodes one grantCols row.
func scanGrant(scan func(dest ...any) error) (Grant, error) {
	var (
		g          Grant
		timeoutS   int64
		reqW, reqM sql.NullInt64
		countsCap  int
		admitted   string
	)
	if err := scan(
		&g.LedgerID, &g.Key, &g.UUID, &g.Kind, &g.Share.Workers, &g.Share.MemMB,
		&g.BudgetWorkers, &g.BudgetMemMB, &timeoutS, &reqW, &reqM,
		&g.Source, &countsCap, &admitted); err != nil {
		return Grant{}, err
	}
	g.CmdTimeout = time.Duration(timeoutS) * time.Second
	g.CountsCap = countsCap != 0
	if reqW.Valid || reqM.Valid {
		g.Requested = &Share{Workers: int(reqW.Int64), MemMB: int(reqM.Int64)}
	}
	if t, perr := time.Parse(time.RFC3339Nano, admitted); perr == nil {
		g.AdmittedAt = t
	} else {
		log.Printf("warning: runcore: ledger: row %d (%s): unreadable admitted_at %q: %v", g.LedgerID, g.Key, admitted, perr)
	}
	return g, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
