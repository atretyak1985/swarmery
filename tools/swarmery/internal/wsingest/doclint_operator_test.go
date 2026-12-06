package wsingest

import (
	"strings"
	"testing"
)

// lintCodes is each lint's code, in order.
func lintCodes(ls []ForecastLint) []string {
	out := make([]string, 0, len(ls))
	for _, l := range ls {
		out = append(out, l.Code)
	}
	return out
}

func TestLintOperatorUnmarked(t *testing.T) {
	for _, c := range []struct {
		name, criterion string
		want            bool
	}{
		{"en paid", "- [ ] Run the paid eval against the model API", true},
		{"en billable", "- [ ] Spin up a billable GPU node", true},
		{"en api key", "- [ ] Configure the API key for the exporter", true},
		{"en credentials", "- [ ] Rotate the registry credentials", true},
		{"en screenshot", "- [ ] Attach a screenshot of the new panel", true},
		{"en physical device", "- [ ] Flash the firmware on a physical device", true},
		{"en translation files", "- [ ] Import the translation files from the vendor", true},
		{"en operator provides", "- [ ] The operator provides the fixture dump", true},
		{"en land worded", "- [ ] Open a PR and merge it", true},
		{"en manual worded", "- [ ] Check the console in production", true},
		{"uk ключ API", "- [ ] Додати ключ API у конфіг", true},
		{"uk облікові", "- [ ] Оновити облікові дані реєстру", true},
		{"uk скріншот", "- [ ] Додати Скріншот панелі", true},
		{"uk фізичн", "- [ ] Перевірити на фізичному пристрої", true},
		{"uk файли перекладу", "- [ ] Отримати файли перекладу", true},
		{"uk оператор надає", "- [ ] Оператор надає дамп бази", true},
		{"uk вручну", "- [ ] Перевірити вручну на проді", true},
		{"plain code work", "- [ ] `ParseFoo` table test is green", false},
		{"marked land", "- [ ] [LAND] PR merged into main", false},
		{"marked manual", "- [ ] [MANUAL] Attach a screenshot", false},
		{"ticked", "- [x] Run the paid eval", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := "# Phase 1\n\n## Acceptance Criteria\n\n" + c.criterion + "\n\n## Completion Report\n"
			got := LintOperatorUnmarked(doc)
			if c.want != (len(got) == 1) {
				t.Fatalf("lints = %+v, want lint=%v", got, c.want)
			}
			if c.want {
				if got[0].Code != LintCriterionOperatorUnmarked {
					t.Errorf("code = %q", got[0].Code)
				}
				if !strings.Contains(got[0].Message, "mark it [LAND]/[MANUAL] or move it to an operator phase") {
					t.Errorf("message lacks the advice: %q", got[0].Message)
				}
			}
		})
	}
}

func TestLintOperatorUnmarkedSkipsFencesAndHistory(t *testing.T) {
	fenced := "# P\n\n```text\n- [ ] Run the paid eval\n```\n\n- [ ] add the column\n"
	if got := LintOperatorUnmarked(fenced); len(got) != 0 {
		t.Errorf("a fenced criterion was linted: %+v", got)
	}
	done := "# P\n\n- [ ] Run the paid eval\n\n## Completion Report\n\nShipped.\n"
	if got := LintOperatorUnmarked(done); len(got) != 0 {
		t.Errorf("a doc with a filled Completion Report was linted: %+v", got)
	}
	two := "# P\n\n- [ ] Run the paid eval\n- [ ] Attach a screenshot\n- [ ] add the column\n"
	if got := LintOperatorUnmarked(two); len(got) != 2 {
		t.Errorf("lints = %+v, want one per operator criterion (2)", got)
	}
}

const guardOwnDocHead = "# Phase 2\n\n## Files to Create / Files to Modify\n\n" +
	"- Modify `tools/app/web/src/pages/Plans.tsx` and `internal/api/epics.go:1143`.\n" +
	"- Move `guardGlobMatch` (`internal/phaserun/guardcheck.go:544-560`).\n\n" +
	"## Acceptance Criteria\n\n- [ ] it works\n\n"

func guardOwnDoc(protected, allow string, forecastFiles string) string {
	g := "## Guard\n\n```yaml\nkind: guard\nprotected_paths:\n" + protected + "stop_if:\n  - protected path\n" + allow + "```\n\n"
	f := ""
	if forecastFiles != "" {
		f = "## Forecast\n\n```yaml\nkind: prior\nareas: [x]\nfiles: [" + forecastFiles + "]\nsize_band: S\n```\n\n"
	}
	return guardOwnDocHead + g + f + "## Completion Report\n"
}

func TestLintGuardOwnFiles(t *testing.T) {
	for _, c := range []struct {
		name, protected, allow, forecast string
		wantPairs                        []string // substrings of the one lint; nil ⇒ no lint
	}{
		{
			name:      "files section path matches",
			protected: "  - \"tools/app/web/src/**/*\"\n",
			wantPairs: []string{"`tools/app/web/src/pages/Plans.tsx` (protected by `tools/app/web/src/**/*`)"},
		},
		{
			name:      "line suffix stripped",
			protected: "  - \"internal/api/*.go\"\n",
			wantPairs: []string{"`internal/api/epics.go` (protected by `internal/api/*.go`)"},
		},
		{
			name:      "line range suffix stripped",
			protected: "  - \"internal/phaserun/guardcheck.go\"\n",
			wantPairs: []string{"`internal/phaserun/guardcheck.go` (protected by"},
		},
		{
			name:      "allow exempts",
			protected: "  - \"tools/app/web/src/**/*\"\n",
			allow:     "allow:\n  - \"tools/app/web/src/pages/Plans.tsx\"\n",
		},
		{
			name:      "allow glob exempts",
			protected: "  - \"internal/**/*.go\"\n",
			allow:     "allow:\n  - \"internal/**\"\n",
		},
		{
			name:      "forecast files path matches",
			protected: "  - \"pkg/store/migrations/*\"\n",
			forecast:  "pkg/store/migrations/0130_x.sql, pkg/store/store.go",
			wantPairs: []string{"`pkg/store/migrations/0130_x.sql` (protected by `pkg/store/migrations/*`)"},
		},
		{
			name:      "both sources, one lint",
			protected: "  - \"tools/app/web/src/**/*\"\n  - \"pkg/**/*_test.go\"\n",
			forecast:  "pkg/a/b_test.go",
			wantPairs: []string{"2 file(s)", "`tools/app/web/src/pages/Plans.tsx`", "`pkg/a/b_test.go` (protected by `pkg/**/*_test.go`)"},
		},
		{
			name:      "no collision",
			protected: "  - \".github/workflows/*.yml\"\n",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := LintGuardOwnFiles(guardOwnDoc(c.protected, c.allow, c.forecast))
			if c.wantPairs == nil {
				if len(got) != 0 {
					t.Fatalf("lints = %+v, want none", got)
				}
				return
			}
			if len(got) != 1 || got[0].Code != LintGuardProtectsOwnFiles {
				t.Fatalf("lints = %+v, want one %s", got, LintGuardProtectsOwnFiles)
			}
			for _, w := range c.wantPairs {
				if !strings.Contains(got[0].Message, w) {
					t.Errorf("message %q lacks %q", got[0].Message, w)
				}
			}
		})
	}
}

func TestLintGuardOwnFilesNoGuardOrHistory(t *testing.T) {
	if got := LintGuardOwnFiles(guardOwnDocHead); got != nil {
		t.Errorf("no guard: lints = %+v", got)
	}
	filled := strings.Replace(guardOwnDoc("  - \"tools/app/web/src/**/*\"\n", "", ""), "## Completion Report\n", "## Completion Report\n\nShipped.\n", 1)
	if got := LintGuardOwnFiles(filled); got != nil {
		t.Errorf("filled report: lints = %+v", got)
	}
	// A posterior's files are the executor's, not the plan's: not read.
	post := strings.Replace(guardOwnDoc("  - \"pkg/**\"\n", "", "pkg/a.go"), "kind: prior", "kind: posterior", 1)
	if got := LintGuardOwnFiles(post); got != nil {
		t.Errorf("posterior files linted: %+v", got)
	}
	if codes := lintCodes(LintGuardOwnFiles(guardOwnDoc("  - \"pkg/**\"\n", "", "pkg/a.go"))); len(codes) != 1 {
		t.Errorf("prior files not linted: %v", codes)
	}
}
