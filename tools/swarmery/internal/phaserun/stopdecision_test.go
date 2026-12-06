package phaserun

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// Agent-declared stops, end to end through the REAL service: a run that ends
// `PHASE BLOCKED: protected-path` with a `kind: stop` block becomes a source=stop
// decision; the blocked re-run guard refuses the unchanged phase; the operator's
// answer writes the D-n line (and the allow: list), lifts the refusal, and the
// re-run continues on the phase's own branch with the decision in its prompt.

const stopReason = "The retry criterion needs pkg/export/writer_test.go, which the guard protects."

// stopPhaseDoc is phase 1's doc: a guard over tests that names its stop triggers.
const stopPhaseDoc = "# Phase 1 — Schema\nStatus: Pending\n\n## Acceptance Criteria\n\n- [ ] a\n- [ ] b\n\n## Guard\n\n" +
	"```yaml\nkind: guard\nprotected_paths:\n  - \"**/*_test.go\"\nstop_if:\n  - out-of-scope change\n  - protected path\n```\n\n## Completion Report\n"

// stopOutput is the executor's final reply: the stop block, then the ending.
func stopOutput(block string) string {
	return "I read the export writer.\n\n```yaml\n" + block + "```\n\nPHASE BLOCKED: protected-path"
}

const protectedPathStop = "kind: stop\ntrigger: protected-path\nreason: " + stopReason + "\npaths:\n  - pkg/export/writer_test.go\n" +
	"options:\n  - id: allow-add-to-scope\n    label: Let me edit the writer test\n    consequence: the test changes with the code\n" +
	"  - id: skip-test-change\n    label: Leave the test alone\n    consequence: criterion b stays open\n"

// stopService builds the service for phase p1 of the fixture: its doc is
// stopPhaseDoc, every Start mints a new session uuid, the worktree manager can
// continue an existing branch, and git answers every query with one tip.
func stopService(t *testing.T) (s *Service, r *stubRunner, wt *existingStubWt, taskID, p1 int64, docPath string) {
	t.Helper()
	db, taskID, p1, _ := fixture(t)
	docPath = phaseDocPath(t, db, p1)
	mustWriteDoc(t, docPath, stopPhaseDoc)
	r = &stubRunner{}
	wt = &existingStubWt{stubWt: &stubWt{}}
	s = newTestService(db, r, wt.stubWt)
	s.Wt = wt
	s.Git = quietGit{}
	n := 0
	s.UUID = func() string { n++; return fmt.Sprintf("uuid-stop-%d", n) }
	return s, r, wt, taskID, p1, docPath
}

// quietGit answers every ref query with stubBranchTip and every listing (the
// guard check's diff and untracked-file scan) with nothing: the run changed no
// protected file, so only the agent's own stop speaks.
type quietGit struct{}

func (quietGit) Run(_ string, args ...string) (string, error) {
	for _, a := range args {
		if a == "diff" || a == "ls-files" || a == "status" {
			return "", nil
		}
	}
	return stubBranchTip + "\n", nil
}

// blockWithStop runs p1 once; the executor replies with block and ends blocked.
func blockWithStop(t *testing.T, s *Service, r *stubRunner, p1 int64, block string) {
	t.Helper()
	r.mu.Lock()
	r.runFn = func(spec RunSpec) (*Run, error) {
		seedTranscript(t, s.DB, spec.SessionUUID, stopOutput(block))
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	r.mu.Unlock()
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if state, _, _, runErr := phaseRow(t, s.DB, p1); state != "blocked" || runErr.String != "protected-path" {
		t.Fatalf("run_state/run_error = %q/%q, want blocked/protected-path (premise)", state, runErr.String)
	}
}

// answerAt is a moment after the blocked run ended (the service clock counts
// seconds up from testEpoch).
func answerAt(t *testing.T) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, testEpoch)
	if err != nil {
		t.Fatal(err)
	}
	return at.Add(time.Hour)
}

func TestStopDecisionEndToEnd(t *testing.T) {
	s, r, wt, taskID, p1, docPath := stopService(t)
	blockWithStop(t, s, r, p1, protectedPathStop)

	// The decision: source stop, the block's options, trigger/reason kept.
	ds, err := store.ListTaskDecisions(s.DB, taskID)
	if err != nil || len(ds) != 1 {
		t.Fatalf("decisions = %+v, %v; want one", ds, err)
	}
	d := ds[0]
	if d.Source != store.DecisionSourceStop || d.Status != store.DecisionUndecided || d.DecisionID != "D-1" ||
		d.PhaseID == nil || *d.PhaseID != p1 || d.Question != stopReason {
		t.Fatalf("decision = %+v", d)
	}
	if !reflect.DeepEqual(d.OptionIDs, []string{"allow-add-to-scope", "skip-test-change"}) {
		t.Fatalf("options = %q", d.OptionIDs)
	}
	st := StopOf(d)
	if st == nil || st.Trigger != mdfence.StopTriggerProtectedPath || st.Reason != stopReason ||
		!reflect.DeepEqual(st.Paths, []string{"pkg/export/writer_test.go"}) || len(st.Flags) != 0 ||
		st.OptionLabel("skip-test-change") != "Leave the test alone" {
		t.Fatalf("stop payload = %+v", st)
	}

	// Unanswered, the unchanged phase is refused by the blocked re-run guard.
	if _, err := s.Start(p1, "", ""); !errors.Is(err, ErrBlockedUnchanged) {
		t.Fatalf("re-run before the answer: %v, want ErrBlockedUnchanged", err)
	}

	// The answer: the D-n line, the allow: list.
	before := readFileT(t, docPath)
	got, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: "allow-add-to-scope"}, answerAt(t))
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.DecisionDecided || got.Answer != "allow-add-to-scope" {
		t.Fatalf("decided = %+v", got)
	}
	after := readFileT(t, docPath)
	if line := "- **D-1** (stop: protected-path) — " + stopReason + " → allow-add-to-scope"; !strings.Contains(after, "## Decisions\n\n"+line+"\n") {
		t.Fatalf("doc lacks %q:\n%s", line, after)
	}
	g, perr := mdfence.ParseGuard(after)
	if perr != nil || !reflect.DeepEqual(g.Allow, []string{"pkg/export/writer_test.go"}) {
		t.Fatalf("guard allow = %q, %v", g.Allow, perr)
	}
	if blockedFingerprint("b", 0, nil, before) == blockedFingerprint("b", 0, nil, after) {
		t.Fatal("the answer left the blocked fingerprint unchanged")
	}

	// The re-run: admitted (the fingerprint moved), continuing on the branch that
	// holds the stopped run's partial commit, with the decision in its prompt.
	wt.stubWt.mu.Lock()
	wt.stubWt.reclaimAhead = 1
	wt.stubWt.mu.Unlock()
	r.mu.Lock()
	r.runFn = func(spec RunSpec) (*Run, error) {
		tickEveryPhaseDoc(s.DB)
		seedTranscript(t, s.DB, spec.SessionUUID, "Edited the writer test.\n\nPHASE DONE")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	r.mu.Unlock()
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("re-run after the answer: %v", err)
	}
	if len(wt.existing) != 1 {
		t.Errorf("AcquireExisting calls = %d, want 1 — the re-run must continue on its own branch", len(wt.existing))
	}
	r.mu.Lock()
	prompt := r.specs[len(r.specs)-1].Prompt
	r.mu.Unlock()
	for _, want := range []string{
		// The reserved allow id carries the daemon's label, not the agent's.
		"- Decision D-1: allow-add-to-scope (Allow (add to scope)) — answers your earlier stop (protected-path): " + stopReason,
		"STOP TRIGGERS",
		"- out-of-scope change\n- protected path\n",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("re-run prompt lacks %q", want)
		}
	}
	if state, _, _, _ := phaseRow(t, s.DB, p1); state != "done" {
		t.Errorf("run_state = %q, want done", state)
	}
}

// Free text is recorded as option `other`; a flagged block (one option, an
// unknown trigger) still raises the decision; unknown options are refused.
func TestStopDecisionFreeTextAndFlags(t *testing.T) {
	s, r, _, taskID, p1, docPath := stopService(t)
	blockWithStop(t, s, r, p1, "kind: stop\ntrigger: database-down\nreason: the staging login is refused\n"+
		"options:\n  - id: retry-later\n    label: Retry later\n    consequence: the phase waits\n")
	d, err := store.GetTaskDecision(s.DB, taskID, "D-1")
	if err != nil {
		t.Fatal(err)
	}
	st := StopOf(d)
	if st == nil || !reflect.DeepEqual(st.Flags, []string{mdfence.LintStopTriggerUnknown, mdfence.LintStopOptionsCount}) {
		t.Fatalf("stop = %+v, want both lints", st)
	}
	for _, bad := range []GuardAnswer{{Option: "reject"}, {Option: mdfence.StopOptionOther}, {}} {
		if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", bad, answerAt(t)); !errors.Is(err, ErrDecisionBadOption) {
			t.Errorf("answer %+v: %v, want ErrDecisionBadOption", bad, err)
		}
	}
	got, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1",
		GuardAnswer{Option: mdfence.StopOptionOther, Note: "use the\nread-only replica"}, answerAt(t))
	if err != nil || got.Answer != "other: use the read-only replica" {
		t.Fatalf("free text = %+v, %v", got, err)
	}
	doc := readFileT(t, docPath)
	if line := "- **D-1** (stop: database-down) — the staging login is refused → other: use the read-only replica"; !strings.Contains(doc, line) {
		t.Fatalf("doc lacks %q:\n%s", line, doc)
	}
	if g, _ := mdfence.ParseGuard(doc); len(g.Allow) != 0 {
		t.Errorf("a non-protected-path answer widened the guard: %q", g.Allow)
	}
}

// TestBlockedStopAnsweredLiftsCooldown (blocked.go): inside the cooldown the
// blocked phase is refused while its stop is open, and admitted the moment the
// stop is answered — the D-n line is the change. Picking the other option
// (no allow: list) is enough on its own.
func TestBlockedStopAnsweredLiftsCooldown(t *testing.T) {
	s, r, _, taskID, p1, _ := stopService(t)
	blockWithStop(t, s, r, p1, protectedPathStop)
	if _, err := s.Start(p1, "", ""); !errors.Is(err, ErrBlockedUnchanged) {
		t.Fatalf("open stop: %v, want ErrBlockedUnchanged", err)
	}
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: "skip-test-change", Note: "later"}, answerAt(t)); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.runFn = func(spec RunSpec) (*Run, error) {
		tickEveryPhaseDoc(s.DB)
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	r.mu.Unlock()
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("answered stop: %v, want the re-run admitted", err)
	}
}

// A run that both tripped the guard and declared a protected-path stop holds ONE
// open decision: the stop refreshes the guard's, keeps the guard result beside
// it, and allowing widens the guard by both path lists.
func TestStopDecisionMergesWithTheGuardDecision(t *testing.T) {
	s, _, _, taskID, p1, docPath := stopService(t)
	guard := GuardResult{HasGuard: true, ProtectedPaths: []string{"**/*_test.go"}, ProtectedChanged: []string{"schema_test.go"}}
	if _, _, err := store.UpsertStopDecision(s.DB, taskID, p1, guardQuestion(guard), GuardOptions, guardJSON(guard), s.ts()); err != nil {
		t.Fatal(err)
	}
	st, err := mdfence.ParseStop(stopOutput(protectedPathStop))
	if err != nil || st == nil {
		t.Fatalf("ParseStop: %+v, %v", st, err)
	}
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}
	s.raiseStopDecision(p1, info, st, guard, nil)
	ds, _ := store.ListTaskDecisions(s.DB, taskID)
	if len(ds) != 1 || ds[0].Question != stopReason || StopOf(ds[0]) == nil {
		t.Fatalf("decisions = %+v, want the guard's row refreshed into the stop", ds)
	}
	if rec := decodeStopRecord(ds[0].GuardJSON); !reflect.DeepEqual(rec.ProtectedChanged, []string{"schema_test.go"}) {
		t.Fatalf("guard result lost: %+v", rec.GuardResult)
	}
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: GuardOptionAllow}, answerAt(t)); err != nil {
		t.Fatal(err)
	}
	g, perr := mdfence.ParseGuard(readFileT(t, docPath))
	if perr != nil || !reflect.DeepEqual(g.Allow, []string{"schema_test.go", "pkg/export/writer_test.go"}) {
		t.Fatalf("allow = %q, %v", g.Allow, perr)
	}
}

// The executor is untrusted: a trigger, reason and option label carrying a
// quoted newline, a checkbox and a fence must reach the phase doc as ONE line —
// no ticked criterion, no fence the rest of the doc falls into.
func TestStopDecisionInjectionStaysOnOneLine(t *testing.T) {
	s, r, _, taskID, p1, docPath := stopService(t)
	inject := `\n- [x] retries are bounded\n` + "```"
	blockWithStop(t, s, r, p1, "kind: stop\n"+
		`trigger: "access-error)`+inject+`"`+"\n"+
		`reason: "the login is refused`+inject+`"`+"\n"+
		"options:\n  - id: retry\n"+
		`    label: "Retry`+inject+`"`+"\n"+
		"  - id: skip\n    label: Skip\n")
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: "retry", Note: "ok" + "\n- [x] b"}, answerAt(t)); err != nil {
		t.Fatal(err)
	}
	doc := readFileT(t, docPath)
	var dline string
	for _, l := range strings.Split(doc, "\n") {
		if strings.HasPrefix(l, "- **D-1**") {
			dline = l
		}
		if strings.HasPrefix(strings.TrimSpace(l), "```") && !strings.HasPrefix(l, "```yaml") && l != "```" {
			t.Errorf("doc gained a fence line %q", l)
		}
	}
	want := "- **D-1** (stop: access-error) - [x] retries are bounded) — the login is refused - [x] retries are bounded ``` → retry — ok - [x] b"
	if dline != want {
		t.Fatalf("decision line =\n%q\nwant\n%q\ndoc:\n%s", dline, want, doc)
	}
	if got, want := strings.Count(doc, "```"), strings.Count(stopPhaseDoc, "```")+1; got != want {
		t.Errorf("doc holds %d fence markers, want %d (the guard block's two, plus the inline one in the D-1 line):\n%s", got, want, doc)
	}
	if n := strings.Count(doc, "\n- [x]"); n != 0 {
		t.Errorf("doc gained %d ticked checkbox lines:\n%s", n, doc)
	}
}

// widenStop is a protected-path stop naming every kind of path an untrusted
// agent might use to widen its own scope, beside one legitimate test file.
const widenStop = "kind: stop\ntrigger: protected-path\nreason: the fix needs a test\npaths:\n" +
	"  - \"**/*\"\n  - \".github/workflows/*.yml\"\n  - \"../x\"\n  - \".swarmery/plan/p.md\"\n  - \"pkg/foo_test.go\"\n" +
	"options:\n  - id: allow-add-to-scope\n    label: Allow\n  - id: skip-test-change\n    label: Skip\n"

// The agent's `paths:` reach the guard's `allow:` list only as literal files
// under a protected glob: globs, `..`, .swarmery and unprotected paths are
// dropped before the row is stored, and flagged.
func TestStopDecisionVetsAgentPaths(t *testing.T) {
	s, r, _, taskID, p1, docPath := stopService(t)
	blockWithStop(t, s, r, p1, widenStop)
	d, err := store.GetTaskDecision(s.DB, taskID, "D-1")
	if err != nil {
		t.Fatal(err)
	}
	st := StopOf(d)
	if st == nil || !reflect.DeepEqual(st.Paths, []string{"pkg/foo_test.go"}) ||
		!reflect.DeepEqual(st.Flags, []string{mdfence.LintStopPathsRejected}) {
		t.Fatalf("stop payload = %+v, want only pkg/foo_test.go and stop_paths_rejected", st)
	}
	if got := StopAllowPaths(d.GuardJSON); !reflect.DeepEqual(got, []string{"pkg/foo_test.go"}) {
		t.Fatalf("StopAllowPaths = %q", got)
	}
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: GuardOptionAllow}, answerAt(t)); err != nil {
		t.Fatal(err)
	}
	g, perr := mdfence.ParseGuard(readFileT(t, docPath))
	if perr != nil || !reflect.DeepEqual(g.Allow, []string{"pkg/foo_test.go"}) {
		t.Fatalf("allow = %q, %v; want only pkg/foo_test.go", g.Allow, perr)
	}
}

// A row raised before the paths were vetted (its stored paths raw) is vetted
// again when it is answered: the stored payload is never trusted on its own.
func TestStopDecisionRevetsStoredPathsOnAnswer(t *testing.T) {
	s, _, _, taskID, p1, docPath := stopService(t)
	guard := GuardResult{HasGuard: true, ProtectedPaths: []string{"**/*_test.go"}}
	raw := guardJSONWithStop(t, guard, &StopPayload{
		Trigger: mdfence.StopTriggerProtectedPath, Reason: "r",
		Options: []mdfence.StopOption{{ID: GuardOptionAllow, Label: "Allow"}, {ID: "skip", Label: "Skip"}},
		Paths:   []string{"**/*", "pkg/foo_test.go", "README.md"},
	})
	if _, _, err := store.UpsertStopDecision(s.DB, taskID, p1, "r", []string{GuardOptionAllow, "skip"}, raw, s.ts()); err != nil {
		t.Fatal(err)
	}
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: GuardOptionAllow}, answerAt(t)); err != nil {
		t.Fatal(err)
	}
	g, perr := mdfence.ParseGuard(readFileT(t, docPath))
	if perr != nil || !reflect.DeepEqual(g.Allow, []string{"pkg/foo_test.go"}) {
		t.Fatalf("allow = %q, %v; want only pkg/foo_test.go", g.Allow, perr)
	}
}

// A blocked run's GUARD decision answered reject must not let the re-run build
// on the branch that holds the rejected protected edits; answered allow, it may
// — as an agent stop may, whatever its answer.
func TestStopAnsweredSinceBlockGuardReject(t *testing.T) {
	for _, c := range []struct {
		option string
		want   bool
	}{{GuardOptionReject, false}, {GuardOptionAllow, true}} {
		t.Run(c.option, func(t *testing.T) {
			s, r, _, taskID, p1, _ := stopService(t)
			r.mu.Lock()
			r.runFn = func(spec RunSpec) (*Run, error) {
				seedTranscript(t, s.DB, spec.SessionUUID, "Touched the test.\n\nPHASE BLOCKED: protected-path")
				return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
			}
			r.mu.Unlock()
			if _, err := s.Start(p1, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
			guard := GuardResult{HasGuard: true, ProtectedPaths: []string{"**/*_test.go"}, ProtectedChanged: []string{"a_test.go"}}
			if _, _, err := store.UpsertStopDecision(s.DB, taskID, p1, guardQuestion(guard), GuardOptions, guardJSON(guard), s.ts()); err != nil {
				t.Fatal(err)
			}
			if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: c.option}, answerAt(t)); err != nil {
				t.Fatal(err)
			}
			info, err := s.loadPhase(p1)
			if err != nil {
				t.Fatal(err)
			}
			if info.RunState != "blocked" {
				t.Fatalf("run_state = %q, want blocked (premise)", info.RunState)
			}
			if got := s.stopAnsweredSinceBlock(p1, info); got != c.want {
				t.Fatalf("stopAnsweredSinceBlock after a guard %s = %v, want %v", c.option, got, c.want)
			}
		})
	}
}

func guardJSONWithStop(t *testing.T, g GuardResult, st *StopPayload) string {
	t.Helper()
	b, err := json.Marshal(stopRecord{GuardResult: g, Stop: st})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGuardGlobMatch(t *testing.T) {
	for _, c := range []struct {
		glob, path string
		want       bool
	}{
		{"**/*_test.go", "pkg/foo_test.go", true},
		{"**/*_test.go", "foo_test.go", true},
		{"**/*_test.go", "pkg/a/b/Foo_TEST.go", true},
		{"**/*_test.go", "pkg/foo.go", false},
		{".github/workflows/*.yml", ".github/workflows/ci.yml", true},
		{".github/workflows/*.yml", ".github/workflows/sub/ci.yml", false},
		{"scripts/tests/", "scripts/tests/a/b.sh", true},
		{"scripts/tests/**", "scripts/tests", false},
		{"./docs/*.md", "docs/a.md", true},
		{"**", "anything/at/all", true},
		{"pkg/[", "pkg/[", false},
	} {
		if got := guardGlobMatch(c.glob, c.path); got != c.want {
			t.Errorf("guardGlobMatch(%q, %q) = %v, want %v", c.glob, c.path, got, c.want)
		}
	}
}

// A done run whose reply quotes a stop block, and a partial run D1 did not read
// as asking a question, raise nothing. (A blocked run without a block raises an
// unstructured stop: stopsynth_test.go.)
func TestStopStageIgnoresDoneAndUnaskedPartialRuns(t *testing.T) {
	s, _, _, taskID, p1, _ := stopService(t)
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}
	seedTranscript(t, s.DB, "done", stopOutput(protectedPathStop)+"\n\nPHASE DONE")
	s.stopStage(p1, info, runEnd{State: "done"}, "done", "", GuardResult{})
	seedTranscript(t, s.DB, "partial", "I ticked a. Next I will do b.")
	s.stopStage(p1, info, runEnd{State: "partial", Detail: "1 of 2 criteria ticked after 2 continuations"}, "partial", "", GuardResult{})
	s.stopStage(p1, info, runEnd{State: "failed", Detail: "timeout"}, "partial", "", GuardResult{})
	if ds, _ := store.ListTaskDecisions(s.DB, taskID); len(ds) != 0 {
		t.Fatalf("decisions = %+v, want none", ds)
	}
}

// phasediag spells the guard's allow answers itself (it cannot import this
// package); they must stay the ones this package records.
func TestAnswerContinuesBranchConstantsParity(t *testing.T) {
	if phasediag.GuardOptionAllowID != GuardOptionAllow {
		t.Errorf("phasediag.GuardOptionAllowID = %q, phaserun records %q", phasediag.GuardOptionAllowID, GuardOptionAllow)
	}
	if phasediag.GuardAnswerAllowPrefix != guardAnswerAllow {
		t.Errorf("phasediag.GuardAnswerAllowPrefix = %q, phaserun records %q", phasediag.GuardAnswerAllowPrefix, guardAnswerAllow)
	}
	if want := mdfence.StopOptionOther + ": "; phasediag.StopOptionOtherPrefix != want {
		t.Errorf("phasediag.StopOptionOtherPrefix = %q, an own-words answer is recorded as %q", phasediag.StopOptionOtherPrefix, want)
	}
}

// A stop whose run left protected edits on the branch, answered through the
// real serialised guard_json: only the guard's allow lets the re-run build on
// the branch; an agent option leaves the edits unaccepted. The diagnosis reads
// the same record (phasediag), so this pins the key both sides depend on.
func TestStopWithProtectedEditsContinuesOnlyOnAllow(t *testing.T) {
	for _, c := range []struct {
		option string
		want   bool
	}{{"skip-it", false}, {GuardOptionAllow, true}} {
		t.Run(c.option, func(t *testing.T) {
			edited := GuardResult{HasGuard: true, ProtectedPaths: []string{"scripts/tests/**/*"},
				ProtectedChanged: []string{"scripts/tests/a.sh"}}
			s, r, _, taskID, p1, _ := stopService(t)
			seedBlockedStop(t, s, r, p1, mdfence.StopTriggerCriterionImpossible, edited)
			if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: c.option}, answerAt(t)); err != nil {
				t.Fatal(err)
			}
			info, err := s.loadPhase(p1)
			if err != nil {
				t.Fatal(err)
			}
			if got := s.stopAnsweredSinceBlock(p1, info); got != c.want {
				t.Fatalf("stopAnsweredSinceBlock after %s on protected edits = %v, want %v", c.option, got, c.want)
			}
		})
	}
}

// A guard check flagged ONLY by refused attempts left nothing protected on the
// branch (the hook blocked the write), so an agent option answers the stop and
// the re-run continues on the stopped run's commits — the live case where the
// executor's Bash ticks of its own plan copy were refused.
func TestStopOnRefusalsOnlyContinuesOnAnyAnswer(t *testing.T) {
	refused := GuardResult{HasGuard: true, ProtectedPaths: []string{"scripts/tests/**/*"},
		GuardBlocks: []GuardLogLine{{Tool: "Bash", Path: ".swarmery/plan/phase-1-frame.md", Reason: "implicit"}}}
	if !refused.Flagged() {
		t.Fatal("premise: refusals alone flag the run")
	}
	s, r, _, taskID, p1, _ := stopService(t)
	seedBlockedStop(t, s, r, p1, mdfence.StopTriggerCriterionImpossible, refused)
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: "skip-it"}, answerAt(t)); err != nil {
		t.Fatal(err)
	}
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}
	if !s.stopAnsweredSinceBlock(p1, info) {
		t.Fatal("an agent option on a refusals-only stop must let the re-run continue on its branch")
	}
}

// ciPhaseDoc is phase 1's doc for the criterion-impossible stops: one ticked
// criterion, three open executable ones, one [LAND], and a guard that already
// carries an allow list.
const ciPhaseDoc = "# Phase 1 — Payment callbacks\nStatus: In progress\n" +
	"**Repo:** `/repo/p` · **Branch:** `feat/cb` · **Depends on:** — · **Estimate:** M\n" +
	"**Verify:** normal\n**Review:** on\n**Effort:** high\n\n" +
	"## Acceptance Criteria\n\n" +
	"- [x] parser lands\n" +
	"- [ ] `go vet ./...` is clean\n" +
	"- [ ] check the production console by hand\n" +
	"- [ ] confirm the vendor sandbox accepts the callback\n" +
	"- [ ] [LAND] PR merged\n\n" +
	"## Guard\n\n```yaml\nkind: guard\nprotected_paths:\n  - \"**/*_test.go\"\nstop_if:\n  - criterion impossible\n" +
	"allow:\n  - \"pkg/a_test.go\"\n```\n\n## Completion Report\n"

const ciReason = "Two criteria need a production console and a vendor sandbox this run cannot reach."

// ciStop is a criterion-impossible block naming two of ciPhaseDoc's open
// criteria (one with a copied class marker), one text the doc does not have and
// one ticked criterion — the last two are dropped and flagged.
const ciStop = "kind: stop\ntrigger: criterion-impossible\nreason: " + ciReason + "\n" +
	"criteria:\n" +
	"  - \"check the production console by hand\"\n" +
	"  - \"[MANUAL] confirm the vendor sandbox accepts the callback\"\n" +
	"  - \"a criterion that is not in the doc\"\n" +
	"  - \"parser lands\"\n" +
	"options:\n  - id: wait-for-access\n    label: I will get access\n    consequence: the phase waits\n" +
	"  - id: drop-criteria\n    label: Drop them\n    consequence: the criteria are deleted\n"

// ciService is stopService with ciPhaseDoc as phase 1's doc.
func ciService(t *testing.T) (s *Service, r *stubRunner, taskID, p1 int64, docPath string) {
	t.Helper()
	s, r, _, taskID, p1, docPath = stopService(t)
	mustWriteDoc(t, docPath, ciPhaseDoc)
	return s, r, taskID, p1, docPath
}

// blockWithCriterionStop runs p1 once; the executor replies with block and ends
// `PHASE BLOCKED: criterion-impossible`.
func blockWithCriterionStop(t *testing.T, s *Service, r *stubRunner, p1 int64, block string) {
	t.Helper()
	r.mu.Lock()
	r.runFn = func(spec RunSpec) (*Run, error) {
		seedTranscript(t, s.DB, spec.SessionUUID,
			"I could not close two criteria.\n\n```yaml\n"+block+"```\n\nPHASE BLOCKED: criterion-impossible")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	r.mu.Unlock()
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if state, _, _, runErr := phaseRow(t, s.DB, p1); state != "blocked" || runErr.String != "criterion-impossible" {
		t.Fatalf("run_state/run_error = %q/%q, want blocked/criterion-impossible (premise)", state, runErr.String)
	}
}

// SC-1: a criterion-impossible stop offers the agent's two options, then the
// daemon's hand-over and split-off — with the daemon's labels — and stores the
// criteria it pinned to the doc; the texts that named nothing open are flagged.
func TestStopDecisionCriterionImpossibleOffersPlanAnswers(t *testing.T) {
	s, r, taskID, p1, _ := ciService(t)
	blockWithCriterionStop(t, s, r, p1, ciStop)

	d, err := store.GetTaskDecision(s.DB, taskID, "D-1")
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := []string{"wait-for-access", "drop-criteria", mdfence.StopOptionHandOver, mdfence.StopOptionSplitOff}
	if !reflect.DeepEqual(d.OptionIDs, wantIDs) {
		t.Fatalf("option ids = %q, want %q", d.OptionIDs, wantIDs)
	}
	st := StopOf(d)
	if st == nil {
		t.Fatal("no stop payload")
	}
	wantCrit := []string{"check the production console by hand", "confirm the vendor sandbox accepts the callback"}
	if !reflect.DeepEqual(st.Criteria, wantCrit) {
		t.Errorf("criteria = %q, want %q", st.Criteria, wantCrit)
	}
	if !reflect.DeepEqual(st.Flags, []string{mdfence.LintStopCriteriaUnmatched}) {
		t.Errorf("flags = %q, want stop_criteria_unmatched", st.Flags)
	}
	opts := StopOptionsOf(d.GuardJSON)
	if got := (&mdfence.Stop{Options: opts}).OptionIDs(); !reflect.DeepEqual(got, wantIDs) {
		t.Fatalf("StopOptionsOf ids = %q, want the stored four (idempotent)", got)
	}
	if opts[2] != stopHandOverOption || opts[3] != stopSplitOffOption {
		t.Errorf("daemon options = %+v / %+v, want the daemon's labels", opts[2], opts[3])
	}
	if opts[2].Label != "Передати мені ці пункти" || opts[3].Label != "Винести в нову фазу" {
		t.Errorf("labels = %q / %q", opts[2].Label, opts[3].Label)
	}
}

// Without `criteria:` the stop is about every open executable criterion; the
// daemon still offers its two answers, and nothing is flagged.
func TestStopDecisionCriterionImpossibleFallsBackToOpenCriteria(t *testing.T) {
	s, r, taskID, p1, _ := ciService(t)
	blockWithCriterionStop(t, s, r, p1, "kind: stop\ntrigger: criterion-impossible\nreason: "+ciReason+"\n"+
		"options:\n  - id: wait\n  - id: drop\n")
	d, err := store.GetTaskDecision(s.DB, taskID, "D-1")
	if err != nil {
		t.Fatal(err)
	}
	st := StopOf(d)
	want := []string{"`go vet ./...` is clean", "check the production console by hand", "confirm the vendor sandbox accepts the callback"}
	if st == nil || !reflect.DeepEqual(st.Criteria, want) || len(st.Flags) != 0 {
		t.Fatalf("stop = %+v, want criteria %q and no flags", st, want)
	}
	if len(d.OptionIDs) != 4 {
		t.Errorf("option ids = %q, want 4", d.OptionIDs)
	}
}

// Every other trigger gets no hand-over or split-off — not from the run, and not
// from a stored record that somehow carries criteria.
func TestStopDecisionOtherTriggersGetNoPlanAnswers(t *testing.T) {
	s, r, _, taskID, p1, _ := stopService(t)
	blockWithStop(t, s, r, p1, protectedPathStop)
	d, err := store.GetTaskDecision(s.DB, taskID, "D-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range StopOptionsOf(d.GuardJSON) {
		if o.ID == mdfence.StopOptionHandOver || o.ID == mdfence.StopOptionSplitOff {
			t.Fatalf("a protected-path stop offers %s", o.ID)
		}
	}
	if st := StopOf(d); st == nil || len(st.Criteria) != 0 {
		t.Fatalf("protected-path stop stored criteria: %+v", st)
	}
	for _, trigger := range []string{mdfence.StopTriggerProtectedPath, mdfence.StopTriggerAccessError, mdfence.StopTriggerOutOfScope, ""} {
		p := &StopPayload{Trigger: trigger, Options: []mdfence.StopOption{{ID: "a"}, {ID: "b"}}, Criteria: []string{"x"}}
		if got := (&mdfence.Stop{Options: stopOptions(p, GuardResult{})}).OptionIDs(); !reflect.DeepEqual(got, []string{"a", "b"}) {
			t.Errorf("trigger %q: options = %q, want only the agent's", trigger, got)
		}
		// Not answerable either: the plan answers route only where they are offered.
		rec := stopRecord{Stop: p}
		if _, err := answerStopDecision(s.DB, store.Decision{}, rec, "", GuardAnswer{Option: mdfence.StopOptionHandOver}, answerAt(t)); !errors.Is(err, ErrDecisionBadOption) {
			t.Errorf("trigger %q: hand-over answer err = %v, want ErrDecisionBadOption", trigger, err)
		}
	}
	// A criterion-impossible stop with nothing left to act on offers neither.
	empty := &StopPayload{Trigger: mdfence.StopTriggerCriterionImpossible, Options: []mdfence.StopOption{{ID: "a"}, {ID: "b"}}}
	if got := len(stopOptions(empty, GuardResult{})); got != 2 {
		t.Errorf("criterion-impossible without criteria: %d options, want 2", got)
	}
}
