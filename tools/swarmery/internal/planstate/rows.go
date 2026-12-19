package planstate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// plan_prs.state values (migration 0155).
const (
	rowOpening = "opening"
	rowOpen    = "open"
	rowMerged  = "merged"
	rowClosed  = "closed"
	rowFailed  = "failed"
)

// prRow is one plan_prs row.
type prRow struct {
	id       int64
	taskID   int64
	repo     string
	planID   string
	branch   string
	state    string
	prNumber int
	prURL    string
	provider string
	worktree string
	attic    string
	err      string
}

const prRowColumns = `id, COALESCE(task_id, 0), repo_root, plan_id, branch, state, COALESCE(pr_number, 0),
	COALESCE(pr_url, ''), COALESCE(provider, ''), COALESCE(worktree, ''), COALESCE(attic, ''), COALESCE(error, '')`

func scanPRRow(sc interface{ Scan(...any) error }) (prRow, error) {
	var r prRow
	err := sc.Scan(&r.id, &r.taskID, &r.repo, &r.planID, &r.branch, &r.state, &r.prNumber,
		&r.prURL, &r.provider, &r.worktree, &r.attic, &r.err)
	return r, err
}

// latestRows is the newest plan_prs row of every plan of repo, keyed by
// plan_id. A nil db has none.
func latestRows(ctx context.Context, db *sql.DB, repo string) (map[string]prRow, error) {
	out := map[string]prRow{}
	if db == nil {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT `+prRowColumns+` FROM plan_prs
		WHERE repo_root = ? ORDER BY id`, repo)
	if err != nil {
		return nil, fmt.Errorf("planstate: read plan_prs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanPRRow(rows)
		if err != nil {
			return nil, fmt.Errorf("planstate: read plan_prs: %w", err)
		}
		out[r.planID] = r // ascending ids: the newest wins
	}
	return out, rows.Err()
}

// latestRow is the newest plan_prs row of plan id in repo; ok=false when none.
func latestRow(ctx context.Context, db *sql.DB, repo, id string) (prRow, bool, error) {
	if db == nil {
		return prRow{}, false, nil
	}
	r, err := scanPRRow(db.QueryRowContext(ctx, `SELECT `+prRowColumns+` FROM plan_prs
		WHERE repo_root = ? AND plan_id = ? ORDER BY id DESC LIMIT 1`, repo, id))
	if errors.Is(err, sql.ErrNoRows) {
		return prRow{}, false, nil
	}
	if err != nil {
		return prRow{}, false, fmt.Errorf("planstate: read plan_prs: %w", err)
	}
	return r, true, nil
}

// openRows lists every plan_prs row in state open, oldest check first.
func openRows(ctx context.Context, db *sql.DB) ([]prRow, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+prRowColumns+` FROM plan_prs
		WHERE state = ? ORDER BY checked_at IS NOT NULL, checked_at, id`, rowOpen)
	if err != nil {
		return nil, fmt.Errorf("planstate: read open plan PRs: %w", err)
	}
	defer rows.Close()
	var out []prRow
	for rows.Next() {
		r, err := scanPRRow(rows)
		if err != nil {
			return nil, fmt.Errorf("planstate: read open plan PRs: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int) any {
	if n <= 0 {
		return nil
	}
	return n
}

// insertRow records an attempt; returns its id. A nil db records nothing (0).
func insertRow(ctx context.Context, db *sql.DB, r prRow, at time.Time) (int64, error) {
	if db == nil {
		return 0, nil
	}
	res, err := db.ExecContext(ctx, `INSERT INTO plan_prs
		(task_id, repo_root, plan_id, branch, state, pr_number, pr_url, provider, worktree, attic, error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullInt64(r.taskID), r.repo, r.planID, r.branch, r.state, nullInt(r.prNumber), nullStr(r.prURL),
		nullStr(r.provider), nullStr(r.worktree), nullStr(r.attic), nullStr(r.err), ts(at), ts(at))
	if err != nil {
		return 0, fmt.Errorf("planstate: record plan PR: %w", err)
	}
	return res.LastInsertId()
}

// updateRow writes every mutable column of r back.
func updateRow(ctx context.Context, db *sql.DB, r prRow, at time.Time) error {
	if db == nil || r.id == 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx, `UPDATE plan_prs
		SET task_id = ?, plan_id = ?, state = ?, pr_number = ?, pr_url = ?, provider = ?, worktree = ?,
		    attic = ?, error = ?, updated_at = ?
		WHERE id = ?`,
		nullInt64(r.taskID), r.planID, r.state, nullInt(r.prNumber), nullStr(r.prURL), nullStr(r.provider),
		nullStr(r.worktree), nullStr(r.attic), nullStr(r.err), ts(at), r.id); err != nil {
		return fmt.Errorf("planstate: update plan PR %d: %w", r.id, err)
	}
	return nil
}

func nullInt64(n int64) any {
	if n <= 0 {
		return nil
	}
	return n
}
