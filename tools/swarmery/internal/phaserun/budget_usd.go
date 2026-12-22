package phaserun

// The dollar cap of one phase run (SWARMERY_PHASERUN_MAX_USD).
//
// The wall-clock timeout bounds how long a run may take, not what it may spend.
// The CLI enforces the cap itself (--max-budget-usd): it ends the session with a
// non-zero exit and one line on stdout. A run that reaches it is not a failure to
// retry blindly but a question for the operator — it ends `blocked` with a
// decision in the Inbox, and an answer continues the same branch with a fresh
// cap. The autopilot never gives that answer: spending more is the operator's.

import (
	"database/sql"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// DefaultMaxRunUSD is the cap when SWARMERY_PHASERUN_MAX_USD is unset or
// unusable. In the 727 priced runs of 2026-10-23 to 2026-12-22 ten passed $30,
// and four of those ten ended blocked; p95 was $17.60.
const DefaultMaxRunUSD = 30.0

// minContinuationUSD is the least money worth resuming a session with: the
// resumed turn first reads the whole conversation back.
const minContinuationUSD = 0.5

// budgetStopPrefix opens the run_error of a run its cap ended; the stop stage
// recognises one by it.
const budgetStopPrefix = "budget: "

// BudgetOptionContinue is the daemon's own answer to a budget stop.
const BudgetOptionContinue = "continue-run"

// maxRunUSD resolves the cap: 0 (also "off") disables it, and a value that is
// not an amount falls back to the default, so a typo never means "no cap".
func maxRunUSD() float64 {
	raw := strings.TrimSpace(settings.Getenv(maxUSDEnv))
	switch strings.ToLower(raw) {
	case "":
		return DefaultMaxRunUSD
	case "off":
		return 0
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		log.Printf("warning: phaserun: ignoring invalid %s=%q; using $%.2f", maxUSDEnv, raw, DefaultMaxRunUSD)
		return DefaultMaxRunUSD
	}
	return v
}

// maxUSDArgs is the CLI flag for a cap of usd; nil for none.
func maxUSDArgs(usd float64) []string {
	if usd <= 0 {
		return nil
	}
	return []string{"--max-budget-usd", strconv.FormatFloat(usd, 'f', 2, 64)}
}

// budgetExceeded reports whether an exit is the CLI's own budget stop: a
// non-zero exit whose LAST stdout line says so. Only the last line counts — an
// agent may quote the message in its text.
func budgetExceeded(exitCode int, stdoutTail string) bool {
	if exitCode == 0 {
		return false
	}
	out := strings.TrimSpace(stdoutTail)
	if i := strings.LastIndexByte(out, '\n'); i >= 0 {
		out = out[i+1:]
	}
	return strings.HasPrefix(strings.TrimSpace(out), "Error: Exceeded USD budget")
}

// sessionUSD is what the session has cost so far; known is false while no turn
// of it is ingested with a price.
func (s *Service) sessionUSD(uuid string) (usd float64, known bool) {
	var v sql.NullFloat64
	if err := s.DB.QueryRow(`SELECT SUM(t.cost_usd) FROM turns t JOIN sessions s ON s.id = t.session_id
		WHERE s.session_uuid = ?`, uuid).Scan(&v); err != nil {
		log.Printf("warning: phaserun: cost of session %s unknown: %v", uuid, err)
		return 0, false
	}
	return v.Float64, v.Valid
}

// remainingUSD is what is left of spec's cap for a continuation; capped is false
// for a run without one. An unknown cost leaves the whole cap.
func (s *Service) remainingUSD(spec RunSpec) (left float64, capped bool) {
	if spec.MaxUSD <= 0 {
		return 0, false
	}
	spent, _ := s.sessionUSD(spec.SessionUUID)
	return spec.MaxUSD - spent, true
}

// budgetStopDetail is the run_error of a run that reached its cap.
func (s *Service) budgetStopDetail(uuid string, maxUSD float64) string {
	d := fmt.Sprintf("%sзапуск дійшов до межі $%.2f", budgetStopPrefix, maxUSD)
	if spent, known := s.sessionUSD(uuid); known {
		d += fmt.Sprintf(" (витрачено $%.2f)", spent)
	}
	return d
}

func isBudgetStop(detail string) bool { return strings.HasPrefix(detail, budgetStopPrefix) }

// budgetStop is the stop decision of a run that ended with detail.
func budgetStop(detail string) *mdfence.Stop {
	return &mdfence.Stop{
		Trigger: mdfence.StopTriggerBudget,
		Reason:  clipRunes(flatten(strings.TrimPrefix(detail, budgetStopPrefix)), maxSynthReason),
		Options: []mdfence.StopOption{{
			ID: BudgetOptionContinue, Label: "Продовжити з новою межею",
			Consequence: "новий запуск піде далі з гілки цього запуску і матиме таку саму межу витрат",
		}},
	}
}
