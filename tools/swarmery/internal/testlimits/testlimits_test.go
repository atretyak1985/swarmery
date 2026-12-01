package testlimits

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join("testdata", name)
}

// brief renders findings as "file:line runner kind" for compact comparisons.
func brief(fs []Finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s:%d %s %s", f.File, f.Line, f.Runner, f.Kind))
	}
	return out
}

func scanBrief(t *testing.T, dir string) []string {
	t.Helper()
	got, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan(%s): %v", dir, err)
	}
	for _, f := range got {
		if f.Message == "" || f.Suggest == "" || f.Severity == "" {
			t.Errorf("finding %+v lacks message/suggest/severity", f)
		}
	}
	return brief(got)
}

func eq(t *testing.T, name string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n got  %q\n want %q", name, got, want)
	}
}

func TestRules(t *testing.T) {
	cases := []struct {
		dir  string
		want []string
	}{
		// script rule: unlimited jest, playwright, vitest; limited variants and
		// non-runner scripts are silent.
		{"scripts", []string{
			"package.json:4 jest script",
			"package.json:7 playwright script",
			"package.json:9 vitest script",
		}},
		// a config with a literal limit covers the package's scripts.
		{"script-covered", nil},
		{"jest-config-js", []string{"jest.config.js:2 jest config"}},
		{"jest-config-json", []string{"jest.config.json:1 jest config"}},
		// a commented-out limit is not a limit.
		{"jest-commented", []string{"jest.config.ts:3 jest config"}},
		{"pkg-jest", []string{"package.json:3 jest config"}},
		{"vitest-config", []string{"vitest.config.ts:4 vitest config"}},
		{"vite-no-test", nil},
		{"vite-limited", nil},
		{"playwright-config", []string{"playwright.config.ts:3 playwright config"}},
		{"playwright-limited", nil},
		{"turbo", []string{"turbo.json:1 turbo orchestrator"}},
		{"turbo-limited", nil},
		{"nx", []string{"nx.json:1 nx orchestrator"}},
		{"nx-limited", nil},
		{"nx-runner-limited", nil},
	}
	for _, c := range cases {
		t.Run(c.dir, func(t *testing.T) {
			got := scanBrief(t, fixture(t, c.dir))
			if c.want == nil {
				c.want = []string{}
			}
			eq(t, c.dir, got, c.want)
		})
	}
}

func TestTurboIsInfo(t *testing.T) {
	got, err := Scan(fixture(t, "turbo"))
	if err != nil || len(got) != 1 {
		t.Fatalf("Scan = %v, %v", got, err)
	}
	if got[0].Severity != SeverityInfo || !strings.Contains(got[0].Message, "10") {
		t.Errorf("turbo finding = %+v, want info severity naming the default of 10", got[0])
	}
}

// The whole testdata tree in one scan: paths are relative and slash-joined,
// findings are sorted, and the go rule is reported as skipped in the notes.
func TestScanReportWholeTree(t *testing.T) {
	rep, err := ScanReport("testdata")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) != 11 {
		t.Errorf("findings = %d, want 11:\n%s", len(rep.Findings), strings.Join(brief(rep.Findings), "\n"))
	}
	if !sort.SliceIsSorted(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		return a.File < b.File || (a.File == b.File && a.Line < b.Line)
	}) {
		t.Error("findings not sorted by file:line")
	}
	if rep.Findings[0].File != "jest-commented/jest.config.ts" {
		t.Errorf("first finding file = %q, want a slash path relative to root", rep.Findings[0].File)
	}
	if rep.Truncated || rep.FilesScanned < 16 {
		t.Errorf("filesScanned=%d truncated=%v", rep.FilesScanned, rep.Truncated)
	}
	joined := strings.Join(rep.Notes, "\n")
	if !strings.Contains(joined, "go test") || !strings.Contains(joined, "not checked") {
		t.Errorf("notes = %q, want the go rule reported as skipped", rep.Notes)
	}
}

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const bareJest = "module.exports = {};\n"

func TestSkipDirs(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"node_modules/x", ".git", "dist", "build", ".turbo", "vendor/y", "pkg/testdata/case", ".claude/worktrees/wt", "apps/a/.claude/worktrees/wt"} {
		write(t, filepath.Join(root, d, "jest.config.js"), bareJest)
	}
	write(t, filepath.Join(root, "apps/a/jest.config.js"), bareJest)
	got := scanBrief(t, root)
	eq(t, "skip dirs", got, []string{"apps/a/jest.config.js:1 jest config"})
}

func TestSymlinksNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	write(t, filepath.Join(outside, "pkg", "jest.config.js"), bareJest)
	write(t, filepath.Join(outside, "jest.config.js"), bareJest)
	// a symlinked directory (the worktree node_modules pattern) and a symlinked file
	if err := os.Symlink(filepath.Join(outside, "pkg"), filepath.Join(root, "linked")); err != nil {
		t.Skip("symlinks unsupported:", err)
	}
	if err := os.Symlink(filepath.Join(outside, "jest.config.js"), filepath.Join(root, "jest.config.js")); err != nil {
		t.Fatal(err)
	}
	rep, err := ScanReport(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) != 0 || rep.FilesScanned != 0 {
		t.Errorf("findings=%v filesScanned=%d, want nothing read through symlinks", brief(rep.Findings), rep.FilesScanned)
	}

	// A symlinked ROOT is resolved (the operator named it), its contents scanned.
	link := filepath.Join(t.TempDir(), "rootlink")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if got := scanBrief(t, link); len(got) != 2 {
		t.Errorf("scan through a symlinked root = %v, want 2 findings", got)
	}
}

func TestFileCap(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < MaxFiles+5; i++ {
		write(t, filepath.Join(root, fmt.Sprintf("d%02d", i%50), fmt.Sprintf("f%05d.txt", i)), "x")
	}
	rep, err := ScanReport(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Truncated || rep.FilesScanned != MaxFiles {
		t.Errorf("filesScanned=%d truncated=%v, want %d and true", rep.FilesScanned, rep.Truncated, MaxFiles)
	}
}

func TestUnreadableRoot(t *testing.T) {
	if _, err := Scan(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("Scan(missing) = nil error")
	}
	f := filepath.Join(t.TempDir(), "file")
	write(t, f, "x")
	if _, err := Scan(f); err == nil {
		t.Error("Scan(file) = nil error, want not-a-directory")
	}
}

func TestMalformedFilesAreSkipped(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "package.json"), "{not json")
	write(t, filepath.Join(root, "nx.json"), "{not json")
	write(t, filepath.Join(root, "jest.config.json"), "[1]")
	write(t, filepath.Join(root, "big", "jest.config.js"), strings.Repeat("x", maxFileBytes+1))
	eq(t, "malformed", scanBrief(t, root), []string{})
}

func TestSplitCommand(t *testing.T) {
	cases := map[string][]segment{
		"jest":             {{runner: "jest"}},
		"jest --runInBand": {{runner: "jest", limited: true}},
		"node node_modules/jest/bin/jest.js -w=2":        {{runner: "jest", limited: true}},
		"pnpm vitest --poolOptions.threads.maxThreads=2": {{runner: "vitest", limited: true}},
		"playwright test -j 2":                           {{runner: "playwright", limited: true}},
		"playwright install":                             nil,
		"tsc && jest | tee out":                          {{runner: "jest"}},
		"turbo run test --concurrency 2":                 {{runner: "turbo", limited: true}},
		"echo hi; npm run build":                         nil,
	}
	for cmd, want := range cases {
		got := splitCommand(cmd)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("splitCommand(%q) = %v, want %v", cmd, got, want)
		}
	}
}

func hashTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		key := p + "|" + info.Mode().String() + "|" + info.ModTime().String()
		if d.IsDir() {
			out[key] = "dir"
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		out[key] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Read-only proof: every fixture file hashes the same before and after a scan,
// and no file appears or disappears.
func TestScanIsReadOnly(t *testing.T) {
	before := hashTree(t, "testdata")
	if _, err := Scan("testdata"); err != nil {
		t.Fatal(err)
	}
	after := hashTree(t, "testdata")
	if len(before) != len(after) {
		t.Fatalf("file count %d → %d", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed: %s → %s", k, v, after[k])
		}
	}
}
