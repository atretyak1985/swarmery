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
	"regexp"
	"sort"
	"strconv"
	"strings"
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

	// The requirement chain FR-n → SC-n → phase. Checked only when spec.md
	// declares at least one `- **FR-n** — …` line, so a plan written before
	// the format gets none of these findings.
	//
	// UncoveredRequirements are declared FR ids no phase-covered criterion names.
	UncoveredRequirements []string `json:"uncoveredRequirements"`
	// UnknownRequirements are FR ids a criterion's `(FR-…)` tail names that
	// spec.md does not declare.
	UnknownRequirements []string `json:"unknownRequirements"`
	// UnknownDecisions are D-n ids a phase doc's `**Depends on decisions:**`
	// names that the README's `## Decisions` section does not declare.
	UnknownDecisions []string `json:"unknownDecisions"`
	// NoConstitutionCheck: the README has no `## Constitution check` section
	// although the plan should carry one (warning).
	NoConstitutionCheck bool `json:"noConstitutionCheck"`
	// ChecklistOpen are the unticked items of checklists/requirements.md (warning).
	ChecklistOpen []string `json:"checklistOpen"`
	// NoChecklist: spec.md declares FR ids but checklists/requirements.md is
	// missing (warning).
	NoChecklist bool `json:"noChecklist"`
}

// PlanCheckOptions tunes CheckPlanWith.
type PlanCheckOptions struct {
	// ConstitutionPath is the project's constitution file; "" means
	// <planDir>/../constitution.md.
	ConstitutionPath string
}

// OK reports whether the plan has no blocking problem.
func (c PlanCheck) OK() bool {
	return !c.NoReadme && len(c.MissingDocs) == 0 && len(c.Uncovered) == 0 &&
		len(c.DuplicateCriteria) == 0 && c.Manifest == "" &&
		len(c.UncoveredRequirements) == 0 && len(c.UnknownRequirements) == 0 &&
		len(c.UnknownDecisions) == 0
}

// CheckPlan inspects planDir (the `plan/` directory itself) with the default
// options.
func CheckPlan(planDir string) PlanCheck {
	return CheckPlanWith(planDir, PlanCheckOptions{})
}

// CheckPlanWith is CheckPlan with explicit options.
func CheckPlanWith(planDir string, o PlanCheckOptions) PlanCheck {
	c := PlanCheck{
		PlanDir: planDir, MissingDocs: []string{}, Uncovered: []string{}, UnknownCovers: []string{},
		DuplicateCriteria: []string{}, Untracked: []string{}, Lints: []string{},
		UncoveredRequirements: []string{}, UnknownRequirements: []string{},
		UnknownDecisions: []string{}, ChecklistOpen: []string{},
	}
	if _, err := os.Stat(filepath.Join(planDir, "README.md")); err != nil {
		c.NoReadme = true
	}

	phases := parsePlan(planDir, func(string, ...any) {})
	c.Phases = len(phases)
	named := map[string]bool{}
	covered := map[string]bool{}
	decisionDeps := map[string]bool{}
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
		for _, id := range p.decisionDeps {
			decisionDeps[id] = true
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

	var requirements []string
	if spec, err := os.ReadFile(filepath.Join(planDir, "spec.md")); err == nil {
		crits, dups := parseSpecCriteria(string(spec))
		requirements = ParseSpecRequirements(string(spec))
		if len(requirements) > 0 {
			c.UncoveredRequirements, c.UnknownRequirements = checkRequirements(requirements, crits, covered)
		}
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

	readme, _ := os.ReadFile(filepath.Join(planDir, "README.md"))
	declaredDecisions := map[string]bool{}
	for _, d := range ParseDecisions(string(readme)) {
		declaredDecisions[d.ID()] = true
	}
	for id := range decisionDeps {
		if !declaredDecisions[id] {
			c.UnknownDecisions = append(c.UnknownDecisions, id)
		}
	}
	sortIDs(c.UnknownDecisions)

	// The section is expected when the project has a constitution, and in every
	// plan written in the requirements format (its README carries the section
	// even without a constitution: the single line `no constitution`).
	constitution := o.ConstitutionPath
	if constitution == "" {
		constitution = filepath.Join(planDir, "..", "constitution.md")
	}
	_, cerr := os.Stat(constitution)
	if !c.NoReadme && (cerr == nil || len(requirements) > 0) && !hasConstitutionCheck(string(readme)) {
		c.NoConstitutionCheck = true
	}

	if cl, err := os.ReadFile(filepath.Join(planDir, "checklists", "requirements.md")); err == nil {
		c.ChecklistOpen = append(c.ChecklistOpen, openChecklistItems(string(cl))...)
	} else if len(requirements) > 0 {
		c.NoChecklist = true
	}

	if raw, err := os.ReadFile(filepath.Join(planDir, "manifest.json")); err == nil {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			c.Manifest = fmt.Sprintf("manifest.json is not valid JSON: %v", err)
		}
	}
	return c
}

// checkRequirements walks FR-n → SC-n → phase: an FR is covered when some
// criterion a phase covers names it; an FR a criterion names but the spec does
// not declare is unknown. Both lists are de-duplicated and sorted by number.
func checkRequirements(declared []string, crits []SpecCriterion, covered map[string]bool) (uncovered, unknown []string) {
	isDeclared := map[string]bool{}
	for _, id := range declared {
		isDeclared[id] = true
	}
	reached := map[string]bool{}
	unknownSet := map[string]bool{}
	for _, cr := range crits {
		for _, fr := range ParseCriterionRequirements(cr.Text) {
			if !isDeclared[fr] {
				unknownSet[fr] = true
				continue
			}
			if covered[cr.Cid] {
				reached[fr] = true
			}
		}
	}
	uncovered, unknown = []string{}, []string{}
	for _, id := range declared {
		if !reached[id] {
			uncovered = append(uncovered, id)
		}
	}
	for id := range unknownSet {
		unknown = append(unknown, id)
	}
	sortIDs(uncovered)
	sortIDs(unknown)
	return uncovered, unknown
}

var (
	constitutionCheckHeadingRe = regexp.MustCompile(`(?i)^##\s+Constitution check\s*$`)
	openChecklistItemRe        = regexp.MustCompile(`^\s*[-*]\s+\[ \]\s+(.*?)\s*$`)
)

// hasConstitutionCheck reports whether the README carries a
// `## Constitution check` heading outside fenced blocks.
func hasConstitutionCheck(readme string) bool {
	found := false
	forEachLineOutsideFences(readme, func(_ int, line string) {
		if constitutionCheckHeadingRe.MatchString(strings.TrimSpace(line)) {
			found = true
		}
	})
	return found
}

// openChecklistItems returns the text of every unticked `- [ ]` item outside
// fenced blocks, in written order.
func openChecklistItems(md string) []string {
	var out []string
	forEachLineOutsideFences(md, func(_ int, line string) {
		if m := openChecklistItemRe.FindStringSubmatch(line); m != nil {
			out = append(out, m[1])
		}
	})
	return out
}

// sortIDs orders `PREFIX-n` ids by prefix, then by number (FR-2 before FR-10).
func sortIDs(ids []string) {
	key := func(id string) (string, int) {
		i := strings.LastIndex(id, "-")
		if i < 0 {
			return id, 0
		}
		n, _ := strconv.Atoi(id[i+1:])
		return id[:i], n
	}
	sort.Slice(ids, func(a, b int) bool {
		pa, na := key(ids[a])
		pb, nb := key(ids[b])
		if pa != pb {
			return pa < pb
		}
		return na < nb
	})
}
