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
	"net/http"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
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
	// TDDOptionRerun re-runs the check alone on the run branch as it stands —
	// no executor session, no commit. Offered for an `error` verdict (the check
	// never reached an answer, so once whatever stopped it is fixed, the same
	// branch deserves the same check again) and for a fixable `fail`, which a
	// `**TDD allow:**` row written after the check can change. A history `fail`
	// already has its answer.
	TDDOptionRerun = "rerun-check"
)

// TDDOptions is a failed check's decision option list as stored on its row.
var TDDOptions = []string{TDDOptionRelaunch, TDDOptionAccept, TDDOptionOff}

// TDDFixableOptions is the option list of a fixable failure's decision: the
// re-check first, since it is the one answer that neither discards the run's
// commits nor waives the check.
var TDDFixableOptions = []string{TDDOptionRerun, TDDOptionRelaunch, TDDOptionAccept, TDDOptionOff}

// TDDErrorOptions is the option list of the decision an `error` verdict opens.
var TDDErrorOptions = []string{TDDOptionRerun, TDDOptionAccept}

// The answers as recorded on the row and in the doc's `## Decisions`.
// TDDAnswerAccept is what phasegate.TDDDecisionSQL matches on.
const (
	TDDAnswerRelaunch = "relaunch from a clean branch"
	TDDAnswerAccept   = "accept as is"
	TDDAnswerOff      = "turn the test-first check off for this phase"
	TDDAnswerRerun    = "re-run the test-first check"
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
	case TDDOptionRelaunch, TDDOptionAccept, TDDOptionOff, TDDOptionRerun:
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
	// Verdict and Fix: which verdict the decision is about (an `error` offers
	// different answers than a `fail`) and its remedy.
	Verdict string `json:"verdict,omitempty"`
	Fix     string `json:"fix,omitempty"`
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
	if v.Line > 0 || v.Pattern != "" {
		fmt.Fprintf(&b, "\nWhere: line %d, pattern `%s`", v.Line, v.Pattern)
	}
	if out := strings.TrimSpace(v.Output); out != "" {
		b.WriteString("\nOutput of the failing run (tail):\n```\n" + out + "\n```")
	}
	if fix := strings.TrimSpace(v.Fix); fix != "" {
		b.WriteString("\nWhat to do: " + fix)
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

// tddNext is what tddFollowUp asks its caller to start once the run's slot is
// released: nothing, an automatic fix round, or one re-run of the check itself.
type tddNext int

const (
	tddNextNone tddNext = iota
	// tddNextFix — an executor fix round (startTDDFix).
	tddNextFix
	// tddNextRerun — the check once more on the same branch tip, before anyone is
	// asked (startTDDRerun). A suite can fail by chance; one failure of a check
	// that runs a suite is not yet evidence worth a person's attention.
	tddNextRerun
)

// tddRunsSuite reports whether a verdict comes from a check that executes a
// suite — the only kind a second run at the same commit can answer differently.
// A history failure (a mixed first commit, an edited red test) is read from git
// and reruns to the same answer; an `error` never reached an answer at all.
func tddRunsSuite(v tddcheck.Verdict) bool {
	if v.Verdict == tddcheck.VerdictError {
		return true
	}
	return v.Verdict == tddcheck.VerdictFail && (v.Check == tddcheck.CheckGreen || v.Check == tddcheck.CheckRed)
}

// tddTip is the branch tip a verdict was reached on: the verdict's own commit
// when the check judged the tip (green), otherwise the run branch's tip as it
// is now. "" when it cannot be read.
func (s *Service) tddTip(info phaseInfo, v tddcheck.Verdict) string {
	if v.Check == tddcheck.CheckGreen && v.Commit != "" {
		return v.Commit
	}
	return s.branchTip(info.RepoRoot, info.RunBranch)
}

// tddRerunKey keys s.tddReran: one automatic re-run per phase and branch tip.
func tddRerunKey(phaseID int64, tip string) string {
	return fmt.Sprintf("%d@%s", phaseID, tip)
}

// tddReranAt reports whether the check was already re-run automatically at tip.
func (s *Service) tddReranAt(phaseID int64, tip string) bool {
	if tip == "" {
		return false
	}
	_, ok := s.tddReran.Load(tddRerunKey(phaseID, tip))
	return ok
}

// tddFollowUp acts on the verdict tddStage just stamped and reports what the
// caller is to start once the run's slot is released.
//
// ran=false and a `not-applicable` do nothing. A failure of a check that runs a
// suite (green, red) and every `error` is first re-run once at the same branch
// tip (tddNextRerun) — unless a test-first decision is already open or accepted
// — and only the re-run's own failure goes on to a fix round or the operator.
// The "already re-run at this tip" fact is kept in memory (s.tddReran): a
// restart costs at most one more re-run per tip.
//
// An `error` never starts a fix round — nothing on the branch was judged, so
// the executor has nothing to repair — but it does reach the operator: the gate
// holds an errored phase, and a hold with no question behind it is one nobody
// can lift. Its decision offers rerun-check and accept (TDDErrorOptions).
func (s *Service) tddFollowUp(phaseID int64, info phaseInfo, v tddcheck.Verdict, ran bool) tddNext {
	return s.tddFollow(phaseID, info, v, ran, true)
}

// tddFollow is tddFollowUp; mayRerun=false rules the re-run out — the path a
// re-run whose admission was refused falls back on.
func (s *Service) tddFollow(phaseID int64, info phaseInfo, v tddcheck.Verdict, ran, mayRerun bool) tddNext {
	if !ran {
		return tddNextNone
	}
	switch v.Verdict {
	case tddcheck.VerdictPass:
		s.setTDDFixRound(phaseID, 0)
		s.closeMootTDDDecision(phaseID, info)
		return tddNextNone
	case tddcheck.VerdictFail, tddcheck.VerdictError:
	default:
		return tddNextNone
	}
	latest, has, err := store.LatestTDDDecision(s.DB, info.WorkspaceTaskID, phaseID)
	if err != nil {
		log.Printf("error: phaserun: phase=%d test-first decisions unreadable: %v — no fix round, no decision", phaseID, err)
		return tddNextNone
	}
	round := s.tddFixRoundOf(phaseID)
	tip := ""
	if tddRunsSuite(v) {
		tip = s.tddTip(info, v)
	}
	switch {
	case has && latest.Status == store.DecisionDecided && strings.HasPrefix(latest.Answer, TDDAnswerAccept):
		// Accepted means accepted: the operator has already said this phase's
		// history stands as it is, and is not asked the same question per run.
		return tddNextNone
	case has && latest.Status == store.DecisionUndecided:
		// The question is already open. A run started around it does not earn new
		// automatic rounds; the open decision is refreshed with what failed now.
		s.handOverTDD(phaseID, info, v, round, s.tddReranAt(phaseID, tip))
		return tddNextNone
	case mayRerun && tip != "" && s.claimTDDRerun(phaseID, tip):
		// Before the merged case on purpose: a landed phase gets no fix round, but
		// a suite that failed once by chance still gets its second run before the
		// operator is asked about it.
		log.Printf("phaserun: phase=%d test-first check %s %s at %s — re-running it once before anyone is asked",
			phaseID, v.Check, v.Verdict, tip)
		return tddNextRerun
	case info.LandingState == landingMerged:
		// The phase's change request merged: new commits on its run branch land
		// nowhere, so a fix round would spend an executor session on work that
		// cannot reach main. The operator gets the decision instead (relaunch /
		// accept / tdd-off) — a check started by the missing-verdict sweep on a
		// landed phase is the case this exists for.
	case v.Verdict == tddcheck.VerdictFail && v.Class == tddcheck.ClassFixable && round < maxAutoTDDRounds:
		s.setTDDFixRound(phaseID, round+1)
		return tddNextFix
	}
	s.handOverTDD(phaseID, info, v, round, s.tddReranAt(phaseID, tip))
	return tddNextNone
}

// claimTDDRerun records the one automatic re-run at tip; false when it was
// already spent.
func (s *Service) claimTDDRerun(phaseID int64, tip string) bool {
	_, spent := s.tddReran.LoadOrStore(tddRerunKey(phaseID, tip), struct{}{})
	return !spent
}

// forgetTDDRerun drops the claim tddFollowUp made for a re-run that is not
// going to happen, so the tip still has its one re-run to spend.
func (s *Service) forgetTDDRerun(phaseID int64, info phaseInfo, v tddcheck.Verdict) {
	if tip := s.tddTip(info, v); tip != "" {
		s.tddReran.Delete(tddRerunKey(phaseID, tip))
	}
}

// startTDDRerun starts the re-run tddFollowUp asked for, through the same
// admission as a rerun-check answer and the sweep (AdmitTDDRecheck), spawned the
// way the sweep spawns it. Called after the run's slot was released: the
// re-check takes that slot itself. A refused admission forgets the claim — no
// re-run happened at this tip — and follows the verdict up as if no re-run had
// been possible, so the phase still gets its fix round or its decision.
func (s *Service) startTDDRerun(phaseID int64, info phaseInfo, v tddcheck.Verdict) {
	start, _, err := s.AdmitTDDRecheck(phaseID)
	if err == nil {
		log.Printf("phaserun: phase=%d test-first re-check started", phaseID)
		s.spawn(start)
		return
	}
	log.Printf("warning: phaserun: phase=%d automatic test-first re-check refused: %v — following the verdict up without it", phaseID, err)
	s.forgetTDDRerun(phaseID, info, v)
	if s.tddFollow(phaseID, info, v, true, false) == tddNextFix {
		s.startTDDFix(phaseID)
	}
}

// tddQuestion is the decision's question: what failed, and why the daemon
// stopped on its own.
// reran: the check was re-run automatically at this tip and failed again.
func tddQuestion(v tddcheck.Verdict, rounds int, reran bool) string {
	var b strings.Builder
	if v.Verdict == tddcheck.VerdictError {
		b.WriteString("The test-first check could not run")
		if r := strings.TrimRight(strings.TrimSpace(v.Reason), "."); r != "" {
			b.WriteString(": " + r)
		}
		b.WriteString(". Nothing on the branch was judged. ")
		if fix := strings.TrimSpace(v.Fix); fix != "" {
			b.WriteString("What to do: " + strings.TrimRight(fix, ".") + ". ")
		}
		b.WriteString("rerun-check runs the check again on the run branch as it stands (no new executor session); " +
			"accept keeps the work as it is.")
		return b.String()
	}
	if v.Class == tddcheck.ClassFixable {
		fmt.Fprintf(&b, "The test-first check still fails (%s) after %d automatic fix round(s)", v.Check, rounds)
		if reran {
			b.WriteString(" and 1 automatic re-check")
		}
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
	if fix := strings.TrimSpace(v.Fix); fix != "" {
		b.WriteString("What to do: " + strings.TrimRight(fix, ".") + ". ")
	}
	if v.Class == tddcheck.ClassFixable {
		b.WriteString("rerun-check runs the check again on the run branch as it stands, with the doc's " +
			"`**TDD allow:**` row as it is now (no new executor session); ")
	}
	b.WriteString("Relaunch discards the run's commits and starts the phase again from a clean branch; " +
		"accept keeps the work as it is; tdd-off turns the check off for this phase.")
	return b.String()
}

// handOverTDD ends the automatic part: the counter is parked at its bound and
// the operator's decision opened (or refreshed). reran: see tddQuestion.
func (s *Service) handOverTDD(phaseID int64, info phaseInfo, v tddcheck.Verdict, rounds int, reran bool) {
	s.setTDDFixRound(phaseID, maxAutoTDDRounds)
	g, err := json.Marshal(tddGuard{TDD: true, Check: v.Check, Class: v.Class, Commit: v.Commit,
		Suite: v.Suite, Files: v.Files, Rounds: rounds, Verdict: v.Verdict, Fix: v.Fix})
	if err != nil {
		g = []byte(`{"tdd":true}`)
	}
	options := TDDOptions
	question := tddQuestion(v, rounds, reran)
	switch {
	case v.Verdict == tddcheck.VerdictError:
		options = TDDErrorOptions
	case v.Class == tddcheck.ClassFixable:
		options = TDDFixableOptions
	case v.Class == tddcheck.ClassHistory && s.offersRaiseQuality(phaseID):
		// A history failure below strict: the operator may also raise the phase
		// (raise_quality.go). A copy — TDDOptions is shared.
		options = append(append([]string{}, TDDOptions...), QualityOptionRaise)
		question += " " + raiseQualityQuestion
	}
	row, created, err := store.UpsertTDDDecision(s.DB, info.WorkspaceTaskID, phaseID, question, options, string(g), s.ts())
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
	// Under autopilot the daemon may answer it (rerun-check) without a tick.
	s.autopilotAnswerSoon(info.WorkspaceTaskID, phaseID)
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
	if err := rewriteDecisionDoc(s.DB, phaseID, info.planDocPath(), func(body string) (string, error) {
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
		Commit: d.Commit, Output: d.Output, Suite: d.Suite, Reason: d.Reason,
		Fix: d.Fix, Line: d.Line, Pattern: d.Pattern, Churn: d.Churn}, round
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
//   - rerun-check: only the answer. The re-run is AdmitTDDRecheck's, admitted
//     by the caller BEFORE this call so a refusal leaves the decision open.
//
// The option must be one the decision itself offers: rerun-check is an error
// decision's, relaunch and tdd-off a failed check's.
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
	offered := d.OptionIDs
	if len(offered) == 0 {
		offered = TDDOptions
	}
	if !ValidTDDOption(opt) || !containsString(offered, opt) {
		return store.Decision{}, fmt.Errorf("%w %q (want %s)", ErrDecisionBadOption, ans.Option, strings.Join(offered, ", "))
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
		TDDOptionRerun:    TDDAnswerRerun,
	}[opt]
	if note := strings.Join(strings.Fields(ans.Note), " "); note != "" {
		answer += " — " + note
	}
	if err := rewriteDecisionDoc(db, phaseID, docPath, func(body string) (string, error) {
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
	return s.relaunchClean(phaseID, info, d, "test-first relaunch")
}

// relaunchClean is the reset an operator's relaunch answer authorises — the
// test-first relaunch (RelaunchTDD) and the raise-quality one (RelaunchRaised)
// share it. In this order, steps 1–5 under the doc's lock (AD-14):
//
//  1. the run branch's tip archived under refs/swarmery/attempts/phase-<id>/<n>
//     (archiveAttempt) — refused ⇒ the relaunch is refused, nothing touched;
//  2. the `## Attempts` entry appended, the old Completion Report moved into it,
//  3. and the doc's executable criteria unticked — 2 and 3 in one write; a
//     write error is returned (the ref stays, harmless);
//  4. the run branch and its commits deleted;
//  5. the stamped test-first verdict and both round counters cleared;
//  6. a fresh run.
//
// A crash between steps leaves extra history, never less. d is the answered
// decision the caller checked; why names it in the log.
func (s *Service) relaunchClean(phaseID int64, info phaseInfo, d store.Decision, why string) (string, error) {
	if err := s.resetForRelaunch(phaseID, info, d, why); err != nil {
		return "", err
	}
	s.notify(info.WorkspaceTaskID)
	return s.StartWith(phaseID, StartOptions{Force: true})
}

// resetForRelaunch is relaunchClean's steps 1–5, under lockDoc.
func (s *Service) resetForRelaunch(phaseID int64, info phaseInfo, d store.Decision, why string) error {
	unlock := lockDoc(info.DocPath)
	defer unlock()
	a, err := s.archiveAttempt(info, s.attemptOutcome(phaseID, d), d.DecisionID, d.Answer)
	if err != nil {
		return fmt.Errorf("relaunch refused: %w", err)
	}
	if err := recordAttemptRouted(s.DB, phaseID, info.DocPath, a); err != nil {
		return fmt.Errorf("relaunch: record attempt %d: %w", a.N, err)
	}
	if a.Ref != "" {
		log.Printf("phaserun: phase=%d %s (%s): attempt %d archived as %s at %s", phaseID, why, d.DecisionID, a.N, a.Ref, a.Tip)
	}
	branch, existed, err := s.DeleteRunBranch(phaseID)
	if err != nil && !errors.Is(err, ErrNoRunBranch) {
		return err
	}
	if existed {
		log.Printf("phaserun: phase=%d %s (%s): run branch %s discarded on the operator's answer", phaseID, why, d.DecisionID, branch)
	}
	if _, err := s.DB.Exec(`UPDATE epic_phases SET tdd_verdict = '', tdd_detail = '', tdd_head = '', tdd_fix_round = 0, review_fix_round = 0 WHERE id = ?`,
		phaseID); err != nil {
		return err
	}
	return nil
}

// containsString reports whether xs holds x.
func containsString(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// TDDCodeOff refuses a re-run of the check for a phase that does not ask for it.
const TDDCodeOff = "tdd-off"

var opRecheckTDD = runBranchOp{gerund: "re-running the test-first check", participle: "checked again",
	noun: "test-first check", again: "re-run the check"}

// AdmitTDDRecheck is the rerun-check answer: the deterministic test-first check
// once more on the phase's run branch as it stands, outside any run — no
// executor session, no commit. Its verdict is stamped and followed up exactly
// like a run's: a pass closes the matter, an error or a fail opens (or
// refreshes) the decision again.
//
// Admission mirrors AdmitRepeatReviewAbortable: refusals are *ReverifyRefusal;
// on success the phase's run slot is held until start (or abort) returns.
// Call exactly one of start and abort.
func (s *Service) AdmitTDDRecheck(phaseID int64) (start, abort func(), err error) {
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case info.TDDMode == "" || info.TDDMode == TDDOff:
		return nil, nil, refuseReverify(http.StatusUnprocessableEntity, TDDCodeOff,
			"this phase does not ask for the test-first check (its doc has no **TDD:** on line)")
	case info.RunBranch == "":
		return nil, nil, refuseReverify(http.StatusUnprocessableEntity, ReverifyCodeNoRunBranch,
			"the phase has no recorded run branch to check")
	case info.RunState == "running":
		return nil, nil, refuseReverify(http.StatusConflict, ReverifyCodeAlreadyRunning,
			"a run is already active for this phase")
	}
	if busy, err := s.planRunActive(info.WorkspaceTaskID); err != nil {
		return nil, nil, err
	} else if busy {
		return nil, nil, refuseReverify(http.StatusConflict, ReverifyCodePlanRunning,
			"a plan run is active for this plan — wait for it or cancel it before re-running the check")
	}
	if info.ProjectPath == "" {
		return nil, nil, ErrNoPath
	}
	// admitOnRunBranchAbortable resolves the repository on its own copy of info;
	// the check below needs it on this one.
	if info.RepoRoot, err = s.runRoot(info); err != nil {
		return nil, nil, err
	}
	next := tddNextNone
	var verdict tddcheck.Verdict
	inner, abort, err := s.admitOnRunBranchAbortable(phaseID, info, opRecheckTDD, func(acq worktree.Acquired) {
		v, ran := s.tddCheck(phaseID, info, info.RunStartPoint, acq.Branch)
		verdict = v
		next = s.tddFollowUp(phaseID, info, v, ran)
		s.notify(info.WorkspaceTaskID)
	})
	if err != nil {
		return nil, nil, err
	}
	return func() {
		inner()
		// After the slot is released, as runAndHandle does: a fix round and an
		// automatic re-check each take the phase's slot themselves. The re-check
		// is reached when a sweep- or answer-started check is the first failure
		// at its tip; a fix round when that re-check fails again with rounds left.
		switch next {
		case tddNextFix:
			s.startTDDFix(phaseID)
		case tddNextRerun:
			s.startTDDRerun(phaseID, info, verdict)
		}
		s.fireAutopilotDue(phaseID)
	}, abort, nil
}
