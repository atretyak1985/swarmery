// Epic rollup + doc-editor API (fusion phase 10 — DESIGN.md §2 items 9–10):
//
//	GET   /api/epics?projectId=                                  → epics + phases + rollup
//	GET   /api/epics/{taskId}/docs?path=                         → read a plan doc
//	PUT   /api/epics/{taskId}/docs?path=                         → write a plan doc (backup)
//	PATCH /api/epics/{taskId}/docs?path=  {line, done}           → flip one checkbox by line index
//
// An "epic" is a workspace task (source='workspace') whose plan/ dir the
// wsingest scanner parsed into epic_phases. Reads are self-wiring over h.DB
// (like presets.go / project_meta.go). The doc endpoints turn the workspace
// folder into invisible infrastructure — plans are read and edited from the
// platform; the confinement fence keeps every path strictly under that task's
// plan/ dir (EvalSymlinks + prefix check), and writes take a timestamped backup
// first (mirroring the System write surface). All writes carry the same
// requireLocalOrigin D4 hardening as every other mutating endpoint.
// NOTE: the POST /activate route was removed in interactive-planning-v2 phase 4
// (Board is exclusively for tasks created on the board; plan phases run directly
// via phase 5's run mechanism). Historical activated_board_task_id links are
// preserved in the DB and still served read-only in the epic list DTO.

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/modelid"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planfiles"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planrun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/surprise"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/workaround"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// ── DTOs ────────────────────────────────────────────────────────────────────

// epicPhaseDTO is one phase row (camelCase, mirrored in web/src/api/types.ts).
// decisionHoldDTO is a phase's decision hold (migration 0122): the decisions its
// doc depends on that are still undecided and expensive to change. Detail is the
// phase-run start gate's refusal text; each entry links back to the planning
// session turn that asked it (null for a decision born in the README).
type decisionHoldDTO struct {
	Detail    string               `json:"detail"`
	Decisions []decisionHoldRefDTO `json:"decisions"`
}

// phaseAttemptDTO is one `## Attempts` entry: its number, when it was archived,
// why the run was discarded, the decision whose answer discarded it, and the
// archived ref with its tip as the doc writes it (12 characters) — "" when the
// branch was already gone.
type phaseAttemptDTO struct {
	N          int    `json:"n"`
	At         string `json:"at"`
	Outcome    string `json:"outcome"`
	DecisionID string `json:"decisionId"`
	Ref        string `json:"ref"`
	Tip        string `json:"tip"`
}

// attemptDTOs projects a doc's attempts onto the wire shape; [] for none.
func attemptDTOs(body string) []phaseAttemptDTO {
	out := []phaseAttemptDTO{}
	for _, a := range wsingest.ParseAttempts(body) {
		out = append(out, phaseAttemptDTO{N: a.N, At: a.At, Outcome: a.Outcome, DecisionID: a.DecisionID, Ref: a.Ref, Tip: a.Tip})
	}
	return out
}

type decisionHoldRefDTO struct {
	DecisionID        string `json:"decisionId"`
	Question          string `json:"question"`
	Seq               int    `json:"seq"`
	PlanningSessionID *int64 `json:"planningSessionId"`
	// PlanningTurn is the dashboard path of the planning turn that asked it
	// (phasegate.PlanningTurnLink) — the hold's "decide now" link; "" for a
	// decision born in the README.
	PlanningTurn string `json:"planningTurn,omitempty"`
}

// testWriterDTO is the strict test-writer stage of a phase's current run
// (epic_phases.testwriter_*, migration 0148): state running | done | failed,
// the commit it made ("" when none) and why it failed ("" otherwise).
type testWriterDTO struct {
	State  string `json:"state"`
	Commit string `json:"commit"`
	Reason string `json:"reason"`
}

type epicPhaseDTO struct {
	ID              int64  `json:"id"`
	Seq             int    `json:"seq"`
	Name            string `json:"name"`
	DocPath         string `json:"docPath"`
	DocRelPath      string `json:"docRelPath"` // path relative to plan/ — the ?path= value
	DependsOn       []int  `json:"dependsOn"`
	CheckboxesDone  int    `json:"checkboxesDone"`
	CheckboxesTotal int    `json:"checkboxesTotal"`
	// DecisionHold is non-null while the phase's `**Depends on decisions:**` names
	// a decision still undecided and expensive — the run would be refused.
	DecisionHold *decisionHoldDTO `json:"decisionHold"`
	// LandOpen / ManualOpen: how many of the UNTICKED criteria carry a `[LAND]` /
	// `[MANUAL]` class marker (migration 0105, wsingest/classes.go). Both are
	// still inside CheckboxesTotal — the completion gate counts every criterion —
	// and neither is the phase run's to close: [LAND] closes on merge, [MANUAL]
	// when the operator ticks it.
	LandOpen   int `json:"landOpen"`
	ManualOpen int `json:"manualOpen"`
	// OperatorOnly: every open criterion is the operator's (AD-6) — a run would
	// be refused 409 operator-only; OperatorOnlyReason is that refusal's
	// message, for the disabled Run button. false / "" otherwise.
	OperatorOnly       bool   `json:"operatorOnly"`
	OperatorOnlyReason string `json:"operatorOnlyReason"`
	// RunBranch is the branch the phase's last run committed on
	// (epic_phases.run_branch, migration 0043) — the only branch landing ever
	// pushes. "" when the phase was never run by the daemon: the Criteria tab
	// then explains a [LAND] criterion instead of offering Push.
	RunBranch string `json:"runBranch"`
	// Normalized `Status:` header marker from the phase doc itself
	// (pending|in_progress|done); null when the doc carries none. Lets an
	// executor flag "working on this now" before the first checkbox tick.
	DocStatus *string `json:"docStatus"`
	// ExecutorState is what the agent driving a WHOLE-PLAN run says about this
	// phase, read off the doc's `Status:` marker — the only per-phase signal such a
	// run leaves, since it never stamps the phase's own run columns:
	//   "running" — a plan run is in flight and the doc says In progress;
	//   "blocked" — the doc says Blocked and the phase is not complete.
	// Null otherwise. Derived by planRunExecutorState; RunState stays the phase
	// run's own, so nothing offers to cancel a phase run that does not exist.
	ExecutorState *string `json:"executorState"`
	// RFC3339 mtime of the phase doc at scan time — a liveness signal (every
	// executor edit changes the doc and re-triggers the scan).
	DocUpdatedAt *string `json:"docUpdatedAt"`
	// The doc's `## Completion Report` section (markdown, verbatim) — what the
	// executor shipped. Null until the section is written; the UI offers a
	// summary modal on done phases when present.
	CompletionReport *string `json:"completionReport"`
	ActivatedAt      *string `json:"activatedAt"`
	// The external_id of the board task an activation minted (null until activated).
	BoardTaskExternalID *string `json:"boardTaskExternalId"`
	BoardTaskID         *int64  `json:"boardTaskId"`
	BoardColumn         *string `json:"boardColumn"`
	// Phase-run state (interactive planning v2 phase 5, migration 0034):
	// idle | running | done | failed, plus the run's session uuid / start /
	// error. Consumed by the Plans page's Run/Cancel UI (phase 6).
	RunState       string  `json:"runState"`
	RunSessionUUID *string `json:"runSessionUuid"`
	// The model the linked run session ACTUALLY used (sessions.model), read
	// through run_session_uuid rather than copied onto the phase row — decision
	// D3 of the phase-model-selection plan: one owner for the fact, so there is
	// no second copy to drift. Null when the phase has never run, when the run's
	// session has not been ingested yet, or when that session carries no model.
	RunModel *string `json:"runModel"`
	// RunModels is every model the run's session actually ran an assistant turn
	// on, in the order they first appeared, with that model's turn count.
	//
	// RunModel above (sessions.model) is the FIRST of them, and for most runs it
	// is the only one — the list is then a single entry and the UI shows what it
	// always did. It stops being the only one exactly when it matters: an Opus
	// 5.5 safeguard refusal moves the session onto an older model and the run
	// carries on there, so "the model this run used" was a true statement about
	// its first turn and a false one about its output. Empty when the phase has
	// never run or its session is not ingested.
	RunModels []phaseModelUseDTO `json:"runModels"`
	// RunModelFellBack is true when the LAST of those models is a weaker family
	// or an older generation than the first — i.e. the list is not just a
	// rename or a context-window marker. This, not len(RunModels) > 1, is what
	// the "fell back to X" chip renders on.
	RunModelFellBack bool `json:"runModelFellBack"`
	// The model the phase DOC asks for (`**Model:** opus`, epic_phases.doc_model,
	// migration 0069) — rung 2 of the ladder. Null when the doc declares nothing.
	//
	// A DIFFERENT FACT from RunModel, which is why it is a separate field and not a
	// fallback inside it: DocModel is what the plan ASKS FOR and applies to the next
	// run; RunModel is what a past run actually USED. They disagree legitimately —
	// after the author edits the line, or when the operator overrode the doc from the
	// picker — and folding them into one field would make the UI unable to say which
	// of the two it is showing.
	//
	// VERBATIM, including a value this daemon does not know: the run refuses such a
	// phase (409 doc-model-unknown) and the operator has to SEE the offending text to
	// fix it.
	DocModel     *string `json:"docModel"`
	RunStartedAt *string `json:"runStartedAt"`
	RunError     *string `json:"runError"`
	// Derived: what the run ACHIEVED, as opposed to how the process ended.
	// completed | partial | noop | failed | running | idle — see
	// internal/phasediag.OutcomeFromRow, the single row-aware implementation, so
	// the list chip and the diagnosis modal can never disagree.
	RunOutcome string `json:"runOutcome"`
	// End of the last run (null while running / never run) and the ticked-criteria
	// count snapshotted at its start (null for rows predating migration 0041 —
	// UNMEASURED, not zero).
	RunEndedAt          *string `json:"runEndedAt"`
	RunCheckboxesBefore *int    `json:"runCheckboxesBefore"`
	// Post-run verification (migration 0057): the doc's opt-in and the verdict it
	// produced. VerifyMode is off|normal|strict — `off`, the default, is what makes
	// verification invisible to every plan that never asked for it. VerifyVerdict is
	// pass|fail|inconclusive, null until a run has been graded.
	//
	// Beside RunOutcome, NOT inside it: the outcome is checkbox-derived and stays that
	// way (decision D5), and a `fail` also surfaces as a verify-failed blocker in the
	// diagnosis. The chip the UI renders from these fields reports the grade; the
	// outcome chip next to it reports whether work landed. Two different questions.
	VerifyMode    string  `json:"verifyMode"`
	VerifyVerdict *string `json:"verifyVerdict"`
	VerifyDetail  *string `json:"verifyDetail"`
	// The deterministic test-first check (migration 0142): the doc's opt-in and
	// the verdict git produced. TDDMode is on|off — `off`, the default, is what
	// keeps the check invisible to every plan that never asked. TDDVerdict is
	// pass|fail|not-applicable|error, null until a run has been checked — `error`
	// is a check that could not RUN (an unreadable history, no temp root), which
	// holds the phase like a failure but for a reason that is about the daemon, not
	// the branch; TDDDetail is
	// the {class, check, files, commit, output, suite, reason} JSON the phase view
	// renders, null when there is none.
	//
	// Beside the verify fields rather than inside them: an agent's judgement of
	// whether the work met its criteria and git's answer to whether the tests came
	// first are different questions with different next actions, and one chip for
	// both would make the operator guess which.
	TDDMode    string          `json:"tddMode"`
	TDDVerdict *string         `json:"tddVerdict"`
	TDDDetail  json.RawMessage `json:"tddDetail"`
	// TestWriter is the strict test-writer stage of the phase's current run
	// (phaserun/testwriter.go, migration 0148): state running | done | failed,
	// the commit it made (the run's red commit) and why it failed. null when that
	// run never ran the stage — every phase below strict or without `**TDD:** on`.
	TestWriter *testWriterDTO `json:"testWriter"`
	// The phase's quality level (proportional quality gates, phase 1):
	// QualityHeader is the doc's `**Quality:**` row as written ("" when absent);
	// QualityLevel / QualitySource are the effective level its last run resolved
	// at start and where it came from (disabled | header | project | auto |
	// default) — off / "" for a phase that never ran under it.
	QualityHeader string `json:"qualityHeader"`
	QualityLevel  string `json:"qualityLevel"`
	QualitySource string `json:"qualitySource"`
	// RunEvents is this run's completion-loop timeline (migration 0077): the
	// continuations the harness sent, and the decision it settled on.
	//
	// It exists because RunState collapses a decision CHAIN into one word. A phase
	// that reads `partial` may have been nudged twice and made progress each time,
	// or stalled on the first turn and repeated itself — the operator cannot tell,
	// and the difference is exactly what says whether the phase doc or the executor
	// is at fault. Empty (and omitted from the UI) for the overwhelmingly common
	// case of a run that finished on its first turn.
	RunEvents []runcore.RunEvent `json:"runEvents"`
	// THE completion gate's answer: complete | unverified | incomplete
	// (internal/phasegate). Distinct from RunOutcome, which reports whether work
	// landed, and from VerifyVerdict, which reports the grade: this reports whether
	// the phase may be called DONE. `unverified` is the state that did not exist
	// before — criteria all ticked, and the grade the doc asked for never arrived.
	//
	// Every surface reads this instead of re-deriving `done === total`, so the list
	// chip, the diagnosis modal, the dependency gate and the client cannot disagree
	// about the same row.
	CompletionState string `json:"completionState"`
	// Why the gate refused, in the operator's words. Empty when complete. A LIST
	// because one gate cites every reason it has, rather than several gates each
	// refusing for its own.
	CompletionBlockers []string `json:"completionBlockers"`
	// CanReverify: the row is eligible for "Verify again" (POST …/verify) —
	// phaserun.ReverifyEligible, the SAME predicate the endpoint applies before
	// its live gates, so the UI never re-derives the rule. Live conditions (a
	// held slot, a plan run, a busy branch) are answered by the endpoint only.
	CanReverify bool `json:"canReverify"`
	// CanCheckTDD: the row is eligible for "Check test-first" (POST …/tdd-check)
	// — TDD on, no verdict yet, a recorded run branch, not running
	// (phaserun.TDDCheckEligible), and no run slot held nor whole-plan run active
	// right now. The endpoint (AdmitTDDRecheck) answers the remaining live gates.
	CanCheckTDD bool `json:"canCheckTDD"`
	// The operator's acceptance of an inconclusive verdict (migration 0149,
	// POST …/verify/accept): when and why. Omitted until accepted; cleared by
	// the next verdict stamp. The verdict itself is never rewritten by it.
	VerifyAcceptedAt   *string `json:"verifyAcceptedAt,omitempty"`
	VerifyAcceptReason string  `json:"verifyAcceptReason,omitempty"`
	// CanAcceptVerify: the verdict is inconclusive and not yet accepted — the
	// accept endpoint's own condition, so the UI never re-derives it — AND no
	// run for this phase is live (its own run, or a re-verification): the
	// action is hidden rather than offered mid-run (phase 11).
	CanAcceptVerify bool `json:"canAcceptVerify"`
	// VerifyRunning: a verification of this phase is in flight right now (a
	// verification_runs row in status 'running' for its target key) — whether a
	// run's own grading or a re-verification.
	VerifyRunning bool `json:"verifyRunning"`
	// VerifyInputs is what the phase's latest finished verification showed its
	// verifier (verification_runs.inputs_json, migration 0139,
	// runcore.GraderInputs): {} for a cache hit, a run that stopped before the
	// verifier started, or one from before the record existed. Omitted when the
	// phase was never verified.
	VerifyInputs json.RawMessage `json:"verifyInputs,omitempty"`
	// Forecasts are the doc's `## Forecast` blocks (migration 0079): the PRIOR the
	// planner wrote and/or the POSTERIOR the executor wrote, in document order.
	// Empty for every phase that declares none, which is all of them until an
	// author opts in.
	//
	// READ-ONLY DATA, deliberately absent from every field above it: nothing in
	// CompletionState, CompletionBlockers or RunOutcome consults a forecast, and
	// nothing may start to. A forecast is a prediction to be scored later, not a
	// contract a phase can violate.
	Forecasts []phaseForecastDTO `json:"forecasts"`
	// Attempts are the doc's `## Attempts` entries (quality gates phase 14,
	// wsingest.ParseAttempts), oldest first: every run a relaunch answer
	// discarded, with its archived ref. Read from the doc on each request, like
	// the plan lints below. Never null.
	Attempts []phaseAttemptDTO `json:"attempts"`
	// ForecastLints is what is wrong with those blocks — an unknown band, a
	// confidence outside 0..1, a forecast naming no areas, a posterior with no
	// prior to score against — plus blast_radius_missing, a forecast listing
	// files in a doc with no `Blast radius:` line (wsingest.LintBlastRadius).
	//
	// Computed in the READ path from the stored rows, exactly like the spec
	// rollup's `unknownRefs` beside it, and for the same reason: a lint is a thing
	// to show the operator, never a thing that can refuse an ingest or a run. A
	// plan whose every forecast fails every rule still indexes and still runs.
	ForecastLints []wsingest.ForecastLint `json:"forecastLints"`
	// Surprise is the learning loop's comparison of the forecast with what the
	// CURRENT run measurably did (internal/surprise, migration 0082): the vector,
	// the headline index 0..1 and its top component, the areas diff, bands and
	// outcomes. Null — never a zero score — when the run was not scored: no
	// forecast, no actuals, or nothing measurable.
	//
	// ADVISORY, like the forecast: nothing in CompletionState, CompletionBlockers
	// or RunOutcome consults it, and nothing may start to.
	Surprise *surprise.Stored `json:"surprise"`
	// Landing is the phase's landing lifecycle (migration 0103, phase_landing.go):
	// none | ready | pushed | pr_open | merged | returned, with the change
	// request's URL/number/provider once opened. `ready` is derived here, never
	// stored: nothing landed yet and the run finished.
	Landing landingDTO `json:"landing"`
	// Reopens is the phase's reopen ledger (migration 0104, phase_reopen.go),
	// oldest first: every time a finished phase was sent back because a defect
	// slipped past its gates, with the gate that caught it. Never null.
	Reopens []reopenDTO `json:"reopens"`
	// WorkaroundHits are the places the phase's agent said it changed course
	// (migration 0120, workaround_hits.go), oldest first; WorkaroundTotal counts
	// the key-only ones past the per-session cap too. Never null.
	WorkaroundHits  []workaround.Stored `json:"workaroundHits"`
	WorkaroundTotal int                 `json:"workaroundTotal"`
	// Reviews are the phase's code reviews (migration 0106, phase_reviews
	// scope='phase', reviews.go), newest first, with Findings always "" — the Runs
	// tab fetches the latest review's findings from …/phases/{id}/reviews. Never null.
	Reviews []reviewDTO `json:"reviews"`
	// ReviewBlocks are the doc's `kind: review` rounds as wsingest projected them
	// (migration 0123, review_findings.go), oldest round first, each with its
	// findings. Never null; empty for a phase whose doc carries no block.
	ReviewBlocks []reviewBlockDTO `json:"reviewBlocks"`
	// DeclaredDecisions are the Completion Report's `**Decisions not in the doc**`
	// lines; UndeclaredDecisions the reviewers' `implicit_decisions` none of them
	// covers (same file, ±wsingest.DecisionMatchLines lines). Both from quality
	// standard up (proportional quality gates, phase 12), empty at off. Advice
	// only: nothing in CompletionState or the review verdict consults them.
	// Never null.
	DeclaredDecisions   []implicitDecisionDTO `json:"declaredDecisions"`
	UndeclaredDecisions []implicitDecisionDTO `json:"undeclaredDecisions"`
	// LegacyReview (D21): the phase was Done before review findings existed and
	// carries no block — a badge, never a blocker.
	LegacyReview bool `json:"legacyReview"`
	// ReviewHold (D20): why the doc's latest review round is incomplete —
	// "round N: <reason>" — or "" when it is complete or there is none. The
	// completion gate holds the phase on it (phasegate.ReviewHoldSQL).
	ReviewHold string `json:"reviewHold"`
	// GuardDecision is the phase's OPEN guard decision (verify-not-trust phase 4):
	// its last run touched protected paths and the operator has not answered yet.
	// null otherwise. The phase card shows its badge and answer buttons from it.
	GuardDecision *needsYouDecision `json:"guardDecision"`
	// ReviewDecision is the phase's OPEN review decision (verify-not-trust phase
	// 9): its review cycle did not settle on its own — repeat the review or accept
	// it as is. null otherwise. The Review tab answers it inline.
	ReviewDecision *needsYouDecision `json:"reviewDecision"`
	// Stalled is the phase's current stall — the active stage (executor, reviewer
	// or verifier) stopped working (internal/stall, phase_stall.go). Null when the
	// phase is not stalled. Notification only: nothing in CompletionState or
	// RunOutcome consults it.
	Stalled *phaseStallDTO `json:"stalled"`
	// Resources is the phase doc's `**Resources:**` request beside what the
	// pool last granted the phase's run (shared-resource-pool plan, Phase 8).
	// Always an object; each field is null when there is nothing to show.
	Resources phaseResourcesDTO `json:"resources"`
}

// implicitDecisionDTO is one behaviour the phase doc did not specify: declared by
// the executor or found by the reviewer. File is "" and Line 0 when not given.
type implicitDecisionDTO struct {
	What string `json:"what"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// phaseDecisions is the phase's two decision lists at level: both empty (never
// null) below standard.
func phaseDecisions(docBody string, level quality.Level) (declared, undeclared []implicitDecisionDTO) {
	declared, undeclared = []implicitDecisionDTO{}, []implicitDecisionDTO{}
	if !quality.AtLeast(level, quality.Standard) {
		return declared, undeclared
	}
	ds, us := wsingest.DocDecisions(docBody)
	for _, d := range ds {
		declared = append(declared, implicitDecisionDTO{What: d.What, File: d.File, Line: d.Line})
	}
	for _, u := range us {
		undeclared = append(undeclared, implicitDecisionDTO{What: u.What, File: u.File, Line: u.Line})
	}
	return declared, undeclared
}

// phaseResourcesDTO: what a phase asks of the resource pool and what it got.
//
//   - Declared is the doc's `**Resources:**` value, verbatim (null when the doc
//     declares none) — the operator has to SEE the text to fix it.
//   - Requested is that value parsed: the keys the doc sets (a key left null is
//     supplied by the phase profile at start). Null when nothing is declared or
//     the row does not parse. Bounds are judged at start, not here.
//   - Granted is the latest ledger row for the phase's run (kind phase, key
//     phaserun:<id>) — null before the first run under the pool. Its source is
//     "phase-doc" when the doc's request was granted, "profile:phase" otherwise.
//   - Lint is the phase_resources_invalid message for a malformed row, else null.
type phaseResourcesDTO struct {
	Declared  *string                `json:"declared"`
	Requested *wsingest.DocResources `json:"requested"`
	Granted   *phaseResourceGrantDTO `json:"granted"`
	Lint      *string                `json:"lint"`
}

// phaseResourceGrantDTO is the share a run was admitted with.
type phaseResourceGrantDTO struct {
	Workers    int    `json:"workers"`
	MemMB      int    `json:"memMb"`
	Source     string `json:"source"`
	AdmittedAt string `json:"admittedAt"` // RFC3339
}

// phaseResources builds a phase's Resources from its doc body and the
// reservation ledger. A doc that cannot be read ("" body) shows no declaration;
// a ledger read that fails shows no grant (logged) — advisory fields, never a
// reason to fail the plan read.
func (h *epicsReq) phaseResources(phaseID int64, body string, grants phaseGrants) phaseResourcesDTO {
	var out phaseResourcesDTO
	if declared := wsingest.ParseResources(body); declared != "" {
		out.Declared = &declared
		if l := wsingest.ResourcesLint(declared); l != nil {
			out.Lint = &l.Message
		} else if asked, err := wsingest.ParseResourcesValue(declared); err == nil && !asked.Empty() {
			out.Requested = &asked
		}
	}
	if g, ok := grants[runcore.SlotKey(phaserun.Engine, phaseID)]; ok {
		out.Granted = &phaseResourceGrantDTO{
			Workers: g.Share.Workers, MemMB: g.Share.MemMB, Source: g.Source,
			AdmittedAt: g.AdmittedAt.UTC().Format(time.RFC3339),
		}
	}
	return out
}

// phaseGrants is a plan's latest phase-kind resource grants keyed by slot key
// (runcore.SlotKey(phaserun.Engine, phase id)).
type phaseGrants map[string]runcore.Grant

// planPhaseGrants reads the latest phase-kind grant of every phase in ONE
// statement (runcore.(*Ledger).LatestByKeys), after the phase cursor is closed
// like the other per-plan reads. It used to be one ByKeyLatest per phase: 431
// read transactions per /api/epics poll on the live store, whose WAL read-lock
// syscalls were ≈ 40 % of the daemon's sqlite samples after the 0151 index
// (daemon-cpu-under-load phase 2). A failed read is logged and shows no grant —
// an advisory field, never a reason to fail the plan read.
func (h *epicsReq) planPhaseGrants(phases []epicPhaseDTO) phaseGrants {
	keys := make([]string, 0, len(phases))
	for _, p := range phases {
		keys = append(keys, runcore.SlotKey(phaserun.Engine, p.ID))
	}
	g, err := runcore.LatestGrantsByKeys(h.rq(), keys, poolcfg.KindPhase)
	if err != nil {
		log.Printf("warning: epics: resource grants: %v", err)
		return phaseGrants{}
	}
	return g
}

// phaseForecastDTO is one stored `## Forecast` block. Every text field is
// VERBATIM — the value the author wrote, not a normalized band — because the
// operator cannot fix a typo the API has already hidden (the same decision
// epic_phases.doc_model carries).
type phaseForecastDTO struct {
	Kind         string   `json:"kind"`      // prior | posterior; "" when the block declares none
	WrittenAt    string   `json:"writtenAt"` // RFC3339 as written; "" when absent
	Areas        []string `json:"areas"`
	Files        []string `json:"files"`
	SizeBand     string   `json:"sizeBand"`
	DurationBand string   `json:"durationBand"`
	Outcome      string   `json:"outcome"`
	Risks        []string `json:"risks"`
	// null, not 0, when the author said nothing readable — see migration 0079.
	Confidence *float64 `json:"confidence"`
	// True when this forecast cannot have been a prediction, so calibration must
	// not score it. PostHocReason says which observation decided that:
	// "report-filled" (a prior in a doc whose `## Completion Report` was already
	// filled) or "after-first-edit" (a posterior the run's transcript shows was
	// written after the run's first change to another file). "" when not post hoc.
	PostHoc       bool   `json:"postHoc"`
	PostHocReason string `json:"postHocReason"`
	DocHash       string `json:"docHash"`
}

// epicRollupDTO is a checkbox rollup across all of an epic's phases.
type epicRollupDTO struct {
	Done  int     `json:"done"`
	Total int     `json:"total"`
	Pct   float64 `json:"pct"` // 0..100, 0 when total==0 (no divide-by-zero)
	// How many of the plan's phases the completion gate refuses (phasegate.Check).
	// Feeds planStatus: a plan is "done" only when none of its phases is refused,
	// so a fully-ticked plan whose grades never landed stays `active`.
	IncompletePhases int `json:"incompletePhases"`
}

// specCriterionDTO is one SC-tagged acceptance criterion from plan/spec.md,
// with the phases that declare they deliver it.
type specCriterionDTO struct {
	Cid       string `json:"cid"`
	Text      string `json:"text"`
	Done      bool   `json:"done"`
	CoveredBy []int  `json:"coveredBy"` // phase seqs declaring this cid; empty = uncovered
	// State is the SC ↔ test trace (spec_trace, internal/sctrace): verified |
	// partial | none, or null when nothing was computed (quality off, or no
	// phase covering it has run yet). Separate from CoveredBy on purpose — a
	// phase's claim never reads as a verified test.
	State *string `json:"state"`
	// Tests are the test paths backing State; [] (never null) without a trace.
	Tests []string `json:"tests"`
	// TestPhase is the seq of the phase that set State; null without a trace,
	// or when that phase's row is gone (a renamed doc mints a new id).
	TestPhase *int `json:"testPhase"`
}

// specUnknownRefDTO is a phase Covers reference to an id the spec never
// declared — a speculation signal.
type specUnknownRefDTO struct {
	Seq int    `json:"seq"`
	Cid string `json:"cid"`
}

// epicSpecDTO is the per-epic spec-coverage rollup (criteria × phase Covers).
type epicSpecDTO struct {
	Criteria    []specCriterionDTO  `json:"criteria"`
	Covered     int                 `json:"covered"`
	Total       int                 `json:"total"`
	UnknownRefs []specUnknownRefDTO `json:"unknownRefs"`
}

// epicDTO is one epic (workspace task) with its phases and rollup.
type epicDTO struct {
	TaskID      int64   `json:"taskId"`
	ExternalID  string  `json:"externalId"`
	ProjectID   int64   `json:"projectId"`
	ProjectSlug string  `json:"projectSlug"`
	Title       string  `json:"title"`
	Status      string  `json:"status"` // active | paused | done | archived (planStatus)
	StartedAt   *string `json:"startedAt"`
	PlanDir     string  `json:"planDir"`
	// True when plan/SUMMARY.md exists — the plan-level completion summary the
	// executor writes when the whole plan lands. The UI opens it (via the docs
	// endpoint, path=SUMMARY.md) in a summary modal on done plans.
	HasSummary bool `json:"hasSummary"`
	// True when plan/spec.md exists — the business-level spec the plan derives
	// from. Independent of Spec below: the file may exist before the scanner has
	// parsed criteria rows out of it.
	HasSpec bool `json:"hasSpec"`
	// Spec is the per-epic spec coverage (criteria + coveredBy phase seqs +
	// covered/total + unknown refs); null when the task has no spec_criteria rows.
	Spec *epicSpecDTO `json:"spec"`
	// Evidence is the decision → phase → evidence table (verify-not-trust phase
	// 12, wsingest.LoadDecisionTable) — the same body GET …/evidence serves.
	// Never null; rows is [] for a plan with no decisions or spec criteria.
	Evidence wsingest.DecisionTable `json:"evidence"`
	// PlanReviewStatus is Evidence.PlanReview.Status lifted onto the epic:
	// none | pass | fail | not-verified (an INCONCLUSIVE plan review).
	PlanReviewStatus string         `json:"planReviewStatus"`
	Phases           []epicPhaseDTO `json:"phases"`
	Rollup           epicRollupDTO  `json:"rollup"`
	// Whole-plan run state (migration 0040), null until the plan has ever been
	// run. Distinct from the per-phase RunState above: this is ONE agent handed
	// the whole plan, so it never stamps individual phases.
	PlanRun *planRunDTO `json:"planRun"`
	// LinkedSessions is every session task_sessions attaches to this plan — the
	// daemon's own runs (explicit) AND the interactive sessions inferred from the
	// files they edited (heuristic). Never null; an empty list means nothing has
	// worked on this plan yet, which is a different statement from "we don't know",
	// and until phase 3 the panel could only make the second one.
	LinkedSessions []linkedSessionDTO `json:"linkedSessions"`
	// CardExternalID is set when this plan is a MICRO-PLAN: the board card that
	// materialized it at dispatch (phase 4). The two are one unit of work seen from
	// two pages, and the chip is what makes that navigable instead of a coincidence
	// of names.
	CardExternalID *string `json:"cardExternalId"`
	// PlanState is where a plan kept in specs/ stands with the code host —
	// local | pr-open | merged (internal/planstate) — PlanIgnored whether git
	// ignores it (it then stays local and is never offered a PR), and PlanPR its
	// trip to review: branch, PR, the last failure. All three are absent with
	// SWARMERY_PLAN_BRANCH_MODE off and on every plan not kept in specs/.
	PlanState   *string    `json:"planState,omitempty"`
	PlanIgnored *bool      `json:"planIgnored,omitempty"`
	PlanPR      *planPRDTO `json:"planPr,omitempty"`
	// PlanRecord is a merged plan's record (SC-21): the files waiting for the
	// default branch and the record PR. Absent when nothing waits.
	PlanRecord *planRecordDTO `json:"planRecord,omitempty"`
	// ReportsOmitted is true when the request's reportsFor named other plans:
	// every phase's completionReport is null here because it was left out, not
	// because the phase has none. Clients must not read null as "no report".
	ReportsOmitted bool `json:"reportsOmitted,omitempty"`
}

// reportsFilter is the parsed reportsFor query parameter of GET /api/epics.
//
// The completion reports are most of the list's bytes (~65% on a real
// workspace) and only the plan open on the Plans page renders them, so the page
// asks for that one plan's reports. Absent → every plan keeps its reports (the
// original contract, for the CLI and any other caller). Present → only the
// named plans keep them; an empty value keeps none. A name is an externalId or
// a numeric task id.
type reportsFilter struct {
	active bool
	keep   map[string]bool
}

func parseReportsFilter(r *http.Request) reportsFilter {
	q := r.URL.Query()
	if !q.Has("reportsFor") {
		return reportsFilter{}
	}
	f := reportsFilter{active: true, keep: map[string]bool{}}
	for _, v := range strings.Split(q.Get("reportsFor"), ",") {
		if v = strings.TrimSpace(v); v != "" {
			f.keep[v] = true
		}
	}
	return f
}

// omit reports whether this epic's completion reports are left out.
func (f reportsFilter) omit(e *epicDTO) bool {
	if !f.active {
		return false
	}
	return !f.keep[e.ExternalID] && !f.keep[strconv.FormatInt(e.TaskID, 10)]
}

// linkedSessionDTO is one task_sessions row joined to its session, as the Plans
// page's sessions panel renders it.
//
// LinkSource is the DB's own two-valued vocabulary; the UI shows a third badge
// ("run") for the sessions a phase or plan run stamped on its own row, which it
// can tell apart without another column because those uuids are already in the
// phase/planRun DTOs.
type linkedSessionDTO struct {
	SessionUUID string   `json:"sessionUuid"`
	LinkSource  string   `json:"linkSource"` // explicit | heuristic
	Confidence  *float64 `json:"confidence"` // null for links written without one
	CostUSD     *float64 `json:"costUsd"`    // null while no turn of the session is priced
	StartedAt   string   `json:"startedAt"`
	EndedAt     *string  `json:"endedAt"`
}

// planRunDTO is the plan_runs row for one epic.
type planRunDTO struct {
	Agent *string `json:"agent"`
	Mode  string  `json:"mode"` // auto | subagents | inline
	// RunState: idle | running | done | failed | blocked | partial. The last two
	// arrived with the completion loop (phase 3) — they are both CLEAN exits, and
	// which one it was is decided from the plan's ticked criteria and the run's
	// final assistant text, never from the exit code.
	RunState       string  `json:"runState"`
	RunSessionUUID *string `json:"runSessionUuid"`
	RunStartedAt   *string `json:"runStartedAt"`
	RunError       *string `json:"runError"`
	// Autopilot: the plan's autopilot switch is on (plan_autopilot) — an
	// orchestrated run answers its phases' decisions itself.
	Autopilot bool `json:"autopilot"`
	// RunEvents is this run's completion-loop timeline — see epicPhaseDTO.RunEvents.
	RunEvents []runcore.RunEvent `json:"runEvents"`
}

// wsPlanPayload is the plan_updated WS payload (frozen once shipped) — a thin
// cache-invalidation hint, not data: clients refetch GET /api/epics.
type wsPlanPayload struct {
	TaskID    int64 `json:"taskId"`
	ProjectID int64 `json:"projectId"`
}

// planUpdatedPayload resolves the plan_updated payload for one workspace task
// (the same task→project resolution listEpics performs). nil when the row is
// gone — the WS layer then skips the frame.
func (h *Handler) planUpdatedPayload(taskID int64) (*wsPlanPayload, error) {
	var p wsPlanPayload
	err := h.DB.QueryRow(
		`SELECT id, project_id FROM tasks WHERE id = ? AND source = 'workspace'`,
		taskID).Scan(&p.TaskID, &p.ProjectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// applyExecutorState fills each phase's ExecutorState from its doc marker and
// the plan's whole-plan run (see epicPhaseDTO.ExecutorState). Pure.
func applyExecutorState(phases []epicPhaseDTO, run *planRunDTO) {
	planRunning := run != nil && run.RunState == "running"
	for i := range phases {
		phases[i].ExecutorState = executorState(phases[i], planRunning)
		// AdmitTDDRecheck refuses while a whole-plan run is active (plan-running);
		// an orchestrate-mode plan run does not count, as in planRunActive.
		if planRunning && run.Mode != "orchestrate" {
			phases[i].CanCheckTDD = false
		}
	}
}

func executorState(p epicPhaseDTO, planRunning bool) *string {
	if p.DocStatus == nil || p.RunState == "running" || p.CompletionState == phasegate.StateComplete {
		return nil
	}
	var v string
	switch {
	case *p.DocStatus == "in_progress" && planRunning:
		v = "running"
	case *p.DocStatus == "blocked":
		v = "blocked"
	default:
		return nil
	}
	return &v
}

// planStatus derives the plan lifecycle state. Precedence: zone > README >
// live work > rollup — an archived task is "archived" whatever its README says,
// a paused README beats a complete rollup, and a full rollup reads "done" even
// before the plan is archived, once nothing of the plan is still working. epicDTO.Status is always one of these four values.
//
// allPhasesComplete is the completion gate's verdict across the plan's phases
// (phasegate.Check per phase). A plan whose checkboxes are all ticked but whose
// phases could not be verified reads `active`, not `done` — the four-value
// contract is unchanged, and "done" now means what it says. The per-phase
// `completionState` carries WHY for display; widening this enum instead would
// have forced every consumer of a plan's status to learn a fifth value to say
// something the phase rows already say.
//
// working is planWorking's answer. A phase sent back for a fix keeps its ticks
// and its last verdict, and the plan run outlives its last phase (review, merge),
// so a complete rollup alone moved a plan to `done` while its executor worked.
func planStatus(archived bool, taskStatus string, done, total int, allPhasesComplete, working bool) string {
	switch {
	case archived:
		return "archived"
	case taskStatus == "paused":
		return "paused"
	case phasediag.CriteriaMet(done, total) && allPhasesComplete && !working:
		return "done"
	default:
		return "active"
	}
}

// planWorking reports whether anything of the plan is live: the whole-plan run,
// a phase's run, or a phase's verification. planWorkingRow is the same rule for
// a caller that has not loaded the phases.
func planWorking(run *planRunDTO, phases []epicPhaseDTO) bool {
	if run != nil && run.RunState == "running" {
		return true
	}
	for _, p := range phases {
		if p.RunState == "running" || p.VerifyRunning {
			return true
		}
	}
	return false
}

// planWorkingRow answers planWorking for one plan from the database.
func (h *Handler) planWorkingRow(taskID int64) (bool, error) {
	var working bool
	err := h.rq().QueryRow(`
		SELECT EXISTS (SELECT 1 FROM plan_runs WHERE workspace_task_id = ? AND run_state = 'running')
		    OR EXISTS (SELECT 1 FROM epic_phases e
		                WHERE e.workspace_task_id = ?
		                  AND (e.run_state = 'running'
		                    OR EXISTS (SELECT 1 FROM verification_runs v
		                                WHERE v.target_key = 'phase:' || e.id AND v.status = 'running')))`,
		taskID, taskID).Scan(&working)
	return working, err
}

// ── GET /api/epics ──────────────────────────────────────────────────────────

// listEpics returns every workspace task that has ≥1 epic_phase, optionally
// scoped by projectId, newest first, each with its phases and checkbox rollup.
//
// It and every helper below it read through h.rq(), like the other hot GETs:
// the listing is ~15 queries per plan, and on the single writer connection each
// one queued behind ingest, so the Plans page waited seconds (minutes under a
// busy fleet) for what takes ~0.3 s on an idle connection. Nothing on this path
// writes; TestEpicsServeWhileWriterHeld holds the writer to keep it that way.
func (h *Handler) listEpics(w http.ResponseWriter, r *http.Request) {
	req := h.reader()
	// Only on the read pool: a transaction on the single writer connection
	// would hold it for the whole request.
	if h.RO != nil {
		if tx, err := h.RO.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true}); err == nil {
			defer tx.Rollback() //nolint:errcheck // read-only: nothing to keep
			req.q = tx
		}
	}
	req.listEpics(w, r)
}

func (h *epicsReq) listEpics(w http.ResponseWriter, r *http.Request) {
	// The read transaction is bound to the request: when the client leaves,
	// database/sql rolls it back and every later read fails. Nobody is waiting
	// for the answer then, so that is not an error to log.
	fail := func(err error) {
		if r.Context().Err() == nil {
			writeErr(w, err)
		}
	}
	q := `
		SELECT t.id, COALESCE(t.external_id,''), t.project_id, p.slug, t.title,
		       t.status, t.archived_at IS NOT NULL, t.started_at,
		       (SELECT path FROM task_artifacts WHERE task_id = t.id AND kind = 'plan')
		FROM tasks t
		JOIN projects p ON p.id = t.project_id
		WHERE t.source = 'workspace'
		  AND EXISTS (SELECT 1 FROM epic_phases e WHERE e.workspace_task_id = t.id)`
	var args []any
	if pid := r.URL.Query().Get("projectId"); pid != "" {
		q += ` AND t.project_id = ?`
		args = append(args, pid)
	}
	q += ` ORDER BY t.started_at DESC, t.id DESC`
	reports := parseReportsFilter(r)

	rows, err := h.rq().Query(q, args...)
	if err != nil {
		fail(err)
		return
	}
	// Materialize the epic rows FIRST, then close the cursor — the SQLite pool
	// is single-connection, so hydrating phases (a nested Query) while this
	// cursor is open would deadlock. Second pass runs the per-epic queries.
	out := []epicDTO{}
	archived := []bool{} // parallel to out — feeds the planStatus derivation
	for rows.Next() {
		var e epicDTO
		var arch bool
		var planDir sql.NullString
		if err := rows.Scan(&e.TaskID, &e.ExternalID, &e.ProjectID, &e.ProjectSlug,
			&e.Title, &e.Status, &arch, &e.StartedAt, &planDir); err != nil {
			rows.Close()
			fail(err)
			return
		}
		e.PlanDir = planDir.String
		out = append(out, e)
		archived = append(archived, arch)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		fail(err)
		return
	}

	// One query for every plan's run state, overlaid below — not a per-epic
	// lookup inside the loop.
	planRuns, err := h.planRunsByTask()
	if err != nil {
		fail(err)
		return
	}
	// Same posture for spec criteria: one query keyed by task, materialized
	// before the per-epic pass (single-connection pool — see the comment above).
	specCriteria, err := h.specCriteriaByTask()
	if err != nil {
		fail(err)
		return
	}
	// And for the linked sessions. Same reason again: one query, materialized
	// before the loop, never a per-epic lookup inside it.
	linkedSessions, err := h.linkedSessionsByTask()
	if err != nil {
		fail(err)
		return
	}
	// Which of these plans are micro-plans, and of which card. Same posture.
	microPlanCards, err := h.microPlanCardsByTask()
	if err != nil {
		fail(err)
		return
	}

	for i := range out {
		if r.Context().Err() != nil {
			return // the client left: skip the remaining plans
		}
		out[i].PlanRun = planRuns[out[i].TaskID]
		phases, rollup, covers, err := h.epicPhases(out[i].TaskID, out[i].PlanDir)
		if err != nil {
			fail(err)
			return
		}
		applyExecutorState(phases, out[i].PlanRun)
		if reports.omit(&out[i]) {
			for j := range phases {
				phases[j].CompletionReport = nil
			}
			out[i].ReportsOmitted = true
		}
		out[i].Phases = phases
		out[i].Rollup = rollup
		out[i].Spec = buildEpicSpec(specCriteria[out[i].TaskID], covers)
		if out[i].Evidence, err = wsingest.LoadDecisionTable(h.rq(), out[i].TaskID); err != nil {
			fail(err)
			return
		}
		out[i].PlanReviewStatus = out[i].Evidence.PlanReview.Status
		if card, ok := microPlanCards[out[i].TaskID]; ok {
			out[i].CardExternalID = &card
		}
		out[i].LinkedSessions = linkedSessions[out[i].TaskID]
		if out[i].LinkedSessions == nil {
			out[i].LinkedSessions = []linkedSessionDTO{} // [] not null: the UI maps over it
		}
		if out[i].PlanDir != "" {
			if fi, err := os.Stat(filepath.Join(out[i].PlanDir, "SUMMARY.md")); err == nil && !fi.IsDir() {
				out[i].HasSummary = true
			}
			if fi, err := os.Stat(filepath.Join(out[i].PlanDir, "spec.md")); err == nil && !fi.IsDir() {
				out[i].HasSpec = true
			}
		}
		// Normalize the raw tasks.status (running|paused|done) into the plan
		// lifecycle contract: active | paused | done | archived.
		out[i].Status = planStatus(archived[i], out[i].Status, rollup.Done, rollup.Total,
			rollup.IncompletePhases == 0, planWorking(out[i].PlanRun, phases))
	}
	h.attachPlanStates(r.Context(), out)
	writeJSON(w, out, nil)
}

// microPlanCardsByTask maps a workspace task id to the external id of the board
// card whose dispatch materialized it — empty for every hand-written plan.
//
// Joined through tasks.workspace_dir rather than a foreign key because that column
// holds the dir, which is the durable identity: a workspace task row is re-derived
// from the tree, so an id cached at mint time would go stale on the first rename.
func (h *epicsReq) microPlanCardsByTask() (map[int64]string, error) {
	rows, err := h.rq().Query(`
		SELECT ta.task_id, c.external_id
		  FROM tasks c
		  JOIN task_artifacts ta ON ta.kind = 'plan' AND ta.path = c.workspace_dir || '/plan'
		 WHERE c.source = 'queue' AND c.workspace_dir IS NOT NULL AND c.workspace_dir <> ''
		   AND c.external_id IS NOT NULL AND c.external_id <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var (
			taskID int64
			extID  string
		)
		if err := rows.Scan(&taskID, &extID); err != nil {
			return nil, err
		}
		out[taskID] = extID
	}
	return out, rows.Err()
}

// linkedSessionsByTask loads every workspace task's linked sessions, keyed by task
// id, newest first.
//
// Restricted to source='workspace' rows so a board card's dispatch links never
// arrive here — the board has its own surface for those, and the join is otherwise
// over every link in the database.
//
// Cost comes from the session's turns (SUM(cost_usd), null while nothing is priced),
// the same expression the sessions list uses, so a session's cost reads identically
// in both places.
func (h *epicsReq) linkedSessionsByTask() (map[int64][]linkedSessionDTO, error) {
	rows, err := h.rq().Query(`
		SELECT ts.task_id, se.session_uuid, ts.link_source, ts.confidence,
		       (SELECT SUM(t.cost_usd) FROM turns t WHERE t.session_id = se.id),
		       se.started_at, se.ended_at
		  FROM task_sessions ts
		  JOIN sessions se ON se.id = ts.session_id
		  JOIN tasks tk ON tk.id = ts.task_id
		 WHERE tk.source = 'workspace'
		 ORDER BY ts.task_id, se.started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]linkedSessionDTO{}
	for rows.Next() {
		var (
			taskID int64
			d      linkedSessionDTO
			conf   sql.NullFloat64
			cost   sql.NullFloat64
			ended  sql.NullString
		)
		if err := rows.Scan(&taskID, &d.SessionUUID, &d.LinkSource, &conf, &cost,
			&d.StartedAt, &ended); err != nil {
			return nil, err
		}
		if conf.Valid {
			d.Confidence = &conf.Float64
		}
		if cost.Valid {
			d.CostUSD = &cost.Float64
		}
		if ended.Valid {
			d.EndedAt = &ended.String
		}
		out[taskID] = append(out[taskID], d)
	}
	return out, rows.Err()
}

// planRunsByTask loads every plan_runs row keyed by workspace task id. Plan
// runs are rare (one row per plan that has ever been run), so the whole table is
// cheaper to fetch once than to look up per epic.
func (h *epicsReq) planRunsByTask() (map[int64]*planRunDTO, error) {
	rows, err := h.rq().Query(`
		SELECT r.workspace_task_id, r.agent, r.mode, r.run_state, r.run_session_uuid, r.run_started_at, r.run_error,
		       COALESCE(a.enabled, 0)
		  FROM plan_runs r
		  LEFT JOIN plan_autopilot a ON a.workspace_task_id = r.workspace_task_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*planRunDTO{}
	for rows.Next() {
		var (
			taskID                            int64
			dto                               planRunDTO
			agent, uuid, startedAt, runErrStr sql.NullString
		)
		var autopilot int
		if err := rows.Scan(&taskID, &agent, &dto.Mode, &dto.RunState, &uuid, &startedAt, &runErrStr, &autopilot); err != nil {
			return nil, err
		}
		dto.Autopilot = autopilot != 0
		if agent.Valid {
			dto.Agent = &agent.String
		}
		if uuid.Valid {
			dto.RunSessionUUID = &uuid.String
		}
		if startedAt.Valid {
			dto.RunStartedAt = &startedAt.String
		}
		if runErrStr.Valid {
			dto.RunError = &runErrStr.String
		}
		out[taskID] = &dto
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// After the cursor is closed, never inside the loop — see loadPhases for the
	// single-connection deadlock this ordering avoids.
	rows.Close()
	for taskID, dto := range out {
		dto.RunEvents = runEventsOrEmpty(runcore.RunEventsFrom(h.rq(), planrun.Engine, taskID))
	}
	return out, nil
}

// specCriteriaByTask loads every spec_criteria row keyed by workspace task id,
// in spec.md order. Plans with a spec are rare enough that one whole-table
// fetch is cheaper (and pool-safer) than a per-epic lookup.
func (h *epicsReq) specCriteriaByTask() (map[int64][]specCriterionDTO, error) {
	// LEFT JOINs: a criterion without a trace row is still a criterion, and a
	// trace whose phase row was replaced keeps its state with a null phase.
	rows, err := h.rq().Query(`
		SELECT sc.workspace_task_id, sc.cid, sc.text, sc.done,
		       st.state, COALESCE(st.tests_json, '[]'), ep.seq
		  FROM spec_criteria sc
		  LEFT JOIN spec_trace st ON st.task_id = sc.workspace_task_id AND st.sc_id = sc.cid
		  LEFT JOIN epic_phases ep ON ep.id = st.phase_id
		 ORDER BY sc.workspace_task_id, sc.pos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]specCriterionDTO{}
	for rows.Next() {
		var (
			taskID    int64
			c         specCriterionDTO
			state     sql.NullString
			testsJSON string
			seq       sql.NullInt64
		)
		if err := rows.Scan(&taskID, &c.Cid, &c.Text, &c.Done, &state, &testsJSON, &seq); err != nil {
			return nil, err
		}
		c.CoveredBy = []int{} // empty array, not null — "uncovered" is a value
		if state.Valid {
			c.State = &state.String
		}
		if err := json.Unmarshal([]byte(testsJSON), &c.Tests); err != nil || c.Tests == nil {
			c.Tests = []string{}
		}
		if seq.Valid {
			n := int(seq.Int64)
			c.TestPhase = &n
		}
		out[taskID] = append(out[taskID], c)
	}
	return out, rows.Err()
}

// phaseCovers pairs a phase's seq with the spec-criterion ids its doc declares
// (epic_phases.covers, parsed by wsingest).
type phaseCovers struct {
	seq  int
	cids []string
}

// buildEpicSpec cross-joins a task's spec criteria with its phases' Covers
// declarations: CoveredBy = seqs of phases declaring the cid, UnknownRefs =
// (seq, cid) pairs where a phase covers an id the spec never declared. nil when
// the task has zero criteria rows — the DTO's `spec` is null for spec-less plans.
func buildEpicSpec(criteria []specCriterionDTO, covers []phaseCovers) *epicSpecDTO {
	if len(criteria) == 0 {
		return nil
	}
	byCid := make(map[string]int, len(criteria))
	for i, c := range criteria {
		byCid[c.Cid] = i
	}
	spec := &epicSpecDTO{
		Criteria:    criteria,
		Total:       len(criteria),
		UnknownRefs: []specUnknownRefDTO{},
	}
	seenRef := map[string]bool{} // dedupes both coveredBy seqs and unknown pairs
	for _, pc := range covers {
		for _, cid := range pc.cids {
			key := strconv.Itoa(pc.seq) + " " + cid
			if seenRef[key] {
				continue
			}
			seenRef[key] = true
			if i, ok := byCid[cid]; ok {
				spec.Criteria[i].CoveredBy = append(spec.Criteria[i].CoveredBy, pc.seq)
			} else {
				spec.UnknownRefs = append(spec.UnknownRefs, specUnknownRefDTO{Seq: pc.seq, Cid: cid})
			}
		}
	}
	for _, c := range spec.Criteria {
		if len(c.CoveredBy) > 0 {
			spec.Covered++
		}
	}
	return spec
}

// epicPhases loads one epic's phases (joined to the board task an activation
// minted) plus the checkbox rollup and each phase's Covers declaration. planDir
// is used to compute each phase's path relative to plan/ (the ?path= the doc
// endpoints accept).
func (h *epicsReq) epicPhases(taskID int64, planDir string) ([]epicPhaseDTO, epicRollupDTO, []phaseCovers, error) {
	// Whether the closure condition applies at all is a process-level fact,
	// resolved once. (It used to also resolve a per-plan lesson here; that
	// condition was removed from the gate — see phasegate.Check.)
	closureRequired := phasegate.ClosureGateEnabled()

	rows, err := h.rq().Query(`
		SELECT e.id, e.seq, e.name, e.doc_path, e.depends_on, e.covers,
		       e.checkboxes_total, e.checkboxes_done, e.doc_status, e.doc_updated_at,
		       e.criteria_land_open, e.criteria_manual_open, e.legacy_review,
		       `+phasegate.ReviewHoldSQL+`, `+phasegate.ReviewDecisionSQL+`,
		       e.completion_report, e.activated_at, e.activated_board_task_id,
		       bt.external_id, bt.board_column,
		       e.run_state, e.run_session_uuid, e.run_started_at, e.run_error,
		       e.run_ended_at, e.run_checkboxes_before, e.run_checkboxes_after,
		       e.verify_mode, e.verify_verdict, e.verify_detail,
		       COALESCE(e.tdd_mode, 'off'), e.tdd_verdict, e.tdd_detail,
		       `+phasegate.TDDDecisionSQL+`,
		       e.testwriter_state, e.testwriter_commit, e.testwriter_reason,
		       e.quality_header, e.quality_level, e.quality_source,
		       e.doc_model,
		       se.model,
		       COALESCE(e.run_branch, ''),
		       e.blast_radius,
		       e.decision_deps,
		       e.verify_accepted_at, COALESCE(e.verify_accept_reason, ''),
		       `+landingColumns+`
		FROM epic_phases e
		LEFT JOIN tasks bt ON bt.id = e.activated_board_task_id
		-- The run's own record of which model it used. LEFT, so a phase that never
		-- ran (or whose session has not been ingested) still comes back; sessions
		-- .session_uuid is UNIQUE, so this can never fan a phase row out.
		LEFT JOIN sessions se ON se.session_uuid = e.run_session_uuid
		WHERE e.workspace_task_id = ?
		ORDER BY e.seq, e.id`, taskID)
	if err != nil {
		return nil, epicRollupDTO{}, nil, err
	}
	defer rows.Close()

	phases := []epicPhaseDTO{}
	covers := []phaseCovers{}
	blastRadii := map[int64]string{}
	decisionDeps := map[int64][]string{}
	var rollup epicRollupDTO
	for rows.Next() {
		var (
			p            epicPhaseDTO
			depsJSON     string
			coversJSON   string
			docStatus    sql.NullString
			docUpdatedAt sql.NullString
			completion   sql.NullString
			boardTaskID  sql.NullInt64
			boardExtID   sql.NullString
			boardCol     sql.NullString
			runUUID      sql.NullString
			runStartedAt sql.NullString
			runError     sql.NullString
			runEndedAt   sql.NullString
			// The run's measurement interval (migrations 0041/0042). Both stay
			// sql.NullInt64 all the way into OutcomeFromRow — it is the NULLness
			// itself that carries "unmeasured".
			runCheckboxesBefore sql.NullInt64
			runCheckboxesAfter  sql.NullInt64
			// The verdict columns (0057). NULL until the phase has been graded, which
			// is the normal state: verification is opt-in per doc.
			verifyVerdict sql.NullString
			verifyDetail  sql.NullString
			// The TDD columns (0142). NOT NULL with '' defaults, so "never checked"
			// arrives as the empty string rather than a NULL.
			tddVerdict string
			tddDetail  string
			// sessions.model for the linked run. NULL both when no session is
			// joined and when that session has no model recorded yet.
			runModel sql.NullString
			// epic_phases.doc_model (0069) — the doc's own declaration. NULL for
			// every phase whose doc carries no `**Model:**` header, which is all of
			// them until an author opts in.
			docModel sql.NullString
			// epic_phases.run_branch (0043): served as p.RunBranch and read
			// for canReverify.
			runBranch string
			// epic_phases.blast_radius (0126): the doc's `Blast radius:` line,
			// read only to lint its absence beside the forecast lints.
			blastRadius string
			// The landing columns (0103), daemon-owned.
			landing landingRow
			// epic_phases.decision_deps (0122), doc-owned JSON list of D-n.
			decisionDepsJSON string
			// phasegate.ReviewDecisionSQL: the latest review decision's state.
			reviewDecision string
			// phasegate.TDDDecisionSQL: the latest test-first decision's state.
			tddDecision string
			// epic_phases.verify_accepted_at (0149): NULL until the operator
			// accepts an inconclusive verdict.
			verifyAcceptedAt sql.NullString
			// The test-writer stage (0148), NOT NULL with '' defaults.
			tw testWriterDTO
		)
		dest := []any{&p.ID, &p.Seq, &p.Name, &p.DocPath, &depsJSON, &coversJSON,
			&p.CheckboxesTotal, &p.CheckboxesDone, &docStatus, &docUpdatedAt,
			&p.LandOpen, &p.ManualOpen, &p.LegacyReview, &p.ReviewHold, &reviewDecision,
			&completion, &p.ActivatedAt, &boardTaskID, &boardExtID, &boardCol,
			&p.RunState, &runUUID, &runStartedAt, &runError,
			&runEndedAt, &runCheckboxesBefore, &runCheckboxesAfter,
			&p.VerifyMode, &verifyVerdict, &verifyDetail, &p.TDDMode, &tddVerdict, &tddDetail, &tddDecision,
			&tw.State, &tw.Commit, &tw.Reason,
			&p.QualityHeader, &p.QualityLevel, &p.QualitySource,
			&docModel, &runModel, &runBranch, &blastRadius,
			&decisionDepsJSON, &verifyAcceptedAt, &p.VerifyAcceptReason}
		if err := rows.Scan(append(dest, landing.dest()...)...); err != nil {
			return nil, epicRollupDTO{}, nil, err
		}
		p.Landing = landing.dto(p.RunState)
		decisionDeps[p.ID] = decodeStrList(decisionDepsJSON)
		p.RunBranch = runBranch
		blastRadii[p.ID] = blastRadius
		p.DependsOn = decodeIntList(depsJSON)
		covers = append(covers, phaseCovers{seq: p.Seq, cids: decodeStrList(coversJSON)})
		p.DocRelPath = relToPlan(planDir, p.DocPath)
		if docStatus.Valid {
			p.DocStatus = &docStatus.String
		}
		if docUpdatedAt.Valid {
			p.DocUpdatedAt = &docUpdatedAt.String
		}
		if completion.Valid {
			p.CompletionReport = &completion.String
		}
		if boardTaskID.Valid {
			p.BoardTaskID = &boardTaskID.Int64
		}
		if boardExtID.Valid {
			p.BoardTaskExternalID = &boardExtID.String
		}
		if boardCol.Valid {
			p.BoardColumn = &boardCol.String
		}
		if runUUID.Valid {
			p.RunSessionUUID = &runUUID.String
		}
		// An empty sessions.model is "not recorded", not a model name — it must
		// read as null rather than as a chip with no text in it.
		if runModel.Valid && runModel.String != "" {
			p.RunModel = &runModel.String
		}
		// Same guard, same reason: an empty declaration is "the doc asks for
		// nothing", not a model whose name is the empty string.
		if docModel.Valid && docModel.String != "" {
			p.DocModel = &docModel.String
		}
		if runStartedAt.Valid {
			p.RunStartedAt = &runStartedAt.String
		}
		if runError.Valid {
			p.RunError = &runError.String
		}
		if runCheckboxesBefore.Valid {
			v := int(runCheckboxesBefore.Int64)
			p.RunCheckboxesBefore = &v
		}
		if runEndedAt.Valid {
			p.RunEndedAt = &runEndedAt.String
		}
		if verifyVerdict.Valid {
			p.VerifyVerdict = &verifyVerdict.String
		}
		if verifyDetail.Valid {
			// A FAIL's verify_detail may carry verify.EncodeFailDetail's structured
			// suffix (marker + \x1f field separators); the API's readers (the
			// plan list, landing, PR bodies) see only the plain reasons.
			visible := verify.VisibleDetail(verifyDetail.String)
			p.VerifyDetail = &visible
		}
		p.VerifyAcceptedAt = nullStrPtr(verifyAcceptedAt)
		// A phase run live for THIS phase also hides it (merged phases are never
		// re-run, but a stale 'running' row from before the merge should not
		// offer an acceptance mid-run); VerifyRunning (a re-verification in
		// flight) is folded in below, once that batched query has run.
		p.CanAcceptVerify = verifyVerdict.String == phasegate.VerdictInconclusive &&
			!verifyAcceptedAt.Valid && p.RunState != "running"
		// "" is "never checked", which must read as null rather than as a verdict
		// whose name is the empty string — the chip keys off the null.
		if tddVerdict != "" {
			p.TDDVerdict = &tddVerdict
		}
		if json.Valid([]byte(tddDetail)) && tddDetail != "" {
			p.TDDDetail = json.RawMessage(tddDetail)
		}
		// "" is "this run never ran the stage": null, not a state with no name.
		if tw.State != "" {
			p.TestWriter = &tw
		}
		// OutcomeFromRow, never the pure Outcome: the row-aware version is where the
		// stamped right edge beats the live count and a NULL baseline stays
		// unmeasured. Diagnose goes through the same call, so the list chip and the
		// diagnosis modal cannot disagree.
		p.RunOutcome = phasediag.OutcomeFromRow(
			p.RunState, p.CheckboxesTotal, p.CheckboxesDone,
			runCheckboxesBefore, runCheckboxesAfter)
		// THE gate — the same call phaserun's dependency check and the diagnosis
		// modal make, so no surface can privately decide this row is done.
		gateIn := phasegate.Input{
			CriteriaDone:     p.CheckboxesDone,
			CriteriaTotal:    p.CheckboxesTotal,
			VerifyMode:       p.VerifyMode,
			VerifyVerdict:    verifyVerdict.String,
			VerifyAccepted:   verifyAcceptedAt.Valid,
			LegacyDone:       boardCol.String == "done" || (p.BoardTaskID != nil && p.ActivatedAt != nil && boardCol.String == "archived"),
			CompletionReport: completion.String,
			Ran:              runEndedAt.Valid,
			Dispatched:       runStartedAt.Valid,
			ClosureRequired:  closureRequired,
			ReviewHold:       p.ReviewHold,
			LegacyReview:     p.LegacyReview,
			TDDMode:          p.TDDMode,
			TDDVerdict:       tddVerdict,
		}
		gateIn.ReviewDecisionOpen, gateIn.ReviewAccepted = phasegate.ParseReviewDecision(reviewDecision)
		gateIn.TDDDecisionOpen, gateIn.TDDAccepted = phasegate.ParseTDDDecision(tddDecision)
		gate := phasegate.Check(gateIn)
		p.CompletionState = gate.State
		p.CompletionBlockers = gate.Reasons
		if p.CompletionBlockers == nil {
			p.CompletionBlockers = []string{} // [] not null: the UI maps over it
		}
		// A skipped phase (`Status: Skipped`) has left the plan: neither its
		// criteria nor its gate count toward the rollup.
		skipped := p.DocStatus != nil && *p.DocStatus == wsingest.DocStatusSkipped
		if gate.HoldsPlanBack(gateIn) && !skipped {
			rollup.IncompletePhases++
		}
		// The endpoint's own row predicate, never a copy of it.
		p.CanReverify = phaserun.ReverifyEligible(phaserun.Eligibility{
			VerifyMode:    p.VerifyMode,
			VerifyVerdict: verifyVerdict.String,
			RunState:      p.RunState,
			RunBranch:     runBranch,
			CriteriaDone:  p.CheckboxesDone,
			CriteriaTotal: p.CheckboxesTotal,
			LandOpen:      p.LandOpen,
			ManualOpen:    p.ManualOpen,
			Landed:        landing.landed(),
		}) == nil
		// A held slot (a run, a re-verification, a check already running) reads
		// as not checkable, so the button does not reappear while the check runs.
		p.CanCheckTDD = phaserun.TDDCheckEligible(p.TDDMode, tddVerdict, p.RunState, runBranch) &&
			(phaserunSvc == nil || !phaserunSvc.InFlight(p.ID))
		if !skipped {
			rollup.Done += p.CheckboxesDone
			rollup.Total += p.CheckboxesTotal
		}
		phases = append(phases, p)
	}
	if err := rows.Err(); err != nil {
		return nil, epicRollupDTO{}, nil, err
	}
	// The run_events read happens AFTER this result set is closed, never inside
	// the loop above, and that is not a style preference: the store runs on a
	// single SQLite connection, so issuing a second query while these rows are
	// still open takes the only connection the outer cursor is holding and the
	// handler deadlocks until the test binary's 10-minute panic timeout. (Observed
	// exactly that way on the first draft of this change.) The explicit Close is
	// what makes the ordering true — the deferred one runs far too late.
	rows.Close()
	// Same rule, same reason: one query for the whole task AFTER the cursor is
	// closed, never one per phase inside the loop.
	usage := h.phaseRunModels(taskID)
	h.attachDecisionHolds(taskID, phases, decisionDeps) // same rule: one query, cursor closed
	forecasts := h.phaseForecasts(taskID)               // same rule, same reason: one query, cursor closed
	surprises := h.phaseSurprises(taskID)               // and again
	docs := make(map[int64]string, len(phases))
	for _, p := range phases {
		docs[p.ID] = p.DocPath
	}
	reopens := h.phaseReopens(taskID, docs)           // and again
	reviews := h.phaseReviews(taskID)                 // and again
	blocks := h.phaseReviewBlocks(taskID, docs)       // and again
	verifying := h.phasesVerifying(phases)            // and again
	verifyInputs := h.phasesVerifyInputs(phases)      // and again
	workarounds := h.phaseWorkaroundHits(taskID)      // and again
	guards := h.phaseGuardDecisions(taskID)           // and again
	reviewDecs := h.phaseReviewDecisions(taskID)      // and again
	stalls := h.phaseStalls(taskID, time.Now().UTC()) // and again
	tddSuites := h.planDeclaresTDDSuites(taskID)      // and again
	grants := h.planPhaseGrants(phases)               // and again

	// Same project.json files as tddSuites, read once for the whole plan.
	projQuality, projQualitySet := h.planProjectQuality(taskID)
	// The plan's repo root, for the verify-path-missing lint below. "" (an
	// unresolved project) makes the lint a no-op rather than guessing.
	repoRoot, err := h.planRepoRoot(taskID)
	if err != nil {
		log.Printf("warning: epics: project of task %d unreadable for the verify-path lint: %v", taskID, err)
	}
	for i := range phases {
		phases[i].Stalled = stalls[phases[i].ID]
		phases[i].VerifyRunning = verifying[phases[i].ID]
		// VerifyRunning only resolves here (a batched query run after the main
		// loop), so CanAcceptVerify's live-run exclusion is finished off here too.
		if phases[i].VerifyRunning {
			phases[i].CanAcceptVerify = false
		}
		phases[i].VerifyInputs = verifyInputs[phases[i].ID]
		phases[i].RunEvents = runEventsOrEmpty(runcore.RunEventsFrom(h.rq(), phaserun.Engine, phases[i].ID))
		used := usage[phases[i].ID]
		if used == nil {
			used = []phaseModelUseDTO{} // [] not null: the UI maps over it
		}
		phases[i].RunModels, phases[i].RunModelFellBack = used, fellBack(used)
		fs := forecasts[phases[i].ID]
		phases[i].Forecasts = forecastDTOs(fs)
		only := forecastsOnly(fs)
		// The blast-radius lint rides the forecast channel: it judges the forecast's
		// files against the doc's `Blast radius:` line, and is as advisory.
		// The doc is read once per phase, here: the plan-side lints below and the
		// Resources declaration both judge its body. Unreadable ⇒ "" ⇒ neither.
		docBody := ""
		if b, err := os.ReadFile(phases[i].DocPath); err == nil {
			docBody = string(b)
		}
		phases[i].Attempts = attemptDTOs(docBody)
		if open, ok := wsingest.OperatorOnlyOpen(docBody); ok {
			phases[i].OperatorOnly = true
			phases[i].OperatorOnlyReason = (&phaserun.OperatorOnlyError{Criteria: open}).Error()
		}
		phases[i].ForecastLints = append(wsingest.LintForecasts(only),
			wsingest.LintBlastRadius(only, blastRadii[phases[i].ID])...)
		// Plan-authoring lints on the same advisory channel: an operator-worded
		// criterion with no [LAND]/[MANUAL] marker, and a guard that protects the
		// phase's own files (D-6: a lint, never an automatic allow).
		phases[i].ForecastLints = append(phases[i].ForecastLints, wsingest.LintOperatorUnmarked(docBody)...)
		phases[i].ForecastLints = append(phases[i].ForecastLints, wsingest.LintGuardOwnFiles(docBody)...)
		// A Verify block a non-carriable command voids: the verifier runs with
		// the bypass fallback and nothing else told the doc's author that.
		phases[i].ForecastLints = append(phases[i].ForecastLints, wsingest.LintVerifyBlockVoid(docBody)...)
		// A Verify command naming a Go package pattern or cd/npm directory the
		// repo does not have: the only way to learn that used to be reading the
		// executor's Completion Report after the run hung at verify-failed.
		phases[i].ForecastLints = append(phases[i].ForecastLints, wsingest.LintVerifyPathMissing(docBody, repoRoot)...)
		// `**TDD:** on` in a project with nothing to run: said before the phase
		// runs, because afterwards it is only a `not-applicable` chip.
		phases[i].ForecastLints = append(phases[i].ForecastLints, wsingest.LintTDDWithoutSuites(docBody, tddSuites)...)
		// Falsifiable criteria and an `## Out of scope` section, asked for from
		// standard up: the level the phase's next run would resolve (project
		// level, the doc's `**Quality:**` row, the prior forecast's band).
		qres := quality.Effective(quality.Inputs{
			Project: projQuality, ProjectSet: projQualitySet,
			Header:   wsingest.ParseQuality(docBody),
			Band:     priorBand(fs),
			Disabled: quality.GatesDisabled(),
		})
		phases[i].ForecastLints = append(phases[i].ForecastLints, wsingest.LintPlanQuality(docBody, qres.Level)...)
		// The report's `**Decisions not in the doc**` field, asked for at the same
		// level, and the two decision lists it is matched into.
		phases[i].ForecastLints = append(phases[i].ForecastLints, wsingest.LintReportDecisions(docBody, qres.Level)...)
		phases[i].DeclaredDecisions, phases[i].UndeclaredDecisions = phaseDecisions(docBody, qres.Level)
		phases[i].Surprise = surprises[phases[i].ID]
		phases[i].Reopens = reopens[phases[i].ID]
		if phases[i].Reopens == nil {
			phases[i].Reopens = []reopenDTO{} // [] not null: the UI maps over it
		}
		phases[i].Reviews = reviews[phases[i].ID]
		if phases[i].Reviews == nil {
			phases[i].Reviews = []reviewDTO{}
		}
		phases[i].ReviewBlocks = blocks[phases[i].ID]
		if phases[i].ReviewBlocks == nil {
			phases[i].ReviewBlocks = []reviewBlockDTO{}
		}
		wh := workarounds[phases[i].ID]
		phases[i].WorkaroundHits, phases[i].WorkaroundTotal = wh.Hits, wh.Total
		if phases[i].WorkaroundHits == nil {
			phases[i].WorkaroundHits = []workaround.Stored{} // [] not null: the UI maps over it
		}
		phases[i].GuardDecision = guards[phases[i].ID]
		phases[i].ReviewDecision = reviewDecs[phases[i].ID]
		phases[i].Resources = h.phaseResources(phases[i].ID, docBody, grants)
	}
	if rollup.Total > 0 {
		rollup.Pct = float64(rollup.Done) / float64(rollup.Total) * 100
	}
	return phases, rollup, covers, nil
}

// storedForecast is a phase_forecasts row: the parsed forecast wsingest owns the
// shape of, plus the doc hash the scan stamped on it. doc_hash lives here rather
// than on wsingest.Forecast because it is not part of the FORMAT — the parser
// cannot know it, the scan derives it from the file it read, and only a later
// scoring pass (is the forecast I am grading still the one in the doc?) cares.
type storedForecast struct {
	wsingest.Forecast
	DocHash string
}

// priorBand is the size band of the latest non-post-hoc PRIOR forecast in fs —
// what `auto` resolves by, as phaserun.priorSizeBand reads it at run start.
func priorBand(fs []storedForecast) string {
	for i := len(fs) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(fs[i].Kind), "prior") && !fs[i].PostHoc {
			return strings.TrimSpace(fs[i].SizeBand)
		}
	}
	return ""
}

// forecastDTOs renders stored forecasts for the wire. Always a non-nil slice:
// the UI maps over it, and "this phase declares no forecast" is [] rather than
// null for the same reason CompletionBlockers is.
func forecastDTOs(fs []storedForecast) []phaseForecastDTO {
	out := make([]phaseForecastDTO, 0, len(fs))
	for _, f := range fs {
		out = append(out, phaseForecastDTO{
			Kind:          f.Kind,
			WrittenAt:     f.WrittenAt,
			Areas:         nonNilStrs(f.Areas),
			Files:         nonNilStrs(f.Files),
			SizeBand:      f.SizeBand,
			DurationBand:  f.DurationBand,
			Outcome:       f.Outcome,
			Risks:         nonNilStrs(f.Risks),
			Confidence:    f.Confidence,
			PostHoc:       f.PostHoc,
			PostHocReason: f.PostHocReason,
			DocHash:       f.DocHash,
		})
	}
	return out
}

// forecastsOnly strips the storage wrapper so the lint sees exactly the parsed
// shape it is written against.
func forecastsOnly(fs []storedForecast) []wsingest.Forecast {
	out := make([]wsingest.Forecast, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Forecast)
	}
	return out
}

func nonNilStrs(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// phaseForecasts returns, per phase id of this task, the `## Forecast` blocks
// wsingest stored for it, in document order.
//
// One query for the whole task, called only AFTER the phase cursor is closed —
// the store runs on a single SQLite connection and a second query issued while
// that cursor is open deadlocks the handler (see the note at the call site).
//
// Errors degrade to an empty map, like phaseRunModels: a forecast is a decoration
// on a page that must still render, and it is the one field on the row that must
// never be able to take the Plans page down.
func (h *epicsReq) phaseForecasts(taskID int64) map[int64][]storedForecast {
	out := map[int64][]storedForecast{}
	rows, err := h.rq().Query(`
		SELECT f.phase_id, f.kind, f.written_at, f.areas_json, f.files_json,
		       f.size_band, f.duration_band, f.outcome, f.risks_json,
		       f.confidence, f.post_hoc, f.doc_hash, f.post_hoc_reason
		  FROM phase_forecasts f
		  JOIN epic_phases e ON e.id = f.phase_id
		 WHERE e.workspace_task_id = ?
		 ORDER BY f.phase_id, f.id`, taskID)
	if err != nil {
		log.Printf("warning: epics: phase forecasts unreadable (task %d): %v", taskID, err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var (
			phaseID                         int64
			s                               storedForecast
			areasJSON, filesJSON, risksJSON string
			confidence                      sql.NullFloat64
			postHoc                         int
		)
		if err := rows.Scan(&phaseID, &s.Kind, &s.WrittenAt, &areasJSON, &filesJSON,
			&s.SizeBand, &s.DurationBand, &s.Outcome, &risksJSON,
			&confidence, &postHoc, &s.DocHash, &s.PostHocReason); err != nil {
			log.Printf("warning: epics: phase forecast row (task %d): %v", taskID, err)
			return out
		}
		s.Areas, s.Files, s.Risks = decodeStrList(areasJSON), decodeStrList(filesJSON), decodeStrList(risksJSON)
		if confidence.Valid {
			v := confidence.Float64
			s.Confidence = &v
		}
		s.PostHoc = postHoc != 0
		out[phaseID] = append(out[phaseID], s)
	}
	if err := rows.Err(); err != nil {
		log.Printf("warning: epics: phase forecasts (task %d): %v", taskID, err)
	}
	return out
}

// phaseModelUseDTO is one model a phase run actually used, and how many
// assistant turns it carried. The count is what makes the list readable: "42
// turns on opus 5.5, 3 on opus 4.1" says the run was nearly finished when the
// safeguard hit, which "two models" does not.
type phaseModelUseDTO struct {
	Model string `json:"model"`
	Turns int    `json:"turns"`
}

// phaseRunModels returns, per phase id of this task, the models its run session
// used in FIRST-APPEARANCE order.
//
// Chronological rather than heaviest-first on purpose: the last element is "what
// this run finished on", which is the number the chip shows, and a
// frequency-ordered list would put it anywhere. Errors degrade to an empty map —
// this is a decoration on a page that must still render.
func (h *epicsReq) phaseRunModels(taskID int64) map[int64][]phaseModelUseDTO {
	out := map[int64][]phaseModelUseDTO{}
	rows, err := h.rq().Query(`
		SELECT e.id, tr.model, COUNT(*) AS turns, MIN(tr.seq) AS first_seq
		  FROM epic_phases e
		  JOIN sessions se ON se.session_uuid = e.run_session_uuid
		  JOIN turns tr ON tr.session_id = se.id
		 WHERE e.workspace_task_id = ?
		   AND tr.role = 'assistant' AND tr.model IS NOT NULL AND tr.model <> ''
		 GROUP BY e.id, tr.model
		 ORDER BY e.id, first_seq`, taskID)
	if err != nil {
		log.Printf("warning: epics: phase run models unreadable (task %d): %v", taskID, err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var (
			phaseID  int64
			model    string
			turns    int
			firstSeq int64
		)
		if err := rows.Scan(&phaseID, &model, &turns, &firstSeq); err != nil {
			log.Printf("warning: epics: phase run model row unreadable (task %d): %v", taskID, err)
			return out
		}
		out[phaseID] = append(out[phaseID], phaseModelUseDTO{Model: model, Turns: turns})
	}
	return out
}

// fellBack reports whether a run ENDED on a weaker model than it started on.
//
// Not len(use) > 1: `claude-opus-5-5` and `claude-opus-5-5[1m]` are two rows for
// one model (the bracket is a context-window marker, not a model), and a rename
// or a date suffix would likewise light a chip that claims something untrue.
func fellBack(use []phaseModelUseDTO) bool {
	if len(use) < 2 {
		return false
	}
	// The direction rule lives in modelid.IsFallback, not here: the session row
	// renders the same claim off the same two ids, and two copies of "is this
	// weaker" is how one surface starts calling an escalation a fallback.
	return modelid.IsFallback(use[0].Model, use[len(use)-1].Model)
}

// decodeIntList parses a JSON array of ints; [] on empty/garbage.
func decodeIntList(s string) []int {
	out := []int{}
	if strings.TrimSpace(s) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(s), &out); err != nil || out == nil {
		return []int{}
	}
	return out
}

// decodeStrList parses a JSON array of strings; [] on empty/garbage (the same
// posture decodeIntList takes for depends_on).
func decodeStrList(s string) []string {
	out := []string{}
	if strings.TrimSpace(s) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(s), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

// relToPlan returns doc's path relative to planDir, or the basename when it is
// not under planDir (best-effort — the doc endpoints re-confine anyway).
func relToPlan(planDir, doc string) string {
	if planDir == "" {
		return filepath.Base(doc)
	}
	if rel, err := filepath.Rel(planDir, doc); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return filepath.Base(doc)
}

// ── plan-doc editor: GET/PUT/PATCH /api/epics/{taskId}/docs?path= ───────────

// planDocMaxBytes caps a plan doc write (generous — plans are prose).
const planDocMaxBytes = 1 << 20 // 1 MiB

// resolvePlanDoc confines ?path= to the task's plan/ dir and returns the
// absolute file path. The plan dir comes from task_artifacts (kind='plan');
// the path check itself is planfiles.Resolve (absolute → ErrAbsolute, a ".."
// segment or a symlink escape → ErrEscape, a type outside planfiles.Readable →
// ErrKind). A missing file whose parent lies inside the plan dir still resolves
// (nil error) — readers see fs.ErrNotExist from their own read, writers create
// it; a missing parent is fs.ErrNotExist.
//
// Writers go through resolvePlanDocForWrite, which keeps the markdown-only rule.
var errPathEscape = errors.New("path escapes the plan directory")

func (h *Handler) resolvePlanDoc(taskID int64, rel string) (string, error) {
	var planDir string
	err := h.DB.QueryRow(
		`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`, taskID).Scan(&planDir)
	if errors.Is(err, sql.ErrNoRows) {
		return "", sql.ErrNoRows
	}
	if err != nil {
		return "", err
	}
	// A plan indexed before the scanner refused linked dirs is still in the DB.
	if err := planhome.CheckPlanDir(planDir); err != nil {
		return "", err
	}
	path, err := planfiles.Resolve(planDir, rel)
	if err != nil && path != "" && errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	return path, err
}

// resolvePlanDocForWrite is resolvePlanDoc for the PUT/PATCH callers: only
// markdown plan docs are editable, and any refusal (including a missing parent
// dir) answers as errPathEscape — the write paths' behaviour is unchanged.
func (h *Handler) resolvePlanDocForWrite(taskID int64, rel string) (string, error) {
	// The write paths keep their historical normalisation: a leading "/" is
	// stripped and ".." is clamped at the plan root before confinement (reads
	// refuse both instead).
	rel = strings.TrimPrefix(filepath.Clean("/"+rel), "/")
	path, err := h.resolvePlanDoc(taskID, rel)
	if errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err != nil {
		if isPlanPathRefusal(err) || errors.Is(err, fs.ErrNotExist) {
			return "", errPathEscape
		}
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(path), ".md") {
		return "", errPathEscape // only markdown plan docs are editable
	}
	return path, nil
}

// isPlanPathRefusal reports a planfiles.Resolve refusal of the path itself.
func isPlanPathRefusal(err error) bool {
	return errors.Is(err, planfiles.ErrAbsolute) || errors.Is(err, planfiles.ErrEscape) || errors.Is(err, planfiles.ErrKind)
}

// planDocResponse is the GET/PUT body: the content + its relative path.
type planDocResponse struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	// Origin names where a specs/ plan's document was read from with plan
	// branch mode on (planstate.PhaseDoc): worktree | branch | overlay | main.
	// Absent otherwise.
	Origin string `json:"origin,omitempty"`
	// Backup is the on-disk backup path a PUT/PATCH wrote (absent on GET).
	Backup string `json:"backup,omitempty"`
	// DeferredLines are the 0-based lines of Content whose tick is not in the
	// document yet: it waits for the run's review and verification to end
	// (deferred_ticks.go). Absent when nothing waits.
	DeferredLines []int `json:"deferredLines,omitempty"`
}

// getPlanDoc — GET /api/epics/{taskId}/docs?path=. Read a plan doc.
func (h *Handler) getPlanDoc(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if strings.TrimSpace(rel) == "" {
		writeClientErr(w, http.StatusBadRequest, "path query param required")
		return
	}
	path, err := h.resolvePlanDoc(taskID, rel)
	if err != nil {
		writePlanDocErr(w, err)
		return
	}
	if content, origin, ok, err := h.planDocSource(r.Context(), taskID, path); ok {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			writeClientErr(w, http.StatusNotFound, "doc not found")
		case err != nil:
			writeErr(w, err)
		default:
			text, waiting := h.withDeferredTicks(taskID, path, rel, string(content))
			writeJSON(w, planDocResponse{Path: rel, Content: text, Origin: origin, DeferredLines: waiting}, nil)
		}
		return
	}
	writePlanDocBody(w, path, rel)
}

// putPlanDoc — PUT /api/epics/{taskId}/docs?path= {content}. Overwrite a plan
// doc after taking a timestamped backup next to it. requireLocalOrigin.
func (h *Handler) putPlanDoc(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if strings.TrimSpace(rel) == "" {
		writeClientErr(w, http.StatusBadRequest, "path query param required")
		return
	}
	var reqBody struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, planDocMaxBytes+4096)).Decode(&reqBody); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(reqBody.Content) > planDocMaxBytes {
		writeClientErr(w, http.StatusRequestEntityTooLarge, "doc too large")
		return
	}
	path, err := h.resolvePlanDocForWrite(taskID, rel)
	if err != nil {
		writePlanDocErr(w, err)
		return
	}
	// A specs/ plan's doc goes where its state says (plan_record.go): a merged
	// plan's to its overlay, a plan under review's to its plan branch.
	route, err := h.routePlanDocWrite(r.Context(), taskID, path, planstate.WriterEdit)
	switch {
	case errors.Is(err, planstate.ErrTrackedReadonly):
		writeTrackedReadonly(w, route)
		return
	case err != nil:
		writeErr(w, err)
		return
	case route.routed:
		if err := h.writeRouted(r.Context(), route, []byte(reqBody.Content),
			fmt.Sprintf("docs(specs): edit %s of plan %s", route.rel, route.planID)); err != nil {
			writeErr(w, err)
			return
		}
		publishPlanUpdated(taskID)
		writeJSON(w, planDocResponse{Path: rel, Content: reqBody.Content, Origin: originOf(route)}, nil)
		return
	}
	backup, err := writePlanDocFile(path, reqBody.Content)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, planDocResponse{Path: rel, Content: reqBody.Content, Backup: backup}, nil)
}

// checkboxLineRe matches an acceptance checkbox line and captures its state.
var checkboxLineRe = regexp.MustCompile(`^(\s*[-*]\s+\[)( |x|X)(\]\s.*)$`)

// patchPlanDoc — PATCH /api/epics/{taskId}/docs?path= with one of two bodies,
// both addressing a checkbox by 0-based line index:
//
//   - {line, done}  flip it (the exact `- [ ]`↔`- [x]` line);
//   - {line, class} mark it `[LAND]` or `[MANUAL]` (phase-run outcomes plan,
//     phase 3, D3 — the Criteria tab's lint button): `- [ ] push` becomes
//     `- [ ] [LAND] push`. class "" removes the marker — the undo of a mark,
//     and the operator's way back from a run's automatic [LAND] (D-4). The
//     class is case-insensitive on the wire; 400 for any other class, 422 when
//     the line is not a criterion outside a fence.
//
// Takes a backup first; the next wsingest rescan folds the new counts into the
// rollup. A tick that closes the doc's last open criterion also hands the phase
// to the plan branch review (planReviewOnTick), as a run's `done` stamp does.
// requireLocalOrigin.
func (h *Handler) patchPlanDoc(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if strings.TrimSpace(rel) == "" {
		writeClientErr(w, http.StatusBadRequest, "path query param required")
		return
	}
	var reqBody struct {
		Line  *int    `json:"line"`
		Done  *bool   `json:"done"`
		Class *string `json:"class"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&reqBody); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if reqBody.Line == nil || (reqBody.Done == nil) == (reqBody.Class == nil) {
		writeClientErr(w, http.StatusBadRequest, "line and exactly one of done or class are required")
		return
	}
	if reqBody.Class != nil {
		class := strings.ToUpper(strings.TrimSpace(*reqBody.Class))
		if class != wsingest.ClassLand && class != wsingest.ClassManual && class != "" {
			writeClientErr(w, http.StatusBadRequest, `class must be "LAND", "MANUAL" or "" (remove the marker)`)
			return
		}
		h.markPlanDocCriterion(w, taskID, rel, *reqBody.Line, class)
		return
	}
	line := *reqBody.Line
	resp, err := h.flipPlanDocCheckbox(taskID, rel, *reqBody.Done, func(lines []string) (int, error) {
		if line < 0 || line >= len(lines) {
			return 0, &planDocRefusal{status: http.StatusBadRequest, msg: "line index out of range"}
		}
		return line, nil
	})
	if err != nil {
		writePlanDocEditErr(w, err)
		return
	}
	writeJSON(w, resp, nil)
}

// planDocRefusal is a client-facing refusal from a shared doc-edit core, with
// the status and message the HTTP surface answers it with.
type planDocRefusal struct {
	status int
	msg    string
	// code, when set, is the refusal's wire code (a 409 with {error, code}).
	code string
}

func (e *planDocRefusal) Error() string { return e.msg }

// writePlanDocEditErr renders an error from flipPlanDocCheckbox: a
// planDocRefusal as its own status, anything else through writePlanDocErr
// (confinement → 400, no plan dir → 404, the rest → 500).
func writePlanDocEditErr(w http.ResponseWriter, err error) {
	var ref *planDocRefusal
	if errors.As(err, &ref) {
		if ref.code != "" {
			writeJSONStatus(w, ref.status, map[string]any{"error": ref.msg, "code": ref.code})
			return
		}
		writeClientErr(w, ref.status, ref.msg)
		return
	}
	writePlanDocErr(w, err)
}

// flipPlanDocCheckbox is THE checkbox flip — PATCH /api/epics/{taskId}/docs
// {line, done} and the link's POST /api/link/plan/tick both go through it, so
// the terminal and the Criteria tab cannot write a tick differently.
//
// locate picks the 0-based line to flip from the doc's lines as read HERE (one
// read, so the address and the write see the same bytes); it returns a
// planDocRefusal for an address that does not exist. The line must still be a
// `- [ ]`/`- [x]` checkbox (400 otherwise). Takes a backup first; a tick that
// closes the doc's last open criterion hands the phase to the plan branch
// review (planReviewOnTick). A flip made while a finished run's review and
// verification hold the doc waits for them (deferred_ticks.go).
func (h *Handler) flipPlanDocCheckbox(taskID int64, rel string, done bool, locate func(lines []string) (int, error)) (planDocResponse, error) {
	path, err := h.resolvePlanDocForWrite(taskID, rel)
	if err != nil {
		return planDocResponse{}, err
	}
	route, err := h.routePlanDocWrite(context.Background(), taskID, path, planstate.WriterEdit)
	if errors.Is(err, planstate.ErrTrackedReadonly) {
		if route.settling {
			return h.deferTick(taskID, path, rel, done, locate)
		}
		return planDocResponse{}, &planDocRefusal{status: http.StatusConflict, code: codePlanTrackedReadonly,
			msg: trackedReadonlyMsg(route, "tick")}
	}
	if err != nil {
		return planDocResponse{}, err
	}
	var raw []byte
	if route.routed {
		raw, err = h.readRouted(route)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		if os.IsNotExist(err) {
			return planDocResponse{}, &planDocRefusal{status: http.StatusNotFound, msg: "doc not found"}
		}
		return planDocResponse{}, err
	}
	// Split preserving the trailing-newline shape: strings.Split keeps a final
	// "" for a trailing \n, which Join restores exactly.
	lines := strings.Split(string(raw), "\n")
	i, err := locate(lines)
	if err != nil {
		return planDocResponse{}, err
	}
	m := checkboxLineRe.FindStringSubmatch(lines[i])
	if m == nil {
		return planDocResponse{}, &planDocRefusal{status: http.StatusBadRequest, msg: "line is not a checkbox"}
	}
	text, nth, _ := criterionKey(lines, i)
	lines[i] = setCheckbox(lines[i], done)
	content := strings.Join(lines, "\n")

	if route.routed {
		if err := h.writeRouted(context.Background(), route, []byte(content),
			fmt.Sprintf("docs(specs): tick %s of plan %s", route.rel, route.planID)); err != nil {
			return planDocResponse{}, err
		}
		// This write is the criterion's last word: a tick still waiting for it
		// must not land over it.
		if err := h.forgetDeferredTick(taskID, rel, text, nth); err != nil {
			return planDocResponse{}, err
		}
		publishPlanUpdated(taskID)
		return planDocResponse{Path: rel, Content: content, Origin: originOf(route)}, nil
	}
	backup, err := writePlanDocFile(path, content)
	if err != nil {
		return planDocResponse{}, err
	}
	// Only a tick that flipped an open line can close the doc's last criterion;
	// an untick or a re-tick of a ticked line closes nothing.
	if done && m[2] == " " {
		h.planReviewOnTick(taskID, path, content)
	}
	return planDocResponse{Path: rel, Content: content, Backup: backup}, nil
}

// planReviewOnTick tells h.PlanReview that a Criteria-tab tick left the doc at
// path (content: the doc as just written) with no open criterion — [LAND] and
// [MANUAL] ones count as open until ticked. A doc that is no phase of the task
// (the README, spec.md) triggers nothing. Best effort: the tick is already on
// disk, and the stamp or the next tick asks again.
func (h *Handler) planReviewOnTick(taskID int64, path, content string) {
	if h.PlanReview == nil || !phasediag.CriteriaMet(wsingest.CountCheckboxes(content)) {
		return
	}
	phaseID, docPath, ok := h.phaseOfDoc(taskID, path)
	if !ok {
		return
	}
	h.PlanReview.MaybePlanReview(phaseID, docPath)
}

// phaseOfDoc finds the task's epic_phases row whose doc is path and returns its
// id and its stored doc_path (the path a run's stamp hands the plan review).
// resolvePlanDoc resolves the plan dir through its symlinks while wsingest
// stores doc_path as scanned, so a row matches on either spelling.
func (h *Handler) phaseOfDoc(taskID int64, path string) (int64, string, bool) {
	rows, err := h.DB.Query(`SELECT id, COALESCE(doc_path, '') FROM epic_phases WHERE workspace_task_id = ?`, taskID)
	if err != nil {
		log.Printf("warning: api: plan review on tick task=%d: phases unreadable: %v", taskID, err)
		return 0, "", false
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id  int64
			doc string
		)
		if err := rows.Scan(&id, &doc); err != nil {
			log.Printf("warning: api: plan review on tick task=%d: %v", taskID, err)
			return 0, "", false
		}
		if doc == "" {
			continue
		}
		if doc == path {
			return id, doc, true
		}
		if real, err := filepath.EvalSymlinks(doc); err == nil && real == path {
			return id, doc, true
		}
	}
	return 0, "", false
}

// markPlanDocCriterion is patchPlanDoc's {line, class} arm: class is already
// validated and upper-cased. The doc write itself is wsingest.MarkCriterionClass
// (atomic, fence-aware, idempotent — the same walker that counts the classes);
// the backup holds the bytes read before it and is written only when the doc
// actually changed.
func (h *Handler) markPlanDocCriterion(w http.ResponseWriter, taskID int64, rel string, line int, class string) {
	path, err := h.resolvePlanDocForWrite(taskID, rel)
	if err != nil {
		writePlanDocErr(w, err)
		return
	}
	route, err := h.routePlanDocWrite(context.Background(), taskID, path, planstate.WriterEdit)
	switch {
	case errors.Is(err, planstate.ErrTrackedReadonly):
		writeTrackedReadonly(w, route)
		return
	case err != nil:
		writeErr(w, err)
		return
	case route.routed:
		h.markRoutedCriterion(w, taskID, rel, route, line, class)
		return
	}
	before, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			writeClientErr(w, http.StatusNotFound, "doc not found")
			return
		}
		writeErr(w, err)
		return
	}
	if line < 0 {
		writeClientErr(w, http.StatusUnprocessableEntity, "line is not an acceptance criterion")
		return
	}
	switch err := wsingest.MarkCriterionClass(path, line+1, class); {
	case errors.Is(err, wsingest.ErrNoCriterionAtLine):
		writeClientErr(w, http.StatusUnprocessableEntity, "line is not an acceptance criterion (a checkbox outside a code fence)")
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	after, err := os.ReadFile(path)
	if err != nil {
		writeErr(w, err)
		return
	}
	backup := ""
	if string(after) != string(before) {
		if backup, err = backupPlanDoc(path, before); err != nil {
			writeErr(w, err)
			return
		}
	}
	writeJSON(w, planDocResponse{Path: rel, Content: string(after), Backup: backup}, nil)
}

// markRoutedCriterion is markPlanDocCriterion for a doc routed by its plan's
// state (plan_record.go): the marker is set on the content the route starts
// from and written where it goes.
func (h *Handler) markRoutedCriterion(w http.ResponseWriter, taskID int64, rel string, route planDocWrite, line int, class string) {
	before, err := h.readRouted(route)
	if err != nil {
		if os.IsNotExist(err) {
			writeClientErr(w, http.StatusNotFound, "doc not found")
			return
		}
		writeErr(w, err)
		return
	}
	if line < 0 {
		writeClientErr(w, http.StatusUnprocessableEntity, "line is not an acceptance criterion")
		return
	}
	after, changed, err := wsingest.MarkCriterionClassText(string(before), line+1, class)
	switch {
	case errors.Is(err, wsingest.ErrNoCriterionAtLine):
		writeClientErr(w, http.StatusUnprocessableEntity, "line is not an acceptance criterion (a checkbox outside a code fence)")
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	if changed {
		if err := h.writeRouted(context.Background(), route, []byte(after),
			fmt.Sprintf("docs(specs): mark %s of plan %s", route.rel, route.planID)); err != nil {
			writeErr(w, err)
			return
		}
		publishPlanUpdated(taskID)
	}
	writeJSON(w, planDocResponse{Path: rel, Content: after, Origin: originOf(route)}, nil)
}

// writePlanDocFile backs up the current file (when it exists) next to it under
// a `.backups/<ts>/` dir, then writes content. Returns the backup path ("" when
// the file did not exist yet). The backup dir is inside plan/, so it stays
// under the same confinement root and travels with the workspace git repo.
//
// The doc and its backup are opened through os.Root on the doc's dir: a symlink
// the repository planted at either (README.md, .backups) and pointing out of
// that dir fails the write instead of being followed.
func writePlanDocFile(path, content string) (string, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	defer root.Close()
	name := filepath.Base(path)
	backup := ""
	cur, err := root.ReadFile(name)
	switch {
	case err == nil:
		if backup, err = backupPlanDocIn(root, path, cur); err != nil {
			return "", err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return "", err
	}
	if err := root.WriteFile(name, []byte(content), 0o644); err != nil {
		return "", err
	}
	return backup, nil
}

// backupPlanDoc writes cur — the doc's content before a write — to
// `.backups/<ts>/<name>` beside the doc and returns that path.
func backupPlanDoc(path string, cur []byte) (string, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	defer root.Close()
	return backupPlanDocIn(root, path, cur)
}

// backupPlanDocIn is backupPlanDoc with the doc's dir already open as root.
func backupPlanDocIn(root *os.Root, path string, cur []byte) (string, error) {
	ts := time.Now().UTC().Format("2006-01-02T15-04-05Z")
	bdir := filepath.Join(".backups", ts)
	if err := root.MkdirAll(bdir, 0o755); err != nil {
		return "", err
	}
	rel := filepath.Join(bdir, filepath.Base(path))
	if err := root.WriteFile(rel, cur, 0o644); err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), rel), nil
}

// parseTaskIDParam parses {taskId}; writes a 400 and returns ok=false on failure.
func parseTaskIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("taskId"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid task id")
		return 0, false
	}
	return id, true
}

// writePlanDocErr maps confinement/lookup errors to the right status.
func writePlanDocErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errPathEscape), errors.Is(err, planfiles.ErrAbsolute), errors.Is(err, planfiles.ErrEscape),
		errors.Is(err, planhome.ErrLinkedPlan):
		writeClientErr(w, http.StatusBadRequest, "invalid path")
	case errors.Is(err, planfiles.ErrKind):
		writeClientErr(w, http.StatusUnsupportedMediaType, "unsupported file type")
	case errors.Is(err, fs.ErrNotExist):
		writeClientErr(w, http.StatusNotFound, "doc not found")
	case errors.Is(err, sql.ErrNoRows):
		writeClientErr(w, http.StatusNotFound, "no plan directory for this task")
	default:
		writeErr(w, err)
	}
}

// runEventsOrEmpty keeps runEvents a JSON array: a run with no timeline encodes
// as [] not null, because the Plans page filters over it unconditionally.
func runEventsOrEmpty(evs []runcore.RunEvent) []runcore.RunEvent {
	if evs == nil {
		return []runcore.RunEvent{}
	}
	return evs
}

// attachDecisionHolds sets each phase's DecisionHold from ONE read of the plan's
// decisions, judged by the same phasegate call the phase-run start gate makes.
// Best-effort: a failed read leaves every hold null (the start gate still refuses).
func (h *epicsReq) attachDecisionHolds(taskID int64, phases []epicPhaseDTO, deps map[int64][]string) {
	declared := false
	for _, d := range deps {
		if len(d) > 0 {
			declared = true
			break
		}
	}
	if !declared {
		return
	}
	ds, err := store.ListTaskDecisions(h.rq(), taskID)
	if err != nil {
		log.Printf("warn: api: decisions for task %d: %v", taskID, err)
		return
	}
	judged := make([]phasegate.Decision, 0, len(ds))
	byID := make(map[string]store.Decision, len(ds))
	for _, d := range ds {
		judged = append(judged, phasegate.Decision{ID: d.DecisionID, Question: d.Question, Cost: d.Cost, Status: d.Status})
		byID[d.DecisionID] = d
	}
	slug := ""
	slugRead := false
	for i := range phases {
		hold := phaserun.HoldFor(deps[phases[i].ID], judged)
		if hold == nil {
			continue
		}
		if !slugRead { // one read, and only for a plan that has a hold at all
			slugRead = true
			_ = h.rq().QueryRow(`SELECT COALESCE(p.slug, '') FROM tasks t LEFT JOIN projects p ON p.id = t.project_id
				WHERE t.id = ?`, taskID).Scan(&slug)
		}
		dto := &decisionHoldDTO{Detail: hold.Detail, Decisions: []decisionHoldRefDTO{}}
		for _, id := range hold.Decisions {
			d := byID[id]
			ref := decisionHoldRefDTO{DecisionID: id, Question: d.Question, Seq: d.Seq, PlanningSessionID: d.PlanningSessionID}
			if d.PlanningSessionID != nil {
				ref.PlanningTurn = phasegate.PlanningTurnLink(slug, *d.PlanningSessionID, d.Seq)
			}
			dto.Decisions = append(dto.Decisions, ref)
		}
		phases[i].DecisionHold = dto
	}
}
