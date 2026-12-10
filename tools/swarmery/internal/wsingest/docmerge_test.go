package wsingest

import (
	"reflect"
	"strings"
	"testing"
)

// mergeBase is the phase doc as it was lent: what both the workspace and the
// executor's copy started from.
const mergeBase = `# Phase 7 — Widgets
Status: Pending
**Repo:** ` + "`app`" + ` · **Depends on:** 3

## Goal

Ship the widget.

## Implementation Details

Use the widget API.

` + "```md" + `
## Goal
this heading is inside a fence and must not split the doc
` + "```" + `

## Acceptance Criteria

- [ ] widget renders
- [ ] widget saves
- [ ] [LAND] phase PR merged

## Decisions

## Completion Report
`

// edit replaces old with new in s exactly once, failing the test when old is
// absent — a fixture typo must not turn a case into a no-op.
func edit(t *testing.T, s, old, new string) string {
	t.Helper()
	if !strings.Contains(s, old) {
		t.Fatalf("fixture: %q not found in\n%s", old, s)
	}
	return strings.Replace(s, old, new, 1)
}

// executorTicks is what an executor typically returns: both executable
// criteria ticked, the Status line moved and a Completion Report written.
func executorTicks(t *testing.T, s string) string {
	t.Helper()
	s = edit(t, s, "- [ ] widget renders", "- [x] widget renders")
	s = edit(t, s, "- [ ] widget saves", "- [x] widget saves")
	s = edit(t, s, "Status: Pending", "Status: Done")
	return edit(t, s, "## Completion Report\n", "## Completion Report\n\nShipped the widget.\n")
}

func TestMergeReturned(t *testing.T) {
	t.Run("workspace unchanged returns the executor's copy verbatim", func(t *testing.T) {
		returned := executorTicks(t, mergeBase)
		out, res := MergeReturned(mergeBase, mergeBase, returned)
		if res.Outcome != MergeClean {
			t.Fatalf("outcome = %q, want %q", res.Outcome, MergeClean)
		}
		if out != returned {
			t.Fatalf("out differs from the returned copy:\n%s", out)
		}
	})

	t.Run("a D-n line added in the workspace survives the executor's ticks", func(t *testing.T) {
		ws := edit(t, mergeBase, "## Decisions\n", "## Decisions\n\n- **D-1** (stop: test-first) — the check failed → accept\n")
		returned := executorTicks(t, mergeBase)
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeMerged {
			t.Fatalf("outcome = %q, want %q (conflicts %v)", res.Outcome, MergeMerged, res.Conflicts)
		}
		for _, want := range []string{
			"- **D-1** (stop: test-first) — the check failed → accept",
			"- [x] widget renders",
			"- [x] widget saves",
			"- [ ] [LAND] phase PR merged",
			"Status: Done",
			"Shipped the widget.",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("merged doc lost %q:\n%s", want, out)
			}
		}
	})

	t.Run("an operator's rewording keeps the workspace label and the executor's tick", func(t *testing.T) {
		ws := edit(t, mergeBase, "- [ ] widget saves", "- [ ] widget saves to disk within 1 s")
		returned := executorTicks(t, mergeBase)
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeMerged {
			t.Fatalf("outcome = %q, want %q (conflicts %v)", res.Outcome, MergeMerged, res.Conflicts)
		}
		if !strings.Contains(out, "- [x] widget saves to disk within 1 s\n") {
			t.Errorf("the reworded criterion lost its label or its tick:\n%s", out)
		}
		if strings.Contains(out, "- [x] widget saves\n") || strings.Contains(out, "- [ ] widget saves\n") {
			t.Errorf("the old label came back:\n%s", out)
		}
		if !strings.Contains(out, "- [x] widget renders") {
			t.Errorf("the executor's other tick was lost:\n%s", out)
		}
	})

	t.Run("an operator-added criterion stays unticked", func(t *testing.T) {
		ws := edit(t, mergeBase, "- [ ] widget saves\n", "- [ ] widget saves\n- [ ] widget has a11y labels\n")
		returned := executorTicks(t, mergeBase)
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeMerged {
			t.Fatalf("outcome = %q, want %q (conflicts %v)", res.Outcome, MergeMerged, res.Conflicts)
		}
		want := "- [x] widget renders\n- [x] widget saves\n- [ ] widget has a11y labels\n- [ ] [LAND] phase PR merged\n"
		if !strings.Contains(out, want) {
			t.Errorf("criteria = want\n%s\ngot doc:\n%s", want, out)
		}
	})

	t.Run("both sides editing Goal differently is a conflict naming Goal", func(t *testing.T) {
		ws := edit(t, mergeBase, "Ship the widget.", "Ship the widget behind a flag.")
		returned := executorTicks(t, edit(t, mergeBase, "Ship the widget.", "Ship the widget and the gadget."))
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeConflict {
			t.Fatalf("outcome = %q, want %q", res.Outcome, MergeConflict)
		}
		if !reflect.DeepEqual(res.Conflicts, []string{"Goal"}) {
			t.Errorf("conflicts = %v, want [Goal]", res.Conflicts)
		}
		if out != "" {
			t.Errorf("a conflict must produce no text, got:\n%s", out)
		}
	})

	t.Run("a ## line inside a code fence does not split the doc", func(t *testing.T) {
		// The workspace edits the prose above the fence, the executor the text
		// under the fenced "## Goal" line. Both are inside Implementation
		// Details, so it is a conflict there; split on the fenced line, the two
		// edits would land in different sections and merge silently.
		ws := edit(t, mergeBase, "Use the widget API.", "Use the widget API v2.")
		returned := executorTicks(t, edit(t, mergeBase, "this heading is inside a fence", "this heading sits inside a fence"))
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeConflict {
			t.Fatalf("outcome = %q, want %q:\n%s", res.Outcome, MergeConflict, out)
		}
		if !reflect.DeepEqual(res.Conflicts, []string{"Implementation Details"}) {
			t.Errorf("conflicts = %v, want [Implementation Details]", res.Conflicts)
		}
		// And one side alone editing inside the fence merges cleanly.
		out, res = MergeReturned(mergeBase, edit(t, mergeBase, "Ship the widget.", "Ship it."), returned)
		if res.Outcome != MergeMerged || !strings.Contains(out, "this heading sits inside a fence") || !strings.Contains(out, "Ship it.") {
			t.Errorf("outcome = %q, conflicts %v:\n%s", res.Outcome, res.Conflicts, out)
		}
	})

	t.Run("the Status line comes from the returned copy", func(t *testing.T) {
		// The workspace changed the header twice: a new row, and the Status
		// line itself. The executor moved Status too. Status is the executor's;
		// the new row is the workspace's.
		ws := edit(t, mergeBase, "Status: Pending\n", "Status: Blocked\n**Model:** opus\n")
		returned := executorTicks(t, mergeBase)
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeMerged {
			t.Fatalf("outcome = %q, want %q (conflicts %v)", res.Outcome, MergeMerged, res.Conflicts)
		}
		if !strings.Contains(out, "Status: Done\n") || strings.Contains(out, "Status: Blocked") {
			t.Errorf("Status must come from the returned copy:\n%s", out)
		}
		if !strings.Contains(out, "**Model:** opus\n") {
			t.Errorf("the workspace's header row was lost:\n%s", out)
		}
		if !strings.Contains(out, "- [x] widget renders") {
			t.Errorf("the executor's tick was lost:\n%s", out)
		}
	})

	t.Run("a criterion only the executor added is dropped and recorded", func(t *testing.T) {
		ws := edit(t, mergeBase, "- [ ] widget saves", "- [ ] widget saves to disk")
		returned := executorTicks(t, edit(t, mergeBase, "- [ ] widget saves\n", "- [ ] widget saves\n- [x] widget is fast\n"))
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeMerged {
			t.Fatalf("outcome = %q, want %q (conflicts %v)", res.Outcome, MergeMerged, res.Conflicts)
		}
		if strings.Contains(out, "widget is fast") {
			t.Errorf("an executor-added criterion reached the workspace:\n%s", out)
		}
		if !reflect.DeepEqual(res.Dropped, []string{"widget is fast"}) {
			t.Errorf("dropped = %v, want [widget is fast]", res.Dropped)
		}
		if !strings.Contains(out, "- [x] widget saves to disk\n") {
			t.Errorf("the reworded criterion lost its tick:\n%s", out)
		}
	})

	t.Run("an operator's tick the executor did not touch is kept", func(t *testing.T) {
		ws := edit(t, mergeBase, "- [ ] [LAND] phase PR merged", "- [x] [LAND] phase PR merged")
		ws = edit(t, ws, "## Decisions\n", "## Decisions\n\n- **D-2** (stop) — x → y\n")
		returned := executorTicks(t, mergeBase)
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeMerged {
			t.Fatalf("outcome = %q, want %q (conflicts %v)", res.Outcome, MergeMerged, res.Conflicts)
		}
		for _, want := range []string{"- [x] [LAND] phase PR merged", "- [x] widget renders", "- [x] widget saves", "- **D-2** (stop) — x → y"} {
			if !strings.Contains(out, want) {
				t.Errorf("merged doc lost %q:\n%s", want, out)
			}
		}
	})

	t.Run("a section only the executor added is kept in place", func(t *testing.T) {
		ws := edit(t, mergeBase, "## Decisions\n", "## Decisions\n\n- **D-1** (stop) — a → b\n")
		returned := executorTicks(t, edit(t, mergeBase, "## Decisions\n", "## Live Check\n\nchecked by hand\n\n## Decisions\n"))
		out, res := MergeReturned(mergeBase, ws, returned)
		if res.Outcome != MergeMerged {
			t.Fatalf("outcome = %q, want %q (conflicts %v)", res.Outcome, MergeMerged, res.Conflicts)
		}
		live, dec := strings.Index(out, "## Live Check"), strings.Index(out, "## Decisions")
		if live < 0 || dec < 0 || live > dec || !strings.Contains(out, "- **D-1** (stop) — a → b") {
			t.Errorf("the executor's new section or the workspace's D-1 line is missing or misplaced:\n%s", out)
		}
	})
}
