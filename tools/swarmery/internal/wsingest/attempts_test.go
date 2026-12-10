package wsingest

import (
	"reflect"
	"strings"
	"testing"
)

// attemptDoc is a phase doc with the sections a real one carries in the order
// the template writes them: criteria, Forecast, and a filled Completion Report
// last.
const attemptDoc = "# Phase 3 — API\nStatus: In progress\n**TDD:** on\n\n" +
	"## Acceptance Criteria\n\n- [x] a\n- [ ] b\n- [ ] [LAND] PR merged\n\n" +
	"## Forecast\n\n```yaml\nkind: prior\nsize_band: M\n```\n\n" +
	"## Completion Report\n\nShipped the handler.\n\n- [x] a — went green\n### Files\n- api.go\n"

func firstAttempt() Attempt {
	return Attempt{
		N:          1,
		At:         "2026-12-10T08:00:00Z",
		Outcome:    "test-first fail — check tests-only, class history",
		DecisionID: "D-4",
		Answer:     "relaunch from a clean branch",
		By:         "operator",
		Ref:        "refs/swarmery/attempts/phase-7/1",
		Tip:        "0123456789ab",
		Base:       "ba5eba5eba5e",
		Unticked:   1,
	}
}

func sectionOrder(doc string) []string {
	var out []string
	forEachLineOutsideFences(doc, func(_ int, line string) {
		if level, title, ok := atxHeading(line); ok && level == 2 {
			out = append(out, title)
		}
	})
	return out
}

// The section is created right before `## Forecast`, the old report moves into
// the entry quoted, and `## Completion Report` stays the last section, empty.
func TestAppendAttemptCreatesSectionBeforeForecast(t *testing.T) {
	got, err := AppendAttempt(attemptDoc, firstAttempt())
	if err != nil {
		t.Fatalf("AppendAttempt: %v", err)
	}
	if want := []string{"Acceptance Criteria", "Attempts", "Forecast", "Completion Report"}; !reflect.DeepEqual(sectionOrder(got), want) {
		t.Fatalf("sections = %v, want %v\n%s", sectionOrder(got), want, got)
	}
	if r := ParseCompletionReport(got); r != "" {
		t.Errorf("Completion Report = %q after the move, want an empty stub", r)
	}
	if !strings.HasSuffix(strings.TrimRight(got, "\n"), "## Completion Report") {
		t.Errorf("the doc does not end on the empty Completion Report stub:\n%s", got)
	}
	att := Section(got, "Attempts")
	for _, want := range []string{
		"### Attempt 1 — 2026-12-10T08:00:00Z",
		"- Outcome: test-first fail — check tests-only, class history",
		"- Decision: D-4 answered `relaunch from a clean branch` by operator",
		"- Commits: `refs/swarmery/attempts/phase-7/1` @ 0123456789ab (base ba5eba5eba5e)",
		"- Criteria unticked: 1",
		"- Previous Completion Report:",
		"> Shipped the handler.",
		"> - [x] a — went green",
		"> ### Files",
	} {
		if !strings.Contains(att, want) {
			t.Errorf("attempt entry lacks %q:\n%s", want, att)
		}
	}
	for _, line := range strings.Split(att, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "- [") {
			t.Errorf("a line in ## Attempts reads as a checkbox: %q", line)
		}
	}
	// The criteria above are untouched by the append itself.
	if done, total := CountCheckboxes(got); done != 1 || total != 3 {
		t.Errorf("CountCheckboxes = %d/%d, want 1/3 (the quoted report adds nothing)", done, total)
	}
}

// Without a Forecast the section goes right before the Completion Report.
func TestAppendAttemptWithoutForecast(t *testing.T) {
	doc := "# Phase 3\n\n## Acceptance Criteria\n\n- [ ] a\n\n## Completion Report\n\nold report\n"
	got, err := AppendAttempt(doc, firstAttempt())
	if err != nil {
		t.Fatalf("AppendAttempt: %v", err)
	}
	if want := []string{"Acceptance Criteria", "Attempts", "Completion Report"}; !reflect.DeepEqual(sectionOrder(got), want) {
		t.Fatalf("sections = %v, want %v\n%s", sectionOrder(got), want, got)
	}
	if !strings.Contains(got, "> old report") {
		t.Errorf("old report not moved:\n%s", got)
	}
	if ParseCompletionReport(got) != "" {
		t.Errorf("Completion Report not emptied:\n%s", got)
	}
}

// A second attempt is appended after the first; the first entry is byte-for-byte
// what it was.
func TestAppendAttemptAppendsWithoutTouchingTheFirst(t *testing.T) {
	once, err := AppendAttempt(attemptDoc, firstAttempt())
	if err != nil {
		t.Fatal(err)
	}
	firstEntry := Section(once, "Attempts")
	// The second run fills a new report.
	refilled := strings.Replace(once, "## Completion Report", "## Completion Report\n\nsecond report", 1)
	second := firstAttempt()
	second.N, second.At, second.Ref, second.Tip = 2, "2026-12-11T09:30:00Z", "refs/swarmery/attempts/phase-7/2", "fedcba987654"
	twice, err := AppendAttempt(refilled, second)
	if err != nil {
		t.Fatal(err)
	}
	att := Section(twice, "Attempts")
	if !strings.HasPrefix(att, firstEntry) {
		t.Fatalf("the first entry changed:\nbefore:\n%s\nafter:\n%s", firstEntry, att)
	}
	if strings.Count(twice, "## Attempts") != 1 {
		t.Errorf("want one ## Attempts section:\n%s", twice)
	}
	if i, j := strings.Index(att, "### Attempt 1"), strings.Index(att, "### Attempt 2"); i < 0 || j < i {
		t.Errorf("entries out of order:\n%s", att)
	}
	if !strings.Contains(att, "> second report") || ParseCompletionReport(twice) != "" {
		t.Errorf("second report not moved:\n%s", twice)
	}
	if want := []string{"Acceptance Criteria", "Attempts", "Forecast", "Completion Report"}; !reflect.DeepEqual(sectionOrder(twice), want) {
		t.Errorf("sections = %v, want %v", sectionOrder(twice), want)
	}
}

// No branch to archive: the entry says so instead of naming a ref.
func TestAppendAttemptWithoutCommits(t *testing.T) {
	a := firstAttempt()
	a.Ref, a.Tip, a.Base = "", "", ""
	got, err := AppendAttempt(attemptDoc, a)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "- Commits: none (branch already gone)") {
		t.Errorf("want a Commits: none line:\n%s", got)
	}
}

func TestAppendAttemptRefusesAnUnnumberedEntry(t *testing.T) {
	a := firstAttempt()
	a.N = 0
	if _, err := AppendAttempt(attemptDoc, a); err == nil {
		t.Error("an attempt without a number was appended")
	}
}

// ListCriteria (and the counts on the same walker) never read a checkbox inside
// `## Attempts` — even an unquoted one a hand edit left there.
func TestListCriteriaIgnoresAttempts(t *testing.T) {
	doc := "# Phase 3\n\n## Acceptance Criteria\n\n- [ ] a\n- [ ] b\n\n" +
		"## Attempts\n\n### Attempt 1 — 2026-12-10T08:00:00Z\n- Previous Completion Report:\n  > - [x] a\n- [x] b\n* [x] hand-edited\n\n" +
		"## Completion Report\n"
	cs := ListCriteria(doc)
	if len(cs) != 2 {
		t.Fatalf("ListCriteria = %+v, want only the two real criteria", cs)
	}
	for _, c := range cs {
		if c.Done {
			t.Errorf("criterion %q reads as done from a line inside ## Attempts", c.Label)
		}
	}
	if done, total := CountCheckboxes(doc); done != 0 || total != 2 {
		t.Errorf("CountCheckboxes = %d/%d, want 0/2", done, total)
	}
	if c := CountCriteria(doc); c.Total != 2 || c.Done != 0 {
		t.Errorf("CountCriteria = %+v, want 2 open", c)
	}
	if got := TickedCriteriaLabels(doc); len(got) != 0 {
		t.Errorf("TickedCriteriaLabels = %v, want none", got)
	}
	// A heading merely containing the word is not the section.
	other := "## Acceptance Criteria\n\n## Attempts to fix\n\n- [x] real\n"
	if cs := ListCriteria(other); len(cs) != 1 || !cs[0].Done {
		t.Errorf("ListCriteria(other heading) = %+v, want the criterion counted", cs)
	}
}

// The Completion Report extractors see the stub, not a report quoted inside an
// attempt entry.
func TestCompletionReportIgnoresAttempts(t *testing.T) {
	got, err := AppendAttempt(attemptDoc, firstAttempt())
	if err != nil {
		t.Fatal(err)
	}
	if r := ParseCompletionReport(got); r != "" {
		t.Errorf("ParseCompletionReport = %q, want empty", r)
	}
	if r := completionReportBody(got); r != "" {
		t.Errorf("completionReportBody = %q, want empty", r)
	}
}

// ParseAttempts reads back what AppendAttempt wrote.
func TestParseAttemptsRoundTrips(t *testing.T) {
	once, err := AppendAttempt(attemptDoc, firstAttempt())
	if err != nil {
		t.Fatal(err)
	}
	second := firstAttempt()
	second.N, second.At = 2, "2026-12-11T09:30:00Z"
	second.Ref, second.Tip, second.Base = "", "", ""
	second.DecisionID, second.Answer, second.Unticked = "D-9", "raise this phase to strict", 0
	second.Outcome = "review hand-over (executor, round 2): still failing"
	twice, err := AppendAttempt(once, second)
	if err != nil {
		t.Fatal(err)
	}

	got := ParseAttempts(twice)
	if len(got) != 2 {
		t.Fatalf("ParseAttempts = %+v, want 2", got)
	}
	want1 := firstAttempt()
	want1.Report = "Shipped the handler.\n\n- [x] a — went green\n### Files\n- api.go"
	if !reflect.DeepEqual(got[0], want1) {
		t.Errorf("attempt 1 = %+v\nwant        %+v", got[0], want1)
	}
	if !reflect.DeepEqual(got[1], second) {
		t.Errorf("attempt 2 = %+v\nwant        %+v", got[1], second)
	}
	if got := ParseAttempts(attemptDoc); got == nil || len(got) != 0 {
		t.Errorf("ParseAttempts(no section) = %#v, want an empty, non-nil slice", got)
	}
}
