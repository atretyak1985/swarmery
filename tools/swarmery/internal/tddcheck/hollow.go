package tddcheck

// The `hollow` check: the tests are there and the history is in order, but do
// they test anything?
//
// `red`, `frozen` and `green` prove the ORDER of a test-first history. None of
// them notices a test that cannot fail for the right reason: one with no
// assertion (red only because the code does not compile yet), one skipped in the
// red commit, a skip or focus marker slipped in later, a runner config or a
// suite filter changed after the red commit so the tip runs less than was
// written. Each of those passes the four older checks.
//
// Everything here is a git read plus the output the `green` run already
// printed — no suite is run for it. And it runs only when the phase's quality
// level is at least `standard`: at `off` the verdict is exactly what it was
// before this file existed.
//
// Sub-rules, each naming file, line and pattern:
//
//   - no-assert (history): a red-commit test file adds a test function but no
//     line matching the suite's assert patterns. A file that adds no test
//     function is a helper and is left alone.
//   - skip (history in the red commit, fixable later): an added line in a test
//     file matches a skip or focus pattern.
//   - runner-config (fixable): a file matching the suite's configGlobs changed
//     after the red commit and is not released by `**TDD allow:**`. A change
//     INSIDE the red commit counts as part of writing the tests.
//   - filter (fixable): after the red commit, a suite command in a project.json
//     gained a filter that narrows what runs (Go -run/-skip, TS -t /
//     --testNamePattern, py -k/--deselect), or a red test file gained a Go build
//     constraint.
//   - count (fixable): the tip's run reported fewer passed tests than the red
//     commit wrote. Only when the runner prints a count; otherwise the rule is
//     skipped and the passing verdict says so.

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
)

// HollowRules are one suite's hollow-check patterns: Assert and Skip are
// regular expressions matched against single added lines, ConfigGlobs are
// globs in the guard dialect (a glob without a `/` matches the file's base name
// anywhere in the tree).
//
// The test-function and filter patterns are not configurable: they are what
// the suite's language IS, not a project's taste, and they come from the
// extension of the suite's globs alone.
type HollowRules struct {
	Assert      []string `json:"assert,omitempty"`
	Skip        []string `json:"skip,omitempty"`
	ConfigGlobs []string `json:"configGlobs,omitempty"`
	// TestFunc overrides the CHURN check's test-declaration patterns (churn.go):
	// regexes whose first non-empty capture group is the test's name. hollow
	// itself does not read it — its own test-function patterns stay fixed.
	TestFunc []string `json:"testFunc,omitempty"`

	testFunc   []string // a line that declares one test
	cmdFilter  []string // a filter flag in a suite command
	fileFilter []string // a line that takes a test file out of the build
}

// The language families DefaultHollow knows, keyed by the suite's globs.
var (
	hollowGo = HollowRules{
		Assert:      []string{`\bt\.(Error|Errorf|Fatal|Fatalf|Fail|FailNow)\b|\b(assert|require)\.`},
		Skip:        []string{`\bt\.Skip(f|Now)?\(`},
		ConfigGlobs: []string{"go.mod"},
		testFunc:    []string{`^func Test\w*\(`},
		cmdFilter:   []string{`(^|[\s"'])-(test\.)?(run|skip)(=|\s)`},
		fileFilter:  []string{`^//go:build\b`, `^// \+build\b`},
	}
	hollowTS = HollowRules{
		Assert:      []string{`\bexpect\(|\bassert\b`},
		Skip:        []string{`\b(it|test|describe)\.(skip|only|todo)\b|\bx(it|describe)\(`},
		ConfigGlobs: []string{"vitest.config.*", "jest.config.*", "package.json"},
		testFunc:    []string{`\b(it|test)\(`},
		cmdFilter:   []string{`--testNamePattern|(^|[\s"'])-t(=|\s)`},
	}
	hollowPy = HollowRules{
		Assert:      []string{`\bassert\b|self\.assert`},
		Skip:        []string{`@pytest\.mark\.(skip|xfail)|pytest\.skip\(|unittest\.skip`},
		ConfigGlobs: []string{"pytest.ini", "pyproject.toml", "conftest.py", "setup.cfg"},
		testFunc:    []string{`\bdef test_`},
		cmdFilter:   []string{`(^|[\s"'])-k(=|\s)|--deselect`},
	}
)

// globFamily classifies one glob by the file name it targets.
func globFamily(g string) *HollowRules {
	base := path.Base(strings.TrimSpace(g))
	switch {
	case strings.HasSuffix(base, "_test.go"):
		return &hollowGo
	case strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")):
		return &hollowPy
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs"} {
		if strings.HasSuffix(base, ".test"+ext) || strings.HasSuffix(base, ".spec"+ext) {
			return &hollowTS
		}
	}
	return nil
}

// DefaultHollow is the suite's default rules, keyed by the extension of its
// globs: `_test.go` → Go, `.test.ts(x)` / `.spec.ts(x)` → TS, `test_*.py` /
// `*_test.py` → Python. A suite whose globs span several families gets the
// union; one whose globs match none gets no rules, and the check then has
// nothing to look for in it.
func DefaultHollow(s Suite) HollowRules {
	var out HollowRules
	seen := map[*HollowRules]bool{}
	for _, g := range s.Globs {
		f := globFamily(g)
		if f == nil || seen[f] {
			continue
		}
		seen[f] = true
		out.Assert = append(out.Assert, f.Assert...)
		out.Skip = append(out.Skip, f.Skip...)
		out.ConfigGlobs = append(out.ConfigGlobs, f.ConfigGlobs...)
		out.testFunc = append(out.testFunc, f.testFunc...)
		out.cmdFilter = append(out.cmdFilter, f.cmdFilter...)
		out.fileFilter = append(out.fileFilter, f.fileFilter...)
	}
	return out
}

// effectiveHollow is DefaultHollow with the suite's own `hollow` block laid
// over it, field by field: a field the block sets (even to an empty list)
// replaces the default.
func effectiveHollow(s Suite) HollowRules {
	r := DefaultHollow(s)
	if s.Hollow == nil {
		return r
	}
	if s.Hollow.Assert != nil {
		r.Assert = s.Hollow.Assert
	}
	if s.Hollow.Skip != nil {
		r.Skip = s.Hollow.Skip
	}
	if s.Hollow.ConfigGlobs != nil {
		r.ConfigGlobs = s.Hollow.ConfigGlobs
	}
	return r
}

// pattern is one compiled regex with its source, which a verdict names.
type pattern struct {
	src string
	re  *regexp.Regexp
}

func (ps patterns) match(line string) (string, bool) {
	for _, p := range ps {
		if p.re.MatchString(line) {
			return p.src, true
		}
	}
	return "", false
}

type patterns []pattern

// compiledHollow is one suite's rules, compiled once per check.
type compiledHollow struct {
	suite                     Suite
	assert, skip              patterns
	testFunc, cmd, fileFilter patterns
	configGlobs               []string
}

// compileHollow compiles a suite's rules. A pattern that does not compile is
// returned as bad (only a project's own override can produce one).
func compileHollow(s Suite) (c compiledHollow, bad string, err error) {
	r := effectiveHollow(s)
	c.suite, c.configGlobs = s, r.ConfigGlobs
	for _, set := range []struct {
		src []string
		dst *patterns
	}{
		{r.Assert, &c.assert}, {r.Skip, &c.skip},
		{r.testFunc, &c.testFunc}, {r.cmdFilter, &c.cmd}, {r.fileFilter, &c.fileFilter},
	} {
		for _, src := range set.src {
			re, err := regexp.Compile(src)
			if err != nil {
				return compiledHollow{}, src, err
			}
			*set.dst = append(*set.dst, pattern{src: src, re: re})
		}
	}
	return c, "", nil
}

// QualityRunsHollow reports whether a request's quality level asks for the
// hollow check: standard or strict. "" and anything unknown read as off.
func QualityRunsHollow(level string) bool {
	l, ok := quality.Parse(level)
	return ok && quality.AtLeast(l, quality.Standard)
}

// addedLine is one line a diff adds: file, 1-based line in the new file, text.
type addedLine struct {
	file string
	line int
	text string
}

// patchFiles is what a `-U0` patch says: the lines it adds, per file in
// first-seen order, and every path it touches (a deletion included).
type patchFiles struct {
	order []string
	added map[string][]addedLine
}

// parseUnifiedZero reads a `git diff -U0` / `git show -U0` patch. Hunk bodies
// are consumed by the counts their `@@` header declares, so an added line that
// happens to start with `+++` or `diff --git` is read as content, not header.
func parseUnifiedZero(patch string) patchFiles {
	out := patchFiles{added: map[string][]addedLine{}}
	var (
		file, oldPath string
		oldLeft       int
		newLeft       int
		next          int
	)
	touch := func(p string) {
		if p == "" {
			return
		}
		if _, ok := out.added[p]; !ok {
			out.added[p] = nil
			out.order = append(out.order, p)
		}
	}
	for _, line := range strings.Split(patch, "\n") {
		if oldLeft > 0 || newLeft > 0 {
			switch {
			case strings.HasPrefix(line, "+"):
				out.added[file] = append(out.added[file], addedLine{file: file, line: next, text: line[1:]})
				next++
				newLeft--
			case strings.HasPrefix(line, "-"):
				oldLeft--
			case strings.HasPrefix(line, `\`):
				// "\ No newline at end of file" — not a line of either side.
			default:
				// Out of sync with the header's counts; resynchronise on headers.
				oldLeft, newLeft = 0, 0
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file, oldPath = "", ""
		case strings.HasPrefix(line, "--- "):
			oldPath = strings.TrimPrefix(strings.TrimPrefix(line, "--- "), "a/")
			if oldPath == "/dev/null" {
				oldPath = ""
			}
		case strings.HasPrefix(line, "+++ "):
			p := strings.TrimPrefix(line, "+++ ")
			if p == "/dev/null" {
				file = oldPath
			} else {
				file = strings.TrimPrefix(p, "b/")
			}
			touch(file)
		case strings.HasPrefix(line, "@@ "):
			oldLeft, newLeft, next = hunkCounts(line)
		}
	}
	return out
}

// hunkCounts reads `@@ -a[,b] +c[,d] @@`: the old and new line counts and the
// first new line number. A missing count is 1.
func hunkCounts(h string) (oldN, newN, start int) {
	f := strings.Fields(h)
	if len(f) < 3 {
		return 0, 0, 0
	}
	parse := func(s string) (int, int) {
		a, b, found := strings.Cut(s[1:], ",")
		first, _ := strconv.Atoi(a)
		n := 1
		if found {
			n, _ = strconv.Atoi(b)
		}
		return first, n
	}
	_, oldN = parse(f[1])
	start, newN = parse(f[2])
	return oldN, newN, start
}

// configMatch reports the first config glob p matches: a glob holding a `/` is
// matched against the whole path, one without against the base name.
func configMatch(globs []string, p string) (string, bool) {
	for _, g := range globs {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if strings.Contains(g, "/") {
			if mdfence.GuardGlobMatch(g, p) {
				return g, true
			}
			continue
		}
		if ok, _ := path.Match(g, path.Base(p)); ok {
			return g, true
		}
	}
	return "", false
}

// hollowFinding builds a hollow verdict naming file, line and pattern.
func hollowFinding(class, file string, line int, pat, commit, reason, fix string) Verdict {
	v := Fail(class, CheckHollow, reason)
	v.Files, v.Line, v.Pattern, v.Commit, v.Fix = []string{file}, line, pat, commit, fix
	return v
}

// hollowHistory runs the git-only sub-rules: no-assert and skip in the red
// commit (history), then skip, runner-config and filters after it (fixable).
// ok=false means v is the answer.
func hollowHistory(suites []compiledHollow, red, head string, redPatch, laterPatch patchFiles, allow []string) (Verdict, bool) {
	// 1. The red commit: what the tests were written as.
	for _, s := range suites {
		for _, f := range redPatch.order {
			if !s.suite.Matches(f) {
				continue
			}
			lines := redPatch.added[f]
			for _, l := range lines {
				if pat, hit := s.skip.match(l.text); hit {
					return hollowFinding(ClassHistory, f, l.line, pat, red,
						fmt.Sprintf("hollow/skip: %s:%d skips or focuses a test in the run's first commit, so that test never failed for the right reason", f, l.line),
						"a test written skipped never ran red — the history cannot be repaired by a new commit; relaunch the phase and write the first commit's tests without skip or focus markers"), false
				}
			}
			if len(s.assert) == 0 || len(s.testFunc) == 0 {
				continue
			}
			first := 0
			asserted := false
			for _, l := range lines {
				if _, hit := s.testFunc.match(l.text); hit && first == 0 {
					first = l.line
				}
				if _, hit := s.assert.match(l.text); hit {
					asserted = true
				}
			}
			if first > 0 && !asserted {
				return hollowFinding(ClassHistory, f, first, s.assert[0].src, red,
					fmt.Sprintf("hollow/no-assert: %s adds tests in the run's first commit but no line matches an assertion pattern, so the tests failed only because the code did not exist yet", f),
					"the first commit's tests assert nothing — relaunch the phase and write tests that assert the behaviour the phase adds, so they fail for that reason before the code exists"), false
			}
		}
	}

	// 2. After the red commit: what was done to make the tip pass.
	redFiles := map[string]bool{}
	for _, f := range redPatch.order {
		redFiles[f] = true
	}
	for _, s := range suites {
		for _, f := range laterPatch.order {
			if s.suite.Matches(f) {
				for _, l := range laterPatch.added[f] {
					if pat, hit := s.skip.match(l.text); hit {
						return hollowFinding(ClassFixable, f, l.line, pat, head,
							fmt.Sprintf("hollow/skip: %s:%d adds a skip or focus marker after the run's first commit", f, l.line),
							fmt.Sprintf("remove the skip or focus marker at %s:%d in a new commit and make the code pass the test it hid", f, l.line)), false
					}
					if redFiles[f] {
						if pat, hit := s.fileFilter.match(l.text); hit {
							return hollowFinding(ClassFixable, f, l.line, pat, head,
								fmt.Sprintf("hollow/filter: %s:%d adds a build constraint to a first-commit test after the run's first commit, which takes it out of the default run", f, l.line),
								fmt.Sprintf("remove the build constraint at %s:%d in a new commit so the test runs with the suite again", f, l.line)), false
						}
					}
				}
			}
			if path.Base(f) == "project.json" {
				for _, l := range laterPatch.added[f] {
					if !strings.Contains(l.text, `"command"`) && !strings.Contains(l.text, `"setup"`) {
						continue
					}
					if pat, hit := s.cmd.match(l.text); hit {
						return hollowFinding(ClassFixable, f, l.line, pat, head,
							fmt.Sprintf("hollow/filter: %s:%d adds a test filter to a suite command after the run's first commit, which narrows what the tip runs", f, l.line),
							fmt.Sprintf("take the filter out of the suite command at %s:%d in a new commit so the whole suite runs again", f, l.line)), false
					}
				}
			}
			if g, hit := configMatch(s.configGlobs, f); hit && !mdfence.GuardAllowed(allow, f) {
				line := 0
				if a := laterPatch.added[f]; len(a) > 0 {
					line = a[0].line
				}
				return hollowFinding(ClassFixable, f, line, g, head,
					fmt.Sprintf("hollow/runner-config: %s (matches %s) changed after the run's first commit, which can change what the suite runs", f, g),
					fmt.Sprintf("restore %s to what the first commit had, in a new commit — or, if the phase genuinely needs the change, release it with **TDD allow:** %s in the phase doc", f, f)), false
			}
		}
	}
	return Verdict{}, true
}

// Counted-output parsers, in the order PassedCount tries them.
var (
	goPassLine   = regexp.MustCompile(`(?m)^--- PASS: `)
	jsTestsLine  = regexp.MustCompile(`(?m)^\s*Tests:?\s+(?:[^\n]*?,\s*)?(\d+) passed`)
	pytestResult = regexp.MustCompile(`(?m)^=+[^\n]*?\b(\d+) passed`)
)

// PassedCount reads how many tests a suite run reported as passed: Go `-v`
// top-level `--- PASS:` lines, a vitest/jest `Tests` summary, a pytest result
// line. ok is false when the output carries no count at all — `go test`
// without `-v` prints none, and then nothing can be compared.
func PassedCount(out string) (n int, ok bool) {
	if m := goPassLine.FindAllStringIndex(out, -1); len(m) > 0 {
		return len(m), true
	}
	if m := jsTestsLine.FindAllStringSubmatch(out, -1); len(m) > 0 {
		n, _ := strconv.Atoi(m[len(m)-1][1])
		return n, true
	}
	if m := pytestResult.FindAllStringSubmatch(out, -1); len(m) > 0 {
		n, _ := strconv.Atoi(m[len(m)-1][1])
		return n, true
	}
	return 0, false
}

// writtenTests counts the test functions the red commit added to s's files.
func writtenTests(s compiledHollow, redPatch patchFiles) int {
	n := 0
	for _, f := range redPatch.order {
		if !s.suite.Matches(f) {
			continue
		}
		for _, l := range redPatch.added[f] {
			if _, hit := s.testFunc.match(l.text); hit {
				n++
			}
		}
	}
	return n
}
