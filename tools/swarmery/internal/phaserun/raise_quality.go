package phaserun

// Escalation of a phase's quality level during execution (proportional quality
// gates, phase 6).
//
// A phase that ran below strict and failed in a way more checking is meant to
// catch — a review still failing after its automatic fix round (hand-over cause
// executor), or a test-first verdict of class history — gets one more answer on
// the decision it already raises: `raise-quality`, "raise this phase to strict
// and relaunch from a clean branch". It is never offered at strict, and never
// when off was somebody's explicit choice (the project's `quality.level: off`, a
// header `off — operator`, the kill switch).
//
// Choosing it is two steps, like the test-first relaunch: AnswerRaiseQuality
// rewrites the doc's `**Quality:**` header row to `strict — operator, D-n` and
// records the D-n line (one rewrite under the doc lock), then RelaunchRaised
// discards the run branch and starts the phase fresh through relaunchClean, the
// TDD relaunch's own reset. Nothing raises a phase without the operator.

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The raise-quality answer: its option id, the answer recorded on the row and in
// the doc's `## Decisions`, and the label the decision card shows.
const (
	QualityOptionRaise = "raise-quality"
	QualityAnswerRaise = "raise this phase to strict and relaunch from a clean branch"
	QualityLabelRaise  = "Raise this phase to strict and relaunch from a clean branch"
)

// raiseQualityQuestion is what a decision offering raise-quality adds to its
// question.
const raiseQualityQuestion = "The phase ran below strict: raise-quality raises it to strict and relaunches it from a clean branch (the run's commits are discarded)."

// ErrRaiseNotAnswered: RelaunchRaised was called for a phase whose latest review
// or test-first decision is not an answered raise-quality still waiting to be
// carried out. Discarding a run's commits has exactly one authorisation.
var ErrRaiseNotAnswered = errors.New("the phase has no decision answered raise-quality waiting to be carried out")

// raiseQualityOffered reports whether a phase whose run was stamped at level
// (epic_phases.quality_level) from source (quality_source) may be raised: below
// strict, unless off was a choice — the project's level, an `off — operator`
// header, or the kill switch. A run stamped before the levels existed ("") reads
// as the default off.
func raiseQualityOffered(level quality.Level, source string) bool {
	switch level {
	case quality.Standard:
		return true
	case quality.Strict:
		return false
	}
	return source == quality.SourceDefault || source == ""
}

// offersRaiseQuality is raiseQualityOffered on the phase's stamped level. An
// unreadable stamp offers nothing: the option must not appear on a guess.
func (s *Service) offersRaiseQuality(phaseID int64) bool {
	var level, source string
	if err := s.DB.QueryRow(`SELECT COALESCE(quality_level, ''), COALESCE(quality_source, '') FROM epic_phases WHERE id = ?`, phaseID).
		Scan(&level, &source); err != nil {
		log.Printf("warning: phaserun: phase=%d quality stamp unreadable: %v — raise-quality not offered", phaseID, err)
		return false
	}
	return raiseQualityOffered(quality.Level(level), source)
}

// DecisionOffersRaise reports whether decision d offers the raise-quality answer.
func DecisionOffersRaise(d store.Decision) bool {
	return containsString(d.OptionIDs, QualityOptionRaise)
}

var (
	// raiseQualityProseRe matches the header line `**Quality:** standard — …`:
	// prefix, value, trailing space.
	raiseQualityProseRe = regexp.MustCompile(`(?i)^(\s*\*\*Quality:\*\*[ \t]*)(.*?)(\s*)$`)
	// raiseQualityTableRe matches the header TABLE form `| **Quality** | standard |`.
	raiseQualityTableRe = regexp.MustCompile(`(?i)^(\s*\|\s*\*\*Quality:?\*\*\s*\|\s*)(.*?)(\s*\|\s*)$`)
)

// rewriteQualityRow sets the phase doc's `**Quality:**` header row to
// `strict — operator, <decisionID> (was <old>)` — the prose form or the table
// form in place, or a new prose row after the last non-blank header line when
// the doc has none. <old> is the row's full previous text, `unset` when the doc
// had no row (or an empty one): the raise keeps what the phase was planned at.
// Only the header block (everything above the first `## `) is touched: a
// `**Quality:**` line quoted in the doc's embedded agent prompt describes the
// phase and stays as written. The result is read back with the parser the run
// start uses, so a row it would not see is an error rather than a silent no-op.
func rewriteQualityRow(body, decisionID string) (string, error) {
	decisionID = strings.TrimSpace(decisionID)
	if decisionID == "" {
		return "", errors.New("raise-quality: the row must cite a decision id")
	}
	if strings.TrimSpace(body) == "" {
		return "", errors.New("raise-quality: the phase doc is empty")
	}
	was := wsingest.ParseQuality(body)
	if was == "" {
		was = "unset"
	}
	value := string(quality.Strict) + " — operator, " + decisionID + " (was " + was + ")"
	lines := strings.Split(body, "\n")
	header := len(lines)
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			header = i
			break
		}
	}
	out := ""
	for i := 0; i < header && out == ""; i++ {
		for _, re := range []*regexp.Regexp{raiseQualityTableRe, raiseQualityProseRe} {
			if m := re.FindStringSubmatch(lines[i]); m != nil {
				prefix := m[1]
				if re == raiseQualityProseRe {
					// An empty row (`**Quality:**`) has no space to keep.
					prefix = strings.TrimRight(prefix, " \t") + " "
				}
				lines[i] = prefix + value + m[3]
				out = strings.Join(lines, "\n")
				break
			}
		}
	}
	if out == "" {
		at := 0
		for i := 0; i < header; i++ {
			if strings.TrimSpace(lines[i]) != "" {
				at = i + 1
			}
		}
		next := append([]string{}, lines[:at]...)
		next = append(next, "**Quality:** "+value)
		out = strings.Join(append(next, lines[at:]...), "\n")
	}
	if got := wsingest.ParseQuality(out); got != value {
		return "", fmt.Errorf("raise-quality: the rewritten header reads %q, want %q", got, value)
	}
	return out, nil
}

// AnswerRaiseQuality records the operator's raise-quality answer to a review or
// test-first decision of phase phaseID that offers it: ONE rewrite of the phase
// doc under its lock — the `**Quality:**` header row becomes
// `strict — operator, D-n` and the `- **D-n** (<source>) — … → …` line is
// appended — then the row stamped decided. The relaunch is RelaunchRaised's,
// which the caller runs afterwards and which refuses without this answer.
//
// Errors: ErrDecisionNotFound, ErrDecisionNotOpen, ErrDecisionBadOption (the
// option is not raise-quality, or the decision does not offer it).
func AnswerRaiseQuality(db *sql.DB, taskID, phaseID int64, decisionID string, ans GuardAnswer, now time.Time) (store.Decision, error) {
	answerMu.Lock()
	defer answerMu.Unlock()
	d, err := store.GetTaskDecision(db, taskID, decisionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (d.PhaseID == nil || *d.PhaseID != phaseID)) {
		return store.Decision{}, ErrDecisionNotFound
	}
	if err != nil {
		return store.Decision{}, err
	}
	isTDD := store.IsTDDDecision(d)
	if (!isTDD && d.Source != store.DecisionSourceReview) || d.Status != store.DecisionUndecided {
		return store.Decision{}, ErrDecisionNotOpen
	}
	if strings.TrimSpace(ans.Option) != QualityOptionRaise || !DecisionOffersRaise(d) {
		return store.Decision{}, fmt.Errorf("%w %q (want %s)", ErrDecisionBadOption, ans.Option, strings.Join(d.OptionIDs, ", "))
	}
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ? AND workspace_task_id = ?`, phaseID, taskID).
		Scan(&docPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Decision{}, ErrDecisionNotFound
		}
		return store.Decision{}, err
	}
	answer := QualityAnswerRaise
	if note := strings.Join(strings.Fields(ans.Note), " "); note != "" {
		answer += " — " + note
	}
	source := store.DecisionSourceReview
	if isTDD {
		source = tddDecisionSource
	}
	if err := rewriteDecisionDoc(db, phaseID, docPath, func(body string) (string, error) {
		raised, err := rewriteQualityRow(body, d.DecisionID)
		if err != nil {
			return "", err
		}
		return wsingest.AppendPhaseDecision(raised,
			wsingest.FormatPhaseDecisionLine(d.Seq, source, d.Question, answer)), nil
	}); err != nil {
		return store.Decision{}, err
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

// latestEscalationDecision is the phase's newest review or test-first decision —
// the two kinds that may offer raise-quality.
func latestEscalationDecision(db *sql.DB, taskID, phaseID int64) (store.Decision, bool, error) {
	all, err := store.ListTaskDecisions(db, taskID)
	if err != nil {
		return store.Decision{}, false, err
	}
	var (
		latest store.Decision
		found  bool
	)
	for _, d := range all {
		if d.PhaseID == nil || *d.PhaseID != phaseID {
			continue
		}
		if d.Source != store.DecisionSourceReview && !store.IsTDDDecision(d) {
			continue
		}
		if !found || d.Seq > latest.Seq {
			latest, found = d, true
		}
	}
	return latest, found, nil
}

// RelaunchRaised carries out an answered raise-quality: the same reset as the
// test-first relaunch (relaunchClean — criteria unticked, run branch and its
// commits deleted, verdict and round counters cleared) and a fresh run, which
// resolves strict from the header row the answer wrote.
//
// Its key is the phase's latest review or test-first decision, answered
// raise-quality, with the failure it was asked about still on the phase: the
// parked review round counter for a review decision, the failed verdict for a
// test-first one. Both are cleared by the reset, so a second call — after the
// relaunch was carried out — refuses with ErrRaiseNotAnswered and touches
// nothing, as does a call before the answer.
func (s *Service) RelaunchRaised(phaseID int64) (sessionUUID string, err error) {
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return "", err
	}
	if info.RunState == "running" {
		return "", ErrRunning
	}
	d, has, err := latestEscalationDecision(s.DB, info.WorkspaceTaskID, phaseID)
	if err != nil {
		return "", err
	}
	if !has || d.Status != store.DecisionDecided || !strings.HasPrefix(d.Answer, QualityAnswerRaise) {
		return "", ErrRaiseNotAnswered
	}
	if store.IsTDDDecision(d) {
		if stamped, _ := s.stampedTDD(phaseID); stamped.Verdict != tddcheck.VerdictFail {
			return "", ErrRaiseNotAnswered
		}
	} else if round, _ := s.reviewState(phaseID); round < maxAutoReviewRounds {
		return "", ErrRaiseNotAnswered
	}
	return s.relaunchClean(phaseID, info, d, "raise-quality")
}
