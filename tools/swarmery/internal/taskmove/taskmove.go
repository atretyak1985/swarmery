// Package taskmove moves an indexed plan without losing what the daemon knows
// about it: the stored paths that point into the plan's dir follow it to a new
// place, and a plan that gets a new id keeps its task row — phases, runs,
// decisions, revisions — under the new external id, with the old one recorded
// in task_aliases so every link minted under it keeps resolving.
//
// Two callers share it: `swarmery migrate-plans` (internal/planmigrate), which
// moves workspace plans into specs/, and internal/planstate, which moves a
// specs/ plan between the operator's checkout, its plan branch's working copy
// and the default branch's mirror, and renumbers it on a number clash.
//
// Every function takes the caller's transaction and touches the database only:
// moving the files is the caller's business. Imports database/sql only, so any
// package can use it without an import cycle.
package taskmove

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"time"
)

// PathColumns are the columns that store an absolute path into a task's plan
// dir — every one of them must follow a move, or the moved plan's phases,
// reviews and evidence lose their rows.
var PathColumns = []struct{ Table, Column string }{
	{"tasks", "workspace_dir"},         // a card's micro-plan dir
	{"task_artifacts", "path"},         // the plan dir; retro / ORCHESTRATION / agents.md files
	{"epic_phases", "doc_path"},        // each phase doc; with the task, the phase row's key
	{"plan_revisions", "plan_dir"},     // the plan dir a staged revision applies to
	{"planning_sessions", "plan_dir"},  // the dir the wizard saved
	{"planning_critiques", "plan_dir"}, // the plan dir the critic read
	{"phase_reopens", "doc_path"},      // the reopened phase's doc
	{"review_blocks", "doc_path"},      // review rounds, keyed by doc
	{"review_findings", "doc_path"},    // review findings, keyed by doc
	{"decision_evidence", "doc_path"},  // decision evidence, keyed by doc
}

// RewritePaths moves every stored path under old to the same place under new
// (old itself too when exact is set).
func RewritePaths(tx *sql.Tx, old, new string, exact bool) error {
	sep := string(filepath.Separator)
	oldSep, newSep := old+sep, new+sep
	for _, c := range PathColumns {
		q := fmt.Sprintf(`UPDATE %[1]s SET %[2]s = ? || substr(%[2]s, length(?) + 1)
			WHERE substr(%[2]s, 1, length(?)) = ?`, c.Table, c.Column)
		if _, err := tx.Exec(q, newSep, oldSep, oldSep, oldSep); err != nil {
			return fmt.Errorf("rewrite %s.%s: %w", c.Table, c.Column, err)
		}
	}
	if exact {
		return RewriteExact(tx, old, new)
	}
	return nil
}

// RewriteExact moves every stored path equal to old (with or without a
// trailing separator) to new.
func RewriteExact(tx *sql.Tx, old, new string) error {
	sep := string(filepath.Separator)
	for _, c := range PathColumns {
		q := fmt.Sprintf(`UPDATE %[1]s SET %[2]s = CASE WHEN %[2]s = ? THEN ? ELSE ? END
			WHERE %[2]s IN (?, ?)`, c.Table, c.Column)
		if _, err := tx.Exec(q, old, new, new+sep, old, old+sep); err != nil {
			return fmt.Errorf("rewrite %s.%s: %w", c.Table, c.Column, err)
		}
	}
	return nil
}

// Rename names one task's new id.
type Rename struct {
	TaskID      int64  // tasks.id; 0 = never indexed, nothing to rename
	WorkspaceID int64  // the workspaces row the task is filed under
	OldID       string // the external id it had
	NewID       string // the external id it gets
	At          time.Time
}

// RenameTask gives the indexed task its new id in place — its id, phases,
// runs, decisions and revisions all stay — and records the old id as an alias.
// A session pinned to the plan by its external id follows the rename.
func RenameTask(tx *sql.Tx, r Rename) error {
	if r.TaskID == 0 {
		return nil // never indexed: the next scan files the plan fresh
	}
	at := r.At
	if at.IsZero() {
		at = time.Now()
	}
	if _, err := tx.Exec(`UPDATE tasks SET external_id = ? WHERE id = ?`, r.NewID, r.TaskID); err != nil {
		return fmt.Errorf("rename task %d to %s: %w", r.TaskID, r.NewID, err)
	}
	if _, err := tx.Exec(`INSERT INTO task_aliases (workspace_id, alias, task_id, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(workspace_id, alias) DO UPDATE SET task_id = excluded.task_id, created_at = excluded.created_at`,
		r.WorkspaceID, r.OldID, r.TaskID, at.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("record alias %s: %w", r.OldID, err)
	}
	if _, err := tx.Exec(`UPDATE session_plan SET task_id = ? WHERE task_id = ?`, r.NewID, r.OldID); err != nil {
		return fmt.Errorf("session_plan: %w", err)
	}
	return nil
}
