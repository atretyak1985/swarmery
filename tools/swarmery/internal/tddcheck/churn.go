package tddcheck

// The `churn` check: what the run did to tests that existed BEFORE it.
//
// `frozen` and `hollow` watch the tests the phase wrote itself. A test that was
// already in the tree at the run's base can still be quietly weakened — a test
// function deleted, an assertion dropped, an expectation moved until the new
// code passes — and every one of those turns a suite green without the code
// being right. When a behaviour change touches a hundred old tests, nothing
// answers "were all those changes needed"; the tests cannot.
//
// A pure git read between the run base and the tip, over the files a suite
// matches that exist at the base (a path a base..tip diff reports as modified,
// renamed or deleted existed at the base by construction):
//
//   - deleted (fixable): the file is gone, or a test function/case in it is;
//   - weakened (fixable): the file has fewer assert lines than it had;
//   - changed (never fails): every other hunk that edits — not merely adds to —
//     the file, listed in Verdict.Churn for the reviewer to justify.
//
// A file released by `**TDD allow:**` is exempt from the first two and still
// listed. A rename is compared old name to new name (`git diff -M`). A suite in
// a language with no test-function or assert patterns skips the rule it lacks
// patterns for, and the passing verdict says so. Runs only at quality ≥
// standard, after hollow's git half and before green.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
)

// The default test-declaration patterns, per language family (keyed like the
// hollow table, by the suite's glob extension). The first non-empty capture
// group is the test's name. Wider than hollow's own testFunc on purpose: a
// deleted subtest or describe block removes tests just as a deleted function
// does.
var (
	churnFuncGo = []string{`^func (Test\w*)\(`, `\bt\.Run\(\s*"([^"]*)"`}
	churnFuncTS = []string{`\b(?:it|test|describe)(?:\.\w+)?\(\s*(?:'([^']*)'|"([^"]*)"|` + "`([^`]*)`" + `)`}
	churnFuncPy = []string{`\bdef (test_\w*)`}
)

// churnTestFuncs is the suite's test-declaration patterns: its `hollow.testFunc`
// override when set (even to an empty list), else the union of its globs'
// language defaults.
func churnTestFuncs(s Suite) []string {
	if s.Hollow != nil && s.Hollow.TestFunc != nil {
		return s.Hollow.TestFunc
	}
	var out []string
	seen := map[*HollowRules]bool{}
	for _, g := range s.Globs {
		f := globFamily(g)
		if f == nil || seen[f] {
			continue
		}
		seen[f] = true
		switch f {
		case &hollowGo:
			out = append(out, churnFuncGo...)
		case &hollowTS:
			out = append(out, churnFuncTS...)
		case &hollowPy:
			out = append(out, churnFuncPy...)
		}
	}
	return out
}

// compiledChurn is one suite's churn patterns.
type compiledChurn struct {
	suite    Suite
	assert   patterns
	testFunc patterns
}

func compileChurn(s Suite) (c compiledChurn, bad string, err error) {
	c.suite = s
	for _, set := range []struct {
		src []string
		dst *patterns
	}{{effectiveHollow(s).Assert, &c.assert}, {churnTestFuncs(s), &c.testFunc}} {
		for _, src := range set.src {
			re, err := regexp.Compile(src)
			if err != nil {
				return compiledChurn{}, src, err
			}
			*set.dst = append(*set.dst, pattern{src: src, re: re})
		}
	}
	return c, "", nil
}

// testDecl is one test declared in a file: its name and 1-based line.
type testDecl struct {
	name string
	line int
	text string
}

// declaredTests lists the tests body declares, in file order.
func declaredTests(ps patterns, body string) []testDecl {
	var out []testDecl
	for i, line := range splitLines(body) {
		for _, p := range ps {
			for _, m := range p.re.FindAllStringSubmatch(line, -1) {
				name := m[0]
				for _, g := range m[1:] {
					if g != "" {
						name = g
						break
					}
				}
				out = append(out, testDecl{name: name, line: i + 1, text: strings.TrimSpace(line)})
			}
		}
	}
	return out
}

// countAsserts is how many lines of body match an assert pattern.
func countAsserts(ps patterns, body string) int {
	n := 0
	for _, line := range splitLines(body) {
		if _, hit := ps.match(line); hit {
			n++
		}
	}
	return n
}

func splitLines(body string) []string {
	if body == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(body, "\n"), "\n")
}

// churnHunk is one hunk of a `-U0` diff of one file: where it starts on each
// side and the lines it removes and adds.
type churnHunk struct {
	oldStart, newStart int
	removed, added     []string
}

// parseHunks reads a single-file `git diff -U0` patch into its hunks.
func parseHunks(patch string) []churnHunk {
	var (
		out              []churnHunk
		oldLeft, newLeft int
	)
	for _, line := range strings.Split(patch, "\n") {
		if oldLeft > 0 || newLeft > 0 {
			h := &out[len(out)-1]
			switch {
			case strings.HasPrefix(line, "-"):
				h.removed = append(h.removed, line[1:])
				oldLeft--
			case strings.HasPrefix(line, "+"):
				h.added = append(h.added, line[1:])
				newLeft--
			case strings.HasPrefix(line, `\`):
			default:
				oldLeft, newLeft = 0, 0
			}
			continue
		}
		if strings.HasPrefix(line, "@@ ") {
			f := strings.Fields(line)
			if len(f) < 3 {
				continue
			}
			oldStart, oldN := rangeOfHunk(f[1])
			newStart, newN := rangeOfHunk(f[2])
			out = append(out, churnHunk{oldStart: oldStart, newStart: newStart})
			oldLeft, newLeft = oldN, newN
		}
	}
	return out
}

// rangeOfHunk reads `-a[,b]` / `+c[,d]`: the start and the count (1 when absent).
func rangeOfHunk(s string) (start, n int) {
	a, b, found := strings.Cut(s[1:], ",")
	start, _ = strconv.Atoi(a)
	n = 1
	if found {
		n, _ = strconv.Atoi(b)
	}
	return start, n
}

// expectationLine picks the line of lines a reader wants to see: the first one
// matching an assert pattern, else the first non-blank one, trimmed and capped.
func expectationLine(ps patterns, lines []string) string {
	for _, l := range lines {
		if _, hit := ps.match(l); hit {
			return capLine(l)
		}
	}
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			return capLine(l)
		}
	}
	return ""
}

// churnLineCap bounds one Old/New line: the list is a pointer to the diff, not
// a copy of it.
const churnLineCap = 200

func capLine(l string) string {
	l = strings.TrimSpace(l)
	if len(l) > churnLineCap {
		return l[:churnLineCap] + "…"
	}
	return l
}

// churnChange is one pre-existing test file the base..tip diff touches.
type churnChange struct {
	status           byte // M, D, R, T
	oldPath, newPath string
}

// parseNameStatus reads `git diff --name-status -M`, keeping the entries whose
// old side existed at the base: modified, type-changed, renamed and deleted.
func parseNameStatus(out string) []churnChange {
	var res []churnChange
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 2 || f[0] == "" {
			continue
		}
		switch st := f[0][0]; st {
		case 'M', 'T':
			res = append(res, churnChange{status: st, oldPath: f[1], newPath: f[1]})
		case 'D':
			res = append(res, churnChange{status: st, oldPath: f[1]})
		case 'R':
			if len(f) >= 3 {
				res = append(res, churnChange{status: st, oldPath: f[1], newPath: f[2]})
			}
		}
	}
	return res
}

// churnFix is the remedy every churn failure carries.
func churnFix(name, file string) string {
	what := "`" + file + "`"
	if name != "" {
		what = "`" + name + "` in `" + file + "`"
	}
	return "restore " + what + ", or release the file with `**TDD allow:** " + file + " — <reason>`"
}

// churnResult is what the churn check reached: entries for the verdict, a note
// for a passing verdict's Reason, and — when ok is false — the failing verdict.
type churnResult struct {
	entries []ChurnEntry
	note    string
	fail    Verdict
	ok      bool
}

// churn runs the check between req.Base and req.Head. A run without a base has
// nothing it can call pre-existing and is skipped.
func (r *Runner) churn(req Request) churnResult {
	if strings.TrimSpace(req.Base) == "" {
		return churnResult{ok: true}
	}
	compiled := make([]compiledChurn, 0, len(req.Suites))
	for _, s := range req.Suites {
		c, bad, err := compileChurn(s)
		if err != nil {
			v := Errored("suite " + s.Name + "'s churn pattern " + strconv.Quote(bad) + " is not a valid regular expression: " + err.Error()).
				WithFix("fix or remove the pattern " + bad + " in suite " + s.Name + "'s `hollow` block of .claude/project.json, then re-run the check")
			v.Suite, v.Pattern = s.Name, bad
			return churnResult{fail: v}
		}
		compiled = append(compiled, c)
	}
	readErr := func(what string, err error) churnResult {
		return churnResult{fail: Errored("the churn check could not read " + what + ": " + err.Error()).
			WithFix(fixReRun("check that git can diff " + shortSHA(req.Base) + " against " + req.Head))}
	}
	out, err := r.git(req.RepoRoot, "-c", "core.quotePath=false", "diff", "--name-status", "-M", "--no-color", req.Base, req.Head)
	if err != nil {
		return readErr("the run's changed files", err)
	}
	headSHA := r.resolve(req.RepoRoot, req.Head)

	var (
		res     = churnResult{ok: true}
		skipped = map[string][]string{} // suite → rules it has no patterns for
		order   []string
	)
	for _, ch := range parseNameStatus(out) {
		var suite *compiledChurn
		for i := range compiled {
			if compiled[i].suite.Matches(ch.oldPath) {
				suite = &compiled[i]
				break
			}
		}
		if suite == nil {
			continue
		}
		file := ch.newPath
		if file == "" {
			file = ch.oldPath
		}
		allowed := mdfence.GuardAllowed(req.Allow, ch.oldPath) || (ch.newPath != "" && mdfence.GuardAllowed(req.Allow, ch.newPath))

		oldBody, err := r.git(req.RepoRoot, "show", req.Base+":"+ch.oldPath)
		if err != nil {
			return readErr(ch.oldPath+" at the run's base", err)
		}
		newBody := ""
		if ch.newPath != "" {
			if newBody, err = r.git(req.RepoRoot, "show", req.Head+":"+ch.newPath); err != nil {
				return readErr(ch.newPath+" at the tip", err)
			}
		}
		paths := []string{ch.oldPath}
		if ch.newPath != "" && ch.newPath != ch.oldPath {
			paths = append(paths, ch.newPath)
		}
		patch, err := r.git(req.RepoRoot, append([]string{"-c", "core.quotePath=false", "diff", "-U0", "--no-color", "--no-ext-diff", "-M",
			"--src-prefix=a/", "--dst-prefix=b/", req.Base, req.Head, "--"}, paths...)...)
		if err != nil {
			return readErr("the diff of "+file, err)
		}
		hunks := parseHunks(patch)

		if !allowed {
			if len(suite.testFunc) == 0 || len(suite.assert) == 0 {
				name := suite.suite.Name
				if _, seen := skipped[name]; !seen {
					order = append(order, name)
				}
				var rules []string
				if len(suite.testFunc) == 0 {
					rules = append(rules, "deleted")
				}
				if len(suite.assert) == 0 {
					rules = append(rules, "weakened")
				}
				skipped[name] = rules
			}
			if finding, ok := churnFinding(*suite, ch, file, oldBody, newBody, hunks); ok {
				res.entries = append(res.entries, finding.entry)
				if res.ok {
					v := Fail(ClassFixable, CheckChurn, finding.reason).WithFix(finding.fix)
					v.Files, v.Line, v.Pattern, v.Commit = []string{file}, finding.entry.Line, finding.pattern, headSHA
					res.fail, res.ok = v, false
				}
				continue
			}
		}
		for _, h := range hunks {
			if len(h.removed) == 0 {
				// A pure addition — a new test in an old file — changes no old expectation.
				continue
			}
			line := h.newStart
			if len(h.added) == 0 || line == 0 {
				line = h.oldStart
			}
			res.entries = append(res.entries, ChurnEntry{File: file, Line: line, Kind: ChurnChanged,
				Old: expectationLine(suite.assert, h.removed), New: expectationLine(suite.assert, h.added)})
		}
	}
	for _, name := range order {
		if res.note != "" {
			res.note += "; "
		}
		res.note += "churn: the " + strings.Join(skipped[name], " and ") + " rule(s) were skipped for suite " + name +
			" — no test-function or assert patterns for its language (set them in the suite's `hollow` block)"
	}
	if !res.ok {
		res.fail.Churn = res.entries
	}
	return res
}

// churnFindingResult is one deleted/weakened finding in one file.
type churnFindingResult struct {
	entry   ChurnEntry
	reason  string
	fix     string
	pattern string
}

// churnFinding applies rules 1 (deleted) and 2 (weakened) to one file.
func churnFinding(s compiledChurn, ch churnChange, file, oldBody, newBody string, hunks []churnHunk) (churnFindingResult, bool) {
	if len(s.testFunc) > 0 {
		if ch.status == 'D' {
			return churnFindingResult{
				entry:  ChurnEntry{File: file, Line: 1, Kind: ChurnDeleted, Old: "(file deleted)"},
				reason: fmt.Sprintf("churn/deleted: %s existed before the run and is deleted at the tip, which removes its tests", file),
				fix:    churnFix("", file),
			}, true
		}
		left := map[string]int{}
		for _, d := range declaredTests(s.testFunc, newBody) {
			left[d.name]++
		}
		for _, d := range declaredTests(s.testFunc, oldBody) {
			if left[d.name] > 0 {
				left[d.name]--
				continue
			}
			return churnFindingResult{
				entry: ChurnEntry{File: file, Line: d.line, Kind: ChurnDeleted, Old: capLine(d.text)},
				reason: fmt.Sprintf("churn/deleted: %s:%d — test %s existed before the run and is gone at the tip",
					file, d.line, strconv.Quote(d.name)),
				fix: churnFix(d.name, file),
			}, true
		}
	}
	if len(s.assert) > 0 {
		before, after := countAsserts(s.assert, oldBody), countAsserts(s.assert, newBody)
		if after < before {
			e := ChurnEntry{File: file, Kind: ChurnWeakened}
			pat := s.assert[0].src
		find:
			for _, h := range hunks {
				for i, l := range h.removed {
					if p, hit := s.assert.match(l); hit {
						e.Line, e.Old, e.New, pat = h.oldStart+i, capLine(l), expectationLine(s.assert, h.added), p
						break find
					}
				}
			}
			name := "the assertions"
			if e.Old != "" {
				name = e.Old
			}
			return churnFindingResult{
				entry: e,
				reason: fmt.Sprintf("churn/weakened: %s existed before the run and has %d assert line(s) at the tip, down from %d",
					file, after, before),
				fix:     churnFix(name, file),
				pattern: pat,
			}, true
		}
	}
	return churnFindingResult{}, false
}
