package phaserun

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Distinct markers, so each assertion names exactly one piece of the doc.
const (
	gdReportText    = "REPORT-TEXT: shipped everything, all green"
	gdPosteriorText = "POSTERIOR-MARKER"
	gdPriorText     = "PRIOR-MARKER"
	gdReviewText    = "REVIEW-FINDING-MARKER"
	gdLiveText      = "LIVE-EVIDENCE-MARKER"
)

// graderFixtureDoc is a phase doc shaped like a real one after a run and a
// review: ticks, a copy-paste prompt that QUOTES the stripped headings inside a
// fence, a forecast with both blocks, a filled report and a review round.
func graderFixtureDoc() string {
	return "# Phase 1 — Thing\n" +
		"Status: Done\n" +
		"**Verify:** normal\n" +
		"\n" +
		"## Copy-paste Agent Prompt\n" +
		"\n" +
		"```\n" +
		"Do the thing.\n" +
		"## Completion Report\n" +
		"fill it QUOTED-REPORT-HEADING\n" +
		"## Review\n" +
		"Verify:\n" +
		"- go test ./...\n" +
		"```\n" +
		"\n" +
		"## Acceptance Criteria\n" +
		"\n" +
		"- [x] first criterion\n" +
		"- [ ] second criterion\n" +
		"\n" +
		"## Decisions\n" +
		"\n" +
		"- D-1 — keep it\n" +
		"\n" +
		"## Forecast\n" +
		"\n" +
		"```yaml\n" +
		"kind: prior\n" +
		"note: " + gdPriorText + "\n" +
		"```\n" +
		"\n" +
		"```yaml\n" +
		"kind: posterior\n" +
		"note: " + gdPosteriorText + "\n" +
		"```\n" +
		"\n" +
		"## Completion Report\n" +
		"\n" +
		gdReportText + "\n" +
		"\n" +
		"### Live check on the dev daemon\n" +
		"\n" +
		gdLiveText + "\n" +
		"\n" +
		"## Review\n" +
		"\n" +
		"```yaml\n" +
		"kind: review\n" +
		"round: 1\n" +
		"verdict: FAIL\n" +
		"findings:\n" +
		"  - evidence: \"" + gdReviewText + "\"\n" +
		"```\n"
}

func TestGraderDocStripsReportPosteriorAndReview(t *testing.T) {
	clean, stripped := graderDoc(graderFixtureDoc())

	want := []string{StrippedCompletionReport, StrippedForecastPosterior, StrippedReview}
	if !reflect.DeepEqual(stripped, want) {
		t.Errorf("stripped = %v, want %v", stripped, want)
	}
	for _, gone := range []string{gdReportText, gdPosteriorText, gdReviewText, "kind: posterior", "kind: review"} {
		if strings.Contains(clean, gone) {
			t.Errorf("grader doc still carries %q:\n%s", gone, clean)
		}
	}
	for _, kept := range []string{
		"Status: Done", "- [x] first criterion", "- [ ] second criterion", "- D-1 — keep it",
		"kind: prior", gdPriorText, "## Forecast", "## Completion Report\n\n" + graderPlaceholder,
		"## Review\n\n" + graderPlaceholder, gdLiveText, "### Live check on the dev daemon",
	} {
		if !strings.Contains(clean, kept) {
			t.Errorf("grader doc lost %q:\n%s", kept, clean)
		}
	}
}

// A heading quoted inside a fenced block — the copy-paste prompt names both
// stripped headings — is document text, not a section.
func TestGraderDocLeavesFencedHeadingsAlone(t *testing.T) {
	clean, _ := graderDoc(graderFixtureDoc())
	if !strings.Contains(clean, "## Completion Report\nfill it QUOTED-REPORT-HEADING\n## Review\nVerify:\n- go test ./...\n```") {
		t.Errorf("the fenced copy-paste prompt was cut:\n%s", clean)
	}
}

func TestGraderDocIsIdempotent(t *testing.T) {
	once, _ := graderDoc(graderFixtureDoc())
	twice, stripped := graderDoc(once)
	if twice != once {
		t.Errorf("second pass changed the doc:\n--- once\n%s\n--- twice\n%s", once, twice)
	}
	if len(stripped) != 0 {
		t.Errorf("second pass stripped = %v, want none", stripped)
	}
}

// A doc without any of the three sections, or with them empty (the stub every
// plan ships), is returned byte-for-byte with nothing reported.
func TestGraderDocWithoutStrippableSectionsIsUnchanged(t *testing.T) {
	for name, doc := range map[string]string{
		"none":  "# Phase\n\n- [x] a\n\n## Risks\n\n- r\n",
		"stubs": "# Phase\n\n- [ ] a\n\n## Forecast\n\n```yaml\nkind: prior\nsize_band: M\n```\n\n## Completion Report\n",
		"empty": "",
	} {
		clean, stripped := graderDoc(doc)
		if clean != doc || stripped != nil {
			t.Errorf("%s: graderDoc = (%q, %v), want the doc unchanged and nil", name, clean, stripped)
		}
	}
}

// Only the forecast's posterior went: the tag set reports exactly that.
func TestGraderDocReportsOnlyWhatWasRemoved(t *testing.T) {
	doc := "# P\n\n## Forecast\n\n```yaml\nkind: prior\n```\n\n```yaml\nkind: posterior\n```\n\n## Completion Report\n\n"
	clean, stripped := graderDoc(doc)
	if !reflect.DeepEqual(stripped, []string{StrippedForecastPosterior}) {
		t.Errorf("stripped = %v, want [forecast-posterior]", stripped)
	}
	if strings.Contains(clean, "posterior") || !strings.Contains(clean, "kind: prior") {
		t.Errorf("forecast not reduced to its prior block:\n%s", clean)
	}
}

// The verifier's contract opens with its note and still declares the doc's
// Verify block to verify.ParseVerifyCommands, which builds its allow-list.
func TestVerifierContractKeepsTheVerifyBlock(t *testing.T) {
	c := verifierContract(graderFixtureDoc())
	if !strings.HasPrefix(c, verifierInputNote+"\n\n") {
		t.Errorf("contract does not open with the input note:\n%s", c)
	}
	cmds, ok := verify.ParseVerifyCommands(c)
	if !ok || len(cmds) != 1 || cmds[0] != "go test ./..." {
		t.Errorf("ParseVerifyCommands = (%v, %v), want ([go test ./...], true)", cmds, ok)
	}
	if strings.Contains(c, gdReportText) || strings.Contains(c, "kind: review") {
		t.Errorf("contract carries the report or a review block:\n%s", c)
	}
}

func TestLentDocDenials(t *testing.T) {
	got := lentDocDenials("/ws/plan/phase-1-thing.md")
	want := []string{
		"Read(./" + worktree.PlanDocDir + "/phase-1-thing.md)",
		"Read(//ws/plan/phase-1-thing.md)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lentDocDenials = %v, want %v", got, want)
	}
	if got := lentDocDenials(""); got != nil {
		t.Errorf("lentDocDenials(\"\") = %v, want nil", got)
	}
	// A comma would split the comma-joined --disallowedTools value: left out.
	if got := lentDocDenials("/ws/a,b/phase-1.md"); len(got) != 1 || strings.Contains(got[0], ",") {
		t.Errorf("lentDocDenials with a comma in the path = %v, want only the lent-copy rule", got)
	}
}

// phaseDocSection is the PHASE DOCUMENT block of a reviewer prompt — the role
// above it quotes a `kind: review` block of its own, which is not the doc's.
func phaseDocSection(t *testing.T, prompt string) string {
	t.Helper()
	const open = "PHASE DOCUMENT:\n----------------------------------------\n"
	i := strings.Index(prompt, open)
	if i < 0 {
		t.Fatalf("prompt has no PHASE DOCUMENT block:\n%s", prompt)
	}
	rest := prompt[i+len(open):]
	j := strings.Index(rest, "\n----------------------------------------\n")
	if j < 0 {
		t.Fatalf("PHASE DOCUMENT block is not closed:\n%s", prompt)
	}
	return rest[:j]
}

// The first round's prompt: the doc without the report, the posterior and the
// review rounds; the ticks, the input note and the Look first section present.
func TestReviewPromptFirstRoundIsGraderBlind(t *testing.T) {
	p := reviewPrompt("", "Phase 1 — Thing", graderFixtureDoc(), "DIFF STAT: one file", 7777, 1, lookFirstHits, "")
	for _, gone := range []string{gdReportText, gdPosteriorText, gdReviewText} {
		if strings.Contains(p, gone) {
			t.Errorf("first-round prompt carries %q", gone)
		}
	}
	if doc := phaseDocSection(t, p); strings.Contains(doc, "kind: review") || strings.Contains(doc, "kind: posterior") {
		t.Errorf("the phase document in the prompt still carries a review or posterior block:\n%s", doc)
	}
	for _, want := range []string{"- [x] first criterion", "Look first", reviewerInputNote, gdPriorText} {
		if !strings.Contains(p, want) {
			t.Errorf("first-round prompt lacks %q", want)
		}
	}
	// The note is its own paragraph right after the role and the daemon rule.
	if !strings.Contains(p, reviewerPreamble(7777)+"\n\n"+reviewerInputNote+"\n\nREVIEW ROUND: 1\n") {
		t.Errorf("the input note is not the paragraph after the preamble:\n%s", p)
	}
}

// The operator's repeat review reads a doc that by then carries two review
// rounds; none of them reaches the reviewer.
func TestRepeatReviewPromptCarriesNoReviewBlocks(t *testing.T) {
	const finding = "[{id: R1-1, type: correctness, file: a.go, line: 3, evidence: SWALLOWED-MARKER}]"
	s, db, p1, _, rv, _, _ := startReviewedWithDecisions(t,
		reviewerOutput("FAIL", finding), reviewerOutput("FAIL", finding), reviewerOutput("FAIL", finding))
	raw, err := os.ReadFile(phaseDocPath(t, db, p1))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), "kind: review"); n < 2 {
		t.Fatalf("the doc carries %d review blocks before the repeat, want ≥ 2 — the test would prove nothing", n)
	}
	s.Wt = &existingStubWt{stubWt: s.Wt.(*stubWt)}
	s.Git = &stubGit{head: stubBranchTip}
	start, err := s.AdmitRepeatReview(p1)
	if err != nil {
		t.Fatalf("AdmitRepeatReview: %v", err)
	}
	start()
	calls := rv.calls()
	if len(calls) != 3 {
		t.Fatalf("reviews = %d, want 3", len(calls))
	}
	p := calls[2].Prompt
	doc := phaseDocSection(t, p)
	if strings.Contains(doc, "kind: review") || strings.Contains(p, "SWALLOWED-MARKER") {
		t.Errorf("the repeat review's phase document carries an earlier round:\n%s", doc)
	}
	if !strings.Contains(doc, "## Review\n\n"+graderPlaceholder) || !strings.Contains(p, reviewerInputNote) {
		t.Errorf("the repeat review lacks the placeholder or the input note:\n%s", p)
	}
}

// All three verifier entry points hand over the grader contract and the
// lent-doc deny rules.
func TestVerifierInputsAreGraderBlind(t *testing.T) {
	docPath := filepath.Join(t.TempDir(), "phase-1-thing.md")
	if err := os.WriteFile(docPath, []byte(graderFixtureDoc()), 0o644); err != nil {
		t.Fatal(err)
	}
	acq := worktree.Acquired{Path: t.TempDir(), Branch: "swarm/phase-1"}
	cases := map[string]func(s *Service){
		"verifyRun": func(s *Service) {
			s.verifyRun(1, phaseInfo{DocPath: docPath, VerifyMode: wsingest.VerifyNormal, Name: "P"}, acq, "done")
		},
		"surpriseVerifyRun": func(s *Service) {
			s.SurpriseVerify = func(int64, string) (string, bool) { return "hint", true }
			s.surpriseVerifyRun(1, "uuid", phaseInfo{DocPath: docPath, Name: "P"}, acq, "done")
		},
		"reverifyBody": func(s *Service) {
			s.reverifyBody(1, phaseInfo{DocPath: docPath, VerifyMode: wsingest.VerifyNormal, Name: "P"}, acq)
		},
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			v := &stubVerifier{}
			s := &Service{Verify: v}
			call(s)
			reqs := v.calls()
			if len(reqs) != 1 {
				t.Fatalf("VerifyPhase calls = %d, want 1", len(reqs))
			}
			got := reqs[0]
			for _, gone := range []string{"kind: review", gdReportText, gdPosteriorText} {
				if strings.Contains(got.Prompt, gone) {
					t.Errorf("contract carries %q:\n%s", gone, got.Prompt)
				}
			}
			for _, want := range []string{verifierInputNote, "- [x] first criterion", "- [ ] second criterion", "\nVerify:\n"} {
				if !strings.Contains(got.Prompt, want) {
					t.Errorf("contract lacks %q:\n%s", want, got.Prompt)
				}
			}
			if !reflect.DeepEqual(got.ExtraDenied, lentDocDenials(docPath)) || len(got.ExtraDenied) != 2 {
				t.Errorf("ExtraDenied = %v, want %v", got.ExtraDenied, lentDocDenials(docPath))
			}
		})
	}
}
