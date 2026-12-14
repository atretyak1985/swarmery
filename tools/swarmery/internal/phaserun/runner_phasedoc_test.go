package phaserun

// Phase 2 — phase-guard reads only the run's own doc. The runner's half of the
// contract: RunSpec.PhaseDocRel (the worktree-relative path
// worktree.LendPlanDoc returned for THIS run's own doc) must reach the
// spawned claude process as SWARMERY_PHASE_DOC, so
// plugins/core/hooks/phase-guard.sh can tell this run's own lent doc from a
// foreign one a checkpoint commit left tracked in the same .swarmery/plan/
// directory.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClaudeRunner_Start_PhaseDocReachesChildEnv(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "env.txt")
	script := filepath.Join(t.TempDir(), "fakeclaude-phasedoc.sh")
	body := "#!/bin/sh\nprintf '%s' \"${SWARMERY_PHASE_DOC-ABSENT}\" > \"" + outFile + "\"\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SWARMERY_CLAUDE_BIN", script)

	r := ClaudeRunner{Timeout: 30 * time.Second}
	spec := RunSpec{
		Prompt: "p", SessionUUID: "u-phasedoc", Cwd: t.TempDir(),
		PhaseDocRel: ".swarmery/plan/phase-2-guard-own-doc.md",
	}
	if _, err := r.Start(context.Background(), spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	b, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(b)); got != ".swarmery/plan/phase-2-guard-own-doc.md" {
		t.Errorf("child saw SWARMERY_PHASE_DOC=%q, want the lent rel path", got)
	}
}

// An empty PhaseDocRel — a RunSpec built before this field existed, or any
// spec that never sets it — must omit the variable entirely rather than plant
// SWARMERY_PHASE_DOC="", so a spawn with nothing to say leaves the hook's own
// "unset" fallback (every untracked doc) exactly as it always was.
func TestClaudeRunner_Start_NoPhaseDocOmitsEnvVar(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "env.txt")
	script := filepath.Join(t.TempDir(), "fakeclaude-nophasedoc.sh")
	body := "#!/bin/sh\nif [ -z \"${SWARMERY_PHASE_DOC+x}\" ]; then printf 'UNSET' > \"" + outFile + "\"; " +
		"else printf 'SET:%s' \"$SWARMERY_PHASE_DOC\" > \"" + outFile + "\"; fi\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SWARMERY_CLAUDE_BIN", script)
	os.Unsetenv("SWARMERY_PHASE_DOC")

	r := ClaudeRunner{Timeout: 30 * time.Second}
	if _, err := r.Start(context.Background(), RunSpec{Prompt: "p", SessionUUID: "u-nodoc", Cwd: t.TempDir()}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	b, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != "UNSET" {
		t.Errorf("child env SWARMERY_PHASE_DOC = %q, want UNSET (omitted)", got)
	}
}
