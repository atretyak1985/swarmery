package phaserun

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The guard decision (D25): a run that touched protected paths — changed them, or
// tried to and was refused by the hook — is not killed mid-run. It finishes, and
// then the operator is asked, through a source='stop' phase_decisions row the
// needs-you queue lists as kind phase_decision:
//
//	The run touched protected paths: <list>. Allow (add to scope) or reject?
//
// Allow appends the paths to the guard block's `allow:` list, so the next run may
// edit them; reject keeps the guard as it is. Either answer is recorded as a
// `- **D-n** (stop) — … → …` line under the phase doc's `## Decisions`, which also
// changes the blocked re-run fingerprint (blocked.go hashes the doc body).

// Guard decision options, in the order the operator sees them.
const (
	GuardOptionAllow  = "allow-add-to-scope"
	GuardOptionReject = "reject"
)

// GuardOptions are the option ids a guard decision offers.
var GuardOptions = []string{GuardOptionAllow, GuardOptionReject}

// guardQuestion is the decision's question for a flagged guard result. It names
// only the vetted paths (releasable) — exactly what allow would release; the
// raw names the run controls are counted, never echoed.
func guardQuestion(r GuardResult) string {
	paths, _ := r.releasable()
	raw := len(r.Paths())
	var list string
	switch {
	case len(paths) > 0:
		list = strings.Join(paths, ", ")
		if n := raw - len(paths); n > 0 {
			list += " (and " + plural(n, "path") + " that cannot be allowed — not a literal file under a protected glob; see the Review tab)"
		}
	case raw > 0:
		list = "(" + plural(raw, "path") + ", none of which can be allowed — not a literal file under a protected glob; see the Review tab)"
	default:
		// Only a refusal without a usable path (a "-" or a malformed guard.log
		// line) gets here: a .swarmery-only result raises no decision (Actionable).
		list = "(the guard refused " + plural(r.GuardBlocksTotal, "attempt") +
			" without naming a protected file — nothing an allow could release; see guard.log on the Review tab)"
	}
	return "The run touched protected paths: " + list + ". Allow (add to scope) or reject?"
}

// DecisionAllowPaths are exactly the files an allow-add-to-scope answer to the
// decision stored as guardJSON would add to the guard's `allow:` list — a guard
// decision's or an agent-declared stop's — and whether vetting dropped any
// candidate (the decision's stop_paths_rejected). For the operator's card.
func DecisionAllowPaths(guardJSON string) (paths []string, rejected bool) {
	rec := decodeStopRecord(guardJSON)
	if rec.Stop != nil {
		return stopReleasable(rec)
	}
	return rec.GuardResult.releasable()
}

// guardStage runs the guard check of a finished run and, when the run touched
// protected paths, raises the guard decision. Called from runAndHandle's defer
// BEFORE the review stage, whatever the run's end state — a run that ended
// PHASE DONE is exactly the one whose report must not be the only word. A panic
// is logged and read as "no result": the review, the verifier and the worktree
// removal after it still run.
func (s *Service) guardStage(phaseID int64, info phaseInfo, base string, worktreePath string) (res GuardResult) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("error: phaserun: phase=%d guard check panicked: %v", phaseID, r)
			res = GuardResult{}
		}
	}()
	if worktreePath == "" {
		return GuardResult{}
	}
	if strings.TrimSpace(base) == "" {
		base = s.runBaseFallback(info.RepoRoot, worktreePath)
	}
	res = GuardCheck(s.reviewGit(), GuardInput{DocPath: info.DocPath, LentDoc: info.LentDoc, Worktree: worktreePath, Base: base,
		DocRel: info.DocRel, OwnPaths: info.ownSpecPaths(), Default: s.defaultRef(info.RepoRoot)})
	if res.HasFindings() {
		log.Printf("warning: phaserun: phase=%d guard check: changed=%v blocks=%d docCopyMismatch=%v parseError=%v",
			phaseID, res.ProtectedChanged, res.GuardBlocksTotal, res.DocCopyMismatch, res.ParseError)
	}
	if res.Actionable() {
		s.raiseGuardDecision(phaseID, info, res)
	}
	return res
}

// runBaseFallback is the run's base when it recorded no start point: the
// merge-base of the worktree's HEAD and the repository's checked-out branch. ""
// when neither resolves — GuardCheck then reports the diff as not run.
func (s *Service) runBaseFallback(repoRoot, worktreePath string) string {
	branch := s.baseBranch(repoRoot)
	if branch == "" {
		return ""
	}
	out, err := s.reviewGit().Run(worktreePath, "merge-base", "HEAD", branch)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// defaultRef names the repository's default branch for the guard diff: the
// remote's own `origin/HEAD` (`origin/main`, …); without it origin/<checked-out
// branch> when that ref exists; without that the checked-out branch itself. ""
// when there is no Git seam or nothing resolves — GuardCheck then diffs from the
// run's base as before. No fetch: the refs are read as the repository holds them.
func (s *Service) defaultRef(repoRoot string) string {
	if s.Git == nil || repoRoot == "" {
		return ""
	}
	if out, err := s.Git.Run(repoRoot, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if ref := strings.TrimSpace(out); ref != "" {
			return ref
		}
	}
	branch := s.baseBranch(repoRoot)
	if branch == "" {
		return ""
	}
	if _, err := s.Git.Run(repoRoot, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch+"^{commit}"); err == nil {
		return "origin/" + branch
	}
	return branch
}

// raiseGuardDecision writes (or refreshes) the phase's open guard decision.
// Best-effort: a lost decision is logged, never turned into a run failure.
func (s *Service) raiseGuardDecision(phaseID int64, info phaseInfo, res GuardResult) {
	d, created, err := store.UpsertStopDecision(s.DB, info.WorkspaceTaskID, phaseID, guardQuestion(res),
		GuardOptions, guardJSON(res), s.ts())
	if err != nil {
		log.Printf("error: phaserun: phase=%d guard decision not recorded: %v", phaseID, err)
		return
	}
	verb := "refreshed"
	if created {
		verb = "raised"
	}
	log.Printf("phaserun: phase=%d guard decision %s %s: %s", phaseID, d.DecisionID, verb, d.Question)
	s.notify(info.WorkspaceTaskID)
}

// Guard decision answer errors, mapped to HTTP by the API.
var (
	// ErrDecisionNotFound: no such decision on this phase of this plan (404).
	ErrDecisionNotFound = errors.New("decision not found")
	// ErrDecisionNotOpen: the decision is not an undecided guard decision (409).
	ErrDecisionNotOpen = errors.New("decision is not an open guard decision")
	// ErrDecisionBadOption: the answer names no option the decision offers (400).
	ErrDecisionBadOption = errors.New("unknown option")
)

// answerMu serializes answers: two clicks racing on one decision must not both
// append their line to the doc before one of them loses the row update.
var answerMu sync.Mutex

// guardAnswerAllow is how an allow answer to a guard decision is recorded (the
// paths and a note may follow); stopAnsweredSinceBlock reads it back.
const guardAnswerAllow = "allow (add to scope)"

// GuardAnswer is the operator's answer to a guard decision.
type GuardAnswer struct {
	Option string
	// Note is optional free text, appended to the recorded answer.
	Note string
	// Paths are the operator's own `allow:` entries (globs allowed) for an
	// allow-add-to-scope on a decision that names no releasable path; each must
	// sit under one of the doc's protected globs (operatorAllowPaths).
	Paths []string
}

// ErrAllowNeedsPaths: allow-add-to-scope on a decision that named no path the
// allow could release, answered without the operator's own paths — the allow
// would open nothing and the next run would stop on the same question (400
// allow-needs-paths).
var ErrAllowNeedsPaths = errors.New("this decision names no path to open: allow-add-to-scope needs the paths (or globs) to add to the guard's allow list")

// operatorAllowPaths vets the operator's own allow entries against the phase
// doc's CURRENT guard: each is a repo-relative path or glob (no `..`, no leading
// `/`, nothing under .swarmery, nothing unprintable) and sits under one of the
// protected globs — the entry with every glob segment stood in for by a literal
// name must match one. An entry that fails is ErrDecisionBadOption naming it.
func operatorAllowPaths(docPath string, paths []string) ([]string, error) {
	body, err := os.ReadFile(docPath)
	if err != nil {
		return nil, err
	}
	g, perr := mdfence.ParseGuard(string(body))
	if perr != nil {
		return nil, fmt.Errorf("%w: the phase doc's guard cannot take an allow list: %v", ErrDecisionBadOption, perr)
	}
	var out []string
	seen := map[string]bool{}
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if !operatorAllowEntryOK(p) || !underProtectedGlob(g.ProtectedPaths, globSample(p)) {
			return nil, fmt.Errorf("%w: %q is not a repo path under one of the guard's protected globs (%s)",
				ErrDecisionBadOption, p, strings.Join(g.ProtectedPaths, ", "))
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, ErrAllowNeedsPaths
	}
	return out, nil
}

// operatorAllowEntryOK is mdfence.LiteralRepoPath's shape check with glob
// characters allowed: an operator may open a tree (`apps/client/src/app/**`).
func operatorAllowEntryOK(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "./") || len(p) > 512 {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	first := strings.SplitN(p, "/", 2)[0]
	if strings.EqualFold(first, ".swarmery") {
		return false
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// globSample stands a literal name in for every glob character of p, so
// "apps/client/src/app/**" reads as "apps/client/src/app/x" — a path the
// protected globs can be matched against.
func globSample(p string) string {
	return strings.NewReplacer("**", "x", "*", "x", "?", "x", "[", "x", "]", "x", "{", "x", "}", "x").Replace(p)
}

// AnswerGuardDecision records the operator's answer to a guard decision of phase
// phaseID: the `D-n` line under the phase doc's `## Decisions`, the guard block's
// `allow:` list on allow-add-to-scope, then the row stamped decided. The doc is
// written before the row: a doc write that fails leaves the decision open to be
// answered again, never a decided row the doc does not show. Returns the row as
// decided.
func AnswerGuardDecision(db *sql.DB, taskID, phaseID int64, decisionID string, ans GuardAnswer, now time.Time) (store.Decision, error) {
	answerMu.Lock()
	defer answerMu.Unlock()
	d, err := store.GetTaskDecision(db, taskID, decisionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (d.PhaseID == nil || *d.PhaseID != phaseID)) {
		return store.Decision{}, ErrDecisionNotFound
	}
	if err != nil {
		return store.Decision{}, err
	}
	if d.Source != store.DecisionSourceStop || d.Status != store.DecisionUndecided {
		return store.Decision{}, ErrDecisionNotOpen
	}
	// An agent-declared stop (stopdecision.go) offers the agent's own options and
	// free text; only a guard decision is allow/reject.
	rec := decodeStopRecord(d.GuardJSON)
	if rec.Stop == nil {
		ans.Option = strings.TrimSpace(ans.Option)
		if ans.Option != GuardOptionAllow && ans.Option != GuardOptionReject {
			return store.Decision{}, fmt.Errorf("%w %q (want %s or %s)", ErrDecisionBadOption, ans.Option, GuardOptionAllow, GuardOptionReject)
		}
	}
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ? AND workspace_task_id = ?`, phaseID, taskID).
		Scan(&docPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Decision{}, ErrDecisionNotFound
		}
		return store.Decision{}, err
	}
	if rec.Stop != nil {
		return answerStopDecision(db, d, rec, docPath, ans, now)
	}
	var guard GuardResult
	_ = json.Unmarshal([]byte(d.GuardJSON), &guard)
	// Only vetted paths: guard.Paths() is file names and guard.log fields the
	// run wrote, and an `allow:` entry acts as a glob.
	paths, _ := guard.releasable()
	if ans.Option == GuardOptionAllow && len(paths) == 0 {
		if len(ans.Paths) == 0 {
			return store.Decision{}, ErrAllowNeedsPaths
		}
		if paths, err = operatorAllowPaths(docPath, ans.Paths); err != nil {
			return store.Decision{}, err
		}
	}

	answer := "reject"
	if ans.Option == GuardOptionAllow {
		answer = guardAnswerAllow
		if len(paths) > 0 {
			answer += ": " + strings.Join(paths, ", ")
		}
	}
	if note := strings.Join(strings.Fields(ans.Note), " "); note != "" {
		answer += " — " + note
	}

	// answerMu, then the doc's own lock: the phase's verify/review stages may be
	// writing the same doc while the operator answers (rewriteDoc).
	if err := rewriteDecisionDoc(db, phaseID, docPath, func(body string) (string, error) {
		doc := wsingest.AppendPhaseDecision(body, wsingest.FormatStopDecisionLine(d.Seq, d.Question, answer))
		if ans.Option == GuardOptionAllow && len(paths) > 0 {
			widened, perr := mdfence.AddGuardAllow(doc, paths)
			if perr != nil {
				return "", fmt.Errorf("the guard block cannot take an allow list: %v", perr)
			}
			doc = widened
		}
		return doc, nil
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
