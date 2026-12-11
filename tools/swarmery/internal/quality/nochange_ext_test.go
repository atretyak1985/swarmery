package quality_test

// TestNoChangeExtended is the quality-gates plan's final extension of the
// NO-CHANGE BASELINE (phase 10). TestNoChange's golden was captured before any
// quality code existed and is never regenerated; this test adds the paths the
// later phases built — the planner prompt's quality paragraph (phase 6), the
// planning-time and report lints (phase 5), SC ↔ test traceability (phase 7) and
// the strict test-writer stage (phase 8) — for the same fixture: a project with
// no `quality` block and phase docs with no `**Quality:**` row.
//
// Its golden lives in its own file (testdata/nochange/golden_ext_test.go) so the
// phase 1 golden stays byte-identical. Regenerate THIS golden only with
//
//	go test ./internal/quality -run TestNoChangeExtended -update-ext
//
// and only when a change is meant to reach projects that never configured a
// quality level.

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/sctrace"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

var updateExt = flag.Bool("update-ext", false, "rewrite the TestNoChangeExtended golden")

const goldenExtFile = "testdata/nochange/golden_ext_test.go"

// gateInputs is what every gate keys on for one doc: the effective level the
// daemon resolves at run start (phaserun.resolveQuality's inputs) and the
// level-gated answers built on it.
func gateInputs(t *testing.T, pj, doc string, suites []tddcheck.Suite) map[string]any {
	t.Helper()
	project, set := quality.ProjectLevel(pj)
	header := wsingest.ParseQuality(doc)
	bands := map[string]any{}
	for _, band := range []string{"", "S", "M", "L", "XL"} {
		r := quality.Effective(quality.Inputs{Project: project, ProjectSet: set, Header: header, Band: band})
		bands["band:"+band] = map[string]string{"level": string(r.Level), "source": r.Source}
	}
	res := quality.Effective(quality.Inputs{Project: project, ProjectSet: set, Header: header})
	fl := func(l wsingest.ForecastLint) string { return l.Code }
	tdd := wsingest.ParseTDD(doc)
	return map[string]any{
		"header":    header,
		"effective": bands,
		"lints": map[string][]string{
			"planQuality":     lintCodes(wsingest.LintPlanQuality(doc, res.Level), fl),
			"reportDecisions": lintCodes(wsingest.LintReportDecisions(doc, res.Level), fl),
		},
		// Phase 7: phaserun.traceTarget computes nothing below standard.
		"specTraced": quality.AtLeast(res.Level, quality.Standard),
		"coversIDs":  nonNil(sctrace.IDs(headerCovers(doc))),
		// Phase 8: the test-writer stage runs only at strict with TDD on and
		// suites (phaserun.testWriterApplies, fresh branch assumed).
		"testWriter": res.Level == quality.Strict && tdd == "on" && len(suites) > 0,
	}
}

// headerCovers is the doc's `**Covers:**` header row, the ids traceability reads.
func headerCovers(doc string) string {
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "**Covers:**") {
			return line
		}
	}
	return ""
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// plannerBaseline is the plan-mode prompt's quality paragraph and PHASE B bullet
// for the fixture project — the two places phase 6 changed the prompt.
func plannerBaseline(pj string, tddSuites bool) map[string]any {
	opts := planning.PromptOptions{TDDSuites: tddSuites}
	opts.Quality, opts.QualitySet = quality.ProjectLevel(pj)
	prompt := planning.BuildPromptWith("add line items to orders", "", opts)
	rule, row := "", ""
	for _, line := range strings.Split(prompt, "\n") {
		switch {
		case strings.HasPrefix(line, "QUALITY LEVEL."):
			rule = line
		case strings.HasPrefix(line, "- Quality level"):
			row = line
		}
	}
	return map[string]any{
		"qualitySet":      opts.QualitySet,
		"qualityLevel":    string(opts.Quality),
		"rule":            rule,
		"row":             row,
		"asksNoQuestion":  strings.Contains(rule, "Otherwise ask no quality question, write no `**Quality:**` rows and behave as `off`."),
		"qualityRowCount": strings.Count(prompt, "**Quality:**"),
	}
}

func extendedBaseline(t *testing.T) string {
	t.Helper()
	projectJSON := stringConst(t, fixturesFile, "ProjectJSON")
	doc := stringConst(t, fixturesFile, "PhaseDoc")
	docNoTDD := stringConst(t, fixturesFile, "PhaseDocNoTDD")

	pdir := filepath.Join(t.TempDir(), ".claude")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	pj := filepath.Join(pdir, "project.json")
	if err := os.WriteFile(pj, []byte(projectJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	suites := tddcheck.Suites(pj)

	record := map[string]any{
		"planner":  plannerBaseline(pj, len(suites) > 0),
		"doc":      gateInputs(t, pj, doc, suites),
		"docNoTDD": gateInputs(t, pj, docNoTDD, suites),
	}
	b, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "`", `\`+"u0060") + "\n"
}

func TestNoChangeExtended(t *testing.T) {
	got := extendedBaseline(t)
	if *updateExt {
		src := "// Code generated by `go test ./internal/quality -run TestNoChangeExtended -update-ext`. DO NOT EDIT.\n" +
			"//\n" +
			"// TestNoChangeExtended's baseline: the paths quality-gates phases 5–8 added,\n" +
			"// for a project with no `quality` block and docs with no `**Quality:**` row.\n\n" +
			"package nochange\n\n" +
			"// GoldenExt is the recorded extended baseline (JSON).\n" +
			"const GoldenExt = `" + got + "`\n"
		if err := os.WriteFile(goldenExtFile, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", goldenExtFile)
		return
	}
	want := stringConst(t, goldenExtFile, "GoldenExt")
	if got != want {
		gl, wl := strings.Split(got, "\n"), strings.Split(want, "\n")
		for i := 0; i < len(gl) || i < len(wl); i++ {
			var g, w string
			if i < len(gl) {
				g = gl[i]
			}
			if i < len(wl) {
				w = wl[i]
			}
			if g != w {
				t.Fatalf("behaviour changed for a project with no quality configuration (line %d):\n got: %s\nwant: %s\n\nfull record:\n%s",
					i+1, g, w, got)
			}
		}
	}
}
