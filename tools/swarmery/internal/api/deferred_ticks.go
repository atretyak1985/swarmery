package api

// A tick made while a finished run still holds the phase document.
//
// Between the executor's exit and the end of the run's review and verification
// the daemon still writes the document on the run branch, so a dashboard write
// is refused (plan_record.go). A tick is small enough to wait instead: it is
// kept in deferred_plan_ticks (migration 0160), shown as made at once (the doc
// endpoint lays it over the text and names its line in deferredLines), and
// written through the ordinary checkbox flip once the run has let go.
//
// A tick belongs to the run whose work the operator checked. When the review
// sends the work back, the phase moves on to another run and the tick is
// dropped: the code it was made against has changed.

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// deferredTickEvery is how often waiting ticks are looked at.
const deferredTickEvery = 2 * time.Second

type deferredTick struct {
	id        int64
	taskID    int64
	runUUID   string
	docPath   string
	criterion string
	nth       int
	done      bool
	err       string
}

// errTickAlreadyMade ends a flip whose line already reads as wanted.
var errTickAlreadyMade = errors.New("api: the criterion already reads so")

// criterionKey is the text of the checkbox at lines[i] and which of the lines
// with that text it is; ok=false when the line is no checkbox.
func criterionKey(lines []string, i int) (text string, nth int, ok bool) {
	m := checkboxLineRe.FindStringSubmatch(lines[i])
	if m == nil {
		return "", 0, false
	}
	for _, l := range lines[:i] {
		if p := checkboxLineRe.FindStringSubmatch(l); p != nil && p[3] == m[3] {
			nth++
		}
	}
	return m[3], nth, true
}

// findCriterion is criterionKey's inverse: the line, or -1.
func findCriterion(lines []string, text string, nth int) int {
	for i, l := range lines {
		m := checkboxLineRe.FindStringSubmatch(l)
		if m == nil || m[3] != text {
			continue
		}
		if nth == 0 {
			return i
		}
		nth--
	}
	return -1
}

// checkboxDone reports the state of a checkbox line.
func checkboxDone(line string) bool {
	m := checkboxLineRe.FindStringSubmatch(line)
	return m != nil && m[2] != " "
}

// setCheckbox is line with its box set to done.
func setCheckbox(line string, done bool) string {
	mark := " "
	if done {
		mark = "x"
	}
	return checkboxLineRe.ReplaceAllString(line, "${1}"+mark+"${3}")
}

// runOfDoc is the current run of the phase whose document is path, "" for none.
func (h *Handler) runOfDoc(taskID int64, path string) string {
	phaseID, _, ok := h.phaseOfDoc(taskID, path)
	if !ok {
		return ""
	}
	var uuid string
	_ = h.DB.QueryRow(`SELECT COALESCE(run_session_uuid, '') FROM epic_phases WHERE id = ?`, phaseID).Scan(&uuid)
	return uuid
}

const deferredTickCols = `SELECT id, workspace_task_id, run_session_uuid, doc_path, criterion, nth, done, error
	FROM deferred_plan_ticks `

func scanDeferredTicks(rows *sql.Rows, err error) ([]deferredTick, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []deferredTick
	for rows.Next() {
		var d deferredTick
		if err := rows.Scan(&d.id, &d.taskID, &d.runUUID, &d.docPath, &d.criterion, &d.nth, &d.done, &d.err); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// withDeferredTicks lays the ticks waiting for the document at path (rel in the
// plan) over content and returns the lines they are on. Best effort: ticks that
// cannot be read leave the document as it is.
func (h *Handler) withDeferredTicks(taskID int64, path, rel, content string) (string, []int) {
	ticks, err := scanDeferredTicks(h.DB.Query(deferredTickCols+`WHERE workspace_task_id = ? AND doc_path = ? ORDER BY id`, taskID, rel))
	if err != nil {
		log.Printf("warning: api: deferred ticks of task=%d %s unreadable: %v", taskID, rel, err)
		return content, nil
	}
	if len(ticks) == 0 {
		return content, nil
	}
	run := h.runOfDoc(taskID, path)
	lines := strings.Split(content, "\n")
	var at []int
	for _, d := range ticks {
		if d.runUUID != run {
			continue
		}
		if i := findCriterion(lines, d.criterion, d.nth); i >= 0 && checkboxDone(lines[i]) != d.done {
			lines[i] = setCheckbox(lines[i], d.done)
			at = append(at, i)
		}
	}
	return strings.Join(lines, "\n"), at
}

// deferTick keeps a tick of the document at path until its run lets go of it.
// A tick back to what the document says cancels the waiting one.
func (h *Handler) deferTick(taskID int64, path, rel string, done bool, locate func(lines []string) (int, error)) (planDocResponse, error) {
	raw, origin, ok, err := h.planDocSource(context.Background(), taskID, path)
	if !ok {
		raw, err = os.ReadFile(path)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return planDocResponse{}, &planDocRefusal{status: http.StatusNotFound, msg: "doc not found"}
	}
	if err != nil {
		return planDocResponse{}, err
	}
	lines := strings.Split(string(raw), "\n")
	i, err := locate(lines)
	if err != nil {
		return planDocResponse{}, err
	}
	text, nth, ok := criterionKey(lines, i)
	if !ok {
		return planDocResponse{}, &planDocRefusal{status: http.StatusBadRequest, msg: "line is not a checkbox"}
	}
	if checkboxDone(lines[i]) == done {
		err = h.forgetDeferredTick(taskID, rel, text, nth)
	} else {
		_, err = h.DB.Exec(`INSERT INTO deferred_plan_ticks
			(workspace_task_id, run_session_uuid, doc_path, criterion, nth, done, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (workspace_task_id, run_session_uuid, doc_path, criterion, nth)
			DO UPDATE SET done = excluded.done, error = '', created_at = excluded.created_at`,
			taskID, h.runOfDoc(taskID, path), rel, text, nth, done, time.Now().UTC().Format(time.RFC3339))
	}
	if err != nil {
		return planDocResponse{}, err
	}
	publishPlanUpdated(taskID)
	content, at := h.withDeferredTicks(taskID, path, rel, string(raw))
	return planDocResponse{Path: rel, Content: content, Origin: origin, DeferredLines: at}, nil
}

// forgetDeferredTick drops the waiting tick of one criterion: a newer write of
// it has been made, or it was taken back.
func (h *Handler) forgetDeferredTick(taskID int64, rel, text string, nth int) error {
	_, err := h.DB.Exec(`DELETE FROM deferred_plan_ticks
		WHERE workspace_task_id = ? AND doc_path = ? AND criterion = ? AND nth = ?`, taskID, rel, text, nth)
	return err
}

// deferredTickPass writes the ticks whose run has let go of the document.
// free holds the runs the previous pass saw free, and the pass returns its own:
// a tick is written only for a run free on two passes in a row, because a fix
// round takes the slot again a moment after the run releases it, and an edit
// waiting in the record would hold that round's start.
func (h *Handler) deferredTickPass(free map[string]bool) map[string]bool {
	seen := map[string]bool{}
	if phaserunSvc == nil {
		return seen
	}
	ticks, err := scanDeferredTicks(h.DB.Query(deferredTickCols + `ORDER BY id`))
	if err != nil {
		log.Printf("warning: api: deferred ticks unreadable: %v", err)
		return seen
	}
	for _, d := range ticks {
		var (
			phaseID int64
			state   string
		)
		err := h.DB.QueryRow(`SELECT id, COALESCE(run_state, '') FROM epic_phases
			WHERE workspace_task_id = ? AND run_session_uuid = ?`, d.taskID, d.runUUID).Scan(&phaseID, &state)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			h.dropDeferredTick(d, "the phase has moved on to another run")
			publishPlanUpdated(d.taskID)
			continue
		case err != nil:
			log.Printf("warning: api: deferred tick %d: %v", d.id, err)
			continue
		case state == "running" || phaserunSvc.InFlight(phaseID):
			continue
		}
		seen[d.runUUID] = true
		if free[d.runUUID] {
			h.writeDeferredTick(d)
		}
	}
	return seen
}

// writeDeferredTick writes one tick through the ordinary flip, which forgets it.
func (h *Handler) writeDeferredTick(d deferredTick) {
	_, err := h.flipPlanDocCheckbox(d.taskID, d.docPath, d.done, func(lines []string) (int, error) {
		i := findCriterion(lines, d.criterion, d.nth)
		if i < 0 {
			return 0, &planDocRefusal{status: http.StatusNotFound, msg: "the criterion is no longer in the document"}
		}
		if checkboxDone(lines[i]) == d.done {
			return 0, errTickAlreadyMade
		}
		return i, nil
	})
	var refusal *planDocRefusal
	switch {
	case err == nil:
		log.Printf("api: deferred tick of task=%d %s written", d.taskID, d.docPath)
	case errors.Is(err, errTickAlreadyMade):
		h.dropDeferredTick(d, "")
		publishPlanUpdated(d.taskID)
	case errors.As(err, &refusal) && refusal.status != http.StatusConflict:
		h.dropDeferredTick(d, refusal.msg)
		publishPlanUpdated(d.taskID)
	case err.Error() != d.err:
		// Kept for the next pass; logged once per reason.
		log.Printf("warning: api: deferred tick of task=%d %s not written yet: %v", d.taskID, d.docPath, err)
		_, _ = h.DB.Exec(`UPDATE deferred_plan_ticks SET error = ? WHERE id = ?`, err.Error(), d.id)
	}
}

// dropDeferredTick removes a tick without writing it; why "" is not logged.
func (h *Handler) dropDeferredTick(d deferredTick, why string) {
	if why != "" {
		log.Printf("api: deferred tick of task=%d %s dropped: %s", d.taskID, d.docPath, why)
	}
	if _, err := h.DB.Exec(`DELETE FROM deferred_plan_ticks WHERE id = ?`, d.id); err != nil {
		log.Printf("warning: api: deferred tick %d not dropped: %v", d.id, err)
	}
}

// RunDeferredTicks writes waiting ticks until ctx ends. Ticks outlive a daemon
// restart: the first passes after boot pick them up.
func RunDeferredTicks(ctx context.Context, db *sql.DB) {
	h := &Handler{DB: db}
	tick := time.NewTicker(deferredTickEvery)
	defer tick.Stop()
	free := map[string]bool{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			free = h.deferredTickPass(free)
		}
	}
}
