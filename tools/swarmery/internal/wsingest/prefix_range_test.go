package wsingest

import (
	"strings"
	"testing"
)

// TestPrefixRange pins the half-open byte range [lo, hi) that is equivalent to
// `file_path LIKE '<prefix>%'` under SQLite's default BINARY collation, so
// linkPlanDirEditors can seek idx_fc_path instead of scanning every row (phase
// 1 daemon-self-cost: this LIKE was costing a full index scan per task card on
// every wsingest tick — see prune/profile evidence).
func TestPrefixRange(t *testing.T) {
	cases := []struct {
		name, prefix, lo, hi string
	}{
		{"simple", "tasks/plan/", "tasks/plan/", "tasks/plan0"},
		{"trailing 0xff byte rolls over", "a\xff", "a\xff", "b"},
		{"all 0xff collapses to no upper bound", "\xff\xff", "\xff\xff", ""},
		{"empty prefix has no bound", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lo, hi := prefixRange(tc.prefix)
			if lo != tc.lo || hi != tc.hi {
				t.Errorf("prefixRange(%q) = (%q, %q), want (%q, %q)", tc.prefix, lo, hi, tc.lo, tc.hi)
			}
		})
	}
}

// TestLinkPlanDirEditorsRangeQueryPlan proves the fix at the SQL-plan level:
// the query linkPlanDirEditors runs must SEARCH idx_fc_path with a bound
// range, never SCAN the table (or any other index end to end), however many
// file_changes rows exist. Before the fix this was `file_path LIKE ? ESCAPE
// '\'`, which SQLite plans as a full SCAN using idx_fc_session (verified by
// hand against a copy of the live 20k-row table) — exactly the hotspot the
// CPU profile in phase-1-profile-before.txt attributes ~25% cumulative share
// to.
func TestLinkPlanDirEditorsRangeQueryPlan(t *testing.T) {
	db := testDB(t)
	lo, hi := prefixRange(planPrefix("/tasks/demo/plan"))
	if hi == "" {
		t.Fatalf("prefixRange(%q) unexpectedly returned no upper bound", lo)
	}
	rows, err := db.Query(linkPlanDirEditorsQuery, lo, hi)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	rows.Close()

	plan, err := db.Query("EXPLAIN QUERY PLAN "+linkPlanDirEditorsQuery, lo, hi)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer plan.Close()
	var sawSeek bool
	for plan.Next() {
		var id, parent, notused int
		var detail string
		if err := plan.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatalf("scan plan row: %v", err)
		}
		if strings.Contains(detail, "SCAN") {
			t.Fatalf("query plan contains a full SCAN, want only an indexed SEARCH: %q", detail)
		}
		if strings.Contains(detail, "SEARCH") && strings.Contains(detail, "idx_fc_path") {
			sawSeek = true
		}
	}
	if !sawSeek {
		t.Fatal("expected a SEARCH ... USING INDEX idx_fc_path in the query plan")
	}
}
