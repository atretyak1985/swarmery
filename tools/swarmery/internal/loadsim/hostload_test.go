package loadsim

import (
	"encoding/json"
	"strings"
	"testing"
)

// The host's load average rides on every CPU sample, so a reader can tell a
// contended run (a sync storm, a parallel build) from a quiet one.
func TestHostLoad1ReadsTheHost(t *testing.T) {
	if l := HostLoad1(); l <= 0 {
		t.Fatalf("HostLoad1 = %v, want > 0 on a running host", l)
	}
}

func TestCPUSampleCarriesLoad1(t *testing.T) {
	b, err := json.Marshal(CPUSample{AtS: 60, CPUSec: 12, PctOfCore: 20, Load1: 3.5})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"load1":3.5`) {
		t.Fatalf("sample JSON %s lacks load1", b)
	}
}
