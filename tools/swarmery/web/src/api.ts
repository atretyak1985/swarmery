// Typed client for the swarmery REST API.
// All response types live in ./api/types.ts (frozen contract) — do not
// declare API types here.

import type {
  AccountBinding,
  AccountsResponse,
  AdviseStats,
  AnalyticsDimension,
  AnalyticsMetric,
  ApprovalRule,
  AttachResponse,
  BoardColumn,
  BoardTask,
  BreakdownResp,
  AddConnectorInput,
  BlastResponse,
  Connector,
  ConnectorsResponse,
  DetachResponse,
  DiscardTaskResponse,
  DispatchStatus,
  DockTermSession,
  LandTaskResponse,
  PhaseLandErrorCode,
  PhaseLandRequest,
  PhaseLandResponse,
  OrphanLandResponse,
  PhaseReview,
  VcsInfo,
  VcsProviderAnswer,
  TaskDiff,
  AutonomyResp,
  DocDetail,
  DocLang,
  DocMeta,
  DurationsResp,
  Epic,
  ErrorsResp,
  ExplorationResp,
  FileContentionResponse,
  FileSessionsResponse,
  FunnelResp,
  HealthResponse,
  ReviewHandovers,
  MatrixResp,
  DuplicatePlaybookResponse,
  MemoryConsolidateResp,
  MemoryFileContent,
  MemoryLintReport,
  MemoryListResp,
  NeedsYouResponse,
  OnboardConfig,
  PlaybookRollup,
  ProductivityResp,
  UsageLoginComplete,
  UsageLoginStart,
  UsageResp,
  AccountProbeResponse,
  OnboardRequest,
  OnboardResponse,
  Playbook,
  PermissionEscalation,
  PhaseDiagnosis,
  CheckCheckout,
  ProjectCheckout,
  ProjectCheckoutConflictBody,
  ProjectCheckoutReason,
  ProjectFastForwardResult,
  ResolvePhaseWorktreeRequest,
  ResolvePhaseWorktreeResult,
  StaleWorktree,
  PermissionPresetInput,
  PermissionPresetView,
  PermissionRequest,
  PermissionRequestStatus,
  PlanDoc,
  PlanPR,
  PlanRecord,
  PlanFileEntry,
  PlanFilesList,
  PlanRevision,
  TerminalSession,
  PlanRunMode,
  PlanCritique,
  PlanningCost,
  PlanningQuestion,
  PlanningStart,
  PlanningStageReturnBody,
  PlanningStatus,
  RevisionConflict,
  RevisionFile,
  ProjectDetail,
  FirstRequest,
  RunConflictCode,
  ProjectMeta,
  ProjectMetaPatch,
  ProjectConfigInvalid,
  ProjectConfigProbeResponse,
  ProjectConfigWriteResponse,
  ProjectOverviewResp,
  ProjectPluginsResponse,
  PluginRepairResponse,
  ProjectPluginToggleResponse,
  ProjectsHealthResponse,
  ProjectsResponse,
  ProvisionResponse,
  Recommendation,
  RecommendationsResp,
  RecommendationStatus,
  RemoveAccountResponse,
  RetroAgentsResp,
  RetroFrictionResp,
  RetroLessonGroupsResp,
  RetroLessonsResp,
  RetroTasksResp,
  Routine,
  RoutineInput,
  RoutineRun,
  SearchResponse,
  ContextHogsReport,
  PendingSession,
  SessionDetailResponse,
  SessionHandoffRequest,
  SessionHandoffResponse,
  SessionOutcome,
  SessionsResponse,
  StatsOverview,
  StatsToday,
  TaskDetail,
  SkillsResp,
  TasksResponse,
  TimeseriesResp,
  ToolsResp,
  ToolsResponse,
  LinkBulkPromptResult,
  LinkCommandQueued,
  LinkControlEnabled,
  LinkMessageQueued,
  SwarmClaims,
  SwarmMessage,
  WorktreeCleanupApplyResult,
} from './api/types';
import { t } from '@lingui/core/macro';
import { currentLocale } from './i18n/locale';
import { apiFetch } from './lib/dashboardSession';
import { mockApi } from './mock/data';

/** Offline mock mode — fixture data + fake WS (VITE_MOCK=1). */
export const MOCK: boolean = import.meta.env.VITE_MOCK === '1';

async function get<T>(path: string): Promise<T> {
  const res = await apiFetch(path);
  if (!res.ok) {
    throw new Error(`GET ${path}: ${res.status}`);
  }
  return (await res.json()) as T;
}

export interface SessionFilters {
  /** Project slug or id (server matches either). */
  project?: string;
  status?: string;
  /**
   * Workspace task id of a plan — narrows the list to the sessions that plan
   * run produced (its controller, every phase run, and the subagents resolved
   * from the run worktree). Server-side, so the Plans panel and the Sessions
   * page group by the same rule.
   */
  planTask?: number;
}

export function fetchProjects(includeArchived = false): Promise<ProjectsResponse> {
  if (MOCK) return mockApi.projects();
  return get(`/api/projects${includeArchived ? '?include=archived' : ''}`);
}

/** GET /api/projects/{id} — enriched project + local components + stats. */
export function fetchProject(id: number | string): Promise<ProjectDetail> {
  if (MOCK) return mockApi.project(id);
  return get(`/api/projects/${encodeURIComponent(id)}`);
}

/** GET /api/projects/{id}/first-request — measured first-request size + its estimated split. */
export function fetchProjectFirstRequest(id: number | string): Promise<FirstRequest> {
  return get(`/api/projects/${encodeURIComponent(id)}/first-request`);
}

/** GET /api/projects/{id}/overview — Canvas v2 editorial aggregate (rightNow / thisWeek / attention). */
export function fetchProjectOverview(id: number | string): Promise<ProjectOverviewResp> {
  return get(`/api/projects/${encodeURIComponent(id)}/overview`);
}

/** DELETE /api/projects/{id} — soft-archive (remove from the default list). */
export async function archiveProject(id: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/projects/${String(id)}`, { method: 'DELETE' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`archive failed: ${{ status: res.status }}`);
  }
}

/** POST /api/projects/{id}/restore — un-archive. */
export async function restoreProject(id: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/projects/${String(id)}/restore`, { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`restore failed: ${{ status: res.status }}`);
  }
}

/** POST /api/projects/{id}/architecture/rebuild — force-regenerate the
 * architecture map via the provision pipeline (single-flight; 202 returns the
 * in-flight job when one is already running). */
export async function rebuildArchitectureMap(id: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/projects/${String(id)}/architecture/rebuild`, { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`rebuild failed: ${{ status: res.status }}`);
  }
}

/** GET /api/projects/health — per-project week-over-week health rows. */
export function fetchProjectsHealth(): Promise<ProjectsHealthResponse> {
  if (MOCK) return mockApi.projectsHealth();
  return get('/api/projects/health');
}

/** PATCH /api/projects/{id} — update pinned / tags (dashboard-only meta). */
export async function patchProject(id: number, patch: ProjectMetaPatch): Promise<ProjectMeta> {
  if (MOCK) return { pinned: patch.pinned ?? false, tags: patch.tags ?? [] };
  const res = await apiFetch(`/api/projects/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(patch),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`update failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as ProjectMeta;
}

/**
 * POST /api/projects/{id}/detach — remove the swarmery-owned entries from the
 * project's .claude/settings.json. dryRun=true returns the plan without writing
 * (rendered as a preview before the real call); full=true also removes the
 * other onboarding artifacts (project.json, statusline scripts). 403 when the
 * endpoint is disabled (no SWARMERY_ONBOARD_ROOTS) or the path is outside the
 * allow-list.
 */
export async function detachProject(
  id: number,
  dryRun: boolean,
  full: boolean,
): Promise<DetachResponse> {
  if (MOCK) {
    return {
      detached: true,
      dryRun,
      steps: ['- enabledPlugins.core@swarmery', '- extraKnownMarketplaces.swarmery'],
      ...(dryRun ? {} : { backup: '.claude/settings.json.bak' }),
    };
  }
  const params = new URLSearchParams();
  if (dryRun) params.set('dryRun', '1');
  if (full) params.set('full', '1');
  const qs = params.size > 0 ? `?${params.toString()}` : '';
  const res = await apiFetch(`/api/projects/${String(id)}/detach${qs}`, {
    method: 'POST',
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`detach failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as DetachResponse;
}

/**
 * POST /api/projects/{id}/attach — re-enable swarmery for a detached project:
 * merge the swarmery entries back into settings.json, restore project.json
 * from its .bak, reinstall hooks. dryRun=true returns the plan without writing.
 * 403 when the endpoint is disabled (no SWARMERY_ONBOARD_ROOTS / workspace
 * root) or the path is outside the allow-list.
 */
export async function attachProject(id: number, dryRun: boolean): Promise<AttachResponse> {
  if (MOCK) {
    return {
      attached: true,
      dryRun,
      // i18n-ignore — mock-only fixture steps
      steps: ['+ enabledPlugins.core@swarmery', '+ .claude/project.json restored from project.json.bak'],
      ...(dryRun ? {} : { backup: '.claude/settings.json.bak' }),
    };
  }
  const qs = dryRun ? '?dryRun=1' : '';
  const res = await apiFetch(`/api/projects/${String(id)}/attach${qs}`, {
    method: 'POST',
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`attach failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as AttachResponse;
}

/** GET /api/projects/{id}/plugins — marketplace catalog × enabledPlugins. */
export function fetchProjectPlugins(id: number | string): Promise<ProjectPluginsResponse> {
  if (MOCK) return mockApi.projectPlugins();
  return get(`/api/projects/${encodeURIComponent(id)}/plugins`);
}

/**
 * PUT /api/projects/{id}/plugins/{name} — flip a pack in the project's
 * .claude/settings.json (merge-only, .bak backup on the daemon side). Takes
 * effect in the NEXT Claude Code session. 403 when the daemon write fence is
 * closed; 409 when settings.json is missing/malformed — surfaced inline.
 */
export async function toggleProjectPlugin(
  id: number,
  name: string,
  enabled: boolean,
): Promise<ProjectPluginToggleResponse> {
  if (MOCK) return { name, enabled, changed: true, backup: '.claude/settings.json.bak' };
  const res = await apiFetch(`/api/projects/${String(id)}/plugins/${encodeURIComponent(name)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`toggle failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as ProjectPluginToggleResponse;
}

/**
 * POST /api/projects/{id}/plugins/{name}/repair — runs `claude plugin
 * install|update <id> --scope project` on the daemon side. The action is chosen
 * by the daemon from the current drift status, so the client cannot ask for an
 * install where an update is what is needed. Takes effect in the NEXT Claude
 * Code session, which is why the response always sets restart.
 *
 * Projects whose .claude is a symlinked overlay cannot take a project-scope
 * write at all; the daemon installs at user scope instead and says so in
 * `scope`. Check `warning` on success — it is set when that fallback could not
 * revert the global enable it caused.
 */
export async function repairProjectPlugin(
  id: number,
  pluginId: string,
): Promise<PluginRepairResponse> {
  if (MOCK)
    return {
      id: pluginId,
      action: 'install',
      scope: 'project',
      output: 'mock',
      status: 'ok',
      restart: true,
    };
  const res = await apiFetch(
    `/api/projects/${String(id)}/plugins/${encodeURIComponent(pluginId)}/repair`,
    { method: 'POST' },
  );
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string; output?: string };
    throw new Error(data.error ?? data.output ?? t`repair failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as PluginRepairResponse;
}

/**
 * Thrown by putProjectConfig on a 422: the value failed the pack's declared
 * schema. Carries the server's structured `problems` (one human line per
 * dotted field path, e.g. "repro.test is required") so a caller with
 * field-level UI (PluginConfigModal) can place each one next to its input
 * instead of only showing a joined sentence. Mirrors EscalationRequiredError
 * below — same "typed error carries the structured payload" shape.
 */
export class ConfigValidationError extends Error {
  readonly problems: string[];
  constructor(payload: ProjectConfigInvalid) {
    super(payload.error);
    this.name = 'ConfigValidationError';
    this.problems = payload.problems;
  }
}

/**
 * PUT /api/projects/{id}/config/{key} — write ONE top-level key of the
 * project's .claude/project.json. Every other key keeps its value, its position
 * in the file, and the file's 2-space formatting; the daemon backs the previous
 * contents up to project.json.bak first.
 *
 * Only keys a catalogued pack declared in its requirements.json are writable
 * (404 otherwise). 403 when the daemon write fence is closed or the project sits
 * outside it; 409 when there is no project.json to merge into; 422 when the
 * value fails the pack's declared schema — thrown as {@link ConfigValidationError}
 * so the caller can place each problem on its field; every other non-2xx
 * throws a plain Error with the server's message.
 */
export async function putProjectConfig(
  id: number,
  key: string,
  value: unknown,
): Promise<ProjectConfigWriteResponse> {
  if (MOCK) return { key, written: true, backup: '.claude/project.json.bak', changed: true };
  const res = await apiFetch(`/api/projects/${String(id)}/config/${encodeURIComponent(key)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ value }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as Partial<ProjectConfigInvalid>;
    if (res.status === 422 && data.problems !== undefined) {
      throw new ConfigValidationError({
        error: data.error ?? t`invalid config`,
        problems: data.problems,
      });
    }
    throw new Error(data.error ?? t`config write failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as ProjectConfigWriteResponse;
}

/**
 * POST /api/projects/{id}/config/{key}/probe — ask a live `claude` session for
 * REAL candidate values for the fields the pack nominated. Writes nothing: the
 * answer only fills datalists, and saving stays an explicit `save`.
 *
 * Runtime failures are NOT exceptions here. A timeout, a missing binary, prose
 * instead of JSON — all of them come back 200 with empty `suggestions` and a
 * `reason` to show in grey. Only the refusals throw: 403 (fence), 404 (the key
 * declares no probe), and 400 with `problems` when the probe's own inputs are
 * still empty — thrown as {@link ConfigValidationError} so the modal can place
 * each problem on its field, exactly as it does for a rejected save.
 *
 * `signal` is worth passing: the server's timeout hangs off the REQUEST context,
 * so aborting the fetch kills the agent process instead of orphaning it for the
 * next three minutes.
 */
export async function probeProjectConfig(
  id: number,
  key: string,
  value: unknown,
  signal?: AbortSignal,
): Promise<ProjectConfigProbeResponse> {
  // i18n-ignore — mock-only path
  if (MOCK) return { suggestions: {}, reason: 'probe is unavailable in mock mode' };
  const res = await apiFetch(
    `/api/projects/${String(id)}/config/${encodeURIComponent(key)}/probe`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ value }),
      // `?? null` because RequestInit.signal is AbortSignal | null under
      // exactOptionalPropertyTypes — undefined is not one of its inhabitants.
      signal: signal ?? null,
    },
  );
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as Partial<ProjectConfigInvalid>;
    if (res.status === 400 && data.problems !== undefined) {
      throw new ConfigValidationError({
        error: data.error ?? t`the probe needs more fields filled in first`,
        problems: data.problems,
      });
    }
    throw new Error(data.error ?? t`probe failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as ProjectConfigProbeResponse;
}

/** GET /api/projects/onboard/config — defaults + enabled state for the modal. */
export function fetchOnboardConfig(): Promise<OnboardConfig> {
  return get('/api/projects/onboard/config');
}

/**
 * POST /api/projects/onboard — bootstrap a new consumer project (.claude/
 * settings.json + project.json + workspace namespace). The endpoint is fenced
 * to an allow-list and returns 403 when disabled; non-2xx throws the server's
 * error text so the form can surface it inline. An empty workspaceRoot falls
 * back to the server default.
 */
export async function onboardProject(
  slug: string,
  path: string,
  packs: string[],
  workspaceRoot?: string,
): Promise<OnboardResponse> {
  const body: OnboardRequest = { slug, path, packs };
  if (workspaceRoot !== undefined && workspaceRoot !== '') body.workspaceRoot = workspaceRoot;
  const res = await apiFetch('/api/projects/onboard', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`onboard failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as OnboardResponse;
}

export interface SessionPageOpts {
  /** Server default 100, max 500. */
  limit?: number;
  /** nextCursor of the previous page. */
  cursor?: string;
}

export function fetchSessions(
  filters: SessionFilters = {},
  page: SessionPageOpts = {},
): Promise<SessionsResponse> {
  if (MOCK) return mockApi.sessions(filters);
  const qs = new URLSearchParams();
  if (filters.project !== undefined) qs.set('project', filters.project);
  if (filters.status !== undefined) qs.set('status', filters.status);
  if (filters.planTask !== undefined) qs.set('planTask', String(filters.planTask));
  if (page.limit !== undefined) qs.set('limit', String(page.limit));
  if (page.cursor !== undefined) qs.set('cursor', page.cursor);
  const query = qs.toString();
  return get(`/api/sessions${query === '' ? '' : `?${query}`}`);
}

/** Narrows the 202 "not ingested yet" answer from the 200 session detail. */
export function isPendingSession(r: SessionDetailResponse): r is PendingSession {
  return 'pending' in r && r.pending === true;
}

export function fetchSession(id: number | string): Promise<SessionDetailResponse> {
  if (MOCK) return mockApi.session(id);
  return get(`/api/sessions/${encodeURIComponent(id)}`);
}

export function fetchSessionHandoff(id: number | string): Promise<SessionHandoffResponse> {
  if (MOCK) return mockApi.sessionHandoff(id);
  return get(`/api/sessions/${encodeURIComponent(id)}/handoff`);
}

/**
 * POST /api/sessions/{id}/handoff — «continue from handoff» on a cache-cold
 * session. Resolves `ready` with the existing brief, or `generating` when the
 * daemon started one (a session_updated frame announces it). Rejects with the
 * server's sentence on 409 (not a handoff candidate) and 503 (generation off).
 */
export async function requestSessionHandoff(id: number): Promise<SessionHandoffRequest> {
  if (MOCK) return mockApi.requestSessionHandoff(id);
  const res = await apiFetch(`/api/sessions/${String(id)}/handoff`, { method: 'POST' });
  if (!res.ok) throw new Error(await errText(res));
  return (await res.json()) as SessionHandoffRequest;
}

export function fetchSessionContextHogs(id: number | string): Promise<ContextHogsReport> {
  if (MOCK) return mockApi.sessionContextHogs(id);
  return get(`/api/sessions/${encodeURIComponent(id)}/context-hogs`);
}

export function fetchStatsToday(): Promise<StatsToday> {
  if (MOCK) return mockApi.statsToday();
  return get('/api/stats/today');
}

/** Day-scoped overview stats + trailing series (parity contract). */
export function fetchStatsOverview(day: string, project?: string): Promise<StatsOverview> {
  if (MOCK) return mockApi.statsOverview(day);
  const qs = new URLSearchParams({ day });
  if (project !== undefined) qs.set('project', project);
  return get(`/api/stats/overview?${qs.toString()}`);
}

export function fetchHealth(): Promise<HealthResponse> {
  if (MOCK) return mockApi.health();
  return get('/api/health');
}

/**
 * GET /api/reviews/handovers[?project=<slug>] — review hand-overs counted by
 * cause (spec | executor | incomplete | test-writer): overall, per project and
 * per plan. Every cause is present in every count, zero included.
 */
export function fetchReviewHandovers(project?: string): Promise<ReviewHandovers> {
  if (MOCK) {
    const zero = { spec: 0, executor: 0, incomplete: 0, 'test-writer': 0 };
    return Promise.resolve({ handoversByCause: zero, byProject: [], byPlan: [] });
  }
  const q = project !== undefined && project !== '' ? `?project=${encodeURIComponent(project)}` : '';
  return get(`/api/reviews/handovers${q}`);
}

// --- analytics ----------------------------------------------------------------

/** Optional local-day range; the server defaults to the last 14 days. */
export interface AnalyticsRange {
  from?: string;
  to?: string;
  /** Global project scope — slug or id (server matches either). */
  project?: string;
}

function rangeQuery(range: AnalyticsRange, extra: Record<string, string>): string {
  const qs = new URLSearchParams(extra);
  if (range.from !== undefined) qs.set('from', range.from);
  if (range.to !== undefined) qs.set('to', range.to);
  if (range.project !== undefined) qs.set('project', range.project);
  return qs.toString();
}

/** Daily series for the main chart (one series per group member). */
export function fetchTimeseries(
  metric: AnalyticsMetric,
  group: AnalyticsDimension,
  range: AnalyticsRange = {},
): Promise<TimeseriesResp> {
  if (MOCK) return mockApi.timeseries(metric, group, range);
  return get(`/api/stats/timeseries?${rangeQuery(range, { metric, group })}`);
}

/** Ranked totals for the current pivot dimension. */
export function fetchBreakdown(
  by: AnalyticsDimension,
  range: AnalyticsRange = {},
): Promise<BreakdownResp> {
  if (MOCK) return mockApi.breakdown(by, range);
  return get(`/api/stats/breakdown?${rangeQuery(range, { by })}`);
}

/** Agents|skills × projects cross-tab (metric=runs, or cost for agents). */
export function fetchMatrix(
  rows: 'agent' | 'skill',
  metric: 'runs' | 'cost' = 'runs',
  range: AnalyticsRange = {},
): Promise<MatrixResp> {
  if (MOCK) return mockApi.matrix(rows, metric, range);
  return get(`/api/stats/matrix?${rangeQuery(range, { rows, cols: 'project', metric })}`);
}

/** Per-tool call/error/denied counts + duration stats (analytics uplift).
 * `agent` optionally narrows every row + column to one attributed agent. */
export function fetchToolStats(range: AnalyticsRange = {}, agent?: string): Promise<ToolsResp> {
  if (MOCK) return mockApi.toolStats(range, agent);
  return get(`/api/stats/tools?${rangeQuery(range, agent ? { agent } : {})}`);
}

/** Per-skill invocation/error/denied counts + duration stats (analytics uplift).
 * `agent` optionally narrows every row + column to one attributed agent. */
export function fetchSkillStats(range: AnalyticsRange = {}, agent?: string): Promise<SkillsResp> {
  if (MOCK) return mockApi.skillStats(range, agent);
  return get(`/api/stats/skills?${rangeQuery(range, agent ? { agent } : {})}`);
}

/** Session-duration + approval-wait aggregates (analytics uplift). */
export function fetchDurations(range: AnalyticsRange = {}): Promise<DurationsResp> {
  if (MOCK) return mockApi.durations(range);
  return get(`/api/stats/durations?${rangeQuery(range, {})}`);
}

/** Error events grouped by normalized message key (analytics uplift). */
export function fetchErrorGroups(range: AnalyticsRange = {}): Promise<ErrorsResp> {
  if (MOCK) return mockApi.errorGroups(range);
  return get(`/api/stats/errors?${rangeQuery(range, {})}`);
}

// --- analytics uplift (fusion phase 14) ---------------------------------------

/** Autonomy ratio — tool-calls per human intervention (fusion phase 14). */
export function fetchAutonomy(range: AnalyticsRange = {}): Promise<AutonomyResp> {
  if (MOCK) return mockApi.autonomy(range);
  return get(`/api/stats/autonomy?${rangeQuery(range, {})}`);
}

/** Productivity — commits/LOC/languages/durations + hours-saved ESTIMATE. */
export function fetchProductivity(range: AnalyticsRange = {}): Promise<ProductivityResp> {
  if (MOCK) return mockApi.productivity(range);
  return get(`/api/stats/productivity?${rangeQuery(range, {})}`);
}

/** SDLC funnel snapshot over the board columns (fusion phase 14). */
export function fetchFunnel(range: AnalyticsRange = {}): Promise<FunnelResp> {
  if (MOCK) return mockApi.funnel(range);
  return get(`/api/stats/funnel?${rangeQuery(range, {})}`);
}

/** Per-playbook rollup — empty list pre-Phase-13 (fusion phase 14). */
export function fetchPlaybookStats(range: AnalyticsRange = {}): Promise<PlaybookRollup[]> {
  if (MOCK) return mockApi.playbookStats(range);
  return get(`/api/stats/playbooks?${rangeQuery(range, {})}`);
}

/** Subscription-usage providers: the operator's LIVE Claude quota windows,
 * plus a telemetry-estimate card when SWARMERY_USAGE_LIMITS is set. Unscoped —
 * quota is global. `fresh` bypasses the daemon's 30s cache (the Refresh btn). */
export function fetchUsage(fresh = false): Promise<UsageResp> {
  if (MOCK) return mockApi.usage();
  return get(`/api/usage${fresh ? '?fresh=1' : ''}`);
}

/**
 * POST /api/usage/accounts/{account}/login/start — begin connecting an account
 * swarmery cannot read a credential for. Returns the URL to open in a browser;
 * the PKCE verifier and CSRF state stay in the daemon.
 */
export async function startUsageLogin(account: string): Promise<UsageLoginStart> {
  if (MOCK) throw new Error('connecting an account is not available in mock mode'); // i18n-ignore — mock-only path
  const res = await apiFetch(`/api/usage/accounts/${encodeURIComponent(account)}/login/start`, {
    method: 'POST',
  });
  if (!res.ok) throw new Error(await errBody(res, t`could not start the connection`));
  return (await res.json()) as UsageLoginStart;
}

/**
 * POST /api/usage/accounts/{account}/login/complete — finish the connection with
 * the "code#state" value the callback page shows. The daemon exchanges it, stores
 * the credential, hands it over to the account's config dir, and runs the
 * readiness probe — the response reports all three outcomes (no token material
 * ever crosses back).
 */
export async function completeUsageLogin(account: string, code: string): Promise<UsageLoginComplete> {
  if (MOCK) throw new Error('connecting an account is not available in mock mode'); // i18n-ignore — mock-only path
  const res = await apiFetch(`/api/usage/accounts/${encodeURIComponent(account)}/login/complete`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ code }),
  });
  if (!res.ok) throw new Error(await errBody(res, t`could not complete the connection`));
  return (await res.json()) as UsageLoginComplete;
}

/**
 * POST /api/accounts/{key}/probe — re-run the authoritative CLI-readiness probe
 * for one account. source='pty-login' records that the verdict follows an
 * interactive terminal login, keeping the stored verdict's provenance legible.
 */
export async function probeAccount(key: string, source?: 'pty-login'): Promise<AccountProbeResponse> {
  if (MOCK) throw new Error('probing an account is not available in mock mode'); // i18n-ignore — mock-only path
  const qs = source !== undefined ? `?source=${source}` : '';
  const res = await apiFetch(`/api/accounts/${encodeURIComponent(key)}/probe${qs}`, {
    method: 'POST',
  });
  if (!res.ok) throw new Error(await errBody(res, t`could not re-check the account`));
  return (await res.json()) as AccountProbeResponse;
}

/**
 * DELETE /api/usage/accounts/{account}/login — disconnect an account.
 *
 * Removes the credential swarmery's own store holds for it, and nothing else:
 * the `claude` CLI's credential file and the macOS keychain item are untouched,
 * and nothing is revoked upstream at Anthropic. Idempotent — an account that is
 * already disconnected answers 200 too.
 */
export async function disconnectUsageAccount(account: string): Promise<void> {
  if (MOCK) throw new Error('disconnecting an account is not available in mock mode'); // i18n-ignore — mock-only path
  const res = await apiFetch(`/api/usage/accounts/${encodeURIComponent(account)}/login`, {
    method: 'DELETE',
  });
  if (!res.ok) throw new Error(await errBody(res, t`could not disconnect the account`));
}

// --- retro loop (per-agent scorecards + friction board) -----------------------

/** Per-agent health scorecards + previous-window comparison (retro loop). */
export function fetchRetroAgents(range: AnalyticsRange = {}): Promise<RetroAgentsResp> {
  if (MOCK) return mockApi.retroAgents();
  return get(`/api/retro/agents?${rangeQuery(range, {})}`);
}

/** Friction board: denied tools, top error groups, approval waits (retro loop). */
export function fetchRetroFriction(range: AnalyticsRange = {}): Promise<RetroFrictionResp> {
  if (MOCK) return mockApi.retroFriction();
  return get(`/api/retro/friction?${rangeQuery(range, {})}`);
}

/** Lessons-learned feed parsed from 09-retrospective.md docs (retro phase 2). */
export function fetchRetroLessons(range: AnalyticsRange = {}): Promise<RetroLessonsResp> {
  if (MOCK) return mockApi.retroLessons();
  return get(`/api/retro/lessons?${rangeQuery(range, {})}`);
}

/**
 * The same window folded by lesson identity (agent-memory phase 4): one row per
 * `norm_title` with the tasks that learned it. Same endpoint, same filters —
 * `?group=1` only changes the question, so the two views can never drift apart.
 */
export function fetchRetroLessonGroups(range: AnalyticsRange = {}): Promise<RetroLessonGroupsResp> {
  if (MOCK) return mockApi.retroLessonGroups();
  return get(`/api/retro/lessons?group=1&${rangeQuery(range, {})}`);
}

/** Estimation accuracy + loop/delegation counts per task (retro phase 2). */
export function fetchRetroTasks(range: AnalyticsRange = {}): Promise<RetroTasksResp> {
  if (MOCK) return mockApi.retroTasks();
  return get(`/api/retro/tasks?${rangeQuery(range, {})}`);
}

/**
 * The server's own `{"error": "…"}` sentence, falling back to the status code.
 * The UI shows this text verbatim: an operator who is told "409"
 * learns nothing, and one who is told "accept it first" knows what to press.
 */
async function errText(res: Response): Promise<string> {
  const data = (await res.json().catch(() => ({}))) as { error?: string };
  return data.error ?? t`request failed: ${{ status: res.status }}`;
}

/**
 * Advisor recommendations (retro phase 3). `status` is a CSV filter or 'all';
 * the server defaults to the actionable set (proposed,accepted,adopted).
 */
export function fetchRecommendations(status?: string): Promise<RecommendationsResp> {
  if (MOCK) return mockApi.retroRecommendations();
  const qs = status !== undefined ? `?status=${encodeURIComponent(status)}` : '';
  return get(`/api/retro/recommendations${qs}`);
}

/**
 * PATCH /api/retro/recommendations/{id} — accept or dismiss one proposal.
 * Illegal transitions come back 422 with an {error} body.
 */
export async function patchRecommendation(
  id: number,
  status: Extract<RecommendationStatus, 'accepted' | 'dismissed'>,
): Promise<Recommendation> {
  if (MOCK) return mockApi.patchRecommendation(id, status);
  const res = await apiFetch(`/api/retro/recommendations/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`patch recommendation failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as Recommendation;
}

/** POST /api/retro/advise — run the advisor rule engine now ("Analyze now"). */
export async function runAdvise(): Promise<AdviseStats> {
  if (MOCK) return mockApi.advise();
  const res = await apiFetch('/api/retro/advise', { method: 'POST' });
  if (!res.ok) throw new Error(t`advise failed: ${{ status: res.status }}`);
  return (await res.json()) as AdviseStats;
}

// --- fusion phase 12 — project-scoped insights + memory ----------------------

/**
 * GET /api/retro/recommendations?projectId= — the advisor recs attributable to
 * one project (post-filtered on evidence session). `project` is a slug or id.
 */
export function fetchProjectRecommendations(
  project: string | number,
  status?: string,
): Promise<RecommendationsResp> {
  if (MOCK) return mockApi.projectRecommendations(project);
  const qs = new URLSearchParams({ projectId: String(project) });
  if (status !== undefined) qs.set('status', status);
  return get(`/api/retro/recommendations?${qs.toString()}`);
}

/**
 * POST /api/retro/advise?projectId= — run the advisor now for the project's
 * Insights card. The engine still runs fleet-wide (cross-project rates); the
 * projectId is accepted for API symmetry and the READ side does the narrowing.
 */
export async function runProjectAdvise(project: string | number): Promise<AdviseStats> {
  if (MOCK) return mockApi.advise();
  const qs = new URLSearchParams({ projectId: String(project) });
  const res = await apiFetch(`/api/retro/advise?${qs.toString()}`, { method: 'POST' });
  if (!res.ok) throw new Error(t`advise failed: ${{ status: res.status }}`);
  return (await res.json()) as AdviseStats;
}

/** GET /api/projects/{id}/memory — the project's memory files across 3 roots. */
export function fetchMemoryList(project: string | number): Promise<MemoryListResp> {
  if (MOCK) return mockApi.memoryList(project);
  return get(`/api/projects/${encodeURIComponent(String(project))}/memory`);
}

/** GET /api/projects/{id}/memory/file?path= — one memory file's content+hash. */
export function fetchMemoryFile(
  project: string | number,
  path: string,
): Promise<MemoryFileContent> {
  if (MOCK) return mockApi.memoryFile(project, path);
  const qs = new URLSearchParams({ path });
  return get(`/api/projects/${encodeURIComponent(String(project))}/memory/file?${qs.toString()}`);
}

/**
 * PUT /api/projects/{id}/memory/file?path= — versioned write. A 409 (base_hash
 * drifted from disk) throws with the disk-side message so the editor can prompt
 * a reload; 403 means the readonly kill-switch is on.
 */
export async function putMemoryFile(
  project: string | number,
  path: string,
  content: string,
  baseHash: string,
): Promise<MemoryFileContent> {
  if (MOCK) return mockApi.putMemoryFile(project, path, content);
  const qs = new URLSearchParams({ path });
  const res = await apiFetch(
    `/api/projects/${encodeURIComponent(String(project))}/memory/file?${qs.toString()}`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ content, base_hash: baseHash }),
    },
  );
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`save failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as MemoryFileContent;
}

/**
 * POST /api/memory/consolidate?path=<auto-memory dir>&dry_run= — plan, or
 * perform, the consolidation of the always-loaded auto-memory index.
 *
 * `dryRun` defaults to true on BOTH sides: the caller has to ask for the write,
 * and the daemon treats anything but an explicit `dry_run=0` as a plan.
 */
export async function consolidateMemory(
  dir: string,
  dryRun = true,
): Promise<MemoryConsolidateResp> {
  if (MOCK) return mockApi.consolidateMemory(dir, dryRun);
  const qs = new URLSearchParams({ path: dir, dry_run: dryRun ? '1' : '0' });
  const res = await apiFetch(`/api/memory/consolidate?${qs.toString()}`, { method: 'POST' });
  const data = (await res.json().catch(() => ({}))) as Partial<MemoryConsolidateResp>;
  if (!res.ok) {
    const error = data.error ?? t`consolidate failed: ${{ status: res.status }}`;
    // A failed APPLY is answered with the plan and the partial result — the
    // backup id and the files already moved are the operator's only recovery
    // handles — so that body is handed back with its error set, not thrown
    // away. Anything without a plan (a 400 fence refusal, a 403) is an error.
    if (data.plan !== undefined) {
      return { ...data, plan: data.plan, dryRun: data.dryRun ?? !dryRun, error };
    }
    throw new Error(error);
  }
  return data as MemoryConsolidateResp;
}

/**
 * GET /api/projects/{id}/memory/lint — the stale-fact report for the project's
 * auto-memory: lines that still call a PR open after history says it merged.
 * A project with no memory directory answers an empty report, not an error.
 */
export function fetchMemoryLint(project: string | number): Promise<MemoryLintReport> {
  if (MOCK) return mockApi.memoryLint(project);
  return get(`/api/projects/${encodeURIComponent(String(project))}/memory/lint`);
}

/** Extracts an {error} message from a failed response body, else a default. */
async function errBody(res: Response, fallback: string): Promise<string> {
  const data = (await res.json().catch(() => ({}))) as { error?: string };
  return data.error ?? `${fallback}: ${String(res.status)}`;
}

/** The `?lang=` the docs endpoints serve the active UI language in: the
 * Ukrainian twin of a doc when the interface is Ukrainian, English otherwise.
 * The daemon falls back to English per doc and says so in `lang`. */
function docsLang(): DocLang {
  return currentLocale() === 'uk-UA' ? 'uk' : 'en';
}

export function fetchDocs(): Promise<DocMeta[]> {
  if (MOCK) return mockApi.docs();
  return get(`/api/docs?lang=${docsLang()}`);
}

export function fetchDoc(slug: string): Promise<DocDetail> {
  if (MOCK) return mockApi.doc(slug);
  return get(`/api/docs/${encodeURIComponent(slug)}?lang=${docsLang()}`);
}

// --- phase 3.5: workspaces ----------------------------------------------------

/** Recently active workspace tasks (default window: 14 days). */
export function fetchTasks(days = 14): Promise<TasksResponse> {
  if (MOCK) return mockApi.tasks();
  return get(`/api/tasks?days=${String(days)}`);
}

/** One workspace task: card metadata + linked sessions + Σ cost. */
export function fetchTask(id: number | string): Promise<TaskDetail> {
  if (MOCK) return mockApi.task(id);
  return get(`/api/tasks/${encodeURIComponent(id)}`);
}

/**
 * The canonical externalId of the task `ref` names — its id now, or one it had
 * before `swarmery migrate-plans` moved the plan (the daemon resolves the old
 * id through task_aliases). null when no task answers to it.
 */
export async function resolvePlanAlias(ref: string): Promise<string | null> {
  try {
    const task: unknown = await fetchTask(ref);
    const id = (task as { externalId?: unknown } | null)?.externalId;
    return typeof id === 'string' && id !== '' ? id : null;
  } catch {
    return null;
  }
}

// --- fusion phase 1/3: task board + dispatcher (frozen contract in api/types) ---

/**
 * GET /api/board/tasks?projectId=&boardColumn= — dispatchable board rows
 * (source='queue'), newest first. Both filters optional; the board scopes by
 * projectId, the Archived column lazy-loads with boardColumn='archived'.
 */
export function fetchBoardTasks(projectId?: number, boardColumn?: BoardColumn): Promise<BoardTask[]> {
  if (MOCK) return mockApi.boardTasks(projectId, boardColumn);
  const qs = new URLSearchParams();
  if (projectId !== undefined) qs.set('projectId', String(projectId));
  if (boardColumn !== undefined) qs.set('boardColumn', boardColumn);
  const q = qs.toString();
  return get(`/api/board/tasks${q === '' ? '' : `?${q}`}`);
}

/** Body of POST /api/board/tasks (matches createBoardTask in tasks_board.go). */
export interface CreateBoardTaskInput {
  projectId: number;
  title: string;
  prompt: string;
  priority?: string;
  model?: string;
  /** Selected execution recipe name (fusion phase 13); omit/empty = default. */
  playbook?: string;
  /** Registry agent name to dispatch as; omit/empty = a plain run. */
  agent?: string;
  fileScope?: string[];
  /** Free-form card marks (0049), e.g. "jira-ticket"; server lowercases/trims/dedupes. */
  labels?: string[];
  dependencies?: string[];
  boardColumn?: BoardColumn;
}

/**
 * POST /api/board/tasks → 201 BoardTask (sent by the board's create modal).
 * A title-only intake sends prompt=title.
 */
export async function createBoardTask(input: CreateBoardTaskInput): Promise<BoardTask> {
  if (MOCK) return mockApi.createBoardTask(input);
  const res = await apiFetch('/api/board/tasks', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`create task failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as BoardTask;
}

/**
 * User-editable subset of a board task (the fields patchBoardTask accepts —
 * boardColumn/title/prompt/priority/model/fileScope/dependencies/paused/
 * userPaused). Dispatcher-owned fields are NOT settable here.
 */
export interface PatchBoardTaskInput {
  boardColumn?: BoardColumn;
  title?: string;
  prompt?: string;
  priority?: string;
  model?: string | null;
  /** Selected recipe name; "" clears the selection back to the default. */
  playbook?: string | null;
  /** Registry agent name; "" clears the selection back to a plain run. */
  agent?: string | null;
  fileScope?: string[];
  dependencies?: string[];
  paused?: boolean;
  userPaused?: boolean;
}

/** PATCH /api/board/tasks/{id} → updated BoardTask (id = numeric row id). */
export async function patchBoardTask(id: number, patch: PatchBoardTaskInput): Promise<BoardTask> {
  if (MOCK) return mockApi.patchBoardTask(id, patch);
  const res = await apiFetch(`/api/board/tasks/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(patch),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`patch task failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as BoardTask;
}

/**
 * DELETE /api/board/tasks/{id} → 204. Permanent removal of a task that stopped
 * being relevant (Archive only parks it). A RUNNING task is refused with 409 —
 * the thrown message is the server's explanation, shown as-is in the UI.
 */
export async function deleteBoardTask(id: number): Promise<void> {
  if (MOCK) return mockApi.deleteBoardTask(id);
  const res = await apiFetch(`/api/board/tasks/${String(id)}`, { method: 'DELETE' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`delete task failed: ${{ status: res.status }}`);
  }
}

// --- board redesign phase 3: the review loop ---------------------------------

/**
 * Unwraps a review-action failure into an Error carrying the SERVER's sentence.
 *
 * The three exits answer with three different 4xx shapes — 409 {error, code},
 * 422 {error, hint, detail}, plain {error} — and every one of them is written to
 * be read by a human ("the branch is pushed, but `gh` is not on PATH… run this").
 * Flattening them to "request failed: 422" in the client would throw away the
 * only part of the response that tells the user what to do next.
 */
async function reviewActionError(res: Response, fallback: string): Promise<Error> {
  const body = (await res.json().catch(() => ({}))) as {
    error?: string;
    hint?: string;
    detail?: string;
  };
  const parts = [body.error ?? `${fallback}: ${String(res.status)}`];
  if (body.hint !== undefined && body.hint !== '') parts.push(body.hint);
  if (body.detail !== undefined && body.detail !== '') parts.push(body.detail);
  return new Error(parts.join('\n\n'));
}

/**
 * GET /api/board/tasks/{id}/diff — the commits, file stats and unified patch of
 * a card's run branch. 409 when the card was never dispatched or has no pinned
 * base; 404 when the branch was deleted out of band.
 */
export async function getBoardTaskDiff(id: number): Promise<TaskDiff> {
  const res = await apiFetch(`/api/board/tasks/${String(id)}/diff`);
  if (!res.ok) throw await reviewActionError(res, t`diff failed`);
  return (await res.json()) as TaskDiff;
}

/**
 * POST /api/tasks/{id}/verify → 202. Re-grade a card. NOT a board route: the
 * manual verify trigger predates the review loop and already carries the right
 * preflight (404 unknown / 422 no worktree / 409 already running / 503 verifier
 * not attached), so the review UI calls it rather than a board-scoped twin.
 *
 * 202 means "started" — the verdict lands later on a task_updated frame.
 */
export async function verifyBoardTask(id: number): Promise<void> {
  const res = await apiFetch(`/api/tasks/${String(id)}/verify`, { method: 'POST' });
  if (!res.ok) throw await reviewActionError(res, t`verify failed`);
}

/**
 * POST /api/board/tasks/{id}/rerun — append the reviewer's feedback to the
 * card's prompt and send it back to todo. 409 outside in_review/done.
 */
export async function rerunBoardTask(id: number, feedback: string): Promise<BoardTask> {
  const res = await apiFetch(`/api/board/tasks/${String(id)}/rerun`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ feedback }),
  });
  if (!res.ok) throw await reviewActionError(res, t`rerun failed`);
  return (await res.json()) as BoardTask;
}

/**
 * POST /api/board/tasks/{id}/discard — reclaim the worktree, delete the run
 * branch AND its commits, archive the card. Idempotent: a branch already gone
 * still succeeds with `deleted: false`. 409 while the card is running.
 */
export async function discardBoardTask(id: number): Promise<DiscardTaskResponse> {
  const res = await apiFetch(`/api/board/tasks/${String(id)}/discard`, { method: 'POST' });
  if (!res.ok) throw await reviewActionError(res, t`discard failed`);
  return (await res.json()) as DiscardTaskResponse;
}

/**
 * POST /api/board/tasks/{id}/land — push the run branch, open a PR for it, and
 * move the card to done. 422 (with a `hint` naming the exact manual commands)
 * when the repo has no origin or `gh` is not installed.
 */
export async function landBoardTask(id: number, draft = false): Promise<LandTaskResponse> {
  const res = await apiFetch(`/api/board/tasks/${String(id)}/land`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ draft }),
  });
  if (!res.ok) throw await reviewActionError(res, t`land failed`);
  return (await res.json()) as LandTaskResponse;
}

/** Why a card closes with no change: the three reasons the server accepts. */
export type CloseNoChangeReason = 'already_fixed' | 'not_a_defect' | 'duplicate';

export interface CloseNoChangeInput {
  reason: CloseNoChangeReason;
  /** What shows no change is needed. Required — the server answers 400 when blank. */
  evidence: string;
}

/**
 * POST /api/board/tasks/{id}/close-no-change — close a card that needs no work
 * (already fixed, not a defect, a duplicate) and move it to done. 400 for blank
 * evidence or an unknown reason, 409 while the card is running, 404 when the id
 * is not a board card.
 */
export async function closeBoardTaskNoChange(id: number, input: CloseNoChangeInput): Promise<BoardTask> {
  const res = await apiFetch(`/api/board/tasks/${String(id)}/close-no-change`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ reason: input.reason, evidence: input.evidence }),
  });
  if (!res.ok) throw await reviewActionError(res, t`close failed`);
  return (await res.json()) as BoardTask;
}

// --- phase landing (Phase 5): review, land, project VCS ----------------------

/**
 * A refused phase review/land, with the server's structured fields kept apart
 * instead of flattened into one sentence: the Review tab maps a 409 `code` to
 * its own inline sentence and renders a 422's `error` + `hint` (the exact manual
 * commands) in a <pre>, exactly as the board card's Land does.
 *
 * `message` is the server's `error` sentence (or a status fallback). `code` is
 * undefined only for a body the daemon did not shape (a 400, a 5xx).
 */
export class LandError extends Error {
  readonly status: number;
  readonly code: PhaseLandErrorCode | undefined;
  /** 422: the manual commands that finish the job by hand; '' otherwise. */
  readonly hint: string;
  /** 422: the tool's own output, already redacted server-side; '' otherwise. */
  readonly detail: string;
  /** 409 `push-to-base-refused`: the run branch and the base it equals. */
  readonly branch: string | undefined;
  readonly base: string | undefined;
  /** 409 `run-branch-gone`: the phase was settled as merged (the body carried
   *  its new `landing`). */
  readonly settled: boolean;
  /** 409 `lent-files-in-diff`: the files the branch should not carry. */
  readonly paths: readonly string[];

  constructor(
    status: number,
    body: {
      error?: string;
      code?: PhaseLandErrorCode;
      hint?: string;
      detail?: string;
      branch?: string;
      base?: string;
      landing?: unknown;
      paths?: string[];
    },
    fallback: string,
  ) {
    super(body.error ?? `${fallback}: ${String(status)}`);
    this.name = 'LandError';
    this.status = status;
    this.code = body.code;
    this.hint = body.hint ?? '';
    this.detail = body.detail ?? '';
    this.branch = body.branch;
    this.base = body.base;
    this.settled = body.landing !== undefined && body.landing !== null;
    this.paths = body.paths ?? [];
  }
}

async function landError(res: Response, fallback: string): Promise<LandError> {
  const body = (await res.json().catch(() => ({}))) as ConstructorParameters<typeof LandError>[1];
  return new LandError(res.status, body, fallback);
}

/**
 * GET /api/epics/{taskId}/phases/{phaseId}/review — the run branch's commits,
 * files and patch, the verify verdict, the landing lifecycle and the provider
 * vocabulary. Throws LandError: 404 unknown phase, 409 `no-run-branch`.
 */
export async function getPhaseReview(taskId: number, phaseId: number): Promise<PhaseReview> {
  if (MOCK) return mockApi.phaseReview(taskId, phaseId);
  const res = await apiFetch(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/review`);
  if (!res.ok) throw await landError(res, t`review failed`);
  return (await res.json()) as PhaseReview;
}

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/land — push the run branch
 * (`push`), push and open a change request (`pr`, optionally draft), or send
 * the phase back to its agent (`return`, a later phase's endpoint). Throws
 * LandError: 409 (`phase-running`, `no-run-branch`, `push-to-base-refused`,
 * `fork-workflow-unsupported`) and 422 with a manual-command `hint`.
 */
export async function landPhase(taskId: number, phaseId: number, body: PhaseLandRequest): Promise<PhaseLandResponse> {
  if (MOCK) return mockApi.landPhase(taskId, phaseId, body);
  const res = await apiFetch(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/land`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw await landError(res, t`land failed`);
  return (await res.json()) as PhaseLandResponse;
}

/**
 * POST /api/epics/{taskId}/orphan-branch/land?branch= — push an orphan
 * swarm/phase-<id> branch (its id matches no phase row) and open a change
 * request for it: the keep-the-work twin of deleteOrphanBranch, behind the same
 * server-side gate. Throws LandError: 409 (`branch-refused`, `branch-live-phase`,
 * `no-project-path`, `push-to-base-refused`, `fork-workflow-unsupported`) and 422
 * with a manual-command `hint`.
 */
export async function landOrphanBranch(
  taskId: number,
  branch: string,
  body: { draft?: boolean } = {},
): Promise<OrphanLandResponse> {
  if (MOCK) return mockApi.landOrphanBranch(taskId, branch);
  const res = await apiFetch(
    `/api/epics/${String(taskId)}/orphan-branch/land?branch=${encodeURIComponent(branch)}`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    },
  );
  if (!res.ok) throw await landError(res, t`land failed`);
  return (await res.json()) as OrphanLandResponse;
}

/**
 * GET /api/projects/{id}/vcs — the project's code host, its vocabulary
 * (`terms`) and whether the daemon is signed in to it. Cached 60s server-side,
 * so callers may fetch it on every page open. `fresh` bypasses that cache (the
 * banner's "Re-check" right after a terminal sign-in).
 */
export function getProjectVcs(projectId: number, fresh = false): Promise<VcsInfo> {
  if (MOCK) return mockApi.projectVcs(projectId);
  return get(`/api/projects/${String(projectId)}/vcs${fresh ? '?fresh=1' : ''}`);
}

/**
 * PUT /api/projects/{id}/vcs/provider — the operator's one-time answer for an
 * origin whose host the daemon could not classify (`VcsInfo.askProvider`).
 * Stored in the project's .claude/settings.local.json; the daemon drops its
 * cached vcs answer, so the next getProjectVcs reflects it. 204 on success.
 */
export async function putProjectVcsProvider(projectId: number, provider: VcsProviderAnswer): Promise<void> {
  if (MOCK) return;
  const res = await apiFetch(`/api/projects/${String(projectId)}/vcs/provider`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ provider }),
  });
  if (!res.ok) throw new Error(await errText(res));
}

/**
 * Body of POST /api/board/tasks/bulk-archive — the inbox amnesty. The server
 * applies the same eligibility predicate as the TTL sweeper (captured origin,
 * still in Triage, no worktree), so this body only ever NARROWS it.
 */
export interface BulkArchiveInput {
  /** Omit to sweep every project. */
  projectId?: number;
  /**
   * Only 'triage' is accepted. It tells the server nothing it could not assume —
   * that is the point: naming the column means a column added later can never be
   * swept by a client written before it existed.
   */
  column: 'triage';
  /** RFC3339 cutoff — cards idle since before this instant are eligible. */
  before: string;
  /** Count the matches without writing anything (drives the confirm step). */
  dryRun?: boolean;
}

/** Response of the amnesty: `archived` is 0 on a dry run, `matched` otherwise. */
export interface BulkArchiveResult {
  matched: number;
  archived: number;
}

/**
 * POST /api/board/tasks/bulk-archive → {matched, archived}. Call it once with
 * `dryRun: true` to show the blast radius, then again with the SAME body minus
 * the flag to commit — a bulk archive has no undo, so the count the user
 * approved and the write that follows must come from one predicate.
 *
 * Emits no WS frames by design: the caller reloads its own board off this
 * response, other tabs converge on the next reconcile tick.
 */
export async function bulkArchiveBoardTasks(input: BulkArchiveInput): Promise<BulkArchiveResult> {
  if (MOCK) return { matched: 0, archived: 0 }; // no-op in mock mode
  const res = await apiFetch('/api/board/tasks/bulk-archive', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`bulk archive failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as BulkArchiveResult;
}

/** GET /api/dispatch — dispatcher status snapshot (503 when not attached). */
export function fetchDispatchStatus(): Promise<DispatchStatus> {
  if (MOCK) return mockApi.dispatch();
  return get('/api/dispatch');
}

// --- fusion phase 13: playbooks (selectable workflows) ------------------------

/**
 * GET /api/playbooks?projectId= — the playbooks visible to a project (built-ins
 * overlaid by the project's own .claude/playbooks files), sorted by name. Omit
 * projectId for built-ins only.
 */
export function fetchPlaybooks(projectId?: number): Promise<Playbook[]> {
  if (MOCK) return mockApi.playbooks(projectId);
  const qs = projectId !== undefined ? `?projectId=${String(projectId)}` : '';
  return get(`/api/playbooks${qs}`);
}

/**
 * POST /api/projects/{id}/playbooks/{name}/duplicate — copy a built-in's
 * markdown into the project so its prompts become editable. Non-2xx (404 unknown
 * built-in/project, 409 the project file already exists, 503 not attached)
 * throws the server's {error} text for inline display.
 */
export async function duplicatePlaybook(
  projectId: number,
  name: string,
): Promise<DuplicatePlaybookResponse> {
  if (MOCK) return mockApi.duplicatePlaybook(projectId, name);
  const res = await apiFetch(
    `/api/projects/${String(projectId)}/playbooks/${encodeURIComponent(name)}/duplicate`,
    { method: 'POST' },
  );
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`duplicate playbook failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as DuplicatePlaybookResponse;
}

// --- fusion phase 8: planning mode --------------------------------------------

/** GET /api/projects/{id}/planning — the planner status for a project. */
export function fetchPlanning(projectId: number): Promise<PlanningStatus> {
  if (MOCK) return mockApi.planning(projectId);
  return get(`/api/projects/${String(projectId)}/planning`);
}

/**
 * POST /api/projects/{id}/planning {idea} — spawn a headless planner run.
 * Returns 202 with the pre-generated session uuid. Non-2xx (400 empty idea,
 * 404 unknown project, 409 a run is already active, 503 not attached) throws the
 * server's {error} text for inline display.
 */
/** model is a planning short name (`opus` | `sonnet` | `fable`) or full ID;
 * omit it for the planner default. 400 on an unknown model.
 *
 * effort is a CLI rung (`low` | `medium` | `high` | `xhigh` | `max`); omit it
 * for the planner's ladder. 400 on an unknown rung.
 *
 * Both are omitted from the BODY when undefined or empty, never sent as a
 * placeholder word. That is load-bearing for effort in a way it is not for
 * model: the daemon folds `"default"` (and `"off"`, and `"none"`) to "send no
 * --effort", and a spawn with no --effort runs at the CLI's xhigh — the
 * deepest, most expensive setting. So the picker's `default` option must reach
 * here as `undefined` and drop the key, letting the daemon's own ladder decide. */
export async function startPlanning(
  projectId: number,
  idea: string,
  model?: string,
  effort?: string,
): Promise<PlanningStart> {
  if (MOCK) return mockApi.startPlanning(projectId, idea, model, effort);
  const body: { idea: string; model?: string; effort?: string } = { idea };
  if (model !== undefined && model !== '') body.model = model;
  if (effort !== undefined && effort !== '') body.effort = effort;
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`start planning failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as PlanningStart;
}

/** POST /api/projects/{id}/planning/cancel — abort the in-flight planner run. */
export async function cancelPlanning(projectId: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning/cancel`, { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`cancel planning failed: ${{ status: res.status }}`);
  }
}

/**
 * POST /api/projects/{id}/planning/answer — consume the current wizard
 * question. Structured mode sends the question id + selected option ids
 * (otherText fills the "Other" option); raw-fallback mode sends questionId ""
 * with empty selectedOptionIds and the whole free-text reply as otherText.
 * Non-2xx (400 empty selection, 404 no wizard, 409 not awaiting / wrong
 * question / resume in flight) throws the server's {error} text.
 */
export async function answerPlanning(
  projectId: number,
  body: { questionId: string; selectedOptionIds: string[]; otherText?: string },
): Promise<{ status: string }> {
  if (MOCK) return mockApi.answerPlanning(projectId, body);
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning/answer`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`answer planning failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as { status: string };
}

/**
 * POST /api/projects/{id}/planning/refine {instructions} — free-form
 * course-correction: the plan updates and the next questions follow the
 * operator's direction. Same error matrix as answer.
 */
export async function refinePlanning(
  projectId: number,
  instructions: string,
): Promise<{ status: string }> {
  if (MOCK) return mockApi.refinePlanning(projectId, instructions);
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning/refine`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ instructions }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`refine planning failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as { status: string };
}

/**
 * POST /api/projects/{id}/planning/proceed — end the interview and trigger
 * plan writing (PHASE B). 404/409 as answer.
 */
export async function proceedPlanning(projectId: number): Promise<{ status: string }> {
  if (MOCK) return mockApi.proceedPlanning(projectId);
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning/proceed`, {
    method: 'POST',
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`proceed planning failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as { status: string };
}

/** POST a staged-wizard verb (approve / return); 409 when the wizard is not
 * waiting for review — the caller refetches the status. */
async function postPlanningStage(projectId: number, verb: 'approve' | 'return', body?: unknown): Promise<{ status: string }> {
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning/stage/${verb}`, {
    method: 'POST',
    ...(body !== undefined ? { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) } : {}),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`stage ${verb} failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as { status: string };
}

/**
 * POST /api/projects/{id}/planning/stage/approve — accept the stage under
 * review: 202 {status:"proceeding"} when the next stage starts, 200
 * {status:"done"} after the last one.
 */
export function approvePlanningStage(projectId: number, opts?: { openPr?: boolean }): Promise<{ status: string }> {
  if (MOCK) return Promise.resolve({ status: 'proceeding' });
  return postPlanningStage(projectId, 'approve', opts?.openPr === undefined ? undefined : { openPr: opts.openPr });
}

/** POST /api/projects/{id}/planning/stage/return {remark, critiquePoints?} —
 * run the same stage again around the operator's remark and the chosen points
 * of the plan critique (the daemon appends them to the remark). 202
 * {status:"proceeding"}. */
export function returnPlanningStage(
  projectId: number,
  remark: string,
  critiquePoints: readonly number[] = [],
): Promise<{ status: string }> {
  if (MOCK) return Promise.resolve({ status: 'proceeding' });
  const body: PlanningStageReturnBody = { remark };
  if (critiquePoints.length > 0) body.critiquePoints = [...critiquePoints];
  return postPlanningStage(projectId, 'return', body);
}

/**
 * GET /api/projects/{id}/planning/critique — the newest plan critique of the
 * project's wizard (null when none). Resolves `undefined` when the daemon has
 * no critic: a 404 from an older daemon, or a 503 when it is not attached.
 */
export async function fetchPlanningCritique(projectId: number): Promise<PlanCritique | null | undefined> {
  if (MOCK) return mockApi.planningCritique(projectId);
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning/critique`);
  if (res.status === 404 || res.status === 503) return undefined;
  if (!res.ok) throw new Error(t`critique read failed: ${{ status: res.status }}`);
  const data = (await res.json()) as { critique?: PlanCritique | null };
  return data.critique ?? null;
}

/** POST /api/projects/{id}/planning/critique — start a new critic ("run
 * again"); 202 {critique}. 409 while one runs or outside the plan stop. */
export async function runPlanningCritique(projectId: number): Promise<PlanCritique> {
  if (MOCK) return mockApi.runPlanningCritique(projectId);
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning/critique`, { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`critique run failed: ${{ status: res.status }}`);
  }
  return ((await res.json()) as { critique: PlanCritique }).critique;
}

/** GET /api/projects/{id}/planning/files — the files of the plan dir the
 * project's wizard session is writing. */
export function fetchPlanningFiles(projectId: number): Promise<PlanFilesList> {
  if (MOCK) return mockApi.planningFiles(projectId);
  return get(`/api/projects/${String(projectId)}/planning/files`);
}

/** GET /api/projects/{id}/planning/doc?path= — one file of that plan dir. */
export function fetchPlanningDoc(projectId: number, path: string): Promise<PlanDoc> {
  if (MOCK) return mockApi.planningDoc(projectId, path);
  return get(`/api/projects/${String(projectId)}/planning/doc?path=${encodeURIComponent(path)}`);
}

/** PUT /api/projects/{id}/planning/doc?path= {content} — the operator's hand
 * fix of one .md file at a review stop; 409 outside awaiting_review. */
export async function savePlanningDoc(projectId: number, path: string, content: string): Promise<void> {
  if (MOCK) return;
  const res = await apiFetch(`/api/projects/${String(projectId)}/planning/doc?path=${encodeURIComponent(path)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`save doc failed: ${{ status: res.status }}`);
  }
}

/** PATCH /api/planning/sessions/{id}/turns/{seq}/cost — flip one interview
 *  question's cost-to-change. Returns the updated question. */
export async function setPlanningTurnCost(
  planningSessionId: number,
  seq: number,
  cost: PlanningCost,
  reason?: string,
): Promise<PlanningQuestion> {
  if (MOCK) return mockApi.setPlanningTurnCost(planningSessionId, seq, cost);
  const res = await apiFetch(
    `/api/planning/sessions/${String(planningSessionId)}/turns/${String(seq)}/cost`,
    {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(reason !== undefined ? { cost, reason } : { cost }),
    },
  );
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`changing the cost failed: ${{ status: res.status }}`);
  }
  return ((await res.json()) as { question: PlanningQuestion }).question;
}

// --- plan revisions (plan-revision phase 4) -----------------------------------

/** startRevision 409: when a staged revision is already open, the server names
 * it so the UI can offer "review it" instead of a dead end. */
export interface RevisionStartError extends Error {
  revisionId?: number;
}

/** applyRevision 409: every file whose live content drifted since staging. */
export interface RevisionApplyError extends Error {
  conflicts?: RevisionConflict[];
}

/**
 * POST /api/epics/{taskId}/revisions {reason, phaseId?} → 202 {sessionUuid} — a
 * revise wizard against the task's existing plan. Non-2xx (400 empty reason,
 * 404 unknown task, 409 plan busy / revision open / planner active, 503 not
 * attached) throws the server's {error}; the revision-open 409 carries the open
 * revision's id on the thrown error (RevisionStartError).
 */
export async function startRevision(
  taskId: number,
  reason: string,
  phaseId?: number,
): Promise<PlanningStart> {
  if (MOCK) return mockApi.startRevision(taskId, reason, phaseId);
  const res = await apiFetch(`/api/epics/${String(taskId)}/revisions`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ reason, ...(phaseId !== undefined ? { phaseId } : {}) }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string; revisionId?: number };
    const err: RevisionStartError = new Error(
      data.error ?? t`start revision failed: ${{ status: res.status }}`,
    );
    if (typeof data.revisionId === 'number') err.revisionId = data.revisionId;
    throw err;
  }
  return (await res.json()) as PlanningStart;
}

/** GET /api/epics/{taskId}/revisions — every revision of the task's plan,
 * newest first (file actions only, no diffs). */
export async function fetchRevisions(taskId: number): Promise<PlanRevision[]> {
  if (MOCK) return mockApi.revisions(taskId);
  const data = await get<{ revisions: PlanRevision[] }>(
    `/api/epics/${String(taskId)}/revisions`,
  );
  return data.revisions;
}

/** GET /api/epics/{taskId}/terminal-sessions — the sessions with this plan open
 * in a terminal, newest first. A 404 (the plan is gone) reads as "none", not an
 * error: the badge simply does not render. */
export async function fetchTerminalSessions(taskId: number): Promise<TerminalSession[]> {
  if (MOCK) return [];
  const path = `/api/epics/${String(taskId)}/terminal-sessions`;
  const res = await apiFetch(path);
  if (res.status === 404) return [];
  if (!res.ok) throw new Error(`GET ${path}: ${String(res.status)}`);
  const data: unknown = await res.json();
  return Array.isArray(data) ? (data as TerminalSession[]) : [];
}

/** GET /api/revisions/{id} — one revision with per-file `stale` flags and
 * unified diffs rendered against the LIVE docs at request time. */
export async function fetchRevision(revisionId: number): Promise<PlanRevision> {
  if (MOCK) return mockApi.revision(revisionId);
  const data = await get<{ revision: PlanRevision; files: RevisionFile[] }>(
    `/api/revisions/${String(revisionId)}`,
  );
  return { ...data.revision, files: data.files };
}

/**
 * POST /api/revisions/{id}/apply → 200 {status:"applied", files:N} — the one
 * irreversible step. A 409 (content drifted since staging) throws an error
 * whose MESSAGE names the conflicting docs and whose `conflicts` carries the
 * full rows (RevisionApplyError), so the review view can render them.
 */
export async function applyRevision(
  revisionId: number,
): Promise<{ status: string; files: number }> {
  if (MOCK) return mockApi.applyRevision(revisionId);
  const res = await apiFetch(`/api/revisions/${String(revisionId)}/apply`, { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as {
      error?: string;
      conflicts?: RevisionConflict[];
    };
    const docs = (data.conflicts ?? []).map((c) => c.docPath);
    const err: RevisionApplyError = new Error(
      docs.length > 0
        ? `${data.error ?? t`apply conflicts`}: ${docs.join(', ')}`
        : (data.error ?? t`apply revision failed: ${{ status: res.status }}`),
    );
    if (data.conflicts !== undefined) err.conflicts = data.conflicts;
    throw err;
  }
  return (await res.json()) as { status: string; files: number };
}

/** POST /api/revisions/{id}/reject {note?} → 200 — decline the staged diff; no
 * plan file changes. The note lands on the revision's reason ("Rejected: …"). */
export async function rejectRevision(revisionId: number, note?: string): Promise<void> {
  if (MOCK) return mockApi.rejectRevision(revisionId, note);
  const res = await apiFetch(`/api/revisions/${String(revisionId)}/reject`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(note !== undefined && note.trim() !== '' ? { note } : {}),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`reject revision failed: ${{ status: res.status }}`);
  }
}

/** POST /api/dispatch/pause — global or per-project pause toggle. */
export async function pauseDispatch(
  scope: 'global' | 'project',
  paused: boolean,
  projectId?: number,
): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const body: { scope: string; paused: boolean; projectId?: number } = { scope, paused };
  if (scope === 'project' && projectId !== undefined) body.projectId = projectId;
  const res = await apiFetch('/api/dispatch/pause', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`pause failed: ${{ status: res.status }}`);
  }
}

// --- phase 2 — approvals (docs/hooks-protocol.md; DTO frozen in api/types.ts) ---

/**
 * `resolved` is a meta-filter covering every terminal status — assumed
 * server-side (see web/CONTRACT-REQUESTS.md); the UI only ever asks for
 * `pending` and `resolved`.
 */
export type ApprovalStatusFilter = PermissionRequestStatus | 'resolved';

/**
 * `answer` resolves an AskUserQuestion with per-question answers; `terminal`
 * is the no-decision handoff to the native terminal selector (E12d/E12e —
 * a plain approve would resolve the questions unanswered).
 */
export type ApprovalAction = 'approve' | 'deny' | 'answer' | 'terminal';

/** {action:"answer"} answers: string, or an array of labels for multiSelect. */
export type ApprovalAnswers = Record<string, string | string[]>;

export function fetchApprovals(
  status?: ApprovalStatusFilter,
  project?: string | null,
): Promise<PermissionRequest[]> {
  if (MOCK) return mockApi.approvals(status, project);
  const qs = new URLSearchParams();
  if (status !== undefined) qs.set('status', status);
  if (project !== undefined && project !== null && project !== '') qs.set('project', project);
  const query = qs.toString();
  return get(`/api/approvals${query === '' ? '' : `?${query}`}`);
}

/** GET /api/needs-you[?project=] — every blocker on the operator, oldest first. */
export function getNeedsYou(project?: string | null): Promise<NeedsYouResponse> {
  if (MOCK) return mockApi.needsYou();
  if (project === undefined || project === null || project === '') return get('/api/needs-you');
  return get(`/api/needs-you?${new URLSearchParams({ project }).toString()}`);
}

/**
 * POST /api/worktree-cleanup/{id}/apply — remove the selected worktrees of a
 * `worktree_cleanup` card. The daemon writes a salvage branch before each
 * removal, refuses paths without a proof, and answers an already-decided path
 * without touching it (idempotent).
 */
export async function applyWorktreeCleanup(id: number, paths: string[]): Promise<WorktreeCleanupApplyResult> {
  if (MOCK) return { id, repoRoot: '', paths: paths.map((path) => ({ path, outcome: 'removed' })) };
  const res = await apiFetch(`/api/worktree-cleanup/${String(id)}/apply`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ paths }),
  });
  if (!res.ok) {
    let message = `POST /api/worktree-cleanup/${String(id)}/apply: ${String(res.status)}`;
    try {
      const payload = (await res.json()) as { error?: unknown };
      if (typeof payload.error === 'string' && payload.error !== '') message = payload.error;
    } catch {
      // non-JSON body: keep the status line
    }
    throw new Error(message);
  }
  return (await res.json()) as WorktreeCleanupApplyResult;
}

/**
 * Thrown by resolveApproval on a non-2xx. `status` lets a caller tell the two
 * "nothing was decided" cases apart: 409 — the row raced to a terminal state
 * (terminal dialog, expiry, the boot heal) and a refetch is the whole answer;
 * 410 — the row is still pending but its hook is gone (the daemon restarted
 * under it, or another daemon owns it — docs/hooks-protocol.md amendment 3),
 * so the operator has to answer in the terminal. `message` is the daemon's
 * `{error}` text when it sent one.
 */
export class ApprovalDecisionError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = 'ApprovalDecisionError';
    this.status = status;
  }
}

/**
 * POST /api/approvals/{id} → 200 with the updated PermissionRequest.
 * Non-2xx throws {@link ApprovalDecisionError}: 409 when the row raced to a
 * terminal state via the terminal dialog or expiry, 410 when its hook died
 * with a previous daemon — callers refetch; the WS permission_resolved is the
 * authoritative reconciliation either way.
 */
export async function resolveApproval(
  id: number,
  action: ApprovalAction,
  reason?: string,
  answers?: ApprovalAnswers,
): Promise<PermissionRequest> {
  if (MOCK) return mockApi.resolveApproval(id, action, reason, answers);
  const body: { action: ApprovalAction; reason?: string; answers?: ApprovalAnswers } = { action };
  if (reason !== undefined && reason !== '') body.reason = reason;
  if (answers !== undefined) body.answers = answers;
  const res = await apiFetch(`/api/approvals/${String(id)}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const fallback = `POST /api/approvals/${String(id)}: ${String(res.status)}`;
    let message = fallback;
    try {
      const payload = (await res.json()) as { error?: unknown };
      if (typeof payload.error === 'string' && payload.error !== '') message = payload.error;
    } catch {
      // non-JSON body — keep the status line
    }
    throw new ApprovalDecisionError(res.status, message);
  }
  return (await res.json()) as PermissionRequest;
}

// --- control-plane v2 — auto-approve rules ------------------------------------

export interface ApprovalRuleInput {
  projectId: number | null;
  toolPattern: string;
  note?: string;
}

export function fetchApprovalRules(): Promise<ApprovalRule[]> {
  if (MOCK) return Promise.resolve([]);
  return get('/api/approval-rules');
}

export async function createApprovalRule(input: ApprovalRuleInput): Promise<ApprovalRule> {
  const res = await apiFetch('/api/approval-rules', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`create rule failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as ApprovalRule;
}

export async function toggleApprovalRule(id: number, enabled: boolean): Promise<ApprovalRule> {
  const res = await apiFetch(`/api/approval-rules/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled }),
  });
  if (!res.ok) throw new Error(t`toggle rule failed: ${{ status: res.status }}`);
  return (await res.json()) as ApprovalRule;
}

export async function deleteApprovalRule(id: number): Promise<void> {
  const res = await apiFetch(`/api/approval-rules/${String(id)}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(t`delete rule failed: ${{ status: res.status }}`);
}

// --- fusion phase 11 — permission presets ------------------------------------

/**
 * Thrown by putPermissionPreset on a 428: the change escalates privileges and
 * needs explicit confirmation. Carries the escalation list so the caller can
 * render a confirm dialog, then retry with `confirm: true`.
 */
export class EscalationRequiredError extends Error {
  readonly escalations: string[];
  readonly reason: string;
  constructor(payload: PermissionEscalation) {
    super(payload.error);
    this.name = 'EscalationRequiredError';
    this.escalations = payload.escalations;
    this.reason = payload.reason;
  }
}

export function fetchPermissionPreset(projectId: number | string): Promise<PermissionPresetView> {
  return get(`/api/projects/${String(projectId)}/permission-preset`);
}

/**
 * PUT /api/projects/{id}/permission-preset. On a 428 (privileged change without
 * confirm) throws {@link EscalationRequiredError}; other non-2xx throw a plain
 * Error. Returns the recompiled effective policy view on success.
 */
export async function putPermissionPreset(
  projectId: number | string,
  input: PermissionPresetInput,
): Promise<PermissionPresetView> {
  const res = await apiFetch(`/api/projects/${String(projectId)}/permission-preset`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
  if (res.status === 428) {
    const payload = (await res.json().catch(() => ({
      error: t`confirmation required`,
      reason: '',
      escalations: [],
    }))) as PermissionEscalation;
    throw new EscalationRequiredError(payload);
  }
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`set preset failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as PermissionPresetView;
}

/**
 * POST /api/sessions/{id}/extract-tasks — run one model pass over a session and
 * put the tasks it names on the board as suggested Triage cards (origin='llm').
 *
 * Resolves with the number of cards REALLY inserted, which is what the caller
 * shows: a re-run over an unchanged session is idempotent and legitimately
 * reports 0. Rejects with the server's own detail on 409 (the session cannot
 * produce cards, or a run is already in flight) and 502 (the model answered
 * something unusable) — both are things the operator needs to read, not a
 * silent zero.
 *
 * Slow by nature: the request is held for the whole headless run (bounded
 * server-side at 5 minutes), so callers must show a pending state.
 */
export async function extractSessionTasks(id: number): Promise<number> {
  if (MOCK) return 0; // no-op in mock mode — never spend tokens from a demo
  const res = await apiFetch(`/api/sessions/${String(id)}/extract-tasks`, { method: 'POST' });
  const data = (await res.json().catch(() => ({}))) as { error?: string; inserted?: number };
  if (!res.ok) {
    throw new Error(data.error ?? t`extract failed: ${{ status: res.status }}`);
  }
  return data.inserted ?? 0;
}

/** POST /api/sessions/{id}/kill — send SIGTERM (force=false) or SIGKILL (force=true). */
export async function killSession(id: number, force = false): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/sessions/${String(id)}/kill`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ force }),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({})) as { error?: string };
    throw new Error(data.error ?? t`kill failed: ${{ status: res.status }}`);
  }
}

/** POST /api/sessions/{id}/stop — graceful SIGTERM; the session is recorded
 * as 'completed' (not 'killed'). Works even when no PID is known. */
export async function stopSession(id: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/sessions/${String(id)}/stop`, { method: 'POST' });
  if (!res.ok) {
    const data = await res.json().catch(() => ({})) as { error?: string };
    throw new Error(data.error ?? t`stop failed: ${{ status: res.status }}`);
  }
}

/**
 * POST /api/sessions/{id}/message — resume an idle/completed conversation
 * headlessly (`claude -r <uuid> -p <text>`). Returns 202 immediately; the
 * resulting user + assistant turns arrive on the open detail via the WS bus
 * once the ingest watcher tails the transcript. Non-2xx (409 for a live
 * session or for a session whose working directory is gone — a run's worktree
 * is removed when the run ends — and 503 when the claude binary is missing)
 * throws with the server's error text so the composer can surface it inline.
 */
export async function sendSessionMessage(id: number, text: string): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/sessions/${String(id)}/message`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ text }),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({})) as { error?: string };
    throw new Error(data.error ?? t`send failed: ${{ status: res.status }}`);
  }
}

// --- swarmery link control channel (docs/mods-link-protocol.md "Commands") ---
// Unlike stopSession / sendSessionMessage above (daemon-spawned processes and
// headless resume), these queue a command for the session's OWN link mod,
// which runs it inside the live session: stop → $.turn.abort(), prompt →
// $.prompt.submit(). 409 when no mod polls for the session.

/** Mock command ids, so the mock UI can show a queued state. */
let mockCommandId = 0;

async function linkCommand(path: string, body: unknown): Promise<LinkCommandQueued> {
  if (MOCK) {
    mockCommandId += 1;
    return { commandId: mockCommandId };
  }
  const res = await apiFetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(await errText(res));
  return (await res.json()) as LinkCommandQueued;
}

/** POST /api/sessions/{id}/link/stop — abort the session's running turn. */
export function stopLinkTurn(id: number): Promise<LinkCommandQueued> {
  return linkCommand(`/api/sessions/${String(id)}/link/stop`, {});
}

/**
 * POST /api/sessions/{id}/link/prompt — submit a prompt into the live session.
 * asUser=false (the default) delivers it as the mod's message; true as if the
 * user typed it.
 */
export function sendLinkPrompt(id: number, text: string, asUser: boolean): Promise<LinkCommandQueued> {
  return linkCommand(`/api/sessions/${String(id)}/link/prompt`, { text, asUser });
}

/**
 * POST /api/sessions/{id}/link/enable-control — turn swarmery-link's `control`
 * option on in the user settings of the session's account. Sessions started
 * afterwards take messages from the dashboard; a running one keeps its options.
 */
export async function enableLinkControl(id: number): Promise<LinkControlEnabled> {
  if (MOCK) return { account: 'default', settingsFile: '~/.claude/settings.json', changed: true };
  const res = await apiFetch(`/api/sessions/${String(id)}/link/enable-control`, { method: 'POST' });
  if (!res.ok) throw new Error(await errText(res));
  return (await res.json()) as LinkControlEnabled;
}

/**
 * GET /api/term/sessions?cwdPrefix=<path> — every live dock PTY under a
 * project's path (its own root and its task worktrees alike): the dock's
 * "background terminals" list. requireLocalOrigin (term.go) — the daemon's
 * own origin is enough, no dashboard session subprotocol is needed here.
 */
export async function listDockTermSessions(cwdPrefix: string): Promise<DockTermSession[]> {
  if (MOCK) return [];
  const qs = cwdPrefix === '' ? '' : `?cwdPrefix=${encodeURIComponent(cwdPrefix)}`;
  return get(`/api/term/sessions${qs}`);
}

/**
 * DELETE /api/term/sessions/{id} — closes the PTY outright (SIGHUP, then
 * SIGKILL), attached or detached alike. A 404 (already gone, e.g. a race with
 * the detach-grace reaper) is swallowed: the caller's goal — this id no
 * longer runs — is already true.
 */
export async function deleteDockTermSession(id: string): Promise<void> {
  if (MOCK) return;
  const res = await apiFetch(`/api/term/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
  if (!res.ok && res.status !== 404) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`close terminal failed: ${{ status: res.status }}`);
  }
}

/**
 * GET /api/swarm/messages — the swarm's messages, newest first. projectId 0 /
 * absent is every project.
 */
export async function fetchSwarmMessages(projectId?: number, limit = 100): Promise<SwarmMessage[]> {
  if (MOCK) return mockApi.swarmMessages(projectId);
  const qs = new URLSearchParams({ limit: String(limit) });
  if (projectId !== undefined) qs.set('projectId', String(projectId));
  return get(`/api/swarm/messages?${qs.toString()}`);
}

/** GET /api/swarm/claims — live file claims plus the paths held twice. */
export async function fetchSwarmClaims(projectId?: number): Promise<SwarmClaims> {
  if (MOCK) return mockApi.swarmClaims(projectId);
  const qs = projectId === undefined ? '' : `?projectId=${String(projectId)}`;
  return get(`/api/swarm/claims${qs}`);
}

/**
 * POST /api/sessions/{id}/link/message — {id} is the SENDING session; its mod
 * relays text to `to` (a recipient sessions.id or Claude session uuid).
 */
export async function sendSwarmMessage(
  senderId: number,
  to: number | string,
  text: string,
): Promise<LinkMessageQueued> {
  if (MOCK) {
    mockCommandId += 1;
    return { commandId: mockCommandId, messageId: 1000 + mockCommandId };
  }
  const res = await apiFetch(`/api/sessions/${String(senderId)}/link/message`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ to, text }),
  });
  if (!res.ok) throw new Error(await errText(res));
  return (await res.json()) as LinkMessageQueued;
}

/**
 * POST /api/sessions/link/bulk-prompt — one prompt (as the mod's message) for
 * every selected session with a polling mod; the rest come back skipped.
 */
export async function bulkLinkPrompt(sessionIds: number[], text: string): Promise<LinkBulkPromptResult> {
  if (MOCK) {
    return {
      queued: sessionIds.slice(0, 1).map((id) => ({ id, commandId: 1 })),
      // i18n-ignore: the server's skip reason (protocol), mocked
      skipped: sessionIds.slice(1).map((id) => ({ id, reason: 'session has no link' })),
    };
  }
  const res = await apiFetch('/api/sessions/link/bulk-prompt', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ sessionIds, text }),
  });
  if (!res.ok) throw new Error(await errText(res));
  return (await res.json()) as LinkBulkPromptResult;
}

/**
 * POST /api/sessions/{id}/message/cancel — abort the in-flight headless resume
 * run (kills the child claude process). 409 when nothing is in flight.
 */
export async function cancelSessionMessage(id: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/sessions/${String(id)}/message/cancel`, { method: 'POST' });
  if (!res.ok) {
    const data = await res.json().catch(() => ({})) as { error?: string };
    throw new Error(data.error ?? t`cancel failed: ${{ status: res.status }}`);
  }
}

/**
 * PATCH /api/sessions/{id} — set or clear (null) the manual session outcome.
 */
export async function patchSessionOutcome(
  id: number,
  outcome: SessionOutcome | null,
): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/sessions/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ outcome }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`outcome failed: ${{ status: res.status }}`);
  }
}

/**
 * PATCH /api/sessions/{id} — rename a session. A blank/null title clears the
 * override and reverts to the ingested ai-title.
 */
export async function renameSession(id: number, title: string | null): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/sessions/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`rename failed: ${{ status: res.status }}`);
  }
}

// --- tool dashboards (serena LSP dashboard + graphify viz) ----------------------

/** GET /api/tools — sidebar feed for daemon-managed tool dashboards. */
export function fetchTools(): Promise<ToolsResponse> {
  if (MOCK) return mockApi.tools();
  return get('/api/tools');
}

/**
 * GET /api/projects/{id}/architecture/blast — which modules and flows of the
 * project's architecture map the commits since the default branch touch.
 *
 * Degrades by STATUS, not by an empty body: 404 = no map, 409 = no baseline
 * branch / not a git repo. Callers treat any throw as "no blast strip", never
 * as "this branch touches nothing".
 */
export function fetchArchitectureBlast(id: number): Promise<BlastResponse> {
  return get(`/api/projects/${String(id)}/architecture/blast`);
}

/**
 * GET /api/analytics/exploration — the share of tool calls spent rediscovering
 * the repo, per local day. `project` is the usual slug|name|id scope; omit it
 * for the fleet-wide number. Defaults to the trailing 14 days server-side.
 */
export function fetchExploration(project?: string): Promise<ExplorationResp> {
  const qs = project !== undefined && project !== '' ? `?project=${encodeURIComponent(project)}` : '';
  return get(`/api/analytics/exploration${qs}`);
}

/**
 * POST /api/projects/{id}/serena/start — launch the project's serena dashboard
 * process. Non-2xx (403 fence closed, 404 no lsp-pack, 409 already running,
 * 503 binary missing) throws the server's {error} text for inline display.
 */
export async function serenaStart(id: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/projects/${String(id)}/serena/start`, { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`serena start failed: ${{ status: res.status }}`);
  }
}

/** POST /api/projects/{id}/serena/stop — stop the dashboard process. */
export async function serenaStop(id: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await apiFetch(`/api/projects/${String(id)}/serena/stop`, { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`serena stop failed: ${{ status: res.status }}`);
  }
}

// --- connectors (MCP servers) --------------------------------------------------

/**
 * Thrown when the daemon cannot serve connectors at all (HTTP 503): the reader
 * is not attached, or the `claude` CLI is not findable from the daemon's PATH.
 * Distinct from a plain Error so the UI can degrade to a muted "unavailable"
 * card instead of a red failure — this is a host condition, not a bug.
 */
export class ConnectorsUnavailableError extends Error {
  /** The daemon's actionable remedy, when it sent one. */
  readonly hint: string | null;

  constructor(message: string, hint: string | null) {
    super(message);
    this.name = 'ConnectorsUnavailableError';
    this.hint = hint;
  }
}

/**
 * GET /api/connectors. Deliberately does NOT use the shared `get<T>` helper:
 * that one discards the response body, and the 503 body's `error`/`hint` is the
 * whole point — it is what tells the operator how to fix an unfindable CLI.
 */
export async function fetchConnectors(): Promise<ConnectorsResponse> {
  if (MOCK) return mockApi.connectors();
  const res = await apiFetch('/api/connectors');
  if (res.status === 503) {
    const data = (await res.json().catch(() => ({}))) as { error?: string; hint?: string };
    throw new ConnectorsUnavailableError(data.error ?? t`connectors unavailable`, data.hint ?? null);
  }
  if (!res.ok) {
    throw new Error(`GET /api/connectors: ${String(res.status)}`);
  }
  return (await res.json()) as ConnectorsResponse;
}

/** Add a stdio/http/sse MCP server; the daemon returns the refreshed list. */
export async function addConnector(input: AddConnectorInput): Promise<Connector[]> {
  if (MOCK) return (await mockApi.connectors()).connectors;
  const res = await apiFetch('/api/connectors', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`add connector failed: ${{ status: res.status }}`);
  }
  const body = (await res.json()) as ConnectorsResponse;
  return body.connectors;
}

/** Remove a server by name (optionally scoped); returns the refreshed list. */
export async function removeConnector(name: string, scope?: string): Promise<Connector[]> {
  if (MOCK) return (await mockApi.connectors()).connectors;
  const qs = scope !== undefined && scope !== '' ? `?scope=${encodeURIComponent(scope)}` : '';
  const res = await apiFetch(`/api/connectors/${encodeURIComponent(name)}${qs}`, { method: 'DELETE' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`remove connector failed: ${{ status: res.status }}`);
  }
  const body = (await res.json()) as ConnectorsResponse;
  return body.connectors;
}

// --- accounts (multi-account, phase 7) ---------------------------------------

export function fetchAccounts(): Promise<AccountsResponse> {
  if (MOCK) return mockApi.accounts();
  return get('/api/accounts');
}

export async function createAccount(key: string): Promise<ProvisionResponse> {
  if (MOCK) return mockApi.createAccount(key);
  const res = await apiFetch('/api/accounts', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ key }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`create account failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as ProvisionResponse;
}

export async function deleteAccount(key: string): Promise<RemoveAccountResponse> {
  if (MOCK) return mockApi.deleteAccount(key);
  const res = await apiFetch(`/api/accounts/${encodeURIComponent(key)}`, { method: 'DELETE' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`delete account failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as RemoveAccountResponse;
}

export function fetchProjectAccount(id: number | string): Promise<AccountBinding> {
  if (MOCK) return mockApi.projectAccount(id);
  return get(`/api/projects/${encodeURIComponent(id)}/account`);
}

export async function putProjectAccount(
  id: number | string,
  account: string,
): Promise<AccountBinding> {
  if (MOCK) return mockApi.putProjectAccount(id, account);
  const res = await apiFetch(`/api/projects/${encodeURIComponent(id)}/account`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ account }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`set account failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as AccountBinding;
}

// --- global search (Cmd+K palette) ---------------------------------------------

/**
 * GET /api/search — grouped global search (sessions / turns / files /
 * projects). Mock mode returns empty groups so the palette still renders its
 * static Navigation section offline.
 */
export function fetchSearch(q: string, project?: string, limit = 20): Promise<SearchResponse> {
  if (MOCK) {
    return Promise.resolve({ query: q, sessions: [], turns: [], files: [], projects: [] });
  }
  const qs = new URLSearchParams({ q, limit: String(limit) });
  if (project !== undefined && project !== '') qs.set('project', project);
  return get(`/api/search?${qs.toString()}`);
}

/** GET /api/files/sessions — sessions that touched files matching `path`. */
export function fetchFileSessions(path: string, project?: string): Promise<FileSessionsResponse> {
  if (MOCK) return Promise.resolve({ path, sessions: [] });
  const qs = new URLSearchParams({ path });
  if (project !== undefined && project !== '') qs.set('project', project);
  return get(`/api/files/sessions?${qs.toString()}`);
}

/**
 * GET /api/files/contention — files two or more live sessions touched inside
 * the last `hours` (server default 6, clamped to [1, 72]). Mock mode reports
 * no contention, so the banner stays hidden offline.
 */
export function getFileContention(project?: string, hours?: number): Promise<FileContentionResponse> {
  if (MOCK) return Promise.resolve({ hours: hours ?? 6, paths: [] });
  const qs = new URLSearchParams();
  if (project !== undefined && project !== '') qs.set('project', project);
  if (hours !== undefined) qs.set('hours', String(hours));
  const suffix = qs.toString();
  return get(`/api/files/contention${suffix === '' ? '' : `?${suffix}`}`);
}

// ── Routines (fusion phase 7) ───────────────────────────────────────────────

/** GET /api/routines — all routines (optionally project-scoped), newest first. */
export function fetchRoutines(projectId?: number): Promise<Routine[]> {
  if (MOCK) return mockApi.routines();
  const qs = projectId ? `?projectId=${String(projectId)}` : '';
  return get(`/api/routines${qs}`);
}

/** GET /api/routines/{id}/runs — run history (newest first). */
export function fetchRoutineRuns(id: string): Promise<RoutineRun[]> {
  if (MOCK) return mockApi.routineRuns(id);
  return get(`/api/routines/${encodeURIComponent(id)}/runs`);
}

/** POST /api/routines — create. Returns the routine (with webhookToken when
 * webhook:true was requested). */
export async function createRoutine(input: RoutineInput): Promise<Routine> {
  if (MOCK) return mockApi.createRoutine(input);
  const res = await apiFetch('/api/routines', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`create routine failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as Routine;
}

/** PATCH /api/routines/{id} — partial update. */
export async function patchRoutine(id: string, input: Partial<RoutineInput>): Promise<Routine> {
  if (MOCK) return mockApi.patchRoutine(id, input);
  const res = await apiFetch(`/api/routines/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`update routine failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as Routine;
}

/** DELETE /api/routines/{id}. */
export async function deleteRoutine(id: string): Promise<void> {
  if (MOCK) return;
  const res = await apiFetch(`/api/routines/${encodeURIComponent(id)}`, { method: 'DELETE' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`delete routine failed: ${{ status: res.status }}`);
  }
}

/** POST /api/routines/{id}/run — manual trigger. Returns whether a run started
 * (false when the routine is already running / the global cap is full). */
export async function runRoutine(id: string): Promise<{ status: string }> {
  if (MOCK) return { status: 'started' };
  const res = await apiFetch(`/api/routines/${encodeURIComponent(id)}/run`, { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`run routine failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as { status: string };
}

// ── Epics (fusion phase 10) ─────────────────────────────────────────────────

/**
 * GET /api/epics?projectId=&reportsFor= — epics (workspace plans) with phases + rollups.
 *
 * `reportsFor` trims the phase completion reports (most of the payload) to the
 * plans it names, by externalId or task id; `[]` keeps none. Omitted keeps
 * every report. A trimmed plan comes back with `reportsOmitted: true`.
 */
export function fetchEpics(projectId?: number, opts: { reportsFor?: readonly string[] } = {}): Promise<Epic[]> {
  if (MOCK) return mockApi.epics(projectId);
  const q = new URLSearchParams();
  if (projectId !== undefined) q.set('projectId', String(projectId));
  if (opts.reportsFor !== undefined) q.set('reportsFor', opts.reportsFor.join(','));
  const qs = q.toString();
  return get(`/api/epics${qs === '' ? '' : `?${qs}`}`);
}

export type EpicLifecycleAction = 'pause' | 'resume' | 'archive' | 'restore';

/**
 * POST /api/epics/{taskId}/lifecycle {action} → 200 {status}. File-backed on
 * the daemon side (README status rewrite / working↔archive zone move); 409 on
 * an invalid transition, 404 when the task has no plan dir.
 */
export async function epicLifecycle(
  taskId: number,
  action: EpicLifecycleAction,
): Promise<{ status: Epic['status'] }> {
  if (MOCK) {
    const next: Record<EpicLifecycleAction, Epic['status']> = {
      pause: 'paused',
      resume: 'active',
      archive: 'archived',
      restore: 'active',
    };
    return { status: next[action] };
  }
  const res = await apiFetch(`/api/epics/${String(taskId)}/lifecycle`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action }),
  });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? t`lifecycle ${action} failed (${{ status: res.status }})`);
  }
  return (await res.json()) as { status: Epic['status'] };
}

/**
 * A run rejection that carries structured escape-hatch data. The
 * branch-holds-commits 409 names the branch (and how far ahead it is) so the UI
 * can offer "delete it and retry" instead of asking the user to parse prose.
 *
 * Both run surfaces throw this: the phase run and the whole-plan run answer with
 * the same four fields, so one type covers both. `base` names the branch
 * commitsAhead was measured against — without it "2 commits ahead" is not a fact
 * the user can act on, since the same branch can be 2 ahead of `dev` and 0 ahead
 * of a feature branch that already carries them. Absent when the daemon could not
 * name a base (no git seam, detached HEAD) — never guessed.
 */
export type PhaseRunBranchError = Error & {
  /**
   * The 409's stable discriminator. Callers switch on THIS, never on which
   * fields happen to be present: a body-shape sniff mis-classifies every future
   * case that carries the same field. Undefined only for a non-409 failure (or a
   * body the daemon could not encode), so a consumer must treat "no code" as
   * "unknown rejection", not as any particular case.
   */
  code?: RunConflictCode | undefined;
  branch?: string | undefined;
  commitsAhead?: number | undefined;
  base?: string | undefined;
  /** `deps-unmerged` only: the diverged, unmerged run branches the phase
   *  depends on — the UI offers to open a change request for each. */
  branches?: string[] | undefined;
  /** `plan-uncommitted` only: the plan directory and its files git does not
   *  track, both relative to the repository root. */
  planDir?: string | undefined;
  files?: string[] | undefined;
  /** `manual-only` / `not-yet-earliest`: what the operator does next — already
   *  appended to `message`, kept apart for a caller that lays it out itself. */
  hint?: string | undefined;
  /** `cannot-stack` from a leftover worktree only: its facts, which open the
   *  modal that resolves it (plan 098). Absent from an older daemon. */
  worktree?: StaleWorktree | undefined;
};

/**
 * The next-step sentence for the two doc-gate refusals, used when the daemon's
 * body carries none (an older daemon). The daemon's own `hint` always wins.
 */
export const RUN_CONFLICT_HINTS: Partial<Record<RunConflictCode, string>> = {
  get 'manual-only'() {
    return t`Only a human can close the open criteria of this phase. Do the [MANUAL] checks and tick them in the Criteria tab — the phase is listed in Needs you.`;
  },
  get 'not-yet-earliest'() {
    return t`This phase is date-gated by its doc's Earliest: line. Run it on or after that date, or edit the line if the gate no longer applies.`;
  },
  get 'decision-undecided'() {
    return t`This phase builds on a decision that is still open and expensive to change. Answer it in the plan's Decisions, or mark it cheap to change in the planning session, then run the phase.`;
  },
};

/**
 * runConflictError builds the enriched error every run/branch endpoint throws.
 *
 * The branch facts ride along only for the case that actually measured them
 * (`branch-dirty`), keyed off `code` rather than off `body.branch !== undefined`
 * — the sniff this helper exists to replace. Every other 409 still gets its
 * `code`, so a caller can distinguish "checked out elsewhere" from "is HEAD"
 * from "outside swarm/" without reading the prose.
 */
function runConflictError(
  body: {
    error?: string;
    /**
     * Present on the two ACCOUNT refusals (`low_quota`, `account-breaker`),
     * whose `error` field carries the discriminator rather than a sentence: the
     * sentence is here, and it is what the toast must show — "account-breaker"
     * tells an operator nothing, "account work is paused (auth): …" does.
     *
     * The two phase-run refusals `deps-unmerged` and `blocked-unchanged` have the
     * same shape for the same reason: their sentence names the branches to merge,
     * or why the phase blocked and when the refusal lapses, and that is what the
     * run strip shows — exactly where a `deps-unmet` sentence appears.
     */
    message?: string;
    code?: RunConflictCode;
    branch?: string;
    commitsAhead?: number;
    base?: string;
    branches?: string[];
    planDir?: string;
    files?: string[];
    /** `manual-only` / `not-yet-earliest`: the next step, in the operator's words. */
    hint?: string;
    worktree?: StaleWorktree;
  },
  fallback: string,
): PhaseRunBranchError {
  const hint =
    body.code === 'manual-only' || body.code === 'not-yet-earliest' || body.code === 'decision-undecided'
      ? (body.hint ?? RUN_CONFLICT_HINTS[body.code])
      : undefined;
  const text = body.message ?? body.error ?? fallback;
  const err: PhaseRunBranchError = new Error(hint !== undefined ? `${text} — ${hint}` : text);
  if (body.code !== undefined) err.code = body.code;
  if (hint !== undefined) err.hint = hint;
  if (body.code === 'branch-dirty') {
    err.branch = body.branch;
    err.commitsAhead = body.commitsAhead;
    err.base = body.base;
  }
  if (body.code === 'plan-uncommitted') {
    err.planDir = body.planDir;
    err.files = Array.isArray(body.files) ? body.files : [];
  }
  if (body.code === 'deps-unmerged') {
    err.branches = Array.isArray(body.branches) ? body.branches : [];
    err.base = body.base;
  }
  if (body.code === 'cannot-stack' && body.worktree !== undefined && body.worktree !== null) {
    err.worktree = body.worktree;
  }
  return err;
}

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/run — execute one plan phase
 * headlessly in an isolated worktree (no board task). 202 {status, sessionUuid};
 * 409 carries the gate reason (already running / unmet deps / no doc) in the
 * error body — surfaced verbatim for the toast.
 *
 * `model` is the OPTIONAL per-run override (a short name from the daemon's closed
 * set: opus | sonnet | fable; an unknown one is a 400). Omitting it sends NO BODY
 * AT ALL, exactly as before, which leaves the phase DOC's own `**Model:**` header in
 * charge (unknown there is a 409, not a 400), and only when the doc declares none
 * does the daemon's never-validated SWARMERY_PHASERUN_MODEL take over. An empty
 * string is deliberately not sent either: the API treats absent and empty alike,
 * but only absent says "I did not choose" in a network log.
 *
 * `effort` is the same shape one rung over: an optional per-run reasoning depth
 * (low | medium | high | xhigh | max; an unknown one is a 400), outranking the
 * doc's own `**Effort:**` header (unknown there is a 409 naming the doc) and,
 * below that, SWARMERY_PHASERUN_EFFORT and the engine default. Omitting it is
 * NOT "cheap": the daemon pins a default precisely because a `claude -p` with no
 * --effort runs at the CLI's xhigh, the deepest setting there is.
 *
 * `force` is the operator's "run it anyway" for ONE refusal, the
 * `blocked-unchanged` 409; it is sent only when true, so every ordinary run
 * keeps its exact wire shape.
 */
export async function runEpicPhase(
  taskId: number,
  phaseId: number,
  model?: string,
  effort?: string,
  force?: boolean,
): Promise<{ status: string; sessionUuid: string }> {
  if (MOCK) return { status: 'running', sessionUuid: 'mock-run-uuid' };
  // Built field by field so an unchosen one is ABSENT rather than empty. The API
  // treats absent and empty alike, but only absent says "I did not choose" in a
  // network log — and the two rungs below each key (the doc's header, then the
  // daemon's knob) are exactly what an absent key hands the decision to.
  const payload: { model?: string; effort?: string; force?: true } = {};
  if (model !== undefined && model !== '') payload.model = model;
  if (effort !== undefined && effort !== '') payload.effort = effort;
  if (force === true) payload.force = true;
  const init: RequestInit =
    Object.keys(payload).length === 0
      ? { method: 'POST' }
      : {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        };
  const res = await apiFetch(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/run`, init);
  if (!res.ok) {
    // Every 409 carries a `code`; the branch-holds-commits one additionally
    // carries structured escape-hatch data (`branch`, `commitsAhead`, `base`) the
    // caller turns into a "delete the branch" affordance. Both ride along on the
    // Error rather than being flattened into the message, which would force the
    // UI to parse prose. `deps-unmerged` names its diverged `branches` the same way.
    const body = (await res.json().catch(() => ({}))) as {
      error?: string;
      code?: RunConflictCode;
      branch?: string;
      commitsAhead?: number;
      base?: string;
      branches?: string[];
      worktree?: StaleWorktree;
    };
    throw runConflictError(body, t`phase run failed (${{ status: res.status }})`);
  }
  return (await res.json()) as { status: string; sessionUuid: string };
}

/**
 * GET /api/epics/{taskId}/phases/{phaseId}/diagnosis — why a phase run did (or
 * did not) achieve anything: the derived outcome, the criteria delta, the
 * deterministic blockers and the executor's last word. READ-ONLY, so it stays
 * available even while a plan run owns the docs.
 */
export function fetchPhaseDiagnosis(taskId: number, phaseId: number): Promise<PhaseDiagnosis> {
  if (MOCK) return mockApi.phaseDiagnosis(taskId, phaseId);
  return get(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/diagnosis`);
}

/** The error resolveStaleWorktree throws: the 409's `code`, and for
 *  `merge-conflict` the conflicting files. */
export type ResolveWorktreeError = Error & {
  code?: RunConflictCode | undefined;
  files?: string[] | undefined;
};

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/worktree/resolve — resolve the
 * leftover worktree that refuses the phase's next run (plan 098): `continue`
 * commits its uncommitted files and merges the missing commit in, `discard`
 * (with `confirm` = the branch name) removes the worktree and its branch. It
 * never starts a run; the caller retries the run it was refused.
 */
export async function resolveStaleWorktree(
  taskId: number,
  phaseId: number,
  body: ResolvePhaseWorktreeRequest,
): Promise<ResolvePhaseWorktreeResult> {
  if (MOCK) return { action: body.action, branch: 'swarm/phase-mock' };
  const res = await apiFetch(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/worktree/resolve`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const b = (await res.json().catch(() => ({}))) as { error?: string; code?: RunConflictCode; files?: string[] };
    const err: ResolveWorktreeError = new Error(b.error ?? t`resolving the worktree failed (${{ status: res.status }})`);
    if (b.code !== undefined) err.code = b.code;
    if (Array.isArray(b.files)) err.files = b.files;
    throw err;
  }
  return (await res.json()) as ResolvePhaseWorktreeResult;
}

/** A refused check-checkout call: the 409's `code` and, for
 *  `check-checkout-dirty`, the files that hold someone's work. */
export class CheckCheckoutError extends Error {
  readonly status: number;
  readonly code: RunConflictCode | undefined;
  readonly files: readonly string[];

  constructor(status: number, body: { error?: string; code?: RunConflictCode; files?: string[] }, fallback: string) {
    super(body.error ?? fallback);
    this.name = 'CheckCheckoutError';
    this.status = status;
    this.code = body.code;
    this.files = Array.isArray(body.files) ? body.files : [];
  }
}

async function checkCheckoutCall(taskId: number, phaseId: number, method: 'GET' | 'POST'): Promise<CheckCheckout> {
  if (MOCK) return mockApi.checkCheckout(taskId, phaseId, method === 'POST');
  const res = await apiFetch(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/check-checkout`, { method });
  if (!res.ok) {
    const b = (await res.json().catch(() => ({}))) as { error?: string; code?: RunConflictCode; files?: string[] };
    throw new CheckCheckoutError(res.status, b, t`the check checkout call failed (${{ status: res.status }})`);
  }
  return (await res.json()) as CheckCheckout;
}

/**
 * GET /api/epics/{taskId}/phases/{phaseId}/check-checkout — the phase's check
 * checkout as it is (plan 102), without changing anything; `{exists: false}`
 * when none was prepared. `fetched` is always false here.
 */
export function fetchCheckCheckout(taskId: number, phaseId: number): Promise<CheckCheckout> {
  return checkCheckoutCall(taskId, phaseId, 'GET');
}

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/check-checkout — create or update
 * the detached checkout a phase's `[MANUAL]` checks run in, after a fetch. It
 * never runs a command and never ticks a criterion. Throws CheckCheckoutError:
 * 409 `check-checkout-dirty` (`files`) / `check-checkout-moved` when the
 * checkout holds work made in it.
 */
export function prepareCheckCheckout(taskId: number, phaseId: number): Promise<CheckCheckout> {
  return checkCheckoutCall(taskId, phaseId, 'POST');
}

/** A refused fast-forward of the project's default branch: the 409's `reason`
 *  and the checkout as the daemon judged it after its own fetch (`status`,
 *  null when the body carried no status fields). */
export class ProjectCheckoutError extends Error {
  readonly httpStatus: number;
  readonly reason: ProjectCheckoutReason | undefined;
  readonly status: ProjectCheckout | null;

  constructor(httpStatus: number, body: ProjectCheckoutConflictBody, fallback?: string) {
    super(body.error ?? fallback ?? `fast-forward failed (${String(httpStatus)})`);
    this.name = 'ProjectCheckoutError';
    this.httpStatus = httpStatus;
    this.reason = body.reason;
    this.status =
      typeof body.behind === 'number' && body.reason !== undefined
        ? {
            branch: body.branch ?? '',
            defaultBranch: body.defaultBranch ?? '',
            remoteRef: body.remoteRef ?? '',
            behind: body.behind,
            ahead: body.ahead ?? 0,
            dirtyFiles: body.dirtyFiles ?? [],
            blockingFiles: body.blockingFiles ?? [],
            liveSessions: body.liveSessions ?? 0,
            canFastForward: body.canFastForward ?? false,
            reason: body.reason,
          }
        : null;
  }
}

/**
 * GET /api/projects/{id}/checkout — how far the project's local default branch
 * lags the last known remote ref (plan 102, phase 5), the files in the way and
 * whether a fast-forward is safe. Never fetches.
 */
export function fetchProjectCheckout(projectId: number): Promise<ProjectCheckout> {
  if (MOCK) return mockApi.projectCheckout(projectId);
  return get<ProjectCheckout>(`/api/projects/${String(projectId)}/checkout`);
}

/**
 * POST /api/projects/{id}/checkout/fast-forward — fetch, judge again, then
 * `git merge --ff-only` onto the remote's default branch. Throws
 * ProjectCheckoutError on a 409: `reason` says what is in the way
 * (`live-sessions` asks for `confirmLiveSessions`); nothing was changed.
 */
export async function fastForwardProjectCheckout(
  projectId: number,
  confirmLiveSessions: boolean,
): Promise<ProjectFastForwardResult> {
  if (MOCK) return mockApi.fastForwardProjectCheckout(projectId, confirmLiveSessions);
  const res = await apiFetch(`/api/projects/${String(projectId)}/checkout/fast-forward`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ confirmLiveSessions }),
  });
  if (!res.ok) {
    const b = (await res.json().catch(() => ({}))) as ProjectCheckoutConflictBody;
    throw new ProjectCheckoutError(res.status, b, t`updating the branch failed (${{ status: res.status }})`);
  }
  return (await res.json()) as ProjectFastForwardResult;
}

/**
 * DELETE /api/epics/{taskId}/phases/{phaseId}/branch — reclaim the previous
 * run's branch so the phase can be retried. 200 {deleted, branch}; 409 while a
 * run is active or the branch is checked out.
 */
export async function deletePhaseRunBranch(
  taskId: number,
  phaseId: number,
): Promise<{ deleted: boolean; branch: string }> {
  if (MOCK) return { deleted: true, branch: 'swarm/phase-mock' };
  const res = await apiFetch(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/branch`, {
    method: 'DELETE',
  });
  if (!res.ok) {
    // Same enriched error the run endpoints throw: a delete refusal is a state
    // the user can resolve (checked out somewhere, is HEAD, a run owns it), and
    // `code` is what lets the caller say which one without matching on prose.
    const body = (await res.json().catch(() => ({}))) as {
      error?: string;
      code?: RunConflictCode;
    };
    throw runConflictError(body, t`branch delete failed (${{ status: res.status }})`);
  }
  return (await res.json()) as { deleted: boolean; branch: string };
}

/**
 * DELETE /api/epics/{taskId}/orphan-branch?branch= — delete a swarm/phase-<id>
 * branch whose id matches no phase row (work stranded under a previous id
 * generation). 200 {deleted, branch}; 409 for a branch outside the
 * swarm/phase-<id> namespace or one that belongs to a live phase row.
 *
 * A SIBLING of deletePhaseRunBranch, not a parameterisation of it: that route
 * derives the branch from the phase id and must stay incapable of naming an
 * arbitrary one. An orphan has no row to derive from, hence the explicit name.
 */
export async function deleteOrphanBranch(
  taskId: number,
  branch: string,
): Promise<{ deleted: boolean; branch: string }> {
  if (MOCK) return { deleted: true, branch };
  const res = await apiFetch(
    `/api/epics/${String(taskId)}/orphan-branch?branch=${encodeURIComponent(branch)}`,
    { method: 'DELETE' },
  );
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as {
      error?: string;
      code?: RunConflictCode;
    };
    throw runConflictError(body, t`orphan branch delete failed (${{ status: res.status }})`);
  }
  return (await res.json()) as { deleted: boolean; branch: string };
}

/** POST /api/epics/{taskId}/phases/{phaseId}/run/cancel — 202 / 409 when idle. */
export async function cancelEpicPhaseRun(
  taskId: number,
  phaseId: number,
): Promise<{ status: string }> {
  if (MOCK) return { status: 'cancelling' };
  const res = await apiFetch(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/run/cancel`, {
    method: 'POST',
  });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? t`phase run cancel failed (${{ status: res.status }})`);
  }
  return (await res.json()) as { status: string };
}

/**
 * POST /api/epics/{taskId}/run — hand the WHOLE plan to one agent: a headless
 * session in an isolated worktree that drives core's run-plan skill. 202
 * {status, sessionUuid, agent, mode}; 409 carries the gate reason (already
 * running / a phase run holds the docs / plan not active / already complete) in
 * the error body — surfaced verbatim.
 *
 * The branch-holds-commits 409 is the one rejection that is not just a message:
 * it carries `branch` / `commitsAhead` / `base`, so it throws the same enriched
 * PhaseRunBranchError the phase run throws. Flattening it to `new Error(message)`
 * is what left the operator staring at a raw string with no way to act.
 */
export async function runEpicPlan(
  taskId: number,
  opts: { agent?: string; mode?: PlanRunMode; phaseId?: number; model?: string; effort?: string } = {},
): Promise<{ status: string; sessionUuid: string; agent: string; mode: PlanRunMode }> {
  if (MOCK)
    return {
      status: 'running',
      sessionUuid: 'mock-plan-run-uuid',
      agent: opts.agent ?? 'tech-lead',
      mode: opts.mode ?? 'auto',
    };
  const res = await apiFetch(`/api/epics/${String(taskId)}/run`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    // phaseId narrows the run to one phase (an orchestration of that phase
    // alone); model and effort are what that phase is started with.
    body: JSON.stringify({
      agent: opts.agent ?? '',
      mode: opts.mode ?? 'auto',
      ...(opts.phaseId !== undefined ? { phaseId: opts.phaseId } : {}),
      ...(opts.model !== undefined && opts.model !== '' ? { model: opts.model } : {}),
      ...(opts.effort !== undefined && opts.effort !== '' ? { effort: opts.effort } : {}),
    }),
  });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as {
      error?: string;
      code?: RunConflictCode;
      branch?: string;
      commitsAhead?: number;
      base?: string;
      planDir?: string;
      files?: string[];
    };
    throw runConflictError(body, t`plan run failed (${{ status: res.status }})`);
  }
  return (await res.json()) as {
    status: string;
    sessionUuid: string;
    agent: string;
    mode: PlanRunMode;
  };
}

/**
 * DELETE /api/epics/{taskId}/branch — destroy the plan's run branch INCLUDING
 * its commits, the explicit decision behind the branch-dirty 409. 200
 * {deleted, branch} where `deleted` reports whether the branch was actually
 * there (the delete is idempotent, so a no-op must not be claimed as a
 * deletion); 409 while a run owns it, it is checked out, or it is outside the
 * swarm/ namespace the daemon may delete.
 */
export async function deletePlanRunBranch(
  taskId: number,
): Promise<{ deleted: boolean; branch: string }> {
  if (MOCK) return { deleted: true, branch: 'swarm/plan-mock' };
  const res = await apiFetch(`/api/epics/${String(taskId)}/branch`, { method: 'DELETE' });
  if (!res.ok) {
    // Same enriched error the phase-scoped delete throws — the plan and phase
    // surfaces answer the same condition with the same `code` (runconflict.go),
    // so one client-side shape covers both.
    const body = (await res.json().catch(() => ({}))) as {
      error?: string;
      code?: RunConflictCode;
    };
    throw runConflictError(body, t`branch delete failed (${{ status: res.status }})`);
  }
  return (await res.json()) as { deleted: boolean; branch: string };
}

/** PUT /api/epics/{taskId}/autopilot — turn the plan's autopilot switch. Off
 * takes effect at once: a run in flight stops answering decisions. */
export async function setPlanAutopilot(taskId: number, enabled: boolean): Promise<void> {
  if (MOCK) return;
  const res = await apiFetch(`/api/epics/${String(taskId)}/autopilot`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled }),
  });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? t`autopilot switch failed (${{ status: res.status }})`);
  }
}

/** POST /api/epics/{taskId}/run/cancel — 202 / 409 when idle. */
export async function cancelEpicPlanRun(taskId: number): Promise<{ status: string }> {
  if (MOCK) return { status: 'cancelling' };
  const res = await apiFetch(`/api/epics/${String(taskId)}/run/cancel`, { method: 'POST' });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? t`plan run cancel failed (${{ status: res.status }})`);
  }
  return (await res.json()) as { status: string };
}

/** GET /api/epics/{taskId}/docs?path= — read a plan doc (path-confined). */
export function fetchPlanDoc(taskId: number, path: string): Promise<PlanDoc> {
  if (MOCK) return mockApi.planDoc(taskId, path);
  return get(`/api/epics/${String(taskId)}/docs?path=${encodeURIComponent(path)}`);
}

/** POST /api/epics/{taskId}/plan-pr — send a local plan kept in specs/ for
 * review: its branch is pushed and its PR opened (or the failed attempt
 * retried). Resolves to the PR; a refusal or a failure throws with the
 * daemon's message, the plan staying local. */
export async function openPlanPR(taskId: number): Promise<PlanPR> {
  if (MOCK) return { state: 'pr-open', branch: 'plan/mock', number: null, url: null, error: null };
  const res = await apiFetch(`/api/epics/${String(taskId)}/plan-pr`, { method: 'POST' });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? t`opening the plan PR failed (${{ status: res.status }})`);
  }
  return ((await res.json()) as { planPr: PlanPR }).planPr;
}

/** POST /api/epics/{taskId}/plan-pr/merge — merge the PR of a plan under review
 * into the default branch. Resolves to the plan's PR (state `merged`); a refusal
 * (CI not green, edits not pushed, the host's rules) throws with the daemon's
 * message, the plan staying under review. */
export async function mergePlanPR(taskId: number): Promise<PlanPR> {
  if (MOCK) return { state: 'merged', branch: 'plan/mock', number: null, url: null, error: null };
  const res = await apiFetch(`/api/epics/${String(taskId)}/plan-pr/merge`, { method: 'POST' });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? t`merging the plan PR failed (${{ status: res.status }})`);
  }
  return ((await res.json()) as { planPr: PlanPR }).planPr;
}

/** POST /api/epics/{taskId}/plan-record/flush — send a merged plan's pending
 * edits now: they are committed to its record branch, the branch pushed and
 * its PR opened if none is. Resolves to the record; a failure throws with the
 * daemon's message, the edits staying pending. */
export async function flushPlanRecord(taskId: number): Promise<PlanRecord> {
  if (MOCK) return { pending: [], branch: 'plan/mock-record', state: 'open', number: null, url: null, error: null };
  const res = await apiFetch(`/api/epics/${String(taskId)}/plan-record/flush`, { method: 'POST' });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? t`sending the plan edits failed (${{ status: res.status }})`);
  }
  return ((await res.json()) as { planRecord: PlanRecord }).planRecord;
}

/** GET /api/epics/{taskId}/files — the plan dir's files, for Files mode. */
export function fetchPlanFiles(taskId: number): Promise<PlanFilesList> {
  if (MOCK) {
    // The mock serves docs by path only: offer the README and the phase docs
    // it knows, as a flat plan dir.
    const modTime = new Date().toISOString();
    const files: PlanFileEntry[] = ['README.md', 'phase-1.md', 'phase-2.md'].map((path) => ({
      path,
      type: 'file',
      size: 0,
      modTime,
      editable: true,
    }));
    return Promise.resolve({ files, truncated: false });
  }
  return get(`/api/epics/${String(taskId)}/files`);
}

/** What a plain-language retelling covers: one phase doc, its Completion
 * Report, the plan README (+ spec), or the finished plan's reports. */
export type PlainKind = 'phase' | 'phase-report' | 'plan' | 'plan-report';

/** A retelling: `ready` with text, `missing` (not generated yet) or `empty`
 * (the source has nothing to retell). */
export interface PlainSummary {
  status: 'ready' | 'missing' | 'empty';
  text?: string;
}

function plainUrl(taskId: number, kind: PlainKind, path: string | null, lang: string): string {
  const q = new URLSearchParams({ kind, lang });
  if (path !== null) q.set('path', path);
  return `/api/epics/${String(taskId)}/plain?${q.toString()}`;
}

/** GET /api/epics/{taskId}/plain — the cached retelling; never starts a run. */
export function fetchPlainSummary(
  taskId: number,
  kind: PlainKind,
  path: string | null,
  lang: string,
): Promise<PlainSummary> {
  if (MOCK) return Promise.resolve({ status: 'missing' });
  return get(plainUrl(taskId, kind, path, lang));
}

/** POST /api/epics/{taskId}/plain — the retelling, generated first when it is
 * not cached (resolves once the headless run finishes). */
export async function generatePlainSummary(
  taskId: number,
  kind: PlainKind,
  path: string | null,
  lang: string,
): Promise<PlainSummary> {
  if (MOCK) {
    return {
      status: 'ready',
      text: t`This is a mock plain-language explanation. In the real dashboard Claude writes it from the plan doc.`,
    };
  }
  const res = await apiFetch(plainUrl(taskId, kind, path, lang), { method: 'POST' });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`plain-language summary failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as PlainSummary;
}

/** PUT /api/epics/{taskId}/docs?path= {content} — overwrite a plan doc (backup). */
export async function savePlanDoc(taskId: number, path: string, content: string): Promise<PlanDoc> {
  if (MOCK) return { path, content, backup: '.backups/mock/doc.md' };
  const res = await apiFetch(`/api/epics/${String(taskId)}/docs?path=${encodeURIComponent(path)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`save doc failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as PlanDoc;
}

/**
 * PATCH /api/epics/{taskId}/docs?path= {line, done} — flip one checkbox by
 * 0-based line index (the exact `- [ ]`↔`- [x]` line).
 */
export async function togglePlanCheckbox(
  taskId: number,
  path: string,
  line: number,
  done: boolean,
): Promise<PlanDoc> {
  if (MOCK) return mockApi.togglePlanCheckbox(taskId, path, line, done);
  const res = await apiFetch(`/api/epics/${String(taskId)}/docs?path=${encodeURIComponent(path)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ line, done }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`toggle checkbox failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as PlanDoc;
}

/** A criterion class marker (phase-run outcomes plan, D3): `[LAND]` is closed by
 * landing the work (the daemon ticks it on merge), `[MANUAL]` only by a human. */
export type CriterionClass = 'LAND' | 'MANUAL';

/**
 * PATCH /api/epics/{taskId}/docs?path= {line, class} — mark the criterion on that
 * 0-based line `[LAND]` or `[MANUAL]` (`- [ ] push` → `- [ ] [LAND] push`); an
 * existing marker is replaced. 422 when the line is not a criterion outside a
 * code fence. Resolves to the fresh doc.
 */
export async function markPlanCriterion(
  taskId: number,
  path: string,
  line: number,
  cls: CriterionClass,
): Promise<PlanDoc> {
  if (MOCK) {
    const doc = await mockApi.planDoc(taskId, path);
    const lines = doc.content.split('\n');
    const cur = lines[line];
    if (cur !== undefined)
      lines[line] = cur.replace(/^(\s*[-*]\s+\[[ xX]\]\s+)(?:\[(?:LAND|MANUAL)\]\s+)?/, `$1[${cls}] `);
    return { ...doc, content: lines.join('\n') };
  }
  const res = await apiFetch(`/api/epics/${String(taskId)}/docs?path=${encodeURIComponent(path)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ line, class: cls }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? t`mark criterion failed: ${{ status: res.status }}`);
  }
  return (await res.json()) as PlanDoc;
}

// --- verification contour (phase 2) ------------------------------------------

/** Per-agent first-pass success rate from trajectory_scores. */
export interface FirstPassRow {
  agent: string;
  sessions: number;
  firstPass: number;
  rate: number;
  /** Distinct anti-pattern kinds detected for this agent (for Retro chips). */
  kinds: string[];
}

export function fetchFirstPassRates(): Promise<FirstPassRow[]> {
  return get('/api/analytics/first-pass');
}

// --- verification contour (phase 2) — LLM-judge trajectory judgments ----------

/** Advisory LLM-judge verdict for one session × agent × model. Scores 1–5 (higher = better). */
export interface TrajectoryJudgment {
  agent: string;
  model: string;
  judgedAt: string;
  endResult: number;
  instructionCompliance: number;
  pitfalls: number;
  toolCalls: number;
  overall: number;
  review: string;
}

/** GET /api/analytics/trajectory-judgments?session=<id> — verdicts for one session.
 * Returns [] when no judgments have been recorded yet. */
export function fetchTrajectoryJudgments(sessionId: number): Promise<TrajectoryJudgment[]> {
  return get(`/api/analytics/trajectory-judgments?session=${String(sessionId)}`);
}

// --- vcs sign-in (phase 8) ---
// The block keeps its own type import so it merges beside other phases'
// additions to the import list at the top of this file.

import type { VcsLoginErrorCode, VcsLoginPoll, VcsLoginStart, VcsTokenResult } from './api/types';

/**
 * A refused sign-in request, with the server's `code` and `hint` kept apart:
 * the sign-in dialog shows a 409 `device-flow-unconfigured` hint (which env var
 * to set) and a 422 `not-authenticated` as its own sentence. `code` is
 * undefined for a body the daemon did not shape (a 400, a 5xx).
 */
export class VcsLoginError extends Error {
  readonly status: number;
  readonly code: VcsLoginErrorCode | undefined;
  /** What the operator can do about it; '' when the server sent none. */
  readonly hint: string;

  constructor(status: number, body: { error?: string; code?: VcsLoginErrorCode; hint?: string }, fallback: string) {
    super(body.error ?? `${fallback}: ${String(status)}`);
    this.name = 'VcsLoginError';
    this.status = status;
    this.code = body.code;
    this.hint = body.hint ?? '';
  }
}

async function vcsLoginError(res: Response, fallback: string): Promise<VcsLoginError> {
  const body = (await res.json().catch(() => ({}))) as ConstructorParameters<typeof VcsLoginError>[1];
  return new VcsLoginError(res.status, body, fallback);
}

/**
 * POST /api/projects/{id}/vcs/login {"method":"device"} → 202: open an OAuth
 * device flow for the project's code host. Throws VcsLoginError: 409
 * `device-flow-unconfigured` (no client id — `hint` names the env var) or
 * `device-flow-disabled`, 422 `no-remote` / `provider-unknown`, 429
 * `too-many-pending-logins`, 502 `device-flow-failed`.
 */
export async function startVcsLogin(projectId: number): Promise<VcsLoginStart> {
  if (MOCK) return mockApi.startVcsLogin();
  const res = await apiFetch(`/api/projects/${String(projectId)}/vcs/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ method: 'device' }),
  });
  if (!res.ok) throw await vcsLoginError(res, t`sign-in failed`);
  return (await res.json()) as VcsLoginStart;
}

/**
 * GET /api/projects/{id}/vcs/login/{loginId} → ONE poll step. Call it every
 * `interval` seconds (the answer's own interval wins: the host may ask to slow
 * down) until the status is not `pending`. On `ok` the daemon has stored the
 * token. Throws VcsLoginError: 404 `login-not-found`, 502 `device-flow-failed`.
 */
export async function pollVcsLogin(projectId: number, loginId: string): Promise<VcsLoginPoll> {
  if (MOCK) return mockApi.pollVcsLogin();
  const res = await apiFetch(`/api/projects/${String(projectId)}/vcs/login/${encodeURIComponent(loginId)}`);
  if (!res.ok) throw await vcsLoginError(res, t`sign-in poll failed`);
  return (await res.json()) as VcsLoginPoll;
}

/**
 * POST /api/projects/{id}/vcs/login {"method":"token","token":"…"} → 200: the
 * daemon validates the token with the host first and stores it only when it is
 * accepted. Throws VcsLoginError: 422 `not-authenticated` (rejected — nothing
 * stored), 502 `token-unverified` (could not check — nothing stored).
 */
export async function submitVcsToken(projectId: number, token: string): Promise<VcsTokenResult> {
  if (MOCK) return mockApi.submitVcsToken();
  const res = await apiFetch(`/api/projects/${String(projectId)}/vcs/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ method: 'token', token }),
  });
  if (!res.ok) throw await vcsLoginError(res, t`token sign-in failed`);
  return (await res.json()) as VcsTokenResult;
}

/**
 * DELETE /api/projects/{id}/vcs/token → 204: the daemon forgets the token it
 * holds for the project's host (its CLI falls back to the operator's own login).
 */
export async function deleteVcsToken(projectId: number): Promise<void> {
  if (MOCK) return;
  const res = await apiFetch(`/api/projects/${String(projectId)}/vcs/token`, { method: 'DELETE' });
  if (!res.ok) throw await vcsLoginError(res, t`sign-out failed`);
}

// --- landing status (phase 7) ---

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/landing/refresh — read the phase's
 * PR/MR status now (the manual twin of the daemon's status poller) and return
 * the phase's landing after the read: the stored `prStatus`, and `merged` +
 * `landedAt` when the change request landed. Throws LandError: 404 unknown
 * phase, 409 `no-change-request` (nothing opened yet), 422 with a manual
 * `hint` when the code host could not be asked (`code` is
 * PhaseLandingRefreshErrorCode).
 */
export async function refreshPhaseLanding(taskId: number, phaseId: number): Promise<PhaseLandResponse['landing']> {
  if (MOCK) return mockApi.refreshPhaseLanding(taskId, phaseId);
  const res = await apiFetch(`/api/epics/${String(taskId)}/phases/${String(phaseId)}/landing/refresh`, {
    method: 'POST',
  });
  if (!res.ok) throw await landError(res, t`refresh failed`);
  return (await res.json()) as PhaseLandResponse['landing'];
}
