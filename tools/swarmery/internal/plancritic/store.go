package plancritic

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Critique statuses (planning_critiques.status).
const (
	StatusRunning   = "running"
	StatusDone      = "done"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// interruptedDetail is the reason a critic the daemon lost on a restart carries.
const interruptedDetail = "the daemon restarted while the critic ran; run it again"

// Row is one planning_critiques row.
type Row struct {
	ID          int64   `json:"id"`
	WizardID    int64   `json:"wizardId"`
	SessionUUID string  `json:"sessionUuid"`
	Status      string  `json:"status"`
	Points      []Point `json:"points"`
	NotChecked  string  `json:"notChecked"`
	RawReply    string  `json:"rawReply"`
	Detail      string  `json:"detail"`
	PlanDir     string  `json:"planDir"`
	PlanHash    string  `json:"planHash"`
	Taken       []int   `json:"taken"`
	CreatedAt   string  `json:"createdAt"`
	FinishedAt  string  `json:"finishedAt,omitempty"`
}

// insertRunning adds a running critique. The unique partial index refuses a
// second running row for the same wizard; that refusal is ErrRunning.
func insertRunning(db *sql.DB, wizardID int64, uuid, planDir, hash, now string) (int64, error) {
	res, err := db.Exec(`INSERT INTO planning_critiques(wizard_id, session_uuid, status, plan_dir, plan_hash, created_at)
		VALUES(?, ?, 'running', ?, ?, ?)`, wizardID, uuid, planDir, hash, now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return 0, ErrRunning
		}
		return 0, fmt.Errorf("insert critique: %w", err)
	}
	return res.LastInsertId()
}

// outcome is what finish writes over a running row.
type outcome struct {
	status   string
	critique Critique
	rawReply string
	detail   string
}

// finish settles a running critique. It is a compare-and-set on
// status='running', so a late reply never overwrites cancelled (or the failed of
// FailInterrupted). It reports whether the row changed.
func finish(db *sql.DB, id int64, o outcome, now string) (bool, error) {
	var points any // NULL unless done
	if o.status == StatusDone {
		b, err := json.Marshal(o.critique.Points)
		if err != nil {
			return false, err
		}
		points = string(b)
	}
	res, err := db.Exec(`UPDATE planning_critiques
		SET status = ?, points = ?, not_checked = ?, raw_reply = ?, detail = ?, finished_at = ?
		WHERE id = ? AND status = 'running'`,
		o.status, points, o.critique.NotChecked, o.rawReply, o.detail, now, id)
	if err != nil {
		return false, fmt.Errorf("finish critique %d: %w", id, err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// cancelRunning stamps the wizard's running critique cancelled and reports
// whether there was one.
func cancelRunning(db *sql.DB, wizardID int64, now string) (bool, error) {
	res, err := db.Exec(`UPDATE planning_critiques SET status = 'cancelled', finished_at = ?
		WHERE wizard_id = ? AND status = 'running'`, now, wizardID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// failInterrupted fails every running critique: at daemon start none of them
// has a process any more.
func failInterrupted(db *sql.DB, now string) (int64, error) {
	res, err := db.Exec(`UPDATE planning_critiques SET status = 'failed', detail = ?, finished_at = ?
		WHERE status = 'running'`, interruptedDetail, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// newest reads the wizard's newest critique; (nil, nil) when it has none.
func newest(db *sql.DB, wizardID int64) (*Row, error) {
	var (
		r          Row
		points     sql.NullString
		taken      string
		finishedAt sql.NullString
	)
	err := db.QueryRow(`SELECT id, wizard_id, session_uuid, status, points, not_checked, raw_reply, detail,
			plan_dir, plan_hash, taken, created_at, finished_at
		FROM planning_critiques WHERE wizard_id = ? ORDER BY id DESC LIMIT 1`, wizardID).Scan(
		&r.ID, &r.WizardID, &r.SessionUUID, &r.Status, &points, &r.NotChecked, &r.RawReply, &r.Detail,
		&r.PlanDir, &r.PlanHash, &taken, &r.CreatedAt, &finishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read critique: %w", err)
	}
	r.FinishedAt = finishedAt.String
	if points.Valid && points.String != "" {
		if err := json.Unmarshal([]byte(points.String), &r.Points); err != nil {
			return nil, fmt.Errorf("critique %d points: %w", r.ID, err)
		}
	}
	if err := json.Unmarshal([]byte(taken), &r.Taken); err != nil {
		return nil, fmt.Errorf("critique %d taken: %w", r.ID, err)
	}
	if r.Taken == nil {
		r.Taken = []int{}
	}
	return &r, nil
}

// MarkTaken records the 1-based point numbers the operator sent back (AD-9),
// sorted and without duplicates. A number below 1 is refused.
func MarkTaken(db *sql.DB, id int64, nums []int) error {
	clean := make([]int, 0, len(nums))
	for _, n := range nums {
		if n < 1 {
			return fmt.Errorf("point number %d is below 1", n)
		}
		clean = append(clean, n)
	}
	slices.Sort(clean)
	clean = slices.Compact(clean)
	b, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	res, err := db.Exec(`UPDATE planning_critiques SET taken = ? WHERE id = ?`, string(b), id)
	if err != nil {
		return fmt.Errorf("mark taken on critique %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("critique %d: %w", id, sql.ErrNoRows)
	}
	return nil
}

// HasCritique reports whether the wizard has any critique row, in any status.
// The automatic start at the first close of the plan stage reads it, so a
// returned and rewritten plan — or a daemon restart — never starts another.
func (s *Service) HasCritique(wizardID int64) (bool, error) {
	var one int
	err := s.DB.QueryRow(`SELECT 1 FROM planning_critiques WHERE wizard_id = ? LIMIT 1`, wizardID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read critiques of wizard %d: %w", wizardID, err)
	}
	return true, nil
}
