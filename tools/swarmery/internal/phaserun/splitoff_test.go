package phaserun

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// splitReadme is the fixture plan's README: phases 1 and 2, a Repo column.
const splitReadme = "# My Epic\n\n## Phases\n\n" +
	"| # | Phase | Doc | Depends on | Repo |\n" +
	"|---|-------|-----|------------|------|\n" +
	"| 1 | Schema | `phase-1-schema.md` | — | /repo/p |\n" +
	"| 2 | UI | `phase-2-ui.md` | 1 | /repo/p |\n" +
	"\nCritical path: 1 → 2.\n"

// splitManifest is the fixture plan's manifest, keys in the planner's order.
const splitManifest = `{
  "task": "my-epic",
  "source": "planner",
  "planner": "planner",
  "phases": [
    { "id": 1, "file": "phase-1-schema.md", "title": "Schema", "repos": ["/repo/p"], "depends_on": [],
      "parallel_group": null, "kind": "implementation", "manual_legs": false },
    { "id": 2, "file": "phase-2-ui.md", "title": "UI", "repos": ["/repo/p"], "depends_on": [1],
      "parallel_group": null, "kind": "implementation", "manual_legs": false }
  ]
}
`

// splitService is ciService with the plan's README and manifest written beside
// phase 1's doc.
func splitService(t *testing.T) (s *Service, r *stubRunner, taskID, p1 int64, docPath string) {
	t.Helper()
	s, r, taskID, p1, docPath = ciService(t)
	dir := filepath.Dir(docPath)
	mustWriteDoc(t, filepath.Join(dir, "README.md"), splitReadme)
	mustWriteDoc(t, filepath.Join(dir, "manifest.json"), splitManifest)
	return s, r, taskID, p1, docPath
}

// SC-3: split-off creates the follow-up phase doc with the moved criteria, adds
// its README row and manifest entry (still valid JSON), removes the criteria
// from the stopped doc and writes the D-n line there.
func TestSplitOffMovesCriteriaIntoANewPhase(t *testing.T) {
	s, r, taskID, p1, docPath := splitService(t)
	blockWithCriterionStop(t, s, r, p1, ciStop)
	dir := filepath.Dir(docPath)

	got, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: mdfence.StopOptionSplitOff}, answerAt(t))
	if err != nil {
		t.Fatal(err)
	}
	const wantAnswer = "split-off: phase-3 (2 пункти)"
	if got.Status != store.DecisionDecided || got.Answer != wantAnswer {
		t.Fatalf("decided = %+v, want answer %q", got, wantAnswer)
	}

	// The new phase doc.
	newDoc := readFileT(t, filepath.Join(dir, "phase-3-schema-followup.md"))
	for _, want := range []string{
		"# Phase 3 — Payment callbacks (follow-up)\nStatus: Pending\n**Repo:** `/repo/p` · **Depends on:** 1\n" +
			"**Verify:** normal\n**Review:** on\n**Effort:** high\n",
		"## In plain words\n\n" + ciReason + "\n",
		"## Goal\n\n",
		"## Acceptance Criteria\n\n- [ ] check the production console by hand\n- [ ] confirm the vendor sandbox accepts the callback\n",
	} {
		if !strings.Contains(newDoc, want) {
			t.Errorf("new doc lacks %q:\n%s", want, newDoc)
		}
	}
	if !strings.HasSuffix(newDoc, "## Completion Report\n") {
		t.Errorf("new doc does not end in an empty Completion Report:\n%s", newDoc)
	}
	g, perr := mdfence.ParseGuard(newDoc)
	if perr != nil || len(g.Allow) != 0 || !reflect.DeepEqual(g.ProtectedPaths, []string{"**/*_test.go"}) ||
		!reflect.DeepEqual(g.StopIf, []string{"criterion impossible"}) {
		t.Errorf("new guard = %+v, %v; want the stopped guard without allow:", g, perr)
	}
	if cc := wsingest.CountCriteria(newDoc); cc.Total != 2 || cc.Done != 0 {
		t.Errorf("new doc counts = %+v, want 2 open", cc)
	}
	if wsingest.ParseDocVerify(newDoc) != wsingest.VerifyNormal ||
		!wsingest.ParseDocReview(newDoc) || wsingest.ParseEffort(newDoc) != "high" {
		t.Errorf("new doc header does not read back: %q", newDoc[:200])
	}

	// The README row the scanner reads back.
	rows, err := wsingest.ParsePlanTable(readFileT(t, filepath.Join(dir, "README.md")))
	if err != nil || len(rows) != 3 {
		t.Fatalf("README rows = %+v, %v", rows, err)
	}
	if want := (wsingest.PlanPhase{Seq: 3, Name: "Payment callbacks (follow-up)", Doc: "phase-3-schema-followup.md",
		DependsOn: []int{1}, Repo: "/repo/p"}); !reflect.DeepEqual(rows[2], want) {
		t.Errorf("README row = %+v, want %+v", rows[2], want)
	}

	// The manifest: valid JSON, key order kept, the new entry last.
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil || !json.Valid(raw) {
		t.Fatalf("manifest is not valid JSON (%v):\n%s", err, raw)
	}
	if !strings.HasPrefix(string(raw), "{\n  \"task\": \"my-epic\",\n  \"source\": \"planner\"") {
		t.Errorf("manifest key order changed:\n%s", raw)
	}
	var m struct {
		Phases []struct {
			ID         int      `json:"id"`
			File       string   `json:"file"`
			Repos      []string `json:"repos"`
			DependsOn  []int    `json:"depends_on"`
			Kind       string   `json:"kind"`
			ManualLegs bool     `json:"manual_legs"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Phases) != 3 {
		t.Fatalf("manifest phases = %+v, %v", m.Phases, err)
	}
	if p := m.Phases[2]; p.ID != 3 || p.File != "phase-3-schema-followup.md" || !reflect.DeepEqual(p.DependsOn, []int{1}) ||
		p.Kind != "implementation" || !reflect.DeepEqual(p.Repos, []string{"/repo/p"}) || p.ManualLegs {
		t.Errorf("manifest entry = %+v", p)
	}

	// The stopped doc: the moved lines gone, the rest kept, the D-n line.
	src := readFileT(t, docPath)
	for _, gone := range []string{"check the production console by hand", "confirm the vendor sandbox accepts the callback"} {
		if strings.Contains(src, "- [ ] "+gone) {
			t.Errorf("stopped doc still holds %q", gone)
		}
	}
	for _, kept := range []string{"- [x] parser lands\n- [ ] `go vet ./...` is clean\n- [ ] [LAND] PR merged\n", "allow:\n  - \"pkg/a_test.go\""} {
		if !strings.Contains(src, kept) {
			t.Errorf("stopped doc lost %q:\n%s", kept, src)
		}
	}
	if line := "- **D-1** (stop: criterion-impossible) — " + ciReason + " → " + wantAnswer; !strings.Contains(src, "## Decisions\n\n"+line+"\n") {
		t.Errorf("stopped doc lacks %q:\n%s", line, src)
	}
}

// The moved lines keep their class, a vanished criterion is listed missing, and
// a plan without a manifest is split all the same.
func TestSplitOffKeepsClassAndReportsMissing(t *testing.T) {
	s, r, taskID, p1, docPath := splitService(t)
	blockWithCriterionStop(t, s, r, p1, ciStop)
	dir := filepath.Dir(docPath)
	if err := os.Remove(filepath.Join(dir, "manifest.json")); err != nil {
		t.Fatal(err)
	}
	edited := strings.NewReplacer(
		"- [ ] confirm the vendor sandbox", "- [ ] [MANUAL] confirm the vendor sandbox",
		"- [ ] check the production console by hand\n", "").Replace(readFileT(t, docPath))
	mustWriteDoc(t, docPath, edited)

	got, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: mdfence.StopOptionSplitOff, Note: "after the audit"}, answerAt(t))
	if err != nil {
		t.Fatal(err)
	}
	if want := "split-off: phase-3 (1 пункт) (missing: check the production console by hand) — after the audit"; got.Answer != want {
		t.Fatalf("answer = %q, want %q", got.Answer, want)
	}
	newDoc := readFileT(t, filepath.Join(dir, "phase-3-schema-followup.md"))
	if !strings.Contains(newDoc, "## Acceptance Criteria\n\n- [ ] [MANUAL] confirm the vendor sandbox accepts the callback\n\n") {
		t.Errorf("the moved line lost its class:\n%s", newDoc)
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); !os.IsNotExist(err) {
		t.Errorf("split-off created a manifest the plan did not have: %v", err)
	}
}

// Refusals leave every file and the decision as they were: no README table, a
// follow-up doc that already exists, nothing left to move.
func TestSplitOffRefusals(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, dir, docPath string)
		is    error
	}{
		{"no sequencing table", func(t *testing.T, dir, _ string) {
			mustWriteDoc(t, filepath.Join(dir, "README.md"), "# My Epic\n\nNo table.\n")
		}, ErrDecisionBadOption},
		{"follow-up doc exists", func(t *testing.T, dir, _ string) {
			mustWriteDoc(t, filepath.Join(dir, "phase-3-schema-followup.md"), "# taken\n")
		}, os.ErrExist},
		{"nothing left to move", func(t *testing.T, _, docPath string) {
			mustWriteDoc(t, docPath, strings.NewReplacer(
				"- [ ] check the production console", "- [x] check the production console",
				"- [ ] confirm the vendor sandbox", "- [x] confirm the vendor sandbox").Replace(readFileT(t, docPath)))
		}, ErrDecisionBadOption},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, r, taskID, p1, docPath := splitService(t)
			blockWithCriterionStop(t, s, r, p1, ciStop)
			dir := filepath.Dir(docPath)
			c.setup(t, dir, docPath)
			before := snapshotDir(t, dir)

			if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: mdfence.StopOptionSplitOff}, answerAt(t)); !errors.Is(err, c.is) {
				t.Fatalf("err = %v, want %v", err, c.is)
			}
			if after := snapshotDir(t, dir); !reflect.DeepEqual(after, before) {
				t.Errorf("a refused split-off changed the plan:\nbefore %v\nafter  %v", keys(before), keys(after))
				for k, v := range after {
					if before[k] != v {
						t.Errorf("%s changed:\n%s", k, v)
					}
				}
			}
			if d, err := store.GetTaskDecision(s.DB, taskID, "D-1"); err != nil || d.Status != store.DecisionUndecided {
				t.Errorf("decision = %+v, %v; want still open", d, err)
			}
		})
	}
}

// The next phase number is past both the README table and the manifest, which
// may list a phase the README has dropped.
func TestPlanSplitOffNumbersPastTableAndManifest(t *testing.T) {
	in := splitOffInput{
		Seq: 1, DocName: "phase-1-schema.md", Doc: strings.Replace(ciPhaseDoc, "**Verify:**", "**Covers:** SC-2, SC-5\n**Verify:**", 1),
		Readme:   splitReadme,
		Manifest: []byte(`{"phases":[{"id":1},{"id":7,"file":"phase-7-old.md"}],"task":"t"}`),
		Reason:   ciReason, Stored: []string{"`go vet ./...` is clean"}, DecisionID: "D-4",
	}
	p, err := planSplitOff(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Seq != 8 || p.DocName != "phase-8-schema-followup.md" || !reflect.DeepEqual(p.Moved, []string{"- [ ] `go vet ./...` is clean"}) {
		t.Fatalf("plan = seq %d doc %s moved %q", p.Seq, p.DocName, p.Moved)
	}
	if !strings.HasPrefix(string(p.Manifest), "{\n  \"phases\": [") || !strings.Contains(string(p.Manifest), "\"task\": \"t\"") ||
		!json.Valid(p.Manifest) {
		t.Errorf("manifest =\n%s", p.Manifest)
	}
	if !strings.Contains(p.Doc, "**Depends on:** 1\n**Covers:** SC-2, SC-5\n**Verify:** normal\n") {
		t.Errorf("header lines not inherited:\n%s", p.Doc)
	}
	if !strings.Contains(p.Doc, "split off it by its stop decision D-4") {
		t.Errorf("goal does not name the decision:\n%s", p.Doc)
	}
	// A manifest that is not valid JSON is left alone, not a refusal.
	in.Manifest = []byte("{not json")
	if p, err = planSplitOff(in); err != nil || p.Manifest != nil || p.Seq != 3 {
		t.Errorf("broken manifest: plan seq %d manifest %q err %v", p.Seq, p.Manifest, err)
	}
}

func TestCriteriaWordUK(t *testing.T) {
	for n, want := range map[int]string{1: "пункт", 2: "пункти", 4: "пункти", 5: "пунктів", 11: "пунктів",
		12: "пунктів", 14: "пунктів", 21: "пункт", 22: "пункти", 25: "пунктів", 111: "пунктів"} {
		if got := criteriaWordUK(n); got != want {
			t.Errorf("criteriaWordUK(%d) = %q, want %q", n, got, want)
		}
	}
}

// snapshotDir reads every regular file of dir.
func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range ents {
		if !e.IsDir() {
			out[e.Name()] = readFileT(t, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
