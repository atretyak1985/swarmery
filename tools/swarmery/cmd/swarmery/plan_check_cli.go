package main

// `swarmery plan-check <plan-dir> [--json] [--constitution <file>]` — the planner's completeness gate
// (wsingest.CheckPlan). Reads files only, never the database, so a planner can
// run it while the daemon serves.
//
// Exit codes: 0 the plan is complete, 1 it has blocking problems, 2 usage error.

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

const planCheckUsage = "usage: swarmery plan-check <plan-dir> [--json] [--constitution <file>]"

func cmdPlanCheck(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("plan-check", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprintln(errOut, planCheckUsage) }
	asJSON := fs.Bool("json", false, "print the result as JSON")
	constitution := fs.String("constitution", "", "the project's constitution file (default <plan-dir>/../constitution.md)")
	// Accept the dir before or after the flag.
	var dir string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		dir, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if dir == "" && fs.NArg() == 1 {
		dir = fs.Arg(0)
	} else if dir == "" || fs.NArg() != 0 {
		fmt.Fprintln(errOut, planCheckUsage)
		return 2
	}
	// A task dir is accepted too: its plan/ subdir is the plan.
	if fi, err := os.Stat(filepath.Join(dir, "plan")); err == nil && fi.IsDir() {
		dir = filepath.Join(dir, "plan")
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		fmt.Fprintf(errOut, "plan-check: %s is not a directory\n", dir)
		return 2
	}

	c := wsingest.CheckPlanWith(dir, wsingest.PlanCheckOptions{ConstitutionPath: *constitution})
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(struct {
			wsingest.PlanCheck
			OK bool `json:"ok"`
		}{c, c.OK()})
	} else {
		writePlanCheck(out, c)
	}
	if c.OK() {
		return 0
	}
	return 1
}

func writePlanCheck(w io.Writer, c wsingest.PlanCheck) {
	list := func(label string, items []string) {
		if len(items) > 0 {
			fmt.Fprintf(w, "%s (%d): %s\n", label, len(items), strings.Join(items, ", "))
		}
	}
	fmt.Fprintf(w, "plan %s — %d phases in the sequencing table\n", c.PlanDir, c.Phases)
	if c.NoReadme {
		fmt.Fprintln(w, "FAIL README.md is missing")
	}
	list("FAIL phase docs named by the README table but not written", c.MissingDocs)
	list("FAIL spec criteria no written phase covers", c.Uncovered)
	list("FAIL spec criteria declared twice", c.DuplicateCriteria)
	if c.Manifest != "" {
		fmt.Fprintln(w, "FAIL "+c.Manifest)
	}
	list("FAIL requirements no covered criterion names", c.UncoveredRequirements)
	list("FAIL criteria naming undeclared requirements", c.UnknownRequirements)
	list("FAIL phases depending on undeclared decisions", c.UnknownDecisions)
	list("warn **Covers:** ids spec.md does not declare", c.UnknownCovers)
	list("warn phase docs the README table does not name", c.Untracked)
	list("warn header lints", c.Lints)
	if c.NoConstitutionCheck {
		fmt.Fprintln(w, `warn README has no "## Constitution check"`)
	}
	list("warn checklist items still open", c.ChecklistOpen)
	if c.NoChecklist {
		fmt.Fprintln(w, "warn spec declares requirements but has no checklists/requirements.md")
	}
	if c.OK() {
		fmt.Fprintln(w, "OK — every table row has its doc and every spec criterion is covered")
	}
}
