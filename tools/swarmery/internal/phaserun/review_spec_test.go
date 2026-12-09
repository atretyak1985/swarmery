package phaserun

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The `spec` finding class (proportional quality gates, phase 4): a review FAIL
// whose findings all say the phase doc itself is wrong goes to the operator, not
// into a fix round — at an effective quality level of standard or above. Every
// handover records its cause (spec | executor | incomplete).

// specFindings are two findings that both blame the doc.
const specFindings = "[{id: R1-1, type: spec, criterion: \"a\", evidence: \"criterion a contradicts the Goal\"}, " +
	"{id: R1-2, type: spec, criterion: \"b\", evidence: \"criterion b cannot be falsified\"}]"

// mixedFindings blame the doc once and the executor once.
const mixedFindings = "[{id: R1-1, type: spec, criterion: \"a\", evidence: \"criterion a contradicts the Goal\"}, " +
	"{id: R1-2, type: correctness, file: a.go, line: 3, evidence: \"the error is swallowed\"}]"

// handoverCauses lists the phase's recorded handover causes in order.
func handoverCauses(t *testing.T, db *sql.DB, phaseID int64) []string {
	t.Helper()
	rows, err := db.Query(`SELECT cause FROM review_handovers WHERE phase_id = ? ORDER BY id`, phaseID)
	if err != nil {
		t.Fatalf("review_handovers unreadable: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

// startReviewedAtQuality runs p1 through Start with the project's quality.level
// set to level ("" = no project.json, effective off) and a decision sink.
func startReviewedAtQuality(t *testing.T, level string, outputs ...string) (*sql.DB, int64, *stubRunner, *fakeReviewer, *fakeDecider) {
	t.Helper()
	dec := &fakeDecider{}
	_, db, p1, runner, rv, _ := startReviewedHook(t, func(s *Service) {
		s.ReviewDecisions = dec
		body := ""
		if level != "" {
			body = `{"quality":{"level":"` + level + `"}}`
		}
		setQualityProject(t, s, body)
	}, outputs...)
	return db, p1, runner, rv, dec
}

// (a) An all-spec FAIL at quality standard starts no fix round: the cycle is
// handed over at once with cause spec.
func TestReviewAllSpecFailHandsOverAtStandard(t *testing.T) {
	db, p1, runner, rv, dec := startReviewedAtQuality(t, "standard", reviewerOutput("FAIL", specFindings))

	var level string
	if err := db.QueryRow(`SELECT quality_level FROM epic_phases WHERE id=?`, p1).Scan(&level); err != nil || level != "standard" {
		t.Fatalf("stamped quality = %q (%v), want standard — the fixture did not set the level", level, err)
	}
	if n := runner.specCount(); n != 1 {
		t.Errorf("executor runs = %d, want 1 — an all-spec FAIL starts no fix round", n)
	}
	if n := len(rv.calls()); n != 1 {
		t.Errorf("reviews = %d, want 1", n)
	}
	if got := reviewFixRound(t, db, p1); got != maxAutoReviewRounds {
		t.Errorf("review_fix_round = %d, want %d — the cycle is handed over", got, maxAutoReviewRounds)
	}
	got := dec.all()
	if len(got) != 1 || got[0].Round != 1 || !strings.Contains(got[0].Reason, "the phase doc itself is wrong (spec)") {
		t.Errorf("decisions = %+v, want one round-1 decision whose reason says the doc is wrong (spec)", got)
	}
	if causes := handoverCauses(t, db, p1); strings.Join(causes, ",") != "spec" {
		t.Errorf("handover causes = %v, want [spec]", causes)
	}
}

// strict is above standard: the same all-spec FAIL hands over too.
func TestReviewAllSpecFailHandsOverAtStrict(t *testing.T) {
	db, p1, runner, _, _ := startReviewedAtQuality(t, "strict", reviewerOutput("FAIL", specFindings))
	if n := runner.specCount(); n != 1 {
		t.Errorf("executor runs = %d, want 1", n)
	}
	if causes := handoverCauses(t, db, p1); strings.Join(causes, ",") != "spec" {
		t.Errorf("handover causes = %v, want [spec]", causes)
	}
}

// (b) A mixed FAIL (spec plus correctness) keeps today's path — one fix round —
// and a round 2 that still fails hands over with cause executor.
func TestReviewMixedFailStartsFixRound(t *testing.T) {
	db, p1, runner, rv, dec := startReviewedAtQuality(t, "standard",
		reviewerOutput("FAIL", mixedFindings), reviewerOutput("FAIL", mixedFindings))
	if n := runner.specCount(); n != 2 {
		t.Fatalf("executor runs = %d, want 2 — a mixed FAIL starts the fix round", n)
	}
	if n := len(rv.calls()); n != 2 {
		t.Errorf("reviews = %d, want 2", n)
	}
	if got := dec.all(); len(got) != 1 || got[0].Round != 2 || !strings.Contains(got[0].Reason, "still fails after round 2") {
		t.Errorf("decisions = %+v, want one round-2 decision", got)
	}
	if causes := handoverCauses(t, db, p1); strings.Join(causes, ",") != "executor" {
		t.Errorf("handover causes = %v, want [executor]", causes)
	}
}

// (c) At quality off an all-spec FAIL behaves as today: one fix round.
func TestReviewAllSpecFailAtQualityOffStartsFixRound(t *testing.T) {
	db, p1, runner, _, dec := startReviewedAtQuality(t, "",
		reviewerOutput("FAIL", specFindings), reviewerOutput("PASS", "[]", "R1-1", "R1-2"))
	if n := runner.specCount(); n != 2 {
		t.Fatalf("executor runs = %d, want 2 — quality off keeps the fix round", n)
	}
	if got := dec.all(); len(got) != 0 {
		t.Errorf("decisions = %+v, want none — the fix round passed", got)
	}
	if got := reviewFixRound(t, db, p1); got != 0 {
		t.Errorf("review_fix_round = %d, want 0 after the passing round 2", got)
	}
	if causes := handoverCauses(t, db, p1); len(causes) != 0 {
		t.Errorf("handover causes = %v, want none", causes)
	}
}

// An incomplete review's handover records cause incomplete.
func TestReviewIncompleteHandoverRecordsCause(t *testing.T) {
	db, p1, _, _, _ := startReviewedAtQuality(t, "standard", "- P0 internal/x.go:12 — the error is swallowed.\nVERDICT: FAIL")
	if causes := handoverCauses(t, db, p1); strings.Join(causes, ",") != "incomplete" {
		t.Errorf("handover causes = %v, want [incomplete]", causes)
	}
}

// (f) The reviewer brief carries the plan README's `## Decisions` block verbatim,
// under a line saying decided D-n are not findings — and nothing extra when the
// README has no such section (or there is no README).
func TestReviewPromptCarriesPlanDecisions(t *testing.T) {
	const decisions = "- **D-1** — the store is SQLite.\n- **D-2** — no new route for the panel."
	cases := []struct {
		name   string
		readme string // "" = no README at all
		want   bool
	}{
		{"with decisions", "# Plan\n\n## Decisions\n\n" + decisions + "\n\n## Risks\n\n- a risk the reviewer must not see here\n", true},
		{"without decisions", "# Plan\n\n## Risks\n\n- a risk\n", false},
		{"no readme", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, _, p1, info := reviewFixture(t)
			if c.readme != "" {
				if err := os.WriteFile(filepath.Join(filepath.Dir(info.DocPath), "README.md"), []byte(c.readme), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			dir, base := gitRepo(t)
			rv := &fakeReviewer{outputs: []string{reviewerOutput("PASS", "[]")}}
			s.Review = rv
			if verdict, _ := s.reviewRun(p1, info, worktree.Acquired{Path: dir, StartPoint: base}, "done", GuardResult{}); verdict != "pass" {
				t.Fatalf("verdict = %q, want pass", verdict)
			}
			p := rv.calls()[0].Prompt
			has := strings.Contains(p, "PLAN DECISIONS")
			if has != c.want {
				t.Fatalf("prompt carries PLAN DECISIONS = %v, want %v:\n%s", has, c.want, p)
			}
			if !c.want {
				return
			}
			if !strings.Contains(p, decisions) {
				t.Errorf("the README's ## Decisions block is not in the prompt verbatim:\n%s", p)
			}
			if !strings.Contains(p, "decided D-n are not findings") {
				t.Errorf("the prompt lacks the line saying decided D-n are not findings:\n%s", p)
			}
			if strings.Contains(p, "a risk the reviewer must not see here") {
				t.Errorf("the prompt carries README text outside ## Decisions:\n%s", p)
			}
			if strings.Index(p, "PLAN DECISIONS") > strings.Index(p, "PHASE DOCUMENT:") {
				t.Errorf("the decisions come after the phase document; want them before it")
			}
		})
	}
}

// The reviewer contract names `spec` among the finding types, with a definition.
func TestReviewerRoleListsSpecType(t *testing.T) {
	if !strings.Contains(reviewerRole, "| quality | spec") {
		t.Errorf("reviewerRole's type: comment lacks spec")
	}
	if !strings.Contains(reviewerRole, "spec — ") {
		t.Errorf("reviewerRole lacks a one-line definition of spec")
	}
}
