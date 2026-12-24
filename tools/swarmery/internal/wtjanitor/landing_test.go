package wtjanitor

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// seedLanding stores one plan phase whose run branch is branch.
func seedLanding(t *testing.T, db *sql.DB, branch, landing, runState string, archived bool) {
	t.Helper()
	var archivedAt any
	if archived {
		archivedAt = "2026-08-04T00:00:00Z"
	}
	res, err := db.Exec(`INSERT INTO tasks (project_id, title, prompt, created_at, source, archived_at)
		VALUES (1, 'Plan', 'goal', '2026-08-01T00:00:00Z', 'workspace', ?)`, archivedAt)
	if err != nil {
		t.Fatalf("seed task: %v", err)
	}
	taskID, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO epic_phases (workspace_task_id, seq, name, doc_path, run_branch, landing_state, run_state)
		VALUES (?, 1, 'Phase', '/plan/phase-1.md', ?, ?, ?)`, taskID, branch, landing, runState); err != nil {
		t.Fatalf("seed phase: %v", err)
	}
}

var landingCases = []struct {
	name, landing, runState string
	archived, keep          bool
}{
	{"pr open", "pr_open", "done", false, true},
	{"pushed", "pushed", "done", false, true},
	{"returned to the agent", "returned", "running", false, true},
	{"done and not pushed yet", "none", "done", false, true},
	{"merged", "merged", "done", false, false},
	{"never finished", "none", "failed", false, false},
	{"pr open on an archived plan", "pr_open", "done", true, false},
}

// A pushed run branch with no worktree has no commit of its own (origin holds
// them all), and neither does one another phase is stacked on. While its change
// request is open the autopilot still merges at its local tip.
func TestSweepBranches_KeepsABranchThatAwaitsItsLanding(t *testing.T) {
	const branch = "swarm/phase-7"
	for _, holder := range []string{"pushed", "stacked"} {
		for _, tc := range landingCases {
			t.Run(holder+"/"+tc.name, func(t *testing.T) {
				repo, run := testRepo(t)
				run("checkout", "-qb", branch)
				write(t, filepath.Join(repo, "f.md"), "work\n")
				run("add", "f.md")
				run("commit", "-qm", "phase work")
				run("checkout", "-q", "main")
				if holder == "pushed" {
					run("update-ref", "refs/remotes/origin/"+branch, branch)
				} else {
					run("branch", "feat/holds-the-commits", branch)
				}

				db := testDB(t)
				if _, err := db.Exec(`UPDATE projects SET path = ? WHERE id = 1`, repo); err != nil {
					t.Fatal(err)
				}
				seedLanding(t, db, branch, tc.landing, tc.runState, tc.archived)
				s := &Service{DB: db, Git: RepoGit{}, Live: noLive{},
					Remover: NewRealRemover(&worktree.Manager{Git: worktree.ExecGit{}})}
				if _, err := s.Sweep(false); err != nil {
					t.Fatalf("Sweep: %v", err)
				}
				if kept := run("branch", "--list", branch) != ""; kept != tc.keep {
					t.Errorf("branch kept = %v, want %v", kept, tc.keep)
				}
			})
		}
	}
}

// The checkout of a finished phase still goes; only its branch stays.
func TestSweep_RemovesTheWorktreeButKeepsABranchThatAwaitsItsLanding(t *testing.T) {
	for _, tc := range landingCases {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t)
			wt := Worktree{Path: "/home/u/.swarmery/worktrees/repo/phase-7", Branch: "swarm/phase-7",
				NewestMTime: time.Date(2026, 8, 5, 9, 0, 0, 0, time.UTC)}
			seedLanding(t, db, wt.Branch, tc.landing, tc.runState, tc.archived)
			rem := &recordingRemover{}
			s := svc(t, db, &stubInspector{wts: []Worktree{wt}}, rem, idleLive{})
			s.DaemonRoot = "/home/u/.swarmery/worktrees"
			if _, err := s.Sweep(false); err != nil {
				t.Fatalf("Sweep: %v", err)
			}
			if len(rem.removed) != 1 {
				t.Errorf("removed = %v, want the worktree gone", rem.removed)
			}
			if kept := len(rem.branches) == 0; kept != tc.keep {
				t.Errorf("branch kept = %v, want %v", kept, tc.keep)
			}
		})
	}
}

// A landing that cannot be read is not proof that the branch is disposable.
func TestSweep_KeepsTheBranchWhenItsLandingCannotBeRead(t *testing.T) {
	db := testDB(t)
	if _, err := db.Exec(`ALTER TABLE epic_phases RENAME TO epic_phases_gone`); err != nil {
		t.Fatal(err)
	}
	rem := &recordingRemover{}
	if _, err := svc(t, db, &stubInspector{wts: []Worktree{sweepable()}}, rem, idleLive{}).Sweep(false); err != nil {
		t.Fatalf("Sweep: %v", err)
	}
	if len(rem.removed) != 1 || len(rem.branches) != 0 {
		t.Errorf("removed = %v, branches = %v; want the worktree gone and the branch kept", rem.removed, rem.branches)
	}
}
