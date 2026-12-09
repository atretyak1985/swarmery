package wsingest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseQuality(t *testing.T) {
	cases := []struct {
		name, doc, want string
	}{
		{"absent", "# Phase 1\n**TDD:** on\n\n## Goal\n", ""},
		{"prose form", "# Phase 1\n**Quality:** strict\n", "strict"},
		{"reason kept verbatim", "# Phase 1\n**Quality:** strict — D-3 (migration)\n", "strict — D-3 (migration)"},
		{"operator off", "# Phase 1\n**Quality:** off — operator\n", "off — operator"},
		{"table form", "# Phase 1\n| **Quality** | standard |\n", "standard"},
		{"table form with colon", "# Phase 1\n| **Quality:** | auto |\n", "auto"},
		{"surrounding whitespace trimmed", "# Phase 1\n**Quality:**    standard   \n", "standard"},
		{"garbage is returned as written", "# Phase 1\n**Quality:** bananas\n", "bananas"},
		{"quoted under a later section is ignored",
			"# Phase 1\n**TDD:** on\n\n## Copy-paste Agent Prompt\n\n**Quality:** strict\n", ""},
		{"first header row wins",
			"# Phase 1\n**Quality:** standard\n**Quality:** strict\n", "standard"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ParseQuality(c.doc); got != c.want {
				t.Fatalf("ParseQuality = %q, want %q", got, c.want)
			}
		})
	}
}

func hasLint(ls []PhaseDocLint, code string) bool {
	for _, l := range ls {
		if l.Code == code {
			return true
		}
	}
	return false
}

func TestLintQualityInvalid(t *testing.T) {
	const effort = "**Effort:** high\n"
	cases := []struct {
		name string
		doc  string
		want bool
	}{
		{"absent", "# P\n" + effort, false},
		{"strict", "# P\n" + effort + "**Quality:** strict\n", false},
		{"standard with reason", "# P\n" + effort + "**Quality:** standard — D-3\n", false},
		{"off operator", "# P\n" + effort + "**Quality:** off — operator\n", false},
		{"auto", "# P\n" + effort + "**Quality:** Auto\n", false},
		{"garbage", "# P\n" + effort + "**Quality:** bananas\n", true},
		{"empty value", "# P\n" + effort + "| **Quality** | — |\n", true},
		{"garbage in a quoted prompt is not linted", "# P\n" + effort + "\n## Prompt\n**Quality:** bananas\n", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := hasLint(LintPhaseDoc(c.doc), "quality_invalid"); got != c.want {
				t.Fatalf("quality_invalid linted = %v, want %v (%+v)", got, c.want, LintPhaseDoc(c.doc))
			}
		})
	}
	// A finished doc is history and is never linted.
	done := "# P\n" + effort + "**Quality:** bananas\n\n## Completion Report\n\nShipped.\n"
	if hasLint(LintPhaseDoc(done), "quality_invalid") {
		t.Fatal("a doc with a Completion Report must not be linted")
	}
}

// The scan stores the header row verbatim on epic_phases.quality_header, and a
// deleted row retracts it back to empty.
func TestApplyEpicsStoresQualityHeader(t *testing.T) {
	db := carryFixture(t)
	warn, _ := collectWarn(t)
	readme := "# Epic\n\n| # | Phase | Doc | Depends on |\n|---|---|---|---|\n" +
		"| 1 | Without | `phase-1.md` | — |\n" +
		"| 2 | With | `phase-2.md` | 1 |\n"
	dir := writePlan(t, map[string]string{
		"README.md":  readme,
		"phase-1.md": "# Phase 1 — Without\n**TDD:** on\n\n## Goal\n\n**Quality:** strict\n\n- [ ] a\n",
		"phase-2.md": "# Phase 2 — With\n**Quality:** strict — D-3 (migration)\n\n## Goal\n\n- [ ] b\n",
	})
	applyPhases(t, db, parsePlan(dir, warn))

	read := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		rows, err := db.Query(`SELECT doc_path, quality_header FROM epic_phases WHERE workspace_task_id = ?`, carryTaskID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var doc, h string
			if err := rows.Scan(&doc, &h); err != nil {
				t.Fatal(err)
			}
			out[filepath.Base(doc)] = h
		}
		return out
	}
	got := read()
	if got["phase-1.md"] != "" {
		t.Errorf("phase-1 quality_header = %q, want '' (the row is quoted below the header)", got["phase-1.md"])
	}
	if got["phase-2.md"] != "strict — D-3 (migration)" {
		t.Errorf("phase-2 quality_header = %q, want the row verbatim", got["phase-2.md"])
	}

	if err := os.WriteFile(filepath.Join(dir, "phase-2.md"), []byte("# Phase 2 — With\n\n- [ ] b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	applyPhases(t, db, parsePlan(dir, warn))
	if got := read(); got["phase-2.md"] != "" {
		t.Errorf("after deleting the row quality_header = %q, want ''", got["phase-2.md"])
	}
}
