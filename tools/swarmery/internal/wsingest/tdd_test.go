package wsingest

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseTDD(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  string
		want string
	}{
		{"absent", "# Phase 1\nStatus: Pending\n**Verify:** normal\n", TDDOff},
		{"on", "# Phase 1\nStatus: Pending\n**TDD:** on\n", TDDOn},
		{"table row", "# Phase 1\n| **TDD** | on |\n", TDDOn},
		{"yes", "# Phase 1\n**TDD:** yes\n", TDDOn},
		{"true", "# Phase 1\n**TDD:** TRUE\n", TDDOn},
		{"off", "# Phase 1\n**TDD:** off\n", TDDOff},
		{"none", "# Phase 1\n**TDD:** none\n", TDDOff},
		{"unrecognized degrades to off", "# Phase 1\n**TDD:** sometimes\n", TDDOff},
		{
			name: "a line past the header block is someone else's phase",
			doc:  "# Phase 1\nStatus: Pending\n\n## Copy-paste Agent Prompt\n\n**TDD:** on\n",
			want: TDDOff,
		},
		{
			name: "the first declaration wins",
			doc:  "# Phase 1\n**TDD:** on\n**TDD:** off\n",
			want: TDDOn,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseTDD(tc.doc); got != tc.want {
				t.Fatalf("ParseTDD = %q, want %q", got, tc.want)
			}
		})
	}
}

// The header bound is the same one ParseDocVerify uses, and it is load-bearing:
// every phase doc in this workspace embeds a copy-paste prompt, and a `**TDD:**`
// line quoted inside one describes another phase.
func TestParseTDDStopsAtTheFirstSection(t *testing.T) {
	doc := "# Phase 1\nStatus: Pending\n## Goal\n**TDD:** on\n"
	if got := ParseTDD(doc); got != TDDOff {
		t.Fatalf("ParseTDD = %q, want %q", got, TDDOff)
	}
}

func TestParseTDDAllow(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  string
		want []string
	}{
		{"absent", "# Phase 1\n**TDD:** on\n", nil},
		{
			name: "comma separated, backticks stripped",
			doc:  "# Phase 1\n**TDD:** on\n**TDD allow:** `internal/a_test.go`, `web/src/b.test.tsx`\n",
			want: []string{"internal/a_test.go", "web/src/b.test.tsx"},
		},
		{
			name: "a path with a reason, as the churn Fix writes it",
			doc:  "# Phase 1\n**TDD allow:** `internal/old_test.go` — TestOld covered a removed flag, web/src/b.test.tsx — renamed, see D-2\n",
			want: []string{"internal/old_test.go", "web/src/b.test.tsx"},
		},
		{
			name: "a comma inside a reason is not a path",
			doc:  "# Phase 1\n**TDD allow:** internal/old_test.go — obsolete, the flag is gone\n",
			want: []string{"internal/old_test.go"},
		},
		{
			name: "a single path",
			doc:  "# Phase 1\n**TDD allow:** internal/a_test.go\n",
			want: []string{"internal/a_test.go"},
		},
		{
			name: "none / empty is no release",
			doc:  "# Phase 1\n**TDD allow:** none\n",
			want: nil,
		},
		{
			name: "table row form",
			doc:  "# Phase 1\n| **TDD allow** | `internal/a_test.go` |\n",
			want: []string{"internal/a_test.go"},
		},
		{
			name: "quoted inside a prompt does not count",
			doc:  "# Phase 1\n\n## Prompt\n**TDD allow:** `internal/a_test.go`\n",
			want: nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseTDDAllow(tc.doc); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseTDDAllow = %#v, want %#v", got, tc.want)
			}
		})
	}
}

// The projection: a doc's `**TDD:**` / `**TDD allow:**` reach epic_phases, and a
// doc that declares nothing writes the column's own default rather than a NULL.
func TestParsePlanProjectsTDD(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "README.md"), "| # | Phase | Doc | Depends on |\n|---|---|---|---|\n| 1 | One | phase-1-a.md | — |\n| 2 | Two | phase-2-b.md | — |\n")
	writeFile(t, filepath.Join(dir, "phase-1-a.md"), "# One\nStatus: Pending\n**TDD:** on\n**TDD allow:** `internal/a_test.go`\n\n- [ ] a\n")
	writeFile(t, filepath.Join(dir, "phase-2-b.md"), "# Two\nStatus: Pending\n\n- [ ] b\n")

	phases := parsePlan(dir, func(string, ...any) {})
	if len(phases) != 2 {
		t.Fatalf("parsePlan returned %d phases, want 2", len(phases))
	}
	if phases[0].tddMode != TDDOn {
		t.Fatalf("phase 1 tddMode = %q, want %q", phases[0].tddMode, TDDOn)
	}
	if !reflect.DeepEqual(phases[0].tddAllow, []string{"internal/a_test.go"}) {
		t.Fatalf("phase 1 tddAllow = %#v", phases[0].tddAllow)
	}
	if phases[1].tddMode != TDDOff {
		t.Fatalf("phase 2 tddMode = %q, want %q", phases[1].tddMode, TDDOff)
	}
	if phases[1].tddAllow != nil {
		t.Fatalf("phase 2 tddAllow = %#v, want nil", phases[1].tddAllow)
	}
}
