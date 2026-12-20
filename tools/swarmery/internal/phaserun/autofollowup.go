package phaserun

// The autopilot's follow-up for a phase merged before its verdict (plan 099,
// AD-6, SC-7).
//
// A phase whose change request merged and whose verification then came back
// FAIL sits in merged-before-verdict: its work is already on the base branch, a
// fix run on it is refused (a merged phase starts none), and the one way on is
// a follow-up phase for the criteria the merge left unconfirmed
// (CreateFollowUp). The operator opens it from the blocker; on a plan whose
// autopilot switch is on the daemon opens it itself, on its sweep tick, with
// the criteria the verdict text names as not met — every executable criterion
// when the text names none it can read — and a reason that starts
// "autopilot: ". It does so at most once per phase: the follow-up stamps the
// source phase's verdict superseded-by-follow-up, and the audit row the sweep
// writes keeps a later re-grade of the same phase out of the selection too.
//
// It never acts on a pending verdict (a verification still running) or on a
// plan with its autopilot off: those stay the operator's.

import (
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// AutoFollowUpOption is the option_id of the autopilot answer row the sweep
// records for a follow-up it opened, so it counts among the plan's autopilot
// answers.
const AutoFollowUpOption = "follow-up"

// autoFollowUpReasonPrefix opens every follow-up reason the daemon writes.
const autoFollowUpReasonPrefix = "autopilot: the change request merged and verification failed"

// autoFollowUpDetailMax is how many characters of the verdict text the reason
// carries.
const autoFollowUpDetailMax = 200

// autoFollowUpCandidatesSQL: a merged phase that asked to be verified, whose
// verdict is fail and no verification of it is running (pending is never a
// failure), on a non-archived plan whose autopilot switch is on, with no open
// decision on it and no follow-up the autopilot already opened for it.
const autoFollowUpCandidatesSQL = `
SELECT e.id, e.workspace_task_id, e.doc_path, COALESCE(e.verify_detail, '')
  FROM epic_phases e
  JOIN plan_autopilot a ON a.workspace_task_id = e.workspace_task_id AND a.enabled = 1
  JOIN tasks t ON t.id = e.workspace_task_id AND t.archived_at IS NULL
 WHERE COALESCE(e.landing_state, '') = 'merged'
   AND COALESCE(e.verify_mode, '') NOT IN ('', 'off')
   AND COALESCE(e.verify_verdict, '') = 'fail'
   AND NOT EXISTS (SELECT 1 FROM verification_runs v
                    WHERE v.target_key = 'phase:' || e.id AND v.status = 'running')
   AND NOT EXISTS (SELECT 1 FROM phase_decisions d
                    WHERE d.phase_id = e.id AND d.status <> 'decided')
   AND NOT EXISTS (SELECT 1 FROM autopilot_answers x
                    WHERE x.phase_id = e.id AND x.option_id = '` + AutoFollowUpOption + `')
 ORDER BY e.id`

// AutoFollowUpSweep opens the follow-up of the first candidate it can — at most
// one per call, like TDDSweep; the next tick takes the next. A phase whose slot
// is held (a run, a re-verification, a review) waits for a later tick. A
// failure on one phase is logged once per phase and reason and the phase is
// skipped. created lists the source phase ids a follow-up was opened for; err
// is only a failure to read the candidates.
func (s *Service) AutoFollowUpSweep(now time.Time) (created []int64, err error) {
	type cand struct {
		id, taskID      int64
		docPath, detail string
	}
	rows, err := s.DB.Query(autoFollowUpCandidatesSQL)
	if err != nil {
		return nil, fmt.Errorf("auto follow-up sweep: candidates: %w", err)
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.taskID, &c.docPath, &c.detail); err != nil {
			rows.Close()
			return nil, fmt.Errorf("auto follow-up sweep: candidate row: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auto follow-up sweep: candidates: %w", err)
	}

	for _, c := range cands {
		if s.Slots.IsActive(s.slotKey(c.id)) {
			continue
		}
		doc, err := os.ReadFile(c.docPath)
		if err != nil {
			s.logSweepRefusal("follow-up", c.id, fmt.Errorf("read phase doc: %w", err))
			continue
		}
		idx := unmetCriteria(c.detail, string(doc))
		reason := autoFollowUpReason(c.detail)
		res, err := CreateFollowUp(s.DB, c.id, idx, reason, now)
		if err != nil {
			if errors.Is(err, ErrFollowUpNoCriteria) {
				err = errors.New("the phase doc has no executable criterion to carry over")
			}
			s.logSweepRefusal("follow-up", c.id, err)
			continue
		}
		if err := store.InsertAutopilotAnswer(s.DB, store.AutopilotAnswer{
			TaskID: c.taskID, PhaseID: c.id, Option: AutoFollowUpOption, Note: reason,
			CreatedAt: now.UTC().Format(time.RFC3339),
		}); err != nil {
			// The follow-up stands (the source verdict is superseded, so it is not
			// opened twice); only its audit row is missing.
			log.Printf("error: phaserun: auto follow-up: phase=%d follow-up not recorded as an autopilot answer: %v", c.id, err)
		}
		log.Printf("phaserun: auto follow-up: phase=%d merged with a failing verdict — opened follow-up phase %d (%s) with %d criteria",
			c.id, res.Seq, res.DocName, len(res.Moved))
		s.notify(c.taskID)
		created = append(created, c.id)
		return created, nil
	}
	return created, nil
}

// autoFollowUpReason is the follow-up's reason: the autopilot prefix and the
// first autoFollowUpDetailMax characters of the verdict text, its whitespace
// folded to single spaces (the reason is one paragraph in the new doc and one
// italic note in the source doc).
func autoFollowUpReason(detail string) string {
	d := strings.Join(strings.Fields(detail), " ")
	if r := []rune(d); len(r) > autoFollowUpDetailMax {
		d = strings.TrimSpace(string(r[:autoFollowUpDetailMax])) + "…"
	}
	if d == "" {
		return autoFollowUpReasonPrefix + "."
	}
	return autoFollowUpReasonPrefix + " — " + d
}

var (
	// unmetMentionRe is a criterion the verifier names: "criterion 5",
	// "Criteria 2–3" (a range), "SC-4".
	unmetMentionRe = regexp.MustCompile(`(?i)\bcriteri(?:on|a)\s+(\d+)(?:\s*[–—-]\s*(\d+))?|\bSC-(\d+)\b`)
	// unmetVerdictRe is the verifier saying the mentioned criteria fail.
	unmetVerdictRe = regexp.MustCompile(`(?i)\bnot\s+met\b|\bunmet\b`)
	// unmetClauseRe splits the verdict text into clauses: a mention and its
	// "not met" belong to the same sentence, line or semicolon clause.
	unmetClauseRe = regexp.MustCompile(`[.;\n]`)
)

// unmetCriteria is which of doc's criteria the verdict text verifyDetail names
// as not met, as wsingest.ListCriteria indexes (what CreateFollowUp takes), in
// doc order, deduplicated.
//
// Within each clause, a "not met" applies to the last criterion mentioned before
// it ("Criterion 3: met, criterion 5 not met" names 5). A criterion number is a
// 1-based position among the doc's executable criteria — the verifier grades
// those and never counts a [LAND] / [MANUAL] one; a range expands; SC-n names
// every executable criterion whose text mentions SC-n. When nothing parses, or
// a number is out of range, or an SC-n matches no criterion, the answer is every
// executable criterion: over-asking is safer than leaving a failure unasked,
// and the follow-up's own verification grades again. Pure.
func unmetCriteria(verifyDetail string, doc string) []int {
	var exec []int
	crits := wsingest.ListCriteria(doc)
	for i, c := range crits {
		if c.Class == "" {
			exec = append(exec, i)
		}
	}

	picked := map[int]bool{}
	ok := false
	bad := false
	pickNum := func(n int) {
		if n < 1 || n > len(exec) {
			bad = true
			return
		}
		picked[exec[n-1]] = true
		ok = true
	}
	pickSC := func(n string) {
		re := regexp.MustCompile(`(?i)\bSC-` + n + `\b`)
		found := false
		for _, i := range exec {
			if re.MatchString(crits[i].Label) {
				picked[i] = true
				found = true
			}
		}
		if !found {
			bad = true
			return
		}
		ok = true
	}

	for _, clause := range unmetClauseRe.Split(verifyDetail, -1) {
		mentions := unmetMentionRe.FindAllStringSubmatchIndex(clause, -1)
		from := 0
		for _, v := range unmetVerdictRe.FindAllStringIndex(clause, -1) {
			var last []int
			for _, m := range mentions {
				if m[0] >= from && m[1] <= v[0] {
					last = m
				}
			}
			from = v[1]
			if last == nil {
				continue
			}
			sub := func(k int) string {
				if last[2*k] < 0 {
					return ""
				}
				return clause[last[2*k]:last[2*k+1]]
			}
			if sc := sub(3); sc != "" {
				pickSC(sc)
				continue
			}
			lo, _ := strconv.Atoi(sub(1))
			hi := lo
			if h := sub(2); h != "" {
				hi, _ = strconv.Atoi(h)
			}
			if hi < lo || hi-lo > len(exec) {
				bad = true
				continue
			}
			for n := lo; n <= hi; n++ {
				pickNum(n)
			}
		}
	}

	if !ok || bad {
		return exec
	}
	out := make([]int, 0, len(picked))
	for i := range picked {
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}
