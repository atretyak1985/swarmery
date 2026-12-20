package phaserun

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agentsDir is plugins/core/agents, reached from this package
// (tools/swarmery/internal/phaserun) four levels up. The module is only built
// and tested inside the repository (CI checks out the whole tree), so a
// missing tree fails: a contract check that quietly stops running would let
// the agent files and their Go copies drift apart unnoticed.
func agentsDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "..", "plugins", "core", "agents")
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("plugins/core/agents not present at %s: %v", dir, err)
	}
	return dir
}

// mdSection extracts the text between the exact heading line start and the
// next exact heading line stop (both exclusive), or to EOF when stop is "".
// A missing start heading fails loudly rather than hashing an empty string:
// the file's shape changed by more than a word, which the next person needs
// to see directly, not through a hash that silently stopped covering anything.
func mdSection(t *testing.T, content, file, start, stop string) string {
	t.Helper()
	lines := strings.Split(content, "\n")
	startIdx, stopIdx := -1, -1
	for i, line := range lines {
		if startIdx == -1 && line == start {
			startIdx = i + 1
			continue
		}
		if startIdx != -1 && stop != "" && line == stop {
			stopIdx = i
			break
		}
	}
	if startIdx == -1 {
		t.Fatalf("%s: heading %q not found — the file's shape changed", file, start)
	}
	if stopIdx == -1 {
		stopIdx = len(lines)
	}
	return strings.TrimSpace(strings.Join(lines[startIdx:stopIdx], "\n"))
}

func sectionHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// agentContractSection pins one slice of an agent markdown file that a Go
// constant in this daemon restates for a headless run. goLocation is printed
// on drift: where the restatement lives and needs updating alongside the
// recorded hash below.
type agentContractSection struct {
	file       string // under agentsDir
	section    string
	start      string
	stop       string // "" reads to EOF
	wantHash   string
	goLocation string
}

// driftMessage is the actionable failure TestAgentContractDrift reports on a
// mismatch: which file, which section, and what to do about it.
func driftMessage(sec agentContractSection, gotHash string) string {
	return fmt.Sprintf(
		"plugins/core/agents/%s section %q drifted (hash %s, want %s): "+
			"update the restated contract in %s and then the recorded hash in agentcontract_test.go",
		sec.file, sec.section, gotHash, sec.wantHash, sec.goLocation)
}

// agentContractSections pins the sections the daemon's role contracts restate
// (phase-1-contract-drift-check's Goal): code-reviewer's Role/Output/Bounds
// restated by reviewerRole in review.go, implementation-agent's Leaf mode
// (the leaf-executor contract — its Forecast paragraph is restated near-
// verbatim by promptTemplate's FORECAST bullet in prompt.go) and
// verification-agent's Output (the verdict contract restated by
// internal/verify/prompt.go's promptTemplate). A mismatch means the .md
// changed since these hashes were last recorded: review whether the
// restatement still matches, update it if not, then recompute and paste the
// new hash here.
var agentContractSections = []agentContractSection{
	{
		file: "code-reviewer.md", section: "Role",
		start: "# Role", stop: "# Output",
		wantHash:   "006d280a133c23952fb48043ba367966499e7ca1db887ee63f80dc549b1be491",
		goLocation: "internal/phaserun/review.go (reviewerRole)",
	},
	{
		file: "code-reviewer.md", section: "Output",
		start: "# Output", stop: "# Bounds",
		wantHash:   "68165dbecaf5e27c395cf6c8200c308d26937f5cf78de91671fba40cef71ef8d",
		goLocation: "internal/phaserun/review.go (reviewerRole)",
	},
	{
		file: "code-reviewer.md", section: "Bounds",
		start: "# Bounds", stop: "# How to use",
		wantHash:   "74f48b502bfc68d48e13e6438060fe92211c1b6cf713f9d4210627d555be6178",
		goLocation: "internal/phaserun/review.go (reviewerRole)",
	},
	{
		file: "implementation-agent.md", section: "Leaf mode",
		start: "# Leaf mode", stop: "# Plan-execution mode",
		wantHash:   "3e8fbabba616b66643b4a59564c544a11b6eb150865b1aba2ce639ac2fc08ccd",
		goLocation: "internal/phaserun/prompt.go (promptTemplate's FORECAST bullet)",
	},
	{
		file: "verification-agent.md", section: "Output",
		start: "# Output", stop: "# How to use",
		wantHash:   "b758228c6fc2a32c2a6d90f214e932c08d23c8eed41888737bb281cb5cdd0643",
		goLocation: "internal/verify/prompt.go (promptTemplate)",
	},
}

func TestAgentContractDrift(t *testing.T) {
	dir := agentsDir(t)
	for _, sec := range agentContractSections {
		sec := sec
		t.Run(sec.file+"/"+sec.section, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, sec.file))
			if err != nil {
				t.Fatalf("reading %s: %v", sec.file, err)
			}
			got := sectionHash(mdSection(t, string(raw), sec.file, sec.start, sec.stop))
			if got != sec.wantHash {
				t.Error(driftMessage(sec, got))
			}
		})
	}
}

// TestAgentContractDriftDetectsOneWordEdit proves the check is sensitive to a
// single-word edit, and that the failure it would produce names the file and
// section (acceptance criterion 2) — without actually mutating the committed
// agent file.
func TestAgentContractDriftDetectsOneWordEdit(t *testing.T) {
	dir := agentsDir(t)
	raw, err := os.ReadFile(filepath.Join(dir, "code-reviewer.md"))
	if err != nil {
		t.Fatalf("reading code-reviewer.md: %v", err)
	}
	var sec agentContractSection
	for _, s := range agentContractSections {
		if s.file == "code-reviewer.md" && s.section == "Output" {
			sec = s
		}
	}
	section := mdSection(t, string(raw), sec.file, sec.start, sec.stop)
	if sectionHash(section) != sec.wantHash {
		t.Fatalf("pinned hash is already stale for the unedited section; fix TestAgentContractDrift first")
	}

	const word = "Findings"
	edited := strings.Replace(section, word, word+"Edited", 1)
	if edited == section {
		t.Fatalf("test fixture stale: %q no longer appears in the Output section", word)
	}

	gotHash := sectionHash(edited)
	if gotHash == sec.wantHash {
		t.Fatalf("hash did not change after a one-word edit")
	}
	msg := driftMessage(sec, gotHash)
	if !strings.Contains(msg, sec.file) {
		t.Errorf("drift message %q does not name the file %q", msg, sec.file)
	}
	if !strings.Contains(msg, sec.section) {
		t.Errorf("drift message %q does not name the section %q", msg, sec.section)
	}
}
