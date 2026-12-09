package quality_test

// TestNoChange is the quality-gates plan's NO-CHANGE BASELINE.
//
// Every later phase of that plan adds a gate keyed on a phase's effective
// quality level. A project with no `quality` block and a phase doc with no
// `**Quality:**` row must come out of all of them exactly as it went in, and this
// test is what says so: it records what the daemon's existing machinery answers
// for such a fixture — the doc's header parse and lints, the deterministic
// test-first verdict on real git histories, the plan-doc copy-back, and the
// completion gate's answer on the review hand-over paths — and compares it with
// a golden captured from main's behaviour BEFORE any quality code existed.
//
// The golden (testdata/nochange/golden_test.go) was generated once, on the
// phase's tests-only first commit, with
//
//	go test ./internal/quality -run TestNoChange -update
//
// Later phases must keep it green WITHOUT regenerating it; a phase that has to
// change it is changing behaviour for projects that never asked, which is the
// one thing the plan promises not to do. Only the plan's final phase may extend
// it, by adding keys.

import (
	"context"
	"encoding/json"
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

var update = flag.Bool("update", false, "rewrite the TestNoChange golden (only ever on the baseline commit)")

const (
	fixturesFile = "testdata/nochange/fixtures_test.go"
	goldenFile   = "testdata/nochange/golden_test.go"
)

// stringConst reads the string constant name from a Go file without compiling it.
func stringConst(t *testing.T, file, name string) string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, id := range vs.Names {
				if id.Name != name || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					t.Fatalf("%s: const %s is not a string literal", file, name)
				}
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("%s: const %s: %v", file, name, err)
				}
				return s
			}
		}
	}
	t.Fatalf("%s: no const %s", file, name)
	return ""
}

func lintCodes[T any](ls []T, code func(T) string) []string {
	out := []string{}
	for _, l := range ls {
		out = append(out, code(l))
	}
	return out
}

func docBaseline(doc string, hasSuites bool) map[string]any {
	fl := func(l wsingest.ForecastLint) string { return l.Code }
	done, total := wsingest.CountCheckboxes(doc)
	cc := wsingest.CountCriteria(doc)
	return map[string]any{
		"tdd":      wsingest.ParseTDD(doc),
		"tddAllow": wsingest.ParseTDDAllow(doc),
		"verify":   wsingest.ParseDocVerify(doc),
		"review":   wsingest.ParseDocReview(doc),
		"effort":   wsingest.ParseEffort(doc),
		"checkboxes": map[string]int{
			"done": done, "total": total, "landOpen": cc.LandOpen, "manualOpen": cc.ManualOpen,
		},
		"lints": map[string][]string{
			"phaseDoc":         lintCodes(wsingest.LintPhaseDoc(doc), func(l wsingest.PhaseDocLint) string { return l.Code }),
			"tddWithoutSuites": lintCodes(wsingest.LintTDDWithoutSuites(doc, hasSuites), fl),
			"tddNoSuitesAtAll": lintCodes(wsingest.LintTDDWithoutSuites(doc, false), fl),
			"operatorUnmarked": lintCodes(wsingest.LintOperatorUnmarked(doc), fl),
			"guardOwnFiles":    lintCodes(wsingest.LintGuardOwnFiles(doc), fl),
		},
	}
}

// gitRepo is a throwaway repository the test-first check can read.
type gitRepo struct {
	t   *testing.T
	dir string
	git worktree.ExecGit
}

func newRepo(t *testing.T) *gitRepo {
	t.Helper()
	r := &gitRepo{t: t, dir: t.TempDir()}
	r.run("init", "-q")
	r.write("README.md", "fixture\n")
	r.commit("base")
	return r
}

func (r *gitRepo) run(args ...string) string {
	r.t.Helper()
	full := append([]string{"-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)
	out, err := r.git.Run(r.dir, full...)
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(out)
}

func (r *gitRepo) write(rel, body string) {
	r.t.Helper()
	p := filepath.Join(r.dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *gitRepo) commit(msg string) string {
	r.t.Helper()
	r.run("add", "-A")
	r.run("commit", "-q", "-m", msg)
	return r.run("rev-parse", "HEAD")
}

const checkScript = "test -f impl.txt\n"

func verdictBaseline(v tddcheck.Verdict) map[string]any {
	files := v.Files
	if files == nil {
		files = []string{}
	}
	return map[string]any{
		"verdict": v.Verdict, "pass": v.Pass, "class": v.Class, "check": v.Check,
		"files": files, "suite": v.Suite,
	}
}

func tddBaseline(t *testing.T, suites []tddcheck.Suite, allow []string) map[string]any {
	check := func(repo *gitRepo, base string, s []tddcheck.Suite) tddcheck.Verdict {
		r := &tddcheck.Runner{Git: repo.git, TmpRoot: t.TempDir()}
		return r.Check(context.Background(), tddcheck.Request{
			RepoRoot: repo.dir, Base: base, Head: repo.run("rev-parse", "HEAD"),
			Suites: s, Allow: allow,
		})
	}
	out := map[string]any{}

	// Tests first, failing there, passing at the tip, untouched between.
	{
		r := newRepo(t)
		base := r.run("rev-parse", "HEAD")
		r.write("checks/impl.check.sh", checkScript)
		r.commit("test: red")
		r.write("impl.txt", "done\n")
		r.commit("feat: green")
		out["testFirst"] = verdictBaseline(check(r, base, suites))
	}
	// Code and tests in one first commit.
	{
		r := newRepo(t)
		base := r.run("rev-parse", "HEAD")
		r.write("checks/impl.check.sh", checkScript)
		r.write("impl.txt", "done\n")
		r.commit("feat: everything at once")
		out["mixedFirstCommit"] = verdictBaseline(check(r, base, suites))
	}
	// Tests first, never made to pass.
	{
		r := newRepo(t)
		base := r.run("rev-parse", "HEAD")
		r.write("checks/impl.check.sh", checkScript)
		r.commit("test: red")
		r.write("other.txt", "not it\n")
		r.commit("feat: wrong thing")
		out["stillRed"] = verdictBaseline(check(r, base, suites))
	}
	// No commits at all.
	{
		r := newRepo(t)
		base := r.run("rev-parse", "HEAD")
		out["noCommits"] = verdictBaseline(check(r, base, suites))
	}
	// A project with no suites.
	{
		r := newRepo(t)
		base := r.run("rev-parse", "HEAD")
		r.write("impl.txt", "done\n")
		r.commit("feat: no tests")
		out["noSuites"] = verdictBaseline(check(r, base, nil))
	}
	return out
}

func copyBackBaseline(t *testing.T, doc string) map[string]any {
	ws := filepath.Join(t.TempDir(), "plan")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(ws, "phase-3-orders.md")
	if err := os.WriteFile(docPath, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	wt := t.TempDir()
	rel, err := worktree.LendPlanDoc(wt, docPath)
	if err != nil {
		t.Fatalf("LendPlanDoc: %v", err)
	}
	out := map[string]any{"lentAt": filepath.ToSlash(rel)}

	untouched, err := worktree.ReturnPlanDoc(wt, rel, docPath)
	out["untouchedCopied"] = untouched
	out["untouchedErr"] = err != nil

	ticked := strings.Replace(doc, "- [ ] the line items endpoint returns 200", "- [x] the line items endpoint returns 200", 1)
	if err := os.WriteFile(filepath.Join(wt, rel), []byte(ticked), 0o644); err != nil {
		t.Fatal(err)
	}
	copied, err := worktree.ReturnPlanDoc(wt, rel, docPath)
	out["tickedCopied"] = copied
	out["tickedErr"] = err != nil
	back, _ := os.ReadFile(docPath)
	done, total := wsingest.CountCheckboxes(string(back))
	out["afterTick"] = map[string]int{"done": done, "total": total}

	if err := os.WriteFile(filepath.Join(wt, rel), []byte("  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	emptied, err := worktree.ReturnPlanDoc(wt, rel, docPath)
	out["emptyCopied"] = emptied
	out["emptyErr"] = err != nil
	still, _ := os.ReadFile(docPath)
	out["emptyKeptWorkspaceDoc"] = string(still) == ticked

	if err := os.Remove(filepath.Join(wt, rel)); err != nil {
		t.Fatal(err)
	}
	gone, err := worktree.ReturnPlanDoc(wt, rel, docPath)
	out["deletedCopied"] = gone
	out["deletedErr"] = err != nil
	return out
}

func gateBaseline(doc string) map[string]any {
	_, total := wsingest.CountCheckboxes(doc)
	cc := wsingest.CountCriteria(doc)
	report := "Shipped the line items endpoint with its tests; every criterion verified by the suite and by hand."
	finished := phasegate.Input{
		CriteriaDone: total, CriteriaTotal: total,
		VerifyMode: wsingest.ParseDocVerify(doc), VerifyVerdict: phasegate.VerdictPass,
		CompletionReport: report, Ran: true, Dispatched: true,
		TDDMode: wsingest.ParseTDD(doc), TDDVerdict: phasegate.TDDVerdictPass,
	}
	scenarios := map[string]phasegate.Input{}
	scenarios["fresh"] = phasegate.Input{
		CriteriaTotal: total, ManualOpen: cc.ManualOpen,
		VerifyMode: wsingest.ParseDocVerify(doc), TDDMode: wsingest.ParseTDD(doc),
	}
	scenarios["finished"] = finished

	in := finished
	in.ReviewHold = "incomplete: the review block names no verdict"
	scenarios["reviewIncomplete"] = in

	in = finished
	in.ReviewHold = "incomplete: the review block names no verdict"
	in.ReviewAccepted = true
	scenarios["reviewAccepted"] = in

	in = finished
	in.ReviewDecisionOpen = "D-4"
	scenarios["reviewHandedOver"] = in

	in = finished
	in.TDDVerdict = phasegate.TDDVerdictFail
	scenarios["tddFail"] = in

	in = finished
	in.TDDVerdict = phasegate.TDDVerdictFail
	in.TDDDecisionOpen = "D-5"
	scenarios["tddHandedOver"] = in

	in = finished
	in.TDDVerdict = phasegate.TDDVerdictFail
	in.TDDAccepted = true
	scenarios["tddAccepted"] = in

	in = finished
	in.TDDVerdict = ""
	scenarios["tddNeverChecked"] = in

	in = finished
	in.VerifyVerdict = phasegate.VerdictFail
	scenarios["verifyFail"] = in

	out := map[string]any{}
	for name, in := range scenarios {
		res := phasegate.Check(in)
		reasons := res.Reasons
		if reasons == nil {
			reasons = []string{}
		}
		out[name] = map[string]any{
			"state": res.State, "reasons": reasons, "holdsPlanBack": res.HoldsPlanBack(in),
		}
	}
	return out
}

// baseline computes the whole record. Deterministic: maps marshal with sorted
// keys, and nothing in it carries a path, a SHA or a time.
func baseline(t *testing.T) string {
	t.Helper()
	projectJSON := stringConst(t, fixturesFile, "ProjectJSON")
	doc := stringConst(t, fixturesFile, "PhaseDoc")
	docNoTDD := stringConst(t, fixturesFile, "PhaseDocNoTDD")

	pdir := filepath.Join(t.TempDir(), ".claude")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	pj := filepath.Join(pdir, "project.json")
	if err := os.WriteFile(pj, []byte(projectJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	suites := tddcheck.Suites(pj)

	record := map[string]any{
		"suites":   tddcheck.SuiteNames(suites),
		"doc":      docBaseline(doc, len(suites) > 0),
		"docNoTDD": docBaseline(docNoTDD, len(suites) > 0),
		"tdd":      tddBaseline(t, suites, wsingest.ParseTDDAllow(doc)),
		"copyBack": copyBackBaseline(t, doc),
		"gate":     gateBaseline(doc),
	}
	b, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	// The golden is a Go raw string; a backtick in a reason would end it.
	return strings.ReplaceAll(string(b), "`", `\`+"u0060") + "\n"
}

func writeGolden(t *testing.T, body string) {
	t.Helper()
	src := "// Code generated by `go test ./internal/quality -run TestNoChange -update`. DO NOT EDIT.\n" +
		"//\n" +
		"// TestNoChange's baseline, captured from main's behaviour before any quality\n" +
		"// code existed. Later phases keep it green without regenerating it.\n\n" +
		"package nochange\n\n" +
		"// Golden is the recorded baseline (JSON).\n" +
		"const Golden = `" + body + "`\n"
	if err := os.WriteFile(goldenFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNoChange(t *testing.T) {
	got := baseline(t)
	if *update {
		writeGolden(t, got)
		t.Logf("wrote %s", goldenFile)
		return
	}
	want := stringConst(t, goldenFile, "Golden")
	if got == want {
		return
	}
	gl, wl := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(gl) || i < len(wl); i++ {
		var g, w string
		if i < len(gl) {
			g = gl[i]
		}
		if i < len(wl) {
			w = wl[i]
		}
		if g != w {
			t.Fatalf("behaviour changed for a project with no quality configuration (line %d):\n got: %s\nwant: %s\n\nfull record:\n%s",
				i+1, g, w, got)
		}
	}
}
