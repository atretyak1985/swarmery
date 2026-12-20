package phasestate

import (
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
)

// churnFixture is the needs-you mockup's decision card scenario (decision.png):
// a test-first churn decision over a pre-existing test file that an
// already-landed phase renamed, merged into this branch before this phase's own
// commits ran, with the renamed test passing at the tip.
func churnFixture() Facts {
	touch := false
	return Facts{
		CriteriaTotal: 6,
		CriteriaDone:  3,
		PRNumber:      1013,
		PRURL:         "https://github.com/org/repo/pull/1013",
		VerifyVerdict: "pass",
		Decision: &Decision{
			ID:       "D-9",
			Source:   DecisionSourceStop,
			Question: "Тест перейменувала фаза 2 — зняти позначку?",
			Options: []Option{
				{ID: phaserun.TDDOptionRelaunch},
				{ID: phaserun.TDDOptionAccept},
				{ID: phaserun.TDDOptionOff},
			},
			Churn: &ChurnFacts{
				File:            "Plans.deepLink.test.tsx",
				FileCommit:      "8e10c54abcdef",
				MergeCommit:     "088ee6ab1234",
				RenamedByPhase:  "фаза 2",
				OwnCommitsTouch: &touch,
			},
		},
	}
}

func TestHeadlineChurnNamesTheRenamingPhase(t *testing.T) {
	st := Derive(churnFixture())
	if st.Blocker.Code != CodeDecisionOpen {
		t.Fatalf("blocker code = %q, want %q", st.Blocker.Code, CodeDecisionOpen)
	}
	want := "Тест перейменувала фаза 2, а не ця. Зняти позначку?"
	if st.Blocker.Headline != want {
		t.Errorf("headline = %q, want %q", st.Blocker.Headline, want)
	}
	if st.Blocker.HeadlineKey != HeadlineKeyChurn {
		t.Errorf("headlineKey = %q, want %q", st.Blocker.HeadlineKey, HeadlineKeyChurn)
	}
}

func TestHeadlineChurnGenericWhenRenamingPhaseUnknown(t *testing.T) {
	f := churnFixture()
	f.Decision.Churn.RenamedByPhase = ""
	st := Derive(f)
	want := "Тест змінила інша фаза — зняти позначку?"
	if st.Blocker.Headline != want {
		t.Errorf("headline = %q, want %q", st.Blocker.Headline, want)
	}
	if st.Blocker.HeadlineKey != HeadlineKeyChurn {
		t.Errorf("headlineKey = %q, want %q", st.Blocker.HeadlineKey, HeadlineKeyChurn)
	}
}

func TestEvidenceChurnOrderAndContent(t *testing.T) {
	st := Derive(churnFixture())
	want := []Evidence{
		{Kind: EvidenceKindPR, Label: "PR #1013", Href: "https://github.com/org/repo/pull/1013"},
		{Kind: EvidenceKindCommit, Label: "коміт 8e10c54a"},
		{Kind: EvidenceKindMerge, Label: "злиття 088ee6ab"},
		{Kind: EvidenceKindFile, Label: "Plans.deepLink.test.tsx"},
		{Kind: EvidenceKindCheck, Label: "тест проходить"},
	}
	if !reflect.DeepEqual(st.Blocker.Evidence, want) {
		t.Errorf("evidence = %#v, want %#v", st.Blocker.Evidence, want)
	}
}

func TestEvidenceOmitsWhatIsMissing(t *testing.T) {
	f := churnFixture()
	f.PRNumber, f.PRURL = 0, ""
	f.VerifyVerdict = ""
	st := Derive(f)
	want := []Evidence{
		{Kind: EvidenceKindCommit, Label: "коміт 8e10c54a"},
		{Kind: EvidenceKindMerge, Label: "злиття 088ee6ab"},
		{Kind: EvidenceKindFile, Label: "Plans.deepLink.test.tsx"},
	}
	if !reflect.DeepEqual(st.Blocker.Evidence, want) {
		t.Errorf("evidence = %#v, want %#v", st.Blocker.Evidence, want)
	}
}

func TestRecommendedAcceptWhenOwnCommitsDoNotTouchChurnFile(t *testing.T) {
	st := Derive(churnFixture())
	for _, o := range st.Next.Options {
		want := o.ID == phaserun.TDDOptionAccept
		if o.Recommended != want {
			t.Errorf("option %s: recommended = %v, want %v", o.ID, o.Recommended, want)
		}
	}
}

func TestRecommendedNoneWhenOwnCommitsTouchChurnFile(t *testing.T) {
	f := churnFixture()
	touch := true
	f.Decision.Churn.OwnCommitsTouch = &touch
	st := Derive(f)
	for _, o := range st.Next.Options {
		if o.Recommended {
			t.Errorf("option %s: recommended = true, want none recommended (own commits touch the file)", o.ID)
		}
	}
}

func TestRecommendedNoneWhenOwnCommitsTouchUnknown(t *testing.T) {
	f := churnFixture()
	f.Decision.Churn.OwnCommitsTouch = nil
	st := Derive(f)
	for _, o := range st.Next.Options {
		if o.Recommended {
			t.Errorf("option %s: recommended = true, want none recommended (unknown)", o.ID)
		}
	}
}

// criterionImpossibleMissingMergeFixture is a stop decision whose agent-declared
// trigger is criterion-impossible, raised while a dependency the phase waits on
// has not merged yet — the rule table's second row: recommend the option that
// reruns the check once the dependency lands.
func criterionImpossibleMissingMergeFixture() Facts {
	return Facts{
		CriteriaTotal: 4,
		CriteriaDone:  1,
		Deps: []Dep{
			{Kind: "dep-unmerged", Summary: "фаза 2 не злита", PhaseID: 2, Seq: 2, Name: "фаза 2"},
		},
		Decision: &Decision{
			ID:       "D-11",
			Source:   DecisionSourceStop,
			Trigger:  "criterion-impossible",
			Question: "Критерій неможливий, поки не злита фаза 2.",
			Options: []Option{
				{ID: "rerun-after-merge", Label: "Повторити перевірку після злиття фази 2"},
				{ID: "split-off", Label: "Винести критерій в окрему фазу"},
			},
		},
	}
}

func TestRecommendedRerunAfterMergeWhenCriterionImpossibleOnUnmergedDep(t *testing.T) {
	st := Derive(criterionImpossibleMissingMergeFixture())
	for _, o := range st.Next.Options {
		want := o.ID == "rerun-after-merge"
		if o.Recommended != want {
			t.Errorf("option %s: recommended = %v, want %v", o.ID, o.Recommended, want)
		}
	}
}

func TestRecommendedNoneForCriterionImpossibleWithoutUnmergedDep(t *testing.T) {
	f := criterionImpossibleMissingMergeFixture()
	f.Deps = nil
	st := Derive(f)
	for _, o := range st.Next.Options {
		if o.Recommended {
			t.Errorf("option %s: recommended = true, want none (no unmerged dependency)", o.ID)
		}
	}
}

func TestHeadlineGenericFallsBackToQuestion(t *testing.T) {
	f := Facts{
		CriteriaTotal: 1,
		Decision: &Decision{
			ID:       "D-20",
			Source:   DecisionSourceStop,
			Question: "Агент зупинився без чіткого типу.",
		},
	}
	st := Derive(f)
	if st.Blocker.Headline != "Агент зупинився без чіткого типу." {
		t.Errorf("headline = %q, want the decision's own question", st.Blocker.Headline)
	}
	if st.Blocker.HeadlineKey != HeadlineKeyGeneric {
		t.Errorf("headlineKey = %q, want %q", st.Blocker.HeadlineKey, HeadlineKeyGeneric)
	}
}
