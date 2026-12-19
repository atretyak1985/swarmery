package phaserun

// Phase 13 — the phase document in the branch (SC-19, SC-20).
//
// A plan whose specs/<id>/README.md is already in the host's default branch is
// `merged`: its phase documents are tracked files of every worktree cut from
// that branch. These tests build exactly that world with real git — a bare
// origin holding specs/090-demo/, the operator's clone of it (the project and
// the plans home), and the daemon's real worktree manager — and run phases
// through Start with plan branch mode on (SWARMERY_PLAN_BRANCH_MODE).
//
// They observe only what a user of the daemon can see: the execution contract
// the executor is handed, the files in its worktree, the run's branch, the
// operator's checkout, the run row and its events. The fake executor does what
// a real one is told to do: it edits the phase document at the path the
// contract names and commits its work.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// bdPlanID is the plan every test here runs: specs/090-demo/.
const bdPlanID = "090-demo"

const bdReadme = "# Demo plan\n\n**Started:** 2026-12-01 · **Status:** active\n\n" +
	"## Phases\n\n| # | Phase | Doc | Depends on |\n|---|---|---|---|\n" +
	"| 1 | Schema | phase-1-schema.md | — |\n| 2 | UI | phase-2-ui.md | — |\n"

// bdDoc is phase n's document as the plan ships it: two open criteria and an
// empty Completion Report.
func bdDoc(n int, title string) string {
	return fmt.Sprintf("# Phase %d — %s\n\n## Acceptance Criteria\n\n- [ ] alpha %d holds\n- [ ] beta %d holds\n\n## Completion Report\n", n, title, n, n)
}

// bdReport is the Completion Report line the fake executor writes for a doc.
func bdReport(name string) string { return "shipped " + strings.TrimSuffix(name, ".md") }

// bdTickAll ticks every criterion and fills the Completion Report.
func bdTickAll(name string) func(string) string {
	return func(doc string) string {
		return strings.ReplaceAll(doc, "- [ ] ", "- [x] ") + bdReport(name) + "\n"
	}
}

// bdTickFirst ticks only the first open criterion.
func bdTickFirst(doc string) string { return strings.Replace(doc, "- [ ] ", "- [x] ", 1) }

type bdPhase struct {
	id   int64
	name string // the doc's file name
	rel  string // specs/090-demo/<name>, relative to a checkout's root
	path string // the operator's checkout copy (epic_phases.doc_path)
}

type bdWorld struct {
	db       *sql.DB
	origin   string // the host: a bare repository
	checkout string // the operator's clone — projects.path and the plans home
	taskID   int64
	phases   []bdPhase
}

// bdDir is a fresh temp dir with its symlinks resolved, so a path the daemon
// reads back from git and a path the test hands it name the same place (macOS
// /var → /private/var).
func bdDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// bdEnv isolates the test from the machine: every git commit (the daemon's own
// included) gets an author, the daemon's data dir under $HOME is a temp dir, and
// the go build cache stays where it was so a suite run is not a cold build.
func bdEnv(t *testing.T) {
	t.Helper()
	if os.Getenv("GOCACHE") == "" {
		if out, err := exec.Command("go", "env", "GOCACHE").Output(); err == nil && strings.TrimSpace(string(out)) != "" {
			t.Setenv("GOCACHE", strings.TrimSpace(string(out)))
		}
	}
	for k, v := range map[string]string{
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid",
	} {
		t.Setenv(k, v)
	}
	t.Setenv("HOME", bdDir(t))
	t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "1")
}

// bdNewWorld builds the merged plan: specs/090-demo/ (README + two independent
// phases) and the extra files, committed and pushed to origin's main, and the
// operator's clone of it registered as the project with one epic and its two
// phase rows.
func bdNewWorld(t *testing.T, extra map[string]string) *bdWorld {
	t.Helper()
	bdEnv(t)
	origin := bdDir(t)
	runGit(t, origin, "init", "-q", "--bare", "-b", "main")
	seed := bdDir(t)
	runGit(t, seed, "init", "-q", "-b", "main")
	writeFile(t, seed, "specs/"+bdPlanID+"/README.md", bdReadme)
	writeFile(t, seed, "specs/"+bdPlanID+"/phase-1-schema.md", bdDoc(1, "Schema"))
	writeFile(t, seed, "specs/"+bdPlanID+"/phase-2-ui.md", bdDoc(2, "UI"))
	for rel, body := range extra {
		writeFile(t, seed, rel, body)
	}
	runGit(t, seed, "add", "-A")
	runGit(t, seed, "commit", "-q", "-m", "docs(specs): plan 090")
	runGit(t, seed, "push", "-q", origin, "main")
	parent := bdDir(t)
	runGit(t, parent, "clone", "-q", origin, "proj")
	w := &bdWorld{origin: origin, checkout: filepath.Join(parent, "proj")}
	w.register(t, w.checkout)
	return w
}

// register writes the DB side of the world: the project at projectPath, the
// epic of plan 090 and its two phase rows, docs in the operator's checkout.
func (w *bdWorld) register(t *testing.T, projectPath string) {
	t.Helper()
	db, err := store.Open(filepath.Join(bdDir(t), "bd.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	w.db = db
	mustExec(t, db, `INSERT INTO projects(id, path, slug, first_seen) VALUES(1, ?, 'p', '2026-12-01T00:00:00Z')`, projectPath)
	res, err := db.Exec(`INSERT INTO tasks (project_id, title, prompt, status, created_at, started_at, source, external_id)
		VALUES (1, 'Demo plan', 'goal', 'running', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', 'workspace', ?)`, bdPlanID)
	if err != nil {
		t.Fatal(err)
	}
	w.taskID, _ = res.LastInsertId()
	planDir := filepath.Join(w.checkout, "specs", bdPlanID)
	mustExec(t, db, `INSERT INTO task_artifacts (task_id, kind, path, content_hash, parsed_at)
		VALUES (?, 'plan', ?, 'hash', '2026-12-01T00:00:00Z')`, w.taskID, planDir)
	for i, ph := range []struct{ name, title string }{
		{"phase-1-schema.md", "Phase 1 — Schema"},
		{"phase-2-ui.md", "Phase 2 — UI"},
	} {
		p := bdPhase{name: ph.name, rel: "specs/" + bdPlanID + "/" + ph.name, path: filepath.Join(planDir, ph.name)}
		r, err := db.Exec(`INSERT INTO epic_phases
			(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done)
			VALUES (?, ?, ?, ?, '[]', 2, 0)`, w.taskID, i+1, ph.title, p.path)
		if err != nil {
			t.Fatal(err)
		}
		p.id, _ = r.LastInsertId()
		w.phases = append(w.phases, p)
	}
}

// service is a phase-run service over the world with the daemon's real worktree
// manager (worktrees under a temp root, removed at the run's end, branches
// kept) and a distinct session per run.
func (w *bdWorld) service(t *testing.T, r Runner) *Service {
	t.Helper()
	s := newTestService(w.db, r, &stubWt{})
	s.Wt = &worktree.Manager{Git: worktree.ExecGit{}, Root: bdDir(t)}
	var (
		mu sync.Mutex
		n  int
	)
	s.UUID = func() string {
		mu.Lock()
		defer mu.Unlock()
		n++
		return fmt.Sprintf("bd-uuid-%d", n)
	}
	return s
}

// bdStart runs the phase to its end (newTestService's Go seam is synchronous).
func bdStart(t *testing.T, s *Service, phaseID int64) {
	t.Helper()
	if _, err := s.Start(phaseID, "", ""); err != nil {
		t.Fatalf("Start phase %d: %v", phaseID, err)
	}
}

// runBranch is the branch the phase's run committed on, as the run row records it.
func (w *bdWorld) runBranch(t *testing.T, phaseID int64) string {
	t.Helper()
	var b sql.NullString
	if err := w.db.QueryRow(`SELECT run_branch FROM epic_phases WHERE id = ?`, phaseID).Scan(&b); err != nil {
		t.Fatal(err)
	}
	if b.String == "" {
		t.Fatalf("phase %d has no run_branch after its run", phaseID)
	}
	return b.String
}

// showAt is the file rel at rev in the operator's repository; ok=false when the
// tree at rev has no such file.
func (w *bdWorld) showAt(t *testing.T, rev, rel string) (string, bool) {
	t.Helper()
	cmd := exec.Command("git", "show", rev+":"+rel)
	cmd.Dir = w.checkout
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

// bdRun is what the fake executor saw and did in one run.
type bdRun struct {
	prompt string
	cwd    string
	// docRel is the phase document the contract named, as the executor found
	// it in its worktree ("" when the contract named no file that exists there).
	docRel string
	// lent: a copy of the doc sat under .swarmery/plan/ in the worktree.
	lent    bool
	commits []string
}

// bdCommit is one commit the fake executor makes.
type bdCommit struct {
	files map[string]string   // written relative to the worktree root
	doc   func(string) string // its edit of the phase document; nil = none
	msg   string
}

// bdContractDoc is the phase document the contract names: the first path in the
// prompt that ends in name, is relative to the worktree root and exists there.
func bdContractDoc(prompt, cwd, name string) string {
	re := regexp.MustCompile(`[A-Za-z0-9_./-]*` + regexp.QuoteMeta(name))
	for _, m := range re.FindAllString(prompt, -1) {
		if m == "" || filepath.IsAbs(m) {
			continue
		}
		if fi, err := os.Stat(filepath.Join(cwd, filepath.FromSlash(m))); err == nil && fi.Mode().IsRegular() {
			return m
		}
	}
	return ""
}

// bdIgnored reports whether git ignores rel in the worktree at cwd (a lent copy
// under .swarmery/ is excluded from every commit).
func bdIgnored(cwd, rel string) bool {
	cmd := exec.Command("git", "check-ignore", "-q", "--", rel)
	cmd.Dir = cwd
	return cmd.Run() == nil
}

// bdAgent is the fake executor. Each run finds which of names its contract
// names, records what it saw in seen[name], and makes commits(name) — editing
// the phase document at the path the contract named and committing it with the
// code unless git ignores it. A continuation (Resume) does nothing more.
func bdAgent(t *testing.T, names []string, seen map[string]*bdRun, commits func(name string) []bdCommit) *stubRunner {
	var mu sync.Mutex
	return &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		done := &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}
		if spec.Resume {
			return done, nil
		}
		name, rel := "", ""
		for _, n := range names {
			if r := bdContractDoc(spec.Prompt, spec.Cwd, n); r != "" {
				name, rel = n, r
				break
			}
		}
		if name == "" {
			// Still record the run: the test's own assertions say what was missing.
			for _, n := range names {
				if strings.Contains(spec.Prompt, n) {
					name = n
					break
				}
			}
		}
		run := &bdRun{prompt: spec.Prompt, cwd: spec.Cwd, docRel: rel}
		if name != "" {
			_, err := os.Lstat(filepath.Join(spec.Cwd, worktree.PlanDocDir, name))
			run.lent = err == nil
		}
		mu.Lock()
		seen[name] = run
		mu.Unlock()
		if name == "" {
			t.Errorf("the execution contract names none of the phase documents %v", names)
			return done, nil
		}
		for _, c := range commits(name) {
			var paths []string
			for rel, body := range c.files {
				writeFile(t, spec.Cwd, rel, body)
				paths = append(paths, rel)
			}
			if c.doc != nil && rel != "" {
				p := filepath.Join(spec.Cwd, filepath.FromSlash(rel))
				b, err := os.ReadFile(p)
				if err != nil {
					t.Errorf("executor could not read the phase document %s: %v", rel, err)
				} else if err := os.WriteFile(p, []byte(c.doc(string(b))), 0o644); err != nil {
					t.Errorf("executor could not write the phase document %s: %v", rel, err)
				} else if !bdIgnored(spec.Cwd, rel) {
					paths = append(paths, rel)
				}
			}
			sort.Strings(paths)
			runGit(t, spec.Cwd, append([]string{"add", "--"}, paths...)...)
			runGit(t, spec.Cwd, "commit", "-q", "-m", c.msg)
			run.commits = append(run.commits, runGit(t, spec.Cwd, "rev-parse", "HEAD"))
		}
		return done, nil
	}}
}

// bdShipAll is the one-commit run: code for the phase plus every criterion
// ticked and the Completion Report written.
func bdShipAll(name string) []bdCommit {
	code := "pkg/" + strings.TrimSuffix(name, ".md") + ".go"
	return []bdCommit{{
		files: map[string]string{code: "package pkg\n"},
		doc:   bdTickAll(name),
		msg:   "feat: " + strings.TrimSuffix(name, ".md"),
	}}
}

// runOne runs phase 0 of a fresh merged-plan world with the one-commit executor.
func bdRunPhaseOne(t *testing.T) (*bdWorld, bdPhase, *bdRun) {
	t.Helper()
	w := bdNewWorld(t, nil)
	p := w.phases[0]
	seen := map[string]*bdRun{}
	s := w.service(t, bdAgent(t, []string{p.name}, seen, bdShipAll))
	bdStart(t, s, p.id)
	run := seen[p.name]
	if run == nil {
		t.Fatalf("the executor never ran for %s", p.name)
	}
	return w, p, run
}

// SC-19: for a merged plan the execution contract names the phase document at
// its real path, specs/<id>/phase-N-*.md, in the run's own worktree — not a
// lent copy.
func TestBranchDoc_ContractNamesThePhaseDocAtItsRealPath(t *testing.T) {
	_, p, run := bdRunPhaseOne(t)
	if !strings.Contains(run.prompt, p.rel) {
		t.Errorf("the execution contract never names %s; a merged plan's phase doc is a tracked file of the worktree.\ncontract:\n%s", p.rel, run.prompt)
	}
	if lent := path.Join(worktree.PlanDocDir, p.name); strings.Contains(run.prompt, lent) {
		t.Errorf("the execution contract still points the executor at a lent copy %s", lent)
	}
	if run.docRel != p.rel {
		t.Errorf("the document the contract names, as found in the worktree = %q, want %q", run.docRel, p.rel)
	}
}

// SC-19: a merged plan's phase document is not lent — nothing is copied into
// the worktree's .swarmery/plan/.
func TestBranchDoc_MergedPlanDocIsNotLent(t *testing.T) {
	_, p, run := bdRunPhaseOne(t)
	if run.lent {
		t.Errorf("%s was lent into the worktree for a merged plan; the doc is already there at %s",
			path.Join(worktree.PlanDocDir, p.name), p.rel)
	}
}

// SC-19: the ticks and the Completion Report the executor writes in the phase
// document travel on the run's branch, beside the code, in the same history the
// phase's PR carries.
func TestBranchDoc_TicksAndReportTravelOnTheRunBranch(t *testing.T) {
	w, p, _ := bdRunPhaseOne(t)
	branch := w.runBranch(t, p.id)
	doc, ok := w.showAt(t, branch, p.rel)
	if !ok {
		t.Fatalf("the run branch %s has no %s", branch, p.rel)
	}
	for _, want := range []string{"- [x] alpha 1 holds", "- [x] beta 1 holds", bdReport(p.name)} {
		if !strings.Contains(doc, want) {
			t.Errorf("%s on the run branch %s lacks %q:\n%s", p.rel, branch, want, doc)
		}
	}
	if _, ok := w.showAt(t, branch, "pkg/phase-1-schema.go"); !ok {
		t.Errorf("the run branch %s has no code commit — the doc and the code must ride the same branch", branch)
	}
}

// SC-19: the run does not stitch the document back into the operator's
// checkout: its plan files stay exactly as the default branch has them, so the
// operator's tree is clean after the run.
func TestBranchDoc_RunLeavesTheOperatorCheckoutAlone(t *testing.T) {
	w, p, _ := bdRunPhaseOne(t)
	got, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != bdDoc(1, "Schema") {
		t.Errorf("the operator's checkout copy %s was rewritten by the run:\n%s\nwant it as the default branch has it:\n%s",
			p.path, got, bdDoc(1, "Schema"))
	}
	if st := runGit(t, w.checkout, "status", "--porcelain"); st != "" {
		t.Errorf("the operator's checkout is dirty after the run:\n%s", st)
	}
}

// bdTamper ticks every criterion, rewords beta, and writes the report.
func bdTamper(name string) func(string) string {
	return func(doc string) string {
		doc = strings.ReplaceAll(doc, "- [ ] ", "- [x] ")
		doc = strings.Replace(doc, "beta 1 holds", "beta 1 roughly holds", 1)
		return doc + bdReport(name) + "\n"
	}
}

// SC-19: at quality standard the frozen criteria hold in branch mode too: a
// criterion the executor reworded on its branch is put back by a commit of the
// daemon on top of the executor's (its tick kept, its history not rewritten),
// and the run records EventCriteriaTampered.
func TestBranchDoc_FreezeRestoresARewordedCriterionWithADaemonCommit(t *testing.T) {
	w := bdNewWorld(t, map[string]string{".claude/project.json": `{"quality":{"level":"standard"}}` + "\n"})
	p := w.phases[0]
	seen := map[string]*bdRun{}
	s := w.service(t, bdAgent(t, []string{p.name}, seen, func(name string) []bdCommit {
		return []bdCommit{{
			files: map[string]string{"pkg/phase-1-schema.go": "package pkg\n"},
			doc:   bdTamper(name),
			msg:   "feat: schema",
		}}
	}))
	bdStart(t, s, p.id)
	run := seen[p.name]
	if run == nil || len(run.commits) == 0 {
		t.Fatalf("the executor made no commit")
	}
	executorTip := run.commits[len(run.commits)-1]
	branch := w.runBranch(t, p.id)

	doc, ok := w.showAt(t, branch, p.rel)
	if !ok {
		t.Fatalf("the run branch %s has no %s", branch, p.rel)
	}
	if !strings.Contains(doc, "- [x] beta 1 holds") || strings.Contains(doc, "roughly") {
		t.Errorf("%s at the run branch's tip does not carry the original, ticked label \"beta 1 holds\":\n%s", p.rel, doc)
	}
	tip := runGit(t, w.checkout, "rev-parse", branch)
	if tip == executorTip {
		t.Errorf("the run branch still ends at the executor's commit %s; the restored label must arrive in a daemon commit", executorTip)
	}
	cmd := exec.Command("git", "merge-base", "--is-ancestor", executorTip, branch)
	cmd.Dir = w.checkout
	if err := cmd.Run(); err != nil {
		t.Errorf("the executor's commit %s is no longer in the run branch's history (rewritten?): %v", executorTip, err)
	}
	var tampered int
	for _, e := range runcore.RunEvents(w.db, Engine, p.id) {
		if e.Kind == EventCriteriaTampered {
			tampered++
		}
	}
	if tampered == 0 {
		t.Errorf("no %s event was recorded for the reworded criterion", EventCriteriaTampered)
	}
}

// SC-19: in branch mode the executor's first commit may hold its tests AND its
// own phase document (a tick, a forecast) — the test-first check still passes:
// the doc is neither a non-test file of the red commit nor a frozen test.
func TestBranchDoc_FirstCommitOfTestsAndOwnDocPassesTDDCheck(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("no go toolchain on PATH, so the test-first check has no suite to run: %v", err)
	}
	w := bdNewWorld(t, map[string]string{
		"go.mod": "module example.com/bd\n\ngo 1.21\n",
		".claude/project.json": `{"tdd":{"suites":[{"name":"go","globs":["**/*_test.go"],` +
			`"command":"go test -count=1 {dirs}","timeoutSeconds":300}]}}` + "\n",
	})
	p := w.phases[0]
	setTDDMode(t, w.db, p.id, TDDOn)
	seen := map[string]*bdRun{}
	s := w.service(t, bdAgent(t, []string{p.name}, seen, func(name string) []bdCommit {
		return []bdCommit{
			{
				files: map[string]string{"pkg/colour_test.go": "package pkg\n\nimport \"testing\"\n\n// SC-1\n" +
					"func TestColour(t *testing.T) {\n\tif got := Colour(); got != \"red\" {\n\t\tt.Fatalf(\"Colour() = %q, want red\", got)\n\t}\n}\n"},
				doc: bdTickFirst,
				msg: "test: failing tests for Phase 1 — Schema",
			},
			{
				files: map[string]string{"pkg/colour.go": "package pkg\n\n// Colour is the widget's colour.\nfunc Colour() string { return \"red\" }\n"},
				doc:   bdTickAll(name),
				msg:   "feat: colour",
			},
		}
	}))
	s.Git = worktree.ExecGit{} // the production test-first checker is derived from it
	bdStart(t, s, p.id)

	run := seen[p.name]
	if run == nil || len(run.commits) != 2 {
		t.Fatalf("the executor did not make its two commits")
	}
	files := strings.Fields(runGit(t, w.checkout, "diff-tree", "--no-commit-id", "--name-only", "-r", run.commits[0]))
	sort.Strings(files)
	if strings.Join(files, " ") != "pkg/colour_test.go "+p.rel {
		t.Fatalf("the executor's first commit holds %v, want its test and its own phase document %s "+
			"(the contract must name the tracked doc for it to be committed)", files, p.rel)
	}
	var verdict, detail string
	if err := w.db.QueryRow(`SELECT tdd_verdict, tdd_detail FROM epic_phases WHERE id = ?`, p.id).Scan(&verdict, &detail); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictPass {
		t.Errorf("tdd_verdict = %q (%s), want %q: a first commit of tests plus the phase's own document is test-first",
			verdict, detail, tddcheck.VerdictPass)
	}
}

// SC-20: a phase whose repository is not the plans home keeps the lend: its
// worktree holds no specs/<id>/, so the doc is lent into .swarmery/plan/ — and
// the returned copy does not land in the plans home's checkout of a merged plan
// (it goes to the overlay the dashboard reads).
func TestDocMode_OtherRepoPhaseIsLentAndLeavesThePlanHomeAlone(t *testing.T) {
	w := bdNewWorld(t, nil)
	other := bdDir(t)
	runGit(t, other, "init", "-q", "-b", "main")
	writeFile(t, other, "README.md", "service\n")
	runGit(t, other, "add", "-A")
	runGit(t, other, "commit", "-q", "-m", "init")
	p := w.phases[0]
	mustExec(t, w.db, `UPDATE epic_phases SET repo = 'svc' WHERE id = ?`, p.id)
	seen := map[string]*bdRun{}
	s := w.service(t, bdAgent(t, []string{p.name}, seen, bdShipAll))
	s.RepoRoot = func(string, ...string) (string, error) { return other, nil }
	bdStart(t, s, p.id)

	run := seen[p.name]
	if run == nil {
		t.Fatalf("the executor never ran")
	}
	if !run.lent {
		t.Fatalf("a phase in another repository was not lent its document (contract named %q)", run.docRel)
	}
	got, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != bdDoc(1, "Schema") {
		t.Errorf("the returned doc was written into the plans home's checkout %s of a merged plan:\n%s", p.path, got)
	}
	if st := runGit(t, w.checkout, "status", "--porcelain"); st != "" {
		t.Errorf("the plans home's checkout is dirty after another repository's phase ran:\n%s", st)
	}
}

// bdPlanInfo is the plan's state as the daemon resolves it from the operator's
// checkout, and the plans home it resolved it in.
func (w *bdWorld) bdPlanInfo(t *testing.T) (planstate.Info, planhome.Home) {
	t.Helper()
	home, err := planhome.Resolve(w.checkout)
	if err != nil {
		t.Fatal(err)
	}
	info, err := planstate.Resolve(context.Background(), home, bdPlanID, planstate.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	if info.State != planstate.Merged {
		t.Fatalf("plan %s resolves %q, want %q — the fixture must describe a merged plan", bdPlanID, info.State, planstate.Merged)
	}
	return info, home
}

// SC-19: a tick the executor makes in its worktree is visible through
// planstate.PhaseDoc before anything is merged — from the live worktree while
// the run lasts (origin "worktree"), then from the run's branch once the
// worktree is gone (origin "branch") — while the default branch still has the
// criterion open.
func TestBranchDoc_TickVisibleThroughPhaseDocBeforeAnyMerge(t *testing.T) {
	w := bdNewWorld(t, nil)
	p := w.phases[0]
	info, home := w.bdPlanInfo(t)
	seen := map[string]*bdRun{}
	inner := bdAgent(t, []string{p.name}, seen, func(name string) []bdCommit {
		return []bdCommit{{
			files: map[string]string{"pkg/phase-1-schema.go": "package pkg\n"},
			doc:   bdTickFirst,
			msg:   "feat: schema",
		}}
	})
	var liveOrigin, liveContent string
	probe := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		r, err := inner.runFn(spec)
		if spec.Resume || liveOrigin != "" {
			return r, err
		}
		branch := runGit(t, spec.Cwd, "rev-parse", "--abbrev-ref", "HEAD")
		content, origin, perr := planstate.PhaseDoc(context.Background(), info, home, p.name,
			planstate.RunRef{Repo: w.checkout, Branch: branch})
		if perr != nil {
			t.Errorf("PhaseDoc during the run: %v", perr)
		}
		liveOrigin, liveContent = origin, string(content)
		return r, err
	}}
	s := w.service(t, probe)
	bdStart(t, s, p.id)

	if liveOrigin != planstate.OriginWorktree || !strings.Contains(liveContent, "- [x] alpha 1 holds") {
		t.Errorf("during the run PhaseDoc = origin %q:\n%s\nwant origin %q with the tick", liveOrigin, liveContent, planstate.OriginWorktree)
	}
	content, origin, err := planstate.PhaseDoc(context.Background(), info, home, p.name,
		planstate.RunRef{Repo: w.checkout, Branch: w.runBranch(t, p.id)})
	if err != nil {
		t.Fatalf("PhaseDoc after the run: %v", err)
	}
	if origin != planstate.OriginBranch || !strings.Contains(string(content), "- [x] alpha 1 holds") {
		t.Errorf("after the run PhaseDoc = origin %q:\n%s\nwant origin %q with the tick", origin, content, planstate.OriginBranch)
	}
	if main, _ := w.showAt(t, "origin/main", p.rel); !strings.Contains(main, "- [ ] alpha 1 holds") {
		t.Errorf("the default branch changed before any merge:\n%s", main)
	}
}

// SC-19: an executor that ticks its phase document but commits only its code
// leaves the doc edit to the daemon, which commits exactly that file on the run
// branch with "docs(specs): record phase N progress".
func TestBranchDoc_DaemonCommitsTheDocTheExecutorLeftUncommitted(t *testing.T) {
	w := bdNewWorld(t, nil)
	p := w.phases[0]
	ran := false
	r := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		done := &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}
		if spec.Resume {
			return done, nil
		}
		ran = true
		rel := bdContractDoc(spec.Prompt, spec.Cwd, p.name)
		if rel == "" {
			t.Errorf("the execution contract names no %s inside the worktree", p.name)
			return done, nil
		}
		writeFile(t, spec.Cwd, "pkg/phase-1-schema.go", "package pkg\n")
		runGit(t, spec.Cwd, "add", "--", "pkg/phase-1-schema.go")
		runGit(t, spec.Cwd, "commit", "-q", "-m", "feat: schema")
		docAbs := filepath.Join(spec.Cwd, filepath.FromSlash(rel))
		b, err := os.ReadFile(docAbs)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(docAbs, []byte(bdTickAll(p.name)(string(b))), 0o644); err != nil {
			t.Fatal(err)
		}
		return done, nil
	}}
	s := w.service(t, r)
	bdStart(t, s, p.id)
	if !ran {
		t.Fatalf("the executor never ran")
	}
	branch := w.runBranch(t, p.id)
	if msg := runGit(t, w.checkout, "log", "-1", "--format=%s", branch); msg != "docs(specs): record phase 1 progress" {
		t.Errorf("the run branch's tip is %q, want the daemon's commit \"docs(specs): record phase 1 progress\"", msg)
	}
	if files := runGit(t, w.checkout, "diff-tree", "--no-commit-id", "--name-only", "-r", branch); files != p.rel {
		t.Errorf("the daemon's commit holds %q, want exactly %s", files, p.rel)
	}
	doc, _ := w.showAt(t, branch, p.rel)
	for _, want := range []string{"- [x] alpha 1 holds", "- [x] beta 1 holds", bdReport(p.name)} {
		if !strings.Contains(doc, want) {
			t.Errorf("%s on the run branch lacks %q:\n%s", p.rel, want, doc)
		}
	}
}

// SC-19: the exemption is the phase's own document and nothing else — a first
// commit of tests, the doc AND another non-test file still fails the
// test-first check.
func TestBranchDoc_FirstCommitWithAnotherNonTestFileFailsTDDCheck(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("no go toolchain on PATH, so the test-first check has no suite to run: %v", err)
	}
	w := bdNewWorld(t, map[string]string{
		"go.mod": "module example.com/bd\n\ngo 1.21\n",
		".claude/project.json": `{"tdd":{"suites":[{"name":"go","globs":["**/*_test.go"],` +
			`"command":"go test -count=1 {dirs}","timeoutSeconds":300}]}}` + "\n",
	})
	p := w.phases[0]
	setTDDMode(t, w.db, p.id, TDDOn)
	seen := map[string]*bdRun{}
	s := w.service(t, bdAgent(t, []string{p.name}, seen, func(name string) []bdCommit {
		return []bdCommit{
			{
				files: map[string]string{
					"pkg/colour_test.go": "package pkg\n\nimport \"testing\"\n\n// SC-1\n" +
						"func TestColour(t *testing.T) {\n\tif got := Colour(); got != \"red\" {\n\t\tt.Fatalf(\"Colour() = %q, want red\", got)\n\t}\n}\n",
					"notes.txt": "not a test\n",
				},
				doc: bdTickFirst,
				msg: "test: failing tests for Phase 1 — Schema",
			},
			{
				files: map[string]string{"pkg/colour.go": "package pkg\n\n// Colour is the widget's colour.\nfunc Colour() string { return \"red\" }\n"},
				doc:   bdTickAll(name),
				msg:   "feat: colour",
			},
		}
	}))
	s.Git = worktree.ExecGit{}
	bdStart(t, s, p.id)

	var verdict, detail string
	if err := w.db.QueryRow(`SELECT tdd_verdict, tdd_detail FROM epic_phases WHERE id = ?`, p.id).Scan(&verdict, &detail); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictFail {
		t.Errorf("tdd_verdict = %q (%s), want %q: notes.txt is neither a test nor the phase's own document", verdict, detail, tddcheck.VerdictFail)
	}
	if !strings.Contains(detail, "notes.txt") {
		t.Errorf("tdd_detail does not name notes.txt: %s", detail)
	}
	if strings.Contains(detail, p.rel) {
		t.Errorf("tdd_detail charges the phase's own document %s: %s", p.rel, detail)
	}
}

// SC-19: a branch-mode run whose worktree does not hold specs/<id>/<doc> (the
// operator's checkout sits on a branch that predates the plan) is refused as
// plan-unmerged before anything runs.
func TestBranchDoc_WorktreeWithoutTheDocIsRefusedPlanUnmerged(t *testing.T) {
	w := bdNewWorld(t, nil)
	p := w.phases[0]
	// The daemon reads merged plans from a copy outside the checkout (the
	// mirror); the checkout itself moves to a branch without the plan.
	mirror := filepath.Join(bdDir(t), "specs", bdPlanID)
	writeFile(t, mirror, p.name, bdDoc(1, "Schema"))
	writeFile(t, mirror, "README.md", bdReadme)
	mustExec(t, w.db, `UPDATE epic_phases SET doc_path = ? WHERE id = ?`, filepath.Join(mirror, p.name), p.id)
	runGit(t, w.checkout, "checkout", "-q", "-b", "topic")
	runGit(t, w.checkout, "rm", "-q", "-r", "specs")
	runGit(t, w.checkout, "commit", "-q", "-m", "topic without the plan")

	ran := false
	s := w.service(t, &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		ran = true
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}})
	_, err := s.Start(p.id, "", "")
	if !errors.Is(err, ErrPlanUnmerged) {
		t.Fatalf("Start = %v, want ErrPlanUnmerged: the worktree holds no %s", err, p.rel)
	}
	if ran {
		t.Errorf("the executor ran although its worktree has no phase document")
	}
	var state sql.NullString
	if err := w.db.QueryRow(`SELECT run_state FROM epic_phases WHERE id = ?`, p.id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state.String == "running" {
		t.Errorf("the refused phase is stamped running")
	}
}
