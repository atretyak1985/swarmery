package sysscan

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// lintUnusedMCPServers runs on every sysscan.Lint tick. Its 30-day MCP-call
// read used `tool_name LIKE 'mcp\_\_%' ESCAPE '\'`, which no index serves, so
// it planned as a walk over EVERY session's last-30-day events through
// idx_events_session, reading each fat events row just to test its tool_name
// (≈ 9 % of the daemon's sqlite samples in the N = 8 loadsim profile,
// daemon-cpu-under-load phase 2). The prefix range seeks idx_events_tool_name
// instead: mcp__ calls are well under 1 % of events.
func TestUnusedMCPCallsQuerySeeksToolNameIndex(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("EXPLAIN QUERY PLAN " + unusedMCPCallsQuery)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	got := plan.String()
	if !strings.Contains(got, "SEARCH e USING INDEX idx_events_tool_name") {
		t.Errorf("want a SEARCH of events on idx_events_tool_name — plan:\n%s", got)
	}
	if strings.Contains(got, "SCAN e") || strings.Contains(got, "idx_events_session") {
		t.Errorf("events are walked per session or scanned — plan:\n%s", got)
	}
}
