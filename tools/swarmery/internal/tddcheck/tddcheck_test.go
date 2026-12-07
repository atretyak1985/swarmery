package tddcheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// goSuite / webSuite are the two fixture suites every table below draws on: one
// matching Go tests, one matching the web app's component tests.
func goSuite() Suite {
	return Suite{Name: "go", Globs: []string{"**/*_test.go"}, Command: "go test ./...", Cwd: "tools/swarmery"}
}

func webSuite() Suite {
	return Suite{Name: "web", Globs: []string{"**/*.test.tsx", "**/*.test.ts"}, Command: "npm test", Cwd: "web"}
}

func TestSuitesReadsFirstDeclaringProjectJSON(t *testing.T) {
	dir := t.TempDir()
	// An unparsable file, then one with no tdd block, then the real one: the first
	// VALID declaration wins and the stumbles are skipped, never fatal.
	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte(`{"name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "good.json")
	body, _ := json.Marshal(map[string]any{
		"tdd": map[string]any{"suites": []Suite{goSuite(), webSuite()}},
	})
	if err := os.WriteFile(good, body, 0o644); err != nil {
		t.Fatal(err)
	}

	got := Suites(filepath.Join(dir, "missing.json"), broken, empty, good)
	if len(got) != 2 || got[0].Name != "go" || got[1].Name != "web" {
		t.Fatalf("Suites = %+v, want the two declared suites in order", got)
	}
	if got[0].Command != "go test ./..." || got[0].Cwd != "tools/swarmery" {
		t.Fatalf("first suite lost its fields: %+v", got[0])
	}
	if n := len(Suites()); n != 0 {
		t.Fatalf("Suites() with no paths = %d suites, want 0", n)
	}
}

// A suite with no globs, no command or no name can never be run or matched, so
// it is dropped rather than carried as a half-suite the runner would trip over.
func TestSuitesDropsIncompleteEntries(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "project.json")
	body := `{"tdd":{"suites":[
	  {"name":"","globs":["**/*_test.go"],"command":"go test ./..."},
	  {"name":"noglob","globs":[],"command":"go test ./..."},
	  {"name":"nocmd","globs":["**/*_test.go"],"command":"  "},
	  {"name":"ok","globs":["**/*_test.go"],"command":"go test ./...","timeoutSeconds":90}
	]}}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Suites(p)
	if len(got) != 1 || got[0].Name != "ok" || got[0].TimeoutSeconds != 90 {
		t.Fatalf("Suites = %+v, want only the complete entry", got)
	}
}

func TestRedCommit(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  string
		want string
	}{
		{"first line wins", "aaa111\nbbb222\nccc333\n", "aaa111"},
		{"leading blank lines skipped", "\n  \naaa111\nbbb222\n", "aaa111"},
		{"no commits", "\n\n", ""},
		{"empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := RedCommit(tc.out); got != tc.want {
				t.Fatalf("RedCommit(%q) = %q, want %q", tc.out, got, tc.want)
			}
		})
	}
}

func TestTestsOnly(t *testing.T) {
	suites := []Suite{goSuite(), webSuite()}
	for _, tc := range []struct {
		name      string
		files     []string
		wantOK    bool
		wantOther []string
	}{
		{
			name:   "every path is a test file",
			files:  []string{"tools/swarmery/internal/tddcheck/run_test.go", "tools/swarmery/web/src/x.test.tsx"},
			wantOK: true,
		},
		{
			name:      "mixed commit names its non-test paths",
			files:     []string{"internal/tddcheck/run_test.go", "internal/tddcheck/run.go", "README.md"},
			wantOK:    false,
			wantOther: []string{"internal/tddcheck/run.go", "README.md"},
		},
		{
			name:   "no files at all is not tests-only",
			files:  nil,
			wantOK: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ok, other := TestsOnly(suites, tc.files)
			if ok != tc.wantOK {
				t.Fatalf("TestsOnly ok = %v, want %v (other %v)", ok, tc.wantOK, other)
			}
			if tc.wantOther != nil && !reflect.DeepEqual(other, tc.wantOther) {
				t.Fatalf("TestsOnly other = %v, want %v", other, tc.wantOther)
			}
		})
	}
}

func TestTouchedSuites(t *testing.T) {
	suites := []Suite{goSuite(), webSuite()}
	for _, tc := range []struct {
		name  string
		files []string
		want  []string
	}{
		{"only web tests touch the web suite", []string{"web/src/a.test.tsx"}, []string{"web"}},
		{"only go tests touch the go suite", []string{"internal/x/y_test.go"}, []string{"go"}},
		{"both", []string{"internal/x/y_test.go", "web/src/a.test.ts"}, []string{"go", "web"}},
		{"neither", []string{"README.md"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, s := range TouchedSuites(suites, tc.files) {
				got = append(got, s.Name)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("TouchedSuites = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFrozenHonoursAllow(t *testing.T) {
	files := []string{"internal/a_test.go", "internal/b_test.go", "web/src/c.test.tsx"}
	got := Frozen(files, []string{"internal/b_test.go"})
	want := []string{"internal/a_test.go", "web/src/c.test.tsx"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Frozen = %v, want %v", got, want)
	}
	// A glob in the allow list is honoured too (GuardAllowed's dialect).
	if got := Frozen(files, []string{"web/**"}); !reflect.DeepEqual(got, []string{"internal/a_test.go", "internal/b_test.go"}) {
		t.Fatalf("Frozen with a glob allow = %v", got)
	}
}

func TestSuiteTimeoutIsTheSmallerBound(t *testing.T) {
	for _, tc := range []struct {
		name       string
		suiteSecs  int
		cmdTimeout time.Duration
		want       time.Duration
	}{
		{"suite is stricter", 60, 30 * time.Minute, time.Minute},
		{"cmd timeout is stricter", 3600, 10 * time.Minute, 10 * time.Minute},
		{"suite unset falls back to cmd", 0, 10 * time.Minute, 10 * time.Minute},
		{"cmd off falls back to suite", 120, 0, 2 * time.Minute},
		{"both unset", 0, 0, DefaultSuiteTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := SuiteTimeout(tc.suiteSecs, tc.cmdTimeout); got != tc.want {
				t.Fatalf("SuiteTimeout(%d, %s) = %s, want %s", tc.suiteSecs, tc.cmdTimeout, got, tc.want)
			}
		})
	}
}

// The stamped verdict string is what phasegate reads, so the mapping from the
// struct to it is pinned here rather than inferred at the call site.
func TestVerdictStamp(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    Verdict
		want string
	}{
		{"pass", Verdict{Verdict: VerdictPass, Pass: true}, VerdictPass},
		{"not applicable", NotApplicable("no suites"), VerdictNotApplicable},
		{"fail", Fail(ClassHistory, CheckTestsOnly, "x"), VerdictFail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.v.Verdict != tc.want {
				t.Fatalf("Verdict = %q, want %q", tc.v.Verdict, tc.want)
			}
		})
	}
	if !NotApplicable("no suites").Pass {
		t.Fatal("a not-applicable verdict must not read as a failure")
	}
	if Fail(ClassFixable, CheckGreen, "boom").Pass {
		t.Fatal("a fail verdict must not read as a pass")
	}
}
