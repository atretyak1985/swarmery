package phaserun

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Agent-declared stops (verify-not-trust phase 10, D4/D28). The executor's prompt
// carries the phase guard's `stop_if` list (prompt.go, stopNote); when one of
// them fires, the executor stops instead of working around it: it writes a
// `kind: stop` block with two options and ends `PHASE BLOCKED: <trigger>`.
//
// A run that settles blocked with such a block becomes a source='stop'
// phase_decisions row — the same row, the same needs-you `phase_decision` item and
// the same answer endpoint as the guard decision of phase 4 (guard_decision.go).
// The agent's block rides in the row's guard_json under the `stop` key, beside the
// run's guard check, so no column was added. Answering it appends
//
//	- **D-n** (stop: <trigger>) — <reason> → <option id | other: text>
//
// to the phase doc's `## Decisions`, adds an `allow:` list to the guard block for
// a protected-path stop answered allow-add-to-scope, and so changes the blocked
// fingerprint (blocked.go). The next run of the phase continues on its own branch
// (the stop's partial work survives) and its prompt carries `Decision D-n: …`.

// StopPayload is an agent-declared stop as stored on its decision.
type StopPayload struct {
	Trigger string               `json:"trigger"`
	Reason  string               `json:"reason"`
	Options []mdfence.StopOption `json:"options"`
	// Paths are the files a protected-path stop is about: the agent's `paths:`
	// that survived vetStopPaths (literal, under a protected glob). What was
	// dropped is flagged stop_paths_rejected.
	Paths []string `json:"paths,omitempty"`
	// Flags are the block's lints (mdfence.LintStop*), shown to the operator.
	Flags []string `json:"flags,omitempty"`
	// Needs are what an access-error stop says the operator has to do (the
	// block's vetted `needs:`), each with whether — and how — it was done
	// (access_needs.go). Marking the last one answers the decision
	// access-restored.
	Needs []AccessNeed `json:"needs,omitempty"`
	// Criteria are what a criterion-impossible stop is about, as the phase doc
	// writes them (vetStopCriteria): the agent's `criteria:` that named an open,
	// unclassed criterion of the doc when the stop was raised — or, when none
	// did, every open executable criterion of the doc then. They are what a
	// hand-over marks [MANUAL] and a split-off moves into a new phase.
	Criteria []string `json:"criteria,omitempty"`
	// NoCommit: the stopped run made no commit on its branch. A split-off that
	// leaves the phase a shell ([MANUAL]/[LAND] only) then hands the follow-up
	// its [LAND] and the phase's own dependencies (planSplitOff).
	NoCommit bool `json:"no_commit,omitempty"`
	// NoSplitOff: the stop names a guard precondition and the phase already has
	// an open follow-up, so split-off is not offered (splitOffCannotHelp).
	NoSplitOff bool `json:"no_split_off,omitempty"`
}

// offersPlanAnswers reports whether the stop takes the daemon's hand-over and
// split-off answers: a criterion-impossible stop with criteria to act on.
func (p *StopPayload) offersPlanAnswers() bool {
	return p != nil && p.Trigger == mdfence.StopTriggerCriterionImpossible && len(p.Criteria) > 0
}

// AccessNeed is one `needs:` entry of an access-error stop as stored on its
// decision: the agent's vetted entry plus its done state. Command is text the
// operator runs themself — the daemon never executes it.
type AccessNeed struct {
	Kind    string `json:"kind"` // mdfence.StopNeedLogin | StopNeedOperatorCheck | StopNeedExternal
	Label   string `json:"label"`
	Command string `json:"command,omitempty"`
	Ref     string `json:"ref,omitempty"`
	// DoneAt is when the need was marked done (RFC3339); "" while it is open.
	DoneAt string `json:"doneAt,omitempty"`
	// DoneBy is who closed it: NeedDoneByOperator or NeedDoneByProvider.
	DoneBy string `json:"doneBy,omitempty"`
	// Note is what the operator saw — required for an operator-check.
	Note string `json:"note,omitempty"`
}

// Done reports whether the need was marked done.
func (n AccessNeed) Done() bool { return n.DoneAt != "" }

// HasOption reports whether the stop offers option id.
func (p *StopPayload) HasOption(id string) bool {
	for _, o := range p.Options {
		if o.ID == id {
			return true
		}
	}
	return false
}

// OptionLabel is the label of option id; "" when the stop offers none.
func (p *StopPayload) OptionLabel(id string) string {
	for _, o := range p.Options {
		if o.ID == id {
			return o.Label
		}
	}
	return ""
}

// stopRecord is a stop decision's guard_json: the run's guard check, flattened,
// plus the agent's stop when the run declared one.
type stopRecord struct {
	GuardResult
	Stop *StopPayload `json:"stop,omitempty"`
	// operatorAllow are the operator's own allow entries for a stop that named
	// no releasable path (answerStopDecision); never stored.
	operatorAllow []string
}

func decodeStopRecord(guardJSON string) stopRecord {
	var r stopRecord
	_ = json.Unmarshal([]byte(guardJSON), &r)
	return r
}

// StopFromJSON returns the agent-declared stop stored in a decision's guard_json,
// or nil when the decision carries none (a guard, review or interview decision).
func StopFromJSON(guardJSON string) *StopPayload {
	return decodeStopRecord(guardJSON).Stop
}

// StopOf is StopFromJSON for a loaded decision.
func StopOf(d store.Decision) *StopPayload { return StopFromJSON(d.GuardJSON) }

// stopQuestion is the decision's question: the agent's reason, or a sentence
// naming the trigger when the block gave none (flagged stop_reason_missing).
func stopQuestion(st *mdfence.Stop) string {
	if st.Reason != "" {
		return st.Reason
	}
	trigger := st.Trigger
	if trigger == "" {
		trigger = "no trigger"
	}
	return "The run stopped (" + trigger + ") without giving a reason."
}

// stopSource is the doc line's source tuple: `stop: <trigger>`, or plain `stop`
// for a block that named no trigger.
func stopSource(trigger string) string {
	if strings.TrimSpace(trigger) == "" {
		return "stop"
	}
	return "stop: " + trigger
}

// runEnd is how a run settled, as the stop stage reads it.
type runEnd struct {
	// State is the run_state the run was stamped with ("" when it never settled).
	State string
	// Detail is the reason it was stamped with (epic_phases.run_error): the
	// sentinel's reason, a safeguard refusal (runcore.RefusalDetail) or D1's
	// verdict.
	Detail string
	// Asked: D1 handed the run to the operator because it asked a question
	// (decide.D1Outcome.Asked) — a `partial` run that still waits on an answer.
	Asked bool
	// StartPoint is the commit the run's worktree started from ("" unknown).
	StartPoint string
}

// raisesStop reports whether the run ended waiting on the operator: blocked
// (by its own sentinel, a refusal or D1), or partial with a question D1 read
// as one.
func (e runEnd) raisesStop() bool {
	return e.State == "blocked" || (e.State == "partial" && e.Asked)
}

// stopStage turns a stopped run into its decision. Called from runAndHandle's
// defer right after the guard check, so a protected-path stop and the guard's
// own finding on the same run land on ONE open decision: the stop refreshes the
// row the guard check may just have raised, keeping the guard result beside it.
//
// Every stop is a decision (SC-4): the run's `kind: stop` block when it wrote a
// readable one; otherwise — a bare `PHASE BLOCKED:` line, a safeguard refusal, a
// D1 blocked verdict, a block that does not parse, or a `partial` run D1 read as
// asking the operator a question — a stop synthesizeStop builds, with the
// daemon's own answers only. Nothing happens for a run that ended any other way.
// A panic is logged and swallowed: the review, the verifier and the worktree
// removal after it still run.
func (s *Service) stopStage(phaseID int64, info phaseInfo, end runEnd, sessionUUID, worktreePath string, guard GuardResult) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("error: phaserun: phase=%d stop stage panicked: %v", phaseID, r)
		}
	}()
	if !end.raisesStop() || sessionUUID == "" {
		return
	}
	text := runcore.LastAssistantText(s.DB, sessionUUID)
	st, err := mdfence.ParseStop(text)
	switch {
	case isBudgetStop(end.Detail):
		// The daemon cut the run off, so whatever it was saying at that moment is
		// not why it stopped.
		st = budgetStop(end.Detail)
	case err != nil:
		log.Printf("warning: phaserun: phase=%d the run's stop block is unreadable, raising an unstructured stop: %v", phaseID, err)
		st = synthesizeStop(text, end.State, end.Detail)
		st.Reason = clipRunes(st.Reason+" (блок kind: stop не читається: "+flatten(err.Error())+")", maxSynthReason+maxSynthParseError)
	case st == nil:
		st = synthesizeStop(text, end.State, end.Detail)
	}
	noCommit := runMadeNoCommit(s.reviewGit(), worktreePath, end.StartPoint)
	s.raiseRunStopDecision(phaseID, info, st, guard, worktreeDirProbe(s.reviewGit(), worktreePath), noCommit)
}

// runMadeNoCommit reports whether the run's worktree HEAD is still its start
// point. Unknown (no git, worktree or start point, or git fails) reads false:
// a run is only taken for commit-less on evidence.
func runMadeNoCommit(git worktree.Git, wt, start string) bool {
	start = strings.TrimSpace(start)
	if git == nil || wt == "" || start == "" || strings.HasPrefix(start, "-") {
		return false
	}
	out, err := git.Run(wt, "rev-list", "--count", start+"..HEAD")
	return err == nil && strings.TrimSpace(out) == "0"
}

// Bounds of a synthesized stop's reason, in runes.
const (
	maxSynthReason     = 300
	maxSynthParseError = 200
)

// synthesizeStop is the stop of a run that stopped without a readable `kind:
// stop` block. lastText is the run's final assistant message, endState its
// run_state, reason the reason it was stamped with. The stop is
// criterion-impossible with no agent options and no criteria, so
// raiseStopDecision pins it to every open executable criterion of the doc and
// offers the daemon's hand-over and split-off — and `other`, which is always
// open, answers a question the run asked. Flagged stop_unstructured: the agent
// gave no options.
//
// Its reason is, in order: the sentinel's reason (the `PHASE BLOCKED:` line's
// first line); for a refused run, that the model refused, with the refusal's
// detail; else the start of the run's last message — the question it asked, or
// what it said before D1 read it as blocked; else the stamped reason; else a
// sentence naming the state. Every reason is one line of at most maxSynthReason
// runes: it becomes the decision's question, the doc's D-n line and the next
// run's prompt.
func synthesizeStop(lastText, endState, reason string) *mdfence.Stop {
	st := &mdfence.Stop{
		Trigger: mdfence.StopTriggerCriterionImpossible,
		Flags:   []string{mdfence.LintStopUnstructured},
	}
	if r, ok := runcore.BlockedReason(lastText); ok {
		st.Reason = flatten(firstLine(r))
	}
	if st.Reason == "" && runcore.IsRefusalDetail(reason) {
		st.Reason = "модель відмовилась продовжувати: " + flatten(reason)
	}
	if st.Reason == "" {
		st.Reason = flatten(lastText)
	}
	if st.Reason == "" {
		st.Reason = flatten(reason)
	}
	if st.Reason == "" {
		state := endState
		if state == "" {
			state = "stopped"
		}
		st.Reason = "Запуск зупинився (" + state + ") і не сказав чому."
	}
	st.Reason = clipRunes(st.Reason, maxSynthReason)
	return st
}

// clipRunes cuts s to at most n runes, marking a cut with an ellipsis.
func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// The guard's own choices, as a stop decision offers them. Their ids are what
// the daemon acts on (allow widens the guard), so their label and consequence
// are the daemon's, never the agent's: an agent cannot label its allow option
// "Leave the test alone".
var (
	stopGuardAllowOption = mdfence.StopOption{
		ID: GuardOptionAllow, Label: "Allow (add to scope)",
		Consequence: "the files listed join the guard's allow list and the next run builds on this run's branch",
	}
	stopGuardRejectOption = mdfence.StopOption{
		ID: GuardOptionReject, Label: "Reject",
		Consequence: "the guard stays as it is; no protected edit of this run is built on",
	}
)

// The daemon's own answers to a criterion-impossible stop. They rewrite the
// plan, so — like the guard's choices — their label and consequence are the
// daemon's: an agent cannot offer them (mdfence renames the ids) nor relabel
// them.
var (
	stopHandOverOption = mdfence.StopOption{
		ID: mdfence.StopOptionHandOver, Label: "Передати мені ці пункти",
		Consequence: "пункти стають [MANUAL]; фаза доливає решту без нового запуску",
	}
	stopSplitOffOption = mdfence.StopOption{
		ID: mdfence.StopOptionSplitOff, Label: "Винести в нову фазу",
		Consequence: "пункти переїжджають у нову фазу в кінці плану, що залежить від цієї",
	}
	// stopWaitOption replaces split-off when it cannot help (NoSplitOff).
	stopWaitOption = mdfence.StopOption{
		ID: "wait-precondition", Label: "Чекати на передумову",
		Consequence: "фаза лишається зупиненою, доки передумову не виконано; нова фаза не створюється",
	}
)

// stopOptions are the options stop st offers: the agent's, with the daemon's
// label and consequence on the reserved ids; then — for a criterion-impossible
// stop with criteria to act on — the daemon's hand-over and split-off; then —
// when the run's guard check flagged it — the guard's allow and reject choices
// the agent did not already offer. A stop never hides the guard's own question:
// an access-error stop on a run that edited a protected file still lets the
// operator reject that edit. Idempotent: the stored, merged list rebuilds to
// itself (StopOptionsOf).
func stopOptions(st *StopPayload, guard GuardResult) []mdfence.StopOption {
	plan := st.offersPlanAnswers()
	out := make([]mdfence.StopOption, 0, len(st.Options)+4)
	for _, o := range st.Options {
		switch {
		case o.ID == GuardOptionAllow:
			o = stopGuardAllowOption
		case o.ID == GuardOptionReject:
			o = stopGuardRejectOption
		case plan && o.ID == mdfence.StopOptionHandOver:
			o = stopHandOverOption
		case plan && o.ID == mdfence.StopOptionSplitOff:
			if st.NoSplitOff {
				continue
			}
			o = stopSplitOffOption
		}
		out = append(out, o)
	}
	add := func(opts ...mdfence.StopOption) {
		for _, o := range opts {
			if !slices.ContainsFunc(out, func(x mdfence.StopOption) bool { return x.ID == o.ID }) {
				out = append(out, o)
			}
		}
	}
	switch {
	case plan && st.NoSplitOff:
		add(stopHandOverOption, stopWaitOption)
	case plan:
		add(stopHandOverOption, stopSplitOffOption)
	}
	if guard.Actionable() {
		add(stopGuardAllowOption, stopGuardRejectOption)
	}
	return out
}

// StopOptionsOf are the options the stop decision stored as guardJSON offers,
// rebuilt from the stored record (stopOptions) so a row raised before the
// guard's choices were merged in still offers them; nil for a decision without
// a stop.
func StopOptionsOf(guardJSON string) []mdfence.StopOption {
	rec := decodeStopRecord(guardJSON)
	if rec.Stop == nil {
		return nil
	}
	return stopOptions(rec.Stop, rec.GuardResult)
}

// raiseStopDecision writes (or refreshes) the phase's open stop decision from an
// agent's block. isDir probes the run's worktree (worktreeDirProbe; nil skips
// it). Best-effort, like the guard decision.
func (s *Service) raiseStopDecision(phaseID int64, info phaseInfo, st *mdfence.Stop, guard GuardResult, isDir func(string) bool) {
	s.raiseRunStopDecision(phaseID, info, st, guard, isDir, false)
}

// raiseRunStopDecision is raiseStopDecision for a run whose commit-lessness is
// known (stopStage).
func (s *Service) raiseRunStopDecision(phaseID int64, info phaseInfo, st *mdfence.Stop, guard GuardResult, isDir func(string) bool, noCommit bool) {
	paths, rejected := vetAllowPaths(st.Paths, guard.ProtectedPaths, guard.Paths(), isDir)
	flags := append([]string(nil), st.Flags...)
	if _, guardRejected := guard.releasable(); guardRejected {
		rejected = true
	}
	if rejected && !slices.Contains(flags, mdfence.LintStopPathsRejected) {
		flags = append(flags, mdfence.LintStopPathsRejected)
	}
	payload := &StopPayload{
		Trigger: st.Trigger, Reason: st.Reason, Options: st.Options, Paths: paths, Flags: flags,
		Needs: s.carryNeeds(info.WorkspaceTaskID, phaseID, st.Needs),
	}
	if st.Trigger == mdfence.StopTriggerCriterionImpossible {
		// The run has handed its doc back (runAndHandle returns it before the
		// stop stage): the criteria are vetted against what the executor left.
		var unmatched bool
		payload.Criteria, unmatched = vetStopCriteria(st.Criteria, info.DocPath)
		if unmatched && !slices.Contains(payload.Flags, mdfence.LintStopCriteriaUnmatched) {
			payload.Flags = append(payload.Flags, mdfence.LintStopCriteriaUnmatched)
		}
		payload.NoCommit = noCommit
		payload.NoSplitOff = splitOffCannotHelpOnDisk(st.Reason, info.DocPath)
	}
	flags = payload.Flags
	payload.Options = stopOptions(payload, guard)
	rec := stopRecord{GuardResult: guard, Stop: payload}
	raw, err := json.Marshal(rec)
	if err != nil {
		log.Printf("error: phaserun: phase=%d stop decision not recorded: %v", phaseID, err)
		return
	}
	d, created, err := store.UpsertStopDecision(s.DB, info.WorkspaceTaskID, phaseID, stopQuestion(st),
		(&mdfence.Stop{Options: rec.Stop.Options}).OptionIDs(), string(raw), s.ts())
	if err != nil {
		log.Printf("error: phaserun: phase=%d stop decision not recorded: %v", phaseID, err)
		return
	}
	verb := "refreshed"
	if created {
		verb = "raised"
	}
	log.Printf("phaserun: phase=%d stop decision %s %s (%s, flags=%v): %s",
		phaseID, d.DecisionID, verb, st.Trigger, flags, d.Question)
	s.notify(info.WorkspaceTaskID)
}

// stopReleasable is what an allow-add-to-scope answer to rec's stop adds to the
// guard's `allow:` list, and whether vetting dropped anything (now, or when the
// row was raised). Every path passes vetAllowPaths, whatever its source: the
// guard check's own findings (file names and guard.log fields the run wrote),
// then — for a protected-path stop only — the agent's `paths:`, all re-vetted
// against the guard the run was checked with, so a stored row is never taken on
// trust. A stop that is not a protected-path stop releases only the guard
// check's findings, which are empty unless that check flagged the run.
func stopReleasable(rec stopRecord) (paths []string, rejected bool) {
	if rec.Stop == nil {
		return nil, false
	}
	if rec.Stop.Trigger != mdfence.StopTriggerProtectedPath {
		return rec.GuardResult.releasable()
	}
	paths, rejected = rec.GuardResult.releasable(rec.Stop.Paths...)
	return paths, rejected || slices.Contains(rec.Stop.Flags, mdfence.LintStopPathsRejected)
}

// stopAllowPaths is stopReleasable's paths.
func stopAllowPaths(rec stopRecord) []string {
	paths, _ := stopReleasable(rec)
	return paths
}

// StopAllowPaths is stopAllowPaths for a decision's stored guard_json: exactly
// the files an allow-add-to-scope answer would release, for the operator's card.
func StopAllowPaths(guardJSON string) []string {
	return stopAllowPaths(decodeStopRecord(guardJSON))
}

// answerStopDecision records the operator's answer to an agent-declared stop:
// one of the block's option ids, or `other` with the operator's own text (an empty
// option with a note is read as `other`). The doc is written before the row, as
// for a guard decision.
func answerStopDecision(db *sql.DB, d store.Decision, rec stopRecord, docPath string, ans GuardAnswer, now time.Time) (store.Decision, error) {
	st := rec.Stop
	// What the card offered: the stored options with the guard's own choices
	// merged in (a row raised before they were stored still offers them).
	offered := &StopPayload{Options: stopOptions(st, rec.GuardResult)}
	opt := strings.ToLower(strings.TrimSpace(ans.Option))
	note := flatten(ans.Note)
	if opt == "" && note != "" {
		opt = mdfence.StopOptionOther
	}
	var answer string
	switch {
	// The daemon's plan answers act on the doc themselves (handover.go,
	// splitoff.go) and write their own D-n line.
	case opt == mdfence.StopOptionHandOver && st.offersPlanAnswers():
		return answerHandOver(db, d, rec, docPath, note, now)
	case opt == mdfence.StopOptionSplitOff && st.offersPlanAnswers() && !st.NoSplitOff:
		return answerSplitOff(db, d, rec, docPath, note, now)
	case opt == mdfence.StopOptionOther:
		if note == "" {
			return store.Decision{}, fmt.Errorf("%w: %q needs the operator's text in note", ErrDecisionBadOption, mdfence.StopOptionOther)
		}
		answer = mdfence.StopOptionOther + ": " + note
	case offered.HasOption(opt) && mdfence.ValidOptionID(opt):
		// A row raised before ids were held to bare tokens may offer one that
		// would read back as another (stopAnswerOption); it is not answerable.
		answer = opt
		if note != "" {
			answer += " — " + note
		}
	default:
		want := append(append([]string(nil), (&mdfence.Stop{Options: offered.Options}).OptionIDs()...), mdfence.StopOptionOther)
		return store.Decision{}, fmt.Errorf("%w %q (want one of %s)", ErrDecisionBadOption, ans.Option, strings.Join(want, ", "))
	}

	if opt == GuardOptionAllow && len(stopAllowPaths(rec)) == 0 {
		// A stop that named nothing the allow could release: the operator names
		// what to open, or the allow opens nothing and the next run asks again.
		if len(ans.Paths) == 0 {
			return store.Decision{}, ErrAllowNeedsPaths
		}
		extra, err := operatorAllowPaths(docPath, ans.Paths)
		if err != nil {
			return store.Decision{}, err
		}
		rec.operatorAllow = extra
		answer += ": " + strings.Join(extra, ", ")
	}
	return writeStopAnswer(db, d, rec, docPath, opt, answer, now)
}

// writeStopAnswer records answer to the stop decision d — the operator's (opt is
// the chosen option id) or the daemon's access-restored one: the `D-n` line under
// the doc's `## Decisions` (and, for allow-add-to-scope, the guard's `allow:`
// list), written under the doc's own lock BEFORE the row is stamped decided, so a
// failed doc write leaves the decision open. The caller holds answerMu.
func writeStopAnswer(db *sql.DB, d store.Decision, rec stopRecord, docPath, opt, answer string, now time.Time) (store.Decision, error) {
	if err := rewriteDecisionDoc(db, phaseIDOf(d.PhaseID), docPath, func(body string) (string, error) {
		return stopAnswerDoc(body, d, rec, opt, answer)
	}); err != nil {
		return store.Decision{}, err
	}
	return decideStop(db, d, answer, now)
}

// stopAnswerDoc is the doc edit of an answer to stop decision d: the `D-n` line
// appended under `## Decisions` and, for allow-add-to-scope, the released paths
// added to the guard's `allow:` list. Pure; the caller holds the doc's lock.
func stopAnswerDoc(body string, d store.Decision, rec stopRecord, opt, answer string) (string, error) {
	doc := wsingest.AppendPhaseDecision(body,
		wsingest.FormatPhaseDecisionLine(d.Seq, stopSource(rec.Stop.Trigger), d.Question, answer))
	if opt == GuardOptionAllow {
		paths := stopAllowPaths(rec)
		if len(paths) == 0 {
			paths = rec.operatorAllow
		}
		if len(paths) > 0 {
			widened, perr := mdfence.AddGuardAllow(doc, paths)
			switch {
			case perr == nil:
				doc = widened
			case perr.Kind == mdfence.ErrAbsent:
				// No guard to widen: nothing protected the paths, so nothing to allow.
				log.Printf("warning: phaserun: decision %s allows %v but the phase doc has no guard block", d.DecisionID, paths)
			default:
				return "", fmt.Errorf("the guard block cannot take an allow list: %v", perr)
			}
		}
	}
	return doc, nil
}

// decideStop stamps stop decision d decided with answer, after its doc write,
// and returns the row as decided.
func decideStop(db *sql.DB, d store.Decision, answer string, now time.Time) (store.Decision, error) {
	ok, err := store.DecideDecision(db, d.ID, answer, now.UTC().Format(time.RFC3339))
	if err != nil {
		return store.Decision{}, err
	}
	if !ok {
		return store.Decision{}, ErrDecisionNotOpen
	}
	return store.GetDecision(db, d.ID)
}

// answerShown is a decided stop's answer as a run's prompt shows it: the stored
// answer, with the chosen option's label when it differs from the id.
func answerShown(d store.Decision) string {
	st := StopOf(d)
	if st == nil {
		return d.Answer
	}
	id := d.Answer
	if i := strings.Index(id, " — "); i >= 0 {
		id = id[:i]
	}
	if label := st.OptionLabel(id); label != "" && label != id {
		return d.Answer + " (" + label + ")"
	}
	return d.Answer
}

// decisionAsked names what a decided stop answered: the agent's trigger and
// reason, or the guard decision's question.
func decisionAsked(d store.Decision) string {
	if st := StopOf(d); st != nil {
		trigger := st.Trigger
		if trigger == "" {
			trigger = "no trigger"
		}
		return "answers your earlier stop (" + trigger + "): " + d.Question
	}
	return "answers: " + d.Question
}

// maxPromptDecisions bounds the answered stops a prompt repeats; the doc's
// `## Decisions` section still holds every one.
const maxPromptDecisions = 10

// runDecisions loads what DecisionsNote renders for one phase: the cheap
// decisions its doc depends on that nobody answered (cost cheap, not decided —
// the ones the decision hold lets through), and the decided stop decisions of
// this phase, newest maxPromptDecisions. Best-effort: a failed read is logged and
// renders nothing — the doc's `## Decisions` lines still reach the executor.
func (s *Service) runDecisions(phaseID, taskID int64) (recommended, answered []store.Decision) {
	var depsJSON string
	if err := s.DB.QueryRow(`SELECT decision_deps FROM epic_phases WHERE id = ?`, phaseID).Scan(&depsJSON); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("warning: phaserun: phase=%d decisions for the prompt unreadable: %v", phaseID, err)
		}
		return nil, nil
	}
	var deps []string
	_ = json.Unmarshal([]byte(depsJSON), &deps)
	want := make(map[string]bool, len(deps))
	for _, id := range deps {
		want[strings.ToUpper(strings.TrimSpace(id))] = true
	}
	ds, err := store.ListTaskDecisions(s.DB, taskID)
	if err != nil {
		log.Printf("warning: phaserun: phase=%d decisions for the prompt unreadable: %v", phaseID, err)
		return nil, nil
	}
	for _, d := range ds {
		switch {
		case want[strings.ToUpper(d.DecisionID)] && d.Cost == store.DecisionCostCheap && d.Status != store.DecisionDecided:
			recommended = append(recommended, d)
		case d.Source == store.DecisionSourceStop && d.Status == store.DecisionDecided && d.PhaseID != nil && *d.PhaseID == phaseID:
			answered = append(answered, d)
		}
	}
	if len(answered) > maxPromptDecisions {
		answered = answered[len(answered)-maxPromptDecisions:]
	}
	return recommended, answered
}

// decisionsNoteFor is the run prompt's DecisionsNote for one phase.
func (s *Service) decisionsNoteFor(phaseID, taskID int64) string {
	return DecisionsNote(s.runDecisions(phaseID, taskID))
}

// stopAnsweredSinceBlock reports whether the phase's last run ended blocked and
// the operator has answered one of its stop decisions since: the re-run then
// continues on the phase's own branch, like a returned run, so the partial work
// the stopped run committed is built on rather than refused as a dirty branch.
// What counts depends on what the run did to protected paths. A decision whose
// guard check flagged the run (it changed a protected file, or the hook refused
// it) counts only when answered allow-add-to-scope — a guard decision's
// `allow (add to scope)…` answer, or a stop's exact allow-add-to-scope option:
// any other answer, reject or an agent option or the operator's own words, left
// the protected edits that branch holds unaccepted, so the re-run must not build
// on them and the dirty-branch refusal stands. An agent-declared stop whose
// guard check found nothing counts with any answer.
func (s *Service) stopAnsweredSinceBlock(phaseID int64, info phaseInfo) bool {
	if info.RunState != "blocked" {
		return false
	}
	ended, err := time.Parse(time.RFC3339, info.RunEndedAt)
	if err != nil {
		return false
	}
	ds, err := store.ListTaskDecisions(s.DB, info.WorkspaceTaskID)
	if err != nil {
		return false
	}
	for _, d := range ds {
		if d.Source != store.DecisionSourceStop || d.Status != store.DecisionDecided || d.DecidedAt == nil ||
			d.PhaseID == nil || *d.PhaseID != phaseID || store.IsTDDDecision(d) || store.IsDocConflictDecision(d) {
			// A test-first or doc-conflict decision is not an answer to a blocked
			// run's stop.
			continue
		}
		if !answerContinuesBranch(d) {
			continue
		}
		if at, err := time.Parse(time.RFC3339, *d.DecidedAt); err == nil && !at.Before(ended) {
			return true
		}
	}
	return false
}

// answerContinuesBranch reports whether decided decision d's answer lets the
// re-run build on the stopped run's branch (stopAnsweredSinceBlock).
//
// The rule lives in phasediag.AnswerContinuesBranch so the diagnosis modal
// applies the same one: a guard check flagged only by refused attempts left
// nothing protected on the branch, and then any answer continues.
func answerContinuesBranch(d store.Decision) bool {
	return phasediag.AnswerContinuesBranch(d.GuardJSON, d.Answer)
}
