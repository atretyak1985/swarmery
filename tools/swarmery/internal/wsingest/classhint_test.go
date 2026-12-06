package wsingest

import "testing"

func TestClassHint(t *testing.T) {
	cases := []struct {
		label    string
		hint     string
		autoLand bool
	}{
		// Landing wording, en.
		{"PR opened against main", ClassLand, true},
		{"push the branch", ClassLand, true},
		{"merge the branch into main", ClassLand, true},
		// The pattern is the baseline report's, unchanged: "merged" is not "merge".
		{"branch merged", "", false},
		{"open a pull request", ClassLand, true},
		{"gh pr create succeeds", ClassLand, true},
		// Landing wording, uk (the Latin "PR" carries it).
		{"PR відкрито в main", ClassLand, true},
		{"PR фази злито в main.", ClassLand, true},
		// The screenshot / design veto: LAND by wording, never auto-marked.
		{"PR description includes screenshots", ClassLand, false},
		{"PR має скріншот до і після", ClassLand, false},
		{"PR reviewed against the design", ClassLand, false},
		{"PR погоджено з дизайном", ClassLand, false},
		// Manual wording, en + uk.
		{"check the production console", ClassManual, false},
		{"verify manually in the browser", ClassManual, false},
		{"перевірено вручну", ClassManual, false},
		{"працює на прод", ClassManual, false},
		// Both match: the person wins.
		{"merge and check production", ClassManual, false},
		{"PR перевірено вручну", ClassManual, false},
		// Neither.
		{"go vet ./... is clean", "", false},
		{"тест зелений", "", false},
		// Word boundaries: no false hits inside longer words.
		{"Prometheus scrape added", "", false},
		{"pushover notification documented", "", false},
		{"продукт описано", "", false},
	}
	for _, c := range cases {
		if got := ClassHint(c.label); got != c.hint {
			t.Errorf("ClassHint(%q) = %q, want %q", c.label, got, c.hint)
		}
		if got := AutoLandable(c.label); got != c.autoLand {
			t.Errorf("AutoLandable(%q) = %v, want %v", c.label, got, c.autoLand)
		}
	}
}
