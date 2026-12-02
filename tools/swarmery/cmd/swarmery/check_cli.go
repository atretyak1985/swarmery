package main

// `swarmery check test-limits [--project <dir>] [--json]` — a read-only report
// of every place a project's test runner (jest/vitest/playwright) or monorepo
// orchestrator (turbo/nx) runs without a worker limit (testlimits.Scan, D-15).
// It reads files only, never the database and never writes.
//
// Exit codes: 0 always for a report (findings are not failures), 2 on a usage
// error or an unreadable project root.

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/testlimits"
)

const checkUsage = "usage: swarmery check test-limits [--project <dir>] [--json]"

func cmdCheck(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] != "test-limits" {
		fmt.Fprintln(errOut, checkUsage)
		return 2
	}
	fs := flag.NewFlagSet("check test-limits", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprintln(errOut, checkUsage) }
	project := fs.String("project", "", "project directory to scan (default: the current directory)")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, checkUsage)
		return 2
	}
	root := *project
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(errOut, "check test-limits: %v\n", err)
			return 2
		}
		root = wd
	}
	rep, err := testlimits.ScanReport(root)
	if err != nil {
		fmt.Fprintf(errOut, "check test-limits: cannot read %s: %v\n", root, err)
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return 0
	}
	writeTestLimits(out, rep)
	return 0
}

func writeTestLimits(w io.Writer, rep testlimits.Report) {
	fmt.Fprintf(w, "test-limits %s — %d files scanned\n", rep.Root, rep.FilesScanned)
	if len(rep.Findings) == 0 {
		fmt.Fprintln(w, "OK — no unlimited test runner configuration found")
	} else {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "LOCATION\tRUNNER\tKIND\tSEVERITY\tMESSAGE\tSUGGEST")
		for _, f := range rep.Findings {
			fmt.Fprintf(tw, "%s:%d\t%s\t%s\t%s\t%s\t%s\n", f.File, f.Line, f.Runner, f.Kind, f.Severity, f.Message, f.Suggest)
		}
		_ = tw.Flush()
		fmt.Fprintf(w, "%d finding(s); nothing was changed — apply the suggestions yourself\n", len(rep.Findings))
	}
	if rep.Truncated {
		fmt.Fprintf(w, "note: stopped after %d files; scan a sub-directory with --project for the rest\n", testlimits.MaxFiles)
	}
	for _, n := range rep.Notes {
		fmt.Fprintln(w, "note: "+n)
	}
}
