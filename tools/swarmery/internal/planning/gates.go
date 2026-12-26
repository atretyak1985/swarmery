package planning

// Staged wizard (SWARMERY_PLANNING_STAGES, on by default). With the setting on,
// PROCEED does not write the whole plan in one turn: the planner writes it in
// three stages — spec, plan, phases — and stops after each one in
// awaiting_review until the operator approves it (the next stage starts) or
// returns it with a remark (the same stage runs again).
//
//	Proceed (stages on)   →  proceeding, stage=spec
//	OnSessionTurns        →  awaiting_review + plan_dir   (stage-closing reply)
//	ApproveStage          →  proceeding, stage=next       (spec→plan→phases)
//	ApproveStage (phases) →  done                         (no planner turn)
//	ReturnStage(remark)   →  proceeding, same stage
//
// The file is named gates*.go, not stage*.go: stage.go is the plan-revision
// flow's "staged proposal", an unrelated meaning of the word.
//
// A row with stage '' is the one-shot wizard and never enters this file's
// paths, so with the setting off the PROCEED → PLAN SAVED → done path is
// unchanged. The stage instructions themselves (what each stage writes) are
// BuildStageMessage / BuildStageReturnMessage in prompt.go.

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// StatusAwaitingReview is the rest state of a staged wizard: a stage is written
// and waits for the operator's approve or return. Like awaiting_answer it is
// never reconciled by staleWindow — no process is expected to be alive.
const StatusAwaitingReview = "awaiting_review"

// Stage names one stage of a staged wizard; persisted in planning_sessions.stage
// (empty = the one-shot wizard).
type Stage string

// The stages, in the order a staged wizard walks them.
const (
	StageSpec   Stage = "spec"
	StagePlan   Stage = "plan"
	StagePhases Stage = "phases"
)

// Next returns the stage after s: spec→plan→phases. phases (the last stage)
// and any unknown value report ("", false).
func (s Stage) Next() (Stage, bool) {
	switch s {
	case StageSpec:
		return StagePlan, true
	case StagePlan:
		return StagePhases, true
	}
	return "", false
}

// valid reports whether s is one of the three stages.
func (s Stage) valid() bool {
	return s == StageSpec || s == StagePlan || s == StagePhases
}

// stageSavedMarker closes a stage: "STAGE SAVED: <stage> <abs dir>". The phases
// stage closes with planSavedMarker; a "PLAN SAVED: <dir>" reply closes
// whichever stage is running.
const stageSavedMarker = "STAGE SAVED:"

// stagesEnv switches the staged wizard on for new PROCEEDs.
const stagesEnv = "SWARMERY_PLANNING_STAGES"

// StagesEnabled reports whether SWARMERY_PLANNING_STAGES is on, through the
// settings resolver (stored → env → the registry default, on). Read per
// PROCEED, so a change applies to the next wizard that proceeds.
func StagesEnabled() bool {
	return settings.Bool(stagesEnv)
}

var (
	// ErrNotInReview: the wizard is not in awaiting_review (409).
	ErrNotInReview = errors.New("planning session is not awaiting a stage review")
	// ErrEmptyRemark: a stage return carried no remark — there is nothing for
	// the planner to redo the stage around (400).
	ErrEmptyRemark = errors.New("returning a stage requires a non-empty remark")
)

// admitReview loads the project's wizard and enforces the admission gate of
// ApproveStage/ReturnStage: a row exists, is awaiting_review and names a stage.
func (s *Service) admitReview(projectID int64) (*wizardRow, error) {
	row, err := s.newestWizard(projectID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNoSession
	}
	if row.status != StatusAwaitingReview || !Stage(row.stage).valid() {
		return nil, ErrNotInReview
	}
	return row, nil
}

// moveStage CAS-moves a wizard to status + stage from the status and stage the
// caller loaded, clearing the previous action's error (see setStatus). The loser
// of a race observes 0 rows and gets errLost.
func (s *Service) moveStage(row *wizardRow, status string, stage Stage, errLost error) error {
	res, err := s.DB.Exec(
		`UPDATE planning_sessions SET status=?, stage=?, last_error=NULL, updated_at=?
		  WHERE id=? AND status=? AND stage=?`,
		status, string(stage), s.ts(), row.id, row.status, row.stage)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errLost
	}
	s.notify(row.projectID)
	return nil
}

// ApproveStage accepts the stage under review. spec and plan move on to the
// next stage: the wizard goes back to proceeding and the returned text is the
// next stage's message, sent into the same planner session through the same
// resume path as Refine. Approving phases — the last stage — finishes the
// wizard (done) with no planner turn: text is "".
func (s *Service) ApproveStage(projectID int64) (text, sessionUUID string, err error) {
	a, err := s.ApproveStageWith(projectID)
	return a.Text, a.SessionUUID, err
}

// StageApproval is what approving a stage did. Done is the event the plan
// state code (internal/planstate, through the api's approve handler) waits for:
// the last stage — phases — was approved, the wizard is done, and PlanDir is
// the plan it approved, now ready to be sent for review.
type StageApproval struct {
	Text        string // the next stage's message; "" when Done
	SessionUUID string
	Done        bool
	PlanDir     string // the approved plan's dir when Done
}

// ApproveStageWith is ApproveStage reporting whether the approval finished the
// wizard, and with which plan dir.
func (s *Service) ApproveStageWith(projectID int64) (StageApproval, error) {
	row, err := s.admitReview(projectID)
	if err != nil {
		return StageApproval{}, err
	}
	next, ok := Stage(row.stage).Next()
	if !ok {
		if err := s.moveStage(row, StatusDone, Stage(row.stage), ErrNotInReview); err != nil {
			return StageApproval{}, err
		}
		log.Printf("planning: wizard uuid=%s done — staged plan at %q approved", row.uuid, row.planDir.String)
		return StageApproval{SessionUUID: row.uuid, Done: true, PlanDir: row.planDir.String}, nil
	}
	if err := s.moveStage(row, StatusProceeding, next, ErrNotInReview); err != nil {
		return StageApproval{}, err
	}
	return StageApproval{Text: s.stageMessage(row, next), SessionUUID: row.uuid}, nil
}

// stageMessage is the instruction that starts stage for the wizard in row: a
// wizard holding a specs/ reservation is told its reserved dir while it has
// none yet.
func (s *Service) stageMessage(row *wizardRow, stage Stage, decisionLines ...string) string {
	var target string
	if r, ok := s.reservationOf(row.uuid); ok && row.planDir.String == "" {
		target = filepath.Join(r.specsDir, fmt.Sprintf("%03d-<slug>", r.number))
	}
	return BuildStageMessageIn(stage, row.planDir.String, target, decisionLines...)
}

// ReturnStage sends the stage under review back with the operator's remark: the
// wizard goes back to proceeding on THE SAME stage, and the returned text asks
// the planner to rewrite that stage around the remark. A blank remark is
// refused before admission (ErrEmptyRemark).
func (s *Service) ReturnStage(projectID int64, remark string) (text, sessionUUID string, err error) {
	remark = strings.TrimSpace(remark)
	if remark == "" {
		return "", "", ErrEmptyRemark
	}
	row, err := s.admitReview(projectID)
	if err != nil {
		return "", "", err
	}
	stage := Stage(row.stage)
	if err := s.moveStage(row, StatusProceeding, stage, ErrNotInReview); err != nil {
		return "", "", err
	}
	return BuildStageReturnMessage(stage, row.planDir.String, remark), row.uuid, nil
}

// proceedStaged is Proceed's staged branch: the wizard moves to proceeding on
// the stage it was on — spec for a fresh one; a wizard that fell back to
// awaiting_answer mid-stage (failed resume, reply without a marker) resumes the
// stage it was writing rather than restarting the spec.
func (s *Service) proceedStaged(row *wizardRow) (text, sessionUUID string, err error) {
	stage := Stage(row.stage)
	if !stage.valid() {
		stage = StageSpec
	}
	if err := s.moveStage(row, StatusProceeding, stage, ErrNotAwaiting); err != nil {
		return "", "", err
	}
	return s.stageMessage(row, stage, s.recordDecisions(row.id)...), row.uuid, nil
}

// lastAssistantTurn is lastAssistantText with the turn's row id: the id is the
// anchor that tells a stage's own closing reply apart from the previous
// stage's, which stays the newest turn until the planner answers again.
func (s *Service) lastAssistantTurn(uuid string) (id int64, text string) {
	var t sql.NullString
	err := s.DB.QueryRow(`
		SELECT tr.id, tr.text
		  FROM turns tr JOIN sessions se ON se.id = tr.session_id
		 WHERE se.session_uuid=? AND tr.role='assistant' AND tr.text IS NOT NULL
		 ORDER BY tr.seq DESC LIMIT 1`, uuid).Scan(&id, &t)
	if err != nil || !t.Valid {
		return 0, ""
	}
	return id, t.String
}

// stageClose reads the stage-closing marker off a reply: the LAST of
// "STAGE SAVED: <stage> <dir>" and "PLAN SAVED: <dir>". stage is "" for a
// PLAN SAVED line (it closes whatever stage is running). found is false when
// the reply carries neither marker.
func stageClose(text string) (stage Stage, dir string, found bool) {
	si := strings.LastIndex(text, stageSavedMarker)
	pi := strings.LastIndex(text, planSavedMarker)
	if si < 0 && pi < 0 {
		return "", "", false
	}
	if pi > si {
		return "", extractPlanDir(text), true
	}
	rest := extractMarkerPath(text, stageSavedMarker)
	name, path, _ := strings.Cut(rest, " ")
	return Stage(name), strings.TrimSpace(path), true
}

// onStageTurn is OnSessionTurns for a staged wizard (non-empty stage). It reports
// whether it handled the turn; false hands it on to the interview paths
// (question parse, raw fallback), which a staged wizard shares with the
// one-shot one. Every no-change path returns WITHOUT notify (loop guard, see
// OnSessionTurns).
func (s *Service) onStageTurn(row *wizardRow) bool {
	turnID, text := s.lastAssistantTurn(row.uuid)
	if text == "" {
		return true // transcript not (yet) ingested
	}
	if row.stageTurnID.Valid && row.stageTurnID.Int64 == turnID {
		// The reply that closed the previous (or the returned) stage is still the
		// newest turn: the planner has not answered the new message yet.
		return true
	}
	if row.status != StatusProceeding && row.status != StatusGenerating {
		return false
	}
	marked, dir, found := stageClose(text)
	if !found {
		return false
	}
	if marked != "" && marked != Stage(row.stage) {
		s.failStage(row, "the planner closed stage "+string(marked)+" while the wizard was on stage "+row.stage)
		return true
	}
	if !s.planDirAccepted(row, dir) {
		s.failStage(row, "the planner closed stage "+row.stage+" with a plan dir off the plan dir convention: "+dir)
		return true
	}
	// CAS: a Cancel landing between the row read and this write must win.
	res, err := s.DB.Exec(
		`UPDATE planning_sessions
		    SET status=?, plan_dir=?, stage_turn_id=?, current_question=NULL, raw_reply=NULL,
		        last_error=NULL, updated_at=?
		  WHERE id=? AND status IN (?, ?) AND stage=?`,
		StatusAwaitingReview, dir, turnID, s.ts(), row.id,
		StatusProceeding, StatusGenerating, row.stage)
	if err != nil {
		log.Printf("error: planning: close stage uuid=%s: %v", row.uuid, err)
		return true
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return true // lost to a concurrent write — never overwrite it
	}
	log.Printf("planning: wizard uuid=%s stage %s written at %q — awaiting review", row.uuid, row.stage, dir)
	s.notify(row.projectID)
	if s.StageClosed != nil {
		s.StageClosed(StageClose{WizardID: row.id, ProjectID: row.projectID, Stage: Stage(row.stage), PlanDir: dir})
	}
	return true
}

// failStage ends a staged wizard whose closing reply cannot be trusted (another
// stage's marker, a plan dir the scanner never walks), with the reason on the
// row for the operator.
func (s *Service) failStage(row *wizardRow, reason string) {
	res, err := s.DB.Exec(
		`UPDATE planning_sessions SET status=?, last_error=?, updated_at=?
		  WHERE id=? AND status IN (?, ?)`,
		StatusFailed, reason, s.ts(), row.id, StatusProceeding, StatusGenerating)
	if err != nil {
		log.Printf("error: planning: fail stage uuid=%s: %v", row.uuid, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	log.Printf("warn: planning: wizard uuid=%s failed — %s", row.uuid, reason)
	s.notify(row.projectID)
}
