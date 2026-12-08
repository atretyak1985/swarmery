package phaserun

// What follows a test-first verdict (migration 0143, tdd.go for the check itself).
//
// A verdict that did not pass is one of two different things, and the difference
// is whether another commit can change it:
//
//   - `fixable` — the suite is still red at the tip, a red-commit test was edited
//     afterwards. The executor can repair that with NEW commits, so the daemon
//     sends the phase back to it on its own, at most maxAutoTDDRounds times, with
//     a prompt that says exactly what failed (TDDFixNote).
//   - `history` — the first commit was not tests-only, the tests were not red.
//     Nothing committed on top changes what the first commit was. The only repair
//     is a new history, which means discarding the run's commits, and that is
//     never the daemon's call. The operator is asked at once.
//
// A fixable failure that survives its rounds ends up at the same question. The
// three answers are the whole vocabulary: relaunch (the one path that discards
// commits, and only after this answer), accept (the verdict stands, the hold
// lifts), tdd-off (the doc retracts its opt-in).
//
// Nothing here rewrites history on the agent's behalf. The fix note forbids it to
// the executor in as many words, and RelaunchTDD refuses without the answer.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// maxAutoTDDRounds is how many fix rounds the daemon starts on its own after a
// fixable verdict. Two, where the review has one: a red suite is a narrower ask
// than a reviewer's findings and a second attempt at it is cheap, but a suite
// that two focused rounds could not turn green is a question for a person.
const maxAutoTDDRounds = 2

// The test-first decision's options, in the order the card shows them.
const (
	TDDOptionRelaunch = "relaunch"
	TDDOptionAccept   = "accept"
	TDDOptionOff      = "tdd-off"
)

// TDDOptions is the decision's option list as stored on its row.
var TDDOptions = []string{TDDOptionRelaunch, TDDOptionAccept, TDDOptionOff}

// The answers as recorded on the row and in the doc's `## Decisions`.
// TDDAnswerAccept is what phasegate.TDDDecisionSQL matches on.
const (
	TDDAnswerRelaunch = "relaunch from a clean branch"
	TDDAnswerAccept   = "accept as is"
	TDDAnswerOff      = "turn the test-first check off for this phase"
	// tddAnswerMoot closes a decision a later passing run made pointless.
	tddAnswerMoot = "moot — the test-first check passed on a later run"
)

// tddDecisionSource is the `(…)` of the doc's D-n line.
const tddDecisionSource = "stop: test-first"

// ErrTDDRelaunchNotAnswered: RelaunchTDD was called for a phase whose latest
// test-first decision is not an answered `relaunch` still waiting to be carried
// out. Discarding a run's commits has exactly one authorisation.
var ErrTDDRelaunchNotAnswered = errors.New("the phase has no test-first decision answered relaunch")

// ValidTDDOption reports whether option is one a test-first decision offers.
func ValidTDDOption(option string) bool {
	switch strings.TrimSpace(option) {
	case TDDOptionRelaunch, TDDOptionAccept, TDDOptionOff:
		return true
	}
	return false
}

// tddGuard is a test-first decision's guard_json. The marker is the FIRST key —
// store.DecisionTDDMarker is matched as encoding/json writes it.
type tddGuard struct {
	TDD    bool     `json:"tdd"`
	Check  string   `json:"check"`
	Class  string   `json:"class"`
	Commit string   `json:"commit,omitempty"`
	Suite  string   `json:"suite,omitempty"`
	Files  []string `json:"files,omitempty"`
	Rounds int      `json:"rounds"`
}

// TDDFixNote is the note a test-first fix round's prompt opens its contract
// with: what failed, where, and the one rule that makes the round worth running —
// the fix is new commits, never a different history.
func TDDFixNote(v tddcheck.Verdict, round int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "THIS PHASE WAS RETURNED BY THE TEST-FIRST CHECK (fix round %d of %d). ", round, maxAutoTDDRounds)
	b.WriteString("The daemon checked this branch's history against the phase's `**TDD:** on` claim and the check `")
	b.WriteString(v.Check)
	b.WriteString("` failed")
	if v.Suite != "" {
		b.WriteString(" in suite `" + v.Suite + "`")
	}
	if v.Commit != "" {
		b.WriteString(" at commit " + v.Commit)
	}
	if v.Reason != "" {
		b.WriteString(": " + strings.TrimRight(v.Reason, ". ") + ".")
	} else {
		b.WriteString(".")
	}
	if len(v.Files) > 0 {
		b.WriteString("\nFiles: " + strings.Join(v.Files, ", "))
	}
	if out := strings.TrimSpace(v.Output); out != "" {
		b.WriteString("\nOutput of the failing run (tail):\n```\n" + out + "\n```")
	}
	b.WriteString("\nFix it with NEW commits on top of this branch. The commits already here are immutable: ")
	b.WriteString("do NOT run `git rebase`, `git reset`, `git commit --amend`, do NOT force anything, and do NOT squash, ")
	b.WriteString("drop or reorder a commit — the check reads the history, and a rewritten one fails it for good. ")
	switch v.Check {
	case tddcheck.CheckFrozen:
		b.WriteString("A test from the first commit was changed afterwards: restore it to what the first commit says, in a new commit, and make the code satisfy it. ")
	case tddcheck.CheckGreen:
		b.WriteString("The suite must pass at the branch tip: fix the code, not the tests the first commit wrote. ")
	}
	b.WriteString("If the failing test itself is wrong, stop and say so instead of editing it.")
	return b.String()
}

// testFirstNote is the rule a `**TDD:** on` phase's executor reads before its
// first commit. "" when the project declares no suites: nothing will be checked,
// and the prompt stays the one it always was.
func testFirstNote(suites []tddcheck.Suite) string {
	if len(suites) == 0 {
		return ""
	}
	var globs []string
	for _, s := range suites {
		globs = append(globs, s.Name+": "+strings.Join(s.Globs, ", "))
	}
	return "TEST-FIRST PHASE. This phase's doc says `**TDD:** on`, and the daemon checks the branch's history when the run ends. " +
		"Your FIRST commit must contain test files only (" + strings.Join(globs, "; ") + ") and those tests must fail when run at that commit. " +
		"Only then write the code, in later commits, until the suites pass at the branch tip. " +
		"Do not edit, delete or weaken the first commit's tests afterwards, unless the doc's `**TDD allow:**` row names the file. " +
		"History is never rewritten: no `git rebase`, no `git reset`, no `git commit --amend`, no force — a mistake is fixed by a new commit."
}

// tddFixRoundOf reads the phase's automatic fix-round counter.
func (s *Service) tddFixRoundOf(phaseID int64) int {
	var n int
	if err := s.DB.QueryRow(`SELECT COALESCE(tdd_fix_round, 0) FROM epic_phases WHERE id = ?`, phaseID).Scan(&n); err != nil {
		log.Printf("error: phaserun: phase=%d tdd_fix_round unreadable: %v", phaseID, err)
		// Read as spent: an unreadable counter must not become an unbounded loop.
		return maxAutoTDDRounds
	}
	return n
}

func (s *Service) setTDDFixRound(phaseID int64, round int) {
	if _, err := s.DB.Exec(`UPDATE epic_phases SET tdd_fix_round = ? WHERE id = ?`, round, phaseID); err != nil {
		log.Printf("error: phaserun: phase=%d could not set tdd_fix_round: %v", phaseID, err)
	}
}

// tddFollowUp acts on the verdict tddStage just stamped and reports whether a
// fix round is to be started (by the caller, once the run's slot is released).
//
// ran=false, an `error` and a `not-applicable` do nothing: none of them is
// something a commit or one of the operator's three answers could change.
func (s *Service) tddFollowUp(phaseID int64, info phaseInfo, v tddcheck.Verdict, ran bool) (fix bool) {
	if !ran {
		return false
	}
	switch v.Verdict {
	case tddcheck.VerdictPass:
		s.setTDDFixRound(phaseID, 0)
		s.closeMootTDDDecision(phaseID, info)
		return false
	case tddcheck.VerdictFail:
	default:
		return false
	}
	latest, has, err := store.LatestTDDDecision(s.DB, info.WorkspaceTaskID, phaseID)
	if err != nil {
		log.Printf("error: phaserun: phase=%d test-first decisions unreadable: %v — no fix round, no decision", phaseID, err)
		return false
	}
	round := s.tddFixRoundOf(phaseID)
	switch {
	case has && latest.Status == store.DecisionDecided && strings.HasPrefix(latest.Answer, TDDAnswerAccept):
		// Accepted means accepted: the operator has already said this phase's
		// history stands as it is, and is not asked the same question per run.
		return false
	case has && latest.Status == store.DecisionUndecided:
		// The question is already open. A run started around it does not earn new
		// automatic rounds; the open decision is refreshed with what failed now.
		s.handOverTDD(phaseID, info, v, round)
		return false
	case v.Class == tddcheck.ClassFixable && round < maxAutoTDDRounds:
		s.setTDDFixRound(phaseID, round+1)
		return true
	}
	s.handOverTDD(phaseID, info, v, round)
	return false
}

// tddQuestion is the decision's question: what failed, and why the daemon
// stopped on its own.
func tddQuestion(v tddcheck.Verdict, rounds int) string {
	var b strings.Builder
	if v.Class == tddcheck.ClassFixable {
		fmt.Fprintf(&b, "The test-first check still fails (%s) after %d automatic fix round(s)", v.Check, rounds)
	} else {
		fmt.Fprintf(&b, "The test-first check failed (%s)", v.Check)
	}
	if r := strings.TrimRight(strings.TrimSpace(v.Reason), "."); r != "" {
		b.WriteString(": " + r)
	}
	b.WriteString(". ")
	if v.Class != tddcheck.ClassFixable {
		b.WriteString("No further commit can change this. ")
	}
	b.WriteString("Relaunch discards the run's commits and starts the phase again from a clean branch; " +
		"accept keeps the work as it is; tdd-off turns the check off for this phase.")
	return b.String()
}

// handOverTDD ends the automatic part: the counter is parked at its bound and
// the operator's decision opened (or refreshed).
func (s *Service) handOverTDD(phaseID int64, info phaseInfo, v tddcheck.Verdict, rounds int) {
	s.setTDDFixRound(phaseID, maxAutoTDDRounds)
	g, err := json.Marshal(tddGuard{TDD: true, Check: v.Check, Class: v.Class, Commit: v.Commit,
		Suite: v.Suite, Files: v.Files, Rounds: rounds})
	if err != nil {
		g = []byte(`{"tdd":true}`)
	}
	row, created, err := store.UpsertTDDDecision(s.DB, info.WorkspaceTaskID, phaseID, tddQuestion(v, rounds), TDDOptions, string(g), s.ts())
	if err != nil {
		log.Printf("error: phaserun: phase=%d test-first decision could not be opened: %v", phaseID, err)
		return
	}
	verb := "refreshed"
	if created {
		verb = "raised"
	}
	log.Printf("phaserun: phase=%d test-first decision %s %s: %s", phaseID, row.DecisionID, verb, row.Question)
	s.notify(info.WorkspaceTaskID)
}

// closeMootTDDDecision closes an open test-first decision after a passing check:
// the question it asks no longer has a subject. The doc line is best-effort —
// the row is what the gate and the queue read.
func (s *Service) closeMootTDDDecision(phaseID int64, info phaseInfo) {
	d, has, err := store.LatestTDDDecision(s.DB, info.WorkspaceTaskID, phaseID)
	if err != nil || !has || d.Status != store.DecisionUndecided {
		return
	}
	answerMu.Lock()
	defer answerMu.Unlock()
	if err := rewriteDoc(info.DocPath, func(body string) (string, error) {
		return wsingest.AppendPhaseDecision(body,
			wsingest.FormatPhaseDecisionLine(d.Seq, tddDecisionSource, d.Question, tddAnswerMoot)), nil
	}); err != nil {
		log.Printf("warning: phaserun: phase=%d decision %s closed as moot, but its doc line was not written: %v", phaseID, d.DecisionID, err)
	}
	if _, err := store.DecideDecision(s.DB, d.ID, tddAnswerMoot, s.ts()); err != nil {
		log.Printf("error: phaserun: phase=%d moot test-first decision %s could not be closed: %v", phaseID, d.DecisionID, err)
		return
	}
	log.Printf("phaserun: phase=%d test-first decision %s closed: the check passed", phaseID, d.DecisionID)
}

// startTDDFix starts one automatic fix round. Called from the tail of
// runAndHandle's defer, after the slot was released. A refused start is logged
// and leaves the failed verdict stamped: the phase stays held, and the next
// start of it is an ordinary run.
func (s *Service) startTDDFix(phaseID int64) {
	uuid, err := s.StartWith(phaseID, StartOptions{Returned: true, TDDFix: true})
	if err != nil {
		log.Printf("warning: phaserun: phase=%d test-first fix round refused: %v — the failed verdict stays on the phase", phaseID, err)
		return
	}
	log.Printf("phaserun: phase=%d test-first fix round started uuid=%s", phaseID, uuid)
}

// stampedTDD reads back the verdict the last check stamped, with the round the
// phase is in — what a fix round's prompt is built from.
func (s *Service) stampedTDD(phaseID int64) (v tddcheck.Verdict, round int) {
	var verdict, detail string
	if err := s.DB.QueryRow(`SELECT tdd_verdict, tdd_detail, COALESCE(tdd_fix_round, 0) FROM epic_phases WHERE id = ?`, phaseID).
		Scan(&verdict, &detail, &round); err != nil {
		log.Printf("error: phaserun: phase=%d stamped TDD verdict unreadable: %v", phaseID, err)
		return tddcheck.Verdict{}, 0
	}
	var d tddDetailDTO
	_ = json.Unmarshal([]byte(detail), &d)
	return tddcheck.Verdict{Verdict: verdict, Class: d.Class, Check: d.Check, Files: d.Files,
		Commit: d.Commit, Output: d.Output, Suite: d.Suite, Reason: d.Reason}, round
}

// AnswerTDDDecision records the operator's answer to a test-first decision of
// phase phaseID: the `- **D-n** (stop: test-first) — … → …` line under the phase
// doc's `## Decisions`, then the row stamped decided. The doc is written before
// the row, as for every other per-phase decision.
//
//   - accept: nothing else. phasegate reads the answer and lifts the hold.
//   - tdd-off: the doc's `**TDD:**` header row becomes `off — operator, D-n`
//     (wsingest.SetTDDOff) and the row's tdd_mode follows at once, without
//     waiting for the next scan to re-derive it from the doc.
//   - relaunch: only the answer. The reset is RelaunchTDD's, which the caller
//     runs afterwards and which refuses without this answer.
//
// Errors: ErrDecisionNotFound, ErrDecisionNotOpen, ErrDecisionBadOption.
func AnswerTDDDecision(db *sql.DB, taskID, phaseID int64, decisionID string, ans GuardAnswer, now time.Time) (store.Decision, error) {
	answerMu.Lock()
	defer answerMu.Unlock()
	d, err := store.GetTaskDecision(db, taskID, decisionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (d.PhaseID == nil || *d.PhaseID != phaseID)) {
		return store.Decision{}, ErrDecisionNotFound
	}
	if err != nil {
		return store.Decision{}, err
	}
	if !store.IsTDDDecision(d) || d.Status != store.DecisionUndecided {
		return store.Decision{}, ErrDecisionNotOpen
	}
	opt := strings.TrimSpace(ans.Option)
	if !ValidTDDOption(opt) {
		return store.Decision{}, fmt.Errorf("%w %q (want %s)", ErrDecisionBadOption, ans.Option, strings.Join(TDDOptions, ", "))
	}
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ? AND workspace_task_id = ?`, phaseID, taskID).
		Scan(&docPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Decision{}, ErrDecisionNotFound
		}
		return store.Decision{}, err
	}
	answer := map[string]string{
		TDDOptionRelaunch: TDDAnswerRelaunch,
		TDDOptionAccept:   TDDAnswerAccept,
		TDDOptionOff:      TDDAnswerOff,
	}[opt]
	if note := strings.Join(strings.Fields(ans.Note), " "); note != "" {
		answer += " — " + note
	}
	if err := rewriteDoc(docPath, func(body string) (string, error) {
		if opt == TDDOptionOff {
			body = wsingest.SetTDDOff(body, "operator, "+d.DecisionID)
		}
		return wsingest.AppendPhaseDecision(body,
			wsingest.FormatPhaseDecisionLine(d.Seq, tddDecisionSource, d.Question, answer)), nil
	}); err != nil {
		return store.Decision{}, err
	}
	if opt == TDDOptionOff {
		if _, err := db.Exec(`UPDATE epic_phases SET tdd_mode = ? WHERE id = ?`, TDDOff, phaseID); err != nil {
			return store.Decision{}, err
		}
	}
	ok, err := store.DecideDecision(db, d.ID, answer, now.UTC().Format(time.RFC3339))
	if err != nil {
		return store.Decision{}, err
	}
	if !ok {
		return store.Decision{}, ErrDecisionNotOpen
	}
	return store.GetDecision(db, d.ID)
}

// RelaunchTDD carries out an answered `relaunch`: the run's criteria are
// unticked, its branch — commits included — is deleted, the stamped verdict and
// the round counter are cleared, and the phase is started again as a fresh run.
//
// This is the ONE path on which the daemon discards a test-first phase's
// commits, and it has one key: the phase's latest test-first decision, answered
// relaunch, with the failed verdict it was asked about still on the row. Without
// it — unanswered, answered otherwise, or already carried out — it refuses with
// ErrTDDRelaunchNotAnswered and touches nothing.
//
// A start refused after the reset (no free slot, a quota gate) is returned as
// the error it is; the reset stands, and the next plain start of the phase is
// the clean run the operator asked for.
func (s *Service) RelaunchTDD(phaseID int64) (sessionUUID string, err error) {
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return "", err
	}
	if info.RunState == "running" {
		return "", ErrRunning
	}
	d, has, err := store.LatestTDDDecision(s.DB, info.WorkspaceTaskID, phaseID)
	if err != nil {
		return "", err
	}
	stamped, _ := s.stampedTDD(phaseID)
	if !has || d.Status != store.DecisionDecided || !strings.HasPrefix(d.Answer, TDDAnswerRelaunch) ||
		stamped.Verdict != tddcheck.VerdictFail {
		return "", ErrTDDRelaunchNotAnswered
	}

	// The doc first: its ticks describe work that is about to stop existing, and
	// a fresh run reading them as done would have nothing left to do.
	if body, rerr := os.ReadFile(info.DocPath); rerr == nil {
		var labels []string
		for _, c := range wsingest.ListCriteria(string(body)) {
			if c.Done && c.Class == "" {
				labels = append(labels, c.Label)
			}
		}
		if len(labels) > 0 {
			if _, uerr := wsingest.UntickCriteria(info.DocPath, labels); uerr != nil {
				log.Printf("warning: phaserun: phase=%d relaunch could not untick the doc's criteria: %v", phaseID, uerr)
			}
		}
	}
	branch, existed, err := s.DeleteRunBranch(phaseID)
	if err != nil && !errors.Is(err, ErrNoRunBranch) {
		return "", err
	}
	if existed {
		log.Printf("phaserun: phase=%d test-first relaunch (%s): run branch %s discarded on the operator's answer", phaseID, d.DecisionID, branch)
	}
	if _, err := s.DB.Exec(`UPDATE epic_phases SET tdd_verdict = '', tdd_detail = '', tdd_head = '', tdd_fix_round = 0 WHERE id = ?`,
		phaseID); err != nil {
		return "", err
	}
	s.notify(info.WorkspaceTaskID)
	return s.StartWith(phaseID, StartOptions{Force: true})
}
