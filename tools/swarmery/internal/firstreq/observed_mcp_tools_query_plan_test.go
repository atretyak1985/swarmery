package firstreq

import (
	"strings"
	"testing"
)

// TestObservedMCPToolsQueryPlanSeeksToolNameIndex pins the fix for phase-1
// daemon-self-cost: ObservedMCPTools ran once per project on every 30 s
// sysscan.Lint tick (internal/sysscan/harnesslint.go lintAlwaysOnBudget), and
// `tool_name LIKE 'mcp\_\_%' ESCAPE '\'` with no index on tool_name planned as
// a nested loop over every session (SEARCH events USING INDEX
// idx_events_session, once per session row) rather than a direct seek —
// profiled at ~67-76% cumulative CPU share on the live-sized copy
// (phase-1-profile-after.txt). idx_events_tool_name (migration 0145) plus the
// prefix-range rewrite below make it SEARCH events on tool_name directly: the
// mcp__ prefix matches only 3412 of ~513k rows on the live table, so the seek
// touches a tiny, bounded candidate set regardless of event table size.
func TestObservedMCPToolsQueryPlanSeeksToolNameIndex(t *testing.T) {
	db := openStore(t)
	rows, err := db.Query("EXPLAIN QUERY PLAN "+observedMCPToolsQuery, 1, "2026-01-01T00:00:00")
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var sawToolNameSearch bool
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatalf("scan plan row: %v", err)
		}
		if strings.Contains(detail, "SCAN e ") || detail == "SCAN e" {
			t.Fatalf("query plan scans events directly, want a tool_name SEARCH: %q", detail)
		}
		if strings.Contains(detail, "SEARCH e USING INDEX idx_events_tool_name") {
			sawToolNameSearch = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !sawToolNameSearch {
		t.Fatal("expected a SEARCH e USING INDEX idx_events_tool_name in the query plan")
	}
}
