package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/testlimits"
)

var testLimitsFixture = filepath.Join("..", "..", "internal", "testlimits", "testdata", "scripts")

func TestCheckTestLimitsTable(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := cmdCheck([]string{"test-limits", "--project", testLimitsFixture}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	s := out.String()
	for _, want := range []string{
		"LOCATION", "RUNNER", "SUGGEST",
		"package.json:4", "jest", "--maxWorkers=2",
		"package.json:7", "playwright", "--workers=2",
		"package.json:9", "vitest",
		"3 finding(s)",
		"note: go:",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("table lacks %q:\n%s", want, s)
		}
	}
}

func TestCheckTestLimitsJSON(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := cmdCheck([]string{"test-limits", "--json", "--project", testLimitsFixture}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	var rep testlimits.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("--json does not parse: %v\n%s", err, out.String())
	}
	if len(rep.Findings) != 3 || rep.Findings[0].File != "package.json" || rep.Findings[0].Line != 4 {
		t.Errorf("findings = %+v", rep.Findings)
	}
}

func TestCheckTestLimitsClean(t *testing.T) {
	var out, errOut bytes.Buffer
	dir := filepath.Join("..", "..", "internal", "testlimits", "testdata", "nx-limited")
	if code := cmdCheck([]string{"test-limits", "--project", dir}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out.String(), "OK — no unlimited") {
		t.Errorf("clean output = %q", out.String())
	}
}

func TestCheckUsageAndUnreadableRoot(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"nope"},
		{"test-limits", "extra"},
		{"test-limits", "--bogus"},
		{"test-limits", "--project", filepath.Join(t.TempDir(), "missing")},
	} {
		var out, errOut bytes.Buffer
		if code := cmdCheck(args, &out, &errOut); code != 2 {
			t.Errorf("cmdCheck(%q) = %d, want 2", args, code)
		}
	}
}
