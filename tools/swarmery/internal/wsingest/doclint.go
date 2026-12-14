package wsingest

// Phase-doc header lints — the plan-side twin of the forecast lints
// (forecast.go): a thing to show the author, never a thing that can refuse an
// ingest or a run. The scan reports what the doc says; this judges it.

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// PhaseDocLint is one thing wrong with a phase doc's header. Code is stable
// (the lint's identity); Message says what to write.
type PhaseDocLint struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// LintPhaseEffortMissing: the doc declares no `**Effort:**` header, so its run
// takes the daemon's default effort instead of the depth the work needs.
const LintPhaseEffortMissing = "phase_effort_missing"

// LintPhaseResourcesInvalid: the doc's `**Resources:**` header does not parse
// (ParseResourcesValue) — its run would be refused at start. Syntax only: the
// bounds depend on the machine and are judged at start
// (phaserun.resolveResources).
const LintPhaseResourcesInvalid = "phase_resources_invalid"

// ResourcesLint is the lint of one `**Resources:**` value: nil when it parses
// (or the doc declares none). Shared by LintPhaseDoc and the phase payload so
// both say the same words about the same row.
func ResourcesLint(declared string) *PhaseDocLint {
	if declared == "" {
		return nil
	}
	if _, err := ParseResourcesValue(declared); err != nil {
		return &PhaseDocLint{
			Code: LintPhaseResourcesInvalid,
			Message: fmt.Sprintf("`**Resources:** %s` does not parse: %v — write space-separated "+
				"workers=<n> and/or mem=<n>[m|g], or remove the line to take the profile", declared, err),
		}
	}
	return nil
}

// LintPhaseDoc reports what is wrong with ONE phase doc's header block.
//
// A doc that already carries a Completion Report is history — its run is over
// and an effort header written now would change nothing — so it is never
// linted. The header is read through ParseEffort, the one definition of the
// format: a value the CLI would reject is phaserun's to refuse loudly
// (DocEffortError), not this lint's.
//
// Pure; unit-tested.
func LintPhaseDoc(md string) []PhaseDocLint {
	out := []PhaseDocLint{}
	if ParseCompletionReport(md) != "" {
		return out
	}
	if ParseEffort(md) == "" {
		out = append(out, PhaseDocLint{
			Code: LintPhaseEffortMissing,
			Message: "no `**Effort:**` header (low | medium | high | xhigh) — the run falls back to the daemon's default effort; " +
				"add the line beside `**Verify:**` / `**Review:**`",
		})
	}
	if l := ResourcesLint(ParseResources(md)); l != nil {
		out = append(out, *l)
	}
	if l := qualityLint(md); l != nil {
		out = append(out, *l)
	}
	return out
}

// logDocLints writes each phase's header lints to the daemon log. Deliberately
// NOT the scan's warn channel: a scan warning counts toward ScanStats.Warnings
// and means the scan itself degraded, while a lint is advice about a doc that
// indexed fine. It fires when a plan is (re)parsed — the hash gate skips an
// unchanged plan — so each lint is logged once per edit of its plan, not on
// every scan.
func logDocLints(planDir string, phases []epicPhase) {
	for _, p := range phases {
		for _, l := range p.docLints {
			log.Printf("lint: epics plan %s: phase doc %s: %s — %s", planDir, p.docPath, l.Code, l.Message)
		}
	}
}

// LintCriterionOperatorUnmarked: an open acceptance criterion with no
// `[LAND]` / `[MANUAL]` marker whose wording says it is a landing step or the
// operator's (ClassHint, OperatorWorded). Unmarked, the run is sent to close it
// and can only stop on it.
const LintCriterionOperatorUnmarked = "criterion_operator_unmarked"

// LintTDDWithoutSuitesCode: the doc asks for the test-first check (`**TDD:** on`)
// in a project that declares no `tdd.suites`, so nothing can check the claim —
// the run stamps `not-applicable` and the phase closes exactly as if it had
// never asked.
const LintTDDWithoutSuitesCode = "tdd_without_suites"

// LintTDDWithoutSuites reports a `**TDD:** on` doc whose project has nothing to
// run. hasSuites is the caller's fact (tddcheck.Suites over the project's
// project.json files): a doc cannot know which project it belongs to, which is
// why this is not part of LintPhaseDoc.
//
// A doc that carries a Completion Report is history and is not linted, as
// LintPhaseDoc treats it. Advice only, on the forecast channel. Pure;
// unit-tested.
func LintTDDWithoutSuites(md string, hasSuites bool) []ForecastLint {
	out := []ForecastLint{}
	if hasSuites || ParseTDD(md) != TDDOn || ParseCompletionReport(md) != "" {
		return out
	}
	return append(out, ForecastLint{
		Code: LintTDDWithoutSuitesCode,
		Message: "the doc says `**TDD:** on`, but the project declares no `tdd.suites` in its " +
			".claude/project.json — nothing can check that the tests came first, and the run will stamp " +
			"`not-applicable`; declare the suites (name, globs, command, cwd) or write `**TDD:** off — <reason>`",
	})
}

// LintGuardProtectsOwnFiles: the phase's guard protects a file the phase itself
// names as its work (its Files section or its prior forecast's `files:`), and no
// `allow:` entry releases it — the run will stop on its own work.
const LintGuardProtectsOwnFiles = "guard_protects_own_files"

// LintOperatorUnmarked reports every OPEN criterion that carries no class marker
// but reads as a landing step or a step only the operator can take: one lint per
// criterion, quoting it. Ticked and marked criteria are skipped, and so is a doc
// whose Completion Report is filled — it is history, as LintPhaseDoc treats it.
//
// Advice only, like every lint on the forecast channel: nothing refuses an
// ingest or a run over it. Pure; unit-tested.
func LintOperatorUnmarked(md string) []ForecastLint {
	out := []ForecastLint{}
	if ParseCompletionReport(md) != "" {
		return out
	}
	for _, c := range ListCriteria(md) {
		if c.Done || c.Class != "" {
			continue
		}
		if ClassHint(c.Label) == "" && !OperatorWorded(c.Label) {
			continue
		}
		out = append(out, ForecastLint{
			Code: LintCriterionOperatorUnmarked,
			Message: fmt.Sprintf("criterion %q reads as a landing step or the operator's, but carries no marker — "+
				"mark it [LAND]/[MANUAL] or move it to an operator phase", c.Text),
		})
	}
	return out
}

// LintGuardOwnFiles reports a phase whose guard protects files the phase itself
// has to change: every path the doc names as its own work — backticked path
// tokens in its `## Files…` section(s) and the prior forecast's `files:` — that
// falls under a `protected_paths` glob (mdfence.GuardGlobMatch) and is not
// released by `allow:` (mdfence.GuardAllowed, the post-run check's reading). One
// lint listing every path/glob pair; nil when nothing collides, or the doc has no
// readable guard, or its Completion Report is filled.
//
// Lint only (decision D-6): it never adds an `allow:` entry or narrows a glob —
// the author decides which of the two the phase needs. Pure; unit-tested.
func LintGuardOwnFiles(md string) []ForecastLint {
	g, perr := mdfence.ParseGuard(md)
	if perr != nil || len(g.ProtectedPaths) == 0 || ParseCompletionReport(md) != "" {
		return nil
	}
	var pairs []string
	for _, p := range ownWorkPaths(md) {
		if mdfence.GuardAllowed(g.Allow, p) {
			continue
		}
		for _, glob := range g.ProtectedPaths {
			if mdfence.GuardGlobMatch(glob, p) {
				pairs = append(pairs, fmt.Sprintf("`%s` (protected by `%s`)", p, glob))
				break
			}
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	return []ForecastLint{{
		Code: LintGuardProtectsOwnFiles,
		Message: fmt.Sprintf("the guard protects %d file(s) this phase names as its own work: %s — "+
			"the run will stop on them; narrow the glob or list the path under `allow:`",
			len(pairs), strings.Join(pairs, ", ")),
	}}
}

// backtickTokenRe is one inline-code span on a line.
var backtickTokenRe = regexp.MustCompile("`([^`\n]+)`")

// lineSuffixRe is a `:<line>` or `:<from>-<to>` suffix on a path token.
var lineSuffixRe = regexp.MustCompile(`:\d+(?:-\d+)?$`)

// ownWorkPaths lists, deduplicated in document order, the repo paths a phase doc
// names as its own work: backticked path-like tokens in every level-2 section
// whose title starts with "Files" (`## Files to Create / Files to Modify`,
// `## Files to Modify`), then the prior forecast's `files:` entries.
func ownWorkPaths(md string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(tok string) {
		p := strings.TrimPrefix(lineSuffixRe.ReplaceAllString(strings.TrimSpace(tok), ""), "./")
		if !looksLikeRepoPath(p) || seen[strings.ToLower(p)] {
			return
		}
		seen[strings.ToLower(p)] = true
		out = append(out, p)
	}
	for _, title := range filesSectionTitles(md) {
		for _, m := range backtickTokenRe.FindAllStringSubmatch(Section(md, title), -1) {
			add(m[1])
		}
	}
	for _, f := range ParseForecasts(md, false) {
		if f.Kind != "prior" {
			continue
		}
		for _, p := range f.Files {
			add(p)
		}
	}
	return out
}

// filesSectionTitles is the title of every level-2 heading outside fences that
// starts with "Files" (case ignored).
func filesSectionTitles(md string) []string {
	var titles []string
	forEachLineOutsideFences(md, func(_ int, line string) {
		if level, title, ok := atxHeading(line); ok && level == 2 &&
			strings.HasPrefix(strings.ToLower(title), "files") {
			titles = append(titles, title)
		}
	})
	return titles
}

// looksLikeRepoPath: a token that names one file or directory in the repo — at
// least one `/`, no whitespace, not a URL, not a glob (a glob against a glob is
// not something GuardGlobMatch can answer) and not an absolute path.
func looksLikeRepoPath(tok string) bool {
	return tok != "" && strings.Contains(tok, "/") && !strings.ContainsAny(tok, " \t*?[]{}()") &&
		!strings.Contains(tok, "://") && !strings.HasPrefix(tok, "/")
}

// LintCriterionVague: an open, unmarked acceptance criterion says a vague word
// ("works", "коректно", …) and names no check — no inline code span and no
// digit — so nothing falsifiable decides whether it holds.
const LintCriterionVague = "criterion_vague"

// LintOutOfScopeMissing: the phase doc has no `## Out of scope` section, so the
// executor is never told what the phase must not touch.
const LintOutOfScopeMissing = "out_of_scope_missing"

// vagueWords is the one list LintCriteriaVague reads, English then Ukrainian.
// Matched whole-word and case-insensitively.
var vagueWords = []string{
	"works", "properly", "correctly", "good", "nice", "robust", "appropriate", "as expected",
	"user-friendly", "clean", "fast", "should",
	"коректно", "правильно", "добре", "зручно", "швидко", "як очікується",
}

// vagueWordRe matches any vague word bounded by a non-word rune (Unicode-aware:
// Go's \b is ASCII-only and would never bound a Cyrillic word). A hyphen counts
// as a word rune so "clean-up" is not "clean".
var vagueWordRe = func() *regexp.Regexp {
	alts := make([]string, len(vagueWords))
	for i, w := range vagueWords {
		alts[i] = regexp.QuoteMeta(w)
	}
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_-])(` + strings.Join(alts, "|") + `)(?:$|[^\p{L}\p{N}_-])`)
}()

// LintCriteriaVague reports every OPEN, unmarked criterion that contains a vague
// word and names no check (no backtick code span, no digit): one lint per
// criterion, quoting it. Criteria inside fences, ticked criteria and
// [LAND]/[MANUAL] ones are skipped, and so is a doc whose Completion Report is
// filled (history). Advice only. Pure; unit-tested.
func LintCriteriaVague(md string) []ForecastLint {
	out := []ForecastLint{}
	if ParseCompletionReport(md) != "" {
		return out
	}
	for _, c := range ListCriteria(md) {
		if c.Done || c.Class != "" {
			continue
		}
		if strings.Contains(c.Label, "`") || strings.ContainsAny(c.Label, "0123456789") {
			continue
		}
		m := vagueWordRe.FindStringSubmatch(c.Label)
		if m == nil {
			continue
		}
		out = append(out, ForecastLint{
			Code: LintCriterionVague,
			Message: fmt.Sprintf("criterion %q says %q but names no check — write the command, file, number or "+
				"exact string that proves it", c.Text, m[1]),
		})
	}
	return out
}

// LintOutOfScope reports a phase doc with no `## Out of scope` section (a
// present-but-empty one counts as missing). A doc whose Completion Report is
// filled is history and is not linted. Advice only. Pure; unit-tested.
func LintOutOfScope(md string) []ForecastLint {
	out := []ForecastLint{}
	if ParseCompletionReport(md) != "" || Section(md, "Out of scope") != "" {
		return out
	}
	return append(out, ForecastLint{
		Code: LintOutOfScopeMissing,
		Message: "no `## Out of scope` section — add one after `## Goal` listing what this phase must not touch, " +
			"one line each; the run prompt hands it to the executor to re-read before every commit",
	})
}

// LintPlanQuality is the planning-time lints a phase's effective quality level
// asks for: LintCriteriaVague and LintOutOfScope at standard and above, nothing
// at off. Advice only — nothing refuses an ingest or a run over them.
func LintPlanQuality(md string, level quality.Level) []ForecastLint {
	if !quality.AtLeast(level, quality.Standard) {
		return []ForecastLint{}
	}
	return append(LintCriteriaVague(md), LintOutOfScope(md)...)
}

// LintVerifyBlockVoidCode: the doc's `Verify:` block is voided by a command a
// prefix rule cannot carry (verify.VoidReason) — the verifier runs it with the
// bypass fallback instead of a least-privilege allow-list, and nothing told the
// doc's author that happened.
const LintVerifyBlockVoidCode = "verify-block-void"

// verifyCommandMaxLen is how much of the offending command's text the lint
// message quotes.
const verifyCommandMaxLen = 120

// LintVerifyBlockVoid reports the one command (verify.FirstVoidCommand) that
// voids the doc's Verify block, naming the command text (truncated to
// verifyCommandMaxLen) and the character verify.VoidReason blamed. nil when the
// doc declares no block, the block lists nothing, every command is carriable,
// or the Completion Report is already filled (history, as LintPhaseDoc treats
// it). Advice only, on the forecast channel like every other doclint finding —
// nothing here refuses an ingest or a run. Pure; unit-tested.
func LintVerifyBlockVoid(md string) []ForecastLint {
	out := []ForecastLint{}
	if ParseCompletionReport(md) != "" {
		return out
	}
	cmd, char, found := verify.FirstVoidCommand(md)
	if !found {
		return out
	}
	if len(cmd) > verifyCommandMaxLen {
		cmd = cmd[:verifyCommandMaxLen]
	}
	return append(out, ForecastLint{
		Code: LintVerifyBlockVoidCode,
		Message: fmt.Sprintf("the Verify block is voided: `%s` cannot be carried by a prefix rule (%q) — "+
			"the verifier falls back to bypassPermissions for this phase instead of a least-privilege allow-list; "+
			"rewrite the command as one plain invocation (no %q, no compound shape) or accept the fallback", cmd, char, char),
	})
}

// LintVerifyPathMissingCode: a Verify command names a Go package pattern
// (`./x/y/...`) or a `cd`/npm directory that does not exist in the phase's
// repo at plan time. This is the lint the phase's own incident needed: a
// Verify block ran `go test ./internal/plan/...`, a package the repo never
// had, and the only way to learn that was to read the executor's Completion
// Report after the run hung at verify-failed — not before the plan shipped.
const LintVerifyPathMissingCode = "verify-path-missing"

// goPkgPattern matches a Go relative-import pattern ending in `/...`
// (`./internal/plan/...`), the shape `go test`/`go vet`/`go build` take.
var goPkgPattern = regexp.MustCompile(`\.(?:/[\w.-]+)+/\.\.\.`)

// cdDirPattern matches a leading `cd <dir>` — the shape a Verify command takes
// when it must change directory before running an npm/make/go command there.
var cdDirPattern = regexp.MustCompile(`(?:^|&&\s*)cd\s+(\S+)`)

// LintVerifyPathMissing reports each command in the doc's first Verify block
// that names a Go package pattern or a `cd` directory absent from repoRoot at
// plan time. nil when the doc declares no block, the Completion Report is
// already filled (history, as LintPhaseDoc treats it), or repoRoot is unknown
// ("" — an unresolved project; guessing would blame the doc for a project
// lookup failure, not the doc's own mistake). Every command the doc declares
// is checked, carriable or not (verify.VerifyBlockCommands, not
// ParseVerifyCommands) — a void command (one that falls back to bypass) can
// still name a path that does not exist.
//
// Best-effort on the filesystem check itself: an os.Stat error OTHER than "not
// a directory" (a permission problem, a symlink loop) is read as "cannot
// tell" and skipped, never as a false positive on an environment problem
// nothing in the doc caused.
func LintVerifyPathMissing(md, repoRoot string) []ForecastLint {
	out := []ForecastLint{}
	if repoRoot == "" || ParseCompletionReport(md) != "" {
		return out
	}
	for _, cmd := range verify.VerifyBlockCommands(md) {
		base := repoRoot
		if m := cdDirPattern.FindStringSubmatch(cmd); m != nil {
			dir := m[1]
			full := dir
			if !filepath.IsAbs(dir) {
				full = filepath.Join(repoRoot, dir)
			}
			if !isExistingDir(full) {
				out = append(out, verifyPathMissingLint(cmd, dir))
				continue
			}
			base = full
		}
		if m := goPkgPattern.FindString(cmd); m != "" {
			pkgDir := strings.TrimSuffix(m, "/...")
			full := pkgDir
			if !filepath.IsAbs(pkgDir) {
				full = filepath.Join(base, pkgDir)
			}
			if !isExistingDir(full) {
				out = append(out, verifyPathMissingLint(cmd, pkgDir))
			}
		}
	}
	return out
}

func verifyPathMissingLint(cmd, path string) ForecastLint {
	return ForecastLint{
		Code: LintVerifyPathMissingCode,
		Message: fmt.Sprintf("the Verify command `%s` names %s, which does not exist in this repo — "+
			"fix the path, or the verifier (or a human) will only find out once it runs", cmd, path),
	}
}

// isExistingDir reports whether path is a directory. A permission error reads
// as "exists" — the lint's job is to catch a path that is DEFINITELY not
// there, never to flag one an unreadable filesystem merely could not confirm.
// A missing path (the common case this lint exists for) reads as false.
func isExistingDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return os.IsPermission(err)
	}
	return info.IsDir()
}

// LintReportDecisionsMissing: the Completion Report is filled but carries no
// `**Decisions not in the doc**` field.
const LintReportDecisionsMissing = "report_decisions_missing"

// LintReportDecisions is the report-side lint of a phase's effective quality
// level: from standard up, a filled Completion Report without the
// `**Decisions not in the doc**` field. Nothing at off, nothing for an empty
// report. Advice only — nothing refuses an ingest or a run over it.
func LintReportDecisions(md string, level quality.Level) []ForecastLint {
	out := []ForecastLint{}
	if !quality.AtLeast(level, quality.Standard) {
		return out
	}
	report := ParseCompletionReport(md)
	if report == "" || HasDecisionsField(report) {
		return out
	}
	return append(out, ForecastLint{
		Code: LintReportDecisionsMissing,
		Message: fmt.Sprintf("the Completion Report has no `**%s**` field — list each behaviour the doc did not "+
			"specify and the run chose (edge case, error handling, data shape, default, ordering), one line each "+
			"as `- <what> — <file>:<line>`, or write `none`", DecisionsField),
	})
}
