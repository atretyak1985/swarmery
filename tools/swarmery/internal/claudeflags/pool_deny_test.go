package claudeflags

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The resource-pool deny rules (shared-resource-pool plan, Phase 10, A-9 layer
// 2). These exact strings are also hard-coded in
// scripts/live-check-pool-deny.sh, which proves the Claude CLI honours them;
// TestPoolDenyRules_LiveCheckUsesTheSameRules keeps the two from drifting.
var wantPoolRules = []string{
	"Bash(swarmery api*resource-pool*)",
	"Bash(*/swarmery api*resource-pool*)",
	"Bash(command swarmery api*resource-pool*)",
}

// unsetDenyEnv clears AgentDenyEnv for one test and restores it after.
func unsetDenyEnv(t *testing.T) {
	t.Helper()
	t.Setenv(AgentDenyEnv, "")
	if err := os.Unsetenv(AgentDenyEnv); err != nil {
		t.Fatal(err)
	}
}

func missingRules(list []string, rules []string) []string {
	var miss []string
	for _, r := range rules {
		if !slices.Contains(list, r) {
			miss = append(miss, r)
		}
	}
	return miss
}

func TestPoolDenyRules_Exact(t *testing.T) {
	if got := poolDenyRules(); !slices.Equal(got, wantPoolRules) {
		t.Fatalf("poolDenyRules() = %q, want %q", got, wantPoolRules)
	}
	// A fresh slice per call: a caller appending to one cannot change the next.
	a := poolDenyRules()
	a[0] = "mutated"
	if b := poolDenyRules(); b[0] != wantPoolRules[0] {
		t.Errorf("poolDenyRules shares its backing array: %q", b)
	}
}

func TestPoolDenyRules_InEveryList(t *testing.T) {
	unsetDenyEnv(t)
	if miss := missingRules(OrchestratorDenyRules(7777), wantPoolRules); len(miss) > 0 {
		t.Errorf("OrchestratorDenyRules(7777) misses %q", miss)
	}
	agent := AgentDenyRules(7777)
	if miss := missingRules(agent, append(slices.Clone(wantPoolRules), "Bash(swarmery api*)")); len(miss) > 0 {
		t.Errorf("AgentDenyRules(7777) misses %q", miss)
	}
	routine := RoutineDenyArgs()
	if len(routine) != 2 || routine[0] != "--disallowedTools" {
		t.Fatalf("RoutineDenyArgs() = %q, want the --disallowedTools pair", routine)
	}
	if miss := missingRules(strings.Split(routine[1], ","), wantPoolRules); len(miss) > 0 {
		t.Errorf("RoutineDenyArgs() misses %q in %q", miss, routine[1])
	}
	// The Args forms carry the same rules as the lists they join.
	for name, args := range map[string][]string{
		"AgentDenyArgs":        AgentDenyArgs(7777),
		"OrchestratorDenyArgs": OrchestratorDenyArgs(7777),
	} {
		if len(args) != 2 {
			t.Fatalf("%s = %q, want a pair", name, args)
		}
		if miss := missingRules(strings.Split(args[1], ","), wantPoolRules); len(miss) > 0 {
			t.Errorf("%s misses %q", name, miss)
		}
	}
}

// The orchestrator keeps the `swarmery api` client for every other path: the
// pool rules narrow it, they do not take it away.
func TestPoolDenyRules_MatchPoolCallsOnly(t *testing.T) {
	unsetDenyEnv(t)
	lists := map[string][]string{
		"orchestrator": OrchestratorDenyRules(7777),
		"executor":     AgentDenyRules(7777),
		"routine":      strings.Split(RoutineDenyArgs()[1], ","),
	}
	pool := []string{
		"swarmery api GET /api/resource-pool/settings",
		"swarmery api GET /api/resource-pool",
		"swarmery api PUT /api/resource-pool/settings/sessions.max --data '{\"value\":\"64\"}'",
		"swarmery api POST /api/resource-pool/settings/recommended",
		"/Users/x/.local/bin/swarmery api DELETE /api/resource-pool/settings/sessions.max",
		"command swarmery api GET /api/resource-pool/settings/log",
	}
	for name, rules := range lists {
		for _, cmd := range pool {
			hit := false
			for _, r := range rules {
				if matchesRule(r, cmd) {
					hit = true
					break
				}
			}
			if !hit {
				t.Errorf("%s deny list misses the pool call %q", name, cmd)
			}
		}
	}
	for _, cmd := range []string{"swarmery api GET /api/sessions", "swarmery api POST /api/phases/7/run"} {
		for _, r := range OrchestratorDenyRules(7777) {
			if matchesRule(r, cmd) {
				t.Errorf("orchestrator deny list blocks the non-pool call %q (rule %s)", cmd, r)
			}
		}
	}
}

func TestPoolDenyRules_OptOutDropsEveryList(t *testing.T) {
	t.Setenv(AgentDenyEnv, "off")
	for name, args := range map[string][]string{
		"AgentDenyArgs":        AgentDenyArgs(7777),
		"OrchestratorDenyArgs": OrchestratorDenyArgs(7777),
		"RoutineDenyArgs":      RoutineDenyArgs(),
	} {
		if args != nil {
			t.Errorf("%s with %s=off = %q, want nil", name, AgentDenyEnv, args)
		}
	}
}

// RoutineDenyArgs appends the pool rules to a clone: the package slice keeps
// its length and its backing array, spare capacity included, call after call.
func TestPoolDenyRules_RemoteWriteDenyNotMutated(t *testing.T) {
	unsetDenyEnv(t)
	before := slices.Clone(remoteWriteDeny[:cap(remoteWriteDeny)])
	n := len(remoteWriteDeny)
	first := RoutineDenyArgs()
	second := RoutineDenyArgs()
	if len(remoteWriteDeny) != n {
		t.Errorf("len(remoteWriteDeny) = %d after RoutineDenyArgs, want %d", len(remoteWriteDeny), n)
	}
	if after := remoteWriteDeny[:cap(remoteWriteDeny)]; !slices.Equal(after, before) {
		t.Errorf("remoteWriteDeny's backing array changed: %q -> %q", before, after)
	}
	if !slices.Equal(first, second) {
		t.Errorf("RoutineDenyArgs is not stable: %q then %q", first, second)
	}
	if c := strings.Count(second[1], "resource-pool"); c != len(wantPoolRules) {
		t.Errorf("RoutineDenyArgs carries %d pool rules after two calls, want %d", c, len(wantPoolRules))
	}
}

// The live check hard-codes the rule strings it hands the CLI; they must be
// these.
func TestPoolDenyRules_LiveCheckUsesTheSameRules(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "scripts", "live-check-pool-deny.sh"))
	if err != nil {
		t.Fatalf("read the live check: %v", err)
	}
	for _, r := range wantPoolRules {
		if !strings.Contains(string(src), r) {
			t.Errorf("scripts/live-check-pool-deny.sh does not carry %q", r)
		}
	}
}
