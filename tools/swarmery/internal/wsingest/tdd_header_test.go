package wsingest

import (
	"strings"
	"testing"
)

// `**TDD:** off — <reason>` is what the planner writes on a phase that changes
// no behaviour and what the `tdd-off` answer writes: the first word is the
// value, the rest is for the reader.
func TestParseTDDReadsTheValueBeforeAReason(t *testing.T) {
	for doc, want := range map[string]string{
		"# P\n**TDD:** off — docs only, no behaviour changes\n": TDDOff,
		"# P\n**TDD:** off — operator, D-7\n":                   TDDOff,
		"# P\n**TDD:** off - version bump\n":                    TDDOff,
		"# P\n**TDD:** on — the default for behaviour phases\n": TDDOn,
		"# P\n| **TDD** | off — operator, D-7 |\n":              TDDOff,
		// Still not a value: a sentence that merely starts with a letter.
		"# P\n**TDD:** sometimes — when it suits\n": TDDOff,
	} {
		if got := ParseTDD(doc); got != want {
			t.Errorf("ParseTDD(%q) = %q, want %q", doc, got, want)
		}
	}
}

// SetTDDOff rewrites the header row in place — the same row ParseTDD reads —
// and adds one when the doc never declared it, so the answer is always visible
// in the document the next run reads.
func TestSetTDDOff(t *testing.T) {
	const prompt = "\n## Copy-paste Agent Prompt\n\n**TDD:** on\n"
	for _, tc := range []struct {
		name string
		doc  string
		want string
	}{
		{
			name: "plain row",
			doc:  "# Phase 1\nStatus: Pending\n**Verify:** normal\n**TDD:** on\n" + prompt,
			want: "# Phase 1\nStatus: Pending\n**Verify:** normal\n**TDD:** off — operator, D-7\n" + prompt,
		},
		{
			name: "table row",
			doc:  "# Phase 1\n| **TDD** | on |\n" + prompt,
			want: "# Phase 1\n| **TDD** | off — operator, D-7 |\n" + prompt,
		},
		{
			name: "no row: one is added to the header block",
			doc:  "# Phase 1\nStatus: Pending\n" + prompt,
			want: "# Phase 1\nStatus: Pending\n**TDD:** off — operator, D-7\n" + prompt,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := SetTDDOff(tc.doc, "operator, D-7")
			if got != tc.want {
				t.Fatalf("SetTDDOff =\n%s\nwant\n%s", got, tc.want)
			}
			if ParseTDD(got) != TDDOff {
				t.Fatalf("the rewritten doc still opts in:\n%s", got)
			}
			// The quoted line in the embedded prompt is someone else's phase.
			if !strings.Contains(got, prompt) {
				t.Fatalf("the embedded prompt was edited:\n%s", got)
			}
		})
	}
}

// SC-10: `**TDD:** on` in a project that declares no suites is a claim nothing
// can check, and the plan view says so before the phase runs.
func TestLintTDDWithoutSuites(t *testing.T) {
	const on = "# Phase 1\nStatus: Pending\n**TDD:** on\n\n## Acceptance Criteria\n\n- [ ] a\n"
	got := LintTDDWithoutSuites(on, false)
	if LintTDDWithoutSuitesCode != "tdd_without_suites" {
		t.Fatalf("LintTDDWithoutSuitesCode = %q, want tdd_without_suites", LintTDDWithoutSuitesCode)
	}
	if len(got) != 1 || got[0].Code != LintTDDWithoutSuitesCode ||
		!strings.Contains(got[0].Message, "tdd.suites") {
		t.Fatalf("lints = %+v, want one tdd_without_suites naming tdd.suites", got)
	}
	if got := LintTDDWithoutSuites(on, true); len(got) != 0 {
		t.Errorf("a project with suites is linted: %+v", got)
	}
	if got := LintTDDWithoutSuites(strings.Replace(on, "**TDD:** on", "**TDD:** off — docs only", 1), false); len(got) != 0 {
		t.Errorf("an opted-out doc is linted: %+v", got)
	}
	// History is not linted, as LintPhaseDoc treats it.
	done := on + "\n## Completion Report\n\nShipped the schema in internal/store/migrations/0001.sql.\n"
	if got := LintTDDWithoutSuites(done, false); len(got) != 0 {
		t.Errorf("a finished doc is linted: %+v", got)
	}
}
