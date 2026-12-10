package api

import (
	"os"
	"path/filepath"
	"testing"
)

// The Needs-you land card's count: the reviewers' implicit decisions the doc
// leaves undeclared; 0 for a missing or unreadable doc.
func TestUndeclaredDecisionCount(t *testing.T) {
	doc := "# Phase 2\n\n## Review\n\n```yaml\nkind: review\nround: 1\nverdict: PASS\nfindings: []\nimplicit_decisions:\n" +
		"  - {what: \"204 on empty\", file: src/export/handler.ts, line: 44}\n" +
		"  - {what: \"bucket auto-created\", file: src/export/writer.ts, line: 88}\n```\n\n" +
		"## Completion Report\n\nShipped.\n\n**Decisions not in the doc**\n- 204 on an empty export — src/export/handler.ts:41\n"
	p := filepath.Join(t.TempDir(), "phase-2.md")
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := undeclaredDecisionCount(p); got != 1 {
		t.Fatalf("count = %d, want 1", got)
	}
	if got := undeclaredDecisionCount(filepath.Join(t.TempDir(), "missing.md")); got != 0 {
		t.Fatalf("missing doc: count = %d, want 0", got)
	}
	if got := undeclaredDecisionCount(""); got != 0 {
		t.Fatalf("no path: count = %d, want 0", got)
	}
}
