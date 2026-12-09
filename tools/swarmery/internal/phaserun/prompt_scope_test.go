package phaserun

import (
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

const scopeBody = "- No blocking: lints never refuse a run.\n- No change to `[LAND]`/`[MANUAL]` lint behaviour."

// scopeDoc is a phase doc carrying an `## Out of scope` section.
const scopeDoc = "# Phase 5 — Lint\n\n## Goal\n\nx\n\n## Out of scope\n\n" + scopeBody +
	"\n\n## Acceptance Criteria\n\n- [ ] `go test ./...` passes\n\n## Completion Report\n"

// The run prompt carries the doc's `## Out of scope` body verbatim under the
// re-read heading, ahead of the phase document itself.
func TestPromptCarriesOutOfScope(t *testing.T) {
	got := BuildPromptRun("plan/phase-5.md", "phase-5.md", scopeDoc, "", "", "", "", false, runcore.Budget{})
	i := strings.Index(got, ScopeHeading)
	if i < 0 {
		t.Fatalf("prompt lacks the scope heading %q", ScopeHeading)
	}
	if !strings.Contains(got[i:], ScopeHeading+"\n"+scopeBody+"\n") {
		t.Fatalf("scope block does not carry the section body verbatim:\n%s", got[i:])
	}
	if j := strings.Index(got, "PHASE DOCUMENT ("); j < 0 || j < i {
		t.Errorf("scope block at %d, document at %d — the block belongs before the document", i, j)
	}
}

// A doc without the section renders no scope block.
func TestPromptWithoutOutOfScope(t *testing.T) {
	doc := "# Phase 1\n\n- [ ] a\n"
	if n := scopeNote(doc); n != "" {
		t.Errorf("scopeNote = %q, want empty", n)
	}
	if got := BuildPromptRun("d", "d", doc, "", "", "", "", false, runcore.Budget{}); strings.Contains(got, ScopeHeading) {
		t.Error("prompt carries a scope block for a doc without `## Out of scope`")
	}
}
