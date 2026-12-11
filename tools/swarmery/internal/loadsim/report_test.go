package loadsim

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestCPUPctOfCore(t *testing.T) {
	cases := []struct {
		cpuSec float64
		wall   time.Duration
		want   float64
	}{
		{120, time.Minute, 200},
		{1469, 703 * time.Second, 208.96},
		{30, 10 * time.Minute, 5},
		{0, time.Minute, 0},
		{10, 0, 0}, // no wall time: no rate, never Inf/NaN
	}
	for _, c := range cases {
		got := CPUPctOfCore(c.cpuSec, c.wall)
		if !near(got, c.want, 0.01) {
			t.Errorf("CPUPctOfCore(%v, %v) = %v, want %v", c.cpuSec, c.wall, got, c.want)
		}
	}
}

func TestSpawnRates(t *testing.T) {
	before := map[string]int64{"procwatch.info": 1, "worktree.git": 5}
	after := map[string]int64{"procwatch.info": 11, "worktree.git": 5, "procbudget.ps": 3}
	got := SpawnRates(before, after, 2*time.Minute)
	want := map[string]float64{"procwatch.info": 5, "procbudget.ps": 1.5}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SpawnRates = %v, want %v (per minute, idle sites omitted)", got, want)
	}
	if got := SpawnRates(before, after, 0); len(got) != 0 {
		t.Errorf("SpawnRates with no wall time = %v, want empty", got)
	}
}

func TestParsePSTime(t *testing.T) {
	cases := map[string]float64{
		"0:00.00":     0,
		"0:01.50":     1.5,
		"1:02.34":     62.34,
		"12:34:56.78": 12*3600 + 34*60 + 56.78,
		"2-01:00:00":  2*86400 + 3600,
		"  3:00.10 ":  180.1,
		"1:02":        62, // procps prints no fraction
		"01:02:03":    3723,
	}
	for in, want := range cases {
		got, err := ParsePSTime(in)
		if err != nil || !near(got, want, 0.001) {
			t.Errorf("ParsePSTime(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "1:xx.00", "-"} {
		if _, err := ParsePSTime(bad); err == nil {
			t.Errorf("ParsePSTime(%q) = nil error, want one", bad)
		}
	}
}

// The fixture is a real CPU profile (testdata/genprofile): an ingest-labelled
// spin, an api-labelled modernc sqlite query and an unlabelled allocation loop.
// The expected numbers were computed independently from `go tool pprof -raw`
// (and agree with `go tool pprof -tags` / `-focus`).
func TestProfileSharesFromFixture(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "labeled-cpu.pprof"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sh, err := ProfileShares(f)
	if err != nil {
		t.Fatalf("ProfileShares: %v", err)
	}
	if sh.TotalNanos != 5_430_000_000 {
		t.Errorf("TotalNanos = %d, want 5430000000", sh.TotalNanos)
	}
	if sh.Samples != 186 {
		t.Errorf("Samples = %d, want 186 distinct stacks", sh.Samples)
	}
	want := map[string]float64{"ingest": 46.593, "api": 33.8858}
	if len(sh.SubsystemPct) != len(want) {
		t.Errorf("SubsystemPct = %v, want exactly %v", sh.SubsystemPct, want)
	}
	for k, v := range want {
		if !near(sh.SubsystemPct[k], v, 0.01) {
			t.Errorf("SubsystemPct[%s] = %v, want %v", k, sh.SubsystemPct[k], v)
		}
	}
	if !near(sh.UnlabeledPct, 19.5212, 0.01) {
		t.Errorf("UnlabeledPct = %v, want 19.5212", sh.UnlabeledPct)
	}
	if !near(sh.SQLitePct, 33.7017, 0.01) {
		t.Errorf("SQLitePct = %v, want 33.7017", sh.SQLitePct)
	}
	if !near(sh.GCPct, 6.6298, 0.01) {
		t.Errorf("GCPct = %v, want 6.6298", sh.GCPct)
	}
	sum := sh.UnlabeledPct
	for _, v := range sh.SubsystemPct {
		sum += v
	}
	if !near(sum, 100, 0.001) {
		t.Errorf("labelled + unlabelled = %v, want 100", sum)
	}
}

func TestProfileSharesRejectsGarbage(t *testing.T) {
	if _, err := ProfileShares(strings.NewReader("not a profile")); err == nil {
		t.Error("ProfileShares(garbage) = nil error, want one")
	}
}

func TestReportJSONShape(t *testing.T) {
	r := Report{
		Sessions: 8, DurationS: 600, DaemonCPUSec: 1200, DaemonCPUPctOfCore: 200,
		SpawnsPerMin: map[string]float64{"procwatch.info": 4}, SubsystemPct: map[string]float64{"ingest": 40},
		UnlabeledPct: 10, SQLitePct: 48, GCPct: 11, LinesWritten: 1234,
	}
	path := filepath.Join(t.TempDir(), "report.json")
	if err := r.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("report.json is not JSON: %v", err)
	}
	for _, k := range []string{"sessions", "durationS", "daemonCpuSec", "daemonCpuPctOfCore", "spawnsPerMin",
		"subsystemPct", "unlabeledPct", "sqlitePct", "gcPct", "linesWritten"} {
		if _, ok := m[k]; !ok {
			t.Errorf("report.json lacks %q (the plan's contract): %s", k, raw)
		}
	}
	if m["daemonCpuPctOfCore"].(float64) != 200 {
		t.Errorf("daemonCpuPctOfCore = %v, want 200", m["daemonCpuPctOfCore"])
	}
}
