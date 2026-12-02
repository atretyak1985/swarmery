package phaserun

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// reviewInputs reads inputs_json of every phase review of phaseID, oldest first.
func reviewInputs(t *testing.T, db *sql.DB, phaseID int64) []string {
	t.Helper()
	rows, err := db.Query(`SELECT inputs_json FROM phase_reviews WHERE scope='phase' AND phase_id=? ORDER BY id`, phaseID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func decodeInputs(t *testing.T, raw string) runcore.GraderInputs {
	t.Helper()
	var g runcore.GraderInputs
	if err := json.Unmarshal([]byte(raw), &g); err != nil {
		t.Fatalf("inputs_json %q: %v", raw, err)
	}
	return g
}

// A first-round review records what went into its prompt: the three sections
// graderDoc removed, the run's start point, the Look-first hint, the model and
// the prompt's sha256.
func TestReviewRecordsFirstRoundInputs(t *testing.T) {
	s, db, p1, info := reviewFixture(t)
	if err := os.WriteFile(info.DocPath, []byte(graderFixtureDoc()), 0o644); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `UPDATE epic_phases SET run_session_uuid = 'run-1' WHERE id = ?`, p1)
	mustExec(t, db, `INSERT INTO workaround_hits (session_uuid, turn_id, phase_id, word, sentence, sentence_hash, context_before, created_at)
		VALUES ('run-1', 11, ?, 'instead', 'I did it instead.', 'h1', '', '2026-12-01T00:00:00Z')`, p1)
	rev := &fakeReviewer{outputs: []string{reviewerOutput("PASS", "[]")}}
	s.Review = rev
	dir, base := gitRepo(t)
	wantRound := wsingest.NextReviewRound(info.DocPath, 1)

	if verdict, _ := s.reviewRun(p1, info, worktree.Acquired{Path: dir, Branch: "swarm/x", StartPoint: base}, "done", GuardResult{}); verdict != "pass" {
		t.Fatalf("verdict = %q", verdict)
	}
	rows := reviewInputs(t, db, p1)
	if len(rows) != 1 {
		t.Fatalf("%d review rows", len(rows))
	}
	t.Logf("review inputs_json: %s", rows[0])
	g := decodeInputs(t, rows[0])
	clean, _ := graderDoc(graderFixtureDoc())
	want := runcore.GraderInputs{
		V: 1, Grader: "review", Round: wantRound,
		DocStripped:  []string{StrippedCompletionReport, StrippedForecastPosterior, StrippedReview},
		DocSHA256:    runcore.SHA256Hex(clean),
		DiffBase:     base,
		Hints:        []string{runcore.HintLookFirst},
		Model:        reviewModel,
		PromptSHA256: runcore.SHA256Hex(rev.calls()[0].Prompt),
	}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("inputs = %+v\nwant     %+v", g, want)
	}
}

// The guard summary and a declared Blast radius line are hints too; a run with
// no hits carries no look-first.
func TestReviewInputsGuardAndBlastRadiusHints(t *testing.T) {
	s, db, p1, info := reviewFixture(t)
	doc := "# Phase 1 — Schema\n\n## Risks\n\n- Blast radius: 2 callers — a.go:1, b.go:2\n\n## Acceptance Criteria\n\n- [x] a\n"
	if err := os.WriteFile(info.DocPath, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Review = &fakeReviewer{outputs: []string{reviewerOutput("PASS", "[]")}}
	s.CheckFirst = func(int64) string { return "CHECK FIRST:\n- a lesson\n\n" }
	dir, base := gitRepo(t)
	guard := GuardResult{ProtectedChanged: []string{"x.yml"}}
	if guard.Summary() == "" {
		t.Fatal("test guard has no summary; pick a result Summary reports")
	}
	s.reviewRun(p1, info, worktree.Acquired{Path: dir, StartPoint: base}, "done", guard)
	rows := reviewInputs(t, db, p1)
	if len(rows) != 1 {
		t.Fatalf("%d review rows", len(rows))
	}
	g := decodeInputs(t, rows[0])
	if want := []string{runcore.HintGuardSummary, runcore.HintCheckFirst, runcore.HintBlastRadius}; !reflect.DeepEqual(g.Hints, want) {
		t.Errorf("hints = %v, want %v", g.Hints, want)
	}
	if g.DocStripped == nil || len(g.DocStripped) != 0 {
		t.Errorf("docStripped = %#v, want [] for a doc with nothing to strip", g.DocStripped)
	}
}

// A round-2 review was shown the brief, not the doc: docStripped is [] and the
// hints say round2-brief.
func TestReviewRecordsRound2Inputs(t *testing.T) {
	s, db, p1, info := reviewFixture(t)
	writeRound1(t, info.DocPath)
	s.Review = &fakeReviewer{outputs: []string{reviewRoundsFixture(t, "full-fix.md")}}
	s.treeFingerprint = func(string) (string, error) { return "tree-1", nil }
	s.ReviewDecisions = &fakeDecider{}
	s.reviewCycle(p1, info, worktree.Acquired{Path: t.TempDir(), StartPoint: "base-sha"}, 1, "", false, GuardResult{})
	rows := reviewInputs(t, db, p1)
	if len(rows) != 1 {
		t.Fatalf("%d review rows", len(rows))
	}
	g := decodeInputs(t, rows[0])
	if g.V != 1 || g.Round != 2 || g.Manual {
		t.Errorf("inputs = %+v, want v=1 round=2 manual=false", g)
	}
	if g.DocStripped == nil || len(g.DocStripped) != 0 || g.DocSHA256 != "" {
		t.Errorf("docStripped = %#v docSha256 = %q, want [] and none for a round-2 brief", g.DocStripped, g.DocSHA256)
	}
	if !reflect.DeepEqual(g.Hints, []string{runcore.HintRound2Brief}) {
		t.Errorf("hints = %v, want [round2-brief]", g.Hints)
	}
	// No previous tree is known, so the brief carried the run's whole diff.
	if g.DiffBase != "base-sha" {
		t.Errorf("diffBase = %q, want the run's start point", g.DiffBase)
	}
}

// A review the operator asked for is recorded as manual.
func TestReviewRecordsManualRepeat(t *testing.T) {
	s, db, p1, info := reviewFixture(t)
	s.Review = &fakeReviewer{outputs: []string{reviewerOutput("PASS", "[]")}}
	dir, base := gitRepo(t)
	s.reviewCycle(p1, info, worktree.Acquired{Path: dir, StartPoint: base}, 0, "", true, GuardResult{})
	rows := reviewInputs(t, db, p1)
	if len(rows) != 1 {
		t.Fatalf("%d review rows", len(rows))
	}
	g := decodeInputs(t, rows[0])
	if g.V != 1 || !g.Manual || g.Round != 1 || g.Grader != runcore.GraderReview {
		t.Errorf("inputs = %+v, want v=1 manual=true round=1 grader=review", g)
	}
}

// A review that never started records nothing: an unreadable doc, and a panic.
func TestReviewNeverStartedRecordsEmptyInputs(t *testing.T) {
	t.Run("unreadable doc", func(t *testing.T) {
		s, db, p1, info := reviewFixture(t)
		s.Review = &fakeReviewer{}
		info.DocPath = info.DocPath + ".missing"
		s.reviewCycle(p1, info, worktree.Acquired{Path: t.TempDir()}, 0, "", false, GuardResult{})
		rows := reviewInputs(t, db, p1)
		if len(rows) != 1 || rows[0] != "{}" {
			t.Errorf("inputs rows = %v, want one {}", rows)
		}
	})
	t.Run("panic", func(t *testing.T) {
		s, db, p1, info := reviewFixture(t)
		// The panic comes after the prompt was built: the recovered outcome still
		// records nothing.
		s.Review = &fakeReviewer{onRun: func(verify.RunSpec) { panic("boom") }}
		s.treeFingerprint = func(string) (string, error) { return "tree-1", nil }
		s.reviewCycle(p1, info, worktree.Acquired{Path: t.TempDir()}, 0, "", false, GuardResult{})
		rows := reviewInputs(t, db, p1)
		if len(rows) != 1 || rows[0] != "{}" {
			t.Errorf("inputs rows = %v, want one {}", rows)
		}
	})
}

// The verifier's document half: graderDoc's tags, the shown doc's sha256 and
// focus-hint only when a hint rides the contract.
func TestVerifierInputs(t *testing.T) {
	doc := graderFixtureDoc()
	clean, _ := graderDoc(doc)
	g := verifierInputs(doc, "")
	want := runcore.GraderInputs{V: 1, Grader: "verify",
		DocStripped: []string{StrippedCompletionReport, StrippedForecastPosterior, StrippedReview},
		DocSHA256:   runcore.SHA256Hex(clean), Hints: []string{}}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("verifierInputs = %+v\nwant          %+v", g, want)
	}
	if g := verifierInputs("# P\n", "look at x"); !reflect.DeepEqual(g.Hints, []string{runcore.HintFocusHint}) ||
		g.DocStripped == nil || len(g.DocStripped) != 0 {
		t.Errorf("verifierInputs with a hint = %+v", g)
	}
}

// All three verifier entry points hand the doc half of the inputs on; only the
// surprise auto-verify carries focus-hint.
func TestVerifierEntryPointsPassInputs(t *testing.T) {
	docPath := filepath.Join(t.TempDir(), "phase-1-thing.md")
	if err := os.WriteFile(docPath, []byte(graderFixtureDoc()), 0o644); err != nil {
		t.Fatal(err)
	}
	acq := worktree.Acquired{Path: t.TempDir(), Branch: "swarm/phase-1"}
	cases := map[string]struct {
		call  func(s *Service)
		hints []string
	}{
		"verifyRun": {func(s *Service) {
			s.verifyRun(1, phaseInfo{DocPath: docPath, VerifyMode: wsingest.VerifyNormal, Name: "P"}, acq, "done")
		}, []string{}},
		"surpriseVerifyRun": {func(s *Service) {
			s.SurpriseVerify = func(int64, string) (string, bool) { return "hint", true }
			s.surpriseVerifyRun(1, "uuid", phaseInfo{DocPath: docPath, Name: "P"}, acq, "done")
		}, []string{runcore.HintFocusHint}},
		"reverifyBody": {func(s *Service) {
			s.reverifyBody(1, phaseInfo{DocPath: docPath, VerifyMode: wsingest.VerifyNormal, Name: "P"}, acq)
		}, []string{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			v := &stubVerifier{}
			s := &Service{Verify: v}
			c.call(s)
			reqs := v.calls()
			if len(reqs) != 1 {
				t.Fatalf("VerifyPhase calls = %d, want 1", len(reqs))
			}
			in := reqs[0].Inputs
			if in.V != 1 || in.Grader != runcore.GraderVerify || len(in.DocStripped) != 3 || in.DocSHA256 == "" {
				t.Errorf("Inputs = %+v, want v=1 grader=verify, three tags and a doc sha", in)
			}
			if !reflect.DeepEqual(in.Hints, c.hints) {
				t.Errorf("hints = %v, want %v", in.Hints, c.hints)
			}
			// The engine's half is not phaserun's to fill.
			if in.Model != "" || in.PromptSHA256 != "" || in.DiffBase != "" {
				t.Errorf("Inputs = %+v: model, diff base and prompt sha are the engine's", in)
			}
		})
	}
}
