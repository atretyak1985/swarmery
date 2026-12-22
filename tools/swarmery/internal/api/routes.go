package api

import "net/http"

// Routes registers every API route on the mux.
//
// Parallel-wave contract: each wave adds routes ONLY inside its own section
// below, so branches never conflict in one spot.
//
// D4 Host fence: the routes are registered on an inner mux mounted under
// /api/ behind requireLocalHost (origin.go), so a request whose Host header
// does not name this daemon (DNS rebinding) is refused before any handler —
// reads included — runs. Writes additionally sit behind requireLocalOrigin.
//
// Exposed-listener gate: on a listener beyond loopback every /api/* request,
// reads included, must be signed with the link token (requireSignedWhenExposed,
// origin.go) — only GET /api/health passes unsigned. The SPA shell is served
// outside this mux (server.go) and carries no data.
func Routes(root *http.ServeMux, h *Handler) {
	mux := http.NewServeMux()
	root.Handle("/api/", requireLocalHost(requireSignedWhenExposed(mux)))

	// ── core: vertical slice (this file's owner) ──
	// The PreModelSwitch gate's only read: has this model a recorded verdict?
	mux.HandleFunc("GET /api/models/{id}/validation", h.modelValidation)

	mux.HandleFunc("GET /api/projects", h.listProjects)
	// week-over-week health rows (cost/error-rate/duration) — literal segment,
	// so it wins over the {id} wildcard below.
	mux.HandleFunc("GET /api/projects/health", h.projectsHealth)
	mux.HandleFunc("GET /api/projects/{id}", h.getProject)
	// soft-archive a project from the list (reversible; row + sessions kept).
	mux.HandleFunc("DELETE /api/projects/{id}", requireLocalOrigin(h.hideProject))
	mux.HandleFunc("POST /api/projects/{id}/restore", requireLocalOrigin(h.restoreProject))
	// dashboard meta (migration 0015): pin/unpin + tags — {pinned?, tags?}.
	mux.HandleFunc("PATCH /api/projects/{id}", requireLocalOrigin(h.patchProject))
	// detach the swarmery plugin from a project (.claude/settings.json). Fenced
	// like onboarding: requireLocalOrigin + the SWARMERY_ONBOARD_ROOTS allow-list
	// (disabled when unset). Supports ?dryRun to preview the plan.
	mux.HandleFunc("POST /api/projects/{id}/detach", requireLocalOrigin(h.detachProject))
	// attach: the inverse — re-enable swarmery for a detached project (merge
	// settings, restore project.json from .bak, reinstall hooks). Same fence.
	mux.HandleFunc("POST /api/projects/{id}/attach", requireLocalOrigin(h.attachProject))
	// plugins: the marketplace catalog × this project's enabledPlugins, plus
	// a fenced per-pack toggle (PUT added in step 03).
	mux.HandleFunc("GET /api/projects/{id}/plugins", h.projectPlugins)
	mux.HandleFunc("PUT /api/projects/{id}/plugins/{name}", requireLocalOrigin(h.putProjectPlugin))
	// repair: `claude plugin install|update <id> --scope project`; {name} is the
	// FULL plugin id (core@swarmery) — "@" is a legal path-segment character.
	// Falls back to a user-scope install when the project's .claude is a
	// symlinked overlay (onboard.SymlinkedClaudeDir → repairViaUserScope,
	// project_plugins.go) — the CLI cannot write project-scope settings through
	// a symlink there.
	mux.HandleFunc("POST /api/projects/{id}/plugins/{name}/repair", requireLocalOrigin(h.repairProjectPlugin))
	// project config: the dashboard writes ONE top-level key of
	// .claude/project.json — the key a pack declared in its requirements.json.
	// Same fence as the plugin toggle: requireLocalOrigin here,
	// SWARMERY_ONBOARD_ROOTS + resolveUnderRoots inside the handler.
	mux.HandleFunc("PUT /api/projects/{id}/config/{key}", requireLocalOrigin(h.putProjectConfig))
	// …and asks a live `claude` session for real candidate values for the
	// fields that pack nominated (project_config_probe.go). Same fence — it
	// spawns a process with the project as cwd — but it writes nothing, and it
	// answers 200 with a reason for every runtime failure rather than a 5xx.
	mux.HandleFunc("POST /api/projects/{id}/config/{key}/probe", requireLocalOrigin(h.probeProjectConfig))
	// canvas v2 parity: project editorial aggregate (rightNow + thisWeek + attention).
	mux.HandleFunc("GET /api/projects/{id}/overview", h.projectOverview)
	// session-start cost: the measured first-request size + its estimated
	// CLAUDE.md / MCP / skills split (first_request.go, internal/firstreq).
	mux.HandleFunc("GET /api/projects/{id}/first-request", h.projectFirstRequest)
	// test worker budget (D-15): read-only scan of the project's test configs and
	// scripts for runners without a worker limit (test_limits.go, internal/testlimits).
	mux.HandleFunc("GET /api/projects/{id}/test-limits", h.projectTestLimits)
	// phase landing: the project's code host, its vocabulary and the daemon's
	// sign-in state (vcs.go; cached 60s per project).
	mux.HandleFunc("GET /api/projects/{id}/vcs", h.projectVcs)
	// …and the operator's one-time answer for a host detection could not
	// classify, stored in .claude/settings.local.json (vcs_provider.go).
	mux.HandleFunc("PUT /api/projects/{id}/vcs/provider", requireLocalOrigin(h.putProjectVcsProvider))
	// …and signing the daemon in from the dashboard (vcs_login.go): a device
	// flow or a pasted token into the daemon's credstore, and forgetting it.
	// The poll GET is fenced too: a granted poll writes the token.
	mux.HandleFunc("POST /api/projects/{id}/vcs/login", requireLocalOrigin(h.postProjectVcsLogin))
	mux.HandleFunc("GET /api/projects/{id}/vcs/login/{loginId}", requireLocalOrigin(h.getProjectVcsLogin))
	mux.HandleFunc("DELETE /api/projects/{id}/vcs/token", requireLocalOrigin(h.deleteProjectVcsToken))
	// onboarding: bootstrap a new consumer project from the dashboard. Fenced
	// by requireLocalOrigin + an explicit root allow-list (disabled when unset).
	// The GET exposes defaults (workspace root, enabled state) to the modal.
	mux.HandleFunc("GET /api/projects/onboard/config", h.onboardConfig)
	mux.HandleFunc("POST /api/projects/onboard", requireLocalOrigin(h.onboardProject))
	mux.HandleFunc("GET /api/sessions", h.listSessions)
	mux.HandleFunc("GET /api/sessions/{id}", h.getSession)
	mux.HandleFunc("GET /api/sessions/{id}/handoff", h.getSessionHandoff)
	// «continue from handoff» on a cache-cold session (handoff_generate.go):
	// the existing brief, or one generation through the candidate rules.
	mux.HandleFunc("POST /api/sessions/{id}/handoff", requireLocalOrigin(h.postSessionHandoff))
	// …and the same brief keyed by PROJECT instead of session: the newest one
	// for the project a cwd resolves to, for the SessionStart context bridge
	// (handoff_latest.go). 204 when there is nothing to inject.
	mux.HandleFunc("GET /api/handoffs/latest", h.getLatestHandoff)
	// per-tool context attribution: parses the session transcript on demand and
	// ranks the tools driving context growth (context_hogs.go). 404 when no
	// transcript is on disk.
	mux.HandleFunc("GET /api/sessions/{id}/context-hogs", h.getSessionContextHogs)
	// on-demand LLM task extraction (extract.go): a paid model pass that turns a
	// session into suggested Triage cards. Manual trigger only — nothing here is
	// automatic, unlike ingest's deterministic capture.
	mux.HandleFunc("POST /api/sessions/{id}/extract-tasks", requireLocalOrigin(h.extractSessionTasks))

	// wave A: WS
	// The live stream carries raw prompts, tool input and approval requestJson,
	// so the upgrade sits behind the same origin fence as every write: a page on
	// a foreign origin (another local port included) cannot subscribe, while an
	// Origin-less client (the console, notch) still can — with link auth — and
	// the dashboard with its session (subprotocol swarmery.session.<token>).
	mux.HandleFunc("GET /api/ws", requireLocalOrigin(h.ws))
	// dashboard session unlock (session.go): redeem a ticket signed with the
	// link token (`swarmery open`, the notch) for the session token the
	// dashboard's writes carry. NOT behind requireLocalOrigin — it is how a
	// session is obtained — so it runs its own Origin and listener checks.
	mux.HandleFunc("POST /api/session/unlock", h.sessionUnlock)
	// …and whether the session the dashboard holds still verifies (204/401),
	// so a dead one is dropped instead of silently failing every socket.
	mux.HandleFunc("GET /api/session", h.sessionCheck)
	// …and the locked banner's "Unlock" button (session_open.go): the daemon
	// runs its own `swarmery open`, so the ticket goes to the operator's
	// browser and never to the caller. Own fence, like the unlock route.
	mux.HandleFunc("POST /api/session/open", h.sessionOpen)

	// wave C: stats
	mux.HandleFunc("GET /api/stats/today", h.statsToday)

	// parity: docs/stats/health (design-parity wave — dashboard endpoints)
	mux.HandleFunc("GET /api/health", h.health)
	mux.HandleFunc("GET /api/docs", h.listDocs)
	mux.HandleFunc("GET /api/docs/{slug}", h.getDoc)
	mux.HandleFunc("GET /api/stats/overview", h.statsOverview)

	// fusion phase 9 (Console/DX): the in-memory structured log ring
	// (internal/logbuf) for `swarmery console` / `swarmery status`. Read-only,
	// localhost-only; empty snapshot when the ring is not attached.
	mux.HandleFunc("GET /api/logs", h.logs)

	// analytics wave: interactive range analytics (analytics.go).
	mux.HandleFunc("GET /api/stats/timeseries", h.statsTimeseries)
	mux.HandleFunc("GET /api/stats/breakdown", h.statsBreakdown)
	mux.HandleFunc("GET /api/stats/matrix", h.statsMatrix)
	// verification contour v2: per-agent first-pass success rate (analytics.go).
	mux.HandleFunc("GET /api/analytics/first-pass", h.firstPassRates)
	// graft context layer phase 1: exploration share of tool calls (analytics.go).
	mux.HandleFunc("GET /api/analytics/exploration", h.analyticsExploration)
	// trajjudge phase 2: LLM-judge verdicts for a session (analytics.go).
	mux.HandleFunc("GET /api/analytics/trajectory-judgments", h.trajectoryJudgments)

	// analytics uplift: tools / skills / durations / errors.
	mux.HandleFunc("GET /api/stats/tools", h.statsTools)
	mux.HandleFunc("GET /api/stats/skills", h.statsSkills)
	mux.HandleFunc("GET /api/stats/durations", h.statsDurations)
	mux.HandleFunc("GET /api/stats/errors", h.statsErrors)

	// retro improvement loop: per-agent scorecards + friction board (retro.go);
	// phase 2 adds the artifact-backed lessons feed + estimation table.
	mux.HandleFunc("GET /api/retro/agents", h.retroAgents)
	// decision classifier (phase 9): per-question stats, mode switch, operator
	// ground truth, and a session's D2 labels.
	mux.HandleFunc("GET /api/decisions", h.decisionsSummary)
	mux.HandleFunc("PUT /api/decisions/{question}/mode", requireLocalOrigin(h.putDecisionMode))
	mux.HandleFunc("GET /api/decisions/queue", h.decisionsQueue)
	mux.HandleFunc("POST /api/decisions/{id}/ground-truth", requireLocalOrigin(h.postDecisionTruth))
	mux.HandleFunc("GET /api/decisions/labels/{uuid}", h.sessionDecisionLabels)
	// lessons from surprise (phase 14): the operator's review queue. Accept is the
	// only path by which a lesson becomes active.
	mux.HandleFunc("GET /api/lessons", h.listLessons)
	mux.HandleFunc("GET /api/lessons/generations", h.listLessonGenerations)
	mux.HandleFunc("PATCH /api/lessons/{id}", requireLocalOrigin(h.editLesson))
	mux.HandleFunc("POST /api/lessons/{id}/accept", requireLocalOrigin(h.acceptLesson))
	mux.HandleFunc("POST /api/lessons/{id}/merge", requireLocalOrigin(h.mergeLesson))
	mux.HandleFunc("POST /api/lessons/{id}/dismiss", requireLocalOrigin(h.dismissLesson))
	mux.HandleFunc("POST /api/lessons/{id}/retire", requireLocalOrigin(h.retireLesson))
	// phase 15.4: graduate an active lesson into the consumer repo's nested
	// CLAUDE.md — a commit on a NEW branch, never the checked-out one.
	mux.HandleFunc("POST /api/lessons/{id}/promote", requireLocalOrigin(h.promoteLesson))
	// phase 16: the retirement queue (proposed, never silent — confirm or keep;
	// unanswered proposals auto-retire after the documented window) and the
	// forecast calibration view (groups under 20 samples are never returned).
	// memory-engineering phase 3: the operator correction ledger, read-only.
	mux.HandleFunc("GET /api/corrections", h.listCorrections)
	mux.HandleFunc("GET /api/lessons/retirements", h.listRetirements)
	mux.HandleFunc("POST /api/lessons/retirements/{id}/confirm", requireLocalOrigin(h.confirmRetirement))
	mux.HandleFunc("POST /api/lessons/retirements/{id}/keep", requireLocalOrigin(h.keepLesson))
	mux.HandleFunc("GET /api/calibration", h.calibration)
	// mods-swarmery-link phase 10 (link_forecast.go): per-turn forecast
	// calibration + top surprises from the link's turn.forecast/turn.actual.
	mux.HandleFunc("GET /api/insights/turn-forecasts", h.turnForecasts)
	// complexity routing phase 3 (route.go): the shadow report beside the
	// calibration view (same n<20 gate) and one subject's latest decision.
	mux.HandleFunc("GET /api/route/report", h.routeReport)
	// The phase-run baseline (phasereport.go): the same table `swarmery
	// phase-report` prints, over a required from/to window.
	mux.HandleFunc("GET /api/phaseruns/report", h.phaseRunsReport)
	mux.HandleFunc("GET /api/route/decision", h.routeDecision)
	mux.HandleFunc("GET /api/retro/friction", h.retroFriction)
	// Lift a mute on one error group (a triage-made mute's verdict → undone).
	mux.HandleFunc("DELETE /api/retro/friction/mute", requireLocalOrigin(h.unmuteFrictionGroup))
	mux.HandleFunc("GET /api/retro/lessons", h.retroLessons)
	mux.HandleFunc("GET /api/retro/tasks", h.retroTasks)
	// phase 3: internal/advisor recommendations. The writes carry the same D4
	// origin hardening as every other mutating endpoint.
	// One consistent snapshot of the whole window + its deterministic digest —
	// the evidence the improver loop reads (retro_report.go). A read, like its
	// per-section neighbours, so no requireLocalOrigin.
	mux.HandleFunc("GET /api/retro/report", h.retroReport)
	// Page-level improver (retro_analysis.go): one saved, human-gated analysis
	// of the whole system per window. The writes go through requireLocalOrigin
	// like every other mutation here; the poll is a plain read.
	mux.HandleFunc("POST /api/retro/analysis", requireLocalOrigin(h.startRetroAnalysis))
	mux.HandleFunc("GET /api/retro/analysis", h.latestRetroAnalysis)
	mux.HandleFunc("PATCH /api/retro/analysis/{id}", requireLocalOrigin(h.patchRetroAnalysis))
	// The handoff into the EXISTING Planning Mode. Gated on status='accepted'.
	mux.HandleFunc("POST /api/retro/analysis/{id}/plan", requireLocalOrigin(h.planFromRetroAnalysis))
	mux.HandleFunc("GET /api/retro/recommendations", h.retroRecommendations)
	mux.HandleFunc("PATCH /api/retro/recommendations/{id}", requireLocalOrigin(h.patchRecommendation))
	mux.HandleFunc("POST /api/retro/advise", requireLocalOrigin(h.retroAdvise))
	// self-improvement phase 3: internal/improve agent-rewriter proposals
	// (improve.go). Validation is synchronous, generation async (202).
	mux.HandleFunc("POST /api/retro/recommendations/{id}/improve", requireLocalOrigin(h.improveRecommendation))
	mux.HandleFunc("POST /api/retro/agents/{agent}/improve", requireLocalOrigin(h.improveAgent))
	// read-only preview of the evidence bundle the rewriter would send the model
	// — no origin fence, it mutates nothing.
	mux.HandleFunc("GET /api/retro/agents/{agent}/evidence", h.agentEvidence)
	mux.HandleFunc("GET /api/retro/proposals", h.listProposals)
	mux.HandleFunc("POST /api/retro/proposals/{id}/retry", requireLocalOrigin(h.retryProposal))
	// self-improvement phase 4: human gate + apply/PR pipeline (apply.go).
	// PATCH decides (approved fires Apply async); the manual apply re-runs a
	// stuck-approved proposal after a gh outage. Same D4 origin hardening.
	mux.HandleFunc("PATCH /api/retro/proposals/{id}", requireLocalOrigin(h.patchProposal))
	mux.HandleFunc("POST /api/retro/proposals/{id}/apply", requireLocalOrigin(h.applyProposal))
	// harness² phase 4: advisory probe of a proposal against its promptfoo
	// suite (improve_probe.go) — a background job; never changes the proposal.
	mux.HandleFunc("POST /api/improve/proposals/{id}/probe", requireLocalOrigin(h.startProposalProbe))
	mux.HandleFunc("GET /api/improve/proposals/{id}/probes", h.listProposalProbes)

	// phase 3.5: workspaces
	mux.HandleFunc("GET /api/tasks", h.listTasks)
	mux.HandleFunc("GET /api/tasks/{id}", h.getTask)

	// fusion phase 1: task board (dispatchable queue — writes are localhost-only).
	mux.HandleFunc("GET /api/board/tasks", h.listBoardTasks)
	mux.HandleFunc("POST /api/board/tasks", requireLocalOrigin(h.createBoardTask))
	mux.HandleFunc("PATCH /api/board/tasks/{id}", requireLocalOrigin(h.patchBoardTask))
	// Permanent removal of a queue row (a task that stopped being relevant).
	// Archive keeps it on the board; this drops it. Same D4 origin hardening.
	mux.HandleFunc("DELETE /api/board/tasks/{id}", requireLocalOrigin(h.deleteBoardTask))
	// Inbox amnesty: archive every captured Triage card older than a caller-
	// supplied cutoff in one call (?dryRun counts without writing). The literal
	// segment cannot collide with the {id} routes above — those are PATCH/DELETE
	// and this is POST. Same D4 origin hardening as every other board write.
	mux.HandleFunc("POST /api/board/tasks/bulk-archive", requireLocalOrigin(h.bulkArchiveBoardTasks))

	// board redesign phase 3: the review loop — the evidence and the three exits
	// out of in_review (tasks_diff.go, tasks_review.go). The diff is a read and
	// carries no origin fence, matching every other board GET; the exits all
	// mutate (two of them destroy) and carry the same D4 hardening as the writes
	// above.
	//
	// There is deliberately NO …/verify route here: POST /api/tasks/{id}/verify
	// (below) already IS the manual re-verify trigger, with the exact preflight
	// this surface would have had to duplicate. The review UI calls that one.
	mux.HandleFunc("GET /api/board/tasks/{id}/diff", h.boardTaskDiff)
	mux.HandleFunc("POST /api/board/tasks/{id}/rerun", requireLocalOrigin(h.rerunBoardTask))
	mux.HandleFunc("POST /api/board/tasks/{id}/discard", requireLocalOrigin(h.discardBoardTask))
	mux.HandleFunc("POST /api/board/tasks/{id}/land", requireLocalOrigin(h.landBoardTask))
	mux.HandleFunc("POST /api/board/tasks/{id}/close-no-change", requireLocalOrigin(h.closeNoChangeBoardTask))

	// fusion phase 3: dispatcher control — status + pause/resume (global or
	// per-project). The pause write carries the same D4 origin hardening.
	mux.HandleFunc("GET /api/dispatch", h.getDispatch)
	mux.HandleFunc("POST /api/dispatch/pause", requireLocalOrigin(h.pauseDispatch))

	// fusion phase 6: auto-verification — manual re-run of the read-only verifier
	// for a task (the auto trigger fires from the dispatcher's exit path). 202 +
	// async seam; a headless spawn write, so the same D4 origin hardening.
	mux.HandleFunc("POST /api/tasks/{id}/verify", requireLocalOrigin(h.verifyTask))

	// fusion phase 8: planning mode — turn an idea into a plan. POST spawns a
	// headless planner run in the project dir (202 + async seam), GET reads its
	// live status, cancel aborts it. The writes carry the same D4 origin
	// hardening; POST 409s when a run is already active for the project.
	mux.HandleFunc("GET /api/projects/{id}/planning", h.getPlanning)
	mux.HandleFunc("POST /api/projects/{id}/planning", requireLocalOrigin(h.startPlanning))
	mux.HandleFunc("POST /api/projects/{id}/planning/cancel", requireLocalOrigin(h.cancelPlanning))
	// The plan dir the wizard session is writing: its file list and one file.
	mux.HandleFunc("GET /api/projects/{id}/planning/files", h.getPlanningFiles)
	mux.HandleFunc("GET /api/projects/{id}/planning/doc", h.getPlanningDoc)
	// A hand fix of one .md file at a review stop (409 outside awaiting_review).
	mux.HandleFunc("PUT /api/projects/{id}/planning/doc", requireLocalOrigin(h.putPlanningDoc))
	// interactive planning v2 (phase 2): the wizard verbs — answer the current
	// question, refine with free-form instructions, or proceed to plan writing.
	// Each resumes the planner session headlessly (startResume) and answers 202.
	mux.HandleFunc("POST /api/projects/{id}/planning/answer", requireLocalOrigin(h.answerPlanning))
	mux.HandleFunc("POST /api/projects/{id}/planning/refine", requireLocalOrigin(h.refinePlanning))
	mux.HandleFunc("POST /api/projects/{id}/planning/proceed", requireLocalOrigin(h.proceedPlanning))
	// staged wizard (SWARMERY_PLANNING_STAGES): approve the stage under review
	// (the next one starts, or the wizard finishes after phases) or return it
	// with a remark (the same stage runs again).
	mux.HandleFunc("POST /api/projects/{id}/planning/stage/approve", requireLocalOrigin(h.approvePlanningStage))
	mux.HandleFunc("POST /api/projects/{id}/planning/stage/return", requireLocalOrigin(h.returnPlanningStage))
	// decision ids (verify-not-trust phase 2): flip a question's cost-to-change.
	mux.HandleFunc("PATCH /api/planning/sessions/{id}/turns/{seq}/cost", requireLocalOrigin(h.patchPlanningTurnCost))

	// phase 2: approvals (frozen contract — docs/hooks-protocol.md).
	// All write endpoints reject foreign browser Origins (D4). The shim's
	// routes additionally require the link token (hookAuth, link.go), so
	// opening an approval needs it. Answering one (POST /api/approvals/{id})
	// is still gated only by the local Host/Origin fence, which passes a
	// request that sends no Origin: a known gap, tracked separately.
	mux.HandleFunc("POST /api/hooks/permission-request", requireLocalOrigin(hookAuth(h.hookPermissionRequest)))
	mux.HandleFunc("POST /api/hooks/stop", requireLocalOrigin(hookAuth(h.hookStop)))
	mux.HandleFunc("POST /api/approvals/{id}", requireLocalOrigin(h.resolveApproval))
	mux.HandleFunc("GET /api/approvals", h.listApprovals)
	// needs-you queue (phase 3): read-only list of every blocker on the
	// operator — approvals, questions, local-only prod deploys, sessions
	// awaiting a reply, recent failures — oldest first. See needs_you.go.
	mux.HandleFunc("GET /api/needs-you", h.needsYou)

	// swarmery link (docs/mods-link-protocol.md): the Claude Code mod's channel.
	// Bearer link-token instead of requireLocalOrigin — the mod sends no Origin,
	// so the origin fence would wave it through and prove nothing; the Host
	// fence above still applies. 503 until AttachLink (link.go).
	mux.HandleFunc("POST /api/link/events", linkAuth(h.linkEvents))
	mux.HandleFunc("GET /api/link/health", linkAuth(h.linkHealth))
	// link control channel (link_commands.go): the mod long-polls its
	// session's commands and acks them behind the same token; the SPA queues
	// them behind the origin fence. 503 until AttachLinkCommands.
	mux.HandleFunc("GET /api/link/commands", linkAuth(h.linkCommandsWait))
	mux.HandleFunc("POST /api/link/commands/{id}/ack", linkAuth(h.linkCommandAck))
	// link approvals channel (link_permission.go): the mod asks from its
	// tool.check hook and polls the decision, on the same permission_requests
	// rows as the shim above. 503 until AttachLink, and while approvals are
	// not attached.
	mux.HandleFunc("POST /api/link/permission", linkAuth(h.linkPermissionOpen))
	mux.HandleFunc("GET /api/link/permission/{id}", linkAuth(h.linkPermissionWait))
	mux.HandleFunc("DELETE /api/link/permission/{id}", linkAuth(h.linkPermissionCancel))
	mux.HandleFunc("POST /api/sessions/{id}/link/stop", requireLocalOrigin(h.linkSessionStop))
	mux.HandleFunc("POST /api/sessions/{id}/link/prompt", requireLocalOrigin(h.linkSessionPrompt))
	mux.HandleFunc("POST /api/sessions/link/bulk-prompt", requireLocalOrigin(h.linkBulkPrompt))
	// Turns the mod's control option on for the session's account (link_enable.go).
	mux.HandleFunc("POST /api/sessions/{id}/link/enable-control", requireLocalOrigin(h.linkEnableControl))
	// link swarm (link_swarm.go): sessions' send/receive traffic and live file
	// claims, read-only; the relay queues a `message` command for the SENDING
	// session's mod behind the origin fence.
	mux.HandleFunc("POST /api/sessions/{id}/link/message", requireLocalOrigin(h.linkSessionMessage))
	mux.HandleFunc("GET /api/swarm/messages", h.swarmMessages)
	mux.HandleFunc("GET /api/swarm/claims", h.swarmClaims)
	// plan in the terminal (link_plan.go, decision D5): the daemon owns plan
	// state and its parser, the mod draws. Same token, same 503.
	mux.HandleFunc("GET /api/link/plan", linkAuth(h.linkPlanGet))
	mux.HandleFunc("POST /api/link/plan/select", linkAuth(h.linkPlanSelect))
	mux.HandleFunc("POST /api/link/plan/tick", linkAuth(h.linkPlanTick))
	mux.HandleFunc("POST /api/link/plan/run", linkAuth(h.linkPlanRun))
	mux.HandleFunc("POST /api/link/plan/drift", linkAuth(h.linkPlanDrift))

	// process liveness + kill (phase 4 step-07+)
	mux.HandleFunc("POST /api/hooks/session-start", requireLocalOrigin(hookAuth(h.hookSessionStart)))
	mux.HandleFunc("POST /api/sessions/{id}/kill", requireLocalOrigin(h.KillSession))
	// graceful stop — ends the session as 'completed', not 'killed'; also the
	// only way to close a zombie row with no known PID.
	mux.HandleFunc("POST /api/sessions/{id}/stop", requireLocalOrigin(h.StopSession))
	// soft-hide a session from the list (reversible; row + transcript kept).
	mux.HandleFunc("DELETE /api/sessions/{id}", requireLocalOrigin(h.hideSession))
	// partial update (ops-hygiene): today only {outcome} — see session_patch.go.
	mux.HandleFunc("PATCH /api/sessions/{id}", requireLocalOrigin(h.patchSession))

	// session message: resume an idle/completed conversation headlessly
	// (`claude -r <uuid> -p`) — see internal/api/session_message.go. Same D4
	// origin hardening as the other write endpoints; live sessions are rejected.
	mux.HandleFunc("POST /api/sessions/{id}/message", requireLocalOrigin(h.PostSessionMessage))
	mux.HandleFunc("POST /api/sessions/{id}/message/cancel", requireLocalOrigin(h.CancelSessionMessage))

	// phase 4: system — read-only registry surface over the sysscan tables
	// (step-05). GET only; every write flow is Stage 2.
	mux.HandleFunc("GET /api/system/summary", h.systemSummary)
	mux.HandleFunc("GET /api/system/agents", h.listSystemAgents)
	mux.HandleFunc("GET /api/system/agents/{id}", h.getSystemAgent)
	mux.HandleFunc("GET /api/system/agents/{id}/history", h.getSystemAgentHistory)
	mux.HandleFunc("GET /api/system/agents/{id}/versions/{v}", h.getSystemAgentVersion)
	mux.HandleFunc("GET /api/system/agents/{id}/diff", h.diffSystemAgent)
	mux.HandleFunc("GET /api/system/skills", h.listSystemSkills)
	mux.HandleFunc("GET /api/system/skills/{id}", h.getSystemSkill)
	mux.HandleFunc("GET /api/system/skills/{id}/versions/{v}", h.getSystemSkillVersion)
	mux.HandleFunc("GET /api/system/skills/{id}/diff", h.diffSystemSkill)
	mux.HandleFunc("GET /api/system/hooks", h.listSystemHooks)
	mux.HandleFunc("GET /api/system/commands", h.listSystemCommands)
	mux.HandleFunc("GET /api/system/overlays", h.listSystemOverlays)
	// mods audit (mods.go): the cached `claude plugin validate` result per mod.
	// Rescan re-runs the validator — a CLI spawn — so it is local-origin only.
	mux.HandleFunc("GET /api/system/mods", h.listSystemMods)
	mux.HandleFunc("GET /api/system/mods/{id}", h.getSystemMod)
	mux.HandleFunc("POST /api/system/mods/rescan", requireLocalOrigin(h.rescanSystemMods))

	// worktree janitor inventory (worktrees.go): live checkouts + the sweep
	// journal. Read-only on purpose — the janitor owns the decision, this shows
	// what it decided.
	mux.HandleFunc("GET /api/worktrees", h.listWorktrees)
	// worktree cleanup (worktree_cleanup.go): the operator's click on the
	// Needs-you card, the ONLY way a keep-unmerged worktree is removed, salvage
	// branch first. Local-origin only: it deletes checkouts.
	mux.HandleFunc("POST /api/worktree-cleanup/{id}/apply", requireLocalOrigin(h.applyWorktreeCleanup))
	// promotion & drift detector — read-only analysis over the registry
	// (system_insights.go). Display-only: promotion stays a manual flow.
	mux.HandleFunc("GET /api/system/insights", h.systemInsights)
	mux.HandleFunc("GET /api/system/skill-audit/report", h.systemSkillAuditReport)

	// phase 4: system, Stage 2 write surface (step-09) — agents/skills PUT +
	// rollback through internal/sysedit. Same D4 origin hardening as the
	// approvals write endpoints. Deletes are step-11.
	mux.HandleFunc("PUT /api/system/agents/{id}", requireLocalOrigin(h.putSystemAgent))
	mux.HandleFunc("POST /api/system/agents/{id}/rollback", requireLocalOrigin(h.rollbackSystemAgent))
	mux.HandleFunc("PUT /api/system/skills/{id}", requireLocalOrigin(h.putSystemSkill))
	mux.HandleFunc("POST /api/system/skills/{id}/rollback", requireLocalOrigin(h.rollbackSystemSkill))
	// step-10: hooks toggle/edit — the only settings.json write surface.
	mux.HandleFunc("POST /api/system/hooks/{id}/toggle", requireLocalOrigin(h.toggleSystemHook))
	mux.HandleFunc("PUT /api/system/hooks/{id}", requireLocalOrigin(h.updateSystemHook))
	// step-11: agent create (canonical template, O_EXCL through sysedit) +
	// soft delete (file → config-backups, deleted=1) + restore.
	mux.HandleFunc("POST /api/system/agents", requireLocalOrigin(h.createSystemAgent))
	mux.HandleFunc("DELETE /api/system/agents/{id}", requireLocalOrigin(h.deleteSystemAgent))
	mux.HandleFunc("POST /api/system/agents/{id}/restore", requireLocalOrigin(h.restoreSystemAgent))

	// global search: FTS5 over turns.text (migration 0012) + LIKE groups for
	// sessions/files/projects — powers the Cmd+K command palette.
	mux.HandleFunc("GET /api/search", h.search)
	mux.HandleFunc("GET /api/files/sessions", h.fileSessions)
	// files two or more live sessions touched inside ?hours= — the
	// shared-checkout collision banner on the sessions list (visibility only).
	mux.HandleFunc("GET /api/files/contention", h.fileContention)

	// tool dashboards (step 02): sidebar feed + fenced serena process control
	// (tools_dash.go). The POSTs carry the same D4 origin hardening as every
	// other mutating endpoint; the roots fence lives in the handler.
	mux.HandleFunc("GET /api/tools", h.toolsDash)
	mux.HandleFunc("POST /api/projects/{id}/serena/start", requireLocalOrigin(h.serenaStart))
	mux.HandleFunc("POST /api/projects/{id}/serena/stop", requireLocalOrigin(h.serenaStop))
	// tool dashboards (step 03): same-origin embedding surfaces (tools_embed.go)
	// — serena reverse proxy (incl. ws upgrade; start/stop above stay more
	// specific and win) + the graphify/architecture static jails. The jails
	// register method-less so the handler can 405 non-GET/HEAD itself: a
	// "GET …" pattern would let other methods fall through to the "/" SPA
	// catch-all instead. The proxy relays any method to serena's own API, which
	// has state-changing endpoints, so every non-read (and any upgrade) carries
	// the D4 origin fence; GET/HEAD stay unfenced like every other read.
	mux.HandleFunc("/api/projects/{id}/serena/{rest...}", requireLocalOriginUnlessRead(h.serenaProxy))
	mux.HandleFunc("/api/projects/{id}/graphify/{rest...}", h.graphifyStatic)
	mux.HandleFunc("/api/projects/{id}/architecture/{rest...}", h.architectureStatic)
	// More specific than the static jail, so POST …/rebuild wins over {rest...}.
	mux.HandleFunc("POST /api/projects/{id}/architecture/rebuild", requireLocalOrigin(h.architectureRebuild))
	// Same deal for …/blast — a literal segment beats {rest...}, so the jail
	// never gets a chance to look for a FILE called "blast" in architecture-out
	// and 404 it. Registered method-less (like the jail) so the handler can
	// answer 405 itself instead of letting a POST fall through to the SPA.
	mux.HandleFunc("/api/projects/{id}/architecture/blast", h.architectureBlast)

	// control-plane v2: notifications & auto-approve rules. Writes carry the
	// same D4 origin hardening as every other mutating endpoint; evaluation
	// happens inside approvals.Service.Open, never here.
	mux.HandleFunc("GET /api/approval-rules", h.listApprovalRules)
	mux.HandleFunc("POST /api/approval-rules", requireLocalOrigin(h.createApprovalRule))
	mux.HandleFunc("PATCH /api/approval-rules/{id}", requireLocalOrigin(h.patchApprovalRule))
	mux.HandleFunc("DELETE /api/approval-rules/{id}", requireLocalOrigin(h.deleteApprovalRule))

	// fusion phase 7: routines (scheduled automation). CRUD + manual run +
	// run history carry the same D4 origin hardening as every other mutating
	// endpoint; the WEBHOOK trigger is the sole exception — it is meant for
	// external callers, so it is token-gated (constant-time compare, 404 on any
	// miss) instead of origin-fenced.
	mux.HandleFunc("GET /api/routines", h.listRoutines)
	mux.HandleFunc("POST /api/routines", requireLocalOrigin(h.createRoutine))
	mux.HandleFunc("PATCH /api/routines/{id}", requireLocalOrigin(h.patchRoutine))
	mux.HandleFunc("DELETE /api/routines/{id}", requireLocalOrigin(h.deleteRoutine))
	mux.HandleFunc("POST /api/routines/{id}/run", requireLocalOrigin(h.runRoutine))
	mux.HandleFunc("GET /api/routines/{id}/runs", h.listRoutineRuns)
	mux.HandleFunc("POST /api/hooks/routine/{id}/{token}", h.hookRoutine)

	// inbox triage agent: recorded single-flight triage runs + their verdicts.
	// Start and undo are mutating, so they carry the D4 origin fence; every
	// route answers 503 until the daemon attaches the service.
	mux.HandleFunc("POST /api/triage/runs", requireLocalOrigin(h.startTriageRun))
	mux.HandleFunc("GET /api/triage/runs", h.listTriageRuns)
	mux.HandleFunc("GET /api/triage/runs/active", h.activeTriageRun)
	mux.HandleFunc("GET /api/triage/runs/{id}", h.getTriageRun)
	mux.HandleFunc("GET /api/triage/verdicts", h.listTriageVerdicts)
	mux.HandleFunc("POST /api/triage/verdicts/{id}/undo", requireLocalOrigin(h.undoTriageVerdict))
	// accept a suggestion (claim-first); accept-all is a literal path and never
	// matches the {id}/accept pattern (different segment count).
	mux.HandleFunc("POST /api/triage/verdicts/accept-all", requireLocalOrigin(h.acceptAllTriageVerdicts))
	mux.HandleFunc("POST /api/triage/verdicts/{id}/accept", requireLocalOrigin(h.acceptTriageVerdict))
	mux.HandleFunc("GET /api/triage/audit", h.getTriageAudit)

	// fusion phase 11: permission presets — a project's human-readable policy
	// (unrestricted | approval-required | locked-down + per-category overrides)
	// compiled into managed auto-approve rules. GET reads the effective policy;
	// PUT sets it (D4 origin-fenced; escalations gated behind confirm → 428).
	mux.HandleFunc("GET /api/projects/{id}/permission-preset", h.getPermissionPreset)
	mux.HandleFunc("PUT /api/projects/{id}/permission-preset", requireLocalOrigin(h.putPermissionPreset))

	// fusion phase 10: epic rollups + plan-doc editor. A workspace plan IS an
	// epic; GET lists epics (workspace tasks with parsed plan/ phases) + their
	// checkbox rollups; the docs GET/PUT/PATCH read/edit/checkbox-flip the plan
	// markdown, path-confined to that task's plan/ dir. The writes carry the same
	// D4 origin hardening as every other mutating endpoint.
	// plans-page-lifecycle phase 1: lifecycle actions (pause|resume|archive|
	// restore) as workspace file operations + a plan_updated WS publish.
	// NOTE: POST /activate was removed in interactive-planning-v2 phase 4 —
	// Board is exclusively for tasks created on the board; phase 5 adds a direct
	// phase-run mechanism. Route is intentionally absent (→ 404).
	mux.HandleFunc("GET /api/epics", h.listEpics)
	mux.HandleFunc("POST /api/epics/{taskId}/lifecycle", requireLocalOrigin(h.epicLifecycle))
	// Plan state (SWARMERY_PLAN_BRANCH_MODE; plan_pr.go): open the plan's PR
	// (the retry of the wizard's third-stage approve), refresh the mirror of the
	// default branch. Both 404 with the setting off.
	mux.HandleFunc("POST /api/epics/{taskId}/plan-pr", requireLocalOrigin(h.postPlanPR))
	mux.HandleFunc("POST /api/epics/{taskId}/plan-mirror/refresh", requireLocalOrigin(h.refreshPlanMirror))
	// The record of a merged plan (plan_record.go, SC-21): the files waiting for
	// the default branch and the record PR; "Send edits" flushes them.
	mux.HandleFunc("GET /api/epics/{taskId}/plan-record", h.getPlanRecord)
	mux.HandleFunc("POST /api/epics/{taskId}/plan-record/flush", requireLocalOrigin(h.flushPlanRecord))
	mux.HandleFunc("GET /api/epics/{taskId}/decisions", h.getEpicDecisions)
	mux.HandleFunc("GET /api/epics/{taskId}/evidence", h.getEpicEvidence)
	// verify-not-trust phase 4: answer a guard decision (answered on the phase).
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}", requireLocalOrigin(h.answerPhaseDecision))
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/needs/{index}", requireLocalOrigin(h.markAccessNeed))
	// Plan autopilot (autopilot.go): the plan's switch and its open decisions as
	// an orchestrated run may answer them, and that run's one way to answer.
	mux.HandleFunc("GET /api/epics/{taskId}/autopilot", h.getAutopilot)
	mux.HandleFunc("PUT /api/epics/{taskId}/autopilot", requireLocalOrigin(h.putAutopilot))
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/autopilot", requireLocalOrigin(h.answerDecisionAutopilot))
	mux.HandleFunc("GET /api/epics/{taskId}/docs", h.getPlanDoc)
	mux.HandleFunc("GET /api/epics/{taskId}/files", h.getPlanFiles)
	mux.HandleFunc("PUT /api/epics/{taskId}/docs", requireLocalOrigin(h.putPlanDoc))
	mux.HandleFunc("PATCH /api/epics/{taskId}/docs", requireLocalOrigin(h.patchPlanDoc))
	// The "In plain words" tabs (plain.go): GET serves a cached retelling, POST
	// generates one with a headless run when it is missing.
	mux.HandleFunc("GET /api/epics/{taskId}/plain", h.getPlain)
	mux.HandleFunc("POST /api/epics/{taskId}/plain", requireLocalOrigin(h.postPlain))
	// Which terminal sessions have this plan open (link_plan.go) — a plain read.
	mux.HandleFunc("GET /api/epics/{taskId}/terminal-sessions", h.terminalSessions)
	// interactive planning v2 phase 5: run ONE plan phase headlessly in an
	// isolated worktree straight from its phase doc (no board task). 503 until
	// AttachPhaseRun wires the service.
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/run", requireLocalOrigin(h.runPhase))
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/run/cancel", requireLocalOrigin(h.cancelPhaseRun))
	// "Verify again" (phase_reverify.go): grade a finished phase's existing run
	// branch with the read-only verifier — no executor, nothing a run owns changes.
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/verify", requireLocalOrigin(h.reverifyPhase))
	// "Check test-first" (phase_tdd_check.go): run the deterministic test-first
	// check on a phase that carries no verdict, without a decision to answer.
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/tdd-check", requireLocalOrigin(h.checkPhaseTDD))
	// Accept an inconclusive verdict with a reason (phase_verify_accept.go): writes
	// only the acceptance beside the verdict, never the verdict itself.
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/verify/accept", requireLocalOrigin(h.acceptPhaseVerify))
	// Open a follow-up phase for a merged-before-verdict phase
	// (phase_follow_up.go): moves the named criteria into a new phase at the
	// end of the plan and marks this one done so its dependents release.
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/follow-up", requireLocalOrigin(h.createPhaseFollowUp))
	// Why a run achieved nothing (derived outcome + deterministic blockers), and
	// the escape hatch for the branch-dirty 409 the run endpoint returns.
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/diagnosis", h.phaseDiagnosis)
	// The one answer per phase (phase_state.go): one blocker, one next action and
	// whether it can be taken now; and the close-phase action for a phase whose
	// work already reached the default branch by another road.
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/state", h.getPhaseState)
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/close", requireLocalOrigin(h.closePhase))
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/skip", requireLocalOrigin(h.skipPhase))
	mux.HandleFunc("DELETE /api/epics/{taskId}/phases/{phaseId}/branch", requireLocalOrigin(h.deletePhaseRunBranch))
	// Plan 098 D-3: resolve a leftover worktree that refuses the next run (cannot-stack).
	// Local origin only, and no link route — an orchestrator never resolves it (D-7).
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/worktree/resolve", requireLocalOrigin(h.resolvePhaseWorktree))
	// Phase landing (phase_landing.go): the Review screen's evidence for a finished
	// run, and the push / push+PR exit. Land is the only one that mutates.
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/review", h.getPhaseReview)
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/land", requireLocalOrigin(h.landPhase))
	// The review stage's rows (reviews.go): a phase's own reviews, the plan branch
	// reviews the Inbox lists, and their acknowledgement.
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/reviews", h.listPhaseReviews)
	// Review findings as data (migration 0123): the doc's kind: review rounds.
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/findings", h.listPhaseFindings)
	// The files the phase's run actually changed (epics_phase_files.go,
	// learning loop phase 12's actuals or a live diff): the Forecast and
	// actual tab's files row and file list.
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/files", h.getPhaseFiles)
	mux.HandleFunc("GET /api/reviews", h.listReviews)
	// Review handovers by cause — spec | executor | incomplete — overall, per
	// project and per plan (reviews_handovers.go, migration 0145).
	mux.HandleFunc("GET /api/reviews/handovers", h.reviewHandovers)
	mux.HandleFunc("GET /api/reviews/{id}/shots/{name}", h.liveShot)
	mux.HandleFunc("POST /api/reviews/{id}/ack", requireLocalOrigin(h.ackReview))
	// Read the phase's change-request status now (phase_landing_refresh.go) — the
	// manual twin of the daemon's landpoll ticker.
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/landing/refresh", requireLocalOrigin(h.refreshPhaseLanding))
	// Reopen a finished phase (phase_reopen.go): ledger row + untick the named
	// criteria in the doc; the GET serves the history and the ticked labels.
	mux.HandleFunc("POST /api/epics/{taskId}/phases/{phaseId}/reopen", requireLocalOrigin(h.reopenPhase))
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/reopens", h.listPhaseReopens)
	// Where the phase's agent said it changed course (workaround_hits.go) — a
	// plain read; the epic payload carries the same list per phase.
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/workaround-hits", h.listWorkaroundHits)
	// The cleanup action behind phasediag's orphan-branch blocker: a swarm/phase-<id>
	// branch whose id matches no phase row — work stranded under a previous id
	// generation, which the phase-scoped route above structurally cannot name. Kept a
	// SIBLING route so that route stays incapable of naming an arbitrary branch.
	mux.HandleFunc("DELETE /api/epics/{taskId}/orphan-branch", requireLocalOrigin(h.deleteOrphanBranch))
	// Its keep-the-work twin (orphan_land.go): push the same branch and open a
	// change request, through the same resolveOrphanBranch gate.
	mux.HandleFunc("POST /api/epics/{taskId}/orphan-branch/land", requireLocalOrigin(h.landOrphanBranch))
	// Plan runs: hand the WHOLE plan to one agent (one headless session driving
	// core's run-plan skill), state on plan_runs. 503 until AttachPlanRun wires
	// the service.
	mux.HandleFunc("POST /api/epics/{taskId}/run", requireLocalOrigin(h.runPlan))
	mux.HandleFunc("POST /api/epics/{taskId}/run/cancel", requireLocalOrigin(h.cancelPlanRun))
	// plan-revision phase 3: staged plan revisions — start a revise wizard,
	// list a task's revision history, render one revision's live diffs, and
	// decide it (apply/reject). Writes carry the same D4 origin hardening;
	// everything serves 503 until AttachPlanning wires the service.
	mux.HandleFunc("POST /api/epics/{taskId}/revisions", requireLocalOrigin(h.startRevision))
	mux.HandleFunc("GET /api/epics/{taskId}/revisions", h.listRevisions)
	mux.HandleFunc("GET /api/revisions/{revisionId}", h.getRevision)
	mux.HandleFunc("POST /api/revisions/{revisionId}/apply", requireLocalOrigin(h.applyRevision))
	mux.HandleFunc("POST /api/revisions/{revisionId}/reject", requireLocalOrigin(h.rejectRevision))
	// The escape hatch for the branch-dirty 409 POST /run returns — the plan-level
	// twin of the phase branch delete above.
	mux.HandleFunc("DELETE /api/epics/{taskId}/branch", requireLocalOrigin(h.deletePlanRunBranch))

	// fusion phase 13: playbooks — selectable execution recipes. GET lists the
	// registry (built-ins overlaid by a project's own files); the duplicate POST
	// copies a built-in's markdown into the project so its prompts become editable
	// (O_EXCL → 409 on repeat). The write carries the same D4 origin hardening.
	mux.HandleFunc("GET /api/playbooks", h.listPlaybooks)
	mux.HandleFunc("POST /api/projects/{id}/playbooks/{name}/duplicate", requireLocalOrigin(h.duplicatePlaybook))

	// fusion phase 12: memory surface — the project's durable memory (CLAUDE.md,
	// Claude Code auto-memory, serena memories) made listable/readable/editable.
	// The PUT carries the same D4 origin hardening as every other mutating
	// endpoint; the traversal fence + versioned backup live in memory.go. GET
	// .../memory/file is more specific than .../memory so it wins the match.
	mux.HandleFunc("GET /api/projects/{id}/memory", h.listMemory)
	mux.HandleFunc("GET /api/projects/{id}/memory/file", h.getMemoryFile)
	// memory-engineering phase 1: the stale-fact lint — auto-memory lines that
	// claim a PR is open when the project's git history carries its merge.
	// Read-only; the same report `swarmery memory lint` prints and R13 fires on.
	mux.HandleFunc("GET /api/projects/{id}/memory/lint", h.lintMemory)
	mux.HandleFunc("PUT /api/projects/{id}/memory/file", requireLocalOrigin(h.putMemoryFile))

	// Source browser (source.go): the project's checkouts, one directory level,
	// one file, one file's diff. Read-only and operator-only; secret files are
	// listed by name, their content and diff never served.
	mux.HandleFunc("GET /api/projects/{id}/source/roots", requireDashboardSession(h.sourceRoots))
	mux.HandleFunc("GET /api/projects/{id}/source/tree", requireDashboardSession(h.sourceTree))
	mux.HandleFunc("GET /api/projects/{id}/source/file", requireDashboardSession(h.sourceFile))
	mux.HandleFunc("GET /api/projects/{id}/source/diff", requireDashboardSession(h.sourceDiff))
	// agent-memory phase 3: consolidate the always-loaded auto-memory index.
	// Not project-scoped — the handle is the auto-memory DIRECTORY, and the
	// fence checks it against every registered project's root. dry_run is the
	// default; only an explicit dry_run=0 moves files (under one backup).
	mux.HandleFunc("POST /api/memory/consolidate", requireLocalOrigin(h.consolidateMemory))

	// fusion phase 14: analytics uplift — Command-Center adoptions our store
	// already backs (stats_uplift.go): autonomy ratio, productivity
	// (LOC/languages/durations/hours-saved-ESTIMATE), the SDLC funnel snapshot,
	// and the per-playbook rollup (degrades to an empty list pre-Phase-13). All
	// read-only, range-scoped by the shared ?project= filter. Plus /api/usage —
	// a provider array: the operator's LIVE Claude subscription windows (read via
	// internal/usage; the earlier "OAuth is out of policy" call is reversed, see
	// that package's doc) plus an optional telemetry-estimate card when
	// SWARMERY_USAGE_LIMITS is set. /api/usage is unscoped (quota is global).
	mux.HandleFunc("GET /api/stats/autonomy", h.statsAutonomy)
	mux.HandleFunc("GET /api/stats/productivity", h.statsProductivity)
	mux.HandleFunc("GET /api/stats/funnel", h.statsFunnel)
	mux.HandleFunc("GET /api/stats/playbooks", h.statsPlaybooks)
	mux.HandleFunc("GET /api/usage", h.usage)

	// …plus the two POSTs that CONNECT an account whose credential the daemon
	// cannot read on its own (usage_login.go) — the macOS non-default case. The
	// browser does the authorization; the daemon holds the PKCE verifier and
	// exchanges the pasted code. Same D4 origin hardening as every other write.
	// The DELETE undoes exactly that: it removes swarmery's OWN store file for
	// the account and never the CLI's credential sources.
	mux.HandleFunc("POST /api/usage/accounts/{account}/login/start", requireLocalOrigin(h.usageLoginStart))
	mux.HandleFunc("POST /api/usage/accounts/{account}/login/complete", requireLocalOrigin(h.usageLoginComplete))
	mux.HandleFunc("DELETE /api/usage/accounts/{account}/login", requireLocalOrigin(h.usageLoginDisconnect))

	// multi-account: the accounts THEMSELVES (accounts.go), as opposed to the
	// swarmery-side quota credential the three routes above manage. Provisioning
	// creates a config dir and nothing else — the login is delegated to the
	// `claude` CLI via the loginCommand the POST returns, because the phase-1
	// spike measured that the CLI owns that credential and deletes any file a
	// second writer leaves behind. Same D4 origin hardening on the two
	// state-changing routes; the list is read-only and unfenced like /api/usage.
	// Per-project binding lives under the projects tree, next to .../plugins.
	mux.HandleFunc("GET /api/accounts", h.listAccounts)
	mux.HandleFunc("POST /api/accounts", requireLocalOrigin(h.createAccount))
	mux.HandleFunc("DELETE /api/accounts/{account}", requireLocalOrigin(h.deleteAccount))
	// The explicit operator re-check: the ONLY route that runs the readiness
	// probe (accounts.go — the list endpoint serves the stored verdict and
	// never spawns a process). Single-flight per account; same D4 origin
	// hardening because it spends a CLI invocation and writes the verdict row.
	mux.HandleFunc("POST /api/accounts/{account}/probe", requireLocalOrigin(h.probeAccountHandler))
	// The account circuit breaker (alerts.go). GET /api/alerts is the read side:
	// the unresolved findings the operator must act on — today an open breaker —
	// which the Inbox renders as its `alert` kind; read-only and unfenced. The
	// resume POST is "Probe & resume": it runs BOTH probe stages (the second one
	// is a real model call) and closes the breaker only when the account can run
	// again — same D4 origin hardening, because it spends a CLI invocation and
	// re-opens admission for the account.
	mux.HandleFunc("GET /api/alerts", h.listAlerts)
	mux.HandleFunc("POST /api/accounts/{account}/breaker/resume", requireLocalOrigin(h.resumeAccountBreaker))
	mux.HandleFunc("GET /api/projects/{id}/account", h.projectAccount)
	mux.HandleFunc("PUT /api/projects/{id}/account", requireLocalOrigin(h.putProjectAccount))

	// fusion phase 17: agent hub — agent-centric READ-ONLY aggregation over the
	// registry + retro scorecards + analytics cost + sessions (agent_hub.go).
	// Two GETs, no new tables, no new write paths: the roster and the per-agent
	// profile bundle. Definition editing stays on the existing versioned System
	// write surface (/api/system/agents/{id} + rollback) — the Hub UI calls it.
	mux.HandleFunc("GET /api/agents/hub", h.agentsHub)
	mux.HandleFunc("GET /api/agents/{id}/hub", h.agentHub)

	// fusion phase 15: embedded terminal — a PTY bridged over a WebSocket
	// (internal/term). NOT part of the frozen event bus (/api/ws): a separate
	// PTY socket, no new bus message types. The origin gate is STRICTER than
	// requireLocalOrigin (an absent Origin is rejected — browser-only), and the
	// ?cwd allow-list (registered project path OR live worktree_path) lives in
	// term.go; both run before the upgrade.
	mux.HandleFunc("GET /api/term/ws", h.term)

	// Phase 4 (registry + reattach): the open-terminal roster and explicit
	// close. requireLocalOrigin — the same fence every other daemon-only
	// list/write carries, NOT the ws upgrade's stricter dashboard-session
	// gate (session.go); the terminal's own Attach/Detach security still
	// runs entirely inside the ws upgrade above.
	mux.HandleFunc("GET /api/term/sessions", requireLocalOrigin(h.listTermSessions))
	mux.HandleFunc("DELETE /api/term/sessions/{id}", requireLocalOrigin(h.deleteTermSession))

	// fusion phase 18: system hub — the catalog-wide extension of the agent-hub
	// pattern grouped by ROLE (system_hub.go). Aggregation over the existing
	// registry + events telemetry + config-lint; NO new tables. The per-type
	// {id}/hub profile routes are more specific than the plain GET
	// /api/system/{skills|hooks|commands}/{id} rows above, so the mux prefers
	// them. The ONE new write is template copy-to-project: requireLocalOrigin,
	// O_EXCL → 409, path-traversal fenced in the handler.
	mux.HandleFunc("GET /api/system/hub/summary", h.systemHubSummary)
	mux.HandleFunc("GET /api/system/skills/{id}/hub", h.skillHub)
	mux.HandleFunc("GET /api/system/hooks/{id}/hub", h.hookHub)
	mux.HandleFunc("GET /api/system/commands/{id}/hub", h.commandHub)
	mux.HandleFunc("GET /api/system/templates", h.listSystemTemplates)
	mux.HandleFunc("GET /api/system/templates/{name}", h.getSystemTemplate)
	mux.HandleFunc("POST /api/system/templates/{name}/copy", requireLocalOrigin(h.copySystemTemplate))

	// connectors (mcp servers): see + add/remove the MCP servers Claude Code
	// has configured, read through internal/mcpcfg (which shells to `claude mcp
	// …` with an argv-slice, test-isolated runner). GET is the read feed; the
	// add/remove writes carry the same D4 origin hardening as every other
	// mutating endpoint. {name} is decoded by the mux so space/colon names
	// round-trip.
	mux.HandleFunc("GET /api/connectors", h.connectors)
	mux.HandleFunc("POST /api/connectors", requireLocalOrigin(h.addConnector))
	mux.HandleFunc("DELETE /api/connectors/{name}", requireLocalOrigin(h.removeConnector))

	// shared resource pool: the settings store (internal/poolcfg) — values in
	// force with their source, one-key writes and resets, the change log and
	// the machine's recommended preset (resource_pool.go). EVERY route, reads
	// included, is behind requireDashboardSession: the operator's dashboard
	// only, never link auth, which an agent session may hold through
	// `swarmery api`. A pool route added later must carry the same fence.
	mux.HandleFunc("GET /api/resource-pool", requireDashboardSession(h.getResourcePool))
	mux.HandleFunc("GET /api/resource-pool/settings", requireDashboardSession(h.getResourceSettings))
	mux.HandleFunc("GET /api/resource-pool/settings/log", requireDashboardSession(h.getResourceSettingsLog))
	mux.HandleFunc("GET /api/resource-pool/settings/recommended", requireDashboardSession(h.getResourceRecommended))
	mux.HandleFunc("POST /api/resource-pool/settings/recommended", requireDashboardSession(h.applyResourceRecommended))
	mux.HandleFunc("PUT /api/resource-pool/settings/{key}", requireDashboardSession(h.putResourceSetting))
	mux.HandleFunc("DELETE /api/resource-pool/settings/{key}", requireDashboardSession(h.deleteResourceSetting))

	// the heavy-command lease (Phase 4, heavy-command-lease): an agent session
	// asking for workers while a command runs, authenticated the same way
	// `swarmery api`/the hooks are (requireLocalOrigin: link auth with no
	// Origin, or the daemon's own dashboard session). Unlike /api/resource-pool
	// this family IS callable from inside a session — it is what the cpu-cap
	// shim calls through `swarmery lease`.
	mux.HandleFunc("POST /api/lease/acquire", requireLocalOrigin(h.leaseAcquire))
	mux.HandleFunc("POST /api/lease/release", requireLocalOrigin(h.leaseRelease))

	// updating a source-built daemon from main (daemon_update.go). It runs new
	// code on this machine: the operator's dashboard only, reads included.
	mux.HandleFunc("GET /api/daemon/update", requireDashboardSession(h.getDaemonUpdate))
	mux.HandleFunc("POST /api/daemon/update/check", requireDashboardSession(h.checkDaemonUpdate))
	mux.HandleFunc("POST /api/daemon/update", requireDashboardSession(h.startDaemonUpdate))

	// host metrics (phase-2-host-metrics-api): how much of the machine
	// Swarmery itself uses right now, and how much is free. Same fence as
	// the pool routes above — the operator's dashboard only.
	mux.HandleFunc("GET /api/system/resources", requireDashboardSession(h.getSystemResources))
	// …and the child processes the daemon itself started, per call site
	// (debug_spawns.go, internal/spawncount) — the load simulator's spawn
	// rates. Same fence: the operator's dashboard only.
	mux.HandleFunc("GET /api/debug/spawns", requireDashboardSession(h.debugSpawns))

	// daemon settings (internal/settings): every SWARMERY_* key the daemon
	// reads with its value in force, one-key writes and resets of the editable
	// ones, the change log, and the read-only project/phase catalogue
	// (daemon_settings.go). Same fence as the pool: EVERY route, reads included,
	// is behind requireDashboardSession — this is a write path to daemon config.
	mux.HandleFunc("GET /api/settings/daemon", requireDashboardSession(h.getDaemonSettings))
	mux.HandleFunc("GET /api/settings/daemon/log", requireDashboardSession(h.getDaemonSettingsLog))
	mux.HandleFunc("PUT /api/settings/daemon/{env}", requireDashboardSession(h.putDaemonSetting))
	mux.HandleFunc("DELETE /api/settings/daemon/{env}", requireDashboardSession(h.deleteDaemonSetting))
	mux.HandleFunc("GET /api/settings/catalog", requireDashboardSession(h.getSettingsCatalog))
}
