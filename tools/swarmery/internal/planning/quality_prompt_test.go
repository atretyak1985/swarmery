package planning

import (
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
)

// The risk signals the planner judges from the repo and the request (phase 6 of
// proportional quality gates). Every level that may ask the quality question
// lists them; a project that turned quality off never sees them.
var qualitySignalPhrases = []string{
	"schema or data migration",
	"auth, permissions or RBAC",
	"payments or billing",
	"data deletion",
	"a public API or contract change",
	"sized L or XL",
	"≥ 10 callers",
}

// TestQualityPrompt pins what the plan-mode prompt tells the planner about the
// quality level for each value of the project's `quality.level`, and for a
// project.json that carries no `quality` block at all.
func TestQualityPrompt(t *testing.T) {
	const idea, root = "add a billing export", "/ws-root"
	render := func(l quality.Level, set bool) string {
		return BuildPromptWith(idea, root, PromptOptions{Quality: l, QualitySet: set})
	}

	t.Run("auto", func(t *testing.T) {
		p := render(quality.Auto, true)
		for _, want := range append([]string{
			"`quality.level` is `auto`",
			"ask ONE quality question",
			"at most once per plan",
			`"id":"quality-level"`,
			`"type":"single_select"`,
			`"costToChange":"cheap"`,
			"`off`, `standard` and `strict`",
			`"recommended":true`,
			"otherwise ask no quality question and use `standard`",
			"`**Quality:** strict — D-3 (migration)`",
			"`**TDD:**` stays a per-phase decision",
			"never write `off — operator`",
		}, qualitySignalPhrases...) {
			if !strings.Contains(p, want) {
				t.Errorf("auto prompt lacks %q", want)
			}
		}
		// PHASE B: every phase doc carries a row with its reason.
		if !strings.Contains(p, "every phase doc's header block carries a `**Quality:**` row") {
			t.Error("auto prompt does not require a **Quality:** row per phase in PHASE B")
		}
		assertQualityInPhaseB(t, p)
	})

	t.Run("off", func(t *testing.T) {
		p := render(quality.Off, true)
		for _, want := range []string{
			"`quality.level` is `off`",
			"never ask a quality question",
			"write no `**Quality:**` rows",
		} {
			if !strings.Contains(p, want) {
				t.Errorf("off prompt lacks %q", want)
			}
		}
		for _, banned := range append([]string{`"id":"quality-level"`, "ask ONE quality question"}, qualitySignalPhrases...) {
			if strings.Contains(p, banned) {
				t.Errorf("off prompt still carries %q — the operator turned quality off", banned)
			}
		}
	})

	for _, floor := range []quality.Level{quality.Standard, quality.Strict} {
		t.Run(string(floor), func(t *testing.T) {
			p := render(floor, true)
			for _, want := range []string{
				"`quality.level` is `" + string(floor) + "`",
				"a floor",
				"ask no quality question",
				"never below `" + string(floor) + "`",
				"never write `off — operator`",
			} {
				if !strings.Contains(p, want) {
					t.Errorf("%s prompt lacks %q", floor, want)
				}
			}
			if strings.Contains(p, `"id":"quality-level"`) || strings.Contains(p, "ask ONE quality question") {
				t.Errorf("%s prompt still asks the quality question — the level is set", floor)
			}
			if floor == quality.Standard && !strings.Contains(p, "higher than the floor") {
				t.Error("standard prompt does not let the planner raise a phase above the floor")
			}
			assertQualityInPhaseB(t, p)
		})
	}

	t.Run("no block", func(t *testing.T) {
		p := render("", false)
		for _, want := range append([]string{
			"no `quality` block",
			"ask ONE quality question",
			"only when a STRONG risk signal is present",
			`"costToChange":"cheap"`,
			"behave as `off`",
		}, qualitySignalPhrases...) {
			if !strings.Contains(p, want) {
				t.Errorf("no-block prompt lacks %q", want)
			}
		}
		// The zero options render the same prompt: BuildPrompt is the no-block case.
		if got := BuildPrompt(idea, root); got != p {
			t.Error("BuildPrompt differs from the no-block prompt")
		}
		assertQualityInPhaseB(t, p)
	})

	// The quality paragraph belongs to the plan prompt only; the revise prompt
	// keeps its own contract.
	t.Run("revise untouched", func(t *testing.T) {
		r := BuildRevisePrompt(ReviseInput{Reason: "r", PlanDir: "/p/plan", ScratchDir: "/s/uuid"})
		if strings.Contains(r, "quality.level") {
			t.Error("the revise prompt carries the quality paragraph")
		}
	})
}

// assertQualityInPhaseB: the `**Quality:**` row rule sits in PHASE B, after the
// PROCEED trigger, not only in the interview protocol.
func assertQualityInPhaseB(t *testing.T, p string) {
	t.Helper()
	i := strings.Index(p, "PHASE B — PLAN")
	if i < 0 {
		t.Fatal("no PHASE B in the prompt")
	}
	if !strings.Contains(p[i:], "**Quality:**") {
		t.Error("PHASE B says nothing about the **Quality:** row")
	}
}
