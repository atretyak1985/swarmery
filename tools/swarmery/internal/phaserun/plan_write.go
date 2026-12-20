package phaserun

// The daemon's writes of a phase's plan document (phase 14, SC-21).
//
// Every daemon-side write of a phase document of a plan kept in a project's
// specs/ asks planstate.WriteTarget where it goes: a local plan's document is
// rewritten where it lies, as it always was; a merged plan's is never written
// into the mirror or the operator's checkout of the default branch — the
// operator's answer to a decision is a commit on the phase's run branch, a
// relaunch's attempt entry waits for the phase's next run, and everything else
// goes to the plan's overlay, which the record branch carries to the default
// branch through one PR.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// planWriteTimeout bounds the git reads and writes of one routed doc write.
const planWriteTimeout = 60 * time.Second

// planDocRoute is where one write of a phase's plan document goes. routed is
// false when the document is written where it lies (the setting off, a plan
// not kept in specs/, a local plan, a state git cannot tell).
type planDocRoute struct {
	routed bool
	home   planhome.Home
	info   planstate.Info
	target planstate.Target
	rel    string
	seq    int
}

// resolvePlanDocRoute asks planstate.WriteTarget where by's write of the
// document at docPath — phase phaseID's — goes. Only a refusal of the write
// itself (planstate.ErrTrackedReadonly, planstate.ErrRecordUnmerged) is an
// error; a state that cannot be read leaves the write where it always went.
func resolvePlanDocRoute(ctx context.Context, db *sql.DB, phaseID int64, docPath string, by planstate.Writer) (planDocRoute, error) {
	var r planDocRoute
	if db == nil || docPath == "" || !planstate.BranchMode() {
		return r, nil
	}
	dir := filepath.Dir(docPath)
	planID := filepath.Base(dir)
	if filepath.Base(filepath.Dir(dir)) != "specs" {
		return r, nil
	}
	if _, _, ok := planhome.ParseDirName(planID); !ok {
		return r, nil
	}
	var (
		projectPath, runBranch, runState string
		seq                              int
	)
	if err := db.QueryRow(`SELECT COALESCE(p.path, ''), COALESCE(e.run_branch, ''), COALESCE(e.run_state, ''), e.seq
		  FROM epic_phases e JOIN tasks t ON t.id = e.workspace_task_id JOIN projects p ON p.id = t.project_id
		 WHERE e.id = ?`, phaseID).Scan(&projectPath, &runBranch, &runState, &seq); err != nil || projectPath == "" {
		return r, nil
	}
	home, err := planhome.Resolve(projectPath)
	if err != nil {
		return r, nil
	}
	info, err := planstate.Resolve(ctx, home, planID, planstate.Deps{DB: db})
	if err != nil {
		log.Printf("warning: phaserun: plan %s state unreadable, its doc is written where it lies: %v", planID, err)
		return r, nil
	}
	runRepo, err := (&Service{DB: db}).RunRoot(phaseID)
	if err != nil {
		runRepo = home.RepoRoot
	}
	rel := filepath.Base(docPath)
	t, err := planstate.WriteTarget(ctx, home, info, planstate.Write{
		By:      by,
		RelPath: rel,
		Run:     planstate.RunRef{Repo: runRepo, Branch: runBranch},
		Running: runState == "running",
	})
	if err != nil {
		return r, err
	}
	if t.Dest == planstate.DestWorkdir {
		return r, nil
	}
	return planDocRoute{routed: true, home: home, info: info, target: t, rel: rel, seq: seq}, nil
}

// rewritePlanDoc is the one daemon-side read-modify-write of phase phaseID's
// plan document at docPath for writer by, under the doc's lock: routed by
// planstate.WriteTarget (see the file comment), else rewritten in place. msg
// is the commit message a branch write carries.
func rewritePlanDoc(db *sql.DB, phaseID int64, docPath string, by planstate.Writer, msg string, edit func(body string) (string, error)) error {
	unlock := lockDoc(docPath)
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), planWriteTimeout)
	defer cancel()
	r, err := resolvePlanDocRoute(ctx, db, phaseID, docPath, by)
	if err != nil {
		return err
	}
	if !r.routed {
		return rewriteDocLocked(docPath, edit)
	}
	if _, _, err := planstate.Rewrite(ctx, r.home, r.info, r.target, r.rel, func(b []byte) ([]byte, error) {
		out, err := edit(string(b))
		return []byte(out), err
	}, msg, planstate.Deps{DB: db}); err != nil {
		return fmt.Errorf("write phase doc (%s): %w", r.target.Dest, err)
	}
	log.Printf("phaserun: phase=%d %s of %s written to the %s %s", phaseID, by, r.rel, r.target.Dest, r.target.Branch)
	return nil
}

// rewriteDecisionDoc is rewritePlanDoc for the operator's answer to a phase
// decision.
func rewriteDecisionDoc(db *sql.DB, phaseID int64, docPath string, edit func(body string) (string, error)) error {
	seq := phaseSeq(db, phaseID)
	return rewritePlanDoc(db, phaseID, docPath, planstate.WriterDecision,
		fmt.Sprintf("docs(specs): record decision for phase %d", seq), edit)
}

// phaseSeq is the phase's seq for a commit message (0 when unreadable).
func phaseSeq(db *sql.DB, phaseID int64) int {
	var seq int
	if db != nil {
		_ = db.QueryRow(`SELECT seq FROM epic_phases WHERE id = ?`, phaseID).Scan(&seq)
	}
	return seq
}

// phaseIDOf is d's phase (0 when it has none).
func phaseIDOf(phaseID *int64) int64 {
	if phaseID == nil {
		return 0
	}
	return *phaseID
}

// RewritePlanDoc is rewritePlanDoc for callers outside the package (the
// change-request poller's [LAND] tick): handled=false when the document is
// not routed — the caller then writes docPath as it always did.
func (s *Service) RewritePlanDoc(phaseID int64, docPath string, by planstate.Writer, msg string, edit func(body string) (string, error)) (handled bool, err error) {
	unlock := lockDoc(docPath)
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), planWriteTimeout)
	defer cancel()
	r, err := resolvePlanDocRoute(ctx, s.DB, phaseID, docPath, by)
	if err != nil || !r.routed {
		return false, err
	}
	if _, _, err := planstate.Rewrite(ctx, r.home, r.info, r.target, r.rel, func(b []byte) ([]byte, error) {
		out, err := edit(string(b))
		return []byte(out), err
	}, msg, planstate.Deps{DB: s.DB}); err != nil {
		return true, err
	}
	return true, nil
}

// TickLandRouted ticks the [LAND] criteria of phase phaseID's document where
// its plan's state says it is written (landpoll.PlanDocWriter). handled=false
// for a document that is not routed.
func (s *Service) TickLandRouted(phaseID int64, docPath string) (handled bool, ticked int, err error) {
	handled, err = s.RewritePlanDoc(phaseID, docPath, planstate.WriterLand,
		fmt.Sprintf("docs(specs): record phase %d landed", phaseSeq(s.DB, phaseID)),
		func(body string) (string, error) {
			out, n := wsingest.TickCriteriaByClassText(body, wsingest.ClassLand)
			ticked = n
			return out, nil
		})
	return handled, ticked, err
}

// admitRecord refuses a branch-mode run whose document has an edit the
// default branch does not have yet (planstate.ErrRecordUnmerged): it would
// work from a stale text. A state that cannot be read admits.
func (s *Service) admitRecord(info phaseInfo, place docPlace) error {
	if place.mode != DocBranch {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), planStateTimeout)
	defer cancel()
	_, err := planstate.WriteTarget(ctx, place.home, place.plan, planstate.Write{
		By:      planstate.WriterRun,
		RelPath: filepath.Base(info.DocPath),
		Run:     planstate.RunRef{Repo: info.RepoRoot},
	})
	if errors.Is(err, planstate.ErrRecordUnmerged) {
		return err
	}
	if err != nil {
		log.Printf("warning: phaserun: phase=%d plan record unreadable, the run is admitted: %v", info.ID, err)
	}
	return nil
}

// applyDeferredDoc commits, as a branch-mode run's first step, the write that
// waited for it (a relaunch's attempt entry): the document as that write left
// it, into the fresh worktree, committed alone.
func (s *Service) applyDeferredDoc(phaseID int64, info phaseInfo, place docPlace, wt string) {
	if place.mode != DocBranch || place.rel == "" || wt == "" {
		return
	}
	content, ok, err := planstate.TakeDeferred(place.home, place.planID, filepath.Base(info.DocPath))
	if err != nil {
		log.Printf("warning: phaserun: phase=%d deferred doc write unreadable: %v", phaseID, err)
		return
	}
	if !ok {
		return
	}
	if err := worktree.WriteDoc(wt, place.rel, content); err != nil {
		log.Printf("warning: phaserun: phase=%d deferred doc write not applied: %v", phaseID, err)
		return
	}
	if _, err := worktree.CommitDoc(context.Background(), wt, place.rel,
		fmt.Sprintf("docs(specs): record attempt for phase %d", info.Seq)); err != nil {
		log.Printf("warning: phaserun: phase=%d deferred doc write not committed: %v", phaseID, err)
	}
}

// recordAttemptRouted is recordAttempt for the plan the doc belongs to: a
// merged plan's branch-mode phase keeps the entry for its next run (the
// relaunch discards the branch it would go on), anything else writes docPath.
// The caller holds the doc's lock.
func recordAttemptRouted(db *sql.DB, phaseID int64, docPath string, a wsingest.Attempt) error {
	ctx, cancel := context.WithTimeout(context.Background(), planWriteTimeout)
	defer cancel()
	r, err := resolvePlanDocRoute(ctx, db, phaseID, docPath, planstate.WriterAttempt)
	if err != nil {
		return err
	}
	if !r.routed {
		return recordAttempt(docPath, a)
	}
	_, _, err = planstate.Rewrite(ctx, r.home, r.info, r.target, r.rel, func(b []byte) ([]byte, error) {
		out, err := attemptDoc(string(b), a)
		return []byte(out), err
	}, fmt.Sprintf("docs(specs): record attempt %d for phase %d", a.N, r.seq), planstate.Deps{DB: db})
	return err
}
