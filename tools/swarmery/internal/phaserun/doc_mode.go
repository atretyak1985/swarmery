package phaserun

// The phase document in the run's branch (phase 13, SC-19, SC-20).
//
// A phase of a plan that is already in the default branch (planstate.Merged)
// has its document as a tracked file of every worktree cut from that branch:
// specs/<id>/<doc>. Lending a copy into .swarmery/plan/ and stitching it back
// afterwards is then pure overhead, and it keeps the document's progress out of
// the phase's PR. In the branch mode the run edits the document at its real
// path, the daemon commits what the executor left uncommitted, and the
// dashboard reads it from the run's worktree or branch (planstate.PhaseDoc)
// until the PR lands.
//
// The lend mode stays for everything else — a local plan, a plan under review,
// a phase whose repository is not the plans home, and the setting off — and its
// code path is the one it always was. The one addition there: a merged plan's
// phase in another repository returns its document into the plan's overlay dir
// (planstate.OverlayDir), because the mirror a merged plan is read from is
// read-only.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repopath"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// DocMode is how a phase run holds its document.
type DocMode string

const (
	// DocLend: the document is copied into the worktree's .swarmery/plan/ and
	// returned when the run ends (internal/worktree/plandoc.go).
	DocLend DocMode = "lend"
	// DocBranch: the document is edited at specs/<id>/<doc> in the worktree and
	// travels on the run's branch.
	DocBranch DocMode = "branch"
)

// ErrPlanUnmerged: a branch-mode run's worktree does not hold its phase
// document — the commit the run starts from predates the plan. The API answers
// 409 plan-unmerged.
var ErrPlanUnmerged = errors.New("the run's worktree does not hold the phase document: its plan is not merged into the commit the run starts from")

// planStateTimeout bounds the git reads that decide a run's document mode.
const planStateTimeout = 30 * time.Second

// docMode is DocBranch only when the setting is on, the plan is merged into the
// default branch, and the phase runs in the plans home's own repository; every
// other combination lends.
func docMode(on bool, info planstate.Info, home planhome.Home, phaseRepo string) DocMode {
	if !on || info.State != planstate.Merged || home.RepoRoot == "" || phaseRepo == "" {
		return DocLend
	}
	if filepath.Clean(home.RepoRoot) != filepath.Clean(phaseRepo) && !repopath.SameDir(home.RepoRoot, phaseRepo) {
		return DocLend
	}
	return DocBranch
}

// docPlace is where one run's document lives, decided at Start.
type docPlace struct {
	mode   DocMode
	planID string
	home   planhome.Home
	plan   planstate.Info
	// rel is the document's path in the worktree in the branch mode
	// (specs/<id>/<doc>); "" in the lend mode.
	rel string
	// overlay is the overlay copy a lend-mode phase of a merged plan returns its
	// document to; "" otherwise.
	overlay string
}

// resolveDocPlace decides the run's document mode. Lend — and nothing read —
// with the setting off, for a doc that is not a specs/<id>/ plan's, and when the
// plan's state cannot be read.
func (s *Service) resolveDocPlace(info phaseInfo) docPlace {
	p := docPlace{mode: DocLend}
	if !planstate.BranchMode() || info.ProjectPath == "" || info.DocPath == "" {
		return p
	}
	dir := filepath.Dir(info.DocPath)
	planID := filepath.Base(dir)
	if filepath.Base(filepath.Dir(dir)) != "specs" {
		return p
	}
	if _, _, ok := planhome.ParseDirName(planID); !ok {
		return p
	}
	home, err := planhome.Resolve(info.ProjectPath)
	if err != nil {
		return p
	}
	ctx, cancel := context.WithTimeout(context.Background(), planStateTimeout)
	defer cancel()
	plan, err := planstate.Resolve(ctx, home, planID, planstate.Deps{DB: s.DB})
	if err != nil {
		log.Printf("warning: phaserun: plan %s state unreadable, the phase doc is lent: %v", planID, err)
		return p
	}
	p.planID, p.home, p.plan = planID, home, plan
	p.mode = docMode(true, plan, home, info.RepoRoot)
	switch {
	case p.mode == DocBranch:
		p.rel = path.Join("specs", planID, filepath.Base(info.DocPath))
	case plan.State == planstate.Merged && home.ProjectPath != "":
		p.overlay = filepath.Join(planstate.OverlayDir(home, planID), filepath.Base(info.DocPath))
	}
	return p
}

// docInWorktree reports whether the worktree holds rel as a regular file
// reached without a symlink.
func docInWorktree(wt, rel string) bool {
	_, err := worktree.ReadDoc(wt, rel)
	return err == nil
}

// summaryRel is the plan summary's path in a branch-mode worktree.
func (info phaseInfo) summaryRel() string {
	if info.DocRel == "" {
		return ""
	}
	return path.Join(path.Dir(info.DocRel), worktree.PlanSummaryName)
}

// planDocPath is the phase's document as the plan keeps it
// (epic_phases.doc_path): the run's DocPath, unless the run moved its DocPath to
// the worktree copy (branch mode) or the overlay.
func (info phaseInfo) planDocPath() string {
	if info.PlanDocPath != "" {
		return info.PlanDocPath
	}
	return info.DocPath
}

// ownSpecPaths are the files under specs/ a branch-mode run may change: its own
// document, and the plan's SUMMARY.md when it is the plan's final phase. nil in
// the lend mode.
func (info phaseInfo) ownSpecPaths() []string {
	if info.DocMode != DocBranch || info.DocRel == "" {
		return nil
	}
	out := []string{info.DocRel}
	if info.FinalPhase {
		out = append(out, info.summaryRel())
	}
	return out
}

// isFinalPhase reports whether the phase has the highest seq of its plan.
func (s *Service) isFinalPhase(info phaseInfo) bool {
	var max int
	if err := s.DB.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM epic_phases WHERE workspace_task_id = ?`,
		info.WorkspaceTaskID).Scan(&max); err != nil {
		return false
	}
	return max > 0 && info.Seq == max
}

// syncBranchDoc is a branch-mode run's copy-back: the document is already where
// it belongs, so what is left is git. The executor's uncommitted edits of it are
// committed (`docs(specs): record phase N progress`); at quality standard and
// above the acceptance criteria are compared with the ones the run started with,
// ticks aside, and a reworded, added or deleted one is put back by a commit of
// the daemon (`docs(specs): restore phase N criteria`) and recorded as
// EventCriteriaTampered. The final phase's specs/<id>/SUMMARY.md is committed
// the same way. History is never rewritten: every fix is a new commit.
func (s *Service) syncBranchDoc(phaseID int64, info phaseInfo, sessionUUID, wtPath string, freeze *criteriaFreeze) {
	if wtPath == "" || info.DocRel == "" {
		return
	}
	unlock := lockDoc(info.DocPath)
	defer unlock()
	ctx := context.Background()
	commit := func(rel, msg string) {
		if _, err := os.Lstat(filepath.Join(wtPath, filepath.FromSlash(rel))); errors.Is(err, fs.ErrNotExist) {
			return
		}
		if wrote, err := worktree.CommitDoc(ctx, wtPath, rel, msg); err != nil {
			log.Printf("warning: phaserun: phase=%d %s not committed: %v", phaseID, rel, err)
		} else if wrote {
			log.Printf("phaserun: phase=%d committed %s on the run branch (%s)", phaseID, rel, msg)
		}
	}
	commit(info.DocRel, fmt.Sprintf("docs(specs): record phase %d progress", info.Seq))
	if freeze != nil {
		if text, err := worktree.ReadDoc(wtPath, info.DocRel); err != nil {
			log.Printf("warning: phaserun: phase=%d frozen criteria not checked, %s unreadable: %v", phaseID, info.DocRel, err)
		} else if out := freeze.apply(string(text)); out != string(text) {
			if err := worktree.WriteDoc(wtPath, info.DocRel, []byte(out)); err != nil {
				log.Printf("warning: phaserun: phase=%d frozen criteria not restored in %s: %v", phaseID, info.DocRel, err)
			} else {
				commit(info.DocRel, fmt.Sprintf("docs(specs): restore phase %d criteria", info.Seq))
			}
		}
		freeze.record(s, phaseID, sessionUUID)
	}
	if info.FinalPhase {
		commit(info.summaryRel(), fmt.Sprintf("docs(specs): record phase %d progress", info.Seq))
	}
}

// commitBranchDocTail commits what the daemon itself wrote into a branch-mode
// run's document after the executor was done (the review stage's `## Review`
// block, a hand-over note), right before the worktree goes away.
func (s *Service) commitBranchDocTail(phaseID int64, info phaseInfo, wtPath string) {
	if info.DocMode != DocBranch || wtPath == "" || info.DocRel == "" {
		return
	}
	unlock := lockDoc(info.DocPath)
	defer unlock()
	if wrote, err := worktree.CommitDoc(context.Background(), wtPath, info.DocRel,
		fmt.Sprintf("docs(specs): record phase %d progress", info.Seq)); err != nil {
		log.Printf("warning: phaserun: phase=%d %s not committed before the worktree is removed: %v", phaseID, info.DocRel, err)
	} else if wrote {
		log.Printf("phaserun: phase=%d committed the daemon's own edits of %s", phaseID, info.DocRel)
	}
}

// The lend-mode sentences of the execution contract a branch-mode run's prompt
// says differently (promptTemplate).
const (
	lendDocSentence = "The document has been lent into this worktree at: %s (relative to the worktree root) — edit it there. " +
		"Your edits are copied back to the operator's workspace when the run ends."
	lendReportClause = "editing the lent document IS how it reaches them"
)

// branchDocPrompt rewrites a lend-mode prompt for a branch-mode run: the
// document is a tracked file of the worktree, committed with the work, and the
// rest of the plan is not the phase's to edit. A prompt that does not carry the
// lend sentence (a template change) is returned with the branch note appended,
// so the run is never told the wrong path.
func branchDocPrompt(prompt string, info phaseInfo) string {
	branch := "The document is a tracked file of this worktree at: " + info.DocRel +
		" (relative to the worktree root) — edit it there and commit it with your work: it travels on this run's branch, in the same PR as the code, " +
		"and whatever you leave uncommitted the daemon commits when the run ends. " +
		"Edit no other file of the plan (its README.md, spec.md, manifest.json or another phase's document)"
	if info.FinalPhase {
		branch += "; as the plan's final phase you may also write the plan's summary at " + info.summaryRel()
	}
	branch += "."
	lend := fmt.Sprintf(lendDocSentence, info.DocRel)
	if strings.Contains(prompt, lend) {
		prompt = strings.Replace(prompt, lend, branch, 1)
	} else {
		prompt += "\n\n" + branch
	}
	return strings.Replace(prompt, lendReportClause, "editing that document IS how it reaches them", 1)
}

// branchTestFirstNote is what a branch-mode run adds to the test-first rule:
// its own document may ride in the first commit.
func branchTestFirstNote(info phaseInfo) string {
	if info.DocMode != DocBranch || info.DocRel == "" {
		return ""
	}
	return " Your own phase document (" + info.DocRel + ") may ride along in that first commit; no other non-test file may."
}

// tddExempt is the one path the test-first check does not charge as a non-test
// file of the run's first commit: a branch-mode run's own phase document. A
// recheck (which loads the phase afresh) decides the mode the way Start does.
func (s *Service) tddExempt(info phaseInfo) []string {
	if info.DocMode == DocBranch && info.DocRel != "" {
		return []string{info.DocRel}
	}
	if info.DocMode != "" || info.RepoRoot == "" {
		return nil
	}
	if p := s.resolveDocPlace(info); p.mode == DocBranch {
		return []string{p.rel}
	}
	return nil
}

// seedOverlay prepares a merged plan's lend-mode phase to return its document
// into the overlay: the overlay copy is seeded from src when it does not exist
// yet (so the copy-back compares and merges exactly as it does against a plan
// dir), and the project's service dir is kept out of git's view of the plans
// home. Returns the overlay copy's path, or "" when it could not be prepared —
// the run then returns its document where it always did.
func seedOverlay(p docPlace, src []byte) string {
	if p.overlay == "" {
		return ""
	}
	if err := os.MkdirAll(filepath.Dir(p.overlay), 0o755); err != nil {
		log.Printf("warning: phaserun: overlay %s: %v", filepath.Dir(p.overlay), err)
		return ""
	}
	excludeServiceDir(p.home)
	if _, err := os.Lstat(p.overlay); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(p.overlay, src, 0o644); err != nil {
			log.Printf("warning: phaserun: overlay %s: %v", p.overlay, err)
			return ""
		}
	}
	return p.overlay
}

// excludeServiceDir keeps the project's .swarmery/ service dir out of `git
// status` in the plans home when nothing ignores it yet — through the
// repository's own info/exclude, never a tracked .gitignore, so the operator's
// checkout stays clean. Best effort.
func excludeServiceDir(h planhome.Home) {
	if h.RepoRoot == "" || h.ProjectPath == "" {
		return
	}
	rel, err := filepath.Rel(h.RepoRoot, planhome.ServiceRoot(h.ProjectPath))
	if err != nil || !filepath.IsLocal(rel) {
		return
	}
	rel = filepath.ToSlash(rel) + "/"
	if exec.Command("git", "--no-optional-locks", "-C", h.RepoRoot, "check-ignore", "-q", "--", rel).Run() == nil {
		return
	}
	out, err := exec.Command("git", "--no-optional-locks", "-C", h.RepoRoot, "rev-parse", "--git-path", "info/exclude").Output()
	if err != nil {
		return
	}
	excl := strings.TrimSpace(string(out))
	if !filepath.IsAbs(excl) {
		excl = filepath.Join(h.RepoRoot, excl)
	}
	if err := os.MkdirAll(filepath.Dir(excl), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(excl, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString("\n/" + rel + "\n")
}

// inBranch moves info onto the worktree's copy of its document (the branch
// mode: DocPath is the tracked file the run edits, PlanDocPath the plan's).
func (s *Service) inBranch(info phaseInfo, rel, wt string) phaseInfo {
	info.DocMode, info.DocRel, info.PlanDocPath = DocBranch, rel, info.DocPath
	info.DocPath = filepath.Join(wt, filepath.FromSlash(rel))
	info.FinalPhase = s.isFinalPhase(info)
	return info
}

// branchDocOf is info as a later stage of a branch-mode run sees it (a
// re-verification on the run's worktree): the document is the worktree's
// tracked copy. Any other run, or a worktree without the doc, is info as is.
func (s *Service) branchDocOf(info phaseInfo, wt string) phaseInfo {
	if info.DocMode == DocBranch || wt == "" || !planstate.BranchMode() || info.ProjectPath == "" {
		return info
	}
	if info.RepoRoot == "" {
		root, err := s.runRoot(info)
		if err != nil {
			return info
		}
		info.RepoRoot = root
	}
	place := s.resolveDocPlace(info)
	if place.mode != DocBranch || !docInWorktree(wt, place.rel) {
		return info
	}
	return s.inBranch(info, place.rel, wt)
}

// adoptedDocOf is branchDocOf for a run adopted after a daemon restart, whose
// worktree is re-derived from its deterministic path.
func (s *Service) adoptedDocOf(phaseID int64, info phaseInfo) phaseInfo {
	if s.Wt == nil || !planstate.BranchMode() {
		return info
	}
	wt, err := s.Wt.Path(info.ProjectSlug, runcore.PhaseTaskName(phaseID))
	if err != nil {
		return info
	}
	return s.branchDocOf(info, wt)
}

// docDenials are lentDocDenials plus branchDocDenials.
func docDenials(info phaseInfo) []string {
	return append(lentDocDenials(info.DocPath), branchDocDenials(info)...)
}

// branchDocDenials is, in the branch mode, the document's path as a grader sees
// it: its cwd is the worktree, where the doc is specs/<id>/<doc>. nil otherwise.
func branchDocDenials(info phaseInfo) []string {
	if info.DocRel == "" || strings.ContainsAny(info.DocRel, ",()") {
		return nil
	}
	return []string{"Read(./" + info.DocRel + ")"}
}

// planDirDenials keep the test writer off the plan's other docs in the branch
// mode, where they are tracked files of the worktree (specs/<id>/**).
func planDirDenials(info phaseInfo) []string {
	if info.DocRel == "" {
		return nil
	}
	dir := path.Dir(info.DocRel)
	if strings.ContainsAny(dir, ",()") {
		return nil
	}
	return []string{"Read(./" + dir + "/**)"}
}
