package api

import (
	"os"
	"path/filepath"
	"testing"
)

// The phase JSON says whether only operator criteria are open, so the Run
// button can be disabled with the same reason the 409 gives.
func TestListEpicsPhaseOperatorOnly(t *testing.T) {
	srv, _, _, planDir := epicFixture(t)
	write := func(doc string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(planDir, "phase-1-schema.md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	type phase struct {
		OperatorOnly       bool   `json:"operatorOnly"`
		OperatorOnlyReason string `json:"operatorOnlyReason"`
	}
	read := func() phase {
		t.Helper()
		var epics []struct {
			Phases []phase `json:"phases"`
		}
		getJSON(t, srv.URL+"/api/epics", &epics)
		if len(epics) != 1 || len(epics[0].Phases) < 1 {
			t.Fatalf("epics = %+v", epics)
		}
		return epics[0].Phases[0]
	}

	write("# Phase 1 — Schema\n\n## Acceptance criteria\n- [x] a\n- [ ] screenshots of the page attached\n- [ ] [LAND] phase PR merged into main\n")
	if p := read(); !p.OperatorOnly || p.OperatorOnlyReason == "" {
		t.Errorf("screenshot + [LAND] open: %+v, want operatorOnly with a reason", p)
	}

	write("# Phase 1 — Schema\n\n## Acceptance criteria\n- [ ] go vet clean\n- [ ] screenshots of the page attached\n- [ ] [LAND] phase PR merged into main\n")
	if p := read(); p.OperatorOnly || p.OperatorOnlyReason != "" {
		t.Errorf("agent work open: %+v, want operatorOnly false", p)
	}
}
