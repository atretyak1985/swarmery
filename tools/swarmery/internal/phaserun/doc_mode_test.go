package phaserun

// Phase 13 — which document mode a phase run uses (SC-19, SC-20), and the lend
// mode that every other run keeps (SC-20).

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// SC-19, SC-20: the branch mode is chosen only when the setting is on, the plan
// is merged into the default branch, and the phase runs in the plans home's own
// repository. Every other combination lends the document.
func TestDocMode_BranchOnlyForSettingOnMergedPlanSameRepo(t *testing.T) {
	home := planhome.Home{ProjectPath: "/p", RepoRoot: "/p", SpecsDir: "/p/specs"}
	merged := planstate.Info{State: planstate.Merged, Dir: "/p/specs/090-demo"}
	cases := []struct {
		name string
		on   bool
		info planstate.Info
		home planhome.Home
		repo string
		want DocMode
	}{
		{"setting on, merged plan, same repository", true, merged, home, "/p", DocBranch},
		{"same repository spelled with a trailing slash", true, merged, home, "/p/", DocBranch},
		{"setting off", false, merged, home, "/p", DocLend},
		{"local plan", true, planstate.Info{State: planstate.Local, Dir: "/p/specs/090-demo"}, home, "/p", DocLend},
		{"plan under review", true, planstate.Info{State: planstate.PROpen, Dir: "/p/specs/090-demo"}, home, "/p", DocLend},
		{"merged plan, phase in another repository", true, merged, home, "/svc", DocLend},
		{"merged plan, phase repository unknown", true, merged, home, "", DocLend},
		{"merged plan, no plans home", true, merged, planhome.Home{}, "/p", DocLend},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := docMode(c.on, c.info, c.home, c.repo); got != c.want {
				t.Errorf("docMode(on=%v, state=%q, home=%q, repo=%q) = %q, want %q",
					c.on, c.info.State, c.home.RepoRoot, c.repo, got, c.want)
			}
		})
	}
}

// bdNewLocalWorld is a world whose plan is local: the host's default branch has
// no specs/, and the plan is the planning wizard's untracked draft in the
// operator's checkout.
func bdNewLocalWorld(t *testing.T) *bdWorld {
	t.Helper()
	bdEnv(t)
	origin := bdDir(t)
	runGit(t, origin, "init", "-q", "--bare", "-b", "main")
	seed := bdDir(t)
	runGit(t, seed, "init", "-q", "-b", "main")
	writeFile(t, seed, "README.md", "service\n")
	runGit(t, seed, "add", "-A")
	runGit(t, seed, "commit", "-q", "-m", "init")
	runGit(t, seed, "push", "-q", origin, "main")
	parent := bdDir(t)
	runGit(t, parent, "clone", "-q", origin, "proj")
	w := &bdWorld{origin: origin, checkout: filepath.Join(parent, "proj")}
	writeFile(t, w.checkout, "specs/"+bdPlanID+"/README.md", bdReadme)
	writeFile(t, w.checkout, "specs/"+bdPlanID+"/phase-1-schema.md", bdDoc(1, "Schema"))
	writeFile(t, w.checkout, "specs/"+bdPlanID+"/phase-2-ui.md", bdDoc(2, "UI"))
	w.register(t, w.checkout)
	return w
}

// SC-20: a local plan keeps the lend exactly as before — the document is lent
// into .swarmery/plan/, the contract names that copy, and the copy-back puts
// the executor's ticks and Completion Report into the plan dir.
func TestDocMode_LocalPlanIsLentAndCopiedBack(t *testing.T) {
	w := bdNewLocalWorld(t)
	p := w.phases[0]
	seen := map[string]*bdRun{}
	s := w.service(t, bdAgent(t, []string{p.name}, seen, bdShipAll))
	bdStart(t, s, p.id)

	run := seen[p.name]
	if run == nil {
		t.Fatalf("the executor never ran")
	}
	if !run.lent {
		t.Errorf("a local plan's phase doc was not lent into %s", worktree.PlanDocDir)
	}
	if want := filepath.ToSlash(filepath.Join(worktree.PlanDocDir, p.name)); run.docRel != want {
		t.Errorf("the contract named %q for a local plan, want the lent copy %q", run.docRel, want)
	}
	got, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- [x] alpha 1 holds", "- [x] beta 1 holds", bdReport(p.name)} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the plan dir's %s lacks %q after the copy-back:\n%s", p.name, want, got)
		}
	}
}

// SC-20: a phase of a merged plan that runs in another repository is lent its
// document, and the returned copy is written to the plan's overlay dir (the
// mirror of the default branch is read-only), where planstate.PhaseDoc finds
// it with origin "overlay".
func TestDocMode_OtherRepoPhaseReturnsItsDocToTheOverlay(t *testing.T) {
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

	if run := seen[p.name]; run == nil || !run.lent {
		t.Fatalf("a phase in another repository was not lent its document")
	}
	home, err := planhome.Resolve(w.checkout)
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(planstate.OverlayDir(home, bdPlanID), p.name)
	got, err := os.ReadFile(overlay)
	if err != nil {
		t.Fatalf("the returned doc was not written to the overlay %s: %v", overlay, err)
	}
	for _, want := range []string{"- [x] alpha 1 holds", bdReport(p.name)} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the overlay copy %s lacks %q:\n%s", overlay, want, got)
		}
	}
	info, err := planstate.Resolve(context.Background(), home, bdPlanID, planstate.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	content, origin, err := planstate.PhaseDoc(context.Background(), info, home, p.name, planstate.RunRef{})
	if err != nil {
		t.Fatalf("PhaseDoc: %v", err)
	}
	if origin != planstate.OriginOverlay || !strings.Contains(string(content), bdReport(p.name)) {
		t.Errorf("PhaseDoc = origin %q, content:\n%s\nwant origin %q with the returned report", origin, content, planstate.OriginOverlay)
	}
}

// A phase that is not its plan's last one but lists the plan's SUMMARY.md among
// its files may write it (an optional phase can follow the closing one).
func TestDocMode_APhaseThatNamesTheSummaryMayWriteIt(t *testing.T) {
	summary := "specs/" + bdPlanID + "/" + worktree.PlanSummaryName
	for _, named := range []bool{true, false} {
		doc := bdDoc(1, "Schema")
		if named {
			doc = strings.Replace(doc, "## Acceptance Criteria", "## Files to Create\n\n- Create `"+summary+"`.\n\n## Acceptance Criteria", 1)
		}
		w := bdNewWorld(t, map[string]string{"specs/" + bdPlanID + "/phase-1-schema.md": doc})
		p := w.phases[0]
		s := w.service(t, &stubRunner{})
		info := s.inBranch(phaseInfo{WorkspaceTaskID: w.taskID, Seq: 1, DocPath: p.path}, p.rel, w.checkout)
		got := strings.Join(info.ownSpecPaths(), " ")
		if has := strings.Contains(got, summary); has != named {
			t.Errorf("doc names the summary = %v: own paths %q", named, got)
		}
		if has := strings.Contains(branchDocPrompt("x", info), summary); has != named {
			t.Errorf("doc names the summary = %v: the contract offers it = %v", named, has)
		}
	}
}
