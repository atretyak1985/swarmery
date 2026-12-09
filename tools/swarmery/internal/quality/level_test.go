package quality

import (
	"os"
	"path/filepath"
	"testing"
)

// TestEffective pins the resolution order of a phase's effective quality level
// and the source it reports: kill switch → `off — operator` → header (with the
// explicit project floor, D-7) → project → default, and `auto` resolved by the
// phase's prior size band.
func TestEffective(t *testing.T) {
	cases := []struct {
		name       string
		in         Inputs
		wantLevel  Level
		wantSource string
	}{
		{"no config", Inputs{}, Off, SourceDefault},
		{"no project block, header strict", Inputs{Header: "strict"}, Strict, SourceHeader},
		{"no project block, header strict with reason", Inputs{Header: "strict — D-3 (migration)"}, Strict, SourceHeader},
		{"no project block, header off", Inputs{Header: "off"}, Off, SourceHeader},
		{"project strict floors a lower header", Inputs{Project: Strict, ProjectSet: true, Header: "standard"}, Strict, SourceProject},
		{"project strict floors a plain off header", Inputs{Project: Strict, ProjectSet: true, Header: "off"}, Strict, SourceProject},
		{"project standard floors a plain off header", Inputs{Project: Standard, ProjectSet: true, Header: "off — docs only"}, Standard, SourceProject},
		{"project standard raised by header strict", Inputs{Project: Standard, ProjectSet: true, Header: "strict"}, Strict, SourceHeader},
		{"project strict matched by header strict", Inputs{Project: Strict, ProjectSet: true, Header: "Strict"}, Strict, SourceHeader},
		{"project strict lowered only by off — operator", Inputs{Project: Strict, ProjectSet: true, Header: "off — operator"}, Off, SourceHeader},
		{"off — operator, D-7 spelling", Inputs{Project: Standard, ProjectSet: true, Header: "Off — Operator, D-7"}, Off, SourceHeader},
		{"project off is no floor", Inputs{Project: Off, ProjectSet: true, Header: "standard"}, Standard, SourceHeader},
		{"project auto is no floor", Inputs{Project: Auto, ProjectSet: true, Header: "off"}, Off, SourceHeader},
		{"project standard, no header", Inputs{Project: Standard, ProjectSet: true}, Standard, SourceProject},
		{"project off, no header", Inputs{Project: Off, ProjectSet: true}, Off, SourceProject},
		{"auto + band L", Inputs{Project: Auto, ProjectSet: true, Band: "L"}, Strict, SourceAuto},
		{"auto + band XL", Inputs{Project: Auto, ProjectSet: true, Band: "xl"}, Strict, SourceAuto},
		{"auto + band S", Inputs{Project: Auto, ProjectSet: true, Band: "S"}, Standard, SourceAuto},
		{"auto + band M", Inputs{Project: Auto, ProjectSet: true, Band: "M"}, Standard, SourceAuto},
		{"auto + no band", Inputs{Project: Auto, ProjectSet: true}, Standard, SourceAuto},
		{"header auto + band L", Inputs{Header: "auto", Band: "L"}, Strict, SourceAuto},
		{"header auto under a strict floor", Inputs{Project: Strict, ProjectSet: true, Header: "auto", Band: "S"}, Strict, SourceProject},
		{"garbage header falls back to project", Inputs{Project: Standard, ProjectSet: true, Header: "bananas"}, Standard, SourceProject},
		{"garbage header, no project", Inputs{Header: "maximum"}, Off, SourceDefault},
		{"garbage header, project auto", Inputs{Project: Auto, ProjectSet: true, Header: "yes please", Band: "L"}, Strict, SourceAuto},
		{"kill switch beats header strict", Inputs{Header: "strict", Disabled: true}, Off, SourceDisabled},
		{"kill switch beats project strict", Inputs{Project: Strict, ProjectSet: true, Header: "strict", Disabled: true}, Off, SourceDisabled},
		{"kill switch beats auto", Inputs{Project: Auto, ProjectSet: true, Band: "XL", Disabled: true}, Off, SourceDisabled},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Effective(c.in)
			if got.Level != c.wantLevel || got.Source != c.wantSource {
				t.Fatalf("Effective(%+v) = %s/%s, want %s/%s", c.in, got.Level, got.Source, c.wantLevel, c.wantSource)
			}
		})
	}
}

// The source vocabulary is part of the API contract (epic_phases.quality_source).
func TestSourceValues(t *testing.T) {
	want := map[string]string{
		"disabled": SourceDisabled, "header": SourceHeader, "project": SourceProject,
		"auto": SourceAuto, "default": SourceDefault,
	}
	for w, got := range want {
		if got != w {
			t.Errorf("source const = %q, want %q", got, w)
		}
	}
}

func TestAtLeast(t *testing.T) {
	cases := []struct {
		l, min Level
		want   bool
	}{
		{Strict, Standard, true},
		{Strict, Strict, true},
		{Standard, Standard, true},
		{Standard, Strict, false},
		{Off, Standard, false},
		{Off, Off, true},
		{Standard, Off, true},
		{Auto, Standard, false},
		{Level("bogus"), Standard, false},
	}
	for _, c := range cases {
		if got := AtLeast(c.l, c.min); got != c.want {
			t.Errorf("AtLeast(%q, %q) = %v, want %v", c.l, c.min, got, c.want)
		}
	}
}

func writeProjectJSON(t *testing.T, body string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "project.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// ProjectLevel reads the FIRST project.json that carries a `quality` block —
// the same lookup tddcheck.Suites uses.
func TestProjectLevel(t *testing.T) {
	none := writeProjectJSON(t, `{"name":"x","tdd":{"suites":[]}}`)
	strict := writeProjectJSON(t, `{"quality":{"level":"strict"}}`)
	auto := writeProjectJSON(t, `{"quality":{"level":"auto"}}`)
	empty := writeProjectJSON(t, `{"quality":{}}`)
	bogus := writeProjectJSON(t, `{"quality":{"level":"maximum"}}`)
	broken := writeProjectJSON(t, `{not json`)
	missing := filepath.Join(t.TempDir(), "nope.json")

	cases := []struct {
		name    string
		paths   []string
		want    Level
		wantSet bool
	}{
		{"no paths", nil, Off, false},
		{"no block anywhere", []string{none, missing, broken}, Off, false},
		{"first block wins", []string{"", missing, none, strict, auto}, Strict, true},
		{"auto", []string{auto, strict}, Auto, true},
		{"block without level is the schema default off", []string{empty, strict}, Off, true},
		{"unknown level is skipped", []string{bogus, auto}, Auto, true},
		{"only an unknown level", []string{bogus}, Off, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, set := ProjectLevel(c.paths...)
			if got != c.want || set != c.wantSet {
				t.Fatalf("ProjectLevel = %q,%v want %q,%v", got, set, c.want, c.wantSet)
			}
		})
	}
}

// The kill switch is read live from the daemon's environment on every call.
func TestGatesDisabled(t *testing.T) {
	for _, c := range []struct {
		val  string
		want bool
	}{
		{"", false}, {"on", false}, {"off", true}, {" OFF ", true}, {"bogus", false},
	} {
		t.Setenv(EnvGates, c.val)
		if got := GatesDisabled(); got != c.want {
			t.Errorf("%s=%q: GatesDisabled() = %v, want %v", EnvGates, c.val, got, c.want)
		}
	}
	if EnvGates != "SWARMERY_QUALITY_GATES" {
		t.Errorf("EnvGates = %q", EnvGates)
	}
}
