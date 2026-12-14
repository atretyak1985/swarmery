package verify

import "testing"

// TestVoidReason_AgreesWithCarriable walks every case leastpriv_test.go uses to
// prove carriable void/accept, plus the good commands from phaseDocWithVerify,
// and checks VoidReason agrees: void (ok=true) for exactly the commands
// carriable refuses, accept (ok=false) for exactly the commands it carries.
// carriable is implemented in terms of VoidReason, so this is the one place
// they could drift apart from each other.
func TestVoidReason_AgreesWithCarriable(t *testing.T) {
	bad := []string{"run (x)", "a, b", "cat <<EOF",
		"cd tools/swarmery && go test ./...", "make a || make b", "go vet ./...; go test ./...",
		"go test ./... | tee out", "go test ./... &", "echo $(pwd)", "go test ./... > out.txt",
		"go test < in", "cd tools/swarmery", "FOO=1 make test", "GOFLAGS=-count=1 go test ./...",
		`go test ./... \`, "env FOO=1 go test ./...", "time make test", "sudo make install",
		"nohup ./run-checks.sh", "xargs go test", "exec ./run-checks.sh", "nice make test", "command make test"}
	for _, cmd := range bad {
		if char, ok := VoidReason(cmd); !ok || char == "" {
			t.Errorf("VoidReason(%q) = (%q, %v), want void with a non-empty char", cmd, char, ok)
		}
		if carriable(cmd) {
			t.Errorf("carriable(%q) = true, but VoidReason voids it", cmd)
		}
	}

	good := []string{"./run-checks.sh", "go -C /repo/p/tools/x test ./internal/... -timeout 30m",
		"make -C /repo/p/tools/x test"}
	for _, cmd := range good {
		if char, ok := VoidReason(cmd); ok {
			t.Errorf("VoidReason(%q) = (%q, %v), want accepted (ok=false)", cmd, char, ok)
		}
		if !carriable(cmd) {
			t.Errorf("carriable(%q) = false, but VoidReason accepts it", cmd)
		}
	}

	// A comma names "," as the offending char, matching the doc fixture.
	if char, ok := VoidReason(`rg -n "x" src --glob '!a,b'`); !ok || char != "," {
		t.Errorf(`VoidReason of the doclint fixture command = (%q, %v), want (",", true)`, char, ok)
	}
}

// Empty is refused by carriable (never a command worth reporting a void reason
// for) but VoidReason itself names no offending character for it.
func TestVoidReason_Empty(t *testing.T) {
	if char, ok := VoidReason(""); ok || char != "" {
		t.Errorf(`VoidReason("") = (%q, %v), want ("", false)`, char, ok)
	}
	if carriable("") {
		t.Error("carriable(\"\") = true, want false")
	}
}

// FirstVoidCommand is the shared source of truth doclint uses: it walks the same
// Verify-block parsing ParseVerifyCommands does, so lint and parser can never
// disagree about which doc is voided.
func TestFirstVoidCommand(t *testing.T) {
	doc := "Verify:\n- ./ok.sh\n" + "- " + `rg -n "x" src --glob '!a,b'` + "\n"
	cmd, char, found := FirstVoidCommand(doc)
	if !found || char != "," || cmd != `rg -n "x" src --glob '!a,b'` {
		t.Errorf("FirstVoidCommand(doc) = (%q, %q, %v), want the comma command and \",\"", cmd, char, found)
	}

	clean := "Verify:\n- ./ok.sh\n- go test ./...\n"
	if _, _, found := FirstVoidCommand(clean); found {
		t.Errorf("FirstVoidCommand(clean block) reported void, want none")
	}

	if _, _, found := FirstVoidCommand("no verify block here\n"); found {
		t.Errorf("FirstVoidCommand(no block) reported void, want none")
	}

	if _, _, found := FirstVoidCommand("Verify:\n\nnothing listed\n"); found {
		t.Errorf("FirstVoidCommand(empty block) reported void, want none")
	}
}
