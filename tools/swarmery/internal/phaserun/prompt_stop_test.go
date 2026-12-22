package phaserun

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/textdiff"
)

var updateStopGolden = flag.Bool("update-stop-golden", false, "rewrite testdata/phase_prompt_stop.golden")

const goldenStopPrompt = "testdata/phase_prompt_stop.golden"

// stopGuardDoc is a phase doc whose guard names two stop triggers.
const stopGuardDoc = "# Phase 3 — Export retry\n\n## Acceptance Criteria\n\n- [ ] retries are bounded\n\n## Guard\n\n" +
	"```yaml\nkind: guard\nprotected_paths:\n  - \"**/*_test.go\"\nstop_if:\n  - out-of-scope change\n  - protected path\n```\n\n## Completion Report\n"

// promptDecisions are one cheap skipped interview decision and one answered
// agent stop — what a re-run after a stop sees.
func promptDecisions() (recommended, answered []store.Decision) {
	recommended = []store.Decision{{DecisionID: "D-2", Source: store.DecisionSourceInterview,
		Question: "Which backoff?", Cost: store.DecisionCostCheap, Status: store.DecisionRecommended,
		Answer: "exponential (без відповіді, рекомендований)"}}
	answered = []store.Decision{{DecisionID: "D-5", Source: store.DecisionSourceStop, Status: store.DecisionDecided,
		Question: "The retry criterion needs pkg/export/writer_test.go, which the guard protects.",
		Answer:   "allow-add-to-scope",
		GuardJSON: `{"stop":{"trigger":"protected-path","reason":"r","options":[` +
			`{"id":"allow-add-to-scope","label":"Let me edit the writer test","consequence":"c"},` +
			`{"id":"skip-test-change","label":"Leave the test alone","consequence":"c"}]}}`}}
	return recommended, answered
}

// TestPromptStopGolden: the executor prompt carries the guard's stop_if list
// verbatim, the stop-block contract, the cheap undecided decision with its
// recommended option and the operator's answer to the earlier stop.
func TestPromptStopGolden(t *testing.T) {
	got := buildPromptNoted("plan/phase-3-export.md", "phase-3-export.md", stopGuardDoc, "", "", "", "", "",
		DecisionsNote(promptDecisions()), runcore.Budget{})
	for _, want := range []string{
		"- out-of-scope change\n- protected path\n",
		"When a trigger fires, STOP: write the kind: stop block with exactly two options, then end with PHASE BLOCKED: <trigger>.",
		"`trigger` is one of out-of-scope, protected-path, access-error, criterion-impossible",
		"the id `allow-add-to-scope`",
		"For access-error, also list under `needs:` every action a human has to take",
		"  - kind: external\n    label: <what must merge first>\n    ref: <https URL of the change request>\n",
		"Never ask for credentials and never propose a workaround",
		"- D-2 (recommended, no operator answer): Which backoff? → exponential\n",
		"- Decision D-5: allow-add-to-scope (Let me edit the writer test) — answers your earlier stop (protected-path): The retry criterion needs pkg/export/writer_test.go, which the guard protects.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	// Both blocks sit ahead of the turn contract, after the contract bullets.
	if i, j := strings.Index(got, "STOP TRIGGERS"), strings.Index(got, "PHASE DOCUMENT ("); i < 0 || j < i {
		t.Errorf("stop triggers at %d, document at %d — the note belongs before the document", i, j)
	}
	if *updateStopGolden {
		if err := os.WriteFile(goldenStopPrompt, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenStopPrompt)
	if err != nil {
		t.Fatalf("read golden: %v — regenerate with -update-stop-golden", err)
	}
	if string(want) != got {
		t.Fatalf("prompt changed:\n%s", textdiff.UnifiedDiff(goldenStopPrompt, "buildPromptNoted()", string(want), got))
	}
}

// A doc without a guard (or with an empty stop_if) still gets the shape of the
// `kind: stop` block, because the contract demands that block from every run —
// and the block it shows, filled in, is one the daemon can parse.
func TestPromptStopShapeWithoutGuard(t *testing.T) {
	plain := "# Phase 1\n\n- [ ] a\n"
	empty := "# Phase 1\n\n```yaml\nkind: guard\nprotected_paths: []\nstop_if: []\n```\n"
	for name, doc := range map[string]string{"no guard": plain, "empty stop_if": empty, "broken guard": "```yaml\nkind: guard\nstop_if: [\n```\n"} {
		if n := stopNote(doc); n != stopShapeNote {
			t.Errorf("%s: stopNote = %q, want the shape note", name, n)
		}
		got := buildPromptNoted("d", "d", doc, "", "", "", "", "", "", runcore.Budget{})
		if strings.Contains(got, "STOP TRIGGERS") || strings.Contains(got, "DECISIONS this run builds on") {
			t.Errorf("%s: prompt carries a stop or decisions block", name)
		}
		if want := BuildPromptRun("d", "d", doc, "", "", "", "", false, runcore.Budget{}); got != want {
			t.Errorf("%s: buildPromptNoted without decisions differs from BuildPromptRun", name)
		}
	}
	if DecisionsNote(nil, nil) != "" {
		t.Error("DecisionsNote(nil, nil) is not empty")
	}
}

// The block stopShapeNote shows, with its placeholders filled in, parses.
func TestStopShapeNoteParses(t *testing.T) {
	out := strings.NewReplacer("trigger: <trigger>", "trigger: access-error",
		"id: <short-kebab-id>\n    label: <what", "id: go-on\n    label: <what",
		"id: <short-kebab-id>\n    label: <the", "id: stop-here\n    label: <the").Replace(stopShapeNote)
	st, err := mdfence.ParseStop(out)
	if err != nil || st == nil {
		t.Fatalf("ParseStop = %v, %v", st, err)
	}
	if st.Trigger != "access-error" || len(st.Options) != 2 {
		t.Errorf("stop = %+v, want access-error with two options", st)
	}
}

// A cheap decision without a recorded recommendation still tells the executor it
// is building on a default.
func TestDecisionsNoteWithoutRecommendation(t *testing.T) {
	got := DecisionsNote([]store.Decision{{DecisionID: "D-1", Question: "Name\nthe flag?", Cost: "cheap", Status: "undecided"}}, nil)
	if !strings.Contains(got, "- D-1 (recommended, no operator answer): Name the flag? → no recommended option was recorded") {
		t.Fatalf("note = %q", got)
	}
	guard := DecisionsNote(nil, []store.Decision{{DecisionID: "D-4", Source: "stop", Status: "decided", Question: "Allow or reject?", Answer: "reject", GuardJSON: "{}"}})
	if !strings.Contains(guard, "- Decision D-4: reject — answers: Allow or reject?") {
		t.Fatalf("guard decision note = %q", guard)
	}
}

// An access-restored answer reaches the next run's prompt whole: what the
// operator did, with the operator-check's note.
func TestDecisionsNoteCarriesAccessRestoredNotes(t *testing.T) {
	answer := "access-restored: login «AWS SSO» done; check «max_connections on prod»: 500, engine 16.4; external «PR 114» merged"
	got := DecisionsNote(nil, []store.Decision{{DecisionID: "D-3", Source: store.DecisionSourceStop, Status: store.DecisionDecided,
		Question: "prod DB unreachable", Answer: answer,
		GuardJSON: `{"stop":{"trigger":"access-error","reason":"prod DB unreachable","options":[]}}`}})
	if want := "- Decision D-3: " + answer + " — answers your earlier stop (access-error): prod DB unreachable\n"; !strings.Contains(got, want) {
		t.Fatalf("DecisionsNote = %q, want it to carry %q", got, want)
	}
}

// TestPromptStopShapeSentences (SC-13): every phase prompt carries the four
// stop-shape bullets exactly once, ahead of the PHASE BLOCKED rule; a doc with
// or without a guard also carries the block's shape and the
// criterion-impossible `criteria:` sentence.
func TestPromptStopShapeSentences(t *testing.T) {
	plain := BuildPrompt("d", "d", "# Phase 1\n\n- [ ] a\n")
	guarded := buildPromptNoted("plan/phase-3-export.md", "phase-3-export.md", stopGuardDoc, "", "", "", "", "", "", runcore.Budget{})
	for _, s := range []string{
		"FINISH, THEN STOP. Do every criterion you can first, commit, and write the Completion Report. Only then stop, and only for the criteria you could not do.",
		"Never end your turn with a question in prose. Anything you need from the operator — a choice, files, credentials, a paid call, a manual check — is a `kind: stop` block (trigger criterion-impossible, or access-error with `needs:`).",
		"A paid or billable call (model APIs, cloud resources) is never yours unless a Decisions line in this document allows it; stop with the estimate in `reason`.",
		"A gate that fails the same way on the untouched start point is not your regression: put the command, the start-point SHA and the identical failure in `reason`.",
	} {
		for name, got := range map[string]string{"plain": plain, "guarded": guarded} {
			if n := strings.Count(got, s); n != 1 {
				t.Errorf("%s prompt carries %q %d times, want once", name, s, n)
			}
			if i, j := strings.Index(got, s), strings.Index(got, "If the document's premises"); i < 0 || j < i {
				t.Errorf("%s prompt: %q at %d, premises rule at %d — the bullet belongs before it", name, s, i, j)
			}
		}
	}
	for _, s := range []string{"kind: stop\ntrigger: <trigger>\n", "with exactly two options", "needs:\n  - kind: login\n"} {
		if n := strings.Count(plain, s); n != 1 {
			t.Errorf("plain prompt carries %q %d times, want once", s, n)
		}
	}
	criteria := "list the exact labels of the criteria you cannot close under `criteria:`. The operator can hand them over or split them off — do not offer those two yourself."
	if !strings.Contains(guarded, criteria) {
		t.Errorf("guarded prompt lacks the criteria sentence %q", criteria)
	}
	if !strings.Contains(plain, criteria) {
		t.Error("a doc without a guard lacks the criteria sentence")
	}
}
