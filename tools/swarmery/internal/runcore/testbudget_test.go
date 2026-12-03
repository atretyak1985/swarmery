package runcore

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore/cpucap"
)

// Every spawn in this package's tests starts with no installed preload: the
// default seam is the operator's ~/.swarmery/lib/cpu-cap.cjs, and since
// cpucap.Capped writes cpu-cap-<n>.cjs beside it, a test that spawned through
// it would write into their home. Tests that need a preload set capFilePath
// themselves.
func init() { capFilePath = func() string { return "" } }

func TestTestWorkerBudget(t *testing.T) {
	cases := []struct {
		name          string
		cpus, maxRuns int
		raw           string
		want          int
		wantOff       bool
	}{
		{"16 cpus / 4 runs", 16, 4, "", 3, false},
		{"2 cpus floors at 1", 2, 4, "", 1, false},
		{"1 cpu floors at 1", 1, 4, "", 1, false},
		{"64 cpus / 4 runs", 64, 4, "", 15, false},
		{"16 cpus / 1 run", 16, 1, "", 14, false},
		{"maxRuns 0 means the default 4", 16, 0, "", 3, false},
		{"env int wins", 16, 4, "6", 6, false},
		{"env int padded", 16, 4, " 2 ", 2, false},
		{"off", 16, 4, "off", 0, true},
		{"OFF any case", 16, 4, "Off", 0, true},
		{"junk means default", 16, 4, "lots", 3, false},
		{"zero means default", 16, 4, "0", 3, false},
		{"negative means default", 16, 4, "-3", 3, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, off := TestWorkerBudget(tc.cpus, tc.maxRuns, tc.raw)
			if n != tc.want || off != tc.wantOff {
				t.Errorf("TestWorkerBudget(%d, %d, %q) = (%d, %v), want (%d, %v)", tc.cpus, tc.maxRuns, tc.raw, n, off, tc.want, tc.wantOff)
			}
		})
	}
}

func TestSessionMemBudgetMB(t *testing.T) {
	const gb48 = 48 * 1024
	cases := []struct {
		name         string
		ram, maxRuns int
		raw          string
		want         int
		wantOff      bool
	}{
		{"48 GB / 4 runs", gb48, 4, "", 9216, false},
		{"16 GB / 4 runs", 16 * 1024, 4, "", 3072, false},
		{"48 GB / 1 run", gb48, 1, "", 36864, false},
		{"maxRuns 0 means the default 4", gb48, 0, "", 9216, false},
		{"env int wins", gb48, 4, "4096", 4096, false},
		{"off", gb48, 4, "off", 0, true},
		{"junk means default", gb48, 4, "8G", 9216, false},
		{"RAM read failure means off", 0, 4, "", 0, true},
		{"RAM read failure, junk env: still off", 0, 4, "junk", 0, true},
		{"RAM read failure, env int still applies", 0, 4, "2048", 2048, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mb, off := SessionMemBudgetMB(tc.ram, tc.maxRuns, tc.raw)
			if mb != tc.want || off != tc.wantOff {
				t.Errorf("SessionMemBudgetMB(%d, %d, %q) = (%d, %v), want (%d, %v)", tc.ram, tc.maxRuns, tc.raw, mb, off, tc.want, tc.wantOff)
			}
		})
	}
}

func TestCmdTimeout(t *testing.T) {
	cases := []struct {
		raw     string
		want    time.Duration
		wantOff bool
	}{
		{"", 30 * time.Minute, false},
		{"45m", 45 * time.Minute, false},
		{" 1h30m ", 90 * time.Minute, false},
		{"off", 0, true},
		{"OFF", 0, true},
		{"soon", 30 * time.Minute, false},
		{"30", 30 * time.Minute, false}, // no unit: junk
		{"0s", 30 * time.Minute, false},
		{"-5m", 30 * time.Minute, false},
	}
	for _, tc := range cases {
		d, off := CmdTimeout(tc.raw)
		if d != tc.want || off != tc.wantOff {
			t.Errorf("CmdTimeout(%q) = (%v, %v), want (%v, %v)", tc.raw, d, off, tc.want, tc.wantOff)
		}
	}
}

func TestWithTestBudget(t *testing.T) {
	base := []string{"HOME=/h", "PATH=/bin"}

	t.Run("off returns the slice unchanged", func(t *testing.T) {
		for _, n := range []int{0, -1} {
			got := WithTestBudget(base, n, "/lib/cpu-cap.cjs")
			if len(got) != len(base) || &got[0] != &base[0] {
				t.Errorf("n=%d: want the same slice back, got %v", n, got)
			}
		}
	})

	t.Run("no cap file: workers + GOFLAGS only", func(t *testing.T) {
		got := WithTestBudget(base, 3, "")
		want := []string{"HOME=/h", "PATH=/bin", "SWARMERY_TEST_WORKERS=3", "GOFLAGS=-p=3"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("cap file: CPU cap and NODE_OPTIONS preload", func(t *testing.T) {
		got := WithTestBudget(base, 3, "/lib/cpu-cap.cjs")
		for _, kv := range []string{"SWARMERY_TEST_WORKERS=3", "GOFLAGS=-p=3", "SWARMERY_CPU_CAP=4", "NODE_OPTIONS=--require=/lib/cpu-cap.cjs"} {
			if !slices.Contains(got, kv) {
				t.Errorf("missing %s in %v", kv, got)
			}
		}
		if len(got) != len(base)+4 {
			t.Errorf("want exactly 4 additions, got %v", got)
		}
	})

	t.Run("appends to NODE_OPTIONS and GOFLAGS, never replaces", func(t *testing.T) {
		env := append(slices.Clone(base), "NODE_OPTIONS=--enable-source-maps", "GOFLAGS=-mod=mod -count=1")
		got := WithTestBudget(env, 3, "/lib/cpu-cap.cjs")
		if v := lookupEnv(got, "NODE_OPTIONS"); v != "--enable-source-maps --require=/lib/cpu-cap.cjs" {
			t.Errorf("NODE_OPTIONS = %q", v)
		}
		if v := lookupEnv(got, "GOFLAGS"); v != "-mod=mod -count=1 -p=3" {
			t.Errorf("GOFLAGS = %q", v)
		}
		// the input's backing array is untouched
		if env[2] != "NODE_OPTIONS=--enable-source-maps" || env[3] != "GOFLAGS=-mod=mod -count=1" {
			t.Errorf("input mutated: %v", env)
		}
	})

	t.Run("preload already present is not added twice", func(t *testing.T) {
		env := append(slices.Clone(base), "NODE_OPTIONS=--require=/lib/cpu-cap.cjs")
		got := WithTestBudget(env, 3, "/lib/cpu-cap.cjs")
		if v := lookupEnv(got, "NODE_OPTIONS"); v != "--require=/lib/cpu-cap.cjs" {
			t.Errorf("NODE_OPTIONS = %q", v)
		}
	})

	t.Run("a cap path with a space is quoted", func(t *testing.T) {
		got := WithTestBudget(base, 3, "/My Home/cpu-cap.cjs")
		if v := lookupEnv(got, "NODE_OPTIONS"); v != `--require="/My Home/cpu-cap.cjs"` {
			t.Errorf("NODE_OPTIONS = %q", v)
		}
	})

	t.Run("a lower existing value is kept", func(t *testing.T) {
		env := append(slices.Clone(base), "SWARMERY_TEST_WORKERS=2", "SWARMERY_CPU_CAP=2", "GOFLAGS=-p=1")
		got := WithTestBudget(env, 3, "/lib/cpu-cap.cjs")
		for key, want := range map[string]string{"SWARMERY_TEST_WORKERS": "2", "SWARMERY_CPU_CAP": "2", "GOFLAGS": "-p=1"} {
			if v := lookupEnv(got, key); v != want {
				t.Errorf("%s = %q, want the existing %q", key, v, want)
			}
		}
	})

	t.Run("a higher or junk existing value is lowered", func(t *testing.T) {
		env := append(slices.Clone(base), "SWARMERY_TEST_WORKERS=junk", "SWARMERY_CPU_CAP=64", "GOFLAGS=-mod=mod -p=16")
		got := WithTestBudget(env, 3, "/lib/cpu-cap.cjs")
		for key, want := range map[string]string{"SWARMERY_TEST_WORKERS": "3", "SWARMERY_CPU_CAP": "4", "GOFLAGS": "-mod=mod -p=3"} {
			if v := lookupEnv(got, key); v != want {
				t.Errorf("%s = %q, want %q", key, v, want)
			}
		}
		if n := countKey(got, "SWARMERY_TEST_WORKERS"); n != 1 {
			t.Errorf("SWARMERY_TEST_WORKERS appears %d times", n)
		}
	})

	t.Run("-pgo is not -p", func(t *testing.T) {
		env := append(slices.Clone(base), "GOFLAGS=-pgo=auto")
		if v := lookupEnv(WithTestBudget(env, 3, ""), "GOFLAGS"); v != "-pgo=auto -p=3" {
			t.Errorf("GOFLAGS = %q", v)
		}
	})

	// The cap must survive turbo's strict env mode, which strips
	// SWARMERY_CPU_CAP: with an installed preload NODE_OPTIONS names the copy
	// that carries the effective cap in its file name.
	t.Run("installed preload: NODE_OPTIONS carries the cap in the file name", func(t *testing.T) {
		dir := t.TempDir()
		capFile, err := cpucap.Install(dir)
		if err != nil {
			t.Fatal(err)
		}
		got := WithTestBudget(base, 3, capFile)
		want := "--require=" + filepath.Join(dir, "cpu-cap-4.cjs")
		if v := lookupEnv(got, "NODE_OPTIONS"); v != want {
			t.Errorf("NODE_OPTIONS = %q, want %q", v, want)
		}
		if v := lookupEnv(got, "SWARMERY_CPU_CAP"); v != "4" {
			t.Errorf("SWARMERY_CPU_CAP = %q, want 4 (the hook still reads it)", v)
		}
		if b, err := os.ReadFile(filepath.Join(dir, "cpu-cap-4.cjs")); err != nil || !bytes.Equal(b, cpucap.Script) {
			t.Errorf("cpu-cap-4.cjs not the embedded preload (err %v)", err)
		}
		// A lower cap the env already holds is the one in the name.
		env := append(slices.Clone(base), "SWARMERY_CPU_CAP=2")
		if v := lookupEnv(WithTestBudget(env, 3, capFile), "NODE_OPTIONS"); v != "--require="+filepath.Join(dir, "cpu-cap-2.cjs") {
			t.Errorf("kept lower cap: NODE_OPTIONS = %q", v)
		}
	})
}

func countKey(env []string, key string) int {
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, key+"=") {
			n++
		}
	}
	return n
}

func getenvMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestResolveSessionBudgetAndEnv(t *testing.T) {
	b := ResolveSessionBudget(getenvMap(nil), 16, 4, 48*1024)
	if b.Workers != 3 || b.MemMB != 9216 || b.Timeout != 30*time.Minute {
		t.Fatalf("defaults: %+v", b)
	}
	if w := b.Warnings(); len(w) != 0 {
		t.Errorf("defaults warn: %v", w)
	}
	line := b.LogLine()
	for _, want := range []string{"test worker budget: 3 per session", "memory: 9216 MB per session tree", "command timeout: 30m0s", "cpus=16", "ram=49152 MB", "max runs=4", "source=workers:default mem:default timeout:default"} {
		if !strings.Contains(line, want) {
			t.Errorf("log line %q lacks %q", line, want)
		}
	}

	env := b.Env([]string{"HOME=/h"}, "/lib/cpu-cap.cjs")
	want := []string{"HOME=/h", "SWARMERY_TEST_WORKERS=3", "GOFLAGS=-p=3", "SWARMERY_CPU_CAP=4", "NODE_OPTIONS=--require=/lib/cpu-cap.cjs", "SWARMERY_SESSION_MEM_MB=9216", "SWARMERY_CMD_TIMEOUT=30m0s"}
	if !reflect.DeepEqual(env, want) {
		t.Errorf("Env = %v\nwant  %v", env, want)
	}
	for _, kv := range env {
		if strings.Contains(kv, "max-old-space-size") {
			t.Errorf("the daemon must not inject --max-old-space-size (D-9): %s", kv)
		}
	}
}

func TestResolveSessionBudgetOffAndJunk(t *testing.T) {
	off := ResolveSessionBudget(getenvMap(map[string]string{TestBudgetEnv: "off", SessionMemEnv: "off", CmdTimeoutEnv: "off"}), 16, 4, 48*1024)
	if line := off.LogLine(); !strings.Contains(line, "test worker budget: off; memory: off; command timeout: off") {
		t.Errorf("off log line: %q", line)
	}
	env := off.Env([]string{"HOME=/h"}, "/lib/cpu-cap.cjs")
	want := []string{"HOME=/h", "SWARMERY_SESSION_MEM_MB=off", "SWARMERY_CMD_TIMEOUT=off"}
	if !reflect.DeepEqual(env, want) {
		t.Errorf("off Env = %v, want %v", env, want)
	}

	junk := ResolveSessionBudget(getenvMap(map[string]string{TestBudgetEnv: "x", SessionMemEnv: "y", CmdTimeoutEnv: "z"}), 16, 0, 48*1024)
	if junk.Workers != 3 || junk.MemMB != 9216 || junk.Timeout != DefaultCmdTimeout || junk.MaxRuns != DefaultMaxRuns {
		t.Errorf("junk falls back to defaults: %+v", junk)
	}
	if w := junk.Warnings(); len(w) != 3 {
		t.Errorf("junk: want 3 warnings, got %v", w)
	}

	noRAM := ResolveSessionBudget(getenvMap(nil), 16, 4, 0)
	if noRAM.MemMB != 0 || !strings.Contains(noRAM.LogLine(), "ram=unknown") {
		t.Errorf("no RAM: %+v / %q", noRAM, noRAM.LogLine())
	}
	if w := noRAM.Warnings(); len(w) != 1 || !strings.Contains(w[0], "RAM unreadable") {
		t.Errorf("no RAM warnings: %v", w)
	}

	envSrc := ResolveSessionBudget(getenvMap(map[string]string{TestBudgetEnv: "5", SessionMemEnv: "4096", CmdTimeoutEnv: "10m"}), 16, 4, 48*1024)
	if !strings.Contains(envSrc.LogLine(), "source=workers:env mem:env timeout:env") {
		t.Errorf("env source: %q", envSrc.LogLine())
	}
}

func TestReadTotalRAMMB(t *testing.T) {
	ok := func(s string) func() ([]byte, error) { return func() ([]byte, error) { return []byte(s), nil } }
	fail := func() ([]byte, error) { return nil, errors.New("boom") }
	cases := []struct {
		name    string
		goos    string
		sysctl  func() ([]byte, error)
		meminfo func() ([]byte, error)
		want    int
		wantErr bool
	}{
		{"darwin 48 GB", "darwin", ok("51539607552\n"), fail, 49152, false},
		{"darwin exec failure", "darwin", fail, fail, 0, true},
		{"darwin junk", "darwin", ok("lots"), fail, 0, true},
		{"linux 16 GB", "linux", fail, ok("MemFree: 1 kB\nMemTotal:       16777216 kB\n"), 16384, false},
		{"linux read failure", "linux", fail, fail, 0, true},
		{"linux no MemTotal", "linux", fail, ok("MemFree: 1 kB\n"), 0, true},
		{"linux junk MemTotal", "linux", fail, ok("MemTotal: x kB\n"), 0, true},
		{"other OS", "plan9", ok("1"), ok("1"), 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readTotalRAMMB(tc.goos, tc.sysctl, tc.meminfo)
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Errorf("got (%d, %v), want (%d, err=%v)", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

// TestTotalRAMMBOnThisBox: the real read works on the OSes the daemon ships for.
func TestTotalRAMMBOnThisBox(t *testing.T) {
	mb, err := TotalRAMMB()
	if err != nil {
		t.Skipf("total RAM unreadable here: %v", err)
	}
	if mb < 256 {
		t.Errorf("TotalRAMMB = %d MB, implausibly small", mb)
	}
}

func TestParseMaxRuns(t *testing.T) {
	for raw, want := range map[string]struct {
		n  int
		ok bool
	}{"": {4, true}, "2": {2, true}, " 8 ": {8, true}, "0": {4, false}, "x": {4, false}} {
		n, ok := parseMaxRuns(raw)
		if n != want.n || ok != want.ok {
			t.Errorf("parseMaxRuns(%q) = (%d, %v), want (%d, %v)", raw, n, ok, want.n, want.ok)
		}
	}
}
