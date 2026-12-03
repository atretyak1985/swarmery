package claudeflags

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// wantPoolDenyRules pins the three resource-pool rules. The same three strings
// are hard-coded in scripts/live-check-pool-deny.sh, which proves the Claude CLI
// applies them; change one place and this test, then the other.
var wantPoolDenyRules = []string{
	"Bash(swarmery api*resource-pool*)",
	"Bash(*/swarmery api*resource-pool*)",
	"Bash(command swarmery api*resource-pool*)",
}

func TestPoolDenyRules_Pinned(t *testing.T) {
	if got := poolDenyRules(); !slices.Equal(got, wantPoolDenyRules) {
		t.Fatalf("poolDenyRules() = %q, want %q", got, wantPoolDenyRules)
	}
}

// The live-check script carries the same strings (it cannot import Go).
func TestPoolDenyRules_MatchLiveCheckScript(t *testing.T) {
	src := readModuleFile(t, "scripts/live-check-pool-deny.sh")
	for _, r := range wantPoolDenyRules {
		if !strings.Contains(src, r) {
			t.Errorf("scripts/live-check-pool-deny.sh does not carry the rule %q", r)
		}
	}
}

// readModuleFile reads rel from the tools/swarmery module root (this package
// sits two levels below it).
func readModuleFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func containsAll(t *testing.T, name string, list []string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !slices.Contains(list, w) {
			t.Errorf("%s lacks %q (list: %q)", name, w, list)
		}
	}
}

func routineRules(t *testing.T) []string {
	t.Helper()
	args := RoutineDenyArgs()
	if len(args) != 2 || args[0] != "--disallowedTools" {
		t.Fatalf("RoutineDenyArgs() = %q, want the --disallowedTools pair", args)
	}
	return strings.Split(args[1], ",")
}

func TestPoolDenyRules_InEveryDenyList(t *testing.T) {
	t.Setenv(AgentDenyEnv, "")
	containsAll(t, "OrchestratorDenyRules(7777)", OrchestratorDenyRules(7777), wantPoolDenyRules...)
	containsAll(t, "AgentDenyRules(7777)", AgentDenyRules(7777), append([]string{"Bash(swarmery api*)"}, wantPoolDenyRules...)...)
	containsAll(t, "RoutineDenyArgs()", routineRules(t), wantPoolDenyRules...)
	// The args forms carry them too: that is what reaches the CLI.
	containsAll(t, "OrchestratorDenyArgs(7777)", strings.Split(OrchestratorDenyArgs(7777)[1], ","), wantPoolDenyRules...)
	containsAll(t, "AgentDenyArgs(7777)", strings.Split(AgentDenyArgs(7777)[1], ","), wantPoolDenyRules...)
	// The orchestrator keeps `swarmery api` itself: the pool rules narrow it,
	// they do not widen into a whole-client deny.
	if slices.Contains(OrchestratorDenyRules(7777), "Bash(swarmery api*)") {
		t.Error("OrchestratorDenyRules denies the whole `swarmery api` client")
	}
}

func TestPoolDenyRules_OptOutDropsEveryList(t *testing.T) {
	t.Setenv(AgentDenyEnv, "off")
	for name, got := range map[string][]string{
		"AgentDenyArgs":        AgentDenyArgs(7777),
		"OrchestratorDenyArgs": OrchestratorDenyArgs(7777),
		"RoutineDenyArgs":      RoutineDenyArgs(),
	} {
		if got != nil {
			t.Errorf("%s with %s=off = %q, want nil", name, AgentDenyEnv, got)
		}
	}
}

func TestPoolDenyRules_RemoteWriteDenyNotMutated(t *testing.T) {
	t.Setenv(AgentDenyEnv, "")
	before := slices.Clone(remoteWriteDeny)
	_ = RoutineDenyArgs()
	_ = RoutineDenyArgs()
	if !slices.Equal(remoteWriteDeny, before) {
		t.Fatalf("remoteWriteDeny changed: %d → %d rules", len(before), len(remoteWriteDeny))
	}
	for _, r := range wantPoolDenyRules {
		if slices.Contains(remoteWriteDeny, r) {
			t.Errorf("remoteWriteDeny gained %q", r)
		}
	}
	// A second call builds the same list, not a growing one.
	if a, b := RoutineDenyArgs()[1], RoutineDenyArgs()[1]; a != b {
		t.Errorf("RoutineDenyArgs differs between calls:\n%s\n%s", a, b)
	}
}

// What the rules catch and what they leave alone, under the CLI's documented
// wildcard semantics (matchesRule): the pool paths through every client
// spelling, but not the rest of the API an orchestrator or a routine drives.
func TestPoolDenyRules_MatchPoolCallsOnly(t *testing.T) {
	hit := func(cmd string) bool {
		for _, r := range poolDenyRules() {
			if matchesRule(r, cmd) {
				return true
			}
		}
		return false
	}
	for _, cmd := range []string{
		"swarmery api GET /api/resource-pool/settings",
		"swarmery api PUT /api/resource-pool/settings/sessions.max --data '{\"value\":\"64\"}'",
		"swarmery api DELETE /api/resource-pool/settings/pool.workers",
		"swarmery api POST /api/resource-pool/settings/recommended",
		"swarmery api GET /api/resource-pool",
		"swarmery api --port 7790 GET /api/resource-pool/settings/log",
		"/usr/local/bin/swarmery api GET /api/resource-pool/settings",
		"~/.local/bin/swarmery api GET /api/resource-pool",
		"command swarmery api GET /api/resource-pool/settings",
	} {
		if !hit(cmd) {
			t.Errorf("pool deny rules miss %q", cmd)
		}
	}
	for _, cmd := range []string{
		"swarmery api GET /api/sessions",
		"swarmery api POST /api/plans/12/phases/3/run",
		"swarmery version",
		"cat docs/resource-pool.md",
	} {
		if hit(cmd) {
			t.Errorf("pool deny rules block %q", cmd)
		}
	}
}
