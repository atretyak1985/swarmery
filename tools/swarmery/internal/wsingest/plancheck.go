package wsingest

// CheckPlan is the planner's completeness gate: the questions the Plans page
// and the "run plan" admission ask of a plan dir, answered BEFORE the planner
// stops instead of when the operator presses the button.
//
// It reuses the exact parsers the scan and planrun use (parsePlan,
// parseSpecCriteria, ParseCovers), so "check passes" and "the run gate admits"
// cannot drift apart. Observed 2026-11-28: a 60-phase plan whose README table
// named 15 phase docs the planner never wrote (it ran out of turns), which left
// SC-12/14/18/21 uncovered — the run button refused it with no hint of why.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// PlanCheck is the result of CheckPlan. Problems block a whole-plan run or
// leave the dashboard showing work that does not exist; Warnings are advice.
type PlanCheck struct {
	PlanDir string `json:"planDir"`
	Phases  int    `json:"phases"`
	// MissingDocs are Doc cells of the README sequencing table with no file.
	MissingDocs []string `json:"missingDocs"`
	// Uncovered are spec.md criteria no EXISTING phase doc's **Covers:** names
	// (the same set planrun's spec-coverage gate refuses on).
	Uncovered []string `json:"uncovered"`
	// UnknownCovers are ids a **Covers:** line names that spec.md does not declare.
	UnknownCovers []string `json:"unknownCovers"`
	// DuplicateCriteria are SC ids declared more than once in spec.md.
	DuplicateCriteria []string `json:"duplicateCriteria"`
	// Untracked are phase-*.md files the README table does not name — invisible
	// to the dashboard and to the plan runner.
	Untracked []string `json:"untracked"`
	// Manifest is "" when plan/manifest.json is valid JSON or absent; otherwise why not.
	Manifest string `json:"manifest"`
	// NoReadme is true when plan/README.md is missing.
	NoReadme bool `json:"noReadme"`
	// Lints are per-doc header lints (LintPhaseDoc), "<doc>: <code>".
	Lints []string `json:"lints"`
}

// OK reports whether the plan has no blocking problem.
func (c PlanCheck) OK() bool {
	return !c.NoReadme && len(c.MissingDocs) == 0 && len(c.Uncovered) == 0 &&
		len(c.DuplicateCriteria) == 0 && c.Manifest == ""
}

// CheckPlan inspects planDir (the `plan/` directory itself).
func CheckPlan(planDir string) PlanCheck {
	c := PlanCheck{
		PlanDir: planDir, MissingDocs: []string{}, Uncovered: []string{}, UnknownCovers: []string{},
		DuplicateCriteria: []string{}, Untracked: []string{}, Lints: []string{},
	}
	if _, err := os.Stat(filepath.Join(planDir, "README.md")); err != nil {
		c.NoReadme = true
	}

	phases := parsePlan(planDir, func(string, ...any) {})
	c.Phases = len(phases)
	named := map[string]bool{}
	covered := map[string]bool{}
	for _, p := range phases {
		if p.docPath == "" {
			continue
		}
		base := filepath.Base(p.docPath)
		named[base] = true
		if !p.docRead {
			c.MissingDocs = append(c.MissingDocs, base)
			continue
		}
		for _, id := range p.covers {
			covered[id] = true
		}
		for _, l := range p.docLints {
			c.Lints = append(c.Lints, base+": "+l.Code)
		}
	}
	for _, name := range listPhaseDocs(planDir) {
		if !named[name] {
			c.Untracked = append(c.Untracked, name)
		}
	}

	if spec, err := os.ReadFile(filepath.Join(planDir, "spec.md")); err == nil {
		crits, dups := parseSpecCriteria(string(spec))
		c.DuplicateCriteria = append(c.DuplicateCriteria, dups...)
		declared := map[string]bool{}
		for _, cr := range crits {
			declared[cr.Cid] = true
			if !covered[cr.Cid] {
				c.Uncovered = append(c.Uncovered, cr.Cid)
			}
		}
		for id := range covered {
			if !declared[id] {
				c.UnknownCovers = append(c.UnknownCovers, id)
			}
		}
		sort.Strings(c.UnknownCovers)
	}

	if raw, err := os.ReadFile(filepath.Join(planDir, "manifest.json")); err == nil {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			c.Manifest = fmt.Sprintf("manifest.json is not valid JSON: %v", err)
		}
	}
	return c
}
