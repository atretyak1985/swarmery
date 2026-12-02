//go:build linux

package procreap

import (
	"os"
	"testing"
)

func TestParseStat(t *testing.T) {
	// comm with spaces and a ')' inside, as the kernel allows.
	line := "4242 (we ird) name) S 77 4242 4242 0 -1 4194560 1 0 0 0 0 0 0 0 20 0 1 0 987654 1000 10"
	e, ok := parseStat(4242, line)
	if !ok {
		t.Fatal("parseStat rejected a valid line")
	}
	if e.PPID != 77 || e.Start != "987654" || e.zombie {
		t.Errorf("parseStat = %+v", e)
	}
	if z, _ := parseStat(1, "1 (z) Z 0 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 5 0 0"); !z.zombie {
		t.Error("state Z not read as a zombie")
	}
	for _, bad := range []string{"no paren", "1 (x) S", "1 (x) S notanumber 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 5 0"} {
		if _, ok := parseStat(1, bad); ok {
			t.Errorf("parseStat(%q) accepted", bad)
		}
	}
}

func TestEnvOfOS_ReadsOwnEnvironment(t *testing.T) {
	env, err := envOfOS(os.Getpid())
	if err != nil || len(env) == 0 {
		t.Fatalf("envOfOS(self) = %d entries, %v", len(env), err)
	}
}
