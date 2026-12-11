package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// GET /api/debug/spawns is operator-only: the per-site child-process counts
// the load simulator reads (internal/spawncount).
func TestDebugSpawns_LockedWithoutSession(t *testing.T) {
	srv, _ := testServerWithDB(t)
	attachHookToken(t)
	status, body := originDo(t, srv, http.MethodGet, "/api/debug/spawns", "", "", "", "")
	if status != http.StatusUnauthorized {
		t.Fatalf("status = %d %s, want 401 without a dashboard session", status, body)
	}
}

func TestDebugSpawns_ListsPerSiteCounts(t *testing.T) {
	spawncount.Reset()
	t.Cleanup(spawncount.Reset)
	srv, _ := testServerWithDB(t)
	_, session := mintTestSession(t)

	spawncount.Add("procwatch.info")
	spawncount.Add("procwatch.info")
	spawncount.Add("worktree.git")

	status, body := originDo(t, srv, http.MethodGet, "/api/debug/spawns", "", "", session, "")
	if status != http.StatusOK {
		t.Fatalf("status = %d %s, want 200 with a dashboard session", status, body)
	}
	var got struct {
		Since string           `json:"since"`
		Total int64            `json:"total"`
		Sites map[string]int64 `json:"sites"`
		Top   []struct {
			Site  string `json:"site"`
			Count int64  `json:"count"`
		} `json:"top"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body is not JSON: %v\n%s", err, body)
	}
	if got.Total < 3 || got.Sites["procwatch.info"] < 2 || got.Sites["worktree.git"] < 1 {
		t.Errorf("counts = total %d sites %v, want ≥ 3 with procwatch.info ≥ 2 and worktree.git ≥ 1", got.Total, got.Sites)
	}
	if len(got.Top) == 0 || got.Top[0].Count < got.Top[len(got.Top)-1].Count {
		t.Errorf("top = %v, want sites ordered by count, highest first", got.Top)
	}
	if got.Since == "" {
		t.Error("since is empty: the counts need their start time to become a rate")
	}

	// Link auth proves a program, not the operator: refused like every
	// requireDashboardSession route.
	status, _ = originDo(t, srv, http.MethodGet, "/api/debug/spawns", "", "", "", "Bearer x")
	if status != http.StatusForbidden {
		t.Errorf("with an Authorization header status = %d, want 403 operator_only", status)
	}
}
