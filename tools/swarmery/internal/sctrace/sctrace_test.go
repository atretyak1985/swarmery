package sctrace

// SC-7: the SC ↔ test traceability primitives — tag parse, the state table and
// the never-downgrade merge.

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// showGit answers `git show <commit>:<path>` from a fixed table, and fails
// every other command — Tags must need nothing else.
type showGit struct {
	files map[string]string // "<commit>:<path>" → content
	calls []string
}

func (g *showGit) Run(_ string, args ...string) (string, error) {
	g.calls = append(g.calls, strings.Join(args, " "))
	if len(args) == 2 && args[0] == "show" {
		if body, ok := g.files[args[1]]; ok {
			return body, nil
		}
		return "", errors.New("fatal: path does not exist")
	}
	return "", errors.New("unexpected git call: " + strings.Join(args, " "))
}

func TestIDs(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		want []string
	}{
		{"comment", "// SC-3 proves the chip", []string{"SC-3"}},
		{"test name", "it('SC-4 renders the chip', () => {})", []string{"SC-4"}},
		{"several, deduped, first-seen order", "// SC-12 and SC-2, again SC-12", []string{"SC-12", "SC-2"}},
		{"word boundary before", "XSC-5 is not a tag", nil},
		{"word boundary after", "SC-30x is not a tag", nil},
		{"lowercase is not a tag", "sc-3", nil},
		{"no digits", "SC- alone", nil},
		{"none", "package app", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := IDs(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("IDs(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestTagsReadsTheFilesAtTheCommit(t *testing.T) {
	g := &showGit{files: map[string]string{
		"red1:internal/a/a_test.go": "package a\n\n// SC-3: the parser\nfunc TestA(t *testing.T) {}\n",
		"red1:web/src/b.test.tsx":   "it('SC-3 and SC-4 render', () => {});\n",
		"red1:internal/c/c_test.go": "package c // no tag\n",
	}}
	got := Tags("/repo", "red1", []string{
		"web/src/b.test.tsx",
		"internal/a/a_test.go",
		"internal/c/c_test.go",
		"internal/gone_test.go", // unreadable: skipped, not fatal
	}, g)
	want := map[string][]string{
		"SC-3": {"internal/a/a_test.go", "web/src/b.test.tsx"},
		"SC-4": {"web/src/b.test.tsx"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Tags = %v, want %v", got, want)
	}
	for _, c := range g.calls {
		if !strings.HasPrefix(c, "show red1:") {
			t.Fatalf("Tags ran %q, want only `git show red1:<path>`", c)
		}
	}
}

func TestTagsWithoutCommitOrGitIsEmpty(t *testing.T) {
	if got := Tags("/repo", "", []string{"a_test.go"}, &showGit{}); len(got) != 0 {
		t.Fatalf("Tags with no commit = %v, want empty", got)
	}
	if got := Tags("/repo", "red1", []string{"a_test.go"}, nil); len(got) != 0 {
		t.Fatalf("Tags with no git = %v, want empty", got)
	}
}

func TestState(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tagged  bool
		verdict string
		tddOn   bool
		want    string
	}{
		{"tagged + pass", true, "pass", true, Verified},
		{"tagged + fail", true, "fail", true, Partial},
		{"tagged + error", true, "error", true, Partial},
		{"tagged + not-applicable", true, "not-applicable", true, Partial},
		{"tagged, TDD off", true, "", false, Partial},
		{"tagged, TDD off, a stale pass never verifies", true, "pass", false, Partial},
		{"untagged + pass", false, "pass", true, None},
		{"untagged, TDD off", false, "", false, None},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := State(tc.tagged, tc.verdict, tc.tddOn); got != tc.want {
				t.Fatalf("State(%v, %q, %v) = %q, want %q", tc.tagged, tc.verdict, tc.tddOn, got, tc.want)
			}
		})
	}
}

func TestMergeNeverDowngrades(t *testing.T) {
	verified := Trace{State: Verified, Tests: []string{"a_test.go"}, PhaseID: 1}
	partial := Trace{State: Partial, Tests: []string{"b_test.go"}, PhaseID: 2}
	none := Trace{State: None, PhaseID: 3}

	for _, tc := range []struct {
		name       string
		prev, next Trace
		want       Trace
	}{
		{"first write", Trace{}, partial, partial},
		{"partial upgrades to verified", partial, verified,
			Trace{State: Verified, Tests: []string{"a_test.go", "b_test.go"}, PhaseID: 1}},
		{"verified is never downgraded by partial", verified, partial,
			Trace{State: Verified, Tests: []string{"a_test.go", "b_test.go"}, PhaseID: 1}},
		{"verified is never downgraded by none", verified, none, verified},
		{"none upgrades to partial", none, partial, partial},
		{"same phase re-run keeps the union", partial, Trace{State: Partial, Tests: []string{"c_test.go"}, PhaseID: 2},
			Trace{State: Partial, Tests: []string{"b_test.go", "c_test.go"}, PhaseID: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Merge(tc.prev, tc.next)
			if got.State != tc.want.State || got.PhaseID != tc.want.PhaseID {
				t.Fatalf("Merge = %+v, want %+v", got, tc.want)
			}
			if len(got.Tests) != len(tc.want.Tests) || (len(got.Tests) > 0 && !reflect.DeepEqual(got.Tests, tc.want.Tests)) {
				t.Fatalf("Merge tests = %v, want %v", got.Tests, tc.want.Tests)
			}
		})
	}
}

// Upsert goes through the store: one row per (task, SC), merged with what is
// already there, so a later phase never downgrades an earlier phase's verified.
func TestUpsertKeepsTheBestStateAcrossPhases(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "sctrace.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	if err := Upsert(db, 7, "SC-1", Trace{State: Verified, Tests: []string{"a_test.go"}, PhaseID: 11}, "2026-12-10T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := Upsert(db, 7, "SC-1", Trace{State: Partial, Tests: []string{"b_test.go"}, PhaseID: 12}, "2026-12-10T01:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := Upsert(db, 7, "SC-2", Trace{State: None, PhaseID: 12}, "2026-12-10T01:00:00Z"); err != nil {
		t.Fatal(err)
	}

	got, err := Load(db, 7)
	if err != nil {
		t.Fatal(err)
	}
	sc1, ok := got["SC-1"]
	if !ok || sc1.State != Verified || sc1.PhaseID != 11 ||
		!reflect.DeepEqual(sc1.Tests, []string{"a_test.go", "b_test.go"}) {
		t.Fatalf("SC-1 = %+v, want verified by phase 11 with both tests", sc1)
	}
	sc2, ok := got["SC-2"]
	if !ok || sc2.State != None || sc2.Tests == nil || len(sc2.Tests) != 0 {
		t.Fatalf("SC-2 = %+v, want none with [] tests", sc2)
	}
	if other, err := Load(db, 8); err != nil || len(other) != 0 {
		t.Fatalf("Load(other task) = %v, %v; want empty", other, err)
	}
}
