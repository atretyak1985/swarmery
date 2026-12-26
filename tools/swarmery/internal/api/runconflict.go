package api

// Run-conflict vocabulary shared by the phase-run and plan-run endpoints.
//
// POST …/run and DELETE …/branch answer 409 for a dozen different reasons, and
// they used to arrive as three different body shapes ({error}, {error,unmetDeps},
// {error,branch,commitsAhead}) that the client had to tell apart by sniffing
// which fields were present. That works until a new case adds a field, at which
// point every existing client silently mis-classifies it. A stable `code`
// discriminator makes the case explicit; the pre-existing fields all stay, so
// nothing that reads them breaks.
//
// The mapping from worktree sentinels to codes lives here too (worktreeConflict)
// rather than being spelled out in each switch: the phase and plan surfaces must
// answer the same condition with the same code, and four hand-maintained copies
// is exactly how they would drift apart.

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// 409 discriminators. Stable wire values — the web client switches on these, so
// they are part of the API contract and must not be reworded casually.
const (
	// Run admission (both surfaces).
	codeAlreadyRunning = "already-running"
	codeDepsUnmet      = "deps-unmet"
	codeDocUnreadable  = "doc-unreadable"
	codeNoProjectPath  = "no-project-path"
	// codeNoRepoRoot: the project HAS a path, it is simply not a git checkout, and
	// nothing the plan declares resolved to one either. Distinct from
	// codeNoProjectPath ("no path at all") because the fix is different: name the
	// repo in the phase doc's `Repo` header, or set mainApp in project.json. The
	// message carries the candidates that were checked — before this code existed,
	// a multi-repo project answered with git's raw "fatal: not a git repository",
	// which named nothing the user could act on.
	codeNoRepoRoot = "no-repo-root"
	// codeRepoOutsideProject: the phase doc's `Repo` header names a path that IS a
	// git checkout, but it lies outside the project and is not a registered
	// project. Distinct from codeNoRepoRoot because the fix is different again:
	// register that checkout as a project (the allow-list), or move the phase into
	// the plan of the project that owns it. Refused at admission — the old
	// behaviour dropped the declaration silently and ran the phase in the wrong
	// repository, once per retry.
	codeRepoOutsideProject = "repo-outside-project"
	// codeDocModelUnknown: the phase doc's `**Model:**` header names a model outside
	// planning.Models. A 409 and not the 400 the REQUEST model gets, because the
	// operator did not type it — the plan did, and the fix is an edit to a document,
	// which is why the body carries `doc` and `declared`. Nothing is started: rung 2
	// resolves at admission, before the slot, the worktree and any stamp.
	//
	// The alternative — dropping an unrecognized declaration and running on the
	// daemon default — is the bug internal/dispatch/service.go:979 records for
	// playbook `model:` chips, where the UI showed a model no run ever used.
	codeDocModelUnknown = "doc-model-unknown"
	// codeSandboxInvalid: the `sandbox` block of .claude/project.json cannot be
	// read, so the run is refused instead of started without the sandbox.
	codeSandboxInvalid = "sandbox-invalid"
	// codeDocEffortUnknown: the phase doc's `**Effort:**` header names a value
	// outside the CLI's closed set (low, medium, high, xhigh, max). The exact twin
	// of codeDocModelUnknown — a 409 rather than a 400 because the operator did not
	// type it, with `doc` and `declared` in the body so the client can point at the
	// line. Refused at admission, before the slot, the worktree and any stamp.
	//
	// Not survivable by falling back: `claude --effort bogus` rejects the flag and
	// the process dies before the run starts, so an unvalidated declaration would
	// surface as an unexplained dead phase instead of a named line to fix.
	codeDocEffortUnknown = "doc-effort-unknown"
	// codeDocResourcesInvalid: the phase doc's `**Resources:**` header does not
	// parse, or asks for a share outside the daemon's bounds
	// (phaserun.DocResourcesError). A 409 for the same reason as the two above —
	// the plan wrote it, the fix is an edit — with `doc`, `declared`, `field`,
	// `min` and `max` in the body. Never clamped: refused at admission, before
	// the account gates, the slot, the worktree and any stamp.
	codeDocResourcesInvalid = "doc-resources-invalid"
	// codePlanSpansRepos: a plan run executes in ONE worktree, and this plan's
	// unfinished phases name several repos. Plan-run-only; the phase surface has no
	// such condition (a phase is one repo by construction).
	codePlanSpansRepos = "plan-spans-repos"

	// Branch lifecycle — the phase surface's own gate, then the worktree sentinels
	// (see worktreeConflict). codeNoRunBranch is not a worktree condition: the phase
	// row simply has no branch STAMPED on it (migration 0043), so there is nothing to
	// delete and re-deriving a name is exactly the bug the stamp exists to prevent.
	codeNoRunBranch = "no-run-branch"
	// codeRunBranchGone: a land asked to push a run branch that is no longer in the
	// repo (neither local nor origin/<branch>). When the phase is finished it was
	// settled as merged on the spot (landpoll settle) and the body carries `landing`.
	codeRunBranchGone = "run-branch-gone"

	// Branch lifecycle — the worktree sentinels (see worktreeConflict).
	codeBranchDirty      = "branch-dirty"
	codeBranchCheckedOut = "branch-checked-out"
	codeBranchIsHead     = "branch-is-head"
	codeBranchRefused    = "branch-refused"
	codeBranchBusy       = "branch-busy"
	codeDetachedHead     = "detached-head"
	codeBranchExists     = "branch-exists"
	codePathOccupied     = "path-occupied"

	// Board review loop (§3.1/§3.2) — conditions the phase surfaces never had.
	//
	// codeNoStartPoint: the card carries a run branch but no pinned base (0051
	// added start_point; rows dispatched before it have NULL). Distinct from
	// codeNoRunBranch — that card was never dispatched at all, this one was, and
	// the remedy is different: re-run it so admission pins a base, rather than
	// dispatch it for the first time.
	codeNoStartPoint = "no-start-point"
	// codeBaseUnreachable: the start point IS recorded but git can no longer
	// resolve it in this repo (a force-push or a gc dropped it). Nothing about the
	// card is wrong; the repo moved out from under the recorded base.
	codeBaseUnreachable = "base-unreachable"
	// codeBadColumn: the card is not in a column this action accepts (rerun wants
	// in_review or done). A guard on the request, not on the repo — which is why it
	// is not one of the branch codes above.
	codeBadColumn = "bad-column"

	// codePlansHomeMissing: the planning wizard writes a new plan into the
	// project's own specs/, and this project has none — its root is not a git
	// repository and its .claude/project.json names no (valid) plansRepo. The
	// message names the setting, which is the fix.
	codePlansHomeMissing = "plans-home-missing"

	// codeBranchLivePhase: the orphan-cleanup route was handed a branch that IS a
	// live phase row's run branch. That route exists to delete work stranded under
	// an id generation that no longer has a row; pointing it at a live phase would
	// destroy a run's branch behind that run's own back, which the phase-scoped
	// route refuses by construction (it derives the name, it cannot be told one).
	codeBranchLivePhase = "branch-live-phase"

	// codePlanUnmerged (SWARMERY_PLAN_BRANCH_MODE on): the phase's plan is under
	// review on its plan/<id> branch and not in the default branch yet
	// (planstate.PROpen), so a run would build on a plan the default branch
	// does not have. Both run surfaces answer it, before the service is asked;
	// the body names the `branch` and, once known, the `prUrl` / `prNumber`.
	// The fix is merging the plan's PR. A local plan runs by borrowing, as
	// before.
	codePlanUnmerged = "plan-unmerged"

	// codePlanRunning is codePhaseRunning's mirror, on the PHASE surface: a
	// whole-plan run is already driving these docs. The pair is what makes the
	// plan↔phase exclusion independent of which button the operator presses first.
	codePlanRunning = "plan-running"

	// Plan-run-only admission gates.
	codePhaseRunning = "phase-running"
	codePlanInactive = "plan-not-active"
	codeNoPhases     = "no-phases"
	codePlanComplete = "plan-complete"
	// codeSpecUncovered: plan/spec.md declares acceptance criteria that no phase
	// doc covers, so a whole-plan run would execute a plan that provably misses
	// promised outcomes. The message names the uncovered ids; the fix is a
	// **Covers:** line in a phase doc (or trimming the spec). Underscore, not
	// hyphen — the spec (SC-5) froze this wire value before the code existed.
	codeSpecUncovered = "spec_uncovered"
	// codePlanUncommitted: the plan directory is in the repository and holds files
	// git does not track, so the phase runs of the plan could not read them. The
	// body names the directory (`planDir`) and the files (`files`), both relative
	// to the repository root; the fix is committing the plan.
	codePlanUncommitted = "plan-uncommitted"

	// codeNoRunSlot: the daemon-wide run pool cannot admit this run — the session
	// cap is reached, or the shared test-worker or memory pool has less free than
	// the run's share. This is the only 409 in this list that is purely TRANSIENT —
	// nothing about the plan, the phase or the project is wrong, and the same
	// request will succeed once enough runs finish. The body names the short
	// `resource` with its `limit`, `reserved`, `free` and `requested`, the session
	// cap as `max`, and the `holders` with their shares, because "no free run
	// slot" on its own leaves an operator with nowhere to look.
	codeNoRunSlot = "no-free-run-slot"

	// Phase landing (phase_landing.go) — policy refusals, answered 409 BEFORE any
	// network call.
	//
	// codePushToBaseRefused: the phase's run branch IS the base branch (the
	// configured vcs.baseBranch or origin's HEAD), so a "land" would push straight
	// onto the base. Lifted only by swarmery.vcs.allowPushToBase=true in
	// .claude/settings.local.json (or vcs.allowPushToBase in project.json).
	codePushToBaseRefused = "push-to-base-refused"
	// codeForkUnsupported: the project declares vcs.forkRemote — the fork workflow
	// (push to a fork, open the change request against upstream) is reserved and
	// not implemented, so landing refuses rather than pushing to the wrong remote.
	codeForkUnsupported = "fork-workflow-unsupported"
	// codeLentFilesInDiff (phase 1, lent-docs-never-land): the run branch's diff
	// against its base still carries a file under one of worktree.LentExcludeLines
	// — a plan document, report or guard log that was only ever LENT into the run
	// worktree (never tracked on purpose) but rode a `git add -A` into a commit
	// anyway. Landing refuses to push or open a change request for it: carrying a
	// lent document into the project's default branch is the exact incident this
	// phase exists to stop. The body's `paths` names every offending file; action
	// "strip" removes them from the branch without touching the remote.
	codeLentFilesInDiff = "lent-files-in-diff"
	// codePhaseMerged: a "return" for a phase whose change request is already
	// merged. Its work is in the base branch; sending it back would continue a
	// branch nothing will land again — the follow-up belongs in a new phase.
	codePhaseMerged = "phase-merged"
	// codeNoChangeRequest: a landing refresh (phase_landing_refresh.go) that
	// ends with no change request to read. A ready (none + run done) or pushed
	// phase with a run branch reaches the host first — discovery
	// (landpoll.ErrNoChangeRequestFound) — and gets this code when the host has
	// no open or merged one for the branch; any other phase gets it without a
	// host call when its landing_state is neither pr_open nor merged, or it
	// carries neither a URL nor a number (landpoll.ErrNoChangeRequest).
	codeNoChangeRequest = "no-change-request"
)

// Phase landing 422 discriminators: the machine is missing something the
// operator has to provide. Each body is {error, code, hint, detail} — `hint`
// carries the exact commands that finish the job by hand, `detail` the tool's
// own (redacted) output. Stable wire values, like the 409 codes above.
const (
	codeNoRemote            = "no-remote"
	codeNotAuthenticated    = "not-authenticated"
	codeNoPushAccess        = "no-push-access"
	codeRemoteDiverged      = "remote-diverged"
	codeBinaryMissing       = "binary-missing"
	codeProviderUnknown     = "provider-unknown"
	codePushFailed          = "push-failed"
	codeChangeRequestFailed = "change-request-failed"
	// codeStripFailed: action "strip" (codeLentFilesInDiff's remedy) could not
	// remove the lent files from the run branch — a local git failure only (it
	// never reaches the network), so unlike the codes above it carries no stage
	// already reached.
	codeStripFailed = "strip-failed"
)

// writeNoRunSlot renders a refused admission: a retriable 409 that names the
// short resource and what is holding the pool. Shared by the phase-run, plan-run
// and re-verify surfaces so all answer a busy machine with one shape the web
// client can switch on once:
//
//	{"error", "code": "no-free-run-slot", "resource", "limit", "reserved",
//	 "free", "requested", "max", "detail"?, "holders": [{engine, id, since, uuid, kind,
//	 workers, memMb}]}
//
// limit/reserved/free/requested are in the short resource's unit (sessions,
// test workers, MB); max is the session cap whichever resource was short. A
// refusal built without the pool's evidence (no Resource) is the session cap's.
func writeNoRunSlot(w http.ResponseWriter, err *runcore.NoSlotError) {
	holders := make([]map[string]any, 0, len(err.Holders))
	for _, h := range err.Holders {
		holders = append(holders, map[string]any{
			"engine":  h.Engine,
			"id":      h.ID,
			"since":   h.Since.UTC().Format(time.RFC3339),
			"uuid":    h.UUID,
			"kind":    h.Kind,
			"workers": h.Workers,
			"memMb":   h.MemMB,
		})
	}
	resource, limit, reserved, free, requested := err.Resource, err.Limit, err.Reserved, err.Free, err.Requested
	if resource == "" {
		resource, limit, reserved, requested = runcore.ResourceSessions, err.Max, len(err.Holders), 1
		free = max(0, limit-reserved)
	}
	fields := map[string]any{
		"holders":   holders,
		"max":       err.Max,
		"resource":  resource,
		"limit":     limit,
		"reserved":  reserved,
		"free":      free,
		"requested": requested,
	}
	if err.Detail != "" {
		fields["detail"] = err.Detail
	}
	writeConflictFields(w, codeNoRunSlot, noRunSlotMessage(resource, limit, free, requested, err.Detail), fields)
}

// noRunSlotMessage is the refusal's sentence: which resource is short and, for
// a pool resource, how much is free against how much was asked. Always a whole
// sentence — a client that shows only `error` still tells the operator why.
func noRunSlotMessage(resource string, limit, free, requested int, detail string) string {
	const retry = " Nothing was started — retry when a run finishes."
	switch resource {
	case runcore.ResourcePressure:
		// The host, not the pool: no limit to quote, and waiting for a run to
		// finish is not the remedy — the load has to fall.
		if detail == "" {
			detail = "machine busy"
		}
		return "the machine is too busy to start another agent right now: " + detail +
			". Nothing was started — retry when the load drops."
	case runcore.ResourceWorkers:
		return fmt.Sprintf("not enough test workers: the shared pool has %d free, this run asked for %d.", free, requested) + retry
	case runcore.ResourceMemory:
		return fmt.Sprintf("not enough memory: the shared pool has %d MB free, this run asked for %d MB.", free, requested) + retry
	}
	return fmt.Sprintf("the daemon is already running as many agents as it is allowed to (%d).", limit) + retry
}

// codeLowQuota is the account-quota refusal. NOT a 409: nothing conflicts —
// the account is simply out of headroom until its window resets — so it
// answers 429, the status that already means "retry later", with the reset time
// in the body. Underscore, like codeSpecUncovered: the phase doc froze this
// wire value before the code existed.
const codeLowQuota = "low_quota"

// writeLowQuota renders a run refused by the quota gate (runcore.ErrLowQuota):
// 429 {"error":"low_quota","code":"low_quota","message",…,"account","window",
// "percentLeft","floor","resetsAt"}. `error` carries the discriminator here, as
// specified for this refusal; `code` repeats it so a client switching on `code`
// (the 409 convention above) reads it the same way. A bare sentinel with no
// evidence still answers 429, with the structured fields empty.
func writeLowQuota(w http.ResponseWriter, err error) {
	body := map[string]any{
		"error":       codeLowQuota,
		"code":        codeLowQuota,
		"message":     err.Error(),
		"account":     "",
		"window":      "",
		"percentLeft": 0.0,
		"floor":       0.0,
		"resetsAt":    "",
	}
	var low *runcore.LowQuotaError
	if errors.As(err, &low) {
		body["account"] = low.Account
		body["window"] = low.Window
		body["percentLeft"] = low.PercentLeft
		body["floor"] = low.Floor
		body["resetsAt"] = low.ResetsAt
	}
	writeJSONStatus(w, http.StatusTooManyRequests, body)
}

// codeAccountBreaker is the account circuit-breaker refusal: the run's account
// cannot run right now — its login is gone, its access was refused, or it hit a
// usage limit — and the daemon will not spend a run finding that out again. A
// 409, unlike codeLowQuota's 429: for an auth opening "retry later" is not the
// answer — the operator has to fix the account and resume it (the Inbox alert's
// "Probe & resume", POST /api/accounts/{account}/breaker/resume).
const codeAccountBreaker = "account-breaker"

// writeAccountBreaker renders a run refused by the account gate
// (runcore.ErrAccountBreaker): 409 {"error":"account-breaker","code":
// "account-breaker","message",…,"account","kind","reason","openedAt",
// "resetsAt"}. `error` carries the discriminator, as specified for this refusal
// (the writeLowQuota shape); `code` repeats it so a client switching on `code`
// reads it the same way. reason is a fixed phrase, never CLI output. A bare
// sentinel with no evidence still answers 409, with the structured fields empty.
func writeAccountBreaker(w http.ResponseWriter, err error) {
	body := map[string]any{
		"error":    codeAccountBreaker,
		"code":     codeAccountBreaker,
		"message":  err.Error(),
		"account":  "",
		"kind":     "",
		"reason":   "",
		"openedAt": "",
		"resetsAt": "",
	}
	var open *runcore.AccountBreakerError
	if errors.As(err, &open) {
		body["account"] = open.Account
		body["kind"] = open.Kind
		body["reason"] = open.Reason
		body["openedAt"] = open.OpenedAt
		body["resetsAt"] = open.ResetsAt
	}
	writeJSONStatus(w, http.StatusConflict, body)
}

// codeDepsUnmerged: the phase's dependencies are complete, but their work sits on
// run branches that are not merged into the repo's base branch and have DIVERGED
// from one another — so there is no single commit a run could start from that
// contains all of it. Distinct from codeDepsUnmet ("the dependency is not
// finished"): here it is finished and stranded, and the fix is a merge the
// operator performs, which is why the body names the branches. One unmerged
// branch (or a linear chain of them) never reaches this code — the run is simply
// stacked on it. Phase-run-only: a whole-plan run executes every phase in one
// worktree and has nothing to stack.
const codeDepsUnmerged = "deps-unmerged"

// writeDepsUnmerged renders that refusal: 409 {"error":"deps-unmerged","code":
// "deps-unmerged","message",…,"branches":[…],"base":"<branch>"}. `error` carries
// the discriminator, as specified for this refusal (the writeAccountBreaker
// shape), `code` repeats it for a client switching on `code`, and `message` is
// the sentence a toast shows. branches is never null — a client iterates it —
// and base is "" when the repo is on a detached HEAD and there is no name to give.
func writeDepsUnmerged(w http.ResponseWriter, message string, branches []string, base string) {
	if branches == nil {
		branches = []string{}
	}
	writeJSONStatus(w, http.StatusConflict, map[string]any{
		"error":    codeDepsUnmerged,
		"code":     codeDepsUnmerged,
		"message":  message,
		"branches": branches,
		"base":     base,
	})
}

// codeBlockedUnchanged: the phase's last run ended `blocked`, and nothing a re-run
// would see has changed since — same base commit, same dependency branches, same
// ticked criteria, same phase doc. Running it again would buy the same refusal at
// the price of a run. NOT terminal: it lapses on its own at `retryAfter`
// (SWARMERY_BLOCKED_RERUN_COOLDOWN, 24h by default), and a request carrying
// {"force": true} runs the phase regardless.
const codeBlockedUnchanged = "blocked-unchanged"

// Doc-declared gates a run cannot work its way past (phase-run outcomes plan,
// phase 3). Both are refused at admission, before the slot, the worktree and any
// stamp, and `force` does not lift either: the gate lives in the phase doc, so
// the fix is in the doc (or in waiting). The body carries a `hint` with that fix.
const (
	// codeManualOnly: every open criterion of the phase is `[MANUAL]` — only a
	// human can close what is left (a production check, a console, a hand test).
	// The body adds `manualOpen`.
	codeManualOnly = "manual-only"
	// codeOperatorCriteriaOnly (wire value operator-only; not session.go's
	// operator_only route code): every open criterion is the operator's — [MANUAL],
	// [LAND] or operator-worded (a screenshot) — so a headless run can close
	// none of them. The body lists them under `criteria` (AD-6).
	codeOperatorCriteriaOnly = "operator-only"
	// codeNotYetEarliest: the phase doc's `Earliest:` date is still in the
	// future. The body adds `earliest` (YYYY-MM-DD, as written).
	codeNotYetEarliest = "not-yet-earliest"
	// codeDecisionUndecided: the phase doc's `**Depends on decisions:**` names a
	// decision still undecided and expensive to change (migration 0122). The body
	// adds `decisions` (the holding D-n ids) and `detail`
	// (`decision-undecided: D-3 (<question>)`).
	codeDecisionUndecided = "decision-undecided"
)

// Hints for the two doc gates — the sentence that tells the operator what to do.
const (
	hintOperatorOnly = "A headless run cannot take screenshots, use your access or decide for you. Do the listed criteria and tick them, " +
		"or reword one an agent can close."
	hintManualOnly = "Only a human can close the open criteria of this phase. Do the [MANUAL] checks, " +
		"tick them in the phase doc's Criteria; any [LAND] criteria are ticked when the branch lands. No run is needed."
	hintNotYetEarliest = "This phase is date-gated by its doc's Earliest: line. Run it on or after that date, " +
		"or edit the line in the phase doc if the gate no longer applies."
	hintDecisionUndecided = "This phase builds on a decision that is still open and expensive to change. " +
		"Answer it in the plan's ## Decisions (or mark it cheap to change in the planning session), then run the phase."
)

// writeBlockedUnchanged renders that refusal: 409 {"error":"blocked-unchanged",
// "code":"blocked-unchanged","message",…,"reason","since","retryAfter"}. reason
// is the blocked run's own one-line reason, since when it ended, and retryAfter
// the instant the refusal lapses — both RFC 3339, so a client can render "blocked
// 3 h ago, retry after 09:00" without parsing the message.
func writeBlockedUnchanged(w http.ResponseWriter, message, reason, since, retryAfter string) {
	writeJSONStatus(w, http.StatusConflict, map[string]any{
		"error":      codeBlockedUnchanged,
		"code":       codeBlockedUnchanged,
		"message":    message,
		"reason":     reason,
		"since":      since,
		"retryAfter": retryAfter,
	})
}

// The two ways a STACKED phase run can be resolved onto a dependency branch and
// still not be given a worktree that contains it. Both used to fall through to the
// generic 500 arm carrying a wrapped Go error; both are states the operator can
// resolve, so both are 409s with a discriminator. Phase-run-only, like
// codeDepsUnmerged: nothing else stacks.
const (
	// codeCannotStack: the run cannot be started on its dependency branch — in
	// practice, a leftover worktree of this phase (a crashed run's) was about to be
	// reused, and its branch was cut before the dependency's current tip. The
	// message names the worktree and says to finish or remove it.
	codeCannotStack = "cannot-stack"
	// codeStartRefUnresolved: the commit the run was resolved to start on no longer
	// resolves in the repository (the dependency branch was deleted or rewritten
	// between resolution and acquisition). Nothing about the phase is wrong; the
	// same request resolves afresh.
	codeStartRefUnresolved = "start-ref-unresolved"
)

// The answers of POST …/phases/{phaseId}/worktree/resolve (plan 098 D-3) beyond
// the shared already-running: the leftover worktree it was asked to resolve is
// not stale (any more), the wip: commit failed (a commit hook — `output` carries
// git's words), merging the missing commit conflicts (`files`; the merge was
// aborted and the wip: commit kept), or discard's confirm was not the branch name
// (nothing touched).
const (
	codeNotStale        = "not-stale"
	codeCommitFailed    = "commit-failed"
	codeMergeConflict   = "merge-conflict"
	codeConfirmMismatch = "confirm-mismatch"
)

// The refusals of POST …/phases/{phaseId}/check-checkout (plan 102): the check
// checkout's HEAD is not the commit the daemon prepared (a commit made there),
// or it holds a modified or untracked file (`files`, at most 20). Nothing was
// changed either way.
const (
	codeCheckCheckoutMoved = "check-checkout-moved"
	codeCheckCheckoutDirty = "check-checkout-dirty"
)

// writeStackRefusal renders either of them: 409 {"error": code, "code": code,
// "message": …} — the shape codeDepsUnmerged uses, so the three refusals base
// resolution can end in read alike on the wire and the client shows `message`.
func writeStackRefusal(w http.ResponseWriter, code, message string) {
	writeStackRefusalFields(w, code, message, nil)
}

// writeStackRefusalFields is writeStackRefusal plus a case's structured data —
// cannot-stack's `worktree` object when a leftover worktree is what refused the
// run. `error`, `code` and `message` are written last so no extra key shadows them.
func writeStackRefusalFields(w http.ResponseWriter, code, message string, extra map[string]any) {
	body := make(map[string]any, len(extra)+3)
	for k, v := range extra {
		body[k] = v
	}
	body["error"] = code
	body["code"] = code
	body["message"] = message
	writeJSONStatus(w, http.StatusConflict, body)
}

// writeConflict replies 409 {"error": msg, "code": code}.
func writeConflict(w http.ResponseWriter, code, msg string) {
	writeConflictFields(w, code, msg, nil)
}

// writeConflictFields is writeConflict plus the case's structured escape-hatch
// data (unmetDeps; branch/commitsAhead/base). `error` and `code` are written
// last so a stray key in extra can never shadow the discriminator.
func writeConflictFields(w http.ResponseWriter, code, msg string, extra map[string]any) {
	body := make(map[string]any, len(extra)+2)
	for k, v := range extra {
		body[k] = v
	}
	body["error"] = msg
	body["code"] = code
	writeJSONStatus(w, http.StatusConflict, body)
}

// worktreeConflict maps a worktree sentinel to its 409 code and an actionable
// message, or ok=false when err is not one of them.
//
// Every sentinel the branch lifecycle can raise is mapped HERE, including the
// ones no arm used to name: ErrBranchIsHead, ErrRefusedBranch and ErrBranchBusy
// all reached the generic `case err != nil` and surfaced as opaque 500s. Two of
// them are genuinely reachable — a user whose repo has swarm/phase-N checked out
// as HEAD hits ErrBranchIsHead on delete, and a leftover worktree under a
// different project slug (slug churn is real here) makes reclaim answer (0, nil)
// so Acquire then refuses with ErrBranchBusy.
//
// Callers must place this ABOVE their generic `case err != nil` arm: below it,
// it is unreachable code that no body assertion would ever catch — only a status
// assertion would.
func worktreeConflict(err error) (code, msg string, ok bool) {
	switch {
	case errors.Is(err, worktree.ErrBranchCheckedOut):
		return codeBranchCheckedOut, "the run branch is checked out in another worktree", true
	case errors.Is(err, worktree.ErrBranchIsHead):
		return codeBranchIsHead,
			"the run branch is the repo's currently checked-out branch — check out another branch first", true
	case errors.Is(err, worktree.ErrRefusedBranch):
		return codeBranchRefused,
			"refusing to operate on a branch outside the swarm/ namespace", true
	case errors.Is(err, worktree.ErrBranchBusy):
		return codeBranchBusy,
			"the run branch is busy in another worktree — remove it or finish the run that holds it", true
	case errors.Is(err, worktree.ErrDetachedHead):
		return codeDetachedHead,
			"the repo is on a detached HEAD, so the run branch cannot be measured against a base — check out a branch first", true
	// ErrBranchExists and ErrPathOccupied were BOTH unmapped, so an acquire that hit
	// either surfaced as an opaque 500 carrying git's raw sentence — which is how a
	// plan spent four retries acting on a diagnosis that named the wrong blocker
	// (2026-07-30). They are separated here for the same reason the sentinels are:
	// one is resolved by merging or deleting a branch, the other by freeing a path.
	case errors.Is(err, worktree.ErrBranchExists):
		return codeBranchExists,
			"the run branch already exists and holds commits — merge them or delete the branch, then retry", true
	case errors.Is(err, worktree.ErrPathOccupied):
		return codePathOccupied,
			"the run's worktree path is taken by a directory git does not track — free that path, then retry", true
	}
	return "", "", false
}

// VCS sign-in (vcs_login.go). Stable wire values, like the codes above: the
// sign-in dialog switches on them.
const (
	// codeDeviceFlowUnconfigured: the daemon has no OAuth client id for the
	// project's code host, so a device flow cannot start. 409, with a `hint`
	// naming the env var (SWARMERY_GITHUB_CLIENT_ID / SWARMERY_GITLAB_CLIENT_ID)
	// and docs/vcs-login.md. The Token tab still works.
	codeDeviceFlowUnconfigured = "device-flow-unconfigured"
	// codeDeviceFlowDisabled: the host refused the device flow for this client
	// id (GitHub's device_flow_disabled — the OAuth app has Device Flow off).
	codeDeviceFlowDisabled = "device-flow-disabled"
	// codeDeviceFlowFailed: any other device-flow failure the host answered
	// (an unknown client id, a transport error). 502 — the host, not the
	// request, is what went wrong.
	codeDeviceFlowFailed = "device-flow-failed"
	// codeTooManyLogins: the project already has the maximum number of pending
	// device logins (vcsLoginCapPerProject). 429: they expire on their own.
	codeTooManyLogins = "too-many-pending-logins"
	// codeLoginNotFound: GET …/vcs/login/{loginId} for an id this daemon does
	// not hold (never issued, finished, long expired, or lost on restart).
	codeLoginNotFound = "login-not-found"
	// codeTokenUnverified: a pasted token could not be checked (the provider
	// CLI is missing, or the host did not answer). Nothing was stored.
	codeTokenUnverified = "token-unverified"
)
