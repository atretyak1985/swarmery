// ============================================================================
// FROZEN API CONTRACT — swarmery control plane
// ============================================================================
// Single source of truth for all API response shapes, generated from the Go
// DTO structs in internal/api/handlers.go (field names match the JSON tags
// exactly). Frozen at the step-05 quality gate before the parallel wave;
// updated ONCE at step-10 integration with the accepted contract requests
// (Turn.model, event_appended {sessionId, event}) — see web/CONTRACT-REQUESTS.md.
//
// DO NOT EDIT on branch agents' worktrees. Contract change requests go to
// web/CONTRACT-REQUESTS.md and are resolved at integration.
// ============================================================================

// --- Enum-like unions (documented value sets from the DB schema) ------------

/** sessions.status — ingest emits active|idle|completed; waiting_approval|killed come from
 * hooks/kill; awaiting_reply from the status ticker (an interactive session that ended its
 * turn and waits for the operator's typed reply). */
export type SessionStatus =
  | 'active'
  | 'waiting_approval'
  | 'awaiting_reply'
  | 'idle'
  | 'completed'
  | 'killed';

/** sessions.proc_state — null when PID is unknown (remote machine / no hook).
 * 'detached': the process is stopped with no controlling tty — its terminal was
 * closed while it was suspended, so it will never resume on its own. */
export type ProcState = 'running' | 'orphaned' | 'detached' | 'dead' | 'unknown';

/** sessions.source */
/** sessions.source — 'mod' is a row the swarmery link mod minted before any
 * transcript was tailed (migration 0107); ingest promotes it to 'both'. */
export type SessionSource = 'jsonl' | 'hook' | 'both' | 'mod';

/** turns.role */
export type TurnRole = 'user' | 'assistant';

/** events.status */
export type EventStatus = 'ok' | 'error' | 'denied' | 'timeout';

/** file_changes.change_type */
export type FileChangeType = 'create' | 'edit' | 'delete' | 'rename';

/** task_sessions.link_source — phase 3.5 workspaces. */
export type TaskLinkSource = 'explicit' | 'heuristic';

/** events.type */
export type EventType =
  | 'tool_call'
  | 'subagent_start'
  | 'subagent_stop'
  | 'skill_use'
  | 'file_change'
  | 'permission_request'
  | 'permission_resolved'
  | 'error'
  | 'test_run'
  | 'commit'
  | 'user_prompt'
  | 'session_end'
  | 'unknown';

// --- Core entities (mirror the Go DTOs, JSON-tag field names) ---------------

/** Go: projectDTO */
/** Swarmery-plugin view of a project, read from its .claude/settings.json. */
export interface PluginState {
  /** enabledPlugins["core@swarmery"] === true. */
  managed: boolean;
  /** Other "<pack>@swarmery" entries enabled alongside core (suffix stripped). */
  packs: string[];
  /** extraKnownMarketplaces.swarmery.source.repo, "" when absent. */
  marketplace: string;
  /** Whether the project path is under a daemon onboarding root (detach-eligible). */
  underOnboardRoot: boolean;
}

export interface Project {
  id: number;
  path: string;
  slug: string;
  name: string | null;
  firstSeen: string;
  lastActivity: string | null;
  archived: boolean;
  sessions: number;
  /** Lifetime token/cost totals across the project's sessions; null when unpriced. */
  tokens: number | null;
  costUsd: number | null;
  /** Dashboard meta (migration 0015): pinned floats the project in lists. */
  pinned: boolean;
  /** Decoded projects.tags JSON array — [] when untagged, never null. */
  tags: string[];
  /** The deliberate System project (~/.swarmery, daemon telemetry runs) — demoted out of the main list. */
  isSystem: boolean;
  /** Null for telemetry-only projects (no readable .claude/settings.json). */
  plugin: PluginState | null;
  /**
   * Managed AND independently onboarded: false for a sub-repo that inherited
   * an umbrella's settings, and for "/", $HOME, the System dir or an
   * onboarding root (Go: internal/api/project_onboarded.go).
   */
  onboarded: boolean;
}

/** One project-local registry entry (agent, skill, command or hook). */
export interface ProjectComponent {
  name: string;
  /** "local" today; plugin-provided components ("core@swarmery", …) land later. */
  source: string;
}

export interface ProjectComponentCounts {
  agents: number;
  skills: number;
  commands: number;
  hooks: number;
}

export interface ProjectComponents {
  agents: ProjectComponent[];
  skills: ProjectComponent[];
  commands: ProjectComponent[];
  hooks: ProjectComponent[];
  counts: ProjectComponentCounts;
}

/** Thin session projection shown on the project detail page. */
export interface ProjectRecentSession {
  id: number;
  sessionUuid: string;
  title: string | null;
  status: string;
  startedAt: string;
  model: string | null;
  tokens: number | null;
  costUsd: number | null;
}

export interface ProjectStats {
  sessions: number;
  tokens: number | null;
  costUsd: number | null;
  firstSeen: string;
  lastActivity: string | null;
  recentSessions: ProjectRecentSession[];
}

/** GET /api/projects/{id} — enriched row + local components + headline stats. */
export interface ProjectDetail {
  project: Project;
  components: ProjectComponents;
  stats: ProjectStats;
}

/** POST /api/projects/{id}/detach — the plan (dry run) or the applied result. */
export interface DetachResponse {
  detached: boolean;
  dryRun: boolean;
  /** One human-readable line per removed entry (or a "nothing to detach" note). */
  steps: string[];
  /** Relative backup path, present only on a real write that changed something. */
  backup?: string;
}

/** POST /api/projects/{id}/attach — the plan (dry run) or the applied result. */
export interface AttachResponse {
  attached: boolean;
  dryRun: boolean;
  /** One human-readable line per restored entry (or a "nothing to attach" note). */
  steps: string[];
  /** Relative backup path, present only when a real run rewrote settings.json. */
  backup?: string;
}

/** sessions.outcome (migration 0014) — manual verdict; null = not judged. */
export type SessionOutcome = 'success' | 'fail' | 'abandoned';

/**
 * Go: sessionPlanDTO — the plan run that spawned a session, resolved server-side
 * from the run branch the daemon stamps (`swarm/plan-<taskId>` for the plan-run
 * controller, `swarm/phase-<phaseId>` for one phase of it). Null on ordinary
 * interactive sessions.
 */
export interface SessionPlanGroup {
  /** Workspace task holding the plan — the group key AND the Plans-page target. */
  taskId: number;
  /** Plan title, for the group header. */
  title: string;
  role: 'controller' | 'phase';
  /** epic_phases.id — set only when role === 'phase'. */
  phaseId: number | null;
  /** 1-based order within the plan; drives in-group ordering and the `#N` label. */
  phaseSeq: number | null;
  phaseName: string | null;
}

/**
 * Go: sessionTerminalDTO — the terminal tab that owned a session at
 * SessionStart (migration 0068), captured once by the hookshim from its
 * environment. Every field is individually optional (its source variable was
 * absent); the whole object is null (Session.terminal) when none of the four
 * were ever set — a daemon-spawned run, a pre-0068 row, or a hook that never
 * reached a live daemon.
 */
export interface SessionTerminal {
  /** TERM_PROGRAM — readable fallback (WarpTerminal, iTerm.app, Apple_Terminal, vscode). */
  program?: string;
  /** WARP_FOCUS_URL — Warp's own deep link back to this exact tab. */
  focusUrl?: string;
  /** __CFBundleIdentifier — set by macOS for every app-bundle-launched process. */
  bundleId?: string;
  /** Derived daemon-side from the bound PID (procwatch), never from the shim's environment. */
  tty?: string;
}

/** sessions.link_status — what the swarmery link mod last reported. */
export type SessionLinkStatus = 'working' | 'waiting' | 'done';

/** Go: sessionLinkRateLimitDTO — one entry of the mod's
 * `$.session.usage().rateLimits[]` (docs/mods-format.md §M2). */
export interface SessionLinkRateLimit {
  /** `five_hour` | `seven_day` on a subscription; kept open for new kinds. */
  kind: string;
  /** 0–100, at most one decimal. */
  percentUsed: number;
  /** ISO 8601 with ms; null when the mod did not report one. */
  resetsAt: string | null;
}

/**
 * Go: sessionLinkDTO — the swarmery link mod's live view of a session
 * (migration 0107). Null on Session.link when no mod ever reported on it.
 */
export interface SessionLink {
  status: SessionLinkStatus | null;
  /** Newest link event (fixed-width UTC, ms). */
  seenAt: string | null;
  /** Server-computed: seenAt younger than 2×AwaitAfter — the same window the
   * status ticker uses to let `status` drive Session.status. The UI never
   * recomputes status; it reads this for the source indicator. */
  live: boolean;
  /** context.percent, 0–100. */
  contextPct: number | null;
  rateLimits: SessionLinkRateLimit[];
  /** cost.usd — PER PROCESS (a resumed session restarts it from 0), so it is
   * not the session's lifetime cost. Session.costUsd is the pricing-table
   * recomputation over every turn. */
  costUsd: number | null;
  /** Server-computed: the session's mod polled the command queue within
   * link.PollFreshness (60 s), so Stop turn / Send prompt reach it
   * (docs/mods-link-protocol.md "Commands"). Without it the control routes
   * answer 409. */
  controllable: boolean;
}

/** A dashboard → mod command kind (docs/mods-link-protocol.md "Commands"). */
export type LinkCommandKind = 'stop' | 'prompt' | 'message';

/** link_commands.state — also the state of a link_command WS frame. */
export type LinkCommandState = 'queued' | 'delivered' | 'done' | 'failed' | 'expired';

/** Payload of the link_command WS frame: one command transition. */
export interface LinkCommandNote {
  /** sessions.id */
  sessionId: number;
  commandId: number;
  kind: LinkCommandKind;
  state: LinkCommandState;
  /** The mod's ack message (a failure reason, or "turn in progress"). */
  message?: string;
}

/** 202 body of POST /api/sessions/{id}/link/stop|prompt. */
export interface LinkCommandQueued {
  commandId: number;
}

/** 200 body of POST /api/sessions/{id}/link/enable-control. */
export interface LinkControlEnabled {
  /** The account whose user settings carry the option. */
  account: string;
  settingsFile: string;
  /** false when the option was already on and nothing was written. */
  changed: boolean;
}

/** 200 body of POST /api/sessions/link/bulk-prompt. */
export interface LinkBulkPromptResult {
  queued: { id: number; commandId: number }[];
  /** reason is "session has no link" or "not found". */
  skipped: { id: number; reason: string }[];
}

// --- mods-swarmery-link phase 6: swarm messages + file claims ----------------
// internal/link/swarm.go (Message, Claim, Conflict), internal/api/link_swarm.go.

/** link_messages.kind: the sender's side, the receiver's side, or a dashboard relay. */
export type SwarmMessageKind = 'send' | 'receive' | 'dashboard';

/** Go: link.SessionRef — a session a swarm message names. */
export interface SwarmSessionRef {
  id: number;
  uuid: string;
  title: string | null;
}

/** Go: link.Message — one row of GET /api/swarm/messages (newest first). */
export interface SwarmMessage {
  id: number;
  kind: SwarmMessageKind;
  fromSession: SwarmSessionRef | null;
  toSession: SwarmSessionRef | null;
  /** The recipient as the sender spelled it (uuid, agent id or name). */
  toAddress: string | null;
  body: string;
  /** The body was cut at 4096 characters. */
  truncated: boolean;
  origin: string | null;
  /** Fixed-width UTC, ms. */
  at: string;
  /** null = unknown (no ack yet / a receive row). */
  delivered: boolean | null;
  /** Why it was not delivered, when delivered === false. */
  reason: string | null;
}

/** Go: link.Claim — a live file claim. */
export interface SwarmClaim {
  sessionId: number;
  sessionUuid: string;
  path: string;
  claimedAt: string;
}

/** Go: link.Conflict — a path two or more sessions hold at once (advisory). */
export interface SwarmConflict {
  path: string;
  sessions: { sessionId: number; sessionUuid: string }[];
}

/** Go: swarmClaimsDTO — GET /api/swarm/claims. */
export interface SwarmClaims {
  claims: SwarmClaim[];
  conflicts: SwarmConflict[];
}

/** 202 body of POST /api/sessions/{id}/link/message. */
export interface LinkMessageQueued {
  commandId: number;
  messageId: number;
}

/** Go: procTreeDTO — the process-tree watchdog's view of one running session. */
export interface SessionProcTree {
  /** Processes in the session's tree, claude included. */
  procs: number;
  /** Test-runner workers among them (jest/vitest/playwright workers, go test binaries). */
  workers: number;
  /** Resident memory of the whole tree, in bytes. */
  rssBytes: number;
  /** RFC3339 instant of the sample. */
  sampledAt: string;
  /** Test workers the session may run; 0 = that rule is off. */
  workerBudget: number;
  /** Memory the tree may hold, in bytes; 0 = that rule is off. */
  memBudgetBytes: number;
  /** False = stats only: an interactive session not opted in, never stopped. */
  enforced: boolean;
}

/** Go: sessionDTO */
export interface Session {
  id: number;
  projectId: number;
  projectSlug: string;
  /** Clean project display name (projects.name, base of the path); additive — null until healed. */
  projectName?: string | null;
  sessionUuid: string;
  /** The FIRST assistant model of the transcript (`sessions.model`). */
  model: string | null;
  /** The model of the session's NEWEST assistant turn. Null until it has one.
   *
   * A separate fact from `model`, not a replacement: a session an Opus 5.5
   * safeguard moved onto an older model needs to show both ends of the move,
   * and `model` alone reported the one it started on for the row's whole life. */
  modelLast: string | null;
  /** True when `modelLast` is a different family or generation from `model` —
   * i.e. the session really changed model, as opposed to picking up a
   * context-window marker (`claude-opus-5-5[1m]`) on the same one. */
  modelChanged: boolean;
  /** The session finished on a WEAKER model than it opened on. Narrower than
   *  modelChanged, which has no direction: an operator escalating sonnet ->
   *  opus changed model but did not fall back. The chip renders on THIS. */
  modelFellBack: boolean;
  /** The session's OWN turns ran on more than one model (subagent and
   *  `<synthetic>` turns excluded, `[1m]` folded). Broader than modelChanged,
   *  which compares only the first and last model. Additive optional. */
  modelSwitched?: boolean;
  /** The distinct models of those turns, first-use order. Additive optional. */
  models?: string[];
  gitBranch: string | null;
  cwd: string | null;
  status: SessionStatus;
  startedAt: string;
  endedAt: string | null;
  title: string | null;
  source: SessionSource;
  /**
   * Claude Code subscription this session ran under (migration 0047), derived
   * at ingest from its transcript root's config dir: '' or 'default' for the
   * stock ~/.claude, otherwise the suffix ('nabu-org' for ~/.claude-nabu-org).
   * Additive optional — absent on responses from an older daemon. Only
   * NON-default values are surfaced (accountLabel), so a single-subscription
   * machine sees no account UI at all.
   */
  account?: string;
  /**
   * What the run was LAUNCHED as (migration session_launch_account), read by
   * the SessionStart shim from its own CLAUDE_CONFIG_DIR. '' = unknown. It
   * differs from `account` when a terminal under one account ran a session
   * whose transcript landed under another. Absent on an older daemon.
   */
  launchAccount?: string;
  /** Aggregate SUM(turns.tokens_in + tokens_out) — parity wave; optional until backend lands. */
  tokens?: number | null;
  /** Aggregate SUM(turns.cost_usd) — parity wave; optional until backend lands. */
  costUsd?: number | null;
  /**
   * Context occupancy: the last assistant turn's input footprint
   * (tokens_in + cache_read + cache_write) ≈ how full the model's context
   * window is. A large value on a long-lived session is the fat-session cost
   * driver. Additive optional; null until the session has a priced turn.
   */
  contextTokens?: number | null;
  /** phase 3.5 workspaces (additive): best task link — explicit beats heuristic. */
  taskId?: number | null;
  /** Card task id (yyyy-mm-dd-slug) of the best-linked workspace task. */
  taskExternalId?: string | null;
  taskLinkSource?: TaskLinkSource | null;
  /** Overlap fraction 0..1 for heuristic links; null for explicit. */
  taskConfidence?: number | null;
  /** Process state from procwatch; null when PID is not tracked. */
  procState?: ProcState | null;
  /** OS PID of the claude process; null when not tracked or remote session. */
  procPid?: number | null;
  /**
   * The process-tree watchdog's latest sample of this running session's tree
   * (additive optional): omitted once the session is not running, and when the
   * daemon has no sample for it.
   */
  procTree?: SessionProcTree | null;
  /** Manual verdict set from the dashboard (additive optional). */
  outcome?: SessionOutcome | null;
  /**
   * One-line intent summarised from the first user turn's prose (additive
   * optional): absent until the session has a user turn with text.
   */
  why?: string | null;
  /**
   * True while a dashboard-initiated headless resume (`claude -r -p`) is
   * running for this session — the chat composer shows Stop (cancel) instead
   * of Send. In-memory server state, recomputed on each read/WS push.
   */
  resumeInFlight?: boolean;
  /** RFC3339 start time of that resume run — drives a live "Working (Ns)" timer. */
  resumeStartedAt?: string | null;
  /**
   * Latest daemon-generated handoff brief for this fat session (migration
   * 0039), or null when none exists. The card shows a "Handoff" chip; the
   * detail rail fetches the markdown body via GET /api/sessions/{id}/handoff.
   */
  handoff?: {
    path: string;
    createdAt: string;
    contextTokens: number;
  } | null;
  /**
   * The plan run that spawned this session (additive optional): the plan-run
   * controller itself or one of its phases. Null/absent for an ordinary
   * interactive session. Drives the Sessions page's group-by-plan view.
   */
  planGroup?: SessionPlanGroup | null;
  /**
   * The terminal tab that owned this session at SessionStart (migration
   * 0068). Always present as an explicit `null` (never an omitted key) on
   * responses from a daemon that has the column — that null is the notch
   * widget's signal to offer "open in dashboard" instead of "focus the
   * terminal". Optional here only for backward compatibility with an older
   * daemon that predates this field.
   */
  terminal?: SessionTerminal | null;
  /**
   * The swarmery link mod's live view (migration 0107): status, context %,
   * rate limits, per-process cost. Explicit null when no mod reported on the
   * session; optional only for an older daemon that predates the field.
   */
  link?: SessionLink | null;
  /**
   * The «cache cold» prediction (migration 0127): this live fat session sat
   * idle past its prompt-cache TTL, so its next message re-writes the whole
   * context. Explicit null while warm; optional only for an older daemon.
   */
  cacheCold?: SessionCacheCold | null;
}

/** Go: sessionCacheColdDTO — the open session_cache_cold row of a session. */
export interface SessionCacheCold {
  /** RFC3339 instant the cache expired: the last turn's end + the TTL of `kind`. */
  since: string;
  /** The billing channel the TTL came from: `api` (5 min) or `subscription` (1 h). */
  kind: 'api' | 'subscription';
  /** Context tokens the next message re-writes. */
  footprint: number;
}

/** Go: turnDTO */
export interface Turn {
  id: number;
  seq: number;
  role: TurnRole;
  messageId: string | null;
  /** Per-message API model; null for user turns (and pre-0002 rows). */
  model: string | null;
  startedAt: string;
  endedAt: string | null;
  tokensIn: number | null;
  tokensOut: number | null;
  tokensCacheRead: number | null;
  tokensCacheWrite: number | null;
  costUsd: number | null;
  /**
   * Turn prose (Chat tab, migration 0005): the user prompt, or the joined
   * assistant `text` content blocks (thinking/tool_use excluded). Never
   * truncated; null for pre-0005 rows until `swarmery backfill --rebuild-text`.
   */
  text: string | null;
  /**
   * Why the turn ended (`turns.stop_reason`, migration 0078): `end_turn`,
   * `tool_use`, `max_tokens`, `stop_sequence` or `refusal`. Null on user turns
   * and on every turn ingested before that migration.
   *
   * That null doubles as an INGEST-VINTAGE MARKER, which is the only reason the
   * Chat tab can tell the two causes of missing prose apart: a null-text
   * assistant turn that carries a stop reason was written by a build that
   * stores prose, so its missing text is a real fact about the turn (a
   * thinking-only turn, or one a safeguard cut off) rather than a backfill gap.
   */
  stopReason: string | null;
  /**
   * The turn paid for a cold prompt cache after a pause (migration 0127): it
   * re-wrote the session's context instead of reading it. Optional only for an
   * older daemon.
   */
  coldRestart?: boolean;
}

/** Go: eventDTO — payload is raw JSON (json.RawMessage), decoded client-side. */
export interface Event {
  id: number;
  turnId: number | null;
  ts: string;
  type: EventType;
  toolName: string | null;
  parentEventId: number | null;
  status: EventStatus | null;
  durationMs: number | null;
  payload: unknown;
}

/** Go: fileChangeDTO */
export interface FileChange {
  id: number;
  eventId: number;
  filePath: string;
  changeType: FileChangeType;
  additions: number | null;
  deletions: number | null;
  diff: string | null;
  outOfScope: boolean;
}

/** Go: sessionDetailDTO (embeds sessionDTO) */
export interface SessionDetail extends Session {
  turns: Turn[];
  events: Event[];
  fileChanges: FileChange[];
  /**
   * Count of tool errors this session later cleared with a same-tool success
   * (the "auto-recovered" header stat). Always present; 0 when none.
   */
  recovered: number;
  /** Count of cold-restart turns (migration 0127). Optional only for an older daemon. */
  coldRestarts?: number;
}

/**
 * POST /api/sessions/{id}/handoff — «continue from handoff»: `ready` with the
 * existing brief's path, or `generating` while the daemon writes one.
 */
export interface SessionHandoffRequest {
  status: 'ready' | 'generating';
  path?: string;
}

// --- Endpoint response shapes ------------------------------------------------

/** GET /api/projects */
export type ProjectsResponse = Project[];

/**
 * GET /api/sessions?project=&status=&limit=&cursor= — keyset-paginated
 * envelope (ops-hygiene wave; additive contract change resolved at
 * integration: the bare array became this envelope, all consumers updated).
 */
export interface SessionsPage {
  sessions: Session[];
  /** Opaque keyset cursor for the next page; null on the last page. */
  nextCursor: string | null;
}
export type SessionsResponse = SessionsPage;

/** GET /api/sessions/{id} — id is the numeric row id or the session UUID. */
/**
 * GET /api/sessions/{uuid} → 202: the daemon minted this uuid for a run it spawned
 * (phase, plan, dispatch, verify, planning, revision) and the transcript is not
 * ingested yet — a session that has not started writing, not one that is missing.
 * `running` false means the run ended without ever producing a transcript.
 */
export interface PendingSession {
  pending: true;
  sessionUuid: string;
  source: 'phase' | 'review' | 'test-writer' | 'plan' | 'dispatch' | 'verify' | 'planning' | 'revision' | (string & {});
  running: boolean;
  startedAt: string | null;
  label: string;
  taskId: number | null;
  refId: number;
  projectSlug: string;
}

export type SessionDetailResponse = SessionDetail | PendingSession;

/** GET /api/sessions/{id}/handoff — the latest daemon-generated brief's body. */
export interface SessionHandoffResponse {
  markdown: string;
  path: string;
  createdAt: string;
}

/** One tool's share of a session's context growth (context-hogs analyzer). */
export interface ContextHogTool {
  name: string;
  calls: number;
  /** Σ len(raw tool-result content JSON)/4 for this tool — an ESTIMATE. */
  estTokens: number;
}

/** One assistant API message's cache-write cost — the growth curve. */
export interface ContextTurnGrowth {
  seq: number;
  cacheWrite: number;
}

/**
 * GET /api/sessions/{id}/context-hogs — per-tool context attribution, parsed
 * on demand from the session transcript. Token figures are estimates
 * (~4 bytes/token from tool-result sizes), not real accounting.
 */
export interface ContextHogsReport {
  /** Sorted by estTokens DESC, top 20. */
  tools: ContextHogTool[];
  /** Growth curve in file/seq order. */
  turns: ContextTurnGrowth[];
  /** Σ all tool-result estimates. */
  totalEst: number;
  /** tool_results whose tool_use id had no matching name. */
  uninspected: number;
  /** lines that failed to parse and were skipped. */
  malformed: number;
}

// --- Future contracts (parallel wave — frozen NOW, implemented later) --------

/** GET /api/stats/today — implemented by Agent C (metrics branch). */
export interface StatsToday {
  sessions: number;
  active: number;
  tokens_in: number;
  tokens_out: number;
  cost_usd: number | null;
  errors: number;
  /**
   * Test-run aggregates over the window (additive optional): absent when the
   * window has NO test_run events, so the Quality tile degrades instead of
   * showing a misleading zero.
   */
  tests_passed?: number | null;
  tests_failed?: number | null;
  tests_skipped?: number | null;
}

// --- Parity wave (design parity pass — frozen contract) ----------------------

/** GET /api/health */
export interface HealthResponse {
  status: 'ok';
  version: string;
  /**
   * Build identity of the running daemon — the release semver plus the commit
   * it was built from ("0.2.0-15-g41157a8-dirty"). Additive: absent when
   * talking to a daemon built before the build stamp landed, where `version`
   * (frozen bare semver) is the only identity available.
   */
  build?: string;
  db_size_bytes: number;
  watching: boolean;
  /**
   * ISO timestamp of the most recent hook call received on POST /api/hooks/*
   * (heartbeat, phase 2 — gate 2.2). Additive optional: absent/null until the
   * hooks backend lands and the first hook checks in.
   */
  hooks_last_seen?: string | null;
  /**
   * Unresolved plugin_* finding counts — enabled plugins Claude Code cannot
   * actually load. Additive optional: absent when talking to a daemon older
   * than the drift scanner.
   */
  pluginDrift?: { error: number; warn: number };
  /**
   * Whether Claude Code's server-side auto mode permission check is answering.
   * Additive optional: absent when talking to a daemon older than the field.
   */
  autoModeClassifier?: HealthAutoMode;
  /**
   * The proportional quality gates' kill switch (SWARMERY_QUALITY_GATES): `off`
   * forces every phase's effective quality level to off. Read live per probe.
   * Additive optional: absent from a daemon older than the field — treat as
   * unknown, never as `off`.
   */
  qualityGates?: QualityGatesState;
}

/** /api/health qualityGates. */
export type QualityGatesState = 'on' | 'off';

/** Go: healthAutoMode — `autoModeClassifier` of GET /api/health. */
export interface HealthAutoMode {
  /** Tool calls refused for want of a verdict in the last hour. */
  noVerdictLastHour: number;
  /** Distinct sessions those calls belong to. */
  sessionsLastHour: number;
  /** ISO timestamp of the newest such call; null when there is none. */
  lastAt: string | null;
  /** True while the `auto_mode_no_verdict` alert is open. */
  alerting: boolean;
}

/** The language a doc's title/markdown is actually in. */
export type DocLang = 'en' | 'uk';

/** GET /api/docs — list item. */
export interface DocMeta {
  slug: string;
  title: string;
  file: string;
  /** 'uk' only when `?lang=uk` was asked for AND the doc has a translation;
   * every other case is the English original. */
  lang: DocLang;
}

/** GET /api/docs/{slug} */
export interface DocDetail extends DocMeta {
  markdown: string;
}

/** One point of the trailing series in StatsOverview (14 days, ascending). */
export interface StatsSeriesPoint {
  day: string;
  sessions: number;
  tokens: number;
  cost_usd: number | null;
  errors: number;
}

/** GET /api/stats/overview?day=YYYY-MM-DD */
export interface StatsOverview {
  day: string;
  sessions: number;
  active: number;
  waiting_approval: number;
  tokens_in: number;
  tokens_out: number;
  cost_usd: number | null;
  errors: number;
  /** Trailing 14 days ending at `day`, ascending. */
  series: StatsSeriesPoint[];
  errors_by_project: { slug: string; name: string | null; errors: number }[];
  cost_by_model: { model: string; cost_usd: number }[];
  projects: { slug: string; name: string | null; sessions: number }[];
  /** Test-run aggregates over the day (additive optional); absent with no test signal. */
  tests_passed?: number | null;
  tests_failed?: number | null;
  tests_skipped?: number | null;
}

// --- Analytics (GET /api/stats/{timeseries,breakdown,matrix}) ----------------

/** $/tokens come from turns (project|model); runs come from events (agent|skill). */
export type AnalyticsMetric = 'cost' | 'tokens' | 'runs' | 'cache';
export type AnalyticsDimension = 'project' | 'model' | 'agent' | 'skill';

/** Range-total cache economics for metric=cache (analytics uplift). */
export interface CacheSummary {
  /** SUM(cache_read) / (SUM(cache_read) + SUM(tokens_in)) over the range, 0..1. */
  hit_rate: number;
  cache_read_tokens: number;
  input_tokens: number;
  /**
   * Estimated $ saved from REAL per-model cache_read pricing
   * (config/pricing.json); null when no cached model is in the pricing table.
   */
  saved_usd: number | null;
}

/** One toggleable series of the main chart; `values` aligns to `buckets`. */
export interface TimeseriesSeries {
  key: string;
  name: string;
  total: number;
  values: number[];
}

/** GET /api/stats/timeseries?from&to&metric&group */
export interface TimeseriesResp {
  from: string;
  to: string;
  metric: AnalyticsMetric;
  group: AnalyticsDimension;
  /** Daily buckets, ascending, zero-filled across the range. */
  buckets: string[];
  series: TimeseriesSeries[];
  /** Always false in Phase 1 (no per-agent $); reserved for the Phase 2 badge. */
  approx: boolean;
  /** Present only for metric=cache. Series values are 0..1 fractions — do not stack. */
  cache?: CacheSummary;
}

/**
 * One ranked row of GET /api/stats/breakdown?by=…. project|model rows carry
 * cost/tokens; agent|skill rows carry runs/last_used (cost/tokens null in
 * Phase 1). Every consumer must treat the null fields as "not available".
 */
export interface BreakdownRow {
  key: string;
  name: string;
  cost_usd: number | null;
  tokens_in: number | null;
  tokens_out: number | null;
  /** Cache columns (analytics uplift): set on project|model rows, null on agent|skill. */
  tokens_cache_read: number | null;
  cache_hit_rate: number | null;
  runs: number | null;
  sessions: number;
  last_used: string | null;
  /** Agent pivot only: success/(success+fail) over judged sessions; else null. */
  success_rate?: number | null;
}
export type BreakdownResp = BreakdownRow[];

/**
 * GET /api/stats/matrix?rows=agent|skill&cols=project&metric=runs|cost — a
 * cross-tab. metric=runs counts events; metric=cost (rows=agent only, phase 2)
 * sums turn cost. Cells carry `runs` for the runs metric and `cost` for the
 * cost metric.
 */
export interface MatrixResp {
  metric: 'runs' | 'cost';
  rows: { key: string; name: string }[];
  cols: { key: string; name: string }[];
  cells: { row: string; col: string; runs: number; cost?: number | null }[];
}

// --- Exploration share (GET /api/analytics/exploration) ----------------------

/**
 * One local day of tool calls bucketed by what they were for. Every day in the
 * requested range is present, zero-filled — a quiet day is a zero, not a gap.
 */
export interface ExplorationDay {
  /** Local YYYY-MM-DD. */
  day: string;
  explore: number;
  edit: number;
  run: number;
  other: number;
  calls: number;
  /** explore/calls for this day, 0..1 (0 when the day had no calls). */
  share: number;
}

/** Range totals. `share` is explore/calls over the whole range, NOT the mean of the daily shares. */
export interface ExplorationTotals {
  explore: number;
  edit: number;
  run: number;
  other: number;
  calls: number;
  share: number;
}

/**
 * GET /api/analytics/exploration?from&to&project — what share of an agent's
 * tool calls is spent rediscovering the repo. `top` ranks the explore-classified
 * tools only; Bash entries are broken out by the command that ran ("grep", "rg").
 */
export interface ExplorationResp {
  days: ExplorationDay[];
  totals: ExplorationTotals;
  top: { tool: string; n: number }[];
}

// --- Analytics uplift (GET /api/stats/{tools,durations,errors}) --------------

/** Per-agent share of one tool's calls; agent keys are normAgentType-folded, "main" = orchestrator. */
export interface ToolAgentSplit {
  agent: string;
  calls: number;
  errors: number;
}

/** One row of GET /api/stats/tools. avg/p95 are null when no call carried a duration. */
export interface ToolStatRow {
  tool: string;
  calls: number;
  errors: number;
  denied: number;
  avg_ms: number | null;
  p95_ms: number | null;
  agents: ToolAgentSplit[];
}

export interface ToolsResp {
  from: string;
  to: string;
  tools: ToolStatRow[];
  /** All attributed agents in range (not narrowed by the agent filter) — the dropdown option set. */
  agents: string[];
  /** True when the range overlaps pruned (rolled-up) days — counts undercount there. */
  approx: boolean;
}

/** One row of GET /api/stats/skills — mirror of ToolStatRow keyed by skill name. */
export interface SkillStatRow {
  skill: string;
  calls: number;
  errors: number;
  denied: number;
  avg_ms: number | null;
  p95_ms: number | null;
  agents: ToolAgentSplit[];
}

export interface SkillsResp {
  from: string;
  to: string;
  skills: SkillStatRow[];
  /** All attributed agents in range (not narrowed by the agent filter) — the dropdown option set. */
  agents: string[];
  /** True when the range overlaps pruned (rolled-up) days — counts undercount there. */
  approx: boolean;
}

/** GET /api/stats/durations — session-length + approval-wait aggregates. */
export interface DurationsResp {
  from: string;
  to: string;
  session_count: number;
  avg_session_sec: number | null;
  median_session_sec: number | null;
  approvals_resolved: number;
  avg_resolve_sec: number | null;
  wait_total_min: number;
}

/** One sample session inside an error group (title mirrors sessions.title, nullable). */
export interface ErrorSample {
  session_id: number;
  title: string | null;
}

/** GET /api/stats/errors — one normalized-message error group. */
export interface ErrorGroup {
  key: string;
  example: string;
  count: number;
  last_ts: string;
  samples: ErrorSample[];
}

export interface ErrorsResp {
  from: string;
  to: string;
  groups: ErrorGroup[];
  /** True when the range overlaps pruned (rolled-up) days — groups undercount there. */
  approx: boolean;
}

// --- Analytics uplift (fusion phase 14) --------------------------------------
// These mirror the daemon DTOs in internal/api/stats_uplift.go + usage.go, which
// serialize as camelCase — do not snake_case them.

/** GET /api/stats/autonomy — tool-calls per human intervention. */
export interface AutonomyResp {
  from: string;
  to: string;
  toolCalls: number;
  interventions: {
    approvals: number;
    userPrompts: number;
    total: number;
  };
  /** toolCalls / max(1, interventions); when fullyAutonomous, this IS toolCalls. */
  ratio: number;
  /** True when there were zero human interventions in the range. */
  fullyAutonomous: boolean;
}

/** One language bucket for the productivity chart (top 12 by LOC). */
export interface LanguageStat {
  ext: string;
  files: number;
  loc: number;
}

/** Completed-task duration aggregates (nearest-rank percentiles). Null when none. */
export interface TaskDurationsStat {
  completed: number;
  avgSec: number | null;
  medianSec: number | null;
  p90Sec: number | null;
  totalActiveMs: number;
}

/** Human-hours saved — ALWAYS an estimate; the UI must label it so. */
export interface HoursSaved {
  value: number;
  formula: string;
  estimate: boolean;
}

/** GET /api/stats/productivity — LOC / languages / durations / hours-saved. */
export interface ProductivityResp {
  from: string;
  to: string;
  commits: number;
  filesModified: number;
  loc: number;
  languages: LanguageStat[];
  taskDurations: TaskDurationsStat;
  humanHoursSaved: HoursSaved;
}

/** One board column in the SDLC funnel snapshot. */
export interface FunnelColumn {
  column: string;
  /** Current occupancy. */
  count: number;
  /** Reached-in-range for terminal columns; current count for intake columns. */
  entered: number;
}

/** GET /api/stats/funnel — board SDLC funnel. `snapshot` is always true (honesty). */
export interface FunnelResp {
  from: string;
  to: string;
  columns: FunnelColumn[];
  enteredInRange: number;
  doneInRange: number;
  completionRate: number;
  perDay: number;
  snapshot: boolean;
}

/** GET /api/stats/playbooks — per-playbook rollup (empty pre-Phase-13). */
export interface PlaybookRollup {
  playbook: string;
  tasksDone: number;
  inProgress: number;
  costUsd: number | null;
  tokens: number;
}

/**
 * Consumption vs. time elapsed inside a window, in PERCENTAGE POINTS
 * (percentUsed - percentElapsed, ±5-point dead band).
 *
 * Mind the vocabulary — it reads backwards at first pass and is kept verbatim
 * from the reference implementation: `ahead` means burning FASTER than a linear
 * burn of the window (render it as a warning), `behind` means under pace
 * (render it positively).
 */
export interface UsagePace {
  status: 'ahead' | 'on-track' | 'behind';
  percentElapsed: number;
  message: string;
}

/** One quota window: session, weekly, per-model weekly, or a telemetry estimate. */
export interface UsageWindow {
  /** Stable id across refreshes — safe for React keys and per-window prefs. */
  key: string;
  label: string;
  percentUsed: number;
  percentLeft: number;
  /** "resets in 3h 30m" — absent when the window has no known reset instant. */
  resetText?: string;
  resetMs?: number;
  /** RFC3339 instant of the reset. */
  resetAt?: string;
  windowDurationMs?: number;
  /** Absent when the window lacks the timing data to compute a pace. */
  pace?: UsagePace;
  source: 'oauth' | 'estimate';
  /** Estimate provider only — the telemetry card's raw token counts. */
  used?: number;
  limit?: number;
}

/**
 * Operator-facing setup guidance on a provider that is not connected YET — no
 * `claude` login, an expired or rejected token, a missing scope, or an explicit
 * opt-out. Present only on a `no-auth` provider; the card renders it instead of
 * the raw `error` line, because none of these are failures of the dashboard,
 * they are one local step the operator has not taken.
 */
export interface UsageHint {
  kind: 'login' | 'scope' | 'opted-out';
  /** Headline: "Claude login required". */
  title: string;
  /** What exactly is missing, one sentence. */
  detail: string;
  /** The exact command to run, offered with a copy button. */
  command?: string;
  /** Locations the daemon reads the credential from — paths and/or the keychain. */
  sources?: string[];
  /** What supplying it unlocks. */
  why: string;
  /** How the credential is handled once supplied. */
  handling: string;
}

/**
 * One card in the Usage modal. `status` carries every failure mode so a broken
 * provider degrades to one error card instead of breaking the endpoint; `hint`
 * separates "you have not connected this yet" from "this is broken".
 */
export interface UsageProvider {
  /**
   * The account key this card belongs to ("default", "nabu-org", …). Every
   * account contributes a card called "Claude", so card identity across the UI
   * — React keys, hidden-window prefs — is `${account}:${name}`, never `name`.
   */
  account: string;
  name: string;
  status: 'ok' | 'error' | 'no-auth';
  error?: string;
  /** "Max" | "Pro" | "Team" — oauth provider only, omitted when unknown. */
  plan?: string;
  source: 'oauth' | 'estimate';
  windows: UsageWindow[];
  /** Set only on a `no-auth` provider — see UsageHint. */
  hint?: UsageHint;
  /**
   * Present — as `'swarmery'` — when this card's credential came from swarmery's
   * OWN store, i.e. the account was connected from this panel rather than with
   * the `claude` CLI. Absent for a CLI credential and for an account with no
   * credential at all. Provenance only: never a token, never a path.
   *
   * Two decisions read it. Only a card marked here may offer `Disconnect` (the
   * CLI's credentials are not ours to delete), and only a card marked here turns
   * a credential failure into `Reconnect` — for a store swarmery owns, a `claude`
   * login writes to the wrong place and would change nothing.
   */
  connectedVia?: 'swarmery';
}

/**
 * One subscription's row in the usage payload. `error` is NOT how a failed quota
 * read surfaces — that is a per-provider error/hint card — it is the daemon
 * reporting that this account's lookup could not produce cards at all, so one
 * account can never blank the others.
 */
export interface UsageAccount {
  account: string;
  providers: UsageProvider[];
  error?: string;
}

/**
 * GET /api/usage — the operator's LIVE Claude subscription windows (read from
 * their own local credential via internal/usage) plus an optional
 * telemetry-estimate card, present only when SWARMERY_USAGE_LIMITS is set.
 * The estimate card's presence replaces the old top-level `configured` flag.
 *
 * `accounts` is the payload: one row per subscription the daemon can see (on a
 * stock config that is exactly one, and the UI is identical to single-account).
 * `providers` is a deliberate ALIAS of the DEFAULT account's row, so the header
 * chip — which speaks for one account — needs no scan on every render.
 */
export interface UsageResp {
  generatedAt: string;
  providers: UsageProvider[];
  accounts: UsageAccount[];
}

/**
 * POST /api/usage/accounts/{account}/login/start — begin connecting an account
 * whose credential the daemon cannot read on its own (the usual state of a
 * non-default account on macOS, where the CLI keeps its credential in the login
 * Keychain under an undocumented per-config-dir name).
 *
 * The response carries ONLY the URL to open. The PKCE verifier and the CSRF
 * state stay in the daemon; the browser never sees them, and the completing
 * request sends back just the code the callback page displays.
 */
export interface UsageLoginStart {
  authorizeUrl: string;
}

/**
 * Go: completeResponse (internal/api/usage_login.go) — what one Connect click
 * produced, step by step. Complete is a three-step transaction: authorize
 * (connected), credential handoff into the account's config dir (handoff), and
 * the authoritative CLI-readiness probe (runnable). A failed handoff or an
 * unready probe does NOT fail the request — the quota connection genuinely
 * succeeded; nextStep tells the UI to offer the interactive PTY login instead.
 */
export interface UsageLoginComplete {
  /** The quota half: the credential is in swarmery's store. */
  connected: boolean;
  handoff: 'written' | 'already-present' | 'skipped-default' | 'failed';
  /** The probe verdict — the authoritative "can the CLI run" answer. */
  runnable: 'ready' | 'no-login' | 'unknown';
  /** Short fixed phrase when runnable is not 'ready' — never raw CLI output. */
  reason?: string;
  /** Absent when ready; 'pty-login' when the UI should offer the terminal. */
  nextStep?: 'pty-login';
}

// --- Retro loop (GET /api/retro/{agents,friction}) ---------------------------

/** Same aggregates over the preceding window of equal length. */
export interface RetroPrev {
  runs: number;
  errors: number;
  error_rate: number;
  cost_usd: number;
}

/** Latest imported eval run for a registry agent (swarmery evals-import). */
export interface RetroAgentEval {
  passed: number;
  failed: number;
  finished_at: string;
}

/** One per-agent scorecard row of GET /api/retro/agents. */
export interface RetroAgentRow {
  agent: string;
  runs: number;
  sessions: number;
  cost_usd: number;
  tokens_out: number;
  /** Raw error-event count (a single run can carry many). */
  errors: number;
  /**
   * Behavior-failed-run share: runs with ≥1 behavior-fixable error / runs
   * (clamped to ≤1 — a run spanning the window start can contribute a failed
   * run without contributing to the run count); 0 when no counted run.
   * Infra noise and harness mechanics are excluded — the same grain the
   * advisor's R2 (behavior_failed_run_share) fires on.
   */
  error_rate: number;
  /** Raw error events per class: behavior_fixable / harness_recoverable / infra_noise. */
  errors_by_class?: Record<string, number>;
  /** avg/p95 over subagent run durations; null when no run carried one. */
  avg_ms: number | null;
  p95_ms: number | null;
  /** success/(success+fail) over judged sessions; null when none judged. */
  success_rate: number | null;
  /** redispatch ledger rows / total ledger rows in range; null without rows. */
  re_dispatch_rate: number | null;
  /** latest eval run for the agent; null when none imported. */
  eval: RetroAgentEval | null;
  /**
   * True when the agent resolves to a live registry row with an editable
   * definition file — the agents the rewriter can act on. Built-in agents
   * (Explore, general-purpose, debugger) are false, so the UI hides their
   * "Improve" button. Optional for forward-compat with older daemons.
   */
  improvable?: boolean;
  prev: RetroPrev;
}

/**
 * GET /api/retro/agents/{agent}/evidence — read-only preview of the evidence
 * bundle the rewriter would feed the model. A built-in agent answers
 * in_registry:false with no bundle.
 */
export interface AgentEvidence {
  agent: string;
  in_registry: boolean;
  agent_path?: string;
  base_sha256?: string;
  bundle?: string;
}

/** The orchestrator ("main" fold key) — excluded from agents[]. */
export interface RetroMain {
  cost_usd: number;
  tokens_out: number;
  errors: number;
  /** Raw error events per class: behavior_fixable / harness_recoverable / infra_noise. */
  errors_by_class?: Record<string, number>;
}

export interface RetroAgentsResp {
  from: string;
  to: string;
  /** True when the range overlaps pruned (rolled-up) days — counts undercount there. */
  approx: boolean;
  main: RetroMain;
  agents: RetroAgentRow[];
}

/** One denied-tool row of the friction board. */
export interface RetroDeniedTool {
  tool: string;
  denied: number;
  calls: number;
  /** An enabled approval rule (`Tool` or `Tool(argGlob)`) already covers this tool. */
  has_rule: boolean;
}

/** What became of a recurring error group: nothing yet, muted as noise, filed or fixed. */
export type FrictionTriageState = 'untriaged' | 'muted' | 'tracked' | 'fix_proposed';

export interface FrictionTriage {
  state: FrictionTriageState;
  reason?: string;
  /** RFC 3339 — when the mute lapses. */
  mutedUntil?: string;
  /** The advisor recommendation tracking / fixing the group. */
  recommendationId?: number;
}

/** One error group of the friction board; sessions are sample session uuids. */
export interface RetroErrorGroup {
  key: string;
  example: string;
  count: number;
  last_ts: string;
  sessions: string[];
  /** Optional: a daemon without the triage backend omits it — read it as untriaged. */
  triage?: FrictionTriage;
}

export interface RetroApprovals {
  resolved: number;
  avg_resolve_sec: number | null;
  wait_total_min: number;
  pending: number;
}

export interface RetroFrictionResp {
  denied_tools: RetroDeniedTool[];
  error_groups: RetroErrorGroup[];
  approvals: RetroApprovals;
  /** True when the range overlaps pruned (rolled-up) days — the board undercounts there. */
  approx: boolean;
}

/** One lessons-learned entry of GET /api/retro/lessons (09-retrospective.md). */
export interface RetroLesson {
  task_external_id: string;
  task_title: string;
  /** Task card calendar day, YYYY-MM-DD. */
  date: string;
  /** 1-based lesson order within the task's retro doc — stable render key with task_external_id. */
  seq: number;
  title: string;
  action: string | null;
  body: string | null;
}

export interface RetroLessonsResp {
  lessons: RetroLesson[];
}

/**
 * One lesson IDENTITY of GET /api/retro/lessons?group=1 — the same lesson folded
 * across every task that learned it (retro_lessons.norm_title, migration 0070).
 * The flat feed answers "what did we learn"; this answers "what do we keep
 * re-learning", which is the actionable half.
 */
export interface RetroLessonGroup {
  /** The folded identity — also the render key and advisor R11's target. */
  norm_title: string;
  /** The most recent wording; the flat feed keeps every variant. */
  title: string;
  /** External task ids that carried the lesson, newest first. */
  tasks: string[];
  /** DISTINCT tasks, never lesson rows. */
  count: number;
  /** The `**Action**:` line of the most recent occurrence, when it had one. */
  latest_action: string | null;
}

export interface RetroLessonGroupsResp {
  groups: RetroLessonGroup[];
}

/** Ledger verdict split of one task (redispatch = re-dispatch/redo/fail/reject, matched in English or the legacy Ukrainian ledger vocabulary: повтор/відхил/провал/фейл). */
export interface RetroTaskVerdicts {
  ok: number;
  redispatch: number;
}

/** One estimation-accuracy row of GET /api/retro/tasks. */
export interface RetroTaskRow {
  external_id: string;
  title: string;
  estimated_hours: number | null;
  actual_hours: number | null;
  variance_pct: number | null;
  loops: number;
  delegations: number;
  verdicts: RetroTaskVerdicts;
}

export interface RetroTasksResp {
  tasks: RetroTaskRow[];
}

// --- Retro phase 3 — advisor recommendations ---------------------------------

/** recommendations.status lifecycle: proposed → accepted|dismissed → adopted → verified,
 *  plus `resolved` — the advisor closed the row itself because its condition stopped
 *  reproducing (migration 0063). Terminal like `verified` and `dismissed`, and never in
 *  the actionable rail: a row nobody has to act on must not keep asking to be acted on. */
export type RecommendationStatus =
  | 'proposed'
  | 'accepted'
  | 'dismissed'
  | 'adopted'
  | 'verified'
  | 'resolved';

/** recommendations.target_kind — what the recommendation is about. */
export type RecommendationTargetKind =
  | 'tool'
  | 'agent'
  | 'error_group'
  | 'process'
  | 'config'
  | 'project'
  | 'session'
  | 'memory'
  /** R11 — a lesson re-learned across tasks; the improve loop routes on this. */
  | 'skill';

/** The advisor's metric snapshot written when a recommendation is accepted
 * (internal/advisor baseline JSON) — the verification comparison anchor. */
export interface RecommendationBaseline {
  metric: string;
  value: number;
  per_day: boolean;
  window_days: number;
  window: { from: string; to: string };
  accepted_at?: string;
  /** Stamped when adoption is auto-detected (agent/tool/process kinds). */
  adopted_at?: string;
}

/** One advisor recommendation (deterministic rule engine, R1..R7). */
export interface Recommendation {
  id: number;
  /** 'R1'..'R7'; 'T1' = a fixable recurring error group filed by a triage run,
   * 'T2' = an agent failing in most runs, filed by a triage run. */
  rule: string;
  target_kind: RecommendationTargetKind;
  target: string;
  title: string;
  /** Human-readable rationale with the numbers baked in. */
  detail: string;
  /** Raw evidence JSON passthrough: {window:{from,to}, counts, session_ids[], …}.
   * After a verify pass it may also carry note ("no measurable improvement
   * yet" / "insufficient post-adoption traffic") and post_adoption {value}. */
  evidence: unknown;
  /** Metric snapshot written on accept; null before that. */
  baseline: RecommendationBaseline | null;
  status: RecommendationStatus;
  created_at: string;
  updated_at: string;
}

export interface RecommendationsResp {
  recommendations: Recommendation[];
}

// --- Retro report + digest (GET /api/retro/report) ---------------------------

/**
 * The whole /retro window in one consistent snapshot. The five sections are
 * the SAME payloads the per-section endpoints serve — the report exists so the
 * improver loop reads one moment in time instead of five.
 */
export interface RetroReport {
  from: string;
  to: string;
  /** Project scope as requested; '' = whole fleet. */
  scope: string;
  approx: boolean;
  agents: RetroAgentsResp;
  friction: RetroFrictionResp;
  lessons: RetroLessonsResp;
  tasks: RetroTasksResp;
  recommendations: RecommendationsResp;
  /** The window's most surprising phase runs (learning loop phase 13). */
  surprises: { surprises: RetroSurprise[] };
  /**
   * True when at least one section's query failed. Those sections come back
   * EMPTY, not zero — `partialSections` names them so the UI can say so.
   */
  partial: boolean;
  partialSections: string[];
}

/** One scored phase run in a retro window — mirrors retroSurpriseDTO. */
export interface RetroSurprise {
  phaseId: number;
  plan: string;
  phase: string;
  index: number;
  top: string;
  summary: string;
  sessionUuid: string;
  computedAt: string;
}

/** Lifecycle of a saved system analysis (migration 0061). */
export type RetroAnalysisStatus =
  | 'running'
  | 'proposed'
  | 'accepted'
  | 'dismissed'
  | 'planned'
  | 'failed';

/**
 * One saved analysis of a retro window, written by the system-improver agent
 * and gated by the operator. Nothing downstream — no workspace write, no
 * planning session — happens before `accepted`.
 */
export interface RetroAnalysis {
  id: number;
  windowFrom: string;
  windowTo: string;
  /** Project slug; '' = the whole fleet. */
  scope: string;
  /** sha256 of the digest this analysis was written from. */
  digestSha256: string;
  markdown: string;
  /** Distinct [E:kind:id] citations the analysis carries. */
  citations: number;
  status: RetroAnalysisStatus;
  /** Verbatim failure reason; '' unless status is 'failed'. */
  error: string;
  /** Set when status is 'planned'. */
  planningSessionUuid: string;
  createdAt: string;
  decidedAt: string | null;
}

export interface RetroAnalysisResp {
  analysis: RetroAnalysis | null;
}

/** 202 body of POST /api/retro/analysis/{id}/plan. */
export interface RetroPlanStarted {
  sessionUuid: string;
  /** DB path slug, for the /p/<slug>/planning deep link. */
  projectSlug: string;
  analysis: RetroAnalysis | null;
}

/**
 * 409 body when the target project already has a planning run in flight. It
 * carries the ACTIVE session so the UI can link there instead of showing a
 * bare status code.
 */
export interface RetroPlanConflict {
  error: string;
  sessionUuid: string;
  projectSlug: string;
}

export interface RetroReportResp {
  report: RetroReport;
  /**
   * Deterministic markdown rendering of the report: the evidence text the
   * system-improver agent reads, every line ending in `[E:kind:id]` citation
   * markers. The same report always renders byte-identically.
   */
  digest: string;
  /** True when sections were dropped to fit the digest budget. */
  digestTruncated: boolean;
  /** sha256 of `digest` — what an analysis row is pinned to. */
  digestSha256: string;
}

/** POST /api/retro/advise outcome tally. */
export interface AdviseStats {
  proposed: number;
  updated: number;
  adopted: number;
  verified: number;
}

// --- fusion phase 12 — project memory surface --------------------------------

/** memory file kind: which of a project's three memory roots it comes from. */
export type MemoryKind = 'claude-md' | 'auto-memory' | 'serena';

/** One listed memory file (GET /api/projects/{id}/memory). */
export interface MemoryFile {
  kind: MemoryKind;
  /** Absolute on-disk path — the opaque ?path= handle for read/write. */
  path: string;
  /** Display basename. */
  name: string;
  sizeBytes: number;
  /** RFC3339 file mtime. */
  updatedAt: string;
  /** False in readonly mode — the editor shows a read-only badge. */
  writable: boolean;
}

export interface MemoryListResp {
  files: MemoryFile[];
}

/** GET /api/projects/{id}/memory/file?path= — one file's content + hash. */
export interface MemoryFileContent {
  path: string;
  kind: MemoryKind;
  content: string;
  /** sha256 of content — the base_hash handle for the next versioned PUT. */
  hash: string;
  writable: boolean;
}

// --- agent-memory phase 3 — auto-memory index consolidation ------------------

/** One index entry in a consolidation plan (move or held-back). */
export interface MemoryConsolidateAction {
  title: string;
  /** Link target as written in MEMORY.md, e.g. `order-line-items.md`. */
  file: string;
  hook: string;
  /** 1-based line number in MEMORY.md. */
  lineNo: number;
  /** Why it moves, or why it was held back. */
  reason: string;
}

/** The dry-run plan: what consolidation would do, and nothing it did. */
export interface MemoryConsolidatePlan {
  dir: string;
  indexPath: string;
  indexBytes: number;
  /** Index entries parsed (headings and prose are not counted). */
  totalLines: number;
  /** Entries carrying a closed marker — including the held-back ones. */
  closedCount: number;
  /** closedCount / totalLines, 0..1. */
  closedShare: number;
  closedDir: string;
  move: MemoryConsolidateAction[];
  keep: MemoryConsolidateAction[];
}

/** What an apply actually did (absent on a dry run). */
export interface MemoryConsolidateResult {
  moved: string[];
  closedDir: string;
  backupId?: string;
  indexPath: string;
}

/** POST /api/memory/consolidate?path=&dry_run= body. */
export interface MemoryConsolidateResp {
  dryRun: boolean;
  plan: MemoryConsolidatePlan;
  result?: MemoryConsolidateResult;
  /**
   * Set when an apply failed part-way (the daemon answers 500 with the plan and
   * the partial result ALONGSIDE the message). `result.moved` and
   * `result.backupId` are then the recovery handles; the index may still list
   * files that have already left the directory.
   */
  error?: string;
}

// --- memory-engineering phase 1/2 — stale-fact lint -------------------------

/** One stale claim: a memory line that calls a PR open after history says it merged. */
export interface MemoryLintFinding {
  /** Absolute path of the memory file (the same handle as MemoryFile.path). */
  file: string;
  /** 1-based line number of the claim. */
  lineNo: number;
  pr: number;
  /** The claim text as written, trimmed. */
  claim: string;
  mergeSha: string;
  /** RFC3339 commit time of the merge. */
  mergedAt: string;
}

/** GET /api/projects/{id}/memory/lint — empty findings is the healthy state. */
export interface MemoryLintReport {
  dir: string;
  project: string;
  /** Memory files scanned. */
  files: number;
  /** PR claims parsed (stale or not). */
  claims: number;
  findings: MemoryLintFinding[];
}

/** 409 body of a PUT whose base_hash no longer matches disk. */
export interface MemoryConflict {
  error: string;
  disk_hash: string;
  base_hash: string;
}

// --- self-improvement phase 4 — agent change proposals -----------------------

/**
 * agent_change_proposals.status lifecycle (migrations 0021 + 0074).
 * `needs_target` is a routed skill recommendation whose SKILL.md could not be
 * resolved from the lesson's action line — real evidence, unknown file, waiting
 * for an operator to point it somewhere (or dismiss it).
 */
export type ProposalStatus =
  | 'proposed'
  | 'approved'
  | 'applied'
  | 'rejected'
  | 'failed'
  | 'needs_target';

/** agent_change_proposals.target_kind (migration 0074) — which file is edited. */
export type ProposalTargetKind = 'agent' | 'skill';

/**
 * One agent-rewrite proposal (internal/improve): a unified diff against an
 * agent definition file, generated from advisor evidence and gated behind a
 * human Approve → apply/PR pipeline.
 */
export interface AgentChangeProposal {
  id: number;
  /** Links back to the accepted recommendation, or null for the ad-hoc trigger. */
  recommendation_id: number | null;
  /** Registry key (normalized) for an agent target; the lesson identity for a skill target. */
  agent: string;
  /** Repo-relative agent file path; '' on a skill proposal. */
  agent_path: string;
  /** Which kind of file this proposal edits (migration 0074). */
  target_kind: ProposalTargetKind;
  /** Repo-relative SKILL.md path; '' on an agent proposal or an unresolved one. */
  target_path: string;
  /** sha256 of the agent content the diff was generated against. */
  base_sha256: string;
  /** Unified diff. */
  diff: string;
  /** Model's per-hunk rationale. */
  rationale: string;
  status: ProposalStatus;
  /** Populated when status is 'failed' or a recoverable apply error occurred. */
  error: string | null;
  /** Populated once the PR is opened (status 'applied'). */
  pr_url: string | null;
  created_at: string;
  decided_at: string | null;
  /**
   * Harness² phase 3 (migration 0135). Optional so a payload from an older
   * daemon still type-checks; the current daemon always sends them.
   * `outcome: 'kept_base'` is the model's KEEP_BASE answer on a 'rejected'
   * row — not an operator rejection.
   */
  outcome?: ProposalOutcome;
  /** The single hunk lens, or 'mixed'; '' on KEEP_BASE and older rows. */
  lens?: ProposalLens;
  /** The FORM line: where on the form ladder the change belongs. */
  form?: ProposalForm;
  /** Changes in a form the one-file rewriter cannot make. */
  suggested_followups?: ProposalFollowup[];
  /** Non-blocking warnings (always-on net growth). */
  warnings?: string[];
}

/** agent_change_proposals.outcome (migration 0135). */
export type ProposalOutcome = '' | 'kept_base';

/** agent_change_proposals.lens (migration 0135). */
export type ProposalLens = '' | 'procedure' | 'knowledge' | 'mixed';

/** agent_change_proposals.form (migration 0135) — the form ladder rung, or keep_base. */
export type ProposalForm = '' | 'skill' | 'script' | 'subagent' | 'hook' | 'always-on' | 'keep_base';

/** One follow-up the rewriter could not make itself; form '' when unrecognised. */
export interface ProposalFollowup {
  form: '' | 'skill' | 'script' | 'subagent' | 'hook' | 'always-on';
  text: string;
}

export interface ProposalsResp {
  proposals: AgentChangeProposal[];
}

// --- Harness² phase 4 — proposal probes (migration 0136) ---------------------

/**
 * proposal_probes.blind_choice. base/variant/tie — the blind judge's pick on a
 * case where both sides agree on the hard assertions; skipped — they disagree
 * (the deterministic result decides) or the judge failed; capped — the USD cap
 * stopped the job; no_suite — the target has no promptfoo suite.
 */
export type ProbeChoice = 'base' | 'variant' | 'tie' | 'skipped' | 'capped' | 'no_suite';

/**
 * Which step wrote a probe row: promptfoo — the agent's eval suite, one turn
 * per case; bench — the frozen bench (evals/bench), a whole session per task
 * graded by its check.sh.
 */
export type ProbeSource = 'promptfoo' | 'bench';

/** One proposal_probes row — one suite case or bench task, base vs variant. */
export interface ProposalProbe {
  id: number;
  proposal_id: number;
  job_id: string;
  source: ProbeSource;
  /** The suite case's description or the bench task id ('' on a no_suite row). */
  task_id: string;
  /** Every hard assertion (bench: check.sh) passed on that side; null when it did not run. */
  base_pass: boolean | null;
  variant_pass: boolean | null;
  blind_choice: ProbeChoice;
  /** Judge reason (≤6 lines, with the A/B key) or why the case was skipped. */
  reason: string;
  usd: number;
  created_at: string;
}

/** The daemon's in-memory state of one probe job (lost on restart). */
export interface ProbeJob {
  id: string;
  proposal_id: number;
  source: ProbeSource;
  status: 'running' | 'done' | 'failed';
  error?: string;
  usd: number;
  max_usd: number;
  started_at: string;
  finished_at?: string;
}

/** GET /api/improve/proposals/{id}/probes. */
export interface ProposalProbesResp {
  proposal_id: number;
  /** The promptfoo step's cap (SWARMERY_PROBE_MAX_USD). */
  max_usd: number;
  /** The bench step's own cap (SWARMERY_PROBE_BENCH_MAX_USD). */
  bench_max_usd: number;
  jobs: ProbeJob[];
  /** Newest job first, cases in run order. */
  probes: ProposalProbe[];
}

// --- Phase 2 — approvals + hooks (frozen at gate 2.2) ------------------------

/** permission_requests.status */
export type PermissionRequestStatus =
  | 'pending'
  | 'approved'
  | 'denied'
  | 'expired'
  | 'resolved_elsewhere';

/**
 * One `permission_requests` row — the approval identity minted by the daemon
 * (the PermissionRequest hook stdin carries no tool_use_id; see
 * docs/hooks-protocol.md and docs/hooks-format.md E1/E11).
 */
export interface PermissionRequest {
  id: number;
  sessionId: number;
  toolName: string;
  /** The PermissionRequest hook stdin, verbatim (permission_requests.request_json TEXT). */
  requestJson: string;
  status: PermissionRequestStatus;
  requestedAt: string;
  resolvedAt: string | null;
  /**
   * dashboard | terminal | mobile | rule | restart — free-form string in the
   * frozen contract. `restart` = expired by the boot heal because its hook
   * died with a previous daemon (docs/hooks-protocol.md amendment 3).
   */
  resolvedVia: string | null;
  /** Human-entered deny/approve reason; delivered to Claude verbatim on deny. */
  reason: string | null;
  expiresAt: string;
  /**
   * '' = ordinary; 'prod-deploy' = a production deploy: never auto-approved,
   * handed to the session's own terminal (resolvedVia 'local-only'), and
   * refused with 403 by remote approve/answer. Optional because an older
   * daemon omits it — treat absent as ''.
   */
  riskClass?: '' | 'prod-deploy';
  /**
   * How the request reached the daemon: 'mod' = answered inside the session by
   * the swarmery-link mod (no hook process); 'shim' = through the hook process.
   * Optional because an older daemon omits it — render nothing when absent.
   */
  channel?: ApprovalChannel;
}

/** The transport that carried a permission request (see PermissionRequest.channel). */
export type ApprovalChannel = 'shim' | 'mod';

// --- needs-you queue (GET /api/needs-you; internal/api/needs_you.go) ---------

/**
 * What blocks on the operator: a pending approval, a pending AskUserQuestion,
 * a production deploy handed to the session's own terminal, a session that
 * ended its turn waiting for a typed reply, a recently failed session, a plan
 * phase whose one state (`PhaseState`) waits on the operator (`phase`: an open
 * decision, a failed verification, a landing step, a hand check — answered in
 * the phase's own details), or a plan phase whose active stage stopped working
 * (`stalled_phase`, ranked just below approval).
 */
export type NeedsYouKind =
  | 'approval'
  | 'stalled_phase'
  | 'question'
  | 'prod_deploy_local'
  | 'awaiting_reply'
  | 'failed'
  | 'phase'
  | 'worktree_cleanup';

/** The plan phase behind a `phase` / `stalled_phase` item (Go needsYouPhase). */
export interface NeedsYouPhase {
  taskId: number;
  /** tasks.external_id — what the Plans deep link addresses. */
  planExternalId: string;
  planTitle: string;
  phaseId: number;
  seq: number;
  name: string;
  /** Reviewer-found decisions the executor did not declare; absent = 0. */
  undeclaredDecisions?: number;
}

/** One behaviour the phase doc did not specify (Go implicitDecisionDTO): declared
 *  by the executor in its Completion Report, or found by the reviewer. `file` is
 *  '' and `line` 0 when not given. */
export interface ImplicitDecision {
  what: string;
  file: string;
  line: number;
}

// The phase state types (PhaseState, PhaseStateBlocker, …) live with the phase
// DTOs below; PhaseStateCode is the blocker-code union under its queue-side name.
export type PhaseStateCode = PhaseStateBlockerCode;

/** A `stalled_phase` item's diagnosis — also on the approval item a
 *  permission-pending stall was folded into (Go needsYouStall). */
export interface NeedsYouStall {
  stage: StallStage;
  reason: StallReason;
  sinceMinutes: number;
}

/** One refusal the phase-guard hook logged to the run's `.swarmery/guard.log`. */
export interface GuardLogLine {
  at: string;
  tool: string;
  path: string;
  reason: string;
  /** Not the hook's four tab-separated fields; `reason` is then the raw line. */
  malformed?: boolean;
}

/** A doc block that could not be read (Go mdfence.ParseError). */
export interface GuardParseError {
  kind: 'absent' | 'unparsable';
  line: number;
  reason: string;
}

/**
 * The guard check of a finished phase run (Go phaserun.GuardResult, stored as
 * guard_json — migration 0124). `{}` on a review written before it, so every
 * field is optional.
 */
export interface GuardSummary {
  hasGuard?: boolean;
  protectedPaths?: string[];
  allow?: string[];
  /** Files under a protected glob the run changed (committed, uncommitted or new). */
  protectedChanged?: string[];
  /** The lent doc copy was changed outside the executor's own edits, or is gone. */
  docCopyMismatch?: boolean;
  docCopyMissing?: boolean;
  guardBlocks?: GuardLogLine[];
  guardBlocksTotal?: number;
  malformedLogLines?: number;
  parseError?: GuardParseError | null;
  base?: string;
  diffError?: string;
}

/** One answer a decision offers. */
export interface DecisionOption {
  id: string;
  label: string;
  /** What follows from choosing it — an agent-declared stop's options carry
   *  one; guard and review options do not. */
  consequence?: string;
}

/**
 * A phase's open guard decision, as its card carries it (Go needsYouDecision):
 * the run touched protected paths, and the operator allows them into scope or
 * rejects. Answered through
 * POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}.
 */
export interface NeedsYouDecision {
  taskId: number;
  phaseId: number;
  /** `D-n` within the plan. */
  decisionId: string;
  /** "stop" (a guard decision) or "review" (a review cycle that did not settle);
   *  absent from an older daemon, which only had guard decisions. */
  source?: 'stop' | 'review';
  question: string;
  options: DecisionOption[];
  guard: GuardSummary;
  /** An agent-declared stop (verify-not-trust phase 10) — absent for a guard or
   *  review decision. The trigger verbatim: out-of-scope | protected-path |
   *  access-error | criterion-impossible, unless `flags` says
   *  stop_trigger_unknown. */
  trigger?: string;
  /** The stop block's one-sentence reason. */
  reason?: string;
  /** The stop block's lints: stop_trigger_unknown, stop_options_count,
   *  stop_reason_missing, stop_option_invalid, stop_paths_rejected. A guard
   *  decision carries stop_paths_rejected alone when vetting dropped a path. */
  flags?: string[];
  /** Exactly the files answering allow-add-to-scope adds to the guard's
   *  `allow:` list: literal repo-relative files under a protected glob, vetted
   *  by the daemon whatever named them (the run's changed file names, guard.log,
   *  a protected-path stop's `paths:`). Never a glob or a directory. */
  paths?: string[];
  /** The operator may answer in their own words: POST {option: "other", note}. */
  freeText?: boolean;
}

/** How a cleanup candidate's content is known to be in main (internal/wtcleanup). */
export type CleanupProofKind = 'landing' | 'content-diff';

/** One listed worktree of a `worktree_cleanup` item (Go cleanupCandidateDTO). */
export interface NeedsYouCleanupCandidate {
  /** worktree_cleanup_proposals.id of this path. */
  id: number;
  path: string;
  branch: string;
  /** "<plan> · Phase <seq>: <name>" or "<external-id>: <title>". */
  owner: string;
  phaseId: number | null;
  taskId: number | null;
  /** Plans deep link of a phase's worktree; absent for a board card's. */
  planExternalId?: string;
  phaseSeq?: number;
  /** landing: the phase's PR merged · content-diff: merging the branch into main changes nothing. */
  proofKind: CleanupProofKind;
  proofDetail: string;
  /** The last failed apply of this path — it stays listed for a retry. */
  error?: string;
}

/** A `worktree_cleanup` item's payload (Go needsYouCleanup). */
export interface NeedsYouCleanup {
  /** The proposal POST /api/worktree-cleanup/{id}/apply addresses. */
  id: number;
  repoRoot: string;
  /** Closed phases/cards whose content is proven in main — the only removable rows. */
  candidates: NeedsYouCleanupCandidate[];
  /** Closed owners whose content is NOT proven in main: counted, never listed. */
  withoutProof: number;
}

/** One path's outcome of an apply (Go wtcleanup.PathOutcome). */
export interface WorktreeCleanupPathOutcome {
  path: string;
  /** removed | gone | refused | failed | already-decided | not-proposed | no-proof | branch-changed | head-changed | owner-active | repo-error */
  outcome: string;
  salvageBranch?: string;
  reason?: string;
}

/** POST /api/worktree-cleanup/{id}/apply (Go wtcleanup.ApplyResult). */
export interface WorktreeCleanupApplyResult {
  id: number;
  repoRoot: string;
  paths: WorktreeCleanupPathOutcome[];
}

/** Haiku-extracted reply card for an awaiting_reply item (always null until phase 4). */
export interface ReplySuggestion {
  question: string;
  options: string[];
  recommended: string;
}

/** One blocker in the needs-you queue. */
export interface NeedsYouItem {
  kind: NeedsYouKind;
  /** 0 for a `phase` item (a plan phase blocks, not a session). */
  sessionId: number;
  sessionUuid: string;
  /** COALESCE(custom_title, title, first 8 chars of the session uuid); for a
   * phase item, "<plan> · Phase <seq>: <name>". */
  sessionName: string;
  projectSlug: string;
  /** permission_requests.id — approval, question and prod_deploy_local only. */
  requestId: number | null;
  toolName: string;
  /** ≤200 chars: the tool argument, the question text, or the head of an awaiting_reply question. */
  preview: string;
  /** awaiting_reply: last paragraph of the newest main-thread assistant prose, ≤600 chars. */
  question: string;
  /** That paragraph contains a '?' — a display hint only, never a filter. */
  asksQuestion: boolean;
  blockingSince: string;
  blockingSeconds: number;
  /** The session's terminal deep link (WARP_FOCUS_URL), when known. */
  termFocusUrl: string | null;
  suggestion: ReplySuggestion | null;
  /** `phase` / `stalled_phase`: the phase to open — and on an approval item a
   *  permission-pending stall was folded into. Absent on every other item. */
  phase?: NeedsYouPhase;
  /** `stalled_phase`, and an approval a permission-pending stall was folded into. */
  stall?: NeedsYouStall;
  /** `worktree_cleanup` only: the proposals of one repository (sessionName is its directory name). */
  cleanup?: NeedsYouCleanup;
  /** approval items only: the transport of the permission request. Absent on an older daemon. */
  channel?: ApprovalChannel;
  /** `phase` only: the phase's one state — its blocker is why it is listed. */
  state?: PhaseState;
}

/** GET /api/needs-you — items sorted oldest blocker first. */
export interface NeedsYouResponse {
  items: NeedsYouItem[];
  generatedAt: string;
}

/**
 * One auto-approve rule (control-plane v2 — approval_rules row). A matching
 * enabled rule resolves incoming permission requests as approved with
 * resolvedVia 'rule'; the request row stays in History as the audit trail.
 */
export interface ApprovalRule {
  id: number;
  /** null = applies to every project. */
  projectId: number | null;
  projectSlug: string | null;
  /**
   * `Tool` (exact tool, any input) or `Tool(argGlob)` — `*` matches any run
   * of characters in the tool's argument (Bash → command PREFIX, Read/Write/
   * Edit → file_path, WebFetch → url, Glob/Grep → pattern).
   */
  toolPattern: string;
  action: 'approve';
  enabled: boolean;
  note: string | null;
  createdAt: string;
  /**
   * 'manual' (hand-written) or 'preset' (compiled from a project's permission
   * preset, fusion phase 11). Managed ('preset') rules are read-only in the
   * manual rules UI — the preset owns their lifecycle.
   */
  source: 'manual' | 'preset';
}

/* ----- permission presets (fusion phase 11 — DESIGN.md §2 item 11) ----- */

/** The three presets, over the low-level approval_rules. */
export type PermissionPreset = 'unrestricted' | 'approval-required' | 'locked-down';

/** Per-category override policy — two states only ("block" is out of scope). */
export type CategoryPolicy = 'allow' | 'ask';

/** One category's resolved policy under the current preset + overrides. */
export interface PermissionCategory {
  category: string;
  patterns: string[];
  policy: CategoryPolicy;
}

/** GET /api/projects/{id}/permission-preset — the effective policy view. */
export interface PermissionPresetView {
  projectId: number;
  preset: PermissionPreset;
  overrides: Record<string, CategoryPolicy>;
  /** true iff preset === 'locked-down' — the dispatcher refuses this project's tasks. */
  lockedDown: boolean;
  categories: PermissionCategory[];
}

/** PUT body for setting a project's permission preset. */
export interface PermissionPresetInput {
  preset: PermissionPreset;
  overrides?: Record<string, CategoryPolicy>;
  /** Required (→ true) when the change escalates privileges (R13); else 428. */
  confirm?: boolean;
}

/** The 428 payload when a privileged change needs explicit confirmation. */
export interface PermissionEscalation {
  error: string;
  reason: string;
  escalations: string[];
}

/** WS event names — frozen; MVP trio implemented by Agent A, permission_* added at gate 2.2 (phase 2). */
export type WSMessageType =
  | 'session_started'
  | 'session_updated'
  | 'event_appended'
  | 'permission_requested'
  | 'permission_resolved'
  | 'system_item_updated'
  | 'task_updated'
  | 'plan_updated'
  | 'task_deleted'
  | 'phase_surprise'
  | 'link_command'
  | 'turn_surprise'
  | 'swarm_message'
  | 'swarm_claim';

/** Messages pushed over /api/ws — see docs/ws-protocol.md. */
export type WSMessage =
  | { type: 'session_started'; payload: Session }
  | { type: 'session_updated'; payload: Session }
  | { type: 'event_appended'; payload: { sessionId: number; event: Event } }
  | { type: 'permission_requested'; payload: PermissionRequest }
  | { type: 'permission_resolved'; payload: PermissionRequest }
  | { type: 'system_item_updated'; payload: SystemItemUpdate }
  | { type: 'task_updated'; payload: BoardTask }
  | { type: 'plan_updated'; payload: { taskId: number; projectId: number } }
  /** A board row was permanently deleted — ids only, the row cannot be hydrated. */
  | { type: 'task_deleted'; payload: { taskId: number; projectId: number } }
  /** A finished phase run's surprise score first reached SWARMERY_SURPRISE_NOTIFY
   *  (learning loop phase 13). Advisory attention, at most once per run. */
  | { type: 'phase_surprise'; payload: PhaseSurpriseAttention }
  /** A swarmery link control command moved (queued → delivered → done /
   *  failed / expired) — docs/mods-link-protocol.md "Live updates". */
  | { type: 'link_command'; payload: LinkCommandNote }
  /** A swarmery link turn got both forecast halves and was scored
   *  (docs/mods-link-protocol.md "Forecast"). Advisory; a refetch signal. */
  | { type: 'turn_surprise'; payload: TurnSurprise }
  /** A swarm message row was stored, paired or acked (phase 6). A refetch signal. */
  | { type: 'swarm_message'; payload: { sessionId: number; projectId: number } }
  /** A project's live file claims changed (phase 6). A refetch signal. */
  | { type: 'swarm_claim'; payload: { projectId: number } };

/** Payload of the phase_surprise WS frame. */
export interface PhaseSurpriseAttention {
  taskId: number;
  projectId: number;
  phaseId: number;
  phaseName: string;
  planTitle: string;
  sessionUuid: string;
  index: number;
  top: string;
  summary: string;
}

/** Component names of a turn's surprise vector (internal/turnforecast). */
export type TurnSurpriseComponent =
  | 'unexpected_files'
  | 'missed_files'
  | 'tests_miss'
  | 'steps_miss'
  | 'overconfidence';

/** One scored turn — mirrors turnforecast.Turn; also the turn_surprise payload. */
export interface TurnSurprise {
  id: number;
  sessionId: number;
  sessionUuid: string | null;
  projectId: number | null;
  runId: string;
  turnSeq: number;
  startedAt: string;
  surprise: number;
  /** The largest component — a TurnSurpriseComponent, typed as string so an
   *  unknown future name still renders. */
  top: string;
  model: string;
}

/** One confidence bin of the turn-forecast calibration — mirrors turnforecast.Bin.
 *  An empty bin (n = 0) carries null meanConfidence and hitRate. */
export interface TurnForecastBin {
  lo: number;
  hi: number;
  n: number;
  meanConfidence: number | null;
  hitRate: number | null;
}

/** GET /api/insights/turn-forecasts — turnForecastsDTO in internal/api/link_forecast.go. */
export interface TurnForecastsResp {
  days: number;
  n: number;
  /** n < 30: too few scored turns to read the curve. */
  tooFew: boolean;
  bins: TurnForecastBin[];
  /** The window's most surprising turns, highest first (at most 10). */
  top: TurnSurprise[];
  avgForecastTokens: number | null;
}

// --- Fusion phase 1: task board — additive contracts --------------------------

/** Closed set of kanban columns (Fusion builtin:coding semantics). */
export type BoardColumn =
  | 'triage'
  | 'todo'
  | 'in_progress'
  | 'in_review'
  | 'done'
  | 'archived';

/** Accepted task priority tokens (mapped to the INTEGER priority column server-side). */
export type TaskPriority = 'urgent' | 'high' | 'normal' | 'low';

/**
 * Where a board card came from. 'manual' is a hand-written card (the default
 * every pre-capture row carries); 'session' and 'llm' are minted by capture and
 * are never creatable over HTTP — see insertCapturedTask in tasks_board.go.
 * 'verify-fix' is minted by the verifier when a graded card FAILS (createFixTask
 * in internal/verify/service.go). It was missing from this union, so consumers
 * were written against an incomplete set — and the one that indexes a Record by
 * origin crashed the card renderer on the first fix card that reached the board.
 */
export type TaskOrigin = 'manual' | 'session' | 'llm' | 'verify-fix' | 'github';

/**
 * Where a captured card came from — Go: boardTaskSourceDTO (migration 0066).
 *
 * The whole object is null on `BoardTask.source` for a hand-written card AND for
 * a verifier fix task, so "was this captured?" is one null check instead of a
 * compare against `origin` — a fix card has a non-manual origin and no capture
 * provenance at all, which is precisely the case an origin test gets wrong.
 */
export interface BoardTaskSource {
  /**
   * The session the card was captured FROM. Not the session it runs in —
   * `tasks.session_id` is that one, and confusing the two is the documented trap
   * (plan README, board redesign v2).
   */
  sessionId: number | null;
  /** uuid of the transcript record the card was minted from; null on older rows. */
  turnUuid: string | null;
  /**
   * The session's opening prompt, clipped at capture (400 runes for new
   * captures; rows backfilled by 0066 keep the full original excerpt).
   */
  quote: string | null;
  /**
   * Files that session had touched by capture time (≤20). Never null inside a
   * non-null source — the DTO writes `[]`.
   */
  files: string[];
}

/**
 * A dispatchable board task — response of POST/PATCH /api/board/tasks, item of
 * GET /api/board/tasks, and the `task_updated` WS payload. Mirrors
 * boardTaskDTO in internal/api/tasks_board.go. Dispatcher-owned fields
 * (branch, worktreePath, startPoint, dispatchError, retryCount,
 * verifyRetryCount, verifyVerdict, verifyDetail) are read-only from the client.
 */
export interface BoardTask {
  id: number;
  externalId: string;
  projectId: number;
  projectSlug: string | null;
  title: string;
  prompt: string;
  priority: TaskPriority;
  status: string;
  boardColumn: BoardColumn;
  paused: boolean;
  userPaused: boolean;
  dependencies: string[];
  model: string | null;
  /** Selected execution recipe name (fusion phase 13); null = default 'standard'. */
  playbook: string | null;
  fileScope: string[];
  /** Free-form card marks (0049). Lowercase slugs; empty array, never null. */
  labels: string[];
  branch: string | null;
  worktreePath: string | null;
  /**
   * SHA the worktree was pinned to at admission (0051) — the base verification
   * diffs against. Null on a card that was never admitted, and on rows
   * dispatched before the column existed.
   */
  startPoint: string | null;
  dispatchError: string | null;
  /** Dispatcher's no-progress heal budget. Distinct from `verifyRetryCount`. */
  retryCount: number;
  /** Verification's fix-chain budget (0051). Distinct from `retryCount`. */
  verifyRetryCount: number;
  verifyVerdict: string | null;
  verifyDetail: string | null;
  /**
   * One-line outcome of the card: the sentinel line the dispatcher recorded on a
   * no-op exit, or the URL of the PR `land` opened (board redesign phase 3). It
   * was always on the row; the board only started showing it with the review loop.
   */
  resultNote: string | null;
  /** Registry agent name this card dispatches as; null = a plain run. */
  agent: string | null;
  /** Where the card came from: hand-written, captured from a session, or LLM-suggested. */
  origin: TaskOrigin;
  /** Session a captured card was minted from; null for manual cards. */
  originSessionId: number | null;
  /**
   * Capture provenance as one nullable object (0066) — the turn, the quote and
   * the files behind `origin`. Null for a manual card and for a verifier fix
   * task. `originSessionId` above is the same id, kept for the callers that
   * predate this field.
   */
  source: BoardTaskSource | null;
  /**
   * When the inbox sweeper will retire this card (RFC3339), or null when the
   * sweep can never touch it — taskcap.StaleAfter under the daemon's
   * SWARMERY_INBOX_TTL. Derived per request, never stored.
   *
   * NULL MEANS "NEVER EXPIRES", not "expired long ago": the sweeper only touches
   * non-manual cards sitting in triage with no worktree, so most cards on the
   * board carry null here. Read it with `isStale`/`staleLabel` in boardModel —
   * `new Date(task.staleAfter) < now` on a null yields 1970 and marks half the
   * board archivable.
   */
  staleAfter: string | null;
  /**
   * The exact first-stage prompt the dispatcher handed the runner — the audit of
   * what actually went to the agent. Null until the card has been dispatched.
   */
  dispatchedPrompt: string | null;
  /**
   * How many permission requests this card's run is waiting on. Never null: a
   * card that never ran and a card whose run has nothing pending both read 0,
   * which is exactly what `needsMe` means by "not waiting on me".
   *
   * The server counts through the RUN session — the explicit task↔session links
   * plus the uuid the dispatcher parks before spawning — so a mid-run card, whose
   * link is not reconciled until the stage exits, is still counted. It is NOT the
   * capture session (`source.sessionId`): that session's approvals belong to the
   * person sitting in it.
   *
   * Refreshed by the board's own reads. An approval landing or being answered
   * emits no `task_updated` frame, so the number converges on the 60s reconcile
   * rather than instantly — good enough for a filter, not a live counter.
   */
  pendingApprovalCount: number;
  /**
   * External id of the WORKSPACE task this card's micro-plan became — the Plans
   * page entry for the same unit of work. A dispatched card materializes a
   * single-phase plan so its outcome is evidence in a doc (ticked checkboxes, a
   * Completion Report) instead of the column someone dragged it to. Null when the
   * card has no micro-plan, or before the scanner has indexed the dir.
   */
  planExternalId: string | null;
  /**
   * Derived server-side on every request, never stored: whether a task that
   * claims to be running actually is, and the evidence behind that verdict.
   * OMITTED (not null) when there is no hint to give — absence is the signal —
   * which is why these two are optional rather than nullable.
   */
  staleness?: string;
  stalenessReason?: string;
  columnMovedAt: string | null;
  createdAt: string;
}

// --- board redesign phase 3: the review loop ---------------------------------

/** One commit on a card's run branch (item of `TaskDiff.commits`). */
export interface TaskDiffCommit {
  sha: string;
  subject: string;
}

/**
 * One changed path with its line deltas. A binary file reports 0/0 — git prints
 * no counts for one, and the path is what the file table is for.
 */
export interface TaskDiffFile {
  path: string;
  additions: number;
  deletions: number;
}

/**
 * GET /api/board/tasks/{id}/diff — what the agent committed on this card's run
 * branch, measured from the start point admission pinned it to. Mirrors
 * taskDiffDTO in internal/api/tasks_diff.go.
 */
export interface TaskDiff {
  /** The pinned start-point SHA the branch is measured against. */
  base: string;
  branch: string;
  commits: TaskDiffCommit[];
  files: TaskDiffFile[];
  /** Unified diff, capped at 200 KB — see `patchTruncated`. */
  patch: string;
  patchTruncated: boolean;
}

/** POST /api/board/tasks/{id}/discard — 200 once the branch is gone. */
export interface DiscardTaskResponse {
  /** False when the branch was already gone: discarding is idempotent. */
  deleted: boolean;
  branch: string;
  task: BoardTask;
}

/** POST /api/board/tasks/{id}/land — 200 once the PR exists and the card is done. */
export interface LandTaskResponse {
  prUrl: string;
  branch: string;
  task: BoardTask;
  /** The provider's vocabulary for the change request just opened. */
  terms?: VcsTerms;
}

// --- fusion phase 13: playbooks (selectable workflows) ------------------------

/** One stage of a playbook: a name + its prompt-template body. */
export interface PlaybookStage {
  name: string;
  body: string;
}

/** Verify strictness knob a playbook hands to auto-verification (Phase 6). */
export type PlaybookVerify = 'strict' | 'normal' | 'off';

/** Where a resolved playbook came from (built-in vs project-local override). */
export type PlaybookSource = 'builtin' | 'project';

/**
 * The `--permission-mode` a playbook's runs spawn under. `''` (the neutral
 * default every built-in ships) inherits the daemon's global knob; `'default'`
 * means the flag is omitted entirely.
 */
export type PlaybookPermissionMode = '' | 'bypassPermissions' | 'acceptEdits' | 'default';

/**
 * A playbook — item of GET /api/playbooks. Mirrors playbookDTO in
 * internal/api/playbooks.go. Structure is read-only in the UI; a project makes
 * a built-in's prompts editable by duplicating it (POST …/duplicate).
 */
export interface Playbook {
  name: string;
  description: string;
  model: string;
  verify: PlaybookVerify;
  /** Spawn permission mode; '' = inherit the daemon's global knob. */
  permissionMode: PlaybookPermissionMode;
  source: PlaybookSource;
  stages: PlaybookStage[];
  /** On-disk path of a project playbook (""/absent for a built-in). */
  path: string;
}

/** Response of POST /api/projects/{id}/playbooks/{name}/duplicate. */
export interface DuplicatePlaybookResponse {
  name: string;
  path: string;
  hint: string;
}

/**
 * GET /api/dispatch — dispatcher runtime snapshot (fusion phase 3). Mirrors the
 * Go `dispatch.Status` struct (internal/dispatch/service.go). Read-only; the
 * status bar derives its pause chip + slot readout from it. `pausedScopes`
 * lists every currently-paused scope key ("global" or "project:<id>").
 */
export interface DispatchStatus {
  enabled: boolean;
  globalPaused: boolean;
  maxConcurrent: number;
  maxWorktrees: number;
  activeRuns: number;
  freeSlots: number;
  pausedScopes: string[];
}

// --- fusion phase 8: planning mode -------------------------------------------

/** Go `planning.PlanningOption` (internal/planning/protocol.go) — one
 * selectable answer of a wizard question. */
export interface PlanningOption {
  id: string;
  label: string;
  description?: string;
  pros?: string[];
  cons?: string[];
  isOther?: boolean;
  /** The one option the planner would pick itself; highlighted in the UI. */
  recommended?: boolean;
}

/**
 * Go `planning.PlanningSummary` — the running plan rebuilt after every answer.
 * `suggestedSize` is a free string on the wire (the protocol asks for S|M|L but
 * the Go side does not enforce the set — mirror, don't narrow).
 */
export interface PlanningSummary {
  title: string;
  description: string;
  proposedChanges?: string[];
  acceptanceCriteria?: string[];
  suggestedSize?: string;
}

/** Go `planning.PlanningQuestion` — one structured interview question. */
export interface PlanningQuestion {
  id: string;
  type: 'single_select' | 'multi_select';
  question: string;
  description?: string;
  options: PlanningOption[];
  runningPlan?: PlanningSummary;
  /** What reversing this decision later would cost (decision ids, migration
   *  0120). Missing on questions stored before the field existed — read as cheap.
   *  A skipped expensive question becomes an `undecided` D-n that holds every
   *  phase depending on it; a skipped cheap one takes the recommended option. */
  costToChange?: PlanningCost;
  /** The planner's one-line why behind costToChange. */
  costReason?: string;
  /** What the daemon repaired while parsing (`question_cost_missing`, …). */
  lints?: string[];
}

/** Go `planning.CostCheap` / `CostExpensive`. */
export type PlanningCost = 'cheap' | 'expensive';

/** Go `planning.wizardAnswer` — the JSON stamped onto a history turn. */
export interface PlanningAnswer {
  kind: 'answer' | 'refine';
  selectedOptionIds?: string[];
  otherText?: string;
  instructions?: string;
}

/**
 * Go `planning.WizardTurn` — one history entry. `question` is null when the
 * stored JSON failed to re-parse (Go sends the pointer); `answer` is null until
 * the operator answered (a PROCEED dismisses a question without an answer).
 */
export interface PlanningTurn {
  seq: number;
  question: PlanningQuestion | null;
  answer: PlanningAnswer | null;
  reasoning: string;
}

/** Go `planning.Stage` — the staged wizard's stages, in order. */
export type PlanningStage = '' | 'spec' | 'plan' | 'phases';

/** The closed wizard status set persisted in planning_sessions.status. */
export type PlanningWizardStatus =
  | 'generating'
  | 'awaiting_answer'
  | 'proceeding'
  | 'awaiting_review'
  | 'done'
  | 'failed'
  | 'cancelled';

/**
 * Go `planning.WizardStatus` (internal/planning/state.go) — GET
 * /api/projects/{id}/planning. Field names are FROZEN (mirrored verbatim from
 * the Go json tags; see TestWizardGET_DTOFieldNames). `sessionUuid` is the
 * pre-generated planner session id (present while active, so the page links to
 * /sessions/{uuid} and matches the transcript before the numeric row is
 * minted); `sessionId` is that numeric row once ingest/the hook mints it (null
 * until then); `startedAt` is the RFC3339 run start.
 *
 * `status` is the wire shape as Go sends it: the EMPTY STRING when the project
 * has no wizard row yet (legacy idle) — NOT null. Kept as `'' |
 * PlanningWizardStatus` rather than the plan sketch's `| null` so the TS type
 * matches the bytes on the wire.
 */
export interface PlanningStatus {
  /** planning_sessions.id — addresses PATCH …/turns/{seq}/cost; 0 when no wizard row. */
  planningSessionId: number;
  active: boolean;
  sessionUuid: string;
  sessionId: number | null;
  startedAt: string | null;
  status: PlanningWizardStatus | '';
  /** The staged wizard's stage (SWARMERY_PLANNING_STAGES): the one being
   * written (`proceeding`) or waiting for review (`awaiting_review`). '' for a
   * one-shot wizard and before the first stage; absent from an older daemon. */
  stage?: PlanningStage;
  currentQuestion: PlanningQuestion | null;
  runningPlan: PlanningSummary | null;
  rawReply: string | null;
  history: PlanningTurn[];
  planDir: string | null;
  /** Wizard mode (plan-revision phase 2): `revise` interviews against an
   * EXISTING plan and stages a diff instead of writing docs. The empty string
   * mirrors the wire ("" when no wizard row exists), same as `status`. */
  mode: 'plan' | 'revise' | '';
  /** Full model ID every turn of this wizard runs on (the first spawn and each
   * resume pass the same `--model`). Empty string when no wizard row exists. */
  model: string;
  /** Reasoning depth every turn of this wizard runs at (the first spawn and each
   * resume pass the same `--effort`). Always a RESOLVED rung — `low`…`max`,
   * never `default` and never `""` when a wizard row exists, because an omitted
   * `--effort` is the CLI's xhigh rather than anything cheaper. Empty string
   * only when no wizard row exists. */
  effort: string;
  /** The workspace task whose plan a `revise` wizard targets; null otherwise. */
  reviseTaskId: number | null;
  /** Why the LAST action did not go through (failed resume spawn, planner
   * process gone). The wizard is back in `awaiting_answer` with the SAME
   * question in that case, which is indistinguishable from the planner asking
   * again — this is the only signal that the answer was never delivered. Null
   * as soon as the next action starts. */
  lastError: string | null;
  /** True when approving the third stage can send the plan for review: the
   * daemon's plan branch mode is on and the plan sits, unignored and local, in
   * the project's specs/. Absent (setting off, an older daemon) means no offer. */
  planPrOffer?: boolean;
}

/** POST /api/projects/{id}/planning → 202 body. */
export interface PlanningStart {
  sessionUuid: string;
}

// --- plan revisions (plan-revision phase 3/4) ---------------------------------
// Go DTOs: internal/api/revisions.go (revisionDTO / revisionDetailFileDTO) and
// the apply 409 body (internal/planrev.Conflict). Field names are FROZEN there.

/** planrev status column — `staged` is the only open state. */
export type RevisionStatus = 'staged' | 'applied' | 'rejected' | 'superseded' | 'failed';

/** Who asked for the revision: the operator, or a blocked-phase diagnosis. */
export type RevisionOrigin = 'operator_revise' | 'phase_diagnosis';

/** What a revision does to one plan doc. */
export type RevisionAction = 'create' | 'update' | 'delete' | 'rename';

/** One file of a revision. The list endpoint sends actions only; the detail
 * endpoint adds `stale` (live file drifted since staging) and `diff` (unified
 * diff against the LIVE bytes at request time). */
export interface RevisionFile {
  docPath: string;
  action: RevisionAction;
  renameFrom?: string;
  /** Detail endpoint only: the live file changed since staging. */
  stale?: boolean;
  /** Detail endpoint only: unified diff, live → proposed. */
  diff?: string;
}

/** Go `revisionDTO` — one revision of GET /api/epics/{taskId}/revisions
 * (newest first) and the `revision` half of GET /api/revisions/{id}. */
export interface PlanRevision {
  id: number;
  status: RevisionStatus;
  origin: RevisionOrigin;
  reason: string;
  /** epic_phases id of the diagnosing phase (origin=phase_diagnosis). */
  triggerPhaseId?: number;
  /** The revise wizard session that staged this revision. */
  sessionUuid?: string;
  /** Staging failure detail (status=failed). */
  error?: string;
  createdAt: string;
  decidedAt?: string;
  decidedBy?: string;
  files: RevisionFile[];
}

/** Go `planrev.Conflict` — one row of the apply 409 body's `conflicts`. */
export interface RevisionConflict {
  docPath: string;
  baseHash: string;
  diskHash: string;
  diff: string;
}

// --- Phase 4: system registry (Stage 1) — additive contracts ------------------

/**
 * system_item_updated payload kind — which registry table itemId points into
 * (agents / skills / hooks / commands / mods). Mirrors the Kind constants in
 * internal/sysscan.
 */
export type SystemItemKind = 'agent' | 'skill' | 'hook' | 'command' | 'mod';

// --- mods-swarmery-link phase 9: System → Mods ---------------------------------
// Go DTOs: internal/api/mods.go (modDTO / modDetailDTO) over internal/modscan's
// Report and Badge. The folder path is served; module source never is.

/** modscan.Badge — one risk marker derived from a mod's hooked events + calls. */
export interface ModBadge {
  level: 'red' | 'yellow' | 'unknown';
  /** The matching rule: "tool.check", "process.*", … ("validate" for unknown). */
  rule: string;
  /** Server-side English label ("can approve tool calls"); the UI localises by rule. */
  label: string;
  /** The events/calls that hit the rule. */
  matches: string[];
}

/** modscan.EnvAccess — env variables a module reads / writes. */
export interface ModEnvAccess {
  reads: string[];
  writes: string[];
}

/** modscan.GatingHook — a hook that can hold the session (structured in validate). */
export interface ModGatingHook {
  module: string;
  pattern: string;
  hook: string;
  hasCatch: boolean;
}

/** GET /api/system/mods — one row (modDTO), ordered by name then dir. */
export interface ModSummary {
  id: number;
  name: string;
  /** "<name>@<marketplace>"; null for a plugin-dir mod. */
  pluginId: string | null;
  /** Absolute plugin root — shown as text, never its module contents. */
  dir: string;
  source: 'cache' | 'plugin-dir';
  version: string | null;
  /** null = validate is retried on the next scan pass. */
  moduleSha: string | null;
  events: string[];
  uses: string[];
  env: ModEnvAccess;
  state: string[];
  risk: ModBadge[];
  errors: string[];
  validatedAt: string | null;
}

/** modscan.Report — the parsed `claude plugin validate --strict --json`. */
export interface ModReport {
  validated: boolean;
  success: boolean;
  errors: string[];
  warnings: string[];
  events: string[];
  uses: string[];
  env: ModEnvAccess;
  state: string[];
  gatingHooks: ModGatingHook[];
  /** The validator's stdout, verbatim (absent on an unvalidated report). */
  raw?: unknown;
}

/** GET /api/system/mods/{id} — the row plus the full report. */
export interface ModDetail extends ModSummary {
  report: ModReport;
}

/** POST /api/system/mods/rescan — sysscan.ModStats of the forced pass. */
export interface ModRescanResult {
  mods: number;
  validated: number;
  parseErrors: number;
  removed: number;
}

/**
 * Payload of `system_item_updated` (phase 4 — system registry, frozen at
 * step-03): a cache-invalidation hint that one config item was created,
 * changed content (new version), or was soft-deleted. Carries ids only —
 * clients refetch the item via the /api/system endpoints (step-05). The
 * WS-side emission lands with those endpoints; the bus contract
 * (ingest.NoteSystemItemUpdated + Kind/ItemID) is frozen now.
 */
export interface SystemItemUpdate {
  kind: SystemItemKind;
  itemId: number;
}

// --- Phase 3.5: workspaces (E-lite) — additive task contracts -----------------

/** Derived task state: still working / card says done / moved to archive/. */
export type TaskOutcome = 'active' | 'done' | 'archived';

/** Go: taskSummaryDTO — one row of GET /api/tasks (workspace-ingested cards). */
export interface TaskSummary {
  id: number;
  /** Card task id: yyyy-mm-dd-slug. */
  externalId: string;
  workspaceSlug: string;
  projectSlug: string;
  projectName: string | null;
  title: string;
  status: string;
  outcome: TaskOutcome;
  startedAt: string | null;
  archivedAt: string | null;
  /** COUNT of linked sessions (task_sessions). */
  sessions: number;
  /** Σ cost of linked sessions; null while none is priced. */
  costUsd: number | null;
}

/** Go: taskSessionDTO — one linked session inside GET /api/tasks/{id}. */
export interface TaskSessionLink {
  sessionId: number;
  sessionUuid: string;
  title: string | null;
  startedAt: string;
  endedAt: string | null;
  linkSource: TaskLinkSource;
  confidence: number | null;
  costUsd: number | null;
}

/** Go: taskDetailDTO — GET /api/tasks/{id} (id = row id or externalId). */
export interface TaskDetail extends TaskSummary {
  /** Card **Ціль** line, when the README has one. */
  goal: string | null;
  sessionLinks: TaskSessionLink[];
}

/** GET /api/tasks?days=<n> — recently active workspace tasks (default 14 days). */
export type TasksResponse = TaskSummary[];

// --- Phase 4: system — read-only registry surface (step-05, contract for the
// --- System UI in step-06). Go DTOs live in internal/api/system.go. All
// --- served content (hook commands, frontmatter, bodies, version contents)
// --- is redacted at the response layer: secret-shaped values become "•••".

/** config_lint_findings.severity */
export type LintSeverity = 'info' | 'warn' | 'error';

/** Go: systemSummaryDTO — GET /api/system/summary (deleted=0 counters). */
export interface SystemSummary {
  agents: number;
  skills: number;
  hooks: number;
  commands: number;
  overlays: number;
  /**
   * Active findings (resolved_at IS NULL) split by severity. Usage-guide
   * findings (docs_*) are NOT counted here — they saturate the corpus and would
   * make these click-to-filter badges disagree with the `lintMax` list they
   * filter. Guide coverage is `docs` below.
   */
  lint: { error: number; warn: number; info: number };
  /** Go: systemInsightCountsDTO — promotion/drift badge counters. */
  insights: { promotions: number; staleOverrides: number };
  /**
   * Go: systemDocsCoverageDTO — `# How to use` coverage over live agents +
   * skills + commands, derived from the linter's active docs findings.
   * `documented` ⊇ `reviewed`; both are clamped at 0.
   */
  docs: { total: number; documented: number; reviewed: number };
}

/** Go: systemItemDTO — one row of GET /api/system/{agents|skills}?scope=&project=. */
export interface SystemItem {
  id: number;
  name: string;
  scope: 'global' | 'project';
  projectSlug: string | null;
  origin: 'local' | 'plugin';
  pluginName: string | null;
  /** Agents only; always null for skills. */
  model: string | null;
  description: string | null;
  /** agents.file_path / skills.dir_path. */
  path: string;
  /**
   * Worst ACTIVE lint finding severity; null = clean. Usage-guide findings
   * (docs_*) are deliberately excluded — see `documented`.
   */
  lintMax: LintSeverity | null;
  /** Active agent_dead finding (advisory — sparse events attribution). */
  dead: boolean;
  /**
   * false while a docs_missing or docs_incomplete finding is active — the item
   * has no usable `# How to use` guide. Carries the docs axis that `lintMax`
   * deliberately drops.
   */
  documented: boolean;
  /** Agents only: frontmatter `planExecutor: true` — may be handed a whole plan. */
  planExecutor: boolean;
  /** MAX(events.ts) by agent_id/skill_id; null while never referenced. */
  lastUsed: string | null;
  /** COUNT(DISTINCT session_id) over the last 30 days. */
  tasks30d: number;
}

/** Go: systemVersionDTO — one history row inside a detail response. */
export interface SystemVersion {
  id: number;
  createdAt: string;
  changeNote: string | null;
  contentHash: string;
}

/**
 * Go: systemDocsDTO — the item's parsed `# How to use` usage guide, served on
 * every detail endpoint (contract: tools/swarmery/docs/system-docs-format.md).
 * Every string in it is redacted server-side, including the section titles.
 */
export interface SystemDocs {
  /** A `# How to use` block was found (§1). */
  present: boolean;
  /** Two blocks in one file — a violation; the parser kept the first (§1.4). */
  duplicate: boolean;
  /** The whole block as markdown, redacted; '' when absent. */
  markdown: string;
  /** H2 subsection titles found, in file order. Never null — [] when absent. */
  sections: string[];
  /** Required §2 subsections absent or under the rune floor, in contract order.
   * Never null, and always [] when `present` is false ("no guide at all" is a
   * distinct finding from "guide with gaps"). */
  missing: string[];
  /** frontmatter docs.status (§3): 'generated' | 'reviewed' | '' when absent.
   * An unrecognised value is kept verbatim so the UI can report it. */
  status: string;
  /** docs.source_sha is well-formed and no longer matches the body (§4) — the
   * item changed after its guide was written. Unknown staleness is not stale. */
  stale: boolean;
}

/** Go: systemItemDetailDTO — GET /api/system/{agents|skills}/{id} (numeric row id). */
export interface SystemItemDetail extends SystemItem {
  deleted: boolean;
  currentVersionId: number | null;
  /** Raw YAML frontmatter block of the current version (redacted). */
  frontmatter: string;
  /** Markdown body of the current version (redacted). */
  body: string;
  /** Parsed `# How to use` guide of the current version. */
  docs: SystemDocs;
  /** Version history, newest first. */
  versions: SystemVersion[];
}

/** Go: systemVersionContentDTO — GET .../{id}/versions/{v}: one full snapshot (redacted). */
export interface SystemVersionContent extends SystemVersion {
  content: string;
}

/** Go: systemDiffDTO — GET .../{id}/diff?from=&to=: backend unified diff ("" = identical). */
export interface SystemDiff {
  from: number;
  to: number;
  diff: string;
}

// --- Phase 4+: insights — promotion & drift detector (GET /api/system/insights).
// --- Go DTOs live in internal/api/system_insights.go. Diffs are computed over
// --- redacted contents server-side; everything here is display-only.

/** Go: insightCopyDTO — one concrete copy of a component inside an insight. */
export interface SystemInsightCopy {
  itemId: number;
  projectSlug: string | null;
  scope: 'global' | 'project';
  path: string;
  /** null when no version is stored yet. */
  contentHash: string | null;
}

/** Go: insightDiffStatDTO — line churn between two copies. */
export interface SystemInsightDiffStat {
  added: number;
  removed: number;
}

/** Go: promotionCandidateDTO — one name, scope=project origin=local, ≥2 projects. */
export interface SystemPromotionCandidate {
  kind: 'agent' | 'skill' | 'command';
  name: string;
  copies: SystemInsightCopy[];
  similarity: 'identical' | 'diverged';
  /** Diverged only; null when contents are unavailable (unreadable command file). */
  diffStat: SystemInsightDiffStat | null;
  /** Redacted unified diff of the two most-diverged copies ("" when identical). */
  diff: string;
  /** Copyable next-step recipe (docs/EXTENDING.md graduation rule). */
  hint: string;
}

/** Go: staleOverrideDTO — a local name colliding with a plugin-shipped item. */
export interface SystemStaleOverride {
  kind: 'agent' | 'skill' | 'command';
  /** Base name — the plugin row is stored as "plugin:name". */
  name: string;
  pluginName: string;
  local: SystemInsightCopy;
  plugin: SystemInsightCopy;
  /** true → pointless override, safe to delete the local copy. */
  identical: boolean;
  diffStat: SystemInsightDiffStat | null;
  diff: string;
  hint: string;
}

/** Go: deadComponentDTO — an active agent_dead / skill_dead lint finding,
 * insight framing (usage matched by name over 30 days; advisory). */
export interface SystemDeadComponent {
  /** agent (agent_dead) | skill (skill_dead). */
  kind: 'agent' | 'skill';
  id: number;
  name: string;
  scope: 'global' | 'project';
  projectSlug: string | null;
  message: string;
  hint: string;
}

/** Go: undocumentedItemDTO — one item the linter reports as having no usable
 * `# How to use` guide (docs/system-docs-format.md), in insight framing. */
export interface SystemUndocumentedItem {
  kind: 'agent' | 'skill' | 'command';
  id: number;
  name: string;
  scope: 'global' | 'project';
  projectSlug: string | null;
  pluginName: string | null;
  /** agents/commands: file path; skills: dir path. */
  path: string;
  /** Which guide rule fired. */
  rule: 'docs_missing' | 'docs_incomplete';
  /** Required §2 subsection names still absent. Never null — all of them when
   * the guide is missing entirely. */
  missing: string[];
  hint: string;
}

/** Go: systemInsightsDTO — GET /api/system/insights. */
export interface SystemInsights {
  promotionCandidates: SystemPromotionCandidate[];
  staleOverrides: SystemStaleOverride[];
  dead: SystemDeadComponent[];
  /** Items with an active docs_missing / docs_incomplete finding. */
  undocumented: SystemUndocumentedItem[];
  /**
   * Active plugin_* findings across every project — the only cross-project view
   * of plugin drift. Additive optional: absent on a daemon older than the
   * drift scanner.
   */
  pluginDrift?: SystemPluginDrift[];
  /** Active skill_desc_similar / session_skill_load_high findings. Additive
   * optional: absent on a daemon older than the skill audit. */
  skillAudit?: SystemSkillAuditFinding[];
  /** The newest weekly skill-audit report; null before the routine wrote one,
   * absent on an older daemon. */
  skillAuditReport?: SystemSkillAuditReport | null;
  /**
   * Active session-start cost findings — claude_md_oversized,
   * claude_md_over_200_lines, mcp_server_unused_30d, always_on_budget.
   * Additive optional.
   */
  startCost?: SystemStartCost[];
}

/** Go: skillAuditFindingDTO — one active skill_desc_similar or
 * session_skill_load_high finding (sysscan/skillaudit.go). */
export interface SystemSkillAuditFinding {
  rule: 'skill_desc_similar' | 'session_skill_load_high';
  severity: LintSeverity;
  message: string;
  /** skill_desc_similar: the pair's two names; [] for a project finding. */
  skills: string[];
  /** session_skill_load_high: the flagged project; null for a pair. */
  projectSlug: string | null;
}

/** Go: skillAuditReportDTO — the newest weekly skill-audit report on disk
 * (<workspace>/swarmery/workspace/retro/skill-audit-<date>.md). */
export interface SystemSkillAuditReport {
  /** YYYY-MM-DD, from the file name. */
  date: string;
  path: string;
}

/** Go: skillAuditReportBodyDTO — GET /api/system/skill-audit/report. */
export interface SystemSkillAuditReportBody extends SystemSkillAuditReport {
  /** Redacted. */
  markdown: string;
}

/** One active session-start cost finding (Go: startCostDTO). */
export interface SystemStartCost {
  rule: string;
  severity: string;
  target: string;
  message: string;
  /** Null for a user-scope MCP server — every project loads it. */
  projectSlug: string | null;
  projectPath: string;
}

/** One active plugin_* finding, resolved to the project it belongs to. */
export interface SystemPluginDrift {
  /** "<name>@<marketplace>", or "detector" for the machine-wide blindness row. */
  pluginId: string;
  rule: string;
  severity: string;
  message: string;
  /** null when the finding is machine-wide or the path matches no project row. */
  projectSlug: string | null;
  projectPath: string;
}

/**
 * Go: agentHistoryDTO — GET /api/system/agents/{id}/history?days=N.
 * Runs are folded across every notation of the agent name (core:x + x) and
 * across all projects; built-in agent types with no registry row are excluded.
 */
export interface AgentHistory {
  agentName: string;
  windowDays: number;
  totals: {
    runs: number;
    sessions: number;
    projects: number;
    okRuns: number;
    errorRuns: number;
    /** 0..1 over runs with a known status. */
    errorRate: number;
  };
  duration: { avgMs: number; p50Ms: number; p95Ms: number; totalMs: number };
  byProject: AgentHistoryProject[];
  /** Ascending by day; one entry per day that had ≥1 run. */
  byDay: { day: string; runs: number }[];
  /** Newest first, capped at 50. */
  recentRuns: AgentHistoryRun[];
}

export interface AgentHistoryProject {
  slug: string;
  name: string;
  runs: number;
  avgMs: number;
  errorRate: number;
  lastUsed: string;
}

export interface AgentHistoryRun {
  ts: string;
  projectSlug: string;
  sessionUuid: string;
  sessionTitle: string;
  description: string;
  status: string;
  durationMs: number;
}

/** Go: systemHookDTO — one row of GET /api/system/hooks?scope=&project=. */
export interface SystemHook {
  id: number;
  scope: 'global' | 'project';
  projectSlug: string | null;
  event: string;
  matcher: string | null;
  /** Redacted: secret-shaped values are masked with "•••". */
  command: string;
  /** Seconds; null when absent in settings JSON. */
  timeout: number | null;
  statusMessage: string | null;
  sourceFile: string;
  seq: number;
  enabled: boolean;
  /** 'swarmery' for installer-owned entries, else null. */
  managed: string | null;
  /**
   * hooks.content_hash — the base_hash every hook write (toggle/edit) must
   * carry (step-10 contract; the hash covers the UNredacted command, so the
   * client cannot compute it). Additive optional: the GET /api/system/hooks
   * handler does not serve it yet (see web/CONTRACT-REQUESTS.md) — while
   * absent, the UI disables hook write actions.
   */
  contentHash?: string;
}

/** Go: systemCommandDTO — one row of GET /api/system/commands?scope=&project=. */
export interface SystemCommand {
  id: number;
  name: string;
  scope: 'global' | 'project';
  projectSlug: string | null;
  origin: 'local' | 'plugin';
  pluginName: string | null;
  description: string | null;
  path: string;
}

/** Go: commandHubDTO — GET /api/system/commands/{id}/hub. Read-only: commands
 * have no write surface, so this carries no versions and no base_hash. */
export interface SystemCommandHub extends SystemCommand {
  /** Raw YAML frontmatter block (redacted). */
  frontmatter: string;
  /** Markdown body (redacted). */
  content: string;
  /** Parsed `# How to use` guide. */
  docs: SystemDocs;
  usage: {
    windowDays: number;
    invocations: number;
    /** ALWAYS true — slash-command invocations are inferred from prompt text,
     * never an authoritative event. Render the caveat, never a bare number. */
    approximate: boolean;
  };
}

// --- Phase 4: system — Stage 2 write surface (steps 09–12). Request/response
// --- shapes of the sysedit-backed write endpoints; Go DTOs live in
// --- internal/api/system_write.go, system_create.go, system_hooks.go. Field
// --- names match the Go JSON tags exactly (snake_case on this surface).

/** Go: sysscan.ContentFinding — ride-along lint of a write (never blocks). */
export interface SystemLintFinding {
  rule: string;
  /** info | warn — never error (that is the 422 parse_error tier). */
  severity: 'info' | 'warn';
  message: string;
}

/** Go: systemWriteRequest — PUT /api/system/{agents|skills}/{id} body. */
export interface SystemWriteRequest {
  /** Raw markdown, frontmatter included. */
  content: string;
  /** sha256 of the content the edit is based on (current version contentHash). */
  base_hash: string;
  change_note?: string;
}

/** Go: systemRollbackRequest — POST .../{id}/rollback body. */
export interface SystemRollbackRequest {
  version_id: number;
  base_hash: string;
}

/** Go: systemWriteResponse — 200 body of both PUT and rollback. */
export interface SystemWriteResponse {
  version_id: number;
  lint: SystemLintFinding[];
}

/**
 * Go: systemConflictDTO — the 409 body of every content write: enough for the
 * UI to show both versions and resolve by an EXPLICIT refetch (no force mode
 * exists in the API, intentionally).
 */
export interface SystemConflict {
  error: string;
  disk_hash: string;
  base_hash: string;
  /** base→disk unified diff, redacted. */
  diff: string;
}

/** Go: systemCreateAgentRequest — POST /api/system/agents body (step-11). */
export interface SystemCreateAgentRequest {
  /** kebab-case: lowercase letters, digits, single dashes. */
  name: string;
  scope: 'global' | 'project';
  /** Required when scope=project; must be absent for global. */
  project_id?: number;
  description: string;
  model?: string;
  tools?: string[];
  boundaries?: string;
}

/** Go: systemCreateResponse — 201 body of POST /api/system/agents. */
export interface SystemCreateResponse {
  id: number;
  version_id: number;
  lint: SystemLintFinding[];
}

/** POST /api/system/agents/{id}/restore — 200 body. */
export interface SystemRestoreResponse {
  id: number;
  version_id: number;
}

/** Go: hookToggleRequest — POST /api/system/hooks/{id}/toggle body. */
export interface SystemHookToggleRequest {
  enabled: boolean;
  /** The hook row contentHash loaded from GET /api/system/hooks. */
  base_hash: string;
}

/** Go: hookUpdateRequest — PUT /api/system/hooks/{id} body. */
export interface SystemHookUpdateRequest {
  command: string;
  /** Seconds; omit to remove the key (full-replace semantics). */
  timeout?: number;
  base_hash: string;
}

/** Go: systemOverlayDTO — one overlays/<dir>/ entry (safe project.json fields only). */
export interface SystemOverlay {
  dir: string;
  path: string;
  /** true when project.json exists but is not valid JSON; parsed fields stay null. */
  parseError: boolean;
  name: string | null;
  displayName: string | null;
  codePath: string | null;
  mainApp: string | null;
  repos: string[];
  enabledPacks: string[];
}

/** Go: systemOverlaysDTO — GET /api/system/overlays (read live from disk). */
export interface SystemOverlays {
  /** overlays/_schema/project.schema.json presence check. */
  schemaPresent: boolean;
  overlays: SystemOverlay[];
}

/** POST /api/projects/onboard body — bootstrap a new consumer project. */
export interface OnboardRequest {
  slug: string;
  path: string;
  packs: string[];
  /** Optional AGENT_WORKSPACE_ROOT override; empty → server default. */
  workspaceRoot?: string;
}

/** Go: onboardResponse — 201 body, one human-readable line per step done. */
export interface OnboardResponse {
  slug: string;
  path: string;
  /** The workspace root actually used (default or override). */
  workspaceRoot: string;
  steps: string[];
}

/** Go: onboardConfigResponse — GET /api/projects/onboard/config (modal defaults). */
export interface OnboardConfig {
  /** false → the endpoint is disabled (no SWARMERY_ONBOARD_ROOTS allow-list). */
  enabled: boolean;
  /** Default AGENT_WORKSPACE_ROOT shown as the workspace-root placeholder. */
  workspaceRoot: string;
  /** Allowed parent directories a project may be onboarded under. */
  roots: string[];
}

// --- global search (GET /api/search) + reverse file lookup ------------------

/** Go: searchSessionDTO — a session matched by title or git branch. */
export interface SearchSession {
  id: number;
  title: string | null;
  gitBranch: string | null;
  status: SessionStatus;
  startedAt: string;
  projectSlug: string;
  projectName: string | null;
}

/** Go: searchTurnDTO — snippet carries ⟦…⟧ highlight markers (never HTML). */
export interface SearchTurn {
  turnId: number;
  sessionId: number;
  sessionTitle: string | null;
  projectSlug: string;
  projectName: string | null;
  startedAt: string;
  role: TurnRole;
  /** Subagent that produced the turn; null = orchestrator. */
  agentName: string | null;
  snippet: string;
}

/** Go: searchFileDTO — a file path matched by substring, with session reach. */
export interface SearchFile {
  path: string;
  sessions: number;
  lastTouched: string;
}

/** Go: searchProjectDTO */
export interface SearchProject {
  id: number;
  slug: string;
  name: string | null;
}

/** Go: searchResponseDTO — GET /api/search grouped results. */
export interface SearchResponse {
  query: string;
  sessions: SearchSession[];
  turns: SearchTurn[];
  files: SearchFile[];
  projects: SearchProject[];
}

/** Go: fileSessionDTO — one session that touched a matching file. */
export interface FileSession {
  sessionId: number;
  title: string | null;
  projectSlug: string;
  status: SessionStatus;
  startedAt: string;
  changes: number;
  lastTouched: string;
}

/** Go: fileSessionsResponseDTO — GET /api/files/sessions. */
export interface FileSessionsResponse {
  path: string;
  sessions: FileSession[];
}

/** Go: contentionSessionDTO — one live session that touched a contended file. */
export interface ContentionSession {
  sessionId: number;
  title: string | null;
  status: SessionStatus;
  projectSlug: string;
  changes: number;
  lastTouched: string;
}

/** Go: contentionPathDTO — one normalised absolute path and the ≥2 live sessions on it. */
export interface ContentionPath {
  path: string;
  sessions: ContentionSession[];
}

/** Go: contentionResponseDTO — GET /api/files/contention. */
export interface FileContentionResponse {
  hours: number;
  /** Newest touch first, at most 50; always an array (never null). */
  paths: ContentionPath[];
}

// --- Multi-project UX: global scope + health + pin/tags ----------------------

/** Go: projectHealthDTO — one row of GET /api/projects/health (camelCase). */
export interface ProjectHealth {
  id: number;
  slug: string;
  name: string | null;
  pinned: boolean;
  tags: string[];
  /** Mirrors Project.isSystem — the health table drops the System row. */
  isSystem: boolean;
  /** Σ turn cost over the rolling last 7 days; null when no priced turn. */
  costWeekUsd: number | null;
  /** Σ turn cost over days 8–14 back; null when no priced turn. */
  costPrevWeekUsd: number | null;
  /** error tool_calls / total tool_calls over 7d; null with no tool calls. */
  errorRate: number | null;
  /** Mean duration (ms) of sessions started in the last 7d that ended; null with none. */
  avgSessionMs: number | null;
  lastActivity: string | null;
}

/** GET /api/projects/health */
export type ProjectsHealthResponse = ProjectHealth[];

/** PATCH /api/projects/{id} body — both optional, at least one required. */
export interface ProjectMetaPatch {
  pinned?: boolean;
  tags?: string[];
}

/** Go: projectMetaDTO — PATCH /api/projects/{id} 200 body (the stored state). */
export interface ProjectMeta {
  pinned: boolean;
  tags: string[];
}

// --- Project plugin toggles ---------------------------------------------------

/** One row of GET /api/projects/{id}/plugins (marketplace catalog × project state). */
/**
 * Drift verdict from the daemon's plugin_* findings. 'unknown' means the plugin
 * is disabled here, so nothing was checked and nothing is claimed — it is not a
 * synonym for 'ok'.
 */
export type PluginDriftStatus = 'ok' | 'missing' | 'behind' | 'orphaned' | 'unknown';

/**
 * Verdict on the .claude/project.json key the pack declared for itself
 * (requirements.json). Distinct from PluginDriftStatus: drift is about whether
 * the pack is installed, this is about whether it can actually run here.
 *
 * The field is optional on the row, and its ABSENCE is not 'ok' — it means the
 * question was not asked, for one of four reasons: the row is disabled, drift
 * outranks it (missing/behind/orphaned — repair before config), the pack
 * declares no requirements, or its declaration is malformed.
 */
export type PluginConfigStatus = 'ok' | 'needs-config';

export interface ProjectPluginRow {
  name: string;
  description: string;
  enabled: boolean;
  /** core: toggled via attach/detach, never through the plugins endpoint. */
  locked: boolean;
  status: PluginDriftStatus;
  /** Human explanation for a non-ok status; absent when status is ok/unknown. */
  detail?: string;
  /** Absent when the config question was not asked — see PluginConfigStatus. */
  configStatus?: PluginConfigStatus;
  /** The project.json key the pack declared, e.g. 'jira'. */
  configKey?: string;
  /** Pack-supplied modal copy: what the key is, and why the pack needs it. */
  configTitle?: string;
  configWhy?: string;
  /** Pack-relative path to the doc explaining the key. */
  configDocs?: string;
  /** Dotted paths of unfilled required leaves, e.g. ['qaStatus', 'repro.test']. */
  configMissing?: string[];
  /**
   * The pack's own JSON Schema fragment for the key, passed through verbatim to
   * render a form from. Sent only alongside configStatus — a schema is ~1 KB,
   * and the daemon will not attach one to every row of a catalog that mostly
   * declares nothing.
   */
  configSchema?: unknown;
  /** The key's existing value, for prefill. Absent when the key is not set. */
  configCurrent?: unknown;
  /**
   * Present only when the pack declared a runnable probe — a `claude` session
   * the daemon can ask for REAL candidate values (the obvious guess for a
   * status name is usually not the one on the board). Deliberately not the
   * whole spec: the prompt is the daemon's business and would ride on every
   * poll of this endpoint.
   */
  configProbe?: PluginConfigProbe;
}

export interface PluginConfigProbe {
  /** Dotted paths that must be filled before the probe has anything to work
   * from — its inputs, not its outputs. Gates the button. */
  needs: string[];
  /** Dotted paths the probe may suggest values for. A whitelist: the daemon
   * discards anything the agent returns outside it. */
  fields: string[];
}

/**
 * POST /api/projects/{id}/config/{key}/probe.
 *
 * `suggestions` is always an object, including when the probe found nothing —
 * the failure shape and the success shape are the same, so there is one code
 * path. `reason` is set only when nothing came back, and is written to be read
 * by a human in a grey line under the form.
 */
export interface ProjectConfigProbeResponse {
  suggestions: Record<string, string[]>;
  reason?: string;
  notes?: string;
}

export interface ProjectPluginsResponse {
  marketplaceVersion: string;
  /** The marketplace these rows come from — the repair call needs name@marketplace. */
  marketplaceName: string;
  /** Mirrors the PUT fence: SWARMERY_ONBOARD_ROOTS set + path inside the allow-list. */
  canWrite: boolean;
  plugins: ProjectPluginRow[];
  /**
   * Settings sources beyond the repo's settings.json that contributed to the
   * enabled state: "settings.local.json" for the repo's own local file, plus
   * any declared launcher overlays. Absent when settings.json is the whole story.
   */
  overlaySources?: string[];
}

/** POST /api/projects/{id}/plugins/{name}/repair */
export interface PluginRepairResponse {
  id: string;
  action: 'install' | 'update';
  /**
   * Which scope the CLI was actually asked for. 'user' means the project's
   * .claude is a symlinked overlay, where a project-scope write is impossible —
   * the daemon installed at user scope and reverted the global enable.
   */
  scope: 'project' | 'user';
  output: string;
  status: PluginDriftStatus;
  /** Always true: a repaired plugin loads only in the next Claude Code session. */
  restart: boolean;
  /**
   * Set when the repair succeeded but left something the operator must act on
   * (currently: the global enable could not be reverted, so the pack is on for
   * every project until the key is removed by hand).
   */
  warning?: string;
}

/** PUT /api/projects/{id}/plugins/{name} result. */
export interface ProjectPluginToggleResponse {
  name: string;
  enabled: boolean;
  changed: boolean;
  backup?: string;
  /**
   * Set when settings.json was written but .claude/settings.local.json pins the
   * same key to the opposite value — sessions keep the local value until that
   * key is removed, so the toggle did not change the effective state.
   */
  warning?: string;
}

/** PUT /api/projects/{id}/config/{key} result — one top-level project.json key. */
export interface ProjectConfigWriteResponse {
  /** The key that was written — echoed back so a stale response is detectable. */
  key: string;
  written: boolean;
  /** Relative path of the pre-write copy (".claude/project.json.bak"). */
  backup?: string;
  /** False when the key already held this exact value; the file was still rewritten. */
  changed: boolean;
}

/**
 * 422 body from PUT /api/projects/{id}/config/{key}: the value did not satisfy
 * the schema the pack declared. `problems` carries one line per field, so the
 * form can put each next to its input instead of showing one long sentence.
 */
export interface ProjectConfigInvalid {
  error: string;
  problems: string[];
}

// --- Tool dashboards (GET /api/tools) -----------------------------------------

/** GET /api/tools — sidebar feed for daemon-managed tool dashboards. */
export interface ToolsSerenaProject {
  id: number;
  slug: string;
  name: string | null;
  state: 'stopped' | 'starting' | 'running' | 'failed';
  dashboardPath: string;
  /**
   * Raw serena dashboard origin (e.g. "http://127.0.0.1:24282/dashboard/index.html").
   * "" unless state === 'running'. The iframe uses this, not dashboardPath:
   * serena's dashboard.js makes root-absolute ajax calls that escape the proxy.
   */
  dashboardUrl: string;
  startedAt: string | null;
  logTail: string[];
  error: string;
}

export interface ToolsGraphifyProject {
  id: number;
  slug: string;
  name: string | null;
  hasViz: boolean;
  hasGraph: boolean;
  builtAt: string | null;
  vizPath: string;
}

/**
 * One project's graft index, read from <graphDir>/.graph/wiring.json. The daemon
 * never runs the graft CLI to produce this — it stats the file and reads the
 * counts out of its `meta` header.
 */
export interface ToolsGraftProject {
  id: number;
  slug: string;
  name: string | null;
  /** Repo-relative index dir; "graft" unless project.json sets graft.graphDir. */
  graphDir: string;
  hasGraph: boolean;
  /** wiring.json mtime, RFC3339; null when no index exists. */
  builtAt: string | null;
  /** Counts from wiring.json meta; 0 when there is no index. */
  nodes: number;
  edges: number;
}

/**
 * Live auto-provision job state for a project's architecture map (phases 2–3):
 * emitted while enabling architecture-pack drives an install + /architecture-map
 * run. `null` when no job is (or has been) tracked for the project.
 */
export interface ProvisionState {
  state: 'pending' | 'installing' | 'generating' | 'installed' | 'done' | 'skipped' | 'failed';
  /** Last stdout line of the running job; "" when none yet. */
  lastLine: string;
  /** Failure reason on state='failed'; "" otherwise. */
  error: string;
}

/**
 * One member checkout of a MULTI-repo workspace — a project whose root is not
 * itself a git repo, so `ArchitectureProject.headCommit` is null and freshness
 * can only be answered per member.
 *
 * A member that is not on disk (or is not a checkout) arrives with `ok: false`
 * and null commits instead of being left out: the page has to be able to say
 * "we could not see 2 of 8", because a shorter list reads as a smaller,
 * healthier workspace.
 */
export interface ArchitectureRepoHead {
  /** Repo name as declared in `.claude/project.json` `repos[]`. */
  name: string;
  /**
   * Whether this member's HEAD was readable. When false, `headCommit`,
   * `commitsBehind` and `touchedModules` are null — but `analyzedAtCommit` may
   * still be set, because the map can record a commit for a member that has
   * since become unreadable.
   */
  ok: boolean;
  headCommit: string | null;
  /** The commit the map recorded FOR THIS REPO; null when it records none. */
  analyzedAtCommit: string | null;
  /** Same contract as the project-level fields: null is unmeasurable, 0 is current. */
  commitsBehind: number | null;
  touchedModules: number | null;
}

export interface ArchitectureProject {
  id: number;
  slug: string;
  name: string | null;
  hasMap: boolean;
  builtAt: string | null;
  mapPath: string;
  /** Commit sha from architecture-map.json at build time; null when absent or unparseable. */
  analyzedAtCommit: string | null;
  /** Current HEAD commit of the project repo resolved without exec; null when unresolvable. */
  headCommit: string | null;
  /**
   * Commits between analyzedAtCommit and HEAD. `0` means the map is current;
   * `null` means it could not be measured (no git, no analysed commit) — the
   * two are deliberately different, so never `?? 0` this.
   */
  commitsBehind: number | null;
  /** Modules the commits since analyzedAtCommit touch; null when unmeasurable. */
  touchedModules: number | null;
  /** Total modules in architecture-map.json; null when the map is absent or corrupt. */
  moduleCount: number | null;
  /** Auto-provision job state; null when no job is tracked. */
  provision: ProvisionState | null;
  /**
   * Per-member freshness of a multi-repo workspace. ABSENT (not `[]`) for a
   * single-repo project, whose wire shape is unchanged — so treat it as
   * optional and never index it without a length check. When present,
   * `commitsBehind` / `touchedModules` above are the rollup across these.
   */
  repos?: ArchitectureRepoHead[];
}

// --- blast radius (GET /api/projects/{id}/architecture/blast) ----------------

/** A module the branch touches, with the changed files that put it there. */
export interface BlastModule {
  id: string;
  name: string;
  files: string[];
}

/** A flow whose file-anchored steps the branch hits. */
export interface BlastFlow {
  id: string;
  name: string;
  steps: string[];
}

/** Changed files mapped onto the architecture map. */
export interface BlastTouched {
  modules: BlastModule[];
  flows: BlastFlow[];
  /** Changed files no module path claims. */
  unmatched: string[];
}

export interface BlastResponse {
  /** Baseline branch the diff ran against (origin/HEAD, else main/master). */
  base: string;
  /** HEAD commit the diff ran to. */
  head: string;
  /** Number of changed files across base..head. */
  files: number;
  touched: BlastTouched;
}

export interface ToolsResponse {
  serena: { available: boolean; projects: ToolsSerenaProject[] };
  graphify: { projects: ToolsGraphifyProject[] };
  /** `available` is the graft binary on the daemon's PATH — a project listed here
   *  with available=false has the pack on but no CLI to run it. */
  graft: { available: boolean; projects: ToolsGraftProject[] };
  architecture: { projects: ArchitectureProject[] };
}

// ── Connectors (MCP servers Claude Code has configured) ─────────────────────

export type ConnectorTransport = 'stdio' | 'http' | 'sse' | '';
export type ConnectorScope = 'local' | 'user' | 'project' | 'claudeai' | 'unknown';
export type ConnectorStatus =
  | 'connected'
  | 'failed'
  | 'needs_auth'
  | 'pending'
  | 'disabled'
  | 'unknown';

export interface Connector {
  name: string;
  transport: ConnectorTransport;
  scope: ConnectorScope;
  status: ConnectorStatus;
  /** command+args (stdio) or URL (http/sse) as printed by the CLI; display-only. */
  detail: string;
  source: string;
}

export interface ConnectorsResponse {
  connectors: Connector[];
}

// ── Accounts (multi-account, phase 7) ────────────────────────────────────────

/** Go: accountDTO (internal/api/accounts.go:82) */
export interface Account {
  key: string;
  configDir: string;
  isDefault: boolean;
  /** Tri-state, NOT boolean: true/false = the question was asked and answered,
   * null = it could not be asked at all (SWARMERY_USAGE_OAUTH=0). Rendering
   * null as false is a false statement about the operator's subscription. */
  connected: boolean | null;
  /** Raw rateLimitTier, "" when unresolved — display as-is, do not re-derive. */
  plan: string;
  /** Authoritative "the CLI can run under this account" verdict — a DIFFERENT
   * question from `connected` (quota readable), and the two legitimately
   * disagree. Tri-state like `connected`: true/false = probed and answered,
   * null = never probed or the probe could not determine an answer. Served
   * from the stored verdict; refresh via POST /api/accounts/{key}/probe. */
  runnable: boolean | null;
  /** Short fixed phrase explaining a false/undetermined verdict, absent otherwise. */
  runnableReason?: string;
  /** RFC3339 time the verdict was taken; absent when never probed. */
  runnableCheckedAt?: string;
  ingested: boolean;
  /** Project paths EXPLICITLY bound to this account (not "every unbound project"). */
  projects: string[];
  /** Bound paths with NO live (non-archived) projects row — visible, never
   * presented as indexed. Absent on an older daemon. */
  projectsUnindexed?: string[];
}

/** A binding file the read side ignores (git-tracked, indeterminate, or an
 * untrusted mode/owner/type) — counted under no account. */
export interface IgnoredBinding {
  path: string;
  /** The account key the file names ('' when it cannot be read). */
  declares: string;
  reason: string;
}

export interface AccountsResponse {
  accounts: Account[];
  /** Never null on a current daemon; absent on an older one. */
  ignoredBindings?: IgnoredBinding[];
}

/** Go: provisionResponse (internal/api/accounts.go:113) */
export interface ProvisionResponse {
  account: Account;
  /** "CLAUDE_CONFIG_DIR=<dir> claude" — the OPERATOR runs this, we never do. */
  loginCommand: string;
  hint?: string;
}

/** Go: removeAccountResponse (internal/api/accounts.go:126) */
export interface RemoveAccountResponse {
  ok: boolean;
  danglingBindings?: string[];
}

/** Go: accountProbeResponse — POST /api/accounts/{account}/probe. The same
 * three fields as on Account, so a client can patch its row in place. */
export interface AccountProbeResponse {
  runnable: boolean | null;
  runnableReason?: string;
  runnableCheckedAt?: string;
}

/** Go: accountBindingDTO (internal/api/accounts.go:137) */
export interface AccountBinding {
  /** Stored binding, "" when the project has none. */
  account: string;
  effective: string;
  configDir: string;
  source: 'binding' | 'default';
  /** Set when the settings file names an account but the provenance gate
   * ignores it (git tracks it, or git could not classify it). */
  ignoredReason?: string;
}

// --- Project overview (GET /api/projects/{id}/overview, Canvas v2 phase 1) ----

/** One "Right now" live-count tile. tone: green | amber | red | neutral. */
export interface OverviewTile {
  label: string;
  value: number;
  sub: string;
  tone: 'green' | 'amber' | 'red' | 'neutral';
}

/** One "This week" delta metric. Value/delta/deltaTone are null when no data. */
export interface WeekMetric {
  label: string;
  /** Null when the current window has no data (honesty rule). */
  value: string | null;
  /** Null when there is no previous-window data to compare against. */
  delta: string | null;
  /** green | red | neutral; null when delta is null. */
  deltaTone: 'green' | 'red' | 'neutral' | null;
  sub: string;
}

/** One "Needs attention" action row. tone: amber | red. */
export interface AttentionItem {
  text: string;
  action: string;
  href: string;
  tone: 'amber' | 'red';
}

/** GET /api/projects/{id}/overview — editorial aggregate for the Canvas v2 home. */
export interface ProjectOverviewResp {
  rightNow: OverviewTile[];
  thisWeek: WeekMetric[];
  attention: AttentionItem[];
}

/** POST body for adding a server. command/args apply to stdio; url to http/sse.
 * The page only offers 'stdio' | 'http' | 'sse' and scope 'local' | 'user'. */
export interface AddConnectorInput {
  name: string;
  transport: 'stdio' | 'http' | 'sse';
  command?: string;
  args?: string[];
  url?: string;
  scope: 'local' | 'user';
}

// ── Routines (fusion phase 7 — scheduled automation) ────────────────────────

/** routines step kind (mirrors internal/routines/step.go). */
export type RoutineStepType = 'command' | 'ai-prompt' | 'create-task';

/** One typed routine step. Only the fields relevant to `type` are set. */
export interface RoutineStep {
  type: RoutineStepType;
  name: string;
  // command
  command?: string;
  timeoutSec?: number;
  continueOnFailure?: boolean;
  // ai-prompt
  prompt?: string;
  model?: string;
  // create-task
  taskTitle?: string;
  taskPrompt?: string;
  boardColumn?: string;
}

/** routines.catch_up policy. */
export type RoutineCatchUp = 'skip' | 'run_one';

/** A routine (GET/POST/PATCH response, list item). webhookToken is present ONLY
 * on the create/rotate response; list/get expose hasWebhook instead. */
export interface Routine {
  id: string;
  projectId: number | null;
  name: string;
  cronExpr: string;
  enabled: boolean;
  catchUp: RoutineCatchUp;
  steps: RoutineStep[];
  hasWebhook: boolean;
  webhookToken?: string;
  timeoutSec: number;
  createdAt: string;
  updatedAt: string;
  lastRunAt: string | null;
  nextRunAt: string | null;
}

/** routine_runs row status. */
export type RoutineRunStatus = 'running' | 'ok' | 'failed' | 'timeout';

/** One run-history entry. detail is the per-step results JSON (string). */
export interface RoutineRun {
  id: number;
  trigger: 'cron' | 'manual' | 'webhook';
  status: RoutineRunStatus;
  detail: string | null;
  startedAt: string;
  finishedAt: string | null;
}

/** POST/PATCH /api/routines request body. */
export interface RoutineInput {
  projectId?: number | null;
  name: string;
  cronExpr?: string;
  enabled?: boolean;
  catchUp?: RoutineCatchUp;
  steps?: RoutineStep[];
  timeoutSec?: number;
  webhook?: boolean;
}

// --- fusion phase 10: epic rollups + plan-doc editor --------------------------

/** Direct phase-run lifecycle (interactive planning v2 phase 5).
 *
 * `blocked` and `partial` arrived with the run completion loop: all THREE of
 * `done`/`blocked`/`partial` are clean (exit 0) endings, and which one a run got
 * is decided from the doc's ticked criteria plus the run's final assistant text,
 * never from the exit code. `partial` means the harness resumed the session up
 * to twice and criteria were still unticked; `blocked` means the run itself said
 * so, with the reason in `runError`. */
export type PhaseRunState = 'idle' | 'running' | 'done' | 'failed' | 'blocked' | 'partial';

/** One decision of the run completion loop (`run_events`, migration 0077).
 *
 * The timeline exists because `runState` collapses a decision CHAIN into one
 * word: a `partial` phase that was nudged twice and progressed each time and one
 * that stalled immediately read identically without it. Empty for the common
 * case of a run that finished on its first turn. */
export interface RunEvent {
  id: number;
  /** The resumed session — the same uuid as the run's own, for cross-linking. */
  sessionUuid: string;
  /** `criteria_tampered`: a copy-back restored acceptance criteria the executor
   *  reworded or deleted (quality standard and up); its detail is
   *  `{"edits": CriterionEdit[]}`. */
  kind: 'continuation' | 'blocked' | 'partial' | 'done' | 'criteria_tampered';
  /** 1..2 for `continuation`; 0 otherwise. */
  attempt: number;
  /** The blocked reason, or the message the continuation was sent with. */
  detail: string;
  createdAt: string;
}

/** What a run ACHIEVED, derived server-side — mirrors internal/phasediag.OutcomeFromRow.
 *  Distinct from PhaseRunState, which only says how the process ended. */
export type PhaseRunOutcome = 'idle' | 'running' | 'completed' | 'partial' | 'noop' | 'failed';

/**
 * The `code` discriminator every run 409 carries — mirrors the constants in
 * internal/api/runconflict.go, which is the authoritative list.
 *
 * POST …/run and DELETE …/branch answer 409 for a dozen different reasons, and the
 * client used to tell them apart by sniffing which fields were present (`branch`
 * ⇒ "the branch holds commits"). That silently mis-classifies every future case
 * that happens to carry the same field, so the discriminator is the contract and
 * the fields are display data.
 */
export type RunConflictCode =
  // Run admission (both the phase and the whole-plan surface).
  | 'already-running'
  | 'deps-unmet'
  | 'doc-unreadable'
  | 'no-project-path'
  /** the project path is not a checkout and nothing the doc declares resolved to one */
  /** the plan directory is in the repository and holds files git does not track */
  | 'plan-uncommitted'
  /** phase run only: the plan is in the default branch, but the phase's doc has
   *  an edit still waiting in the plan's record PR — `message` names the PR;
   *  the body adds `doc`, `branch`, `prUrl`, `prNumber` when known. */
  | 'plan-record-unmerged'
  /** doc edit only: the phase runs on its branch and owns its doc until the run
   *  ends. */
  | 'plan-tracked-readonly'
  | 'no-repo-root'
  /** the doc declares a real checkout outside the project that is not a registered project */
  | 'repo-outside-project'
  // Branch lifecycle — the phase surface's own gate, then the worktree sentinels.
  | 'no-run-branch'
  | 'branch-dirty'
  | 'branch-checked-out'
  | 'branch-is-head'
  | 'branch-refused'
  | 'branch-busy'
  | 'detached-head'
  /** orphan-cleanup route only: the named branch's id IS a live phase row, so it is
   *  some phase's run branch rather than stranded work. */
  | 'branch-live-phase'
  // Plan-run-only admission gates.
  | 'phase-running'
  | 'plan-not-active'
  | 'no-phases'
  | 'plan-complete'
  /** the run's account cannot run — its circuit breaker is open (sign-in or access
   *  refused, or a usage limit). Resolved from the Inbox alert's "Probe & resume". */
  | 'account-breaker'
  /** phase run only: the dependencies are complete, but on run branches that are
   *  unmerged and have diverged — the body names `branches` and `base`, and the fix
   *  is a merge the operator performs. */
  | 'deps-unmerged'
  /** phase run only: the last run ended blocked and nothing a re-run would see has
   *  changed. Lapses at `retryAfter`; `{force: true}` on the request runs it anyway. */
  | 'blocked-unchanged'
  /** phase run only: the run was resolved onto a dependency branch but a leftover
   *  worktree of this phase predates that branch's tip — `message` names it. */
  | 'cannot-stack'
  /** phase run only: the dependency commit to start from stopped resolving between
   *  resolution and acquisition; the same request resolves afresh. */
  | 'start-ref-unresolved'
  /** phase run only: every open criterion is `[MANUAL]` — no run can close it; the
   *  body adds `manualOpen` and a `hint`. The phase is listed in Needs you. */
  | 'manual-only'
  /** phase run only: the doc's `Earliest:` date is still in the future; the body
   *  adds `earliest` (YYYY-MM-DD) and a `hint`. */
  | 'not-yet-earliest'
  /** phase run only: the doc's `**Depends on decisions:**` names a decision still
   *  undecided and expensive to change; the body adds `decisions`, `detail`, `hint`. */
  | 'decision-undecided'
  /** worktree resolve only: the phase has no stale leftover worktree (any more). */
  | 'not-stale'
  /** worktree resolve only: the `wip:` commit failed — a commit hook; `output`
   *  carries git's words. Nothing was merged. */
  | 'commit-failed'
  /** worktree resolve only: merging the missing commit conflicts in `files`; the
   *  merge was aborted and the `wip:` commit kept on the branch. */
  | 'merge-conflict'
  /** worktree resolve only: discard's `confirm` was not the branch name; nothing
   *  was touched. */
  | 'confirm-mismatch';

/** POST /api/epics/{taskId}/phases/{phaseId}/worktree/resolve — resolve a stale
 *  leftover worktree (plan 098). `continue` keeps the work and merges the missing
 *  commit in; `discard` throws the worktree and its branch away and needs
 *  `confirm` equal to the branch name. Never starts a run. */
export type ResolvePhaseWorktreeRequest =
  | { action: 'continue' }
  | { action: 'discard'; confirm: string };

/** The 200 body of the resolve call. */
export interface ResolvePhaseWorktreeResult {
  action: 'continue' | 'discard';
  branch: string;
  /** continue: whether uncommitted files became a `wip:` commit */
  committed?: boolean;
  wipCommit?: string;
  mergeCommit?: string;
  /** discard: what was thrown away, counted before removal */
  discardedCommits?: number;
  discardedFiles?: number;
}

/** A 409 of the resolve call. */
export interface ResolvePhaseWorktreeConflictBody {
  error?: string;
  code?: RunConflictCode;
  /** merge-conflict only */
  files?: string[];
  wipCommit?: string;
  /** commit-failed only */
  output?: string;
}

/** A leftover worktree of a phase that lacks the commit its next run would start
 *  on — mirrors phaserun.StaleWorktreeError / phasediag.StaleWorktree. The same
 *  object rides on the `cannot-stack` 409 and on a `worktree-stale` blocker. SHAs
 *  are full; the client shortens them. */
export interface StaleWorktree {
  path: string;
  branch: string;
  /** the dependency branch the run stacks on */
  stackedOn: string;
  /** where the leftover's branch forks from `stackedOn` */
  forkPoint: string;
  /** the commit the next run starts on, which the leftover lacks */
  missingTip: string;
  /** the leftover branch's commits `missingTip` does not reach */
  commitsAhead: number;
  /** lines of `git status --porcelain` in the leftover */
  dirtyFiles: number;
}

/** The body of a phase-run 409 (POST …/phases/{id}/run): the stable `code`, the
 *  sentence in `message` (or `error`), and the case's structured data. */
export interface PhaseRunConflictBody {
  error?: string;
  code?: RunConflictCode;
  message?: string;
  /** `cannot-stack` from a leftover worktree only; absent when the refusal came
   *  from a worktree manager that cannot stack, or from an older daemon. */
  worktree?: StaleWorktree;
}

/** The phase doc's verification opt-in (epic_phases.verify_mode). */
export type PhaseVerifyMode = 'off' | 'normal' | 'strict';

/** A read-only verification verdict (epic_phases.verify_verdict / tasks.verify_verdict). */
export type PhaseVerifyVerdict = 'pass' | 'fail' | 'inconclusive';

/** The phase doc's opt-in to the DETERMINISTIC test-first check (`**TDD:** on`). */
export type PhaseTddMode = 'on' | 'off';

/** The test-first check's verdict (Go internal/tddcheck).
 *
 *  `not-applicable` is a PASSING answer: the project declares no `tdd.suites`, so
 *  there was nothing to check and nothing is held. A run that merely made no
 *  commits is `fail`, not this — "nothing to prove" and "nothing was proven" are
 *  not the same answer. Neither is `error`, which is the check failing to RUN at
 *  all (an unreadable history, a temp worktree it could not create): it holds the
 *  phase, and the detail's `reason` is the only thing an operator can act on. */
export type PhaseTddVerdict = 'pass' | 'fail' | 'not-applicable' | 'error';

/** Which of the four questions the check failed on. '' for an `error`, which
 *  reached none of them. */
export type PhaseTddCheck = 'tests-only' | 'red' | 'green' | 'frozen' | 'hollow' | 'churn' | '';

/** Whether the failure can still be fixed on this branch: `history` is a property
 *  of commits already made (the run has to be redone), `fixable` of the current
 *  tip (the next run can put it right). `blocked` is neither — the check never
 *  reached an answer, so the branch is not what is wrong. */
export type PhaseTddClass = 'history' | 'fixable' | 'blocked' | '';

/** The strict test-writer stage's record on a phase (Go: api.testWriterDTO). */
export interface PhaseTestWriter {
  state: 'running' | 'done' | 'failed';
  /** The stage's commit — the run's red commit; '' when it made none. */
  commit: string;
  /** Why the stage failed; '' otherwise. */
  reason: string;
}

/** epic_phases.tdd_detail — what failed, where, and what the suite printed.
 *  Go: phaserun.tddDetailDTO. */
export interface TddDetail {
  class: PhaseTddClass;
  check: PhaseTddCheck;
  /** The non-test paths of a mixed first commit, or the frozen tests that changed.
   *  [] for the two suite checks, whose subject is a command, not a file. */
  files: string[];
  /** The commit the failed check judged. */
  commit: string;
  /** Tail of what the suite printed (<= 4 KiB), for the red and green checks. */
  output: string;
  /** The suite whose run failed; '' when the failure is not about one suite. */
  suite: string;
  /** One line for a case with no file and no command behind it. */
  reason: string;
  /** The churn check's edits to tests that existed before the run (quality
   *  standard and up); absent when the check did not run or found nothing. */
  churn?: TddChurnEntry[];
  /** The remedy — what to do about this verdict, in a sentence or two. Set on
   *  every fail and error; absent on a pass and on details stamped before it. */
  fix?: string;
  /** A hollow finding's 1-based line in `files[0]`; absent otherwise. */
  line?: number;
  /** The regex or glob a hollow finding matched (or, for no-assert, looked for
   *  and did not find); absent otherwise. */
  pattern?: string;
}

/** One acceptance-criteria edit a copy-back undid (Go wsingest.CriterionEdit):
 *  `before` is the lent label, `after` what the executor returned. */
export interface CriterionEdit {
  kind: 'reworded' | 'added' | 'deleted';
  before?: string;
  after?: string;
}

/** A phase's effective quality level (Go internal/quality). `auto` never
 *  reaches a phase: it resolves to standard or strict by the size band. */
export type QualityLevel = 'off' | 'standard' | 'strict' | 'auto';

/** Where the effective level came from (quality.Source*). */
export type QualitySource = 'disabled' | 'header' | 'project' | 'auto' | 'default';

/** A review hand-over's cause (review_handovers.cause). */
export type HandoverCause = 'spec' | 'executor' | 'incomplete' | 'test-writer';

/** cause → count, every cause present even at zero. */
export type HandoverCounts = Record<HandoverCause, number>;

/** GET /api/reviews/handovers (Go api.handoversDTO). */
export interface ReviewHandovers {
  handoversByCause: HandoverCounts;
  byProject: { projectSlug: string; handoversByCause: HandoverCounts }[];
  byPlan: { taskId: number; planTitle: string; projectSlug: string; handoversByCause: HandoverCounts }[];
}

/** One edit to a test that existed before the run. Go: tddcheck.ChurnEntry. */
export interface TddChurnEntry {
  file: string;
  /** Line in the tip file for an edit; in the base file for a deletion. */
  line: number;
  /** deleted / weakened fail the check; changed is listed for the reviewer. */
  kind: 'deleted' | 'weakened' | 'changed';
  /** The expectation line before and after the edit; '' when there is none. */
  old: string;
  new: string;
}

/** One reason a phase did not progress — mirrors phasediag.Blocker. */
export interface PhaseBlocker {
  kind:
    /** the last run stopped (an agent `kind: stop` block, or the guard check) and
     *  waits on an answer nobody gave yet — `decisionId` / `trigger` name it
     *  (phasediag.KindDecisionOpen). Always emitted first. */
    | 'decision-open'
    /** the phase's own branch holds the stopped run's commits and an open decision
     *  is what they wait on: answering lets a retry continue on them, so deleting
     *  is the destructive alternative, not the fix (phasediag.KindBranchAwaitsDecision). */
    | 'branch-awaits-decision'
    /** the blocked run's stop was answered since, and the answer lets the next run
     *  build on the branch — a retry continues on it (phasediag.KindBranchContinues). */
    | 'branch-continues'
    | 'dep-incomplete'
    | 'dep-unmerged'
    | 'branch-blocks-retry'
    | 'branch-dirty'
    /** the branch holds commits but its own run's worktree is still checked out on
     *  it — a retry continues that work, and a delete 409s, so this kind offers NO
     *  delete action (phasediag.KindOwnWorktree). */
    | 'own-worktree'
    /** that leftover worktree LACKS the commit the next run starts on, so the run is
     *  refused (409 cannot-stack) rather than continued — `worktree` carries the
     *  facts (phasediag.KindWorktreeStale). Replaces own-worktree in that state. */
    | 'worktree-stale'
    /** the phase opted into post-run verification (`**Verify:** strict`) and the
     *  read-only verifier returned FAIL. An INPUT to the diagnosis, not a status:
     *  `runOutcome` stays checkbox-derived, and this blocker carries the verifier's
     *  own reasons in `detail` (phasediag.KindVerifyFailed). */
    | 'verify-failed'
    /** the phase opted into verification, every criterion is ticked, and no verdict
     *  landed (or it was `inconclusive`) — the ABSENCE of a grade, not a grade
     *  against the work (phasediag.KindUnverified). */
    | 'unverified'
    /** the work landed, but its record did not — an empty Completion Report
     *  (phasediag.KindUnreported). */
    | 'unreported'
    /** ADVISORY: the plan has no lesson recorded; blocks nothing (phasediag.KindNoLesson). */
    | 'no-lesson'
    | 'no-criteria'
    /** a swarm/phase-<id> branch whose id matches no phase row: work stranded under
     *  a previous id generation. A legitimate delete target, but only through the
     *  orphan-cleanup route — this phase cannot derive its name (phasediag.KindOrphanBranch). */
    | 'orphan-branch';
  summary: string;
  detail: string;
  /** branch-dirty only: the branch a delete would destroy and how many commits go
   *  with it. Carried as data so the delete confirmation names both from the source
   *  that proved them, rather than parsing `summary` or rebuilding the branch name
   *  client-side. Omitted on every other kind (Go `omitempty`). */
  branch?: string;
  commitsAhead?: number;
  /** Branch kinds: the branch the counts were measured against — what the
   *  inspect/merge commands run against. Absent from an older daemon. */
  base?: string;
  /** decision-open only: the open decision's `D-n` and the stop's trigger. */
  decisionId?: string;
  trigger?: string;
  /** decision-open / branch-awaits-decision: protected files the stopped run's
   *  branch changed. Empty or absent ⇒ any answer lets a retry continue on the
   *  branch; non-empty ⇒ only the guard's `allow-add-to-scope` keeps the work
   *  (phasediag.AnswerContinuesBranch). Absent from an older daemon. */
  protectedChanged?: string[];
  /** worktree-stale only: the leftover worktree's facts. */
  worktree?: StaleWorktree;
}

/** The executor's own last word — mirrors phasediag.AgentMessage. */
export interface PhaseAgentMessage {
  sessionUuid: string;
  text: string;
  truncated: boolean;
}

/** On-demand phase-run diagnosis — mirrors phasediag.Diagnosis. */
export interface PhaseDiagnosis {
  phaseId: number;
  seq: number;
  name: string;
  runOutcome: PhaseRunOutcome;
  criteriaTotal: number;
  /** null when the run predates measurement — render "not measured", never 0. */
  criteriaBefore: number | null;
  criteriaAfter: number;
  runStartedAt: string | null;
  runEndedAt: string | null;
  runError: string | null;
  /** Last verification verdict for this phase, null when it was never graded (the
   *  default — verification is opt-in per doc). A `fail` also appears in `blockers`
   *  as `verify-failed`; the outcome above is unaffected either way. */
  verifyVerdict: PhaseVerifyVerdict | null;
  verifyDetail: string | null;
  blockers: PhaseBlocker[];
  agentMessage: PhaseAgentMessage | null;
}

/** The one blocker/action codes (Go internal/phasestate) — a closed vocabulary;
 *  an unknown string (a newer daemon) renders through phaseStateCopy's fallback. */
export type PhaseStateBlockerCode =
  | 'running'
  | 'access-missing'
  | 'decision-open'
  | 'deps'
  | 'verify-failed'
  | 'branch-conflict'
  | 'already-landed'
  | 'not-pushed'
  | 'pr-open'
  | 'manual-open'
  | 'not-started'
  | 'done'
  /** The operator skipped the phase (`Status: Skipped`): the only blocker, no
   *  action — reopen undoes it. Sent by a daemon with POST …/skip. */
  | 'skipped'
  /** The change request merged while verification was still running, never
   *  ran, or came back FAIL (Go phasestate.CodeMergedBeforeVerdict) — params
   *  carry `verdict` ("" | "pending" | "fail") and, when known, `prNumber`. */
  | 'merged-before-verdict';

export type PhaseStateActionId =
  | 'run'
  | 'retry'
  | 'answer-decision'
  | 'restore-access'
  /** Push the run branch AND open its change request — one land {action:"pr"}. */
  | 'push-pr'
  /** The open change request's checks failed: land {action:"return",
   *  reason:"ci-failure"} sends the phase back to its agent on the same branch. */
  | 'return-ci'
  | 'open-pr'
  | 'merge-pr'
  | 'close-phase'
  | 'manual-tick'
  /** merged-before-verdict's own fix: POST …/follow-up for the named open
   *  criteria. */
  | 'create-follow-up'
  | 'wait';

/** One dependency a `deps` blocker waits on (Go phasestate.Dep), with that
 *  dependency's own blocker `code` and `next` action id — depth 1. `code`/`next`
 *  are '' when it could not be expanded (no phase id). */
export interface PhaseStateDep {
  kind: 'dep-incomplete' | 'dep-unmerged' | string;
  summary: string;
  branch?: string;
  commitsAhead?: number;
  /** The dependency's epic_phases id; absent when unknown. */
  phaseId?: number;
  seq: number;
  name: string;
  code: PhaseStateBlockerCode | '';
  next: PhaseStateActionId | '';
}

/** What an answer's rerun did (POST …/decisions/{id} {rerun:true}): started with
 *  the run's session, or not, with a code (`not-needed`, `not-attached`,
 *  `state-unreadable`, or the run endpoint's own refusal code such as
 *  `no-free-run-slot`) and the daemon's sentence. The answer is recorded either way. */
export interface PhaseDecisionRerun {
  started: boolean;
  sessionUuid?: string;
  code?: string;
  message?: string;
}

/** POST …/skip's `dependents` answer (D-5): the dependents may start as if the
 *  phase were done, or are skipped with it. */
export type PhaseSkipDependents = 'release' | 'skip-too';

/** One phase a skip touched, or a dependent the 409 `dependents-required` lists. */
export interface PhaseSkipRef {
  phaseId: number;
  seq: number;
  name: string;
}

export type PhaseStateWaitCode = 'executor-running' | 'settling' | 'ci-pending' | 'status-unread' | 'verify-pending';

/** One answer `answer-decision` offers (phasestate.Option). `label` is "" for
 *  the daemon's own guard/review options (the UI labels them); non-empty for
 *  an agent-declared stop's own wording. */
export interface PhaseStateOption {
  id: string;
  label?: string;
  /** `keeps-branch` | `drops-branch`, "" when the answer does not touch one. */
  consequence?: string;
  /** allow-add-to-scope on a decision that names no path to open: the answer
   *  must carry the operator's own `paths` (globs allowed). */
  needsPaths?: boolean;
  /** Set by headline.go's rule table for the one answer it judges safe to take
   *  without reading the agent's own explanation; absent/false everywhere
   *  else, including every option of an older daemon. */
  recommended?: boolean;
}

/** One kind of chip a decision's evidence shows (phasestate.Evidence Kind). */
export type PhaseStateEvidenceKind = 'pr' | 'commit' | 'merge' | 'file' | 'check';

/** One piece of proof behind a decision's headline (phasestate.Evidence) — a
 *  chip the decision card shows, in the fixed order the daemon sends them (PR,
 *  commit, merge, file, check). */
export interface PhaseStateEvidence {
  kind: PhaseStateEvidenceKind | string;
  label: string;
  href?: string;
}

export interface PhaseStateWait {
  code: PhaseStateWaitCode;
}

/** What kind of thing an access-error stop asks a human to do. */
export type PhaseStateNeedKind = 'login' | 'operator-check' | 'external';

/** One thing an access-error stop says a human has to do (phasestate.Need) —
 *  `restore-access` lists them. The agent never gets the operator's
 *  credentials: the operator does each need and marks it here. */
export interface PhaseStateNeed {
  /** What POST …/decisions/{decisionId}/needs/{index} addresses. */
  index: number;
  /** An unknown string is a newer daemon's kind — rendered as a plain row. */
  kind: PhaseStateNeedKind | string;
  label: string;
  /** login: the command the operator runs themself — the daemon never does. */
  command?: string;
  /** external: the change request's URL. */
  ref?: string;
  done: boolean;
  /** `operator` | `provider` once done. */
  doneBy?: string;
  /** RFC3339 — when it was marked done. The mark endpoint returns it; /state
   *  does not carry it yet, so it is optional. */
  doneAt?: string;
  /** operator-check: what the operator saw. */
  note?: string;
}

/** The one action the operator does next (phasestate.Action); absent ⇔ the
 *  phase is done. */
export interface PhaseStateAction {
  id: PhaseStateActionId;
  enabled: boolean;
  waitingFor?: PhaseStateWait;
  /** Where the action happens off the dashboard: `merge-pr`'s change request,
   *  or a plan decision's planning turn. */
  href?: string;
  /** answer-decision's answers — and, on restore-access, the agent's options
   *  for answering the stop otherwise. */
  options?: PhaseStateOption[];
  /** restore-access: what the operator has to do, with each one's done state. */
  needs?: PhaseStateNeed[];
}

/** One reason the phase is not moving (phasestate.Blocker). */
export interface PhaseStateBlocker {
  code: PhaseStateBlockerCode;
  params?: Record<string, unknown>;
  /** ISO timestamp this blocker started to hold, when known. */
  since?: string;
  /** A short operator-facing question (headline.go), set only for
   *  `decision-open` and `access-missing`; absent for every other blocker and
   *  for an older daemon. */
  headline?: string;
  /** The template's closed-vocabulary id, for an SPA that renders its own
   *  translation instead of the computed `headline`. */
  headlineKey?: string;
  /** The chips backing `headline`, in a fixed order (PR, commit, merge, file,
   *  check); absent where headline.go has none. */
  evidence?: PhaseStateEvidence[];
}

/** What the last run did, for the phase's narrative (phasestate.Story). */
export interface PhaseStateStory {
  runOutcome: PhaseRunOutcome;
  /** null when the run's baseline was never measured. */
  criteriaBefore: number | null;
  criteriaAfter: number;
  criteriaTotal: number;
  agentMessage: PhaseAgentMessage | null;
  /** How many attempts the phase guard refused during the run. */
  guardBlocks: number;
  /** How many runs the phase has had. */
  runs: number;
}

/** The graders' answers about the work (phasestate.Checks). `''` ⇔ never graded. */
export interface PhaseStateChecks {
  verifyVerdict: PhaseVerifyVerdict | '';
  verifyDetail: string;
  reviewVerdict: PhaseVerifyVerdict | '';
  /** Review findings no later round resolved. */
  reviewFindings: number;
  /** When the operator accepted an inconclusive verdict without a re-grade
   *  (POST …/verify/accept); absent when never accepted. */
  verifyAcceptedAt?: string;
  /** The operator's own reason text for that acceptance. */
  verifyAcceptReason?: string;
}

/** The one answer per phase — GET/POST …/phases/{id}/state|close (Go
 *  internal/phasestate.PhaseState). Replaces the per-surface derivations
 *  (reviewNextStep.ts, the run-outcome diagnosis modal's blockerGuide.ts). */
export interface PhaseState {
  blocker: PhaseStateBlocker;
  next: PhaseStateAction | null;
  others: PhaseStateBlocker[];
  story: PhaseStateStory;
  checks: PhaseStateChecks;
}

/** One epic phase — mirrors epicPhaseDTO in internal/api/epics.go. */
/** Go: phaseModelUseDTO — one model a phase run actually used, and how many
 * assistant turns it carried. The count is what makes the list readable: "42
 * turns on opus 5.5, 3 on opus 4.1" says the run was nearly finished when the
 * safeguard hit, which "two models" does not. */
export interface PhaseModelUse {
  model: string;
  turns: number;
}

/** One decision holding a phase (Go `decisionHoldRefDTO`). */
export interface DecisionHoldRef {
  decisionId: string;
  question: string;
  /** The planning turn that asked it (D-n's n). */
  seq: number;
  /** null for a decision born in the README rather than an interview. */
  planningSessionId: number | null;
  /** The dashboard path of the planning turn that asked it (Go
   *  phasegate.PlanningTurnLink) — the hold's "decide now" link. Absent for a
   *  README decision, an unknown project slug, or an older daemon. */
  planningTurn?: string;
}

/** A phase's decision hold (Go `decisionHoldDTO`): non-null while a decision it
 *  depends on is undecided and expensive to change. */
export interface DecisionHold {
  /** `decision-undecided: D-3 (<question>)` — the run gate's refusal text. */
  detail: string;
  decisions: DecisionHoldRef[];
}

export interface EpicPhase {
  id: number;
  seq: number;
  name: string;
  /** Absolute doc path on disk (informational). */
  docPath: string;
  /** Path relative to the plan/ dir — the value the docs endpoints accept. */
  docRelPath: string;
  dependsOn: number[];
  checkboxesDone: number;
  checkboxesTotal: number;
  /** Optional on the type so fixtures predating migration 0122 stay valid; the
   *  daemon always sends it (null when nothing holds the phase). */
  decisionHold?: DecisionHold | null;
  /** Unticked `[LAND]` criteria (migration 0105): closed by landing — the daemon
   *  ticks them when the change request merges. Still inside checkboxesTotal. */
  landOpen: number;
  /** The branch the phase's last run committed on (`epic_phases.run_branch`) —
   *  the only branch landing pushes. `''` when the daemon never ran the phase. */
  runBranch: string;
  /** Unticked `[MANUAL]` criteria: only a human closes them. A phase whose open
   *  criteria are ALL manual is refused a run (409 `manual-only`) and listed in
   *  Needs you. Still inside checkboxesTotal. */
  manualOpen: number;
  /** Every open criterion is the operator's ([MANUAL], [LAND] or worded like a
   *  screenshot): a run is refused (409 `operator-only`), so Run is disabled
   *  with `operatorOnlyReason` — the refusal's own message. */
  operatorOnly?: boolean;
  operatorOnlyReason?: string;
  /** The phase doc's own `Status:` header marker (normalized); null when the
   * doc carries none. Lets an executor flag "working on this now" before the
   * first checkbox tick. */
  docStatus: 'pending' | 'in_progress' | 'blocked' | 'done' | 'skipped' | null;
  /** What the agent driving a WHOLE-PLAN run says about this phase, off the doc's
   * `Status:` marker — such a run never stamps the phase's own run fields, so
   * without this the ledger cannot tell which phase it is on. `running`: a plan
   * run is in flight and the doc says In progress. `blocked`: the doc says
   * Blocked and the phase is not complete. Go: epicPhaseDTO.ExecutorState. */
  executorState?: 'running' | 'blocked' | null;
  /** RFC3339 mtime of the phase doc at scan time — liveness signal (executor
   * edits change the doc and re-trigger the scan). */
  docUpdatedAt: string | null;
  /** The doc's `## Completion Report` section (markdown) — what the executor
   * shipped. Null until written; shown in a summary modal on done phases. */
  completionReport: string | null;
  activatedAt: string | null;
  /** external_id of the board task this phase was activated into (null until). */
  boardTaskExternalId: string | null;
  boardTaskId: number | null;
  /** The current board column of that board task (null until activated). */
  boardColumn: BoardColumn | null;
  /** Direct phase-run state (no board task involved). */
  runState: PhaseRunState;
  runSessionUuid: string | null;
  /** The model the linked run session ACTUALLY used (`sessions.model`), not the
   * one that was asked for — the run's own record, reached through
   * `runSessionUuid`. Null when the phase never ran, when its session has not
   * been ingested yet, or when that session carries no model. */
  runModel: string | null;
  /** Every model the run's session actually ran an assistant turn on, in the
   * order they first appeared, with that model's turn count.
   *
   * `runModel` above is the FIRST of them and for most runs the only one. It
   * stops being the only one exactly when it matters: a safeguard refusal moves
   * the session onto an older model and the run continues there, so "the model
   * this run used" was true of its first turn and false of its output.
   * `[]` when the phase never ran or its session is not ingested. */
  runModels: PhaseModelUse[];
  /** True when the run ENDED on a weaker model than it started on. Not
   * `runModels.length > 1`: a context-window marker or a rename produces two
   * entries without any fallback having happened. */
  runModelFellBack: boolean;
  /** The model the phase DOC asks for (`**Model:** opus` in its header —
   * `epic_phases.doc_model`). Null when the doc declares nothing.
   *
   * A DIFFERENT FACT from `runModel`: this is what the plan ASKS FOR and applies
   * to the NEXT run; `runModel` is what a past run actually USED. They disagree
   * legitimately — after the author edits the line, or when the operator overrode
   * the doc from the picker — so they are never merged.
   *
   * Verbatim, including a value the daemon does not know: such a phase is refused
   * at admission (409 `doc-model-unknown`) and the operator has to see the
   * offending text to fix it. */
  docModel: string | null;
  runStartedAt: string | null;
  /** Failure detail (stderr tail / timeout / cancelled) when runState==='failed',
   * the blocked reason when runState==='blocked', and the ticked-criteria count
   * when runState==='partial'. */
  runError: string | null;
  /** This run's completion-loop timeline — see RunEvent. Empty for a run that
   * finished on its first turn, which is the overwhelmingly common case. */
  runEvents: RunEvent[];
  /** Derived: what the run ACHIEVED, as opposed to how the process ended. A
   * `runState: 'done'` run that ticked nothing is `noop`, not `completed` — the
   * green chip keys on THIS, never on runState. */
  runOutcome: PhaseRunOutcome;
  /** End of the last run (null while running / never run). */
  runEndedAt: string | null;
  /** Ticked-criteria count snapshotted at the run's start. NULL means UNMEASURED
   * (rows predating the snapshot), never zero — never render a 0 → N delta from it. */
  runCheckboxesBefore: number | null;
  /** The phase doc's opt-in to post-run verification (`**Verify:** strict`). `off` is
   *  the default, which is why verification is invisible on every plan that never
   *  asked for it. */
  verifyMode: PhaseVerifyMode;
  /** The verdict that opt-in produced, null until a run has been graded. Rendered as
   *  a chip BESIDE the outcome chip, never merged into it: the outcome answers "did
   *  work land?" and the verdict answers "was it confirmed?" — two questions. */
  verifyVerdict: PhaseVerifyVerdict | null;
  verifyDetail: string | null;
  /** The phase doc's opt-in to the deterministic test-first check (`**TDD:** on`),
   *  the verdict git produced, and its detail. Beside the verify fields, never
   *  merged into them: an agent's judgement of whether the work met its criteria
   *  and git's answer to whether the tests came first are different questions with
   *  different next actions. */
  tddMode: PhaseTddMode;
  tddVerdict: PhaseTddVerdict | null;
  tddDetail: TddDetail | null;
  /** The strict test-writer stage of the phase's current run (Go:
   *  api.testWriterDTO, migration 0148): an independent session that wrote the
   *  failing tests before the executor. null when that run never ran it. Optional
   *  so fixtures that predate the field still type-check. */
  testWriter?: PhaseTestWriter | null;
  /** The phase's quality level (proportional quality gates): the doc's
   *  `**Quality:**` row as written ('' when absent), and the effective level
   *  its last run resolved at start with where it came from — off / '' for a
   *  phase that never ran under it. Optional so fixtures that predate the
   *  fields still type-check; absent reads as off / default. */
  qualityHeader?: string;
  qualityLevel?: QualityLevel | '';
  qualitySource?: QualitySource | '';
  /** THE completion gate's answer (server-side, internal/phasegate): may this phase
   *  be called DONE? Read this instead of comparing checkboxesDone to
   *  checkboxesTotal — the client used to re-derive completion and could therefore
   *  disagree with the daemon about the same row.
   *
   *  `unverified` is the state that did not exist before: every criterion ticked and
   *  the grade the doc asked for never arrived. It is deliberately distinct from
   *  both `complete` and a failing verdict — the work may be fine, and nobody knows. */
  completionState: PhaseCompletionState;
  /** Why the gate refused, in the operator's words; [] when complete. A list because
   *  one gate cites every reason it has. */
  completionBlockers: string[];
  /** The server's answer to "may this phase be graded again?" (phaserun.ReverifyEligible):
   *  verification on, every criterion ticked, a run branch, not landed, verdict not
   *  `pass`, no run live. Gates the **Verify again** action — the client never
   *  re-derives it. Absent from a daemon older than the re-verify endpoint. */
  canReverify?: boolean;
  /** The server's answer to "may the test-first check be run now?" — `**TDD:** on`, no
   *  verdict yet, a run branch, not running, no run slot held, no whole-plan run active.
   *  Gates the **Check test-first** action (POST …/tdd-check). Absent from a daemon older
   *  than the endpoint. */
  canCheckTDD?: boolean;
  /** When the operator accepted the inconclusive verdict without a re-grade
   *  (POST …/verify/accept, migration 0148). Absent until accepted; cleared by the
   *  next verdict stamp. The verdict itself is unchanged by an acceptance. */
  verifyAcceptedAt?: string;
  /** The reason the operator gave for that acceptance. Absent until accepted. */
  verifyAcceptReason?: string;
  /** The verdict is `inconclusive` and not yet accepted — the accept endpoint's own
   *  condition. Absent from a daemon older than the accept endpoint. */
  canAcceptVerify?: boolean;
  /** A verification of this phase is in flight right now (verification_runs). */
  verifyRunning?: boolean;
  /** The doc's `## Forecast` blocks (migration 0079) — the PRIOR the planner wrote
   *  and/or the POSTERIOR the executor wrote, in document order. [] for every phase
   *  that declares none, which is all of them until an author opts in.
   *
   *  READ-ONLY DATA. Nothing above it consults a forecast and nothing may start to:
   *  a forecast is a prediction to be scored later, not a contract a phase can
   *  violate. Rendering it beside `completionState` must never read as a verdict. */
  forecasts: PhaseForecast[];
  /** What is wrong with those blocks — an unknown band, a confidence outside 0..1,
   *  a forecast naming no areas, a posterior with no prior to score against.
   *  Computed server-side in the read path, like `EpicSpec.unknownRefs`, and like it
   *  refuses nothing. */
  forecastLints: ForecastLint[];
  /** The learning loop's forecast-vs-actual score of the CURRENT run (migration
   *  0082, internal/surprise). null — never a zero score — when that run was not
   *  scored: no forecast, no actuals, or nothing measurable. ADVISORY: nothing
   *  consults it for completion, and a run is never refused on it. */
  surprise: PhaseSurprise | null;
  /** The phase's landing lifecycle (migration 0103) — see PhaseLanding. */
  landing: PhaseLanding;
  /** Every time this finished phase was reopened because a defect slipped past
   *  its gates (migration 0104), oldest first. [] when never reopened. */
  reopens: PhaseReopen[];
  /** The phase's code reviews (migration 0106, phase_reviews scope='phase'),
   *  newest first. [] when never reviewed. Absent from a daemon older than the
   *  review stage — read it as `phase.reviews ?? []`. */
  reviews?: PhaseReviewSummary[];
  /** What the latest finished verification run was shown; `{}` or absent = not recorded. */
  verifyInputs?: GraderInputs | undefined;
  /** The doc's `kind: review` rounds as the daemon projected them (migration
   *  0123), oldest round first, each with its findings. [] when the doc carries
   *  none; absent from an older daemon — read it as `phase.reviewBlocks ?? []`. */
  reviewBlocks?: ReviewBlock[];
  /** D21: the phase was Done before review findings existed and carries no
   *  block. A badge on the Review tab — never a blocker. */
  legacyReview?: boolean;
  /** The Completion Report's `**Decisions not in the doc**` lines (quality ≥
   *  standard; [] at off). Absent from an older daemon — read `?? []`. */
  declaredDecisions?: ImplicitDecision[];
  /** The reviewers' `implicit_decisions` no declared line covers (same file,
   *  ±10 lines). Advice: it never holds the phase. Absent from an older daemon —
   *  read `?? []`. */
  undeclaredDecisions?: ImplicitDecision[];
  /** Where the phase's agent said it changed course (migration 0120, D23):
   *  workaround words in its assistant prose, oldest first, at most 50 per
   *  session with text. Absent from an older daemon — read `?? []`. */
  workaroundHits?: WorkaroundHit[];
  /** All hits, including the key-only ones past the per-session cap. */
  workaroundTotal?: number;
  /** D20: why the doc's latest review round is incomplete — "round N: <reason>"
   *  — or "" when it is complete or there is none. The completion gate holds the
   *  phase on it. Absent from an older daemon. */
  reviewHold?: string;
  /** The phase's OPEN guard decision: its last run touched protected paths and
   *  nobody answered yet. null otherwise; absent from an older daemon. */
  guardDecision?: NeedsYouDecision | null;
  /** The phase's OPEN review decision (verify-not-trust phase 9): its review cycle
   *  did not settle on its own — repeat the review or accept it as is. null
   *  otherwise; absent from an older daemon. Answered inline on the Review tab. */
  reviewDecision?: NeedsYouDecision | null;
  /** The phase's current stall — its active stage stopped working (Go
   *  phaseStallDTO, internal/stall). null when not stalled; absent from a daemon
   *  older than the stall detector — read it as `phase.stalled ?? null`.
   *  Notification only: nothing about completion consults it. */
  stalled?: PhaseStall | null;
}

/** Which session of a phase run is stalled. */
export type StallStage = 'executor' | 'reviewer' | 'verifier';

/** Why it counts as stalled: no turn for stallMinutes, a session that ended
 *  without its report/verdict/record, or a permission request pending too long. */
export type StallReason = 'no-turns' | 'ended' | 'permission-pending';

/** Mirrors api.phaseStallDTO (the stall_notices ledger the detector's tick keeps). */
export interface PhaseStall {
  stage: StallStage;
  reason: StallReason;
  /** When the stall began (RFC3339): the last sign of life, or the request's time. */
  since: string;
  sinceMinutes: number;
  /** The stalled stage's session; '' while it has not linked one. */
  sessionUuid: string;
  /** The pending permission request behind `permission-pending`. */
  requestId: number | null;
}

/** One finding of a review round (Go reviewFindingDTO, internal/api/review_findings.go). */
export interface ReviewFinding {
  /** The block's finding id (`R1-1`), else `r<round>-<n>`. */
  id: string;
  /** correctness | silent-failure | contract | plan-conformance | quality; ''
   *  when the doc named another type (kept at the head of `note`). */
  type: string;
  file: string;
  line: number | null;
  /** The acceptance criterion (or spec SC-n) it breaks; '' when none. */
  criterion: string;
  /** An existing test failed because of it. */
  testCaught: boolean;
  evidence: string;
  note: string;
  /** The round whose `resolves:` closed it; null while open. */
  resolvedBy: string | null;
}

/** One `kind: review` round of a phase doc (Go reviewBlockDTO). */
export interface ReviewBlock {
  /** "1", "2", … or "plan". */
  round: string;
  verdict: 'PASS' | 'FAIL' | 'INCONCLUSIVE';
  /** false when the review stopped before covering its scope. */
  complete: boolean;
  scopeLeft: string[];
  checkedCallers: string[];
  resolves: string[];
  /** The daemon's prose fallback: the reviewer wrote no readable block. */
  unparsable: boolean;
  source: 'daemon' | 'interactive' | 'backfill';
  writtenAt: string;
  findings: ReviewFinding[];
}

/** GET /api/epics/{taskId}/phases/{phaseId}/findings (Go phaseFindingsDTO). */
export interface PhaseFindings {
  legacyReview: boolean;
  blocks: ReviewBlock[];
}

/** One workaround_hits row (Go workaround.Stored, internal/workaround/store.go;
 *  also GET /api/epics/{taskId}/phases/{phaseId}/workaround-hits). */
export interface WorkaroundHit {
  id: number;
  sessionUuid: string;
  /** The turn's seq in its session; 0 when the turn is gone. */
  turnSeq: number;
  turnAt: string;
  /** The subagent that said it; '' for the session's main chain. */
  agentName: string;
  /** The list entry that matched (as configured, e.g. "for now", "поки що"). */
  word: string;
  sentence: string;
  /** The sentence before and after; '' at either end. */
  before: string;
  after: string;
}

/** One code review of a phase's run as the epic payload carries it (Go reviewDTO,
 *  internal/api/reviews.go). The full row — with `findings`, which the epic
 *  payload leaves '' for size — is GET /api/epics/{taskId}/phases/{phaseId}/reviews
 *  (api/reviews.ts `Review`). */
export interface PhaseReviewSummary {
  id: number;
  /** What the reviewer was shown, recorded beside its verdict; `{}` when not
   *  recorded, absent from an older daemon. */
  inputs?: GraderInputs;
  verdict: 'pass' | 'fail' | 'inconclusive';
  /** `<class>: <detail>` for an inconclusive review, else the reviewer's reasons. */
  detail: string;
  /** 0 for the first review of a run, 1 for the review of its fix re-run. */
  fixRound: number;
  /** The run the review graded. */
  runSessionUuid: string;
  startedAt: string;
  finishedAt: string | null;
  /** The run's guard check (migration 0124); `{}` before it, absent from an older daemon. */
  guard?: GuardSummary;
}

/** What a grader (reviewer or verifier) was shown, recorded beside its verdict.
 *  `{}` = not recorded. */
export interface GraderInputs {
  /** 1 when recorded. */
  v?: number;
  grader?: 'review' | 'verify';
  round?: number;
  /** An operator-triggered repeat, not the automatic grade. */
  manual?: boolean;
  /** Doc sections hidden from the grader: 'completion-report' | 'forecast-posterior' | 'review'. */
  docStripped?: string[];
  docSha256?: string;
  diffBase?: string;
  /** 'guard-summary' | 'look-first' | 'check-first' | 'blast-radius' | 'focus-hint' | 'round2-brief'. */
  hints?: string[];
  model?: string;
  promptSha256?: string;
}

/** Which gate caught a defect in a finished phase — or that none did. */
export type ReopenCaughtBy = 'verifier' | 'review' | 'operator' | 'none';

/** One phase_reopens row (Go reopenDTO, internal/api/phase_reopen.go). */
export interface PhaseReopen {
  id: number;
  reason: string;
  /** The fix's PR/commit URL; '' when none was given. */
  fixUrl: string;
  caughtBy: ReopenCaughtBy;
  /** The criterion labels the reopen unticked. */
  criteria: string[];
  createdAt: string;
}

/** Where a phase's run branch is on its way to the code host. `ready` is DERIVED
 *  server-side (nothing landed yet and the run finished) and never stored. */
export type PhaseLandingState = 'none' | 'ready' | 'pushed' | 'pr_open' | 'merged' | 'returned';

/** Mirrors api.landingDTO. Every nullable field stays null until the step that
 *  writes it has happened. */
export interface PhaseLanding {
  state: PhaseLandingState;
  prUrl: string | null;
  prNumber: number | null;
  /** The provider that opened the change request: 'github' | 'gitlab'. */
  prProvider: string | null;
  /** The change request's last polled status (repoprovider.ChangeStatus), null
   *  until polled. */
  prStatus: PhaseChangeStatus | null;
  landedAt: string | null;
  /** The last landing failure the operator has to act on (today:
   *  `not-authenticated: …`); cleared by the next successful push. */
  error: string | null;
}

/** POST /api/epics/{taskId}/phases/{phaseId}/land `action`: push the run branch,
 *  push it and open a change request, or send the phase back to its agent with
 *  `feedback` (required for 'return', ≤ 20 KB; answers 202 and restarts the run). */
export type PhaseLandAction = 'push' | 'pr' | 'return';

/** Mirrors repoprovider.ChangeStatus — the normalized vocabulary every provider
 *  maps onto (SC-13), so no surface branches on the provider to read it. A
 *  draft is `state: 'open'` + `draft: true`. */
export interface PhaseChangeStatus {
  state: 'open' | 'merged' | 'closed';
  draft: boolean;
  ci: 'success' | 'failure' | 'pending' | 'none';
  review: 'approved' | 'changes_requested' | 'review_required' | 'none';
  /** When the daemon last read it (RFC 3339, UTC). */
  checkedAt: string;
}

/** Mirrors repoprovider.Terms: the provider's vocabulary, so no surface branches
 *  on the provider to pick a label. */
export interface ProviderTerms {
  provider: string;
  change: string;
  changeShort: string;
}

/** GET /api/epics/{taskId}/phases/{phaseId}/review — mirrors api.phaseReviewDTO:
 *  the run branch's diff (the same reader as the board card diff — `base` is the
 *  run's start point, or the checked-out branch for a phase that predates it),
 *  plus the verdict, the landing lifecycle and the provider vocabulary. */
export interface PhaseReview extends TaskDiff {
  /** The branch the phase doc's `**Branch:**` header names; '' when it names
   *  none (or prose). Informational only — land pushes `branch`, never this. */
  headerBranch: string;
  verifyVerdict: PhaseVerifyVerdict | null;
  verifyDetail: string | null;
  landing: PhaseLanding;
  terms: ProviderTerms;
}

/** Surprise components — the keys of `PhaseSurprise.components`. */
export type SurpriseComponent =
  | 'unexpected_areas'
  | 'missed_areas'
  | 'size_miss'
  | 'duration_miss'
  | 'outcome_miss'
  | 'test_surprise'
  | 'overconfidence';

/** What was compared with what — mirrors surprise.Detail. */
export interface PhaseSurpriseDetail {
  forecastKind: string;
  forecastPostHoc: boolean;
  forecastAreas: string[];
  /** null when the run's diff was not measured. */
  actualAreas: string[] | null;
  unexpectedAreas: string[];
  missedAreas: string[];
  matchedAreas: string[];
  forecastSize: string;
  actualSize: string;
  sizeDistance: number | null;
  forecastDuration: string;
  actualDuration: string;
  actualDurationS: number | null;
  durationDistance: number | null;
  forecastOutcome: string;
  /** phasediag outcome: completed | partial | noop | failed. */
  actualOutcome: string;
  testFailuresUnexpected: number | null;
  confidence: number | null;
  majorMiss: boolean;
}

/** Prior → posterior delta: how much reading the code changed the expectation. */
export interface PhaseSurpriseRevision {
  index: number;
  areasAdded: string[];
  areasDropped: string[];
  sizeShift: number | null;
  durationShift: number | null;
  priorOutcome: string;
  posteriorOutcome: string;
  confidenceDelta: number | null;
}

/** One stored phase_surprise row — mirrors surprise.Stored. */
export interface PhaseSurprise {
  /** Headline 0..1: weighted sum of the measurable components, clipped. */
  index: number;
  /** Largest weighted contribution; '' when the index is 0. */
  top: SurpriseComponent | '';
  /** 0..1 per component; null = not measurable (NOT zero). */
  components: Partial<Record<SurpriseComponent, number | null>>;
  weights: Partial<Record<SurpriseComponent, number>>;
  detail: PhaseSurpriseDetail;
  revision: PhaseSurpriseRevision | null;
  summary: string;
  phaseId: number;
  sessionUuid: string;
  forecastDocHash: string;
  actualsSource: string;
  notifiedAt: string | null;
  autoVerifyAt: string | null;
  computedAt: string;
}

/** One stored `## Forecast` block — mirrors phaseForecastDTO.
 *
 *  Every text field is VERBATIM, including a band this daemon does not recognise:
 *  the operator cannot fix a typo the API has already hidden. Render the value as
 *  written and let `forecastLints` say what is wrong with it. */
export interface PhaseForecast {
  /** 'prior' | 'posterior'; '' when the block declares no kind. */
  kind: string;
  /** RFC3339 as the author wrote it; '' when absent. */
  writtenAt: string;
  areas: string[];
  files: string[];
  /** XS | S | M | L | XL, verbatim. */
  sizeBand: string;
  /** '<30m' | '30-90m' | '90m-4h' | '>4h', verbatim. */
  durationBand: string;
  /** done | partial | blocked, verbatim. */
  outcome: string;
  risks: string[];
  /** 0..1; null — NOT 0 — when the author said nothing readable. */
  confidence: number | null;
  /** True when this forecast cannot have been a prediction, so calibration
   *  skips it. `postHocReason` says which observation decided that. */
  postHoc: boolean;
  /** '' when not post hoc; otherwise 'report-filled' (a prior in a doc whose
   *  `## Completion Report` was already filled) or 'after-first-edit' (a
   *  posterior the transcript shows was written after the run's first change to
   *  another file). */
  postHocReason: string;
  /** sha256 of the phase doc at the scan that stored this row. */
  docHash: string;
}

/** One numstat row of a phase's run diff — mirrors gitstat.FileStat. */
export interface PhaseFile {
  path: string;
  added: number;
  removed: number;
  /** True for a binary row, where added/removed are 0 by construction. */
  binary?: boolean;
}

/** GET /api/epics/{taskId}/phases/{phaseId}/files — mirrors phaseFilesDTO
 *  (plan phase 5, D-5): the files the phase's run actually changed, for the
 *  Forecast and actual tab's files row. */
export interface PhaseFiles {
  /** null when nothing was measured yet — never `[]` for "unmeasured". */
  files: PhaseFile[] | null;
  /** RFC3339, when known; '' before anything was ever measured. */
  measuredAt: string;
  /** True when this response was computed live, on this request, rather than
   *  read from the stored phase_actuals row. */
  live: boolean;
  /** Why `files` is null; '' when it is not (or nothing was attempted yet). */
  reason: string;
}

/** One problem with a phase's forecasts — mirrors wsingest.ForecastLint. */
export interface ForecastLint {
  /** The forecast the lint is about: 'prior' | 'posterior' | ''. */
  kind: string;
  /** Stable slug: unknown-kind | unknown-size-band | unknown-duration-band |
   *  unknown-outcome | bad-confidence | missing-areas | posterior-without-prior. */
  code: string;
  message: string;
}

/** The completion gate's states (server-side internal/phasegate).
 *  `unverified` — the work is there and unconfirmed (the grade never landed).
 *  `unreported` — the work is there and unrecorded (no Completion Report, or no
 *  lesson). Two states rather than one because the remedies differ: re-run the
 *  verifier versus write down what happened. */
export type PhaseCompletionState = 'complete' | 'unverified' | 'unreported' | 'incomplete';

/** Checkbox rollup across an epic's phases. */
export interface EpicRollup {
  done: number;
  total: number;
  /** 0..100; 0 when total===0. */
  pct: number;
  /** How many phases the completion gate refuses. A plan reads `done` only at 0. */
  incompletePhases: number;
}

/** One SC-tagged acceptance criterion from plan/spec.md, with the phases that
 * declare they deliver it — mirrors specCriterionDTO in internal/api/epics.go. */
export interface SpecCriterion {
  /** Uppercase spec-criterion id ("SC-1"). */
  cid: string;
  text: string;
  done: boolean;
  /** Phase seqs whose `**Covers:**` line declares this cid; empty = uncovered
   * (never null). */
  coveredBy: number[];
  /** SC ↔ test trace (spec_trace): whether a tagged test PROVES the criterion,
   * separate from the claim above. null when nothing was computed (quality off,
   * or no covering phase has run); absent from a daemon older than the field. */
  state?: SpecTraceState | null;
  /** Test paths backing `state`; [] without a trace. */
  tests?: string[];
  /** Seq of the phase that set `state`; null without a trace. */
  testPhase?: number | null;
}

/** A criterion's traced test state — mirrors sctrace.Verified/Partial/None. */
export type SpecTraceState = 'verified' | 'partial' | 'none';

/** A phase `**Covers:**` reference to an id the spec never declared — a
 * speculation signal. Mirrors specUnknownRefDTO. */
export interface SpecUnknownRef {
  seq: number;
  cid: string;
}

/** Per-epic spec coverage rollup (criteria × phase Covers) — mirrors
 * epicSpecDTO. */
export interface EpicSpec {
  criteria: SpecCriterion[];
  covered: number;
  total: number;
  unknownRefs: SpecUnknownRef[];
}

/** A decision-table chip, strongest first — mirrors the Chip* constants in
 *  internal/wsingest/evidence_table.go. */
export type DecisionChip = 'evidence' | 'remaining' | 'not-implemented' | 'not-verified';

/** The latest plan review's state — mirrors wsingest.PlanReviewState. */
export interface PlanReviewState {
  status: 'none' | 'pass' | 'fail' | 'not-verified';
  /** The inconclusive class (reviewer-timed-out, incomplete, …); "" otherwise. */
  reason: string;
  detail: string;
  /** RFC 3339 when it finished; "" for none. */
  at: string;
}

/** One decision_evidence row behind a chip — mirrors wsingest.EvidenceItem. */
export interface DecisionEvidenceItem {
  kind: 'report' | 'pr' | 'review';
  status: 'evidence' | 'not-implemented' | 'missing';
  /** doc — written into a phase doc; plan-review — the daemon's own plan review. */
  source: 'doc' | 'plan-review';
  phaseId: number | null;
  phaseSeq: number | null;
  excerpt: string;
  reason: string;
}

/** One declared id of the plan — mirrors wsingest.DecisionTableRow. */
export interface DecisionTableRow {
  /** "D-2" | "SC-4". */
  id: string;
  kind: 'decision' | 'criterion';
  text: string;
  /** The decision's answer; "" for a criterion. */
  answer: string;
  /** decided | undecided | recommended for a decision, done | open for a criterion. */
  status: string;
  chip: DecisionChip;
  /** The not-implemented why, or the plan review's reason class. */
  reason: string;
  /** Seqs of the phases claiming it, ascending; never null. */
  phases: number[];
  /** Never null. */
  evidence: DecisionEvidenceItem[];
}

/** Rows per chip — mirrors wsingest.DecisionTableCounts. */
export interface DecisionTableCounts {
  evidence: number;
  remaining: number;
  notImplemented: number;
  notVerified: number;
}

/** The decision → phase → evidence table — mirrors wsingest.DecisionTable (the
 *  epic payload's `evidence`). */
export interface DecisionTable {
  planReview: PlanReviewState;
  /** Never null; empty for a plan with neither decisions nor spec criteria. */
  rows: DecisionTableRow[];
  counts: DecisionTableCounts;
}

/** GET /api/epics/{taskId}/evidence — the table keyed by its task. */
export interface EpicEvidence extends DecisionTable {
  taskId: number;
}

/** One row of GET /api/epics/{taskId}/terminal-sessions: a session that has this
 *  plan open in a terminal (a `terminal` pick, or an automatic resolution in the
 *  last 10 minutes), newest first. `phaseId` is the EpicPhase id as a string, or
 *  null for a pick of the plan without a phase. */
export interface TerminalSession {
  sessionId: number;
  sessionUuid: string;
  phaseId: string | null;
  chosenBy: 'terminal' | 'auto';
  at: string;
  live: boolean;
}

/** One row of GET /api/term/sessions — a live dock PTY, mirrors termSessionDTO
 *  in internal/api/term.go. `detachedAt` is present only while nobody is
 *  attached (a background terminal); `foreground` is the shell's current
 *  foreground process (e.g. `claude`), when the daemon could read it.
 *  `closesAt` is when the daemon's detach-grace reaper closes a detached
 *  session. `project`/`projectPath` name the registered project the cwd
 *  belongs to (absent for one that belongs to none, e.g. an account
 *  terminal) — the terminal cap is daemon-wide, so the too-many overlay lists
 *  every project's sessions and labels each one. */
export interface DockTermSession {
  id: string;
  cwd: string;
  label?: string;
  startedAt: string;
  attached: boolean;
  detachedAt?: string;
  closesAt?: string;
  foreground?: string;
  project?: string;
  projectPath?: string;
  /** Effective title of the Claude Code session the terminal runs (a rename wins). */
  sessionTitle?: string;
  /** Last PTY activity, RFC 3339. */
  lastActiveAt?: string;
}

/** One epic (a workspace plan) — mirrors epicDTO in internal/api/epics.go.
 * `status` is the derived planStatus (zone > README > rollup precedence). */
export interface Epic {
  taskId: number;
  externalId: string;
  projectId: number;
  projectSlug: string;
  title: string;
  status: 'active' | 'paused' | 'done' | 'archived';
  startedAt: string | null;
  planDir: string;
  /** True when plan/SUMMARY.md exists — openable via the docs endpoint
   * (path=SUMMARY.md) in the plan-level summary modal. */
  hasSummary: boolean;
  /** True when plan/spec.md exists. Independent of `spec` below: the file may
   * exist before the scanner has parsed criteria rows out of it. */
  hasSpec: boolean;
  /** Per-epic spec coverage; null when the task has no spec_criteria rows. */
  spec: EpicSpec | null;
  phases: EpicPhase[];
  rollup: EpicRollup;
  /** Whole-plan run state (one agent handed the whole plan, driving core's
   * run-plan skill). Null until the plan has ever been run. Distinct from the
   * per-phase EpicPhase.runState — a plan run never stamps individual phases. */
  planRun: PlanRun | null;
  /** Set when this plan is a MICRO-PLAN: the external id of the board card whose
   * dispatch materialized it. The two are one unit of work seen from two pages. */
  cardExternalId: string | null;
  /** True when the request's `reportsFor` left this plan's completion reports
   * out: every phase's `completionReport` is null because it was not sent, NOT
   * because the phase has none. Absent on a full response. */
  reportsOmitted?: boolean;
  /** Every session task_sessions attaches to this plan: the daemon's own runs
   * (explicit) and the interactive sessions inferred from the plan files they
   * edited (heuristic). Never null — [] means nothing has worked on this plan,
   * which is a different claim from "we don't know". */
  linkedSessions: LinkedSession[];
  /** The decision → phase → evidence table (verify-not-trust phase 12); absent
   *  from an older daemon. */
  evidence?: DecisionTable;
  /** evidence.planReview.status lifted onto the epic; absent from an older daemon. */
  planReviewStatus?: PlanReviewState['status'];
  /** Where a plan kept in the project's specs/ stands: only on this computer,
   * sent for review, or in the default branch. Absent with the daemon's plan
   * branch mode off, and for a plan outside specs/. */
  planState?: PlanState;
  /** True when git ignores the plan's dir — such a plan stays local for good. */
  planIgnored?: boolean;
  /** The plan's PR, or the last failed attempt to open it; absent when none. */
  planPr?: PlanPR | null;
  /** A merged plan's edits waiting for their record PR (SC-21); absent when
   * the plan is not merged or nothing of it is pending. */
  planRecord?: PlanRecord | null;
}

/** Epic.planRecord and the plan-record routes' body: the files of a merged
 * plan the daemon changed that the default branch does not hold yet, and the
 * record branch and PR that carry them. `state` is `open` (PR open), `pushed`
 * (branch pushed, no PR yet), `merged`, `closed`, or empty before the first
 * send; `error` is the last failed send. */
export interface PlanRecord {
  pending: string[];
  branch: string;
  state: string;
  number: number | null;
  url: string | null;
  error: string | null;
}

/** Epic.planState: `local` (only on this computer), `pr-open` (its PR is
 * open), `merged` (the default branch holds it). */
export type PlanState = 'local' | 'pr-open' | 'merged';

/** Epic.planPr and the plan-pr route's body: the plan's PR. `error` is set when
 * the last attempt to open it failed — the plan is then still local. */
export interface PlanPR {
  state: PlanState;
  branch: string;
  number: number | null;
  url: string | null;
  error: string | null;
}

/** One task_sessions row joined to its session — mirrors linkedSessionDTO.
 *
 * This is the THIRD execution path made visible: an operator's own session, or a
 * /run-plan session, is not daemon-spawned and carries no run branch, so the
 * ?planTask= grouping (which resolves sessions from the stamped branch / worktree
 * cwd) cannot see it. Its link is the only evidence it worked on the plan. */
export interface LinkedSession {
  sessionUuid: string;
  /** `explicit` = the daemon spawned this session for this task; `heuristic` =
   * inferred from evidence (edited plan files, cwd overlap). */
  linkSource: 'explicit' | 'heuristic';
  /** 0..1 for heuristic links; 1.0 for explicit ones. Null for links written
   * before the column was populated. */
  confidence: number | null;
  /** SUM of the session's priced turns; null while none is priced. */
  costUsd: number | null;
  startedAt: string;
  endedAt: string | null;
}

/** How a plan run executes its phases. `auto` leaves the run-plan skill's own
 * DAG triage authoritative; the other two force the one call it cannot derive
 * from the manifest. `autopilot` is a way to START a run, never what a run row
 * holds: the daemon runs it as `orchestrate` with PlanRun.autopilot set. */
export type PlanRunMode = 'orchestrate' | 'auto' | 'subagents' | 'inline' | 'autopilot';

/** The plan_runs row for one epic. */
export interface PlanRun {
  agent: string | null;
  mode: PlanRunMode;
  /** Same six-state vocabulary as PhaseRunState, and for the same reason. */
  runState: PhaseRunState;
  runSessionUuid: string | null;
  runStartedAt: string | null;
  runError: string | null;
  /** The plan's autopilot switch is on: an orchestrated run answers the
   * decisions its phases raise instead of stopping for the operator. */
  autopilot?: boolean;
  /** This run's completion-loop timeline — see RunEvent. */
  runEvents: RunEvent[];
}

/** GET/PUT/PATCH /api/epics/{taskId}/docs response body. */
export interface PlanDoc {
  path: string;
  content: string;
  /** On-disk backup path a write created (absent on GET). */
  backup?: string;
}

/** One entry of a plan dir listing (GET /api/epics/{taskId}/files): a
 * plan-relative, "/"-separated path; `editable` only for markdown. */
export interface PlanFileEntry {
  path: string;
  type: 'file' | 'dir';
  size: number;
  modTime: string;
  editable: boolean;
}

/** GET /api/epics/{taskId}/files — every file of the plan dir, sub-folders
 * included, dirs first per level; `truncated` when the daemon's cap cut it. */
export interface PlanFilesList {
  files: PlanFileEntry[];
  truncated: boolean;
}

// --- fusion phase 17: agent hub ----------------------------------------------
// Agent-centric READ-ONLY aggregation. Go DTOs live in internal/api/agent_hub.go.
// Reuses Recommendation / AgentChangeProposal / RetroLesson for the Insights tab
// (same shapes the Retro page renders) — no forked contracts.

/** An agent's picker group (fixed vocabulary; scripts/tests/agent-roles.test.sh
 * enforces it on the shipped roles.json files). Go: knownRoles. */
export type AgentRole = 'orchestrate' | 'implement' | 'review' | 'research' | 'ops' | 'domain';

/** One roster card: a registry identity + its 30-day rollups (folded by
 * normalised agent name). Go: agentRosterRow. */
export interface AgentRosterRow {
  id: number;
  name: string;
  scope: 'global' | 'project';
  projectSlug: string | null;
  origin: 'local' | 'plugin';
  pluginName: string | null;
  model: string | null;
  path: string;
  description: string | null;
  /** Picker group, read from the roles.json beside the agent's file
   * (plugins/<pack>/agents/ or a project's .claude/agents/); 'domain' when the
   * file names no role. */
  role: AgentRole;
  /** False for a plugin agent whose pack the scoped project does not enable;
   * local agents and the unscoped fleet view are always true. */
  enabledInProject: boolean;
  /** The agent resolves to a live registry row the rewriter can act on. */
  improvable: boolean;
  runs30d: number;
  /** success/(success+fail) over judged sessions; null when none in range. */
  successRate: number | null;
  /** Behaviour-failed-run share (0..1) — the roster health dot thresholds it. */
  failedShare: number;
  cost30d: number;
  lastActiveAt: string | null;
}

export interface AgentRosterResp {
  agents: AgentRosterRow[];
}

/** One runs/day sparkline bucket (local day). Go: agentDayCount. */
export interface AgentDayCount {
  day: string;
  runs: number;
}

/** Profile Overview tab. Go: agentOverviewDTO. */
export interface AgentOverview {
  runs30d: number;
  successRate: number | null;
  failedShare: number;
  cost30d: number;
  tokensOut30d: number;
  lastActiveAt: string | null;
  avgMs: number | null;
  p95Ms: number | null;
  runsByDay: AgentDayCount[];
  errors: number;
  errorsByClass: Record<string, number>;
}

/** One Runs-tab row (a subagent run in a session). Go: agentRunRow. */
export interface AgentRun {
  ts: string;
  projectSlug: string;
  sessionUuid: string;
  sessionTitle: string;
  description: string;
  status: string;
  durationMs: number;
}

/** One Activity-tab event. Go: agentActivityRow. */
export interface AgentActivity {
  ts: string;
  type: string;
  toolName: string | null;
  status: string | null;
  sessionUuid: string;
  projectSlug: string;
}

/** One Tasks-tab row (a board task or delegation ledger row). Go: agentTaskRow. */
export interface AgentTask {
  externalId: string;
  title: string;
  status: string;
  source: 'session' | 'delegation';
  phase: string | null;
  verdict: string | null;
  startedAt: string | null;
}

/** Insights tab — the retro/improve rows filtered to the agent. */
export interface AgentInsights {
  recommendations: Recommendation[];
  proposals: AgentChangeProposal[];
  lessons: RetroLesson[];
}

/** GET /api/agents/{id}/hub — the full profile bundle (identity + all tabs). */
export interface AgentProfile extends AgentRosterRow {
  overview: AgentOverview;
  runs: AgentRun[];
  activity: AgentActivity[];
  tasks: AgentTask[];
  insights: AgentInsights;
}

// --- fusion phase 18: system hub ---------------------------------------------
// The catalog-wide extension of the Agent Hub pattern grouped by ROLE (Toolkit =
// Skills/Commands/Templates · Hooks · Insights). Go DTOs live in
// internal/api/system_hub.go. Reuses SystemItem / SystemHook / SystemCommand for
// definition meta — no forked contracts.

/** Go: systemHubSummaryDTO — GET /api/system/hub/summary: the nav count badges. */
export interface SystemHubSummary {
  agents: number;
  skills: number;
  hooks: number;
  commands: number;
  templates: number;
  /** Open insights-inbox count (promotion + stale-override). */
  insights: number;
  /** Active (unresolved) config-lint findings. */
  lintFindings: number;
}

/** One local-day bucket in a usage sparkline. Go: systemHubDayCount. */
export interface SystemHubDayCount {
  day: string;
  count: number;
}

/** Go: skillUsageDTO — the skill profile's 30-day rollup (skill_use grain). */
export interface SkillUsage {
  windowDays: number;
  invocations: number;
  sessions: number;
  projects: number;
  errors: number;
  lastUsed: string | null;
  /** true when the window overlaps pruned (rolled-up) days — counts undercount. */
  approximate: boolean;
  byDay: SystemHubDayCount[];
}

/** One recent invoking session in the skill profile. Go: skillSessionRow. */
export interface SkillSession {
  ts: string;
  sessionUuid: string;
  sessionTitle: string;
  projectSlug: string;
  status: string;
}

/** GET /api/system/skills/{id}/hub — definition meta + usage. Go: skillHubDTO. */
export interface SkillHub extends SystemItem {
  usage: SkillUsage;
  sessions: SkillSession[];
}

/** One config_lint_findings row on a hub profile. Go: systemLintFindingDTO. */
export interface SystemLintFindingRow {
  rule: string;
  severity: LintSeverity;
  message: string;
}

/** GET /api/system/hooks/{id}/hub — the settings entry + lint. Go: hookHubDTO. */
export interface HookHub extends SystemHook {
  lint: SystemLintFindingRow[];
  /** Always false in v1 — hook firings are not tracked (honest note in the UI). */
  firingTelemetry: boolean;
}

/** GET /api/system/commands/{id}/hub — frontmatter + content + approximate usage. */
export interface CommandHub extends SystemCommand {
  /** Redacted frontmatter block. */
  frontmatter: string;
  /** Redacted markdown body. */
  content: string;
  /** Parsed `# How to use` guide. Go: commandHubDTO, always populated
   * (internal/api/system_hub.go:136-140, :443-446 — out.Docs = emptyDocsDTO()
   * first, so the JSON key is never absent). */
  docs: SystemDocs;
  usage: {
    windowDays: number;
    invocations: number;
    /** ALWAYS true — slash-command usage is inferred from prompt text. */
    approximate: boolean;
  };
}

/** Go: systemTemplateDTO — one row of GET /api/system/templates. */
export interface SystemTemplate {
  /** Identity (file stem) — the {name} path handle. */
  name: string;
  fileName: string;
  path: string;
  /** Badge: "core" / "pack:<name>" / "project override". */
  resolution: string;
  /** plugin | project (only plugin built-ins can be copied into the project). */
  source: 'plugin' | 'project';
  pluginName: string;
  /** A built-in shadowed by a project-local copy (project list only). */
  overridden: boolean;
}

/** GET /api/system/templates/{name} — content (read-only). */
export interface SystemTemplateContent extends SystemTemplate {
  content: string;
}

/** 201 body of POST /api/system/templates/{name}/copy. */
export interface SystemTemplateCopyResponse {
  name: string;
  path: string;
  hint: string;
}

/* ---- worktree janitor (internal/api/worktrees.go) ---- */

/** One live worktree, annotated with the janitor's most recent decision. */
export interface WorktreeRow {
  projectSlug: string;
  path: string;
  branch: string | null;
  isMain: boolean;
  dirtyFiles: number;
  lastVerdict: string | null;
  lastReason: string | null;
  lastSweptAt: string | null;
}

/** One journal row: what the janitor decided, and whether it acted. */
export interface WorktreeSweep {
  ts: string;
  projectSlug: string | null;
  path: string;
  branch: string | null;
  verdict: string;
  reason: string;
  salvageBranch: string | null;
  files: number;
  removed: boolean;
  error: string | null;
}

export interface WorktreesResponse {
  live: WorktreeRow[];
  sweeps: WorktreeSweep[];
  /** False when SWARMERY_WTJANITOR disables the sweeper — the history below is
   * then historical, not current, and the panel says so. */
  enabled: boolean;
}

// --- phase landing (Phase 5): land request/response + project VCS --------------
// PhaseLanding / PhaseReview / ProviderTerms live with EpicPhase above.

/** The provider vocabulary under the name the project VCS endpoint uses. */
export type VcsTerms = ProviderTerms;

/** Body of POST /api/epics/{taskId}/phases/{phaseId}/land. `return` sends the
 *  phase back to its agent with the reviewer's feedback; `reason: "ci-failure"`
 *  (the state's return-ci) may leave the feedback out — the daemon writes the
 *  standard red-CI note naming the change request. */
export type PhaseLandRequest =
  | { action: 'push' }
  | { action: 'pr'; draft?: boolean }
  | { action: 'return'; feedback: string }
  | { action: 'return'; reason: 'ci-failure'; feedback?: string };

/** 200 of POST …/land — mirrors the land handler's response. */
export interface PhaseLandResponse {
  branch: string;
  base: string;
  action: PhaseLandRequest['action'];
  landing: PhaseLanding;
  /** The provider's vocabulary (push/pr only; absent on a return). */
  terms?: VcsTerms;
}

/** The stable discriminators of a land/review refusal (409 and 422 bodies). */
export type PhaseLandErrorCode =
  | 'phase-running'
  | 'no-run-branch'
  /** 409: the run branch is gone from the repo. A finished phase was settled
   *  as merged on the spot (the body then carries `landing`). */
  | 'run-branch-gone'
  | 'push-to-base-refused'
  | 'fork-workflow-unsupported'
  | 'not-authenticated'
  | 'no-push-access'
  | 'remote-diverged'
  | 'no-remote'
  | 'binary-missing'
  | 'provider-unknown'
  | 'push-failed'
  | 'change-request-failed'
  /** POST …/orphan-branch/land only: the orphan gate's refusals
   *  (api.resolveOrphanBranch) — not a swarm/phase-<id> name, a live phase's
   *  branch, or a project with no known path. */
  | 'branch-refused'
  | 'branch-live-phase'
  | 'no-project-path';

/** POST /api/epics/{taskId}/orphan-branch/land — mirrors api.landOrphanBranch.
 *  Nothing is stored: the change request is the record, `url` its link. */
export interface OrphanLandResponse {
  branch: string;
  base: string;
  url: string;
  /** null when the URL carried no number. */
  number: number | null;
  terms: ProviderTerms;
}

/** Mirrors api.vcsRemoteDTO: the project's `origin`, credentials stripped. */
export interface VcsRemote {
  /** '' when the repo has no origin. */
  url: string;
  present: boolean;
  /** '' when the repo has no origin. */
  protocol: 'https' | 'ssh' | '';
}

/** Mirrors api.vcsAuthDTO: whether the daemon is signed in to the host. */
export interface VcsAuth {
  status: 'ok' | 'missing' | 'expired' | 'unknown';
  /** '' when unknown. */
  login: string;
  source: 'cli' | 'store' | 'none';
}

/** GET /api/projects/{id}/vcs — mirrors api.vcsDTO (cached 60s server-side).
 *  `provider` is for icon lookup only: every label comes from `terms`. */
export interface VcsInfo {
  provider: 'github' | 'gitlab' | 'unknown';
  host: string;
  terms: VcsTerms;
  remote: VcsRemote;
  auth: VcsAuth;
  /** The configured change-request target; '' = the host's default branch. */
  baseBranch: string;
  allowPushToBase: boolean;
  /** Why `provider` is what it is. */
  source: 'config' | 'host' | 'probe' | 'unknown';
  /** The provider CLI's sign-in command for `host` ("<cli> auth login
   *  --hostname <host>"), chosen by the daemon so the UI never branches on
   *  `provider`; '' when there is no CLI to name (unknown provider, no host). */
  cliLogin: string;
  /** True when the origin exists but its host could not be classified: the UI
   *  asks once which service hosts it (PUT …/vcs/provider). */
  askProvider?: boolean;
}

/** The answer PUT /api/projects/{id}/vcs/provider accepts. */
export type VcsProviderAnswer = 'github' | 'gitlab';

// --- vcs sign-in (phase 8) ---

/** POST /api/projects/{id}/vcs/login {"method":"device"} → 202 — what the
 *  human needs to finish a device-flow sign-in in a browser. The device code
 *  itself never leaves the daemon; `loginId` is the handle to poll. */
export interface VcsLoginStart {
  loginId: string;
  userCode: string;
  verificationUri: string;
  /** The verification URI with the user code pre-filled, when the host sends one. */
  verificationUriComplete?: string;
  /** Seconds until the user code expires. */
  expiresIn: number;
  /** Seconds to wait between polls. */
  interval: number;
}

/** One device-flow poll step's outcome. */
export type VcsLoginStatus = 'pending' | 'ok' | 'expired' | 'denied';

/** GET /api/projects/{id}/vcs/login/{loginId} → 200 (ONE poll step). */
export interface VcsLoginPoll {
  status: VcsLoginStatus;
  /** The signed-in account, on `ok` ('' when the host could not be asked). */
  login?: string;
  /** Seconds to wait before the next poll — raised when the host said slow_down. */
  interval: number;
}

/** POST /api/projects/{id}/vcs/login {"method":"token","token":"…"} → 200. */
export interface VcsTokenResult {
  status: 'ok';
  login: string;
}

/** The `code` of a refused sign-in request (409 / 422 / 429 / 404 / 502). */
export type VcsLoginErrorCode =
  | 'device-flow-unconfigured'
  | 'device-flow-disabled'
  | 'device-flow-failed'
  | 'too-many-pending-logins'
  | 'login-not-found'
  | 'token-unverified'
  | 'not-authenticated'
  | 'no-remote'
  | 'provider-unknown'
  | 'no-project-path';

// --- landing status (phase 7) ---

/** The stable discriminators of a refused POST
 *  /api/epics/{taskId}/phases/{phaseId}/landing/refresh: 409
 *  `no-change-request` (the phase has no PR/MR to read), or a 422 whose code is
 *  the landing_error code the daemon stamped (`status-failed` for a read that
 *  failed for any unclassified reason). */
export type PhaseLandingRefreshErrorCode =
  | 'no-change-request'
  | 'not-authenticated'
  | 'binary-missing'
  | 'no-remote'
  | 'provider-unknown'
  | 'status-failed';

// --- session-start cost: GET /api/projects/{id}/first-request ---------------

/** Go: firstreq.Measured — real usage of each session's first request. */
export interface FirstRequestMeasured {
  /** Median cache write (5m + 1h) of the first assistant turn. */
  medianTokens: number;
  /** Median whole first prompt (input + cache read + cache write). */
  medianPromptTokens: number;
  sessions: number;
}

/** Go: firstreq.Breakdown — an ESTIMATE (~bytes/4) of medianPromptTokens. */
export interface FirstRequestEstimate {
  claudeMd: number;
  mcp: number;
  skills: number;
  /** Measured prompt minus the three parts above. */
  other: number;
  /** The caveat, verbatim. */
  note: string;
  claudeMdFiles: string[];
  mcpTools: number;
  mcpSchemas: number;
  skillCount: number;
}

/** Go: mcpcfg.ConfiguredServer. */
export interface ConfiguredMcpServer {
  name: string;
  scope: string;
  source: string;
}

/** Go: firstRequestDTO. */
export interface FirstRequest {
  windowDays: number;
  measured: FirstRequestMeasured;
  estimate: FirstRequestEstimate;
  mcpServers: ConfiguredMcpServer[];
}

// ---------------------------------------------------------------------------
// Source browser — GET /api/projects/{id}/source/{roots,tree,file,diff}
// (Go: srctree.Root / srctree.Entry / srctree.File, internal/api/source.go).

/** Go: srctree.Root — one browsable checkout of a project. */
export interface SourceRoot {
  /** First 12 hex of sha256(abs path); stable, and the only way to address a root. */
  id: string;
  path: string;
  /** Abs path of the repo's main checkout; "" for kind=project. */
  repo: string;
  /** "" when detached (or unknown). */
  branch: string;
  kind: 'project' | 'checkout' | 'worktree';
  isMain: boolean;
}

/** Git change state of an entry. */
export type SourceStatus = 'added' | 'modified' | 'deleted' | 'untracked' | 'renamed';

/** Go: srctree.Entry — one child of a listed folder. */
export interface SourceEntry {
  name: string;
  type: 'dir' | 'file' | 'symlink';
  size: number;
  /** Git-ignored (dimmed in the tree). */
  ignored: boolean;
  /** Matched by the secret patterns: listed by name, content never served. */
  secret: boolean;
  status: SourceStatus | null;
  /** A folder with a changed file somewhere below it. */
  hasChanges: boolean;
}

/** Go: srctree.File — a file's content as served. */
export interface SourceFile {
  content: string;
  size: number;
  binary: boolean;
  truncated: boolean;
  language: string;
  hash: string;
}

/** The file's working-tree diff against HEAD. */
export interface SourceDiff {
  patch: string;
  truncated: boolean;
}
