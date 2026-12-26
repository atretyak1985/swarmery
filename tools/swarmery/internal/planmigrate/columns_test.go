package planmigrate

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// notPlanPaths are the path-named columns that never hold a path into a task
// dir, with the reason the move leaves them alone.
var notPlanPaths = map[string]string{
	"projects.path":                      "the project checkout",
	"workspaces.root_path":               "the namespace dir; the scanner rewrites it",
	"workspaces.code_path":               "the project checkout; the scanner rewrites it",
	"agents.file_path":                   "system registry (~/.claude, plugins)",
	"commands.file_path":                 "system registry (~/.claude, plugins)",
	"skills.dir_path":                    "system registry (~/.claude, plugins)",
	"mods.dir":                           "a plugin root",
	"agent_change_proposals.agent_path":  "repo-relative agent file",
	"agent_change_proposals.target_path": "repo-relative skill file",
	"deferred_plan_ticks.doc_path":       "plan-dir-relative",
	"file_changes.file_path":             "a session's edit history — telemetry, never rewritten",
	"file_offsets.file_path":             "a transcript's ingest offset",
	"handoffs.path":                      "~/.swarmery/handoffs brief",
	"lesson_promotions.area_dir":         "repo-relative dir",
	"lesson_promotions.file_path":        "repo-relative CLAUDE.md",
	"link_claims.path":                   "a live swarm claim on a code path",
	"plan_revision_files.doc_path":       "plan-dir-relative",
	"session_runtime.node_path":          "a runtime binary",
	"session_runtime.path_source":        "where the runtime path came from",
	"session_runtime.path_head":          "the runtime's PATH head",
	"tasks.worktree_path":                "a board task's worktree checkout",
	"worktree_cleanup_proposals.path":    "a worktree checkout",
	"worktree_sweeps.path":               "a worktree checkout",
}

var pathNameRe = regexp.MustCompile(`(^|_)(path|dir)(_|$)`)

// A migration that adds a column storing a path must say whether a moved plan
// rewrites it: every path-named column is in pathColumns or notPlanPaths.
func TestEveryPathColumnIsRewrittenOrExempt(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rewritten := map[string]bool{}
	for _, c := range pathColumns {
		rewritten[c.table+"."+c.column] = true
	}
	rows, err := db.Query(`SELECT m.name, p.name FROM sqlite_master m JOIN pragma_table_info(m.name) p
		WHERE m.type = 'table' ORDER BY m.name, p.cid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var table, col string
		if err := rows.Scan(&table, &col); err != nil {
			t.Fatal(err)
		}
		key := table + "." + col
		seen[key] = true
		if !pathNameRe.MatchString(col) {
			continue
		}
		if !rewritten[key] && notPlanPaths[key] == "" {
			t.Errorf("%s stores a path: add it to pathColumns (apply.go) when it can point into a task dir, "+
				"or to notPlanPaths with the reason it cannot", key)
		}
	}
	for key := range rewritten {
		if !seen[key] {
			t.Errorf("pathColumns names %s, which the schema does not have", key)
		}
	}
	for key := range notPlanPaths {
		if !seen[key] {
			t.Errorf("notPlanPaths names %s, which the schema does not have", key)
		}
	}
}
