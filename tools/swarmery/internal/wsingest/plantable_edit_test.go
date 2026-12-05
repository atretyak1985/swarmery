package wsingest

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const tableReadme = "# Plan\n\n## Phases\n\n" +
	"| # | Phase | Doc | Depends on | Repo | Parallel |\n" +
	"|---|-------|-----|------------|------|----------|\n" +
	"| 1 | Schema | `phase-1-schema.md` | — | /repo/a | no |\n" +
	"| 2 | UI | `phase-2-ui.md` | 1 | /repo/b | no |\n" +
	"\nCritical path: 1 → 2.\n"

// The appended row lands right after the table's last row, laid out by the
// header (extra columns `—`), and the scanner reads it back as written.
func TestAppendPlanTableRow(t *testing.T) {
	out, err := AppendPlanTableRow(tableReadme, PlanPhase{
		Seq: 3, Name: "UI | follow-up", Doc: "phase-3-ui-followup.md", DependsOn: []int{2}, Repo: "/repo/b",
	})
	if err != nil {
		t.Fatal(err)
	}
	row := "| 3 | UI / follow-up | `phase-3-ui-followup.md` | 2 | /repo/b | — |"
	if !strings.Contains(out, "| 2 | UI | `phase-2-ui.md` | 1 | /repo/b | no |\n"+row+"\n\nCritical path") {
		t.Fatalf("row not appended after the last row:\n%s", out)
	}
	rows, err := ParsePlanTable(out)
	if err != nil || len(rows) != 3 || !reflect.DeepEqual(rows[2], PlanPhase{
		Seq: 3, Name: "UI / follow-up", Doc: "phase-3-ui-followup.md", DependsOn: []int{2}, Repo: "/repo/b",
	}) {
		t.Fatalf("read back = %+v", rows)
	}
}

// A table at the very end of the file, without a Repo column and with no
// dependency: the row is the new last line, its depends-on cell `—`.
func TestAppendPlanTableRow_EndOfFileNoRepo(t *testing.T) {
	readme := "| # | Phase | Doc | Depends on |\n|---|---|---|---|\n| 1 | A | `phase-1-a.md` | — |"
	out, err := AppendPlanTableRow(readme, PlanPhase{Seq: 2, Name: "B", Doc: "phase-2-b.md", Repo: "/ignored"})
	if err != nil {
		t.Fatal(err)
	}
	if want := readme + "\n| 2 | B | `phase-2-b.md` | — |"; out != want {
		t.Fatalf("out =\n%q\nwant\n%q", out, want)
	}
}

func TestAppendPlanTableRow_NoTable(t *testing.T) {
	in := "# Plan\n\nNo table here.\n"
	out, err := AppendPlanTableRow(in, PlanPhase{Seq: 1, Name: "x", Doc: "phase-1-x.md"})
	if !errors.Is(err, ErrNoPlanTable) || out != in {
		t.Fatalf("AppendPlanTableRow = %q, %v; want the README unchanged and ErrNoPlanTable", out, err)
	}
}
