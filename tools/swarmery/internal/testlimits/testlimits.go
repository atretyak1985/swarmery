// Package testlimits reads a project's test settings and scripts and lists
// every place where a test runner (jest, vitest, playwright) or a monorepo
// orchestrator (turbo, nx) runs without a worker limit, so the operator can fix
// the project itself instead of the control plane throttling it from outside.
//
// The scan is read-only by construction: it opens files with os.ReadFile and
// nothing else. It follows no symlinks (worktrees symlink node_modules), skips
// dependency/build directories and stops after MaxFiles files.
//
// JavaScript/TypeScript configs are matched line by line with regular
// expressions, not evaluated, so a limit set through a variable or an import
// is invisible: such findings say "no literal limit found" on purpose.
package testlimits

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// MaxFiles caps how many files one scan visits.
const MaxFiles = 5000

// maxFileBytes is the largest config file the scan reads; anything bigger is
// not a hand-written config.
const maxFileBytes = 1 << 20

// Kinds of finding.
const (
	KindScript       = "script"
	KindConfig       = "config"
	KindOrchestrator = "orchestrator"
)

// Severities.
const (
	SeverityWarn = "warn"
	SeverityInfo = "info"
)

// GoSkippedNote is printed in every report footer: the `go test ./...` rule is
// deliberately not checked (see the package README in the plan, D-15).
const GoSkippedNote = "go: `go test ./...` without -p is not checked — the plan's runner evidence did not establish go as showing the one-worker-per-core pattern"

// LiteralNote explains the regex limitation of the JS/TS config rules.
const LiteralNote = "JS/TS configs are read as text: a limit set through a variable or an import is not seen, so \"no literal limit found\" may be a false positive"

// Finding is one unlimited runner configuration.
type Finding struct {
	File     string `json:"file"` // slash path relative to the scanned root
	Line     int    `json:"line"` // 1-based
	Runner   string `json:"runner"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Suggest  string `json:"suggest"`
}

// Report is a full scan result.
type Report struct {
	Root         string    `json:"root"`
	Findings     []Finding `json:"findings"`
	FilesScanned int       `json:"filesScanned"`
	Truncated    bool      `json:"truncated"`
	Notes        []string  `json:"notes"`
}

// skipDirs are never descended into, matched by base name.
var skipDirs = map[string]bool{
	"node_modules": true,
	".git":         true,
	"dist":         true,
	"build":        true,
	".turbo":       true,
	"vendor":       true,
	// Go's fixture convention: configs there are test inputs, not the
	// project's own settings (this package's own testdata would otherwise
	// show up when the repo scans itself).
	"testdata": true,
}

// Scan walks root and returns every finding, sorted by file and line.
func Scan(root string) ([]Finding, error) {
	r, err := ScanReport(root)
	if err != nil {
		return nil, err
	}
	return r.Findings, nil
}

// dirFiles collects the files of interest found in one directory.
type dirFiles struct {
	packageJSON string
	jest        []string
	vitest      []string // vitest.config.* and vite.config.*
	playwright  []string
	turbo       string
	nx          string
}

// ScanReport walks root and returns the findings plus scan metadata. It fails
// only when root itself cannot be read.
func ScanReport(root string) (Report, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Report{}, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Report{}, err
	}
	fi, err := os.Stat(resolved)
	if err != nil {
		return Report{}, err
	}
	if !fi.IsDir() {
		return Report{}, errors.New(root + " is not a directory")
	}
	if _, err := os.ReadDir(resolved); err != nil {
		return Report{}, err
	}

	rep := Report{Root: resolved, Findings: []Finding{}, Notes: []string{GoSkippedNote, LiteralNote}}
	dirs := map[string]*dirFiles{}
	get := func(dir string) *dirFiles {
		d := dirs[dir]
		if d == nil {
			d = &dirFiles{}
			dirs[dir] = d
		}
		return d
	}

	walkErr := filepath.WalkDir(resolved, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == resolved {
				return err
			}
			// An unreadable subtree is skipped, not fatal: this is a report.
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(resolved, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if p == resolved {
				return nil
			}
			if skipDirs[d.Name()] || rel == ".claude/worktrees" || strings.HasSuffix(rel, "/.claude/worktrees") {
				return fs.SkipDir
			}
			return nil
		}
		// WalkDir never descends into a symlinked directory; a symlinked file
		// is skipped too so nothing outside the tree is ever read.
		if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		if rep.FilesScanned >= MaxFiles {
			rep.Truncated = true
			return fs.SkipAll
		}
		rep.FilesScanned++

		dir, name := path.Split(rel)
		dir = strings.TrimSuffix(dir, "/")
		switch {
		case name == "package.json":
			get(dir).packageJSON = rel
		case configName(name, "jest.config", true):
			get(dir).jest = append(get(dir).jest, rel)
		case configName(name, "vitest.config", false), configName(name, "vite.config", false):
			get(dir).vitest = append(get(dir).vitest, rel)
		case configName(name, "playwright.config", false):
			get(dir).playwright = append(get(dir).playwright, rel)
		case name == "turbo.json":
			get(dir).turbo = rel
		case name == "nx.json":
			get(dir).nx = rel
		}
		return nil
	})
	if walkErr != nil {
		return Report{}, walkErr
	}

	keys := make([]string, 0, len(dirs))
	for k := range dirs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rep.Findings = append(rep.Findings, scanDir(resolved, dirs[k])...)
	}
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	return rep, nil
}

var jsExts = []string{".js", ".cjs", ".mjs", ".ts", ".cts", ".mts"}

// configName reports whether name is <stem><js/ts ext> (or .json when allowed).
func configName(name, stem string, allowJSON bool) bool {
	if !strings.HasPrefix(name, stem+".") {
		return false
	}
	ext := name[len(stem):]
	if allowJSON && ext == ".json" {
		return true
	}
	for _, e := range jsExts {
		if ext == e {
			return true
		}
	}
	return false
}

func readFile(root, rel string) (string, bool) {
	p := filepath.Join(root, filepath.FromSlash(rel))
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxFileBytes {
		return "", false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// scanDir applies every rule to one directory's files.
func scanDir(root string, d *dirFiles) []Finding {
	var out []Finding

	// Config status per runner: limited=true means a literal limit exists in
	// some config of this directory, so scripts here are already covered.
	limited := map[string]bool{}

	var pkg packageJSON
	var pkgText string
	hasPkg := false
	if d.packageJSON != "" {
		if txt, ok := readFile(root, d.packageJSON); ok {
			if err := json.Unmarshal([]byte(txt), &pkg); err == nil {
				pkgText, hasPkg = txt, true
			}
		}
	}

	// jest configs.
	for _, rel := range d.jest {
		txt, ok := readFile(root, rel)
		if !ok {
			continue
		}
		var has bool
		if strings.HasSuffix(rel, ".json") {
			var m map[string]json.RawMessage
			if json.Unmarshal([]byte(txt), &m) != nil {
				continue
			}
			_, has = m["maxWorkers"]
		} else {
			has = matchCode(txt, reJestLimit)
		}
		if has {
			limited["jest"] = true
			continue
		}
		out = append(out, Finding{
			File: rel, Line: configLine(txt), Runner: "jest", Kind: KindConfig, Severity: SeverityWarn,
			Message: "jest config: no literal maxWorkers found — jest starts one worker per core minus one",
			Suggest: "maxWorkers: '50%'",
		})
	}
	if hasPkg && len(pkg.Jest) > 0 && string(pkg.Jest) != "null" {
		var m map[string]json.RawMessage
		if json.Unmarshal(pkg.Jest, &m) == nil {
			if _, ok := m["maxWorkers"]; ok {
				limited["jest"] = true
			} else {
				out = append(out, Finding{
					File: d.packageJSON, Line: keyLine(pkgText, "jest", 0), Runner: "jest", Kind: KindConfig, Severity: SeverityWarn,
					Message: `package.json "jest" block has no maxWorkers — jest starts one worker per core minus one`,
					Suggest: `"maxWorkers": "50%"`,
				})
			}
		}
	}

	// vitest / vite configs.
	for _, rel := range d.vitest {
		txt, ok := readFile(root, rel)
		if !ok {
			continue
		}
		isVite := strings.HasPrefix(path.Base(rel), "vite.config")
		testLine := lineOfCode(txt, reTestBlock)
		if isVite && testLine == 0 {
			continue // a vite config without a test block is not a test config
		}
		if matchCode(txt, reVitestLimit) {
			limited["vitest"] = true
			continue
		}
		line := testLine
		if line == 0 {
			line = configLine(txt)
		}
		out = append(out, Finding{
			File: rel, Line: line, Runner: "vitest", Kind: KindConfig, Severity: SeverityWarn,
			Message: "vitest test config: no literal maxWorkers/poolOptions limit or fileParallelism: false found — vitest runs one worker per core",
			Suggest: "test: { maxWorkers: '50%' }",
		})
	}

	// playwright configs.
	for _, rel := range d.playwright {
		txt, ok := readFile(root, rel)
		if !ok {
			continue
		}
		if matchCode(txt, rePlaywrightLimit) {
			limited["playwright"] = true
			continue
		}
		out = append(out, Finding{
			File: rel, Line: configLine(txt), Runner: "playwright", Kind: KindConfig, Severity: SeverityWarn,
			Message: "playwright config: no literal workers found — playwright runs half the cores in parallel",
			Suggest: "workers: process.env.CI ? 2 : '50%'",
		})
	}

	// package.json scripts.
	turboConcurrency := false
	if hasPkg {
		names := make([]string, 0, len(pkg.Scripts))
		for n := range pkg.Scripts {
			names = append(names, n)
		}
		sort.Strings(names)
		scriptsAt := strings.Index(pkgText, `"scripts"`)
		for _, name := range names {
			cmd, ok := pkg.Scripts[name].(string)
			if !ok {
				continue
			}
			for _, seg := range splitCommand(cmd) {
				if seg.runner == "turbo" {
					if seg.limited {
						turboConcurrency = true
					}
					continue
				}
				if seg.runner == "" || seg.limited || limited[seg.runner] {
					continue
				}
				out = append(out, Finding{
					File: d.packageJSON, Line: keyLine(pkgText, name, scriptsAt), Runner: seg.runner, Kind: KindScript, Severity: SeverityWarn,
					Message: "script \"" + name + "\" runs " + seg.runner + " without a worker limit flag and no limit in this package's " + seg.runner + " config",
					Suggest: scriptSuggest[seg.runner],
				})
			}
		}
	}

	// turbo.json — informational: concurrency defaults to 10.
	if d.turbo != "" && !turboConcurrency {
		if _, ok := readFile(root, d.turbo); ok {
			out = append(out, Finding{
				File: d.turbo, Line: 1, Runner: "turbo", Kind: KindOrchestrator, Severity: SeverityInfo,
				Message: "turbo runs up to 10 tasks at once by default and no script here passes --concurrency; each task may start its own test workers",
				Suggest: "turbo run test --concurrency=2",
			})
		}
	}

	// nx.json without parallel.
	if d.nx != "" {
		if txt, ok := readFile(root, d.nx); ok {
			var m map[string]any
			if json.Unmarshal([]byte(txt), &m) == nil && !nxHasParallel(m) {
				out = append(out, Finding{
					File: d.nx, Line: 1, Runner: "nx", Kind: KindOrchestrator, Severity: SeverityWarn,
					Message: "nx.json sets no parallel — nx runs 3 tasks at once by default, each may start its own test workers",
					Suggest: `"parallel": 2`,
				})
			}
		}
	}
	return out
}

type packageJSON struct {
	Scripts map[string]any  `json:"scripts"`
	Jest    json.RawMessage `json:"jest"`
}

func nxHasParallel(m map[string]any) bool {
	if _, ok := m["parallel"]; ok {
		return true
	}
	runners, _ := m["tasksRunnerOptions"].(map[string]any)
	for _, r := range runners {
		rm, _ := r.(map[string]any)
		opts, _ := rm["options"].(map[string]any)
		if _, ok := opts["parallel"]; ok {
			return true
		}
	}
	return false
}

var scriptSuggest = map[string]string{
	"jest":       "--maxWorkers=2",
	"vitest":     "--maxWorkers=2",
	"playwright": "--workers=2",
}

var (
	reJestLimit       = regexp.MustCompile(`\bmaxWorkers\s*:`)
	reVitestLimit     = regexp.MustCompile(`\b(maxWorkers|maxThreads|maxForks)\s*:|\bfileParallelism\s*:\s*false\b|\b(singleThread|singleFork)\s*:\s*true\b`)
	rePlaywrightLimit = regexp.MustCompile(`\bworkers\s*:`)
	reTestBlock       = regexp.MustCompile(`\btest\s*:\s*\{`)
	reConfigStart     = regexp.MustCompile(`\bmodule\.exports\b|\bexport\s+default\b|\bdefineConfig\s*\(`)
)

// codeLines yields the lines of a JS/TS file that are not obviously comments.
func codeLines(txt string) []string {
	lines := strings.Split(txt, "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "//") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*") {
			lines[i] = ""
		}
	}
	return lines
}

func matchCode(txt string, re *regexp.Regexp) bool { return lineOfCode(txt, re) > 0 }

// lineOfCode returns the 1-based line of the first non-comment match, or 0.
func lineOfCode(txt string, re *regexp.Regexp) int {
	for i, l := range codeLines(txt) {
		if re.MatchString(l) {
			return i + 1
		}
	}
	return 0
}

// configLine points a config finding at the exported object, else line 1.
func configLine(txt string) int {
	if n := lineOfCode(txt, reConfigStart); n > 0 {
		return n
	}
	return 1
}

// keyLine returns the line of the first `"key":` at or after byte offset from.
func keyLine(txt, key string, from int) int {
	if from < 0 {
		from = 0
	}
	re := regexp.MustCompile(`"` + regexp.QuoteMeta(key) + `"\s*:`)
	loc := re.FindStringIndex(txt[from:])
	if loc == nil {
		return 1
	}
	return strings.Count(txt[:from+loc[0]], "\n") + 1
}

// segment is one command of a script line (split on && || ; |).
type segment struct {
	runner  string // jest | vitest | playwright | turbo | ""
	limited bool
}

var reSplit = regexp.MustCompile(`&&|\|\||;|\|`)

// limitFlags are the worker-limit flags of the three runners (runner-knobs).
var limitFlags = []string{"--maxWorkers", "-w", "--runInBand", "-i", "--no-file-parallelism", "--workers", "-j",
	"--poolOptions", "--pool.threads.maxThreads", "--pool.forks.maxForks", "--fileParallelism=false"}

func isLimitFlag(tok string) bool {
	for _, f := range limitFlags {
		if tok == f || strings.HasPrefix(tok, f+"=") || strings.HasPrefix(tok, f+".") {
			return true
		}
	}
	return false
}

func splitCommand(cmd string) []segment {
	var out []segment
	for _, part := range reSplit.Split(cmd, -1) {
		toks := strings.Fields(part)
		for i := range toks {
			toks[i] = strings.Trim(toks[i], `"'`)
		}
		seg := segment{}
		at := -1
		for i, t := range toks {
			base := path.Base(t)
			switch {
			case base == "jest" || base == "jest.js":
				seg.runner = "jest"
			case base == "vitest" || base == "vitest.mjs":
				seg.runner = "vitest"
			case base == "playwright" && nextArg(toks, i) == "test":
				seg.runner = "playwright"
			case base == "turbo":
				seg.runner = "turbo"
			}
			if seg.runner != "" {
				at = i
				break
			}
		}
		if seg.runner == "" {
			continue
		}
		for _, t := range toks[at+1:] {
			if seg.runner == "turbo" {
				if t == "--concurrency" || strings.HasPrefix(t, "--concurrency=") {
					seg.limited = true
				}
			} else if isLimitFlag(t) {
				seg.limited = true
			}
		}
		out = append(out, seg)
	}
	return out
}

// nextArg returns the first non-flag token after i.
func nextArg(toks []string, i int) string {
	for _, t := range toks[i+1:] {
		if !strings.HasPrefix(t, "-") {
			return t
		}
	}
	return ""
}
