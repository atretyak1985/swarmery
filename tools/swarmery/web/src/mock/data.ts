// Offline fixture data for VITE_MOCK=1 — mirrors the shapes the Go daemon
// serves (frozen contract in ../api/types.ts) and the stories in
// testdata/fixtures/*.jsonl (simple, tool-heavy, and subagent sessions).

import type {
  BoardColumn,
  CheckCheckout,
  ProjectCheckout,
  ProjectFastForwardResult,
  BoardTask,
  DispatchStatus,
  DocDetail,
  DocMeta,
  DuplicatePlaybookResponse,
  Epic,
  EpicPhase,
  Event,
  FileChange,
  ForecastLint,
  HealthResponse,
  NeedsYouItem,
  NeedsYouResponse,
  PermissionRequest,
  GuardSummary,
  PhaseBlocker,
  PhaseDiagnosis,
  PhaseForecast,
  PhaseFiles,
  PhaseLanding,
  PhaseLandRequest,
  PhaseLandResponse,
  OrphanLandResponse,
  PhaseReview,
  PhaseState,
  PhaseStateBlocker,
  PhaseSurprise,
  PlanCritique,
  PlanDoc,
  PlanFilesList,
  Playbook,
  PlanRevision,
  PlanningQuestion,
  PlanningStart,
  PlanningCost,
  PlanningStatus,
  PlanningSummary,
  PlanningTurn,
  Project,
  ProjectComponents,
  ProjectDetail,
  ProjectHealth,
  ProjectPluginsResponse,
  ProviderTerms,
  ContextHogsReport,
  Session,
  SessionDetail,
  SessionHandoffRequest,
  SessionHandoffResponse,
  SessionsResponse,
  StatsOverview,
  StatsSeriesPoint,
  StatsToday,
  TaskDetail,
  TaskSummary,
  Turn,
  VcsInfo,
  VcsLoginPoll,
  VcsLoginStart,
  VcsTokenResult,
} from '../api/types';
import type {
  Account,
  SwarmClaims,
  SwarmMessage,
  AccountBinding,
  AccountsResponse,
  AdviseStats,
  AnalyticsDimension,
  AnalyticsMetric,
  ArchitectureProject,
  AutonomyResp,
  BreakdownResp,
  ConnectorsResponse,
  DurationsResp,
  ErrorsResp,
  FunnelResp,
  MatrixResp,
  MemoryConsolidateResp,
  MemoryFileContent,
  MemoryLintReport,
  MemoryListResp,
  PlaybookRollup,
  ProductivityResp,
  ProvisionResponse,
  Recommendation,
  RecommendationsResp,
  RemoveAccountResponse,
  RetroAgentsResp,
  RetroFrictionResp,
  RetroLessonGroupsResp,
  RetroLessonsResp,
  RetroTasksResp,
  Routine,
  RoutineInput,
  RoutineRun,
  SkillsResp,
  TimeseriesResp,
  ToolsResp,
  ToolsResponse,
  UsageResp,
} from '../api/types';
import { addDays, isoDay, parseDay } from '../lib/format';
import { mockApprovalsList, mockResolveApproval } from './approvals';
import {
  mockAutonomy,
  mockBreakdown,
  mockDurations,
  mockErrorGroups,
  mockFunnel,
  mockMatrix,
  mockPlaybookStats,
  mockProductivity,
  mockSkillStats,
  mockTimeseries,
  mockToolStats,
  mockUsage,
} from './analytics';

interface AnalyticsRangeArg {
  from?: string;
  to?: string;
}

const now = Date.now();
const iso = (msAgo: number): string => new Date(now - msAgo).toISOString();
const MIN = 60_000;

const swarmeryMarketplace = 'atretyak1985/swarmery';

export const mockProjects: Project[] = [
  {
    id: 1,
    path: '/Users/user/work/orders-api',
    slug: 'orders-api',
    name: 'Orders API',
    firstSeen: iso(30 * 24 * 60 * MIN),
    lastActivity: iso(2 * MIN),
    archived: false,
    pinned: true,
    isSystem: false,
    tags: ['backend', 'billing'],
    sessions: 41,
    tokens: 4_820_000,
    costUsd: 18.42,
    plugin: { managed: true, packs: ['iot-pack'], marketplace: swarmeryMarketplace, underOnboardRoot: true },
    onboarded: true,
  },
  {
    id: 2,
    path: '/Users/user/work/example-app',
    slug: 'example-app',
    name: 'Example App',
    firstSeen: iso(21 * 24 * 60 * MIN),
    lastActivity: iso(6 * MIN),
    archived: false,
    pinned: false,
    isSystem: false,
    tags: ['frontend'],
    sessions: 27,
    tokens: 2_310_000,
    costUsd: 9.07,
    plugin: { managed: true, packs: [], marketplace: swarmeryMarketplace, underOnboardRoot: true },
    onboarded: true,
  },
  {
    id: 3,
    path: '/Users/user/work/swarmery',
    slug: 'swarmery',
    name: 'Swarmery',
    firstSeen: iso(9 * 24 * 60 * MIN),
    lastActivity: iso(4 * MIN),
    archived: false,
    pinned: false,
    isSystem: false,
    tags: [],
    sessions: 18,
    tokens: 1_540_000,
    costUsd: 6.13,
    plugin: { managed: true, packs: [], marketplace: swarmeryMarketplace, underOnboardRoot: false },
    onboarded: true,
  },
  {
    id: 4,
    path: '/Users/user/work/docs-site',
    slug: 'docs-site',
    name: null,
    firstSeen: iso(60 * 24 * 60 * MIN),
    lastActivity: iso(26 * 60 * MIN),
    archived: false,
    pinned: false,
    isSystem: false,
    tags: ['frontend'],
    sessions: 6,
    tokens: null,
    costUsd: null,
    plugin: null,
    onboarded: false,
  },
  {
    id: 5,
    path: '/Users/user/.swarmery',
    slug: 'system',
    name: 'System',
    firstSeen: iso(14 * 24 * 60 * MIN),
    lastActivity: iso(3 * MIN),
    archived: false,
    pinned: false,
    isSystem: true,
    tags: [],
    sessions: 172,
    tokens: 939_000,
    costUsd: 8.43,
    plugin: null,
    onboarded: false,
  },
];

/** A representative handoff brief body for mock mode (session 1). */
const MOCK_HANDOFF_MARKDOWN = `# Handoff: migrate email templates to the provider v2 API

## State
- Done and verified: 6 of 9 templates ported to the v2 payload shape; snapshot tests green.
- In progress: the \`order-confirmation\` template — v2 rejects the legacy \`{{items}}\` loop.

## Files touched
- \`src/email/templates/*.tsx\` — ported to the v2 block schema.
- \`src/email/provider.ts\` — swapped the send call to \`sendV2\`.

## Key decisions
- Keep the legacy \`v1\` sender behind a flag until all templates land — do not delete it yet.
- v2 requires explicit \`locale\`; default to \`en\` when the order has none.

## Next step
- Fix \`order-confirmation\`: replace the \`{{items}}\` loop with a v2 \`repeat\` block. Start from \`src/email/templates/order-confirmation.tsx:42\`.

## Verification
- \`npm run test -- email\`
- \`npm run typecheck\`
`;

export const mockSessions: Session[] = [
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 1,
    projectId: 1,
    projectSlug: 'orders-api',
    projectName: 'Orders API',
    sessionUuid: 'a3f2b8c1-4d5e-4f60-8a71-b2c3d4e5f601',
    model: 'claude-fable-5',
    gitBranch: 'feat/templates-v2',
    cwd: '/Users/user/work/orders-api',
    status: 'active',
    startedAt: iso(18 * MIN),
    endedAt: null,
    title: 'Migrate email templates to the provider v2 API',
    source: 'jsonl',
    tokens: 412_000,
    costUsd: 0.84,
    contextTokens: 184_000,
    taskId: 1,
    taskExternalId: '2026-07-10-email-templates-v2',
    taskLinkSource: 'explicit',
    taskConfidence: null,
    handoff: {
      path: '/Users/user/.swarmery/handoffs/a3f2b8c1-4d5e-4f60-8a71-b2c3d4e5f601.md',
      createdAt: iso(4 * MIN),
      contextTokens: 182_000,
    },
  },
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 2,
    projectId: 2,
    projectSlug: 'example-app',
    projectName: 'Example App',
    sessionUuid: 'e1f2a3b4-c5d6-4e7f-8091-a2b3c4d5e6f7',
    model: 'claude-fable-5',
    gitBranch: 'main',
    cwd: '/Users/user/work/example-app',
    status: 'active',
    startedAt: iso(6 * MIN),
    endedAt: null,
    title: 'Analyze the agent system and summarize orchestration',
    source: 'jsonl',
    tokens: 141_000,
    costUsd: 0.34,
    account: 'nabu-org',
    // The swarmery link mod reporting live (migration 0107): the mod's
    // per-process cost sits > 10 % above the pricing table, so the chip shows
    // the divergence highlight.
    link: {
      status: 'working',
      seenAt: iso(20 * 1000),
      live: true,
      contextPct: 78,
      rateLimits: [
        { kind: 'five_hour', percentUsed: 64, resetsAt: new Date(Date.now() + 3 * 60 * MIN).toISOString() },
        { kind: 'seven_day', percentUsed: 21.5, resetsAt: new Date(Date.now() + 4 * 24 * 60 * MIN).toISOString() },
      ],
      costUsd: 0.41,
      controllable: true,
    },
  },
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 3,
    projectId: 3,
    projectSlug: 'swarmery',
    projectName: 'Swarmery',
    sessionUuid: '9c11d2e3-f4a5-4b6c-8d7e-90f1a2b3c4d5',
    model: 'claude-fable-5',
    gitBranch: 'feat/swarmery-ingest',
    cwd: '/Users/user/work/swarmery',
    status: 'waiting_approval',
    startedAt: iso(52 * MIN),
    endedAt: null,
    title: 'Agent A: fsnotify watcher + offsets',
    source: 'both',
    tokens: 96_000,
    costUsd: 0.41,
    taskId: 2,
    taskExternalId: '2026-07-08-swarmery-control-plane',
    taskLinkSource: 'heuristic',
    taskConfidence: 0.92,
  },
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 4,
    projectId: 1,
    projectSlug: 'orders-api',
    projectName: 'Orders API',
    sessionUuid: 'b4c5d6e7-f8a9-4b0c-8d1e-2f3a4b5c6d7e',
    model: 'claude-fable-5',
    gitBranch: 'main',
    cwd: '/Users/user/work/orders-api',
    status: 'idle',
    startedAt: iso(95 * MIN),
    endedAt: null,
    title: 'Investigate flaky pagination test',
    source: 'jsonl',
    tokens: 60_000,
    costUsd: 0.11,
  },
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 5,
    projectId: 1,
    projectSlug: 'orders-api',
    projectName: 'Orders API',
    sessionUuid: 'c5d6e7f8-a9b0-4c1d-8e2f-3a4b5c6d7e8f',
    model: 'claude-fable-5',
    gitBranch: 'fix/vendor-pagination',
    cwd: '/Users/user/work/orders-api',
    status: 'completed',
    startedAt: iso(3 * 60 * MIN),
    endedAt: iso(139 * MIN),
    title: 'Fix pagination in the vendor portal',
    source: 'jsonl',
    tokens: 220_000,
    costUsd: 0.52,
    taskId: 3,
    taskExternalId: '2026-07-09-vendor-pagination-fix',
    taskLinkSource: 'heuristic',
    taskConfidence: 0.74,
  },
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 6,
    projectId: 4,
    projectSlug: 'docs-site',
    projectName: null,
    sessionUuid: 'd6e7f8a9-b0c1-4d2e-8f3a-4b5c6d7e8f90',
    model: 'claude-fable-5',
    gitBranch: 'main',
    cwd: '/Users/user/work/docs-site',
    status: 'completed',
    startedAt: iso(6 * 60 * MIN),
    endedAt: iso(5 * 60 * MIN),
    title: 'Regenerate API reference pages',
    source: 'jsonl',
    tokens: 88_000,
    costUsd: 0.19,
  },
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 7,
    projectId: 2,
    projectSlug: 'example-app',
    projectName: 'Example App',
    sessionUuid: 'e7f8a9b0-c1d2-4e3f-8a4b-5c6d7e8f9012',
    model: 'claude-fable-5',
    gitBranch: 'chore/deps',
    cwd: '/Users/user/work/example-app',
    status: 'killed',
    startedAt: iso(26 * 60 * MIN),
    endedAt: iso(25 * 60 * MIN),
    title: 'Bulk dependency upgrade',
    source: 'hook',
    tokens: null,
    costUsd: null,
    // A second mod-linked session in project 2, so the swarm panel has a
    // recipient and the claims below can conflict.
    link: {
      status: 'waiting',
      seenAt: iso(40 * 1000),
      live: true,
      contextPct: 31,
      rateLimits: [],
      costUsd: null,
      controllable: true,
    },
  },
  // Mockup harness (plan 001 phase 8): the "Plans in specs" fixture's three
  // runs — tests-first, then implement (continued), then the live run the
  // Overview tab's pipeline strip points at.
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 9200,
    projectId: 3,
    projectSlug: 'swarmery',
    projectName: 'Swarmery',
    sessionUuid: 'mock-run-specs-a',
    model: 'claude-sonnet-5',
    gitBranch: 'swarm/phase-13',
    cwd: '/Users/user/work/swarmery',
    status: 'completed',
    startedAt: iso(90 * MIN),
    endedAt: iso(84 * MIN),
    title: 'Tests first: renumber + mirror tests',
    source: 'jsonl',
    tokens: 58_000,
    costUsd: 0.4,
    planGroup: { taskId: 7012, title: 'Plans in specs', role: 'phase', phaseId: 13, phaseSeq: 13, phaseName: 'Перенесення планів у specs/' },
  },
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 9201,
    projectId: 3,
    projectSlug: 'swarmery',
    projectName: 'Swarmery',
    sessionUuid: 'mock-run-specs-b',
    model: 'claude-opus-5',
    gitBranch: 'swarm/phase-13',
    cwd: '/Users/user/work/swarmery',
    status: 'completed',
    startedAt: iso(83 * MIN),
    endedAt: iso(74 * MIN),
    title: 'Implement: renumber + mirror (continued)',
    source: 'jsonl',
    tokens: 121_000,
    costUsd: 0.9,
    planGroup: { taskId: 7012, title: 'Plans in specs', role: 'phase', phaseId: 13, phaseSeq: 13, phaseName: 'Перенесення планів у specs/' },
  },
  {
    modelLast: null,
    modelChanged: false,
    modelFellBack: false,
    id: 9202,
    projectId: 3,
    projectSlug: 'swarmery',
    projectName: 'Swarmery',
    sessionUuid: 'mock-run-specs-c',
    model: 'claude-opus-5',
    gitBranch: 'swarm/phase-13',
    cwd: '/Users/user/work/swarmery',
    status: 'active',
    startedAt: iso(25 * MIN),
    endedAt: null,
    title: 'Implement: renumber + mirror (live)',
    source: 'jsonl',
    tokens: 94_000,
    costUsd: 0.62,
    planGroup: { taskId: 7012, title: 'Plans in specs', role: 'phase', phaseId: 13, phaseSeq: 13, phaseName: 'Перенесення планів у specs/' },
  },
];

// Swarm demo (phase 6): sessions 2 and 7 (project 2) talk and both claim one file.
const SWARM_A = { id: 2, uuid: 'e1f2a3b4-c5d6-4e7f-8091-a2b3c4d5e6f7', title: 'Analyze the agent system and summarize orchestration' };
const SWARM_B = { id: 7, uuid: 'e7f8a9b0-c1d2-4e3f-8a4b-5c6d7e8f9012', title: 'Bulk dependency upgrade' };

const mockSwarmMessages: SwarmMessage[] = [
  {
    id: 4,
    kind: 'dashboard',
    fromSession: SWARM_A,
    toSession: null,
    toAddress: 'ghost-session',
    // i18n-ignore — demo fixture (VITE_MOCK): a sample message body, not UI copy
    body: 'Please hold off on the lockfile until I merge.',
    truncated: false,
    origin: 'plugin',
    at: iso(2 * MIN),
    delivered: false,
    // i18n-ignore — demo fixture (VITE_MOCK): the mod's reason string (protocol)
    reason: 'undeliverable: no such session',
  },
  {
    id: 3,
    kind: 'receive',
    fromSession: SWARM_A,
    toSession: SWARM_B,
    toAddress: null,
    // i18n-ignore — demo fixture (VITE_MOCK): a sample message body, not UI copy
    body: 'Rebase on main before touching package.json.',
    truncated: false,
    origin: 'peer',
    at: iso(9 * MIN),
    delivered: null,
    reason: null,
  },
  {
    id: 2,
    kind: 'send',
    fromSession: SWARM_A,
    toSession: SWARM_B,
    toAddress: SWARM_B.uuid,
    // i18n-ignore — demo fixture (VITE_MOCK): a sample message body, not UI copy
    body: 'Rebase on main before touching package.json.',
    truncated: false,
    origin: 'model',
    at: iso(9 * MIN + 1000),
    delivered: true,
    reason: null,
  },
  {
    id: 1,
    kind: 'send',
    fromSession: SWARM_B,
    toSession: SWARM_A,
    toAddress: SWARM_A.uuid,
    // i18n-ignore — demo fixture (VITE_MOCK): a sample message body, not UI copy
    body: 'Which of the two dependency bumps is yours? '.repeat(3),
    truncated: true,
    origin: 'model',
    at: iso(20 * MIN),
    delivered: null,
    reason: null,
  },
];

const mockSwarmClaims: SwarmClaims = {
  claims: [
    { sessionId: 2, sessionUuid: SWARM_A.uuid, path: '/Users/user/work/example-app/package.json', claimedAt: iso(4 * MIN) },
    { sessionId: 7, sessionUuid: SWARM_B.uuid, path: '/Users/user/work/example-app/package.json', claimedAt: iso(3 * MIN) },
    { sessionId: 2, sessionUuid: SWARM_A.uuid, path: '/Users/user/work/example-app/src/main.ts', claimedAt: iso(1 * MIN) },
  ],
  conflicts: [
    {
      path: '/Users/user/work/example-app/package.json',
      sessions: [
        { sessionId: 2, sessionUuid: SWARM_A.uuid },
        { sessionId: 7, sessionUuid: SWARM_B.uuid },
      ],
    },
  ],
};

export const mockStatsToday: StatsToday = {
  sessions: 14,
  active: 2,
  tokens_in: 1_240_000,
  tokens_out: 860_000,
  cost_usd: 4.87,
  errors: 3,
  tests_passed: 212,
  tests_failed: 0,
  tests_skipped: 0,
};

// --- /api/health --------------------------------------------------------------

export const mockHealth: HealthResponse = {
  status: 'ok',
  version: '0.3.0',
  build: '0.3.0-15-g41157a8',
  db_size_bytes: 18_874_368,
  watching: true,
};

// --- /api/stats/overview?day= --------------------------------------------------
// Deterministic per-day pseudo-values so the day navigator shows believable,
// stable variation; "today" mirrors mockStatsToday.

interface DayFacts {
  sessions: number;
  tokens: number;
  cost: number;
  errors: number;
}

/** offset = days before today (0 = today). Stable across reloads within a day. */
function dayFacts(offset: number): DayFacts {
  if (offset === 0) return { sessions: 14, tokens: 2_100_000, cost: 4.87, errors: 3 };
  const r = (salt: number): number => {
    const x = Math.sin(offset * 12.9898 + salt * 78.233) * 43758.5453;
    return x - Math.floor(x);
  };
  return {
    sessions: 2 + Math.floor(r(1) * 9),
    tokens: 150_000 + Math.floor(r(2) * 900_000),
    cost: Math.round((3 + r(3) * 42) * 100) / 100,
    errors: Math.floor(r(4) * 20),
  };
}

function offsetOf(day: string): number {
  const today = parseDay(isoDay());
  const target = parseDay(day);
  const diff = Math.round((today.getTime() - target.getTime()) / 86_400_000);
  return Math.min(Math.max(diff, 0), 60);
}

export function mockStatsOverview(day: string): StatsOverview {
  const offset = offsetOf(day);
  const requested = addDays(isoDay(), -offset); // normalized day key
  const facts = dayFacts(offset);
  const isToday = offset === 0;

  const series: StatsSeriesPoint[] = [];
  for (let i = 13; i >= 0; i -= 1) {
    const o = offset + i;
    const f = dayFacts(o);
    series.push({
      day: addDays(requested, -i),
      sessions: f.sessions,
      tokens: f.tokens,
      cost_usd: f.cost,
      errors: f.errors,
    });
  }

  // Split errors/cost/sessions across the fixture projects & models, keeping
  // the rail rows consistent with the headline numbers.
  const slugs = mockProjects.map((p) => ({ slug: p.slug, name: p.name }));
  const errorRows: StatsOverview['errors_by_project'] = [];
  let errorsLeft = facts.errors;
  for (const [i, p] of slugs.entries()) {
    if (errorsLeft <= 0) break;
    const take = i === slugs.length - 1 ? errorsLeft : Math.ceil(errorsLeft / 2);
    errorRows.push({ slug: p.slug, name: p.name, errors: take });
    errorsLeft -= take;
  }

  const fableShare = Math.round(facts.cost * 0.77 * 100) / 100;
  const opusShare = Math.round((facts.cost - fableShare) * 100) / 100;
  const costRows: StatsOverview['cost_by_model'] = [{ model: 'claude-fable-5', cost_usd: fableShare }];
  if (opusShare > 0) costRows.push({ model: 'claude-opus-5', cost_usd: opusShare });

  const projectRows: StatsOverview['projects'] = [];
  let sessionsLeft = facts.sessions;
  for (const [i, p] of slugs.entries()) {
    if (sessionsLeft <= 0) break;
    const take = i === slugs.length - 1 ? sessionsLeft : Math.ceil(sessionsLeft / 2);
    projectRows.push({ slug: p.slug, name: p.name, sessions: take });
    sessionsLeft -= take;
  }

  return {
    day: requested,
    sessions: facts.sessions,
    active: isToday ? 2 : 0,
    waiting_approval: isToday ? 1 : 0,
    tokens_in: Math.round(facts.tokens * 0.6),
    tokens_out: facts.tokens - Math.round(facts.tokens * 0.6),
    cost_usd: facts.cost,
    errors: facts.errors,
    series,
    errors_by_project: errorRows,
    cost_by_model: costRows,
    projects: projectRows,
    // Test signal only for "today" so past days demo the degraded Quality tile.
    ...(isToday ? { tests_passed: 212, tests_failed: 0, tests_skipped: 0 } : {}),
  };
}

// --- /api/docs -----------------------------------------------------------------
// Trimmed versions of the real swarmery/docs/*.md so the Docs screen demos
// headings, lists, a pipe table, and a code fence offline.

const onboardingMd = `# Onboarding a project onto swarmery

## The one-command way

From the new project's root:

\`\`\`bash
bash <swarmery-repo>/scripts/init.sh <project-slug> [pack ...]
# e.g.  bash /path/to/swarmery/scripts/init.sh my-shop web-pack
\`\`\`

It scaffolds \`.claude/settings.json\` (marketplace + core + chosen packs + env + safety denies), a \`.claude/project.json\` skeleton (fill the TODOs), and the workspace namespace. Then start a fresh session and accept the trust prompt. Idempotent — existing files are never overwritten.

**Packs:** \`uav-pack\` (drones/telemetry) · \`iot-pack\` (devices/BLE) · \`web-pack\` (SEO/i18n/CRO) · \`infra-pack\` (k8s/Helm/GitOps).

## The payoff test (prove porting is dead)

1. Bump \`plugins/core\` minor version; push.
2. In each consumer: \`/plugin update\`.
3. Confirm the change lands in every project with **zero per-project file copying**.

This is the whole reason swarmery exists — verify it explicitly once ≥2 consumers are live.`;

const extendingMd = `# Extending swarmery: where project-specific things live

swarmery is **one global system + a thin native overlay per project** — never a separate "sub-agent-system" inside a project. On a name collision the project-local component wins (native base + overlay).

## Decision tree for every new skill / agent / command / template / script

| The thing is… | It goes to… |
|---|---|
| useful to any project | \`plugins/core\` (bump semver → consumers adopt via \`/plugin update\`) |
| useful to ≥2 projects of one domain | the domain pack (\`uav-pack\` / \`iot-pack\` / \`web-pack\`) |
| unique to one project | **the project's own** \`.claude/{agents,skills,commands,templates}/\` |
| configuration, not logic | the project's \`.claude/project.json\` |

## The graduation rule (flow goes UP only)

New things are born **project-local**. When a **second** project needs the same thing, promote it to a pack; when every project needs it, promote to core. Never copy downward — copying framework files into projects recreates the fork-and-sync rot this repo exists to eliminate.

Promotion checklist:

1. De-flavor it (see \`docs/NEUTRALITY.md\`) — values move to \`project.json\` reads.
2. Move the file into the pack/core; bump that plugin's semver.
3. Delete the project-local copy in the consumer that donated it.`;

const neutralityMd = `# Vendor neutrality policy

\`plugins/**\` must contain **zero** project-specific tokens — no company/product names, no internal repo names, no environment aliases, no cloud regions. Per-project flavor lives in each consumer's \`.claude/project.json\` (schema: \`overlays/_schema/project.schema.json\`; sample: \`overlays/example/\`) and is read at **runtime** by core agents, skills, and hooks.

## Rules

- **Brand tokens** (project/company identity, internal infra names) — forbidden everywhere in \`plugins/**\`.
- **Domain vocabulary** (e.g. drones for \`uav-pack\`, wearables for \`iot-pack\`) — legitimate *inside its own domain pack*, forbidden in \`core\`.
- Scripts/hooks read \`\${CLAUDE_PROJECT_DIR}/.claude/project.json\`; never default to a hard-coded path.
- Prose examples use neutral placeholders (\`apps/<mainApp>\`, \`<device>\`, \`<envAlias>\`) or neutral example domains (\`orders/line-items\`, \`pipelines/job_runs\`).
- Frontmatter identity is \`swarmery-core\`.

## Checking

\`scripts/scan-flavor.sh\` greps \`plugins/**\` for your token patterns:

\`\`\`bash
# Put your (private) token regexes next to the repo or in the env:
echo 'mycompany|my-app|my-env-alias' > .flavor-tokens          # brand family (gitignored)
echo 'my-domain-noun' > .flavor-tokens-domain                  # domain family (gitignored)
bash scripts/scan-flavor.sh                                    # target: 0 occurrences
\`\`\`

Without those files the script falls back to a small example pattern — replace it with your own. Consumers should run this as a CI ratchet: the count must never increase.`;

// Trimmed stand-in for tools/swarmery/docs/concepts.md. Every <Explain> popover
// deep-links to /docs/concepts#<anchor>, so without an entry here "Read more →"
// dead-ends in an ErrorBox under VITE_MOCK=1 — the mode scripts/screenshot.mjs
// drives. Headings must keep slugifying to the registry's doc.anchor values.
const conceptsMd = `# Concepts

What the dashboard's vocabulary means, and what to do about each thing. \`?\` marks reference
material; \`!\` marks a state asking you to do something.

## Handoff

The daemon pre-wrote a continuation brief because this session crossed 150k tokens of context. A
parachute, not an alarm: read it, copy the resume command, start fresh.

## Context footprint

How full the window was on the newest assistant turn. Amber at 150k, red at 300k.

## Orphaned / dead

Nothing is advancing this session. Reattach if its terminal is still open; otherwise close the row
out with whichever control it offers.

## Stop vs Kill

Both send SIGTERM and escalate. What differs is the status recorded: completed is revertible,
killed is terminal.

## Attach / Detach

Attach wires a project into swarmery; detach unwires it. Both preview every file they would change
before writing anything.

## Session outcome

Your verdict on a finished session — success, fail, or abandoned. Set by hand, never inferred.

## Playbooks

An ordered chain of stages, each run as its own headless pass, all sharing the task's one worktree.

## Verify level

How hard the trajectory verifier judges a stage: strict, normal, or off. "off" means nobody looked.

## Task worktree

One git worktree per board task, on its own swarm/<task-id> branch.

## Planning Mode

A headless planner interviews you one question at a time and writes a phased plan into the private
workspace.
`;

export const mockDocs: DocDetail[] = [
  // Mock mode serves no translations, so every doc is the English original —
  // which also demos the "not translated yet" note under a Ukrainian UI.
  { slug: 'onboarding', title: 'Onboarding', file: 'ONBOARDING.md', lang: 'en', markdown: onboardingMd },
  { slug: 'concepts', title: 'Concepts', file: 'concepts.md', lang: 'en', markdown: conceptsMd },
  { slug: 'extending', title: 'Extending', file: 'EXTENDING.md', lang: 'en', markdown: extendingMd },
  { slug: 'neutrality', title: 'Neutrality', file: 'NEUTRALITY.md', lang: 'en', markdown: neutralityMd },
];

// --- Session 1 detail: the subagent showcase (mirrors subagent-session.jsonl)

const s1AssistantText = `I'll port both templates to the provider v2 API. Here's the plan:

## What changed in v2

- **Single template document** per template — locales render from one doc instead of a part per locale
- \`CreateTemplate\` is replaced by \`CreateEmailTemplate\` with a typed request
- Old v1 template names remain valid as *aliases* until the next release

I delegated the port to the **backend-tests** agent. The first test run failed:

\`\`\`
FAIL: TestRenderOrderConfirmation — missing field .VendorName (exit 1)
\`\`\`

The v2 request schema requires \`VendorName\` on order events; the fixture predates the field. After adding it to \`providerv2.go\` the suite is green:

1. \`internal/mail/providerv2.go\` — new v2 client wrapper (+70 −1)
2. \`internal/mail/templates.go\` — locale loop replaced with one template doc (+18 −41)
3. \`internal/mail/render_test.go\` — vendor-name assertion (+12 −3)

Backwards compatibility is preserved: old event payloads without \`VendorName\` fall back to the account display name, so nothing breaks for queued v1 events.

Ready for the full suite whenever you are.`;

const s1Turns: Turn[] = [
  {
    stopReason: null,
    id: 11,
    seq: 1,
    role: 'user',
    messageId: null,
    model: null,
    startedAt: iso(18 * MIN),
    endedAt: iso(18 * MIN),
    tokensIn: null,
    tokensOut: null,
    tokensCacheRead: null,
    tokensCacheWrite: null,
    costUsd: null,
    text: 'Port the order-confirmation and vendor-notify templates to the provider v2 API. Keep backwards compatibility with old event payloads.',
  },
  {
    stopReason: null,
    id: 12,
    seq: 2,
    role: 'assistant',
    model: 'claude-fable-5',
    messageId: 'msg_01AAAAAAAAAAAAAAAAAAAA0001',
    startedAt: iso(18 * MIN - 4000),
    endedAt: iso(9 * MIN),
    tokensIn: 284_000,
    tokensOut: 41_000,
    tokensCacheRead: 220_000,
    tokensCacheWrite: 18_000,
    costUsd: 0.61,
    text: s1AssistantText,
  },
  {
    stopReason: null,
    id: 13,
    seq: 3,
    role: 'user',
    messageId: null,
    model: null,
    startedAt: iso(8 * MIN),
    endedAt: iso(8 * MIN),
    tokensIn: null,
    tokensOut: null,
    tokensCacheRead: null,
    tokensCacheWrite: null,
    costUsd: null,
    text: 'Looks good — run the full suite and commit.',
  },
  {
    stopReason: null,
    id: 14,
    seq: 4,
    role: 'assistant',
    model: 'claude-fable-5',
    messageId: 'msg_01AAAAAAAAAAAAAAAAAAAA0002',
    startedAt: iso(8 * MIN - 3000),
    endedAt: null,
    tokensIn: 74_000,
    tokensOut: 13_000,
    tokensCacheRead: 61_000,
    tokensCacheWrite: 4_000,
    costUsd: 0.23,
    // No prose yet (running turn) — the Chat tab shows only the tool one-liner.
    text: null,
  },
];

const s1Events: Event[] = [
  {
    id: 100,
    turnId: 11,
    ts: iso(18 * MIN),
    type: 'user_prompt',
    toolName: null,
    parentEventId: null,
    status: null,
    durationMs: null,
    payload: {
      text: 'Port the order-confirmation and vendor-notify templates to the provider v2 API. Keep backwards compatibility with old event payloads.',
    },
  },
  {
    id: 101,
    turnId: 12,
    ts: iso(17.6 * MIN),
    type: 'tool_call',
    toolName: 'Read',
    parentEventId: null,
    status: 'ok',
    durationMs: 300,
    payload: { file_path: 'internal/mail/templates.go' },
  },
  {
    id: 102,
    turnId: 12,
    ts: iso(17.2 * MIN),
    type: 'tool_call',
    toolName: 'Grep',
    parentEventId: null,
    status: 'ok',
    durationMs: 200,
    payload: { pattern: '"CreateTemplate" — 7 matches in 3 files' },
  },
  {
    id: 103,
    turnId: 12,
    ts: iso(17 * MIN),
    type: 'subagent_start',
    toolName: 'Agent',
    parentEventId: null,
    status: 'ok',
    durationMs: null,
    payload: {
      subagent_type: 'backend-tests',
      description: 'Port template rendering to provider v2 and make the mail tests pass',
    },
  },
  {
    id: 104,
    turnId: 12,
    ts: iso(16.6 * MIN),
    type: 'tool_call',
    toolName: 'Edit',
    parentEventId: 103,
    status: 'ok',
    durationMs: 1100,
    payload: { file_path: 'internal/mail/providerv2.go · +64 −0' },
  },
  {
    id: 105,
    turnId: 12,
    ts: iso(15.4 * MIN),
    type: 'tool_call',
    toolName: 'Edit',
    parentEventId: 103,
    status: 'ok',
    durationMs: 900,
    payload: { file_path: 'internal/mail/templates.go · +18 −41' },
  },
  {
    id: 106,
    turnId: 12,
    ts: iso(14.8 * MIN),
    type: 'tool_call',
    toolName: 'Bash',
    parentEventId: 103,
    status: 'error',
    durationMs: 8400,
    payload: {
      command: 'go test ./internal/mail/...',
      error: 'FAIL: TestRenderOrderConfirmation — missing field .VendorName (exit 1)',
    },
  },
  {
    id: 107,
    turnId: 12,
    ts: iso(13.9 * MIN),
    type: 'tool_call',
    toolName: 'Edit',
    parentEventId: 103,
    status: 'ok',
    durationMs: 700,
    payload: { file_path: 'internal/mail/providerv2.go · +6 −1' },
  },
  {
    id: 108,
    turnId: 12,
    ts: iso(13.2 * MIN),
    type: 'tool_call',
    toolName: 'Bash',
    parentEventId: 103,
    status: 'ok',
    durationMs: 7900,
    payload: { command: 'go test ./internal/mail/... — PASS (14 tests)' },
  },
  {
    id: 109,
    turnId: 12,
    ts: iso(12.8 * MIN),
    type: 'subagent_stop',
    toolName: 'Agent',
    parentEventId: 103,
    status: 'ok',
    durationMs: 252_000,
    payload: { agentType: 'backend-tests', tokens: 96_000, result: 'mail tests green' },
  },
  {
    id: 110,
    turnId: 12,
    ts: iso(12 * MIN),
    type: 'skill_use',
    toolName: 'Skill',
    parentEventId: null,
    status: 'ok',
    durationMs: 31_000,
    payload: {
      input: { skill: 'code-review-checklist' },
      result: { commandName: 'code-review-checklist', success: true },
    },
  },
  {
    id: 111,
    turnId: 12,
    ts: iso(10 * MIN),
    type: 'file_change',
    toolName: 'Edit',
    parentEventId: null,
    status: 'ok',
    durationMs: 600,
    payload: { file_path: 'internal/mail/render_test.go · +12 −3' },
  },
  {
    id: 112,
    turnId: 13,
    ts: iso(8 * MIN),
    type: 'user_prompt',
    toolName: null,
    parentEventId: null,
    status: null,
    durationMs: null,
    payload: { text: 'Looks good — run the full suite and commit.' },
  },
  {
    id: 113,
    turnId: 14,
    ts: iso(7.5 * MIN),
    type: 'test_run',
    toolName: 'Bash',
    parentEventId: null,
    status: 'ok',
    durationMs: 41_000,
    payload: { command: 'go test ./... — PASS (212 tests)' },
  },
  {
    id: 114,
    turnId: 14,
    ts: iso(6 * MIN),
    type: 'commit',
    toolName: 'Bash',
    parentEventId: null,
    status: 'ok',
    durationMs: 900,
    payload: { message: 'feat(mail): port templates to provider v2 API' },
  },
  {
    id: 115,
    turnId: 14,
    ts: iso(2 * MIN),
    type: 'permission_request',
    toolName: 'Bash',
    parentEventId: null,
    status: null,
    durationMs: null,
    payload: { command: 'cloud mail delete-template --name order-v1 — awaiting decision' },
  },
];

const s1FileChanges: FileChange[] = [
  {
    id: 1,
    eventId: 104,
    filePath: 'internal/mail/providerv2.go',
    changeType: 'create',
    additions: 70,
    deletions: 1,
    diff: `@@ -12,7 +12,11 @@ func (c *Client) Render(
 	ctx := req.Context()
-	out, err := c.legacy.CreateTemplate(ctx, in)
+	out, err := c.v2.CreateEmailTemplate(ctx, &v2in)
+	if err != nil {
+		return fmt.Errorf("provider v2 template: %w", err)
+	}
 	return c.render(out)`,
    outOfScope: false,
  },
  {
    id: 2,
    eventId: 105,
    filePath: 'internal/mail/templates.go',
    changeType: 'edit',
    additions: 18,
    deletions: 41,
    diff: `@@ -3,9 +3,8 @@ package mail
 import (
-	legacy "provider/sdk/mail"
-	"provider/sdk/mail/types"
+	v2 "provider/sdk/mailv2"
 )
@@ -44,12 +43,6 @@ func loadTemplates() error {
-	// v1 templates required a separate part per locale;
-	// v2 renders locales from one template document.
-	for _, loc := range locales {
-		parts = append(parts, renderPart(loc))
-	}
+	doc := buildTemplateDoc(locales)`,
    outOfScope: false,
  },
  {
    id: 3,
    eventId: 111,
    filePath: 'internal/mail/render_test.go',
    changeType: 'edit',
    additions: 12,
    deletions: 3,
    diff: `@@ -18,6 +18,15 @@ func TestRenderOrderConfirmation(t *testing.T) {
 	ev := fixtureOrderEvent()
+	ev.VendorName = "ACME Corp"
+
+	out, err := c.Render(ctx, "order-confirmation", ev)
+	if err != nil {
+		t.Fatalf("render: %v", err)
+	}
+	if !strings.Contains(out.HTML, ev.VendorName) {
+		t.Errorf("vendor name missing from body")
+	}`,
    outOfScope: false,
  },
  {
    id: 4,
    eventId: 111,
    filePath: 'docs/email-templates.md',
    changeType: 'edit',
    additions: 4,
    deletions: 0,
    diff: `@@ -1,3 +1,7 @@
 # Email templates
+
+Templates are managed through the provider v2 API as of feat/templates-v2.
+Old v1 template names remain as aliases until the next release.`,
    outOfScope: true,
  },
];

// --- Session 2 detail: many agents of one type --------------------------------
// Exercises the aggregated SummaryChips path (>4 agents → "general-purpose ×5"
// with the task descriptions in the native tooltip) and description-first
// subagent headers in the timeline.

const s2Turns: Turn[] = [
  {
    stopReason: null,
    id: 21,
    seq: 1,
    role: 'user',
    messageId: null,
    model: null,
    startedAt: iso(6 * MIN),
    endedAt: iso(6 * MIN),
    tokensIn: null,
    tokensOut: null,
    tokensCacheRead: null,
    tokensCacheWrite: null,
    costUsd: null,
    text: 'Analyze the agent system and summarize orchestration.',
  },
  {
    stopReason: null,
    id: 22,
    seq: 2,
    role: 'assistant',
    model: 'claude-fable-5',
    messageId: 'msg_01AAAAAAAAAAAAAAAAAAAA0003',
    startedAt: iso(6 * MIN - 3000),
    endedAt: null,
    tokensIn: 122_000,
    tokensOut: 19_000,
    tokensCacheRead: 98_000,
    tokensCacheWrite: 6_000,
    costUsd: 0.34,
    text: 'I fanned the analysis out to five *general-purpose* agents, one per subsystem. Early signal: orchestration is **queue-driven** — the planner emits tasks, workers claim them via `claimNextTask()`, and the reviewer gates every merge.',
  },
];

const S2_AGENT_TASKS: readonly string[] = [
  'Agent A: live ingest pipeline',
  'Agent B: session list + filters',
  'Agent C: timeline rendering',
  'Gate 09 checks for branches B and C',
  'Docs sweep: orchestration summary',
];

const s2Events: Event[] = (() => {
  const events: Event[] = [
    {
      id: 200,
      turnId: 21,
      ts: iso(6 * MIN),
      type: 'user_prompt',
      toolName: null,
      parentEventId: null,
      status: null,
      durationMs: null,
      payload: { text: 'Analyze the agent system and summarize orchestration.' },
    },
  ];
  let id = 200;
  S2_AGENT_TASKS.forEach((description, i) => {
    const startId = (id += 1);
    const startedAgo = (5.6 - i * 0.9) * MIN;
    events.push(
      {
        id: startId,
        turnId: 22,
        ts: iso(startedAgo),
        type: 'subagent_start',
        toolName: 'Agent',
        parentEventId: null,
        status: 'ok',
        durationMs: null,
        // Real daemon payload keys: description, prompt, subagent_type, tool_use_id.
        payload: {
          description,
          prompt: `${description} — full task brief`,
          subagent_type: 'general-purpose',
          tool_use_id: `toolu_mock_${String(startId)}`,
        },
      },
      {
        id: (id += 1),
        turnId: 22,
        ts: iso(startedAgo - 0.2 * MIN),
        type: 'tool_call',
        toolName: 'Read',
        parentEventId: startId,
        status: 'ok',
        durationMs: 350,
        payload: { file_path: `internal/orchestrator/part-${String(i + 1)}.go` },
      },
      {
        id: (id += 1),
        turnId: 22,
        ts: iso(startedAgo - 0.7 * MIN),
        type: 'subagent_stop',
        toolName: 'Agent',
        parentEventId: startId,
        status: 'ok',
        durationMs: 42_000,
        payload: { agentType: 'general-purpose', result: 'done' },
      },
    );
  });
  return events;
})();

// --- Simpler details for the remaining sessions ------------------------------

/** Mirror of the backend heuristic: errors a later same-tool success cleared. */
function recoveredOf(events: Event[]): number {
  let n = 0;
  events.forEach((e, i) => {
    if (e.status !== 'error' || e.toolName === null) return;
    if (events.slice(i + 1).some((o) => o.toolName === e.toolName && o.status === 'ok')) n += 1;
  });
  return n;
}

function simpleDetail(session: Session, events: Event[], turns: Turn[]): SessionDetail {
  return { ...session, turns, events, fileChanges: [], recovered: recoveredOf(events) };
}

function promptTurn(id: number, seq: number, ts: string, text: string | null): Turn {
  return {
    stopReason: null,
    id,
    seq,
    role: seq % 2 === 1 ? 'user' : 'assistant',
    messageId: seq % 2 === 0 ? `msg_mock_${id}` : null,
    model: seq % 2 === 0 ? 'claude-fable-5' : null,
    startedAt: ts,
    endedAt: null,
    tokensIn: seq % 2 === 0 ? 52_000 : null,
    tokensOut: seq % 2 === 0 ? 8_000 : null,
    tokensCacheRead: null,
    tokensCacheWrite: null,
    costUsd: seq % 2 === 0 ? 0.11 : null,
    text,
  };
}

function buildDetails(): Map<number, SessionDetail> {
  const details = new Map<number, SessionDetail>();
  const s1 = mockSessions[0];
  if (s1) {
    details.set(1, {
      ...s1,
      turns: s1Turns,
      events: s1Events,
      fileChanges: s1FileChanges,
      recovered: recoveredOf(s1Events),
    });
  }
  const s2 = mockSessions[1];
  if (s2) {
    details.set(2, {
      ...s2,
      turns: s2Turns,
      events: s2Events,
      fileChanges: [],
      recovered: recoveredOf(s2Events),
    });
  }
  let eventId = 500;
  for (const session of mockSessions.slice(2)) {
    const t1 = promptTurn(session.id * 10 + 1, 1, session.startedAt, session.title);
    const t2 = promptTurn(
      session.id * 10 + 2,
      2,
      session.startedAt,
      session.status === 'killed'
        ? null
        : `Starting from \`README.md\` and a quick \`git status\` — I'll report back once I've mapped the task.`,
    );
    const events: Event[] = [
      {
        id: (eventId += 1),
        turnId: t1.id,
        ts: session.startedAt,
        type: 'user_prompt',
        toolName: null,
        parentEventId: null,
        status: null,
        durationMs: null,
        payload: { text: session.title ?? 'untitled prompt' },
      },
      {
        id: (eventId += 1),
        turnId: t2.id,
        ts: session.startedAt,
        type: 'tool_call',
        toolName: 'Read',
        parentEventId: null,
        status: 'ok',
        durationMs: 400,
        payload: { file_path: 'README.md' },
      },
      {
        id: (eventId += 1),
        turnId: t2.id,
        ts: session.startedAt,
        type: 'tool_call',
        toolName: 'Bash',
        parentEventId: null,
        status: session.status === 'killed' ? 'error' : 'ok',
        durationMs: 2400,
        payload:
          session.status === 'killed'
            ? { command: 'npm run build', error: 'session killed by operator during build' }
            : { command: 'git status --short' },
      },
    ];
    if (session.sessionUuid === 'mock-run-specs-c') {
      // The live phase run (plan 001 phase 12 fixture): a steady stream of
      // tool calls since it started, so the Runs tab's activity histogram has
      // a shape to draw — counts per 2-minute bucket, oldest first.
      const perBucket = [2, 3, 5, 2, 5, 7, 4, 6, 3, 6, 5, 7, 5];
      const start = new Date(session.startedAt).getTime();
      perBucket.forEach((count, bucket) => {
        for (let k = 0; k < count; k += 1) {
          events.push({
            id: (eventId += 1),
            turnId: t2.id,
            ts: new Date(start + bucket * 2 * MIN + Math.round(((k + 0.5) / count) * 2 * MIN * 0.9)).toISOString(),
            type: 'tool_call',
            toolName: k % 2 === 0 ? 'Edit' : 'Bash',
            parentEventId: null,
            status: 'ok',
            durationMs: 900,
            payload: {},
          });
        }
      });
      t2.text =
        // i18n-ignore — demo fixture (VITE_MOCK): the agent's last message
        'Output reads well. Small tweak: an already-migrated entry should say where it went. Then the API alias lookup.';
    }
    details.set(session.id, simpleDetail(session, events, [t1, t2]));
  }
  return details;
}

export const mockDetails: Map<number, SessionDetail> = buildDetails();

// --- Phase 3.5: workspaces — tasks (14-day slice + detail) ---------------------

export const mockTasks: TaskSummary[] = [
  {
    id: 1,
    externalId: '2026-07-10-email-templates-v2',
    workspaceSlug: 'orders-api',
    projectSlug: 'orders-api',
    projectName: 'Orders API',
    title: 'Migrate email templates to the provider v2 API',
    status: 'running',
    outcome: 'active',
    startedAt: iso(3 * 24 * 60 * MIN),
    archivedAt: null,
    sessions: 3,
    costUsd: 2.41,
  },
  {
    id: 2,
    externalId: '2026-07-08-swarmery-control-plane',
    workspaceSlug: 'swarmery',
    projectSlug: 'swarmery',
    projectName: 'Swarmery',
    title: 'swarmery control plane MVP',
    status: 'done',
    outcome: 'archived',
    startedAt: iso(5 * 24 * 60 * MIN),
    archivedAt: iso(1 * 24 * 60 * MIN),
    sessions: 5,
    costUsd: 11.06,
  },
  {
    id: 3,
    externalId: '2026-07-09-vendor-pagination-fix',
    workspaceSlug: 'orders-api',
    projectSlug: 'orders-api',
    projectName: 'Orders API',
    title: 'Fix pagination in the vendor portal',
    status: 'done',
    outcome: 'done',
    startedAt: iso(4 * 24 * 60 * MIN),
    archivedAt: null,
    sessions: 1,
    costUsd: 0.52,
  },
  {
    id: 4,
    externalId: '2026-07-11-agent-system-research',
    workspaceSlug: 'example-app',
    projectSlug: 'example-app',
    projectName: 'Example App',
    title: 'agent system research',
    status: 'running',
    outcome: 'active',
    startedAt: iso(2 * 24 * 60 * MIN),
    archivedAt: null,
    sessions: 0,
    costUsd: null,
  },
];

function mockTaskDetail(id: number | string): TaskDetail {
  const summary = mockTasks.find((t) => t.id === id || t.externalId === id);
  if (!summary) throw new Error(`mock: task ${String(id)} not found`);
  const links = mockSessions
    .filter((s) => s.taskId === summary.id)
    .map((s) => ({
      sessionId: s.id,
      sessionUuid: s.sessionUuid,
      title: s.title,
      startedAt: s.startedAt,
      endedAt: s.endedAt,
      linkSource: s.taskLinkSource ?? 'heuristic',
      confidence: s.taskConfidence ?? null,
      costUsd: s.costUsd ?? null,
    }));
  return { ...summary, goal: 'mock goal line from the README card', sessionLinks: links };
}

// --- Fusion phase 1/3: board tasks (demo board for project 3 = swarmery) ------

/** Build one mock board task; unset dispatcher-owned fields default to null/0. */
function boardTask(p: Partial<BoardTask> & Pick<BoardTask, 'id' | 'externalId' | 'title' | 'boardColumn'>): BoardTask {
  return {
    projectId: 3,
    projectSlug: 'swarmery',
    prompt: p.title,
    priority: 'normal',
    status: 'queued',
    paused: false,
    userPaused: false,
    dependencies: [],
    model: null,
    playbook: null,
    fileScope: [],
    labels: [],
    branch: null,
    worktreePath: null,
    startPoint: null,
    dispatchError: null,
    retryCount: 0,
    verifyRetryCount: 0,
    verifyVerdict: null,
    verifyDetail: null,
    resultNote: null,
    agent: null,
    origin: 'manual',
    originSessionId: null,
    source: null,
    staleAfter: null,
    dispatchedPrompt: null,
    pendingApprovalCount: 0,
    planExternalId: null,
    columnMovedAt: iso(30 * MIN),
    createdAt: iso(60 * MIN),
    ...p,
  };
}

/** Mutable in-memory board so create/patch/drag demo interactively (VITE_MOCK). */
let mockBoard: BoardTask[] = [
  boardTask({ id: 9101, externalId: 'T-a1b2c3', title: 'Add keyboard nav to the board', boardColumn: 'triage', priority: 'high' }),
  boardTask({ id: 9102, externalId: 'T-d4e5f6', title: 'Wire status bar to /api/dispatch', boardColumn: 'triage' }),
  // The card the board redesign is about: captured from a session, sitting in
  // the Inbox with a provenance block (0066) and an archive date, and never
  // dispatched. Without one here, neither the card's source line (phase 1) nor
  // the modal's source block (phase 2) has anything to render in mock mode.
  boardTask({
    id: 9111, externalId: 'T-c9d8e7', title: 'Board cards should say where they came from',
    boardColumn: 'triage', origin: 'session', originSessionId: 1867,
    prompt: 'Every captured card reads "from a session" and nothing else: no quote, no link to the turn, no files.',
    source: {
      sessionId: 1867, turnUuid: '9f2c1ab4-0000-4000-8000-000000000001',
      quote: 'the board is unreadable: I cannot tell what half these cards are or why I have them',
      files: ['web/src/workspace/TaskCard.tsx', 'internal/api/tasks_board.go'],
    },
    staleAfter: iso(-2 * 24 * 60 * MIN), columnMovedAt: iso(12 * 24 * 60 * MIN), createdAt: iso(12 * 24 * 60 * MIN),
  }),
  boardTask({
    id: 9103, externalId: 'T-g7h8i9', title: 'Optimistic column moves with revert', boardColumn: 'todo',
    planExternalId: '2026-07-18-plan-doc-lifecycle',
    priority: 'urgent', model: 'sonnet', fileScope: ['web/src/pages/Board.tsx', 'web/src/workspace/'],
    labels: ['jira-ticket'],
  }),
  boardTask({
    id: 9104, externalId: 'T-j1k2l3', title: 'ProjectSwitcher dropdown', boardColumn: 'in_progress',
    status: 'running', branch: 'swarm/T-j1k2l3', worktreePath: '/Volumes/Work/swarmery-worktrees/T-j1k2l3',
    model: 'opus', playbook: 'review-heavy',
    // 4 labels demos the 3 + "+N" overflow chip.
    labels: ['jira-ticket', 'ui', 'needs-design', 'flaky'],
    // The one card on the demo board that needs a human ONLY because its run is
    // parked on permission requests: it is running, has no error and no verdict,
    // so it matches `needsMe` through the fourth disjunct and nothing else.
    pendingApprovalCount: 2,
  }),
  boardTask({
    id: 9105, externalId: 'T-m4n5o6', title: 'TaskDrawer edit fields', boardColumn: 'in_progress',
    status: 'running', paused: true, userPaused: true, branch: 'swarm/T-m4n5o6',
    dispatchError: 'file-scope overlap with T-j1k2l3 — parked until it lands',
  }),
  boardTask({
    id: 9106, externalId: 'T-p7q8r9', title: 'Board WS cache patch in place', boardColumn: 'in_review',
    status: 'in_review', verifyVerdict: 'pass', verifyDetail: 'all 6 acceptance criteria met; build green',
    branch: 'swarm/T-p7q8r9',
  }),
  boardTask({
    id: 9107, externalId: 'T-s1t2u3', title: 'Lazy-load the /p/:slug subtree', boardColumn: 'in_review',
    status: 'in_review', verifyVerdict: 'fail',
    verifyDetail: 'bundle grew 40KB — Board pulled into the initial chunk; re-split needed',
    // A FAILED verdict charges the verify budget, not the dispatch one — the
    // distinction the modal now labels.
    branch: 'swarm/T-s1t2u3', startPoint: '9f2c1ab', verifyRetryCount: 1,
  }),
  // The fix card that failure spawned. It is here so the demo board renders the
  // 'verify-fix' origin badge — the case that used to throw.
  boardTask({
    id: 9110, externalId: 'T-b1c2d3', title: 'fix: Lazy-load the /p/:slug subtree',
    boardColumn: 'todo', priority: 'high', origin: 'verify-fix',
  }),
  boardTask({
    id: 9108, externalId: 'T-v4w5x6', title: 'Add DispatchStatus to the frozen contract', boardColumn: 'done',
    status: 'completed', verifyVerdict: 'pass', columnMovedAt: iso(10 * MIN),
  }),
  boardTask({
    id: 9109, externalId: 'T-y7z8a9', title: 'Rehome ProjectDetail into Overview', boardColumn: 'archived',
    status: 'completed', columnMovedAt: iso(6 * 60 * MIN),
  }),
];

/** Priority strings accepted by the create/patch mock (mirrors normalizePriority). */
const MOCK_PRIORITIES = new Set(['urgent', 'high', 'normal', 'low']);
let mockBoardSeq = 9200;

/** A clean prior/posterior pair, and a malformed block with the lints it earns —
 * the two forecast shapes the Plans rail has to render offline. */
const MOCK_FORECAST_PAIR: PhaseForecast[] = [
  {
    kind: 'prior',
    writtenAt: '2026-09-23T10:12:00Z',
    areas: ['internal/ingest', 'internal/cost'],
    files: ['internal/ingest/record.go'],
    sizeBand: 'M',
    durationBand: '30-90m',
    outcome: 'done',
    risks: ['migration touches the turns table'],
    confidence: 0.7,
    postHoc: false,
    postHocReason: '',
    docHash: 'a1b2c3d4',
  },
  {
    kind: 'posterior',
    writtenAt: '2026-09-23T13:40:00Z',
    areas: ['internal/ingest', 'internal/cost', 'internal/api'],
    files: [],
    sizeBand: 'L',
    durationBand: '90m-4h',
    outcome: 'partial',
    risks: [],
    confidence: 0.4,
    postHoc: true,
    postHocReason: 'after-first-edit',
    docHash: 'a1b2c3d4',
  },
];

const MOCK_FORECAST_BAD: PhaseForecast[] = [
  {
    kind: 'prior',
    writtenAt: '',
    areas: [],
    files: [],
    sizeBand: 'ENORMOUS',
    durationBand: '',
    outcome: '',
    risks: [],
    confidence: 3.5,
    postHoc: true,
    postHocReason: 'report-filled',
    docHash: 'e5f6a7b8',
  },
];

const MOCK_FORECAST_BAD_LINTS: ForecastLint[] = [
  { kind: 'prior', code: 'unknown-size-band', message: 'size_band "ENORMOUS" is not one of XS, S, M, L, XL' },
  { kind: 'prior', code: 'bad-confidence', message: 'confidence 3.5 is outside 0..1' },
  { kind: 'prior', code: 'missing-areas', message: 'forecast declares no areas — nothing to score a run against' },
];

/** Phase 2's run scored against its forecast pair — so the offline Plans page
 * renders the surprise chip and the "Forecast vs actual" tab. */
const MOCK_SURPRISE: PhaseSurprise = {
  index: 0.64,
  top: 'outcome_miss',
  components: {
    unexpected_areas: 0.3333,
    missed_areas: 0,
    size_miss: 0.5,
    duration_miss: 0,
    outcome_miss: 1,
    test_surprise: 0,
    overconfidence: null,
  },
  weights: {
    unexpected_areas: 0.2,
    missed_areas: 0.1,
    size_miss: 0.15,
    duration_miss: 0.1,
    outcome_miss: 0.25,
    test_surprise: 0.1,
    overconfidence: 0.1,
  },
  detail: {
    forecastKind: 'prior',
    forecastPostHoc: false,
    forecastAreas: ['internal/cost', 'internal/ingest'],
    actualAreas: ['internal/cost', 'internal/ingest', 'web/src'],
    unexpectedAreas: ['web/src'],
    missedAreas: [],
    matchedAreas: ['internal/cost', 'internal/ingest'],
    forecastSize: 'M',
    actualSize: 'L',
    sizeDistance: 1,
    forecastDuration: '30-90m',
    actualDuration: '30-90m',
    actualDurationS: 3120,
    durationDistance: 0,
    forecastOutcome: 'done',
    actualOutcome: 'partial',
    testFailuresUnexpected: 0,
    confidence: null,
    majorMiss: true,
  },
  revision: {
    index: 0.5833,
    areasAdded: ['internal/api'],
    areasDropped: [],
    sizeShift: 1,
    durationShift: 1,
    priorOutcome: 'done',
    posteriorOutcome: 'partial',
    confidenceDelta: -0.3,
  },
  summary:
    'surprise 0.64 — top: outcome_miss; unexpected areas web/src; size M→L; forecast done, run partial',
  phaseId: 102,
  sessionUuid: 'mock-run-2',
  forecastDocHash: 'a1b2c3d4',
  actualsSource: 'run-end-settled',
  notifiedAt: '2026-09-23T14:02:00Z',
  autoVerifyAt: null,
  computedAt: '2026-09-23T14:02:00Z',
};

/** A phase's landing lifecycle for the fixtures: `none` unless overridden.
 *  Together the fixtures below cover every state — none (phases 2, 3), ready
 *  (1), returned (4), pushed (5), pr_open (12) and merged (11) — so the phase
 *  card chip and the Review tab render each variant offline. */
/** The provider vocabulary the mock daemon answers with (repoprovider.TermsFor). */
const MOCK_TERMS: ProviderTerms = { provider: 'GitHub', change: 'Pull Request', changeShort: 'PR' };

const mockLanding = (over: Partial<PhaseLanding> = {}): PhaseLanding => ({
  state: 'none',
  prUrl: null,
  prNumber: null,
  prProvider: null,
  prStatus: null,
  landedAt: null,
  error: null,
  ...over,
});

/** The mock's own read of a phase's blocker (mockup harness, plan 001 phase
 *  8) — close enough to the daemon's internal/phasestate precedence for the
 *  pipeline strip and state block to read true offline, but not a second
 *  implementation of it: unresolved dependency, then a decision in the open,
 *  then running, then the phase's own completion/landing state. */
function mockPhaseBlocker(siblings: EpicPhase[], phase: EpicPhase): PhaseStateBlocker {
  const unresolvedDep = phase.dependsOn.find((depId) => {
    const dep = siblings.find((p) => p.id === depId);
    return dep === undefined || dep.completionState !== 'complete';
  });
  if (unresolvedDep !== undefined) {
    const deps = phase.dependsOn.map((depId) => {
      const dep = siblings.find((p) => p.id === depId);
      return dep === undefined
        ? { seq: depId, name: '' }
        : { seq: dep.seq, name: dep.name, phaseId: dep.id };
    });
    return { code: 'deps', params: { deps } };
  }
  if (phase.guardDecision != null) {
    return {
      code: 'decision-open',
      params: {
        decisionId: phase.guardDecision.decisionId,
        source: phase.guardDecision.source,
        trigger: phase.guardDecision.trigger,
        question: phase.guardDecision.question,
      },
    };
  }
  if (phase.runState === 'running') return { code: 'running' };
  if (phase.completionState === 'complete') {
    if (phase.landing.state === 'merged') return { code: 'already-landed' };
    if (phase.landing.state === 'pr_open') return { code: 'pr-open', params: { prUrl: phase.landing.prUrl } };
    return { code: 'not-pushed' };
  }
  if (phase.manualOpen > 0 && phase.checkboxesDone + phase.manualOpen + phase.landOpen >= phase.checkboxesTotal) {
    return { code: 'manual-open' };
  }
  return { code: 'not-started' };
}

/** `…/phases/{id}/files` rows keyed `taskId:phaseId` (mockup harness): only
 *  the fixture phase this plan calls out (phase 13 — 7 files, its prior
 *  forecast's own number) carries real rows; every other phase stays
 *  "never measured" the same as before this harness touched the mock. */
const mockPhaseFiles: Record<string, PhaseFiles> = {
  // The mockup's own split (plan 001 phase 13): four files changed so far,
  // three of them planned and one outside the plan; four planned untouched.
  '7012:13': {
    files: [
      { path: 'internal/wsingest/specs.go', added: 212, removed: 0 },
      { path: 'internal/planstate/renumber.go', added: 148, removed: 0 },
      { path: 'internal/planstate/mirror.go', added: 18, removed: 0 },
      { path: 'internal/planhome/number.go', added: 96, removed: 3 },
    ],
    measuredAt: iso(1 * MIN),
    live: true,
    reason: '',
  },
};

// The size-XL forecast the mockup plan's finished phases 11 and 12 carried, so
// phase 13's «Схожі фази раніше» card has its comparison (plan 001 phase 13).
const mockXlForecast = (writtenAt: string): PhaseForecast => ({
  kind: 'prior',
  writtenAt,
  areas: ['internal/planstate'],
  files: [],
  sizeBand: 'XL',
  durationBand: '>4h',
  outcome: 'done',
  risks: [],
  confidence: 0.5,
  postHoc: false,
  postHocReason: '',
  docHash: 'a1b2c3d4',
});

// fusion phase 10: one demo epic for project 3 (swarmery) with a diamond
// dependency shape (1 → 2,3 → 4) so the phase timeline + rollup render offline.
const mockEpicPhase = (
  id: number,
  seq: number,
  name: string,
  dependsOn: number[],
  done: number,
  total: number,
  run?: Partial<
    Pick<
      EpicPhase,
      | 'runState'
      | 'runSessionUuid'
      | 'runModel'
      | 'docModel'
      | 'runStartedAt'
      | 'runError'
      | 'runOutcome'
      | 'runEndedAt'
      | 'runCheckboxesBefore'
      | 'verifyMode'
      | 'verifyVerdict'
      | 'verifyDetail'
      | 'tddMode'
      | 'tddVerdict'
      | 'tddDetail'
      | 'canReverify'
      | 'landing'
      | 'reopens'
      | 'reviews'
      | 'verifyInputs'
      | 'guardDecision'
    >
  >,
): EpicPhase => ({
  runModels: [],
  runModelFellBack: false,
  // Phase 2 demos the prior/posterior pair and phase 3 a malformed block, so the
  // offline Plans page renders both halves of the forecast section; every other
  // phase declares none, which is the normal state.
  forecasts: seq === 2 ? MOCK_FORECAST_PAIR : seq === 3 ? MOCK_FORECAST_BAD : [],
  forecastLints: seq === 3 ? MOCK_FORECAST_BAD_LINTS : [],
  // Phase 2's run was scored; every other phase has no score (null, never 0).
  surprise: seq === 2 ? MOCK_SURPRISE : null,
  landing: mockLanding(),
  reopens: [],
  landOpen: 0,
  manualOpen: 0,
  // A phase the daemon ran has its branch; one that never ran has none.
  runBranch: run?.runState !== undefined && run.runState !== 'idle' ? `swarm/phase-${String(id)}` : '',
  reviews: [],
  id,
  seq,
  name,
  docPath: `/ws/plan/phase-${String(seq)}.md`,
  docRelPath: `phase-${String(seq)}.md`,
  dependsOn,
  checkboxesDone: done,
  checkboxesTotal: total,
  // Half-started phase (some ticks, not all) demos the doc-status marker path.
  docStatus: done > 0 && done < total ? 'in_progress' : null,
  docUpdatedAt: done > 0 && done < total ? new Date(Date.now() - 3 * 60_000).toISOString() : null,
  // Fully-ticked phases carry a completion report — demos the summary modal.
  completionReport:
    total > 0 && done === total
      ? `Shipped **${name}** end to end.\n\n- All ${String(total)} acceptance criteria verified\n- \`make test\` green, no regressions\n- Commits: \`feat: ${name.toLowerCase()}\``
      : null,
  activatedAt: null,
  boardTaskExternalId: null,
  boardTaskId: null,
  boardColumn: null,
  runState: 'idle',
  runSessionUuid: null,
  // The completion loop's timeline. Empty by default because that IS the common
  // case: a run only accrues events when the harness had to nudge it.
  runEvents: [],
  // Which model the last run used, read from its session — a phase that never
  // ran has nothing to say, so `null` is the honest default here.
  runModel: null,
  // What the DOC asks for, as opposed to what a run used. Most phase docs declare
  // nothing, which is what keeps the picker's `default` in charge — the cases that
  // demo a declaration set it explicitly below.
  docModel: null,
  runStartedAt: null,
  runError: null,
  runOutcome: 'idle',
  runEndedAt: null,
  runCheckboxesBefore: null,
  // Verification is opt-in per phase doc, so `off` + an ungraded verdict is the
  // honest default for a mock phase — the graded cases are set explicitly below.
  verifyMode: 'off',
  verifyVerdict: null,
  verifyDetail: null,
  // The test-first check is opt-in per phase doc too, so `off` + no verdict is the
  // honest default; the fixtures that demo a failed check set all three below.
  tddMode: 'off',
  tddVerdict: null,
  tddDetail: null,
  // The server computes completionState (internal/phasegate); the mock mirrors the
  // same rule so the fixtures exercise the real chip paths. Spread AFTER `run` so a
  // fixture that sets a verify verdict gets the gate answer that follows from it.
  ...run,
  ...mockCompletion({ done, total, ...run }),
});

/** The client-side twin of internal/phasegate.Check, for FIXTURES ONLY. The app
 *  itself must never derive this — it reads the server's `completionState`; a second
 *  live implementation is exactly the drift the gate was introduced to end. */
const mockCompletion = ({
  done,
  total,
  verifyMode,
  verifyVerdict,
}: {
  done: number;
  total: number;
  verifyMode?: EpicPhase['verifyMode'];
  verifyVerdict?: EpicPhase['verifyVerdict'];
}): Pick<EpicPhase, 'completionState' | 'completionBlockers'> => {
  if (!(total > 0 && done >= total))
    return {
      completionState: 'incomplete',
      completionBlockers: [
        total === 0
          ? 'this phase has no acceptance-criteria checkboxes, so its completion cannot be proven'
          : `${String(done)} of ${String(total)} acceptance criteria are ticked`,
      ],
    };
  const graded = verifyMode !== undefined && verifyMode !== 'off';
  if (graded && (verifyVerdict === null || verifyVerdict === undefined))
    return {
      completionState: 'unverified',
      completionBlockers: ['this phase asked to be verified and carries no verdict'],
    };
  if (graded && verifyVerdict === 'inconclusive')
    return {
      completionState: 'unverified',
      completionBlockers: ['verification could not conclude, so the ticked criteria are unconfirmed'],
    };
  // Fixtures carry a Completion Report on every fully-ticked phase (see the
  // factory above), so the mock's closure conditions are satisfied by
  // construction; `unreported` is exercised by the Go tests, not here.
  return { completionState: 'complete', completionBlockers: [] };
};

// Phase-run OUTCOMES cover the chip set: 1 completed (green Run done), 2 running
// (elapsed ticks), 3 failed (error tooltip + Retry run), 4 noop — a process that
// exited 0 having ticked nothing, the amber `ran · no progress` chip that opens
// the diagnosis modal.
// The PART-DONE epic (7010) has no Summary tab in the plan rail; the COMPLETE
// epic (7011, every phase fully ticked) demos the done-plan surfaces: phase
// rows swap Run for ✓ summary and the plan rail grows the Summary tab
// (per-phase executed work incl. Completion Report + ## Execution record).
const mockEpics: Epic[] = [
  {
    taskId: 7010,
    externalId: '2026-07-24-fusion-orchestration',
    projectId: 3,
    projectSlug: 'swarmery',
    title: 'Fusion-inspired orchestration',
    status: 'active',
    startedAt: iso(3 * 24 * 60 * MIN),
    planDir: '/ws/plan',
    hasSummary: true,
    hasSpec: false,
    spec: null,
    planRun: null,
    phases: [
      mockEpicPhase(1, 1, 'Task queue: schema + write API', [], 5, 5, {
        runState: 'done',
        runSessionUuid: 'mock-run-done-uuid',
        runModel: 'claude-opus-5',
        runStartedAt: iso(2 * 24 * 60 * MIN),
        runEndedAt: iso(2 * 24 * 60 * MIN - 15 * MIN),
        runOutcome: 'completed',
        runCheckboxesBefore: 0,
        // Finished, nothing pushed yet: the Review tab offers Push / Push + open.
        landing: mockLanding({ state: 'ready' }),
        // The latest review recorded what it was shown; the round before it did not
        // (a review written before inputs were kept reads `{}`). The verifier ran on
        // the same model, so the verifier row carries the same-model note.
        reviews: [
          {
            id: 1,
            verdict: 'pass',
            detail: 'criteria met',
            fixRound: 1,
            runSessionUuid: 'mock-run-done-uuid',
            startedAt: iso(2 * 24 * 60 * MIN - 20 * MIN),
            finishedAt: iso(2 * 24 * 60 * MIN - 18 * MIN),
            inputs: {
              v: 1,
              grader: 'review',
              round: 2,
              docStripped: ['completion-report', 'forecast-posterior', 'review'],
              diffBase: 'a1b2c3d4e5f60718',
              hints: ['look-first', 'check-first'],
              model: 'claude-opus-5',
            },
          },
          {
            id: 2,
            verdict: 'fail',
            detail: 'one criterion unmet',
            fixRound: 0,
            runSessionUuid: 'mock-run-done-uuid',
            startedAt: iso(2 * 24 * 60 * MIN - 25 * MIN),
            finishedAt: iso(2 * 24 * 60 * MIN - 23 * MIN),
            inputs: {},
          },
        ],
        verifyMode: 'normal',
        verifyVerdict: 'pass',
        verifyDetail: 'all 5 acceptance criteria met',
        verifyInputs: { v: 1, grader: 'verify', docStripped: ['completion-report'], model: 'claude-opus-5' },
      }),
      mockEpicPhase(2, 2, 'Dispatcher', [1], 3, 6, {
        runState: 'running',
        runSessionUuid: 'mock-run-live-uuid',
        runStartedAt: iso(6 * MIN),
        runOutcome: 'running',
        // The doc declares its own model: demos the `doc: sonnet` chip, which is
        // what the phase runs on while the picker stays on `default`.
        docModel: 'sonnet',
      }),
      mockEpicPhase(3, 3, 'Board UI', [1], 2, 8, {
        runState: 'failed',
        runSessionUuid: 'mock-run-failed-uuid',
        runModel: 'claude-sonnet-5',
        runStartedAt: iso(60 * MIN),
        runEndedAt: iso(56 * MIN),
        runError: 'exit 1: npm run build failed — TS2339 in Board.tsx',
        runOutcome: 'failed',
        runCheckboxesBefore: 2,
        // The run stopped on a `kind: stop` block: the diagnosis leads with the
        // decision, and the modal answers it in place from this DTO.
        guardDecision: {
          taskId: 0,
          phaseId: 3,
          decisionId: 'D-4',
          source: 'stop',
          trigger: 'criterion-impossible',
          question: 'npm run screenshots has one failing assertion that is pre-existing on unmodified main',
          reason: 'npm run screenshots has one failing assertion that is pre-existing on unmodified main',
          freeText: true,
          guard: {} as GuardSummary,
          options: [
            {
              id: 'fix-mobile-docs-scroll',
              label: 'fold the pre-existing /docs mobile scroll bug into this phase and fix it now',
              consequence: 'PlaceLayout.tsx gets an unplanned change outside this phase’s scope',
            },
            {
              id: 'accept-preexisting-residual',
              label: 'land the phase as scoped, leave this one criterion unticked',
              consequence: 'npm run screenshots stays red on that one assertion until a follow-up fixes it',
            },
          ],
        },
      }),
      // A `runState: 'done'` process that ticked NOTHING — the exact shape the
      // green "Run done" chip used to lie about. Renders `ran · no progress`.
      mockEpicPhase(4, 4, 'Epics rollup + graph', [2, 3], 0, 6, {
        runState: 'done',
        runSessionUuid: 'mock-run-noop-uuid',
        // The operator's pinned env value, context-window suffix and all: the
        // label must shorten it without rewriting it.
        runModel: 'claude-opus-5[1m]',
        runStartedAt: iso(90 * MIN),
        runEndedAt: iso(85 * MIN),
        runOutcome: 'noop',
        runCheckboxesBefore: 0,
        // The reviewer sent it back with feedback; the next run picks that up.
        landing: mockLanding({ state: 'returned' }),
      }),
      // Pushed to the code host, no change request opened yet.
      mockEpicPhase(5, 5, 'Landing smoke check', [1], 3, 3, {
        runState: 'done',
        runSessionUuid: 'mock-run-pushed-uuid',
        runModel: 'claude-sonnet-5',
        runStartedAt: iso(40 * MIN),
        runEndedAt: iso(31 * MIN),
        runOutcome: 'completed',
        runCheckboxesBefore: 0,
        landing: mockLanding({ state: 'pushed' }),
      }),
      // Every criterion ticked, the verifier timed out: `unverified`, and the
      // server says it may be graded again — demos the Verify again button.
      mockEpicPhase(6, 6, 'Verifier smoke check', [1], 4, 4, {
        runState: 'done',
        runSessionUuid: 'mock-run-unverified-uuid',
        runModel: 'claude-opus-5',
        runStartedAt: iso(30 * MIN),
        runEndedAt: iso(22 * MIN),
        runOutcome: 'completed',
        runCheckboxesBefore: 0,
        verifyMode: 'normal',
        verifyVerdict: 'inconclusive',
        verifyDetail: 'timeout: the verifier did not answer within 20 minutes',
        canReverify: true,
      }),
    ],
    rollup: { done: 17, total: 32, pct: 53, incompletePhases: 4 },
    cardExternalId: null,
    // The union the sessions panel renders: a daemon run the ?planTask= grouping also
    // finds, and an operator's own session that ONLY the inferred link can surface.
    linkedSessions: [
      {
        sessionUuid: 'aaaa1111-2222-4333-8444-555566667777',
        linkSource: 'explicit',
        confidence: 1,
        costUsd: 1.82,
        startedAt: iso(2 * 24 * 60 * MIN),
        endedAt: iso(2 * 24 * 60 * MIN - 40),
      },
      {
        sessionUuid: 'bbbb2222-3333-4444-8555-666677778888',
        linkSource: 'heuristic',
        confidence: 0.9,
        costUsd: null,
        startedAt: iso(90),
        endedAt: null,
      },
    ],
  },
  {
    taskId: 7011,
    externalId: '2026-07-18-plan-doc-lifecycle',
    projectId: 3,
    projectSlug: 'swarmery',
    title: 'Plan-doc lifecycle (shipped)',
    status: 'done',
    startedAt: iso(9 * 24 * 60 * MIN),
    planDir: '/ws/plan-done',
    hasSummary: true,
    // Spec coverage demo: two criteria covered (each by one phase), one
    // uncovered (amber chip), plus a phase Covers reference to an id the spec
    // never declares (SC-9 → the amber unknown-ref note on the Spec tab).
    hasSpec: true,
    spec: {
      criteria: [
        { cid: 'SC-1', text: 'plan dirs are scanned into epics', done: false, coveredBy: [1], state: 'verified', tests: ['internal/wsingest/epics_test.go'], testPhase: 1 },
        { cid: 'SC-2', text: 'lifecycle controls act on plan files', done: false, coveredBy: [2], state: 'partial', tests: ['internal/api/epics_test.go'], testPhase: 2 },
        { cid: 'SC-3', text: 'plan status derives from checkbox rollups', done: false, coveredBy: [] },
      ],
      covered: 2,
      total: 3,
      unknownRefs: [{ seq: 2, cid: 'SC-9' }],
    },
    planRun: {
      agent: 'tech-lead',
      mode: 'subagents',
      runState: 'done',
      runSessionUuid: 'mock-plan-run-uuid',
      runStartedAt: '2026-07-24T09:00:00Z',
      runError: null,
      runEvents: [],
    },
    phases: [
      mockEpicPhase(11, 1, 'Ingest: plan dir scanner', [], 4, 4, {
        runState: 'done',
        runSessionUuid: 'mock-run-shipped-a',
        runStartedAt: iso(8 * 24 * 60 * MIN),
        runEndedAt: iso(8 * 24 * 60 * MIN - 20 * MIN),
        runOutcome: 'completed',
        runCheckboxesBefore: 0,
        landing: mockLanding({
          state: 'merged',
          prUrl: 'https://github.com/acme/swarmery/pull/41',
          prNumber: 41,
          prProvider: 'github',
          prStatus: { state: 'merged', draft: false, ci: 'success', review: 'approved', checkedAt: iso(7 * 24 * 60 * MIN) },
          landedAt: iso(7 * 24 * 60 * MIN),
        }),
      }),
      mockEpicPhase(12, 2, 'Plans page lifecycle controls', [1], 6, 6, {
        runState: 'done',
        runSessionUuid: 'mock-run-shipped-b',
        runStartedAt: iso(7 * 24 * 60 * MIN),
        runEndedAt: iso(7 * 24 * 60 * MIN - 25 * MIN),
        runOutcome: 'completed',
        runCheckboxesBefore: 1,
        landing: mockLanding({
          state: 'pr_open',
          prUrl: 'https://github.com/acme/swarmery/pull/42',
          prNumber: 42,
          prProvider: 'github',
          prStatus: { state: 'open', draft: true, ci: 'pending', review: 'review_required', checkedAt: iso(5 * MIN) },
        }),
      }),
    ],
    rollup: { done: 10, total: 10, pct: 100, incompletePhases: 0 },
    // A micro-plan: this "plan" is a dispatched board card, so the list row wears a
    // `card` chip and the card's own modal wears a `plan` one.
    cardExternalId: 'T-g7h8i9',
    // A finished plan: its whole-plan run, plus the interactive session that wrote the
    // plan docs in the first place — the row that used to be invisible.
    linkedSessions: [
      {
        sessionUuid: 'cccc3333-4444-4555-8666-777788889999',
        linkSource: 'explicit',
        confidence: 1,
        costUsd: 6.4,
        startedAt: iso(8 * 24 * 60 * MIN),
        endedAt: iso(8 * 24 * 60 * MIN - 120),
      },
      {
        sessionUuid: 'dddd4444-5555-4666-8777-888899990000',
        linkSource: 'heuristic',
        confidence: 0.9,
        costUsd: 0.91,
        startedAt: iso(9 * 24 * 60 * MIN),
        endedAt: iso(9 * 24 * 60 * MIN - 55),
      },
    ],
  },
  // Mockup harness (plan 001 phase 8): a plan comparable to specs/001's own
  // mockup/tab-*.png — phase 13 carries the mockup's numbers verbatim (runs,
  // criteria split, forecast, one workaround hit) so a screenshot of its
  // Overview tab is a fair side-by-side against the mockup's. Phases 11/12
  // are its two landed dependencies; 14 is what phase 13 unblocks.
  {
    taskId: 7012,
    externalId: '2026-12-10-plans-in-specs',
    projectId: 3,
    projectSlug: 'swarmery',
    title: 'Plans in specs',
    status: 'active',
    startedAt: iso(2 * 60 * MIN),
    planDir: '/ws/plan-specs',
    hasSummary: false,
    hasSpec: false,
    spec: null,
    planRun: null,
    phases: [
      {
        ...mockEpicPhase(11, 11, 'Інвентаризація застарілих планів', [], 3, 3, {
          runState: 'done',
          runSessionUuid: 'mock-run-specs-inv',
          runStartedAt: iso(26 * 60 * MIN),
          runEndedAt: iso(26 * 60 * MIN - 130 * MIN),
          runOutcome: 'completed',
          runCheckboxesBefore: 0,
          landing: mockLanding({ state: 'merged', landedAt: iso(23 * 60 * MIN) }),
        }),
        forecasts: [mockXlForecast(iso(27 * 60 * MIN))],
      },
      {
        ...mockEpicPhase(12, 12, 'Міграція найсвіжішого плану', [11], 5, 5, {
          runState: 'done',
          runSessionUuid: 'mock-run-specs-mig',
          runStartedAt: iso(22 * 60 * MIN),
          runEndedAt: iso(22 * 60 * MIN - 220 * MIN),
          runOutcome: 'completed',
          runCheckboxesBefore: 0,
          landing: mockLanding({ state: 'merged', landedAt: iso(18 * 60 * MIN) }),
        }),
        forecasts: [mockXlForecast(iso(23 * 60 * MIN))],
      },
      {
        ...mockEpicPhase(13, 13, 'Перенесення планів у specs/', [11, 12], 5, 9, {
          runState: 'running',
          runSessionUuid: 'mock-run-specs-c',
          runStartedAt: iso(25 * MIN),
          runOutcome: 'partial',
          runCheckboxesBefore: 0,
          // Test-first on, its red commit written by the first run — what the
          // mockup's «#1 тести спершу» row and the pipeline's step read.
          tddMode: 'on',
          tddVerdict: 'pass',
        }),
        testWriter: { state: 'done', commit: '9d863e6', reason: '' },
        forecasts: [
          {
            kind: 'prior',
            writtenAt: iso(95 * MIN),
            areas: [
              'internal/wsingest',
              'internal/planstate',
              'internal/api',
              'web/pages/plans',
              'web/mock',
              'docs',
            ],
            files: [
              'internal/wsingest/specs.go',
              'internal/planstate/renumber.go',
              'internal/planstate/mirror.go',
              'internal/api/epics.go',
              'web/src/pages/plans/PhaseDocTab.tsx',
              'web/src/mock/data.ts',
              'specs/044-spec-driven-planning/README.md',
            ],
            sizeBand: 'XL',
            durationBand: '>4h',
            outcome: 'partial',
            risks: [
              'the renumber step collides with a plan number already taken on an unmerged branch',
              'the old workspace/plans/{YYYY}/… tree has readers this plan does not know about',
              'phase docs with a `## Completion Report` already filled must not be rewritten',
            ],
            confidence: 0.5,
            postHoc: false,
            postHocReason: '',
            docHash: 'e5f6a7b8',
          },
        ],
        forecastLints: [],
        surprise: null,
        workaroundHits: [
          {
            id: 9001,
            sessionUuid: 'mock-run-specs-c',
            turnSeq: 37,
            turnAt: iso(10 * MIN),
            agentName: '',
            word: 'skip',
            sentence:
              'I will skip the pixel-diff against the mockup for now, since specs/001-phase-page-redesign/mockup/ is not in this checkout.',
            before: 'The design source the doc names is specs/001-phase-page-redesign/mockup/.',
            after: 'The rest of the harness — the card primitive, the fixture, the screenshot script — still works without it.',
          },
        ],
        workaroundTotal: 1,
        manualOpen: 1,
        landOpen: 1,
      } as EpicPhase,
      mockEpicPhase(14, 14, 'Повернути планувальник до нумерації specs/', [13], 0, 4, {
        runState: 'idle',
      }),
    ],
    rollup: { done: 13, total: 21, pct: 62, incompletePhases: 2 },
    cardExternalId: null,
    linkedSessions: [],
  },
  // The Needs-you decision card's own plan (plan 097 phase 4, D-7 above): its
  // pipeline box and "unblocks phase …" sentence read this epic's phases, the
  // same way the Plans page's own pipeline strip does (D-5 — no new endpoint).
  {
    taskId: 1013,
    externalId: '2026-11-20-phase-page-redesign',
    projectId: 3,
    projectSlug: 'swarmery',
    title: 'Phase page redesign',
    status: 'active',
    startedAt: iso(2 * 24 * 60 * MIN),
    planDir: '/ws/plan',
    hasSummary: false,
    hasSpec: false,
    spec: null,
    planRun: null,
    phases: [
      mockEpicPhase(1001, 1, 'Mockup harness', [], 4, 4, { runState: 'done' }),
      mockEpicPhase(1002, 2, 'Grouped list', [1001], 5, 5, { runState: 'done' }),
      mockEpicPhase(1003, 3, 'Decision facts', [1001], 3, 3, { runState: 'done' }),
      mockEpicPhase(1004, 4, 'Runs tab', [1001, 1002, 1003], 2, 6, {
        runState: 'blocked',
        tddMode: 'on',
        tddVerdict: 'fail',
        tddDetail: { class: 'blocked', check: 'churn', files: [], commit: '', output: '', suite: '', reason: 'churn' },
      }),
      mockEpicPhase(1005, 5, 'Merge and question', [1004], 0, 4, { runState: 'idle' }),
      mockEpicPhase(1006, 6, 'Design gate', [1004], 0, 3, { runState: 'idle' }),
      mockEpicPhase(1007, 7, 'Rollout', [1004], 0, 2, { runState: 'idle' }),
    ],
    rollup: { done: 14, total: 27, pct: 52, incompletePhases: 4 },
    cardExternalId: null,
    linkedSessions: [],
  },
];

// plan-revision phase 4: revision fixtures for the first epic — one STAGED
// revision (multi-file: update + create + rename) so the Revisions tab and the
// per-file diff view render under VITE_MOCK, and one APPLIED one for history.
// Mutable store: Apply/Reject flip the staged row so the demo round-trips.
const mockRevisionDiffUpdate = [
  '--- a/phase-3-board-ui.md',
  '+++ b/phase-3-board-ui.md',
  '@@ -8,9 +8,12 @@',
  ' ## Objective',
  ' ',
  '-Render the board with drag-and-drop between columns.',
  '+Render the board as three lanes; explicit actions replace drag-and-drop',
  '+(the DnD library fails the a11y gate — see the revision reason).',
  ' ',
  ' ## Acceptance criteria',
  ' ',
  '-- [ ] Cards drag between columns',
  '+- [ ] Cards move via a per-card action menu',
  '+- [ ] The menu is fully keyboard-operable',
  ' - [ ] Column counts update live',
].join('\n');

const mockRevisionDiffCreate = [
  '--- a/phase-5-a11y-audit.md',
  '+++ b/phase-5-a11y-audit.md',
  '@@ -0,0 +1,7 @@',
  '+# Phase 5 — Accessibility audit',
  '+',
  '+## Objective',
  '+',
  '+Audit the board against WCAG 2.2 AA before release.',
  '+',
  '+- [ ] Keyboard walkthrough of every board action recorded',
].join('\n');

const mockRevisionDiffRename = [
  '--- a/phase-4-epics-rollup.md',
  '+++ b/phase-4-rollup-graph.md',
  '@@ -1,4 +1,4 @@',
  '-# Phase 4 — Epics rollup + graph',
  '+# Phase 4 — Rollup graph',
  ' ',
  ' ## Objective',
  ' ',
].join('\n');

// Revisions keyed by workspace task id (the wire DTO carries no task field —
// the list endpoint is already task-scoped). A revise wizard's proceed appends
// a fresh staged row for its task, so the planning-page → "Review changes" →
// Revisions-tab loop round-trips in mock.
const mockRevisions: PlanRevision[] = [
  {
    id: 9102,
    status: 'staged',
    origin: 'phase_diagnosis',
    triggerPhaseId: 3,
    reason:
      'Phase 3 "Board UI" failed: the drag-and-drop library cannot pass the keyboard-a11y gate. Replace DnD with explicit per-card actions and add an audit phase.',
    sessionUuid: 'mock-revise-session-uuid',
    createdAt: iso(30 * MIN),
    files: [
      { docPath: 'phase-3-board-ui.md', action: 'update', stale: false, diff: mockRevisionDiffUpdate },
      { docPath: 'phase-5-a11y-audit.md', action: 'create', stale: false, diff: mockRevisionDiffCreate },
      {
        docPath: 'phase-4-rollup-graph.md',
        action: 'rename',
        renameFrom: 'phase-4-epics-rollup.md',
        stale: false,
        diff: mockRevisionDiffRename,
      },
    ],
  },
  {
    id: 9101,
    status: 'applied',
    origin: 'operator_revise',
    reason: 'Split the dispatcher phase — the queue schema landed with a different shape.',
    sessionUuid: 'mock-revise-earlier-uuid',
    createdAt: iso(2 * 24 * 60 * MIN),
    decidedAt: iso(2 * 24 * 60 * MIN - 20 * MIN),
    decidedBy: 'operator',
    files: [
      // phase-2.md matches mockEpicPhase(seq 2)'s docRelPath, so the phase
      // detail panel's "changed by an applied revision" note renders in mock.
      { docPath: 'phase-2.md', action: 'update' },
      { docPath: 'phase-2b-dispatch-metrics.md', action: 'create' },
    ],
  },
];

const mockRevisionsByTask = new Map<number, PlanRevision[]>([[7010, mockRevisions]]);
let mockNextRevisionId = 9200;

function mockFindRevision(revisionId: number): PlanRevision | undefined {
  for (const list of mockRevisionsByTask.values()) {
    const hit = list.find((r) => r.id === revisionId);
    if (hit !== undefined) return hit;
  }
  return undefined;
}

/** fusion phase 13: the built-in playbooks (mirrors internal/playbooks/builtin). */
const mockPlaybooks: Playbook[] = [
  {
    name: 'standard',
    description: 'The default recipe — a single implementation pass with normal verification.',
    model: '', verify: 'normal', permissionMode: '', source: 'builtin', path: '',
    stages: [{ name: 'implement', body: '{task_prompt}' }],
  },
  {
    name: 'review-heavy',
    description: 'Implement, then adversarially self-review the diff before handing to verification. Verification runs strict.',
    model: '', verify: 'strict', permissionMode: '', source: 'builtin', path: '',
    stages: [
      { name: 'implement', body: '{task_prompt}' },
      {
        name: 'self-review',
        body: 'Adversarially review the work just completed on this branch (diff vs {start_point}).\nFix everything you find. If nothing needs fixing, end with: NO-OP: review clean.',
      },
    ],
  },
  {
    name: 'plan-first',
    description: 'Produce a short step plan first, then implement it in a second stage. Verification runs at the normal bar.',
    model: '', verify: 'normal', permissionMode: '', source: 'builtin', path: '',
    stages: [
      { name: 'plan', body: 'Do NOT edit any files. Produce a concise implementation plan.\n\n{task_prompt}' },
      { name: 'implement', body: 'Implement by following the plan from the previous stage:\n\n{previous_stage_output}' },
    ],
  },
];

// fusion phase 8 (reworked by interactive planning v2): planner wizard state
// per project id — startPlanning flips a project to an awaiting_answer wizard
// so the demo shows the two-pane question/plan UI; answer advances to a
// follow-up question, refine restyles the plan, proceed finishes with a plan
// dir. History mirrors the Go shape: the newest turn is the CURRENT question
// with answer:null.
const mockPlanning: Record<number, PlanningStatus> = {};

/** The extended-DTO idle shape (Go sends status:"" when no wizard row exists). */
const mockPlanningIdle: PlanningStatus = {
  planningSessionId: 0,
  active: false,
  sessionUuid: '',
  sessionId: null,
  startedAt: null,
  status: '',
  currentQuestion: null,
  runningPlan: null,
  rawReply: null,
  history: [],
  planDir: null,
  mode: '',
  model: '',
  effort: '',
  reviseTaskId: null,
  lastError: null,
};

// Plan 101 — a staged wizard stopped after its `plan` stage on docs-site
// (project 4), with the plan critic's answer beside the files, so the mock
// shows the review stop and the "What is weakest" card.
const MOCK_PLAN_STOP_PROJECT = 4;
const MOCK_STOP_DIR = '/Users/user/work/docs-site/specs/012-search-index';
const mockStopTime = '2026-12-26T10:05:00Z';

const mockStageFiles: PlanFilesList = {
  files: [
    { path: 'checklists', type: 'dir', size: 0, modTime: mockStopTime, editable: false },
    { path: 'checklists/requirements.md', type: 'file', size: 180, modTime: mockStopTime, editable: true },
    { path: 'README.md', type: 'file', size: 1400, modTime: mockStopTime, editable: true },
    { path: 'data-model.md', type: 'file', size: 520, modTime: mockStopTime, editable: true },
    { path: 'research.md', type: 'file', size: 640, modTime: mockStopTime, editable: true },
    { path: 'spec.md', type: 'file', size: 900, modTime: mockStopTime, editable: true },
  ],
  truncated: false,
};

const mockStageDocs: Record<string, string> = {
  'README.md': `# Search index for the docs site

**Started:** 2026-12-26 · **Status:** active

## Architecture decisions

- **AD-1** — Build the index at deploy time from the rendered pages (\`scripts/build-site.mjs\`).
- **AD-2** — Ship the index as one static JSON file next to the pages.
- **AD-3** — Rank by title match first, then by body match.

## Risks

- The index grows with every page; 2 000 pages make a 4 MB file.
`,
  'data-model.md': '# Data model\n\nOne record per page: `{ url, title, headings, body }`.\n',
  'research.md': '# Research\n\nThree static search libraries compared; the smallest wins.\n',
  'spec.md': '# Spec\n\n- [ ] **SC-1** — a query answers in under 100 ms\n- [ ] **SC-2** — the index stays small\n',
  'checklists/requirements.md': '# Requirements\n\n- [x] every SC is measurable\n',
};

const mockCritiques: Record<number, PlanCritique | null> = {
  [MOCK_PLAN_STOP_PROJECT]: {
    status: 'done',
    points: [
      {
        number: 1,
        what: 'One static JSON file is downloaded whole before the first query answers',
        evidence: ['README.md:9', 'scripts/build-site.mjs:41'],
        cost: 'At 2 000 pages the first search waits for a 4 MB download, which breaks SC-1 on a slow connection',
        change: 'Split the index into a small title shard loaded at once and body shards loaded on demand',
        confidence: 'high',
        file: 'README.md',
        returnable: true,
      },
      {
        number: 2,
        what: 'The data model keeps the whole body of every page in the index',
        evidence: ['data-model.md:3'],
        cost: 'The index carries the site twice over; most of it is never matched',
        change: 'Store the headings and the first 300 characters of the body, not the whole body',
        confidence: 'medium',
        file: 'data-model.md',
        returnable: true,
      },
      {
        number: 3,
        what: 'SC-2 says the index "stays small" without a number',
        evidence: ['spec.md:4'],
        cost: 'No phase can tick it honestly',
        change: 'Name the limit: the index of 2 000 pages stays under 500 KB gzipped',
        confidence: 'low',
        file: 'spec.md',
        returnable: false,
      },
    ],
    notChecked: 'The site build script beyond the index step, and how the CDN caches the JSON file.',
    rawReply: '',
    detail: '',
    stale: false,
    taken: [],
    sessionUuid: 'mock-critic-docs-site',
    startedAt: '2026-12-26T10:05:30Z',
    finishedAt: '2026-12-26T10:08:10Z',
  },
};

mockPlanning[MOCK_PLAN_STOP_PROJECT] = {
  ...mockPlanningIdle,
  planningSessionId: MOCK_PLAN_STOP_PROJECT,
  sessionUuid: 'mock-plan-docs-site',
  sessionId: 9002,
  startedAt: '2026-12-26T09:40:00Z',
  status: 'awaiting_review',
  stage: 'plan',
  runningPlan: { title: 'Search index for the docs site', description: 'A static search index built at deploy time.' },
  planDir: MOCK_STOP_DIR,
  mode: 'plan',
  model: 'claude-opus-5-5',
  effort: 'high',
};

/** Running plan v1 — shown beside the first interview question. */
const mockPlanSummary: PlanningSummary = {
  title: 'Bulk CSV export for the reports page',
  description:
    'Add a streaming CSV export to the reports list: a server route that pages through the filtered result set and a toolbar button that downloads it without blocking the UI.',
  proposedChanges: [
    'GET /api/reports/export — streamed CSV with the current filter set',
    'Export button in the reports toolbar with a progress toast',
    'Shared column-serializer reused by the table and the exporter',
  ],
  acceptanceCriteria: [
    'A 100k-row export streams without a server timeout',
    'The downloaded CSV matches the on-screen filters and column order',
  ],
  suggestedSize: 'M',
};

/** The 3-option demo question: one option with pros/cons, one isOther. */
const mockPlanQuestion: PlanningQuestion = {
  id: 'q3-export-transport',
  type: 'single_select',
  question: 'How should the export endpoint deliver the CSV?',
  description:
    'The reports table already paginates via keyset cursors, so the exporter can reuse that path. The delivery mechanism decides memory profile and retry semantics.',
  options: [
    {
      id: 'stream',
      label: 'Stream the response (chunked transfer)',
      description: 'Page through the result set and flush rows as they serialize.',
      pros: ['Constant memory on the server', 'First bytes arrive immediately'],
      cons: ['Harder to resume a broken download', 'No Content-Length progress bar'],
      recommended: true,
    },
    {
      id: 'job',
      label: 'Background job + signed download link',
      description: 'Queue an export job, notify when the file is ready in object storage.',
    },
    {
      id: 'other',
      label: 'Other',
      description: 'Describe your own delivery approach.',
      isOther: true,
    },
  ],
  runningPlan: mockPlanSummary,
};

/** Follow-up question served after the first answer. */
const mockPlanQuestion2: PlanningQuestion = {
  id: 'q4-export-limits',
  type: 'multi_select',
  question: 'Which guardrails should the export ship with?',
  options: [
    { id: 'cap', label: 'Hard row cap (500k) with a clear error' },
    { id: 'rate', label: 'Per-user rate limit (1 concurrent export)' },
    { id: 'audit', label: 'Audit-log every export with the filter set' },
  ],
  runningPlan: mockPlanSummary,
};

/** Two answered turns of history + the current one is appended per state. */
const mockPlanHistory: PlanningTurn[] = [
  {
    seq: 1,
    question: {
      id: 'q1-scope',
      type: 'single_select',
      question: 'Is the export scoped to the current filter set or the full table?',
      options: [
        { id: 'filters', label: 'Respect the active filters' },
        { id: 'all', label: 'Always export everything' },
      ],
    },
    answer: { kind: 'answer', selectedOptionIds: ['filters'] },
    reasoning:
      'The reports page keeps its filter state in the URL, so the exporter can reuse the exact query the table renders. Exporting everything would surprise users who filtered down to a segment.',
  },
  {
    seq: 2,
    question: {
      id: 'q2-columns',
      type: 'single_select',
      question: 'Should the CSV columns follow the visible table columns?',
      options: [
        { id: 'visible', label: 'Visible columns only' },
        { id: 'all-cols', label: 'All columns, hidden ones included' },
      ],
    },
    answer: { kind: 'refine', instructions: 'Include the audit columns even when hidden.' },
    reasoning:
      'Column visibility is a per-user preference; compliance exports usually need the audit columns regardless. The refine instruction pins that down.',
  },
];

// fusion phase 12: project memory fixtures — one file per kind, backed by a
// mutable store so an edit→save→reread round-trips in VITE_MOCK.
interface MockMemoryMeta {
  kind: 'claude-md' | 'auto-memory' | 'serena';
  path: string;
  updatedAt: string;
  writable: boolean;
}

const mockMemoryFiles: MockMemoryMeta[] = [
  { kind: 'claude-md', path: '/work/demo/CLAUDE.md', updatedAt: '2026-07-20T10:00:00Z', writable: true },
  {
    kind: 'auto-memory',
    path: '/home/dev/.claude/projects/-work-demo/memory/MEMORY.md',
    updatedAt: '2026-07-22T14:30:00Z',
    writable: true,
  },
  {
    kind: 'serena',
    path: '/work/demo/.serena/memories/architecture.md',
    updatedAt: '2026-07-18T09:15:00Z',
    writable: false, // demonstrates the read-only badge
  },
];

const mockMemoryStore = new Map<string, string>([
  [
    '/work/demo/CLAUDE.md',
    '# CLAUDE.md\n\nProject instructions for the demo app.\n\n- Strict TypeScript.\n- Conventional commits.\n',
  ],
  [
    '/home/dev/.claude/projects/-work-demo/memory/MEMORY.md',
    '- [User role](user_role.md) — senior full-stack engineer\n- [Deploy notes](deploy.md) — staging alias is d16\n',
  ],
  [
    '/work/demo/.serena/memories/architecture.md',
    '# Architecture\n\nSingle Go daemon + embedded React SPA.\n',
  ],
]);

/** Deterministic non-crypto content hash for mock base_hash round-trips. */
function mockHash(s: string): string {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return (h >>> 0).toString(16).padStart(8, '0');
}

const mockProjectRecs: Recommendation[] = [
  {
    id: 501,
    rule: 'R1',
    target_kind: 'tool',
    target: 'Bash',
    title: 'Auto-approve Bash(git *) for this project',
    detail: 'Bash was requested 34× and approved every time over the last 14 days.',
    evidence: { window: { from: '2026-07-10', to: '2026-07-24' }, counts: { requested: 34 } },
    baseline: null,
    status: 'proposed',
    created_at: '2026-07-23T12:00:00Z',
    updated_at: '2026-07-23T12:00:00Z',
  },
  {
    id: 502,
    rule: 'R2',
    target_kind: 'agent',
    target: 'implementation-agent',
    title: 'implementation-agent shows a rising failed-run share',
    detail: 'Behavior-failed-run share rose to 41% (prev window 22%).',
    evidence: { window: { from: '2026-07-10', to: '2026-07-24' }, counts: { failed: 9, runs: 22 } },
    baseline: {
      metric: 'behavior_failed_run_share',
      value: 0.41,
      per_day: false,
      window_days: 14,
      window: { from: '2026-07-10', to: '2026-07-24' },
      accepted_at: '2026-07-24T08:00:00Z',
    },
    status: 'accepted',
    created_at: '2026-07-22T09:00:00Z',
    updated_at: '2026-07-24T08:00:00Z',
  },
];

// --- Mock API ----------------------------------------------------------------

const delay = (ms: number): Promise<void> => new Promise((r) => setTimeout(r, ms));

// ── Accounts (multi-account, phase 7) ── mutable module state so
// create/delete round-trip inside a single mock session (mirrors mockRoutines
// below). The real single-account-machine fixture for the "unbound project"
// screenshot is verified live against the actual daemon, not this mock — so
// this fixture instead demos all three `connected` tri-states (true/false/
// null) across ≥2 accounts, which needs a second account to be visible at all
// (AccountsSection/AccountSelector render nothing below 2 accounts).
let mockAccounts: Account[] = [
  {
    key: 'default',
    configDir: '~/.claude',
    isDefault: true,
    connected: true,
    runnable: true,
    runnableCheckedAt: '2026-08-12T09:00:00Z',
    plan: 'max20x',
    ingested: true,
    projects: [],
  },
  {
    key: 'nabu-org',
    configDir: '~/.claude-nabu-org',
    isDefault: false,
    connected: false,
    runnable: false,
    runnableReason: 'Claude login required for this account',
    runnableCheckedAt: '2026-08-12T09:00:00Z',
    plan: 'pro',
    ingested: true,
    projects: ['/Users/user/work/orders-api'],
  },
  {
    key: 'sandbox',
    configDir: '~/.claude-sandbox',
    isDefault: false,
    connected: null,
    runnable: null,
    plan: '',
    ingested: false,
    projects: [],
  },
];

/** Per-project account bindings ('' = none) — session-scoped mock state. */
const mockBindings = new Map<string, string>();

function bindingFor(account: string): AccountBinding {
  return {
    account,
    effective: account === '' ? 'default' : account,
    configDir: account === '' ? '~/.claude' : `~/.claude-${account}`,
    source: account === '' ? 'default' : 'binding',
  };
}

export interface MockFilters {
  project?: string;
  status?: string;
  /** Workspace task id of a plan — mirrors the server's ?planTask= narrowing. */
  planTask?: number;
}

// ── Needs you (plan 097 phase 1) ── the mockup's three queue items
// (specs/097-needs-you-redesign/mockup/needs-you.html): a blocking phase
// decision, a phase whose only step is landing, and an autopilot question.
// Fixture strings are the mockup's own Ukrainian text, so a screenshot of this
// data reads the same as the mockup's.
const needsYouNow = Date.now();
const needsYouMinutesAgo = (min: number): string => new Date(needsYouNow - min * 60_000).toISOString();

const mockNeedsYouItems: NeedsYouItem[] = [
  // The decision card (D-7): a "test-first" guard stop over churn on an
  // already-landed test file — the mockup's "рішення" row.
  {
    kind: 'phase',
    sessionId: 0,
    sessionUuid: '',
    sessionName: 'Phase page redesign · Phase 4: Runs tab',
    projectSlug: 'swarmery',
    requestId: null,
    toolName: '',
    preview: 'Тест перейменувала фаза 2, а не ця. Зняти позначку?',
    question: '',
    asksQuestion: false,
    blockingSince: needsYouMinutesAgo(24),
    blockingSeconds: 24 * 60,
    termFocusUrl: null,
    phase: {
      taskId: 1013,
      planExternalId: '2026-11-20-phase-page-redesign',
      planTitle: 'Phase page redesign',
      phaseId: 1004,
      seq: 4,
      name: 'Runs tab',
    },
    state: {
      blocker: {
        code: 'decision-open',
        params: {
          decisionId: 'D-7',
          source: 'stop',
          trigger: 'criterion-impossible',
          question:
            "The flagged test '/phase/<seq>/ alone is Story' was removed in the already-landed phase-2 commit 8e10c54a (PR #1013), merged into this branch via 088ee6ab before this phase's own commits ran), as a rename to '/phase/<seq>/ alone is Overview' matching the Story→Overview rename (D-2), with no file left behind; this branch's test suite passes at the tip.",
        },
        since: needsYouMinutesAgo(24),
        headline: 'Тест перейменувала фаза 2, а не ця. Зняти позначку?',
        evidence: [
          { kind: 'pr', label: 'PR #1013', href: 'https://github.com/example/swarmery/pull/1013' },
          { kind: 'commit', label: 'коміт 8e10c54a' },
          { kind: 'merge', label: 'злиття 088ee6ab' },
          { kind: 'file', label: 'Plans.deepLink.test.tsx' },
          { kind: 'check', label: 'тест проходить на гілці' },
        ],
      },
      next: {
        id: 'answer-decision',
        enabled: true,
        options: [
          {
            id: 'false-alarm',
            label: 'Це хибна тривога — зняти позначку',
            consequence: 'Фаза продовжиться з перевірки. Нових комітів не буде, тест лишається як є.',
            recommended: true,
          },
          {
            id: 'allow-tdd-note',
            label: 'Дозволити зміну цього тесту в документі фази',
            consequence: 'Додам рядок TDD allow: у документ фази 4. Наступні такі зміни не зупинятимуть фазу.',
          },
        ],
      },
      others: [],
      story: {
        runOutcome: 'partial',
        criteriaBefore: 2,
        criteriaAfter: 2,
        criteriaTotal: 6,
        agentMessage: null,
        guardBlocks: 1,
        runs: 1,
      },
      checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
    },
  },
  // The merge-only card: every automatic criterion passed, only the landing
  // is left — the mockup's "злиття" row.
  {
    kind: 'phase',
    sessionId: 0,
    sessionUuid: '',
    sessionName: 'sdd-repo-specs · Phase 12: Review follow-ups',
    projectSlug: 'swarmery',
    requestId: null,
    toolName: '',
    preview: 'Усі 8 автоматичних критеріїв пройдені, рев’ю без зауважень. Гілку ще не надіслано, тому PR немає.',
    question: '',
    asksQuestion: false,
    blockingSince: needsYouMinutesAgo(5),
    blockingSeconds: 5 * 60,
    termFocusUrl: null,
    phase: {
      taskId: 1012,
      planExternalId: '2026-11-05-sdd-repo-specs',
      planTitle: 'sdd-repo-specs',
      phaseId: 1012,
      seq: 12,
      name: 'Review follow-ups',
    },
    state: {
      blocker: { code: 'not-pushed' },
      next: { id: 'push-pr', enabled: true },
      others: [],
      story: {
        runOutcome: 'completed',
        criteriaBefore: 0,
        criteriaAfter: 8,
        criteriaTotal: 8,
        agentMessage: null,
        guardBlocks: 0,
        runs: 1,
      },
      checks: { verifyVerdict: 'pass', verifyDetail: '', reviewVerdict: 'pass', reviewFindings: 0 },
    },
  },
  // The autopilot question: a session idle after committing its own files —
  // the mockup's "питання" row.
  {
    kind: 'question',
    sessionId: 6,
    sessionUuid: 'needs-you-autopilot',
    sessionName: 'Автопілот: автозакриття питань рев’ю',
    projectSlug: 'swarmery',
    requestId: null,
    toolName: '',
    preview: 'Агент закомітив свої два файли й чекає, що робити далі',
    question: 'Коміт 37aec7b3 містить лише його зміни. Сесія не блокує жодної фази, але простоює 3 хв.',
    asksQuestion: true,
    blockingSince: needsYouMinutesAgo(3),
    blockingSeconds: 3 * 60,
    termFocusUrl: null,
  },
];

/** Six "recurring tool error" advisor findings (rule T1 — a fixable error
 *  group filed by a triage run), counted as the mockup's "можуть зачекати" rail. */
const mockRecurringToolErrors: { name: string; count: number }[] = [
  { name: 'Read: file not found', count: 71 },
  { name: 'Bash: exit 1 (go test)', count: 52 },
  { name: 'Edit: old_string not unique', count: 38 },
  { name: 'WebFetch: 403', count: 24 },
  { name: 'Grep: path missing', count: 17 },
  { name: 'Bash: timeout 120s', count: 12 },
];

/** Phases whose check checkout the mock has \"prepared\" (`taskId/phaseId`). */
const mockCheckCheckouts = new Set<string>();

/** Projects whose default branch the mock has fast-forwarded. */
const mockFastForwarded = new Set<number>();

/** The mock's project checkout: three commits behind origin/main and clean,
 *  until a fast-forward brings it up to date. */
function mockProjectCheckout(projectId: number): ProjectCheckout {
  const done = mockFastForwarded.has(projectId);
  return {
    branch: 'main',
    defaultBranch: 'main',
    remoteRef: 'origin/main',
    behind: done ? 0 : 3,
    ahead: 0,
    dirtyFiles: [],
    blockingFiles: [],
    liveSessions: 0,
    canFastForward: !done,
    reason: done ? 'up-to-date' : '',
  };
}

export const mockApi = {
  async projects(): Promise<Project[]> {
    await delay(120);
    return mockProjects.map((p) => ({ ...p }));
  },

  async project(id: number | string): Promise<ProjectDetail> {
    await delay(140);
    const numeric = typeof id === 'number' ? id : Number.parseInt(id, 10);
    const found = mockProjects.find((p) => p.id === numeric);
    if (!found) throw new Error(`mock: project ${String(id)} not found`);
    const managed = found.plugin?.managed ?? false;
    const components: ProjectComponents = {
      agents: managed ? [{ name: 'tech-lead', source: 'local' }] : [],
      skills: managed ? [{ name: 'browser-verification', source: 'local' }] : [],
      commands: [],
      hooks: managed ? [{ name: 'session-start.sh', source: 'local' }] : [],
      counts: { agents: managed ? 1 : 0, skills: managed ? 1 : 0, commands: 0, hooks: managed ? 1 : 0 },
    };
    return {
      project: { ...found },
      components,
      stats: {
        sessions: found.sessions,
        tokens: found.tokens,
        costUsd: found.costUsd,
        firstSeen: found.firstSeen,
        lastActivity: found.lastActivity,
        recentSessions: mockSessions
          .filter((s) => s.projectSlug === found.slug)
          .slice(0, 10)
          .map((s) => ({
            id: s.id,
            sessionUuid: s.sessionUuid,
            title: s.title,
            status: s.status,
            startedAt: s.startedAt,
            model: s.model,
            tokens: s.tokens ?? null,
            costUsd: s.costUsd ?? null,
          })),
      },
    };
  },

  async projectsHealth(): Promise<ProjectHealth[]> {
    await delay(130);
    return mockProjects
      .filter((p) => !p.archived)
      .map((p, i) => ({
        id: p.id,
        slug: p.slug,
        name: p.name,
        pinned: p.pinned,
        tags: p.tags,
        isSystem: p.isSystem,
        costWeekUsd: p.costUsd !== null ? Number((p.costUsd / 4).toFixed(2)) : null,
        costPrevWeekUsd: p.costUsd !== null ? Number((p.costUsd / 5).toFixed(2)) : null,
        errorRate: i % 2 === 0 ? 0.042 : null,
        avgSessionMs: 22 * 60_000 + i * 5 * 60_000,
        lastActivity: p.lastActivity,
      }));
  },

  async projectPlugins(): Promise<ProjectPluginsResponse> {
    await delay(120);
    return {
      marketplaceVersion: '1.13.0',
      marketplaceName: 'swarmery',
      canWrite: true,
      plugins: [
        {
          name: 'core',
          description: 'Vendor-neutral agent-development core.',
          enabled: true,
          locked: true,
          // The incident this feature exists for: enabled here, installed elsewhere.
          status: 'missing',
          detail: 'enabled here, but installed only for /Volumes/Work/other/project',
        },
        {
          name: 'uav-pack',
          description: 'UAV/drone domain pack.',
          enabled: false,
          locked: false,
          status: 'unknown',
        },
        {
          name: 'lsp-pack',
          description: 'Semantic code-navigation pack: Serena LSP MCP server.',
          enabled: true,
          locked: false,
          status: 'ok',
        },
      ],
    };
  },

  async swarmMessages(projectId?: number): Promise<SwarmMessage[]> {
    await delay(120);
    return projectId === undefined || projectId === 0 || projectId === 2 ? mockSwarmMessages : [];
  },

  async swarmClaims(projectId?: number): Promise<SwarmClaims> {
    await delay(120);
    return projectId === undefined || projectId === 0 || projectId === 2
      ? mockSwarmClaims
      : { claims: [], conflicts: [] };
  },

  async sessions(filters: MockFilters = {}): Promise<SessionsResponse> {
    await delay(150);
    const sessions = mockSessions
      .filter((s) => {
        if (filters.project !== undefined && filters.project !== s.projectSlug) return false;
        if (filters.status !== undefined && filters.status !== s.status) return false;
        if (filters.planTask !== undefined && s.planGroup?.taskId !== filters.planTask) return false;
        return true;
      })
      .map((s) => ({ ...s }));
    return { sessions, nextCursor: null };
  },

  async session(id: number | string): Promise<SessionDetail> {
    await delay(180);
    const numeric = typeof id === 'number' ? id : Number.parseInt(id, 10);
    const found = Number.isNaN(numeric)
      ? [...mockDetails.values()].find((d) => d.sessionUuid === id)
      : mockDetails.get(numeric);
    if (!found) throw new Error(`mock: session ${String(id)} not found`);
    return { ...found };
  },

  async sessionHandoff(id: number | string): Promise<SessionHandoffResponse> {
    await delay(120);
    const numeric = typeof id === 'number' ? id : Number.parseInt(id, 10);
    const found = Number.isNaN(numeric)
      ? mockSessions.find((s) => s.sessionUuid === id)
      : mockSessions.find((s) => s.id === numeric);
    if (!found?.handoff) throw new Error(`mock: no handoff for session ${String(id)}`);
    return {
      markdown: MOCK_HANDOFF_MARKDOWN,
      path: found.handoff.path,
      createdAt: found.handoff.createdAt,
    };
  },

  async requestSessionHandoff(id: number): Promise<SessionHandoffRequest> {
    await delay(120);
    const found = mockSessions.find((s) => s.id === id);
    // Mock mode never spends tokens: no brief yet reads as "generating".
    return found?.handoff ? { status: 'ready', path: found.handoff.path } : { status: 'generating' };
  },

  async sessionContextHogs(id: number | string): Promise<ContextHogsReport> {
    await delay(140);
    const numeric = typeof id === 'number' ? id : Number.parseInt(id, 10);
    const found = Number.isNaN(numeric)
      ? mockSessions.find((s) => s.sessionUuid === id)
      : mockSessions.find((s) => s.id === numeric);
    if (!found) throw new Error(`mock: no transcript for session ${String(id)}`);
    return {
      tools: [
        { name: 'Read', calls: 66, estTokens: 95400 },
        { name: 'Bash', calls: 141, estTokens: 78200 },
        { name: 'Edit', calls: 32, estTokens: 24100 },
        { name: 'mcp__playwright__browser_snapshot', calls: 6, estTokens: 18800 },
        { name: 'Write', calls: 9, estTokens: 11400 },
        { name: 'Grep', calls: 27, estTokens: 6900 },
        { name: 'Glob', calls: 12, estTokens: 1200 },
        { name: 'TaskUpdate', calls: 14, estTokens: 600 },
        { name: 'WebFetch', calls: 2, estTokens: 540 },
        { name: 'TaskCreate', calls: 5, estTokens: 310 },
        { name: 'ToolSearch', calls: 3, estTokens: 280 },
        { name: '(unknown)', calls: 2, estTokens: 150 },
      ],
      turns: Array.from({ length: 48 }, (_, i) => ({
        seq: i + 1,
        cacheWrite: Math.round(4000 + 12000 * Math.abs(Math.sin(i * 1.7)) + (i % 7) * 900),
      })),
      totalEst: 237880,
      uninspected: 2,
      malformed: 1,
    };
  },

  async statsToday(): Promise<StatsToday> {
    await delay(100);
    return { ...mockStatsToday };
  },

  async statsOverview(day: string): Promise<StatsOverview> {
    await delay(120);
    return mockStatsOverview(day);
  },

  async health(): Promise<HealthResponse> {
    await delay(60);
    return { ...mockHealth };
  },

  // analytics
  async timeseries(
    metric: AnalyticsMetric,
    group: AnalyticsDimension,
    range: AnalyticsRangeArg = {},
  ): Promise<TimeseriesResp> {
    await delay(140);
    return mockTimeseries(metric, group, range);
  },

  async breakdown(by: AnalyticsDimension, range: AnalyticsRangeArg = {}): Promise<BreakdownResp> {
    await delay(120);
    return mockBreakdown(by, range);
  },

  async matrix(
    rows: 'agent' | 'skill',
    metric: 'runs' | 'cost' = 'runs',
    range: AnalyticsRangeArg = {},
  ): Promise<MatrixResp> {
    await delay(120);
    return mockMatrix(rows, metric, range);
  },

  async toolStats(range: AnalyticsRangeArg = {}, agent?: string): Promise<ToolsResp> {
    await delay(120);
    return mockToolStats(range, agent);
  },

  async skillStats(range: AnalyticsRangeArg = {}, agent?: string): Promise<SkillsResp> {
    await delay(120);
    return mockSkillStats(range, agent);
  },

  async durations(range: AnalyticsRangeArg = {}): Promise<DurationsResp> {
    await delay(100);
    return mockDurations(range);
  },

  async errorGroups(range: AnalyticsRangeArg = {}): Promise<ErrorsResp> {
    await delay(110);
    return mockErrorGroups(range);
  },

  // analytics uplift (fusion phase 14)
  async autonomy(range: AnalyticsRangeArg = {}): Promise<AutonomyResp> {
    await delay(90);
    return mockAutonomy(range);
  },

  async productivity(range: AnalyticsRangeArg = {}): Promise<ProductivityResp> {
    await delay(120);
    return mockProductivity(range);
  },

  async funnel(range: AnalyticsRangeArg = {}): Promise<FunnelResp> {
    await delay(90);
    return mockFunnel(range);
  },

  async playbookStats(range: AnalyticsRangeArg = {}): Promise<PlaybookRollup[]> {
    await delay(90);
    return mockPlaybookStats(range);
  },

  async usage(): Promise<UsageResp> {
    await delay(80);
    return mockUsage();
  },

  // retro loop — empty shells (no retro fixtures yet)
  async retroAgents(): Promise<RetroAgentsResp> {
    await delay(120);
    return {
      from: '',
      to: '',
      approx: false,
      main: { cost_usd: 0, tokens_out: 0, errors: 0 },
      agents: [],
    };
  },

  async retroFriction(): Promise<RetroFrictionResp> {
    await delay(120);
    return {
      denied_tools: [],
      error_groups: [
        {
          key: 'bash:exit-1:npm-test',
          example: 'npm test exited with code 1',
          count: 6,
          last_ts: '2026-07-12T09:30:00Z',
          sessions: ['8f3a1c20-0000-4000-8000-000000000001'],
        },
        {
          key: 'read:enoent:config',
          example: 'ENOENT: no such file or directory, open config.json',
          count: 5,
          last_ts: '2026-07-12T08:10:00Z',
          sessions: ['8f3a1c20-0000-4000-8000-000000000002'],
          triage: { state: 'untriaged' },
        },
        {
          key: 'bash:timeout:build',
          example: 'command timed out after 120s',
          count: 4,
          last_ts: '2026-07-11T17:00:00Z',
          sessions: [],
          triage: { state: 'fix_proposed', recommendationId: 41 },
        },
        {
          key: 'edit:stale-read:file',
          example: 'File has been modified since read',
          count: 3,
          last_ts: '2026-07-11T12:00:00Z',
          sessions: [],
          triage: { state: 'tracked', recommendationId: 40 },
        },
        {
          key: 'web:fetch:404',
          example: 'WebFetch failed: 404',
          count: 2,
          last_ts: '2026-07-10T12:00:00Z',
          sessions: [],
          triage: {
            state: 'untriaged',
          },
        },
      ],
      approvals: { resolved: 0, avg_resolve_sec: null, wait_total_min: 0, pending: 0 },
      approx: false,
    };
  },

  async retroLessons(): Promise<RetroLessonsResp> {
    await delay(120);
    return { lessons: [] };
  },

  async retroLessonGroups(): Promise<RetroLessonGroupsResp> {
    await delay(120);
    return { groups: [] };
  },

  async retroTasks(): Promise<RetroTasksResp> {
    await delay(120);
    return { tasks: [] };
  },

  // retro phase 3 — advisor recommendations: the six recurring-tool-error
  // findings the needs-you mockup's "можуть зачекати" rail lists (plan 097 phase 1).
  async retroRecommendations(): Promise<RecommendationsResp> {
    await delay(120);
    return {
      recommendations: mockRecurringToolErrors.map((e, i) => ({
        id: 200 + i,
        rule: 'T1',
        target_kind: 'error_group',
        target: e.name,
        title: e.name,
        detail: `${e.name} сталося ${String(e.count)} разів за 7 днів.`,
        evidence: { count: e.count },
        baseline: null,
        status: 'proposed',
        created_at: needsYouMinutesAgo(60 * 24 * (i + 1)),
        updated_at: needsYouMinutesAgo(60 * 24 * (i + 1)),
      })),
    };
  },

  // needs-you (plan 097 phase 1): the mockup's three queue items.
  async needsYou(): Promise<NeedsYouResponse> {
    await delay(120);
    return { items: mockNeedsYouItems.map((i) => ({ ...i })), generatedAt: new Date(needsYouNow).toISOString() };
  },

  async patchRecommendation(
    id: number,
    status: 'accepted' | 'dismissed',
  ): Promise<Recommendation> {
    await delay(80);
    return {
      id,
      rule: 'R1',
      target_kind: 'tool',
      target: 'Bash',
      title: 'Add auto-approve rule for Bash',
      detail: 'mock recommendation',
      evidence: {},
      baseline: null,
      status,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    };
  },

  async advise(): Promise<AdviseStats> {
    await delay(150);
    return { proposed: 0, updated: 0, adopted: 0, verified: 0 };
  },

  // fusion phase 12 — project memory surface + project-scoped insights.
  async projectRecommendations(_project: string | number): Promise<RecommendationsResp> {
    await delay(120);
    return { recommendations: mockProjectRecs };
  },

  async memoryList(_project: string | number): Promise<MemoryListResp> {
    await delay(110);
    return {
      files: mockMemoryFiles.map((f) => ({
        kind: f.kind,
        path: f.path,
        name: f.path.split('/').pop() ?? f.path,
        sizeBytes: new TextEncoder().encode(mockMemoryStore.get(f.path) ?? '').length,
        updatedAt: f.updatedAt,
        writable: f.writable,
      })),
    };
  },

  async memoryFile(_project: string | number, path: string): Promise<MemoryFileContent> {
    await delay(80);
    const meta = mockMemoryFiles.find((f) => f.path === path);
    const content = mockMemoryStore.get(path) ?? '';
    return {
      path,
      kind: meta?.kind ?? 'claude-md',
      content,
      hash: mockHash(content),
      writable: meta?.writable ?? true,
    };
  },

  async putMemoryFile(
    _project: string | number,
    path: string,
    content: string,
  ): Promise<MemoryFileContent> {
    await delay(140);
    mockMemoryStore.set(path, content);
    const meta = mockMemoryFiles.find((f) => f.path === path);
    if (meta) meta.updatedAt = new Date().toISOString();
    return {
      path,
      kind: meta?.kind ?? 'claude-md',
      content,
      hash: mockHash(content),
      writable: true,
    };
  },

  // agent-memory phase 3 — auto-memory index consolidation. The mock always
  // reports a dry run: the demo dataset has no files to move.
  async consolidateMemory(dir: string, dryRun: boolean): Promise<MemoryConsolidateResp> {
    await delay(160);
    const plan = {
      dir,
      indexPath: `${dir}/MEMORY.md`,
      indexBytes: 4096,
      totalLines: 12,
      closedCount: 4,
      closedShare: 4 / 12,
      closedDir: `${dir}/closed`,
      move: [
        {
          title: 'Order line items',
          file: 'order-line-items.md',
          hook: 'DONE 2026-07-27: line-item CRUD shipped.',
          lineNo: 3,
          reason: 'closed marker, no open tail',
        },
      ],
      keep: [
        {
          title: 'Checkout rollout',
          file: 'checkout-rollout.md',
          hook: 'MERGED 2026-08-24; OPEN: flip the guard.',
          lineNo: 5,
          reason: 'kept: referenced by [[link]] from an open memory',
        },
      ],
    };
    // `result` is ABSENT on a dry run, never present-and-undefined
    // (exactOptionalPropertyTypes).
    if (dryRun) return { dryRun, plan };
    return {
      dryRun,
      plan,
      result: { moved: [], closedDir: plan.closedDir, indexPath: plan.indexPath },
    };
  },

  // memory-engineering phase 2 — stale-fact lint. One finding so the panel has
  // something to point at in the demo dataset.
  async memoryLint(_project: string | number): Promise<MemoryLintReport> {
    await delay(100);
    const index = mockMemoryFiles.find((f) => f.kind === 'auto-memory');
    const file = index?.path ?? '/home/dev/.claude/projects/-work-demo/memory/MEMORY.md';
    const dir = file.slice(0, file.lastIndexOf('/'));
    return {
      dir,
      project: '/work/demo',
      files: 1,
      claims: 3,
      findings: [
        {
          file,
          lineNo: 5,
          pr: 212,
          claim: 'PR #212 open: settings.local.json as implicit overlay',
          mergeSha: 'a1b2c3d4e5f60718293a4b5c6d7e8f9012345678',
          mergedAt: new Date(Date.now() - 9 * 86_400_000).toISOString(),
        },
      ],
    };
  },

  async docs(): Promise<DocMeta[]> {
    await delay(90);
    return mockDocs.map(({ slug, title, file, lang }) => ({ slug, title, file, lang }));
  },

  async doc(slug: string): Promise<DocDetail> {
    await delay(110);
    const found = mockDocs.find((d) => d.slug === slug);
    if (!found) throw new Error(`mock: doc ${slug} not found`);
    return { ...found };
  },

  // phase 3.5: workspaces
  async tasks(): Promise<TaskSummary[]> {
    await delay(120);
    return mockTasks.map((t) => ({ ...t }));
  },

  async task(id: number | string): Promise<TaskDetail> {
    await delay(140);
    const numeric = typeof id === 'number' ? id : Number.parseInt(id, 10);
    return mockTaskDetail(Number.isNaN(numeric) ? id : numeric);
  },

  // --- fusion phase 1/3 — task board + dispatcher (mutable in-memory board) ---

  async boardTasks(projectId?: number, boardColumn?: BoardColumn): Promise<BoardTask[]> {
    await delay(90);
    return mockBoard
      .filter((t) => (projectId === undefined || t.projectId === projectId))
      .filter((t) => (boardColumn === undefined || t.boardColumn === boardColumn))
      .map((t) => ({ ...t }));
  },

  // --- fusion phase 10: epics + plan-doc editor ---
  async epics(projectId?: number): Promise<Epic[]> {
    await delay(90);
    return mockEpics
      .filter((e) => projectId === undefined || e.projectId === projectId)
      .map((e) => ({ ...e, phases: e.phases.map((p) => ({ ...p })) }));
  },

  /** GET …/phases/{phaseId}/state (mockup harness, plan 001 phase 8): the
   *  mock used to answer 502 (no route at all), so the Overview tab's
   *  pipeline strip never rendered offline. Derived from the same EpicPhase
   *  fields the real daemon's phasestate package reads, close enough for the
   *  pipeline strip and the state block to read true — not a reimplementation
   *  of its blocker precedence, which stays server-side. */
  async phaseState(taskId: number, phaseId: number): Promise<PhaseState> {
    await delay(80);
    const epic = mockEpics.find((e) => e.taskId === taskId);
    const phase = epic?.phases.find((p) => p.id === phaseId);
    if (epic === undefined || phase === undefined) {
      throw new Error(`mock: phase ${String(phaseId)} of task ${String(taskId)} not found`);
    }
    const latestReview = (phase.reviews ?? [])[0];
    return {
      blocker: mockPhaseBlocker(epic.phases, phase),
      next: null,
      others: [],
      story: {
        runOutcome: phase.runOutcome,
        criteriaBefore: phase.runCheckboxesBefore,
        criteriaAfter: phase.checkboxesDone,
        criteriaTotal: phase.checkboxesTotal,
        agentMessage: null,
        guardBlocks: 0,
        runs: phase.runState === 'idle' ? 0 : 1,
      },
      checks: {
        verifyVerdict: phase.verifyVerdict ?? '',
        verifyDetail: phase.verifyDetail ?? '',
        reviewVerdict: latestReview?.verdict ?? '',
        reviewFindings: 0,
      },
    };
  },

  /** GET …/phases/{phaseId}/files — the fixture's one phase with real numbers
   *  (phase 13: 7 files, matching its prior forecast); every other mock phase
   *  answers "never measured", same as before this harness. */
  async phaseFiles(taskId: number, phaseId: number): Promise<PhaseFiles> {
    await delay(70);
    return (
      mockPhaseFiles[`${String(taskId)}:${String(phaseId)}`] ?? {
        files: null,
        measuredAt: '',
        live: false,
        reason: '',
      }
    );
  },

  // --- landing Phase 5: project code host, phase review, land ---
  /** GET /api/projects/{id}/vcs. The swarmery project (3) is signed in; every
   *  other project demos the sign-in banner's SSH + missing-token variant. */
  async projectVcs(projectId: number): Promise<VcsInfo> {
    await delay(60);
    const signedIn = projectId === 3;
    return {
      provider: 'github',
      host: 'github.com',
      terms: MOCK_TERMS,
      remote: signedIn
        ? { url: 'https://github.com/acme/swarmery.git', present: true, protocol: 'https' }
        : { url: 'git@github.com:acme/project.git', present: true, protocol: 'ssh' },
      auth: signedIn
        ? { status: 'ok', login: 'octocat', source: 'cli' }
        : { status: 'missing', login: '', source: 'none' },
      baseBranch: '',
      allowPushToBase: false,
      source: 'host',
      cliLogin: 'gh auth login --hostname github.com',
      askProvider: false,
    };
  },

  // --- landing Phase 8: dashboard sign-in (device code / pasted token) ---
  /** POST /api/projects/{id}/vcs/login {"method":"device"} → 202. */
  async startVcsLogin(): Promise<VcsLoginStart> {
    await delay(120);
    return {
      loginId: 'mock-login',
      userCode: 'WDJB-MJHT',
      verificationUri: 'https://github.com/login/device',
      expiresIn: 900,
      interval: 5,
    };
  },

  /** GET /api/projects/{id}/vcs/login/{loginId} — the mock host grants at once. */
  async pollVcsLogin(): Promise<VcsLoginPoll> {
    await delay(80);
    return { status: 'ok', login: 'octocat', interval: 5 };
  },

  /** POST /api/projects/{id}/vcs/login {"method":"token"} — any token is accepted. */
  async submitVcsToken(): Promise<VcsTokenResult> {
    await delay(150);
    return { status: 'ok', login: 'octocat' };
  },

  /** GET …/phases/{phaseId}/review — a one-commit diff over the seeded phase's
   *  own verdict and landing, so the Review tab shows that phase's state. */
  async phaseReview(taskId: number, phaseId: number): Promise<PhaseReview> {
    await delay(80);
    const phase = mockEpics.find((e) => e.taskId === taskId)?.phases.find((p) => p.id === phaseId);
    if (phase === undefined) throw new Error('phase not found');
    if (phase.runState === 'idle') throw new Error('this phase has no run branch yet');
    const path = `internal/phase${String(phase.seq)}/handler.go`;
    return {
      base: 'a1b2c3d4e5f60718',
      branch: `swarm/phase-${String(phaseId)}`,
      headerBranch: '',
      commits: [{ sha: '4f2e9c1a7b3d5e6f', subject: `feat: ${phase.name.toLowerCase()}` }],
      files: [{ path, additions: 3, deletions: 1 }],
      patch: `diff --git a/${path} b/${path}\n--- a/${path}\n+++ b/${path}\n@@ -1,2 +1,4 @@\n package phase\n-// TODO\n+\n+// Handler serves the phase.\n+func Handler() {}\n`,
      patchTruncated: false,
      verifyVerdict: phase.verifyVerdict,
      verifyDetail: phase.verifyDetail,
      landing: { ...phase.landing },
      terms: MOCK_TERMS,
    };
  },

  /** POST …/phases/{phaseId}/land — moves the seeded phase along the
   *  lifecycle (push → pushed, pr → pr_open with a link, return → returned). */
  async landPhase(taskId: number, phaseId: number, body: PhaseLandRequest): Promise<PhaseLandResponse> {
    await delay(300);
    const phase = mockEpics.find((e) => e.taskId === taskId)?.phases.find((p) => p.id === phaseId);
    if (phase === undefined) throw new Error('phase not found');
    const number = 100 + phaseId;
    const landing: PhaseLanding =
      body.action === 'pr'
        ? mockLanding({
            state: 'pr_open',
            prUrl: `https://github.com/acme/swarmery/pull/${String(number)}`,
            prNumber: number,
            prProvider: 'github',
          })
        : mockLanding({ state: body.action === 'push' ? 'pushed' : 'returned' });
    phase.landing = landing;
    const base = { branch: `swarm/phase-${String(phaseId)}`, base: 'main', action: body.action, landing };
    // The daemon answers push/pr with the provider vocabulary; a return carries none.
    return body.action === 'return' ? base : { ...base, terms: MOCK_TERMS };
  },

  /** POST …/orphan-branch/land — pretends the stranded branch got its change request. */
  async landOrphanBranch(_taskId: number, branch: string): Promise<OrphanLandResponse> {
    await delay(300);
    const number = 900 + Number(branch.replace(/^swarm\/phase-/, '').slice(-2));
    return {
      branch,
      base: 'main',
      url: `https://github.com/acme/swarmery/pull/${String(number)}`,
      number,
      terms: MOCK_TERMS,
    };
  },

  /** POST …/phases/{phaseId}/landing/refresh — re-reads the seeded phase's
   *  change request: the stored status with a fresh checkedAt (an open one with
   *  no status yet reads as open, CI pending, review required). */
  async refreshPhaseLanding(taskId: number, phaseId: number): Promise<PhaseLanding> {
    await delay(250);
    const phase = mockEpics.find((e) => e.taskId === taskId)?.phases.find((p) => p.id === phaseId);
    if (phase === undefined) throw new Error('phase not found');
    const { landing } = phase;
    if (landing.state !== 'pr_open' && landing.state !== 'merged') {
      throw new Error('this phase has no change request to refresh');
    }
    const prev: NonNullable<PhaseLanding['prStatus']> = landing.prStatus ?? {
      state: 'open',
      draft: false,
      ci: 'pending',
      review: 'review_required',
      checkedAt: '',
    };
    phase.landing = { ...landing, prStatus: { ...prev, checkedAt: new Date().toISOString() } };
    return phase.landing;
  },

  /** The check checkout of a phase (plan 102): none until prepared, then a
   *  ready one on the run branch — the mock never fetches, so it answers like
   *  an offline daemon would after a POST. */
  async projectCheckout(projectId: number): Promise<ProjectCheckout> {
    await delay(60);
    return mockProjectCheckout(projectId);
  },

  async fastForwardProjectCheckout(projectId: number, _confirmLiveSessions: boolean): Promise<ProjectFastForwardResult> {
    await delay(300);
    mockFastForwarded.add(projectId);
    return {
      oldCommit: '1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b',
      newCommit: '9f8e7d6c5b4a39281706f5e4d3c2b1a098765432',
      status: mockProjectCheckout(projectId),
    };
  },

  async checkCheckout(taskId: number, phaseId: number, prepare: boolean): Promise<CheckCheckout> {
    await delay(prepare ? 400 : 60);
    const key = `${String(taskId)}/${String(phaseId)}`;
    if (prepare) mockCheckCheckouts.add(key);
    if (!mockCheckCheckouts.has(key)) return { exists: false };
    return {
      exists: true,
      path: `/Users/dev/.swarmery/worktrees/demo/check-${String(phaseId)}`,
      repoRoot: '/Users/dev/code/demo',
      ref: `origin/swarm/phase-${String(phaseId)}`,
      refKind: 'run-branch',
      commit: '3f2a9c1d7b6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a',
      subject: 'feat: the change this phase made',
      fetched: false,
      dirtyFiles: [],
    };
  },

  /** Phase-run diagnosis. Derived from the seeded phase so the modal renders the
   * same story the row's chip tells — incl. the null `criteriaBefore` path on
   * phases whose baseline was never measured. */
  async phaseDiagnosis(taskId: number, phaseId: number): Promise<PhaseDiagnosis> {
    await delay(70);
    const epic = mockEpics.find((e) => e.taskId === taskId);
    const phase = epic?.phases.find((p) => p.id === phaseId);
    if (phase === undefined) throw new Error('phase not found');
    const blockers: PhaseBlocker[] =
      phase.runOutcome === 'noop'
        ? [
            {
              kind: 'dep-unmerged',
              summary: 'phase 2 is ticked but its branch was never merged',
              detail: 'swarm/phase-2 · 3 commits ahead of dev',
              branch: 'swarm/phase-2',
              commitsAhead: 3,
              base: 'dev',
            },
            {
              kind: 'branch-dirty',
              summary: 'this phase’s run branch already holds commits',
              detail:
                'swarm/phase-4 · 2 commits ahead\n  feat: scaffold rollup query\n  wip: graph edges',
              branch: 'swarm/phase-4',
              commitsAhead: 2,
              base: 'dev',
            },
          ]
        : phase.guardDecision != null
          ? [
              {
                kind: 'decision-open',
                summary: `The run stopped (criterion-impossible) and is waiting for your answer to ${phase.guardDecision.decisionId}`,
                detail: phase.guardDecision.reason ?? phase.guardDecision.question,
                decisionId: phase.guardDecision.decisionId,
                trigger: 'criterion-impossible',
              },
              {
                kind: 'branch-awaits-decision',
                summary: `Branch swarm/phase-${String(phase.id)} holds the stopped run's 1 commit — answer the decision and a retry continues on it`,
                detail: 'feat(swarmery): base wash, 8px gaps, and list/detail/rail islands\nmeasured against the currently checked-out branch dev',
                branch: `swarm/phase-${String(phase.id)}`,
                commitsAhead: 1,
                base: 'dev',
              },
              {
                kind: 'orphan-branch',
                summary: 'swarm/phase-45263 holds 5 commits but matches no phase in this plan',
                detail: 'swarm/phase-45263 → 5 commits ahead, measured against the currently checked-out branch dev',
                branch: 'swarm/phase-45263',
                commitsAhead: 5,
                base: 'dev',
              },
            ]
          : [];
    return {
      phaseId: phase.id,
      seq: phase.seq,
      name: phase.name,
      runOutcome: phase.runOutcome,
      verifyVerdict: phase.verifyVerdict,
      verifyDetail: phase.verifyDetail,
      criteriaTotal: phase.checkboxesTotal,
      criteriaBefore: phase.runCheckboxesBefore,
      criteriaAfter: phase.checkboxesDone,
      runStartedAt: phase.runStartedAt,
      runEndedAt: phase.runEndedAt,
      runError: phase.runError,
      blockers,
      agentMessage:
        phase.runSessionUuid === null
          ? null
          : {
              sessionUuid: phase.runSessionUuid,
              text: 'I could not start on this phase: the dependency it builds on is marked done but its work is not on the base branch, so the files it references do not exist yet',
              truncated: true,
            },
    };
  },

  async planDoc(taskId: number, path: string): Promise<PlanDoc> {
    await delay(60);
    // Mockup harness (7012): phase 13's own 9 criteria — 7 auto (2 of them
    // red, their tests not written yet), 1 `[MANUAL]`, 1 `[LAND]` — the exact
    // split the doc asks the fixture to carry.
    if (taskId === 7012 && path === 'phase-13.md') {
      return {
        path,
        content:
          '# Phase 13 — Перенесення планів у specs/\nStatus: In progress\n**Covers:** SC-15, SC-16\n' +
          '**Repo:** `swarmery` · **Branch:** `swarm/phase-13` · **Depends on:** 11, 12 · **Estimate:** XL\n\n' +
          '## Goal\n\nКоманда `swarmery migrate-plans --dry-run|--apply` (пакет `internal/planmigrate`), таблиця `task_aliases` ' +
          'з розв\'язанням старих id в API та адресах, і демон, який стартує без кореня workspace.\n\n' +
          '## Decisions\n\n- Номер плану дається за датою старту, у порядку старих тек.\n' +
          '- План з активним запуском пропускається, його переносять пізніше тією ж командою.\n' +
          '- Стара тека лишається з суфіксом `.migrated`, доки оператор не прибере її сам.\n\n' +
          '## Acceptance Criteria\n\n' +
          '- [x] застарілі плани проінвентаризовано і пронумеровано\n' +
          '- [x] найсвіжіший план перенесено в `specs/NNN-<slug>/`\n' +
          '- [x] `README.md` несе рядок `**Started:** … · **Status:** active`\n' +
          '- [x] послідовність фаз зберігається в таблиці README\n' +
          '- [x] `swarmery plan-check` не бачить конфліктів номерів\n' +
          '- [ ] `go test ./internal/planstate/...` green — `TestRenumber_SkipsTakenNumbers` red\n' +
          '- [ ] `npm run build` green — `docOutline.test.ts` red on the moved path\n' +
          '- [ ] [MANUAL] оператор звіряє перенесений план з оригіналом на диску\n' +
          '- [ ] [LAND] phase PR merged into main\n\n' +
          '## Copy-paste Agent Prompt\n\n```\n' +
          Array.from({ length: 64 }, (_, i) => `step ${String(i + 1)}`).join('\n') +
          '\n```\n\n## Completion Report\n',
      };
    }
    // Complete plan (7011): docs exercise the plan rail's Summary tab
    // derivation — all boxes ticked + a `## Execution record` section.
    if (taskId === 7011) {
      if (path === 'README.md') {
        return {
          path,
          content:
            '# Plan-doc lifecycle\n\nObjective: plan dirs become first-class epics — scanned, tracked, editable from the dashboard.\n\n| # | Phase | Doc | Depends on |\n|---|-------|-----|------------|\n| 1 | Ingest: plan dir scanner | `phase-1.md` | — |\n| 2 | Plans page lifecycle controls | `phase-2.md` | 1 |\n',
        };
      }
      if (path === 'SUMMARY.md') {
        return {
          path,
          content:
            '## What shipped\n\n- plan-dir scanner indexes every workspace plan into `epic_phases`\n- Plans page lifecycle controls (Pause / Resume / Archive / Restore)\n- checkbox rollups drive plan status end to end\n',
        };
      }
      // The business-level spec the Spec tab renders — same 3 criteria the
      // epic's `spec` coverage object scores.
      if (path === 'spec.md') {
        return {
          path,
          content:
            '# Spec — plan-doc lifecycle\n\n**Problem.** Workspace plan dirs are invisible infrastructure; nothing tracks or edits them from the dashboard.\n\n## User stories\n\n- As an operator, I want plan dirs scanned into first-class epics so I can track them without opening the workspace.\n\n## Acceptance criteria\n\n- [ ] **SC-1** — plan dirs are scanned into epics\n- [ ] **SC-2** — lifecycle controls act on plan files\n- [ ] **SC-3** — plan status derives from checkbox rollups\n',
        };
      }
      const boxes = path === 'phase-2.md' ? 6 : 4;
      const criteria = Array.from(
        { length: boxes },
        (_, i) => `- [x] criterion ${String(i + 1)} verified`,
      ).join('\n');
      return {
        path,
        content: `# ${path}\n\n## Acceptance criteria\n${criteria}\n\n## Execution record\n- \`make test\` green (store 84.2%)\n- \`npm run build\` green (tsc + vite)\n- commit \`feat(swarmery): ${path.replace('.md', '')} shipped\`\n`,
      };
    }
    return {
      path,
      content: `# ${path}\n\nMock plan document.\n\n## Acceptance criteria\n- [x] first\n- [ ] second\n`,
    };
  },

  async togglePlanCheckbox(_taskId: number, path: string, line: number, done: boolean): Promise<PlanDoc> {
    await delay(60);
    const lines = [
      `# ${path}`,
      '',
      'Mock plan document.',
      '',
      '## Acceptance criteria',
      '- [x] first',
      '- [ ] second',
    ];
    const cur = lines[line];
    if (cur !== undefined) {
      lines[line] = cur.replace(/\[.\]/, done ? '[x]' : '[ ]');
    }
    return { path, content: lines.join('\n') + '\n', backup: '.backups/mock/doc.md' };
  },

  async createBoardTask(input: {
    projectId: number;
    title: string;
    prompt: string;
    priority?: string;
    model?: string;
    playbook?: string;
    agent?: string;
    fileScope?: string[];
    labels?: string[];
    dependencies?: string[];
    boardColumn?: BoardColumn;
  }): Promise<BoardTask> {
    await delay(120);
    const title = input.title.trim();
    const prompt = input.prompt.trim();
    if (title === '' || prompt === '') throw new Error('title and prompt are required');
    const priority = input.priority ?? 'normal';
    if (!MOCK_PRIORITIES.has(priority)) throw new Error(`invalid priority ${priority}`);
    mockBoardSeq += 1;
    const created = boardTask({
      id: mockBoardSeq,
      externalId: `T-${mockBoardSeq.toString(36)}`,
      projectId: input.projectId,
      title,
      prompt,
      priority: priority as BoardTask['priority'],
      boardColumn: input.boardColumn ?? 'triage',
      ...(input.model !== undefined ? { model: input.model } : {}),
      ...(input.playbook !== undefined && input.playbook !== '' ? { playbook: input.playbook } : {}),
      ...(input.agent !== undefined && input.agent !== '' ? { agent: input.agent } : {}),
      ...(input.fileScope !== undefined ? { fileScope: input.fileScope } : {}),
      // Mirrors normalizeLabels server-side (0049): lowercase, trim, dedupe.
      ...(input.labels !== undefined
        ? { labels: [...new Set(input.labels.map((l) => l.trim().toLowerCase()).filter((l) => l !== ''))] }
        : {}),
      ...(input.dependencies !== undefined ? { dependencies: input.dependencies } : {}),
      columnMovedAt: input.boardColumn !== undefined && input.boardColumn !== 'triage' ? iso(0) : null,
      createdAt: iso(0),
    });
    mockBoard = [created, ...mockBoard];
    return { ...created };
  },

  async deleteBoardTask(id: number): Promise<void> {
    await delay(90);
    const cur = mockBoard.find((t) => t.id === id);
    if (cur === undefined) throw new Error('task not found');
    // Mirror the Go running guard so the demo surfaces the same 409 copy.
    if (cur.status === 'running') {
      throw new Error(
        'task is running — move it to done or archived first (that stops it and reclaims the worktree)',
      );
    }
    mockBoard = mockBoard.filter((t) => t.id !== id);
  },

  async patchBoardTask(id: number, patch: {
    boardColumn?: BoardColumn;
    title?: string;
    prompt?: string;
    priority?: string;
    model?: string | null;
    playbook?: string | null;
    agent?: string | null;
    fileScope?: string[];
    dependencies?: string[];
    paused?: boolean;
    userPaused?: boolean;
  }): Promise<BoardTask> {
    await delay(90);
    const cur = mockBoard.find((t) => t.id === id);
    if (cur === undefined) throw new Error('task not found');
    // Mirror the Go legalTransition guard so the demo surfaces the same 4xx.
    if (patch.boardColumn !== undefined && cur.boardColumn === 'done' && patch.boardColumn === 'in_progress') {
      throw new Error('illegal transition done→in_progress (recovery is dispatcher-owned)');
    }
    if (patch.priority !== undefined && !MOCK_PRIORITIES.has(patch.priority)) {
      throw new Error(`invalid priority ${patch.priority}`);
    }
    const next: BoardTask = {
      ...cur,
      ...(patch.boardColumn !== undefined ? { boardColumn: patch.boardColumn } : {}),
      ...(patch.title !== undefined ? { title: patch.title.trim() } : {}),
      ...(patch.prompt !== undefined ? { prompt: patch.prompt.trim() } : {}),
      ...(patch.priority !== undefined ? { priority: patch.priority as BoardTask['priority'] } : {}),
      ...(patch.model !== undefined ? { model: patch.model } : {}),
      ...(patch.playbook !== undefined ? { playbook: patch.playbook === '' ? null : patch.playbook } : {}),
      ...(patch.agent !== undefined ? { agent: patch.agent === '' ? null : patch.agent } : {}),
      ...(patch.fileScope !== undefined ? { fileScope: patch.fileScope } : {}),
      ...(patch.dependencies !== undefined ? { dependencies: patch.dependencies } : {}),
      ...(patch.paused !== undefined ? { paused: patch.paused } : {}),
      ...(patch.userPaused !== undefined ? { userPaused: patch.userPaused } : {}),
      ...(patch.boardColumn !== undefined && patch.boardColumn !== cur.boardColumn
        ? { columnMovedAt: iso(0) }
        : {}),
    };
    mockBoard = mockBoard.map((t) => (t.id === id ? next : t));
    return { ...next };
  },

  async dispatch(): Promise<DispatchStatus> {
    await delay(70);
    const running = mockBoard.filter((t) => t.boardColumn === 'in_progress' && !t.paused).length;
    return {
      enabled: true,
      globalPaused: false,
      maxConcurrent: 2,
      maxWorktrees: 4,
      activeRuns: running,
      freeSlots: Math.max(0, 2 - running),
      pausedScopes: [],
    };
  },

  // --- fusion phase 13 — playbooks ---

  async playbooks(_projectId?: number): Promise<Playbook[]> {
    await delay(70);
    return mockPlaybooks.map((p) => ({ ...p, stages: p.stages.map((s) => ({ ...s })) }));
  },

  async duplicatePlaybook(_projectId: number, name: string): Promise<DuplicatePlaybookResponse> {
    await delay(120);
    const path = `/Volumes/Work/demo/.claude/playbooks/${name}.md`;
    return { name, path, hint: `edit ${path} — project files override built-ins` };
  },

  // --- fusion phase 8 — planning mode ---

  async planningFiles(projectId: number): Promise<PlanFilesList> {
    await delay(60);
    return mockPlanning[projectId]?.status === 'awaiting_review' ? mockStageFiles : { files: [], truncated: false };
  },

  async planningDoc(projectId: number, path: string): Promise<PlanDoc> {
    await delay(40);
    const content = mockPlanning[projectId]?.status === 'awaiting_review' ? (mockStageDocs[path] ?? '') : '';
    return { path, content };
  },

  async planningCritique(projectId: number): Promise<PlanCritique | null> {
    await delay(60);
    return mockCritiques[projectId] ?? null;
  },

  async runPlanningCritique(projectId: number): Promise<PlanCritique> {
    await delay(80);
    const run: PlanCritique = {
      status: 'running',
      points: [],
      notChecked: '',
      rawReply: '',
      detail: '',
      stale: false,
      taken: [],
      sessionUuid: `mock-critic-${String(projectId)}-${String(Date.now())}`,
      startedAt: new Date().toISOString(),
      finishedAt: null,
    };
    mockCritiques[projectId] = run;
    return run;
  },

  async planning(projectId: number): Promise<PlanningStatus> {
    await delay(60);
    return mockPlanning[projectId] ?? mockPlanningIdle;
  },

  async startPlanning(
    projectId: number,
    _idea: string,
    model?: string,
    effort?: string,
  ): Promise<PlanningStart> {
    await delay(120);
    const uuid = `mock-plan-${String(projectId)}-${String(Date.now())}`;
    // Jump straight to the awaiting_answer wizard: 2 answered history turns +
    // the current 3-option question (pros/cons on one, an isOther) + the
    // running plan — the full §5 demo state.
    mockPlanning[projectId] = {
      ...mockPlanningIdle,
      planningSessionId: projectId,
      active: true,
      sessionUuid: uuid,
      sessionId: 9001, // a canned session so the demo shows the session link
      startedAt: new Date().toISOString(),
      status: 'awaiting_answer',
      currentQuestion: mockPlanQuestion,
      runningPlan: mockPlanSummary,
      mode: 'plan',
      model: model === 'sonnet' ? 'claude-sonnet-5-6' : model === 'fable' ? 'claude-fable-5-1' : 'claude-opus-5-5',
      // Mirrors the daemon: an un-picked effort is STORED as the resolved engine
      // default, never as '' (which would mean "send no --effort" → xhigh).
      effort: effort !== undefined && effort !== '' ? effort : 'high',
      history: [
        ...mockPlanHistory,
        { seq: 3, question: mockPlanQuestion, answer: null, reasoning: '' },
      ],
    };
    return { sessionUuid: uuid };
  },

  async answerPlanning(
    projectId: number,
    body: { questionId: string; selectedOptionIds: string[]; otherText?: string },
  ): Promise<{ status: string }> {
    await delay(120);
    const cur = mockPlanning[projectId];
    if (cur !== undefined) {
      // Stamp the answer on the newest turn, then serve the follow-up question
      // (the page's optimistic 'generating' resolves on its next refetch).
      const answered = cur.history.map((t, i) =>
        i === cur.history.length - 1
          ? {
              ...t,
              answer: {
                kind: 'answer' as const,
                selectedOptionIds: body.selectedOptionIds,
                ...(body.otherText !== undefined ? { otherText: body.otherText } : {}),
              },
            }
          : t,
      );
      mockPlanning[projectId] = {
        ...cur,
        status: 'awaiting_answer',
        currentQuestion: mockPlanQuestion2,
        rawReply: null,
        history: [
          ...answered,
          { seq: answered.length + 1, question: mockPlanQuestion2, answer: null, reasoning: '' },
        ],
      };
    }
    return { status: 'generating' };
  },

  async refinePlanning(projectId: number, instructions: string): Promise<{ status: string }> {
    await delay(120);
    const cur = mockPlanning[projectId];
    if (cur !== undefined) {
      // A refine keeps the current question but folds the instructions into the
      // running plan description, mirroring the real course-correct loop.
      const plan = cur.runningPlan ?? mockPlanSummary;
      mockPlanning[projectId] = {
        ...cur,
        status: 'awaiting_answer',
        runningPlan: { ...plan, description: `${plan.description}\n\nRefined: ${instructions}` },
        history: [
          ...cur.history,
          {
            seq: cur.history.length + 1,
            question: cur.currentQuestion,
            answer: { kind: 'refine', instructions },
            reasoning: '',
          },
        ],
      };
    }
    return { status: 'generating' };
  },

  async setPlanningTurnCost(_sessionId: number, seq: number, cost: PlanningCost): Promise<PlanningQuestion> {
    await delay(80);
    for (const cur of Object.values(mockPlanning)) {
      const turn = cur.history.find((h) => h.seq === seq && h.question !== null);
      if (turn?.question != null) {
        turn.question = { ...turn.question, costToChange: cost };
        if (cur.currentQuestion?.id === turn.question.id) cur.currentQuestion = turn.question;
        return turn.question;
      }
    }
    throw new Error('mock: no such planning turn');
  },

  async proceedPlanning(projectId: number): Promise<{ status: string }> {
    await delay(120);
    const cur = mockPlanning[projectId];
    if (cur !== undefined) {
      mockPlanning[projectId] = {
        ...cur,
        active: false,
        status: 'done',
        currentQuestion: null,
        planDir:
          cur.mode === 'revise'
            ? cur.planDir
            : '/Volumes/Work/swarmery-workspace/demo/workspace/working/2026/07/27/bulk-csv-export/plan',
      };
      // A revise wizard's proceed STAGES a revision instead of writing docs —
      // mirror that so the "Review changes" hand-off renders in mock.
      if (cur.mode === 'revise' && cur.reviseTaskId !== null) {
        const list = mockRevisionsByTask.get(cur.reviseTaskId) ?? [];
        mockRevisionsByTask.set(cur.reviseTaskId, [
          {
            id: mockNextRevisionId++,
            status: 'staged',
            origin: 'operator_revise',
            reason: 'Revision staged by the revise wizard (mock).',
            sessionUuid: cur.sessionUuid,
            createdAt: new Date().toISOString(),
            files: [
              { docPath: 'phase-1.md', action: 'update', stale: false, diff: mockRevisionDiffUpdate },
            ],
          },
          ...list,
        ]);
      }
    }
    return { status: 'proceeding' };
  },

  // --- plan revisions (plan-revision phase 4) ---

  async startRevision(taskId: number, reason: string, _phaseId?: number): Promise<PlanningStart> {
    await delay(120);
    // Same 409 the daemon serves while a staged revision is open — the thrown
    // error carries the open revision's id so the UI can link to it.
    const open = (mockRevisionsByTask.get(taskId) ?? []).find((r) => r.status === 'staged');
    if (open !== undefined) {
      const err = new Error(
        'a staged revision is already open for this plan',
      ) as Error & { revisionId?: number };
      err.revisionId = open.id;
      throw err;
    }
    const projectId = mockEpics.find((e) => e.taskId === taskId)?.projectId ?? 3;
    const uuid = `mock-revise-${String(taskId)}-${String(Date.now())}`;
    mockPlanning[projectId] = {
      ...mockPlanningIdle,
      active: true,
      sessionUuid: uuid,
      sessionId: 9002,
      startedAt: new Date().toISOString(),
      status: 'awaiting_answer',
      currentQuestion: { ...mockPlanQuestion, description: reason },
      runningPlan: mockPlanSummary,
      mode: 'revise',
      model: 'claude-opus-5',
      reviseTaskId: taskId,
      history: [{ seq: 1, question: mockPlanQuestion, answer: null, reasoning: '' }],
    };
    return { sessionUuid: uuid };
  },

  async revisions(taskId: number): Promise<PlanRevision[]> {
    await delay(70);
    const list = mockRevisionsByTask.get(taskId) ?? [];
    return list.map((r) => ({ ...r, files: r.files.map((f) => ({ ...f })) }));
  },

  async revision(revisionId: number): Promise<PlanRevision> {
    await delay(90);
    const r = mockFindRevision(revisionId);
    if (r === undefined) throw new Error('revision not found');
    return { ...r, files: r.files.map((f) => ({ ...f })) };
  },

  async applyRevision(revisionId: number): Promise<{ status: string; files: number }> {
    await delay(150);
    const r = mockFindRevision(revisionId);
    if (r === undefined) throw new Error('revision not found');
    if (r.status !== 'staged') throw new Error('revision is not staged');
    r.status = 'applied';
    r.decidedAt = new Date().toISOString();
    r.decidedBy = 'operator';
    return { status: 'applied', files: r.files.length };
  },

  async rejectRevision(revisionId: number, note?: string): Promise<void> {
    await delay(150);
    const r = mockFindRevision(revisionId);
    if (r === undefined) throw new Error('revision not found');
    if (r.status !== 'staged') throw new Error('revision is not staged');
    r.status = 'rejected';
    r.decidedAt = new Date().toISOString();
    r.decidedBy = 'operator';
    if (note !== undefined && note.trim() !== '') r.reason = `${r.reason}\n\nRejected: ${note}`;
  },

  // --- phase 2 — approvals (mutable store in ./approvals.ts) ---

  async approvals(status?: string, project?: string | null): Promise<PermissionRequest[]> {
    await delay(110);
    const list = mockApprovalsList(status);
    if (project === undefined || project === null || project === '') return list;
    return list.filter((r) => {
      const s = mockSessions.find((x) => x.id === r.sessionId);
      return s !== undefined && (s.projectSlug === project || String(s.projectId) === project);
    });
  },

  async resolveApproval(
    id: number,
    action: 'approve' | 'deny' | 'answer' | 'terminal',
    reason?: string,
    answers?: Record<string, string | string[]>,
  ): Promise<PermissionRequest> {
    await delay(140);
    return mockResolveApproval(id, action, reason, answers);
  },

  // --- tool dashboards (GET /api/tools) ---

  /** Serena available (one stopped, one running); graphify one viz + one without;
   * architecture: one project with a built but STALE map (so the numeric
   * freshness line and the blast strip both render in mock mode), one
   * enabled-but-unbuilt. */
  async tools(): Promise<ToolsResponse> {
    await delay(90);
    const archProjects: ArchitectureProject[] = [
      {
        id: 3,
        slug: 'swarmery',
        name: 'Swarmery',
        hasMap: true,
        builtAt: iso(2 * 60 * MIN),
        mapPath: '/api/projects/3/architecture/architecture-map.html',
        analyzedAtCommit: 'aabbccddee112233445566778899001122334455',
        headCommit: 'd8cbac70011223344556677889900112233445566',
        commitsBehind: 130,
        touchedModules: 11,
        moduleCount: 56,
        provision: null,
      },
      {
        id: 1,
        slug: 'orders-api',
        name: 'Orders API',
        hasMap: false,
        builtAt: null,
        mapPath: '/api/projects/1/architecture/architecture-map.html',
        analyzedAtCommit: null,
        headCommit: null,
        commitsBehind: null,
        touchedModules: null,
        moduleCount: null,
        provision: null,
      },
      {
        id: 2,
        slug: 'example-app',
        name: 'Example App',
        hasMap: false,
        builtAt: null,
        mapPath: '/api/projects/2/architecture/architecture-map.html',
        analyzedAtCommit: null,
        headCommit: null,
        commitsBehind: null,
        touchedModules: null,
        moduleCount: null,
        provision: { state: 'generating', lastLine: 'running architecture-map', error: '' },
      },
    ];
    return {
      serena: {
        available: true,
        projects: [
          {
            id: 1,
            slug: 'orders-api',
            name: 'Orders API',
            state: 'stopped',
            dashboardPath: '/tools/serena/orders-api/dashboard/',
            dashboardUrl: '',
            startedAt: null,
            logTail: [
              'INFO  serena.dashboard: dashboard stopped',
              'INFO  serena.agent: language server shut down',
            ],
            error: '',
          },
          {
            id: 3,
            slug: 'swarmery',
            name: 'Swarmery',
            state: 'running',
            dashboardPath: '/tools/serena/swarmery/dashboard/',
            dashboardUrl: 'http://127.0.0.1:24282/dashboard/index.html',
            startedAt: iso(12 * MIN),
            logTail: [],
            error: '',
          },
        ],
      },
      graphify: {
        projects: [
          {
            id: 3,
            slug: 'swarmery',
            name: 'Swarmery',
            hasViz: true,
            hasGraph: true,
            builtAt: iso(3 * 60 * MIN),
            vizPath: '/tools/graphify/swarmery/',
          },
          {
            id: 1,
            slug: 'orders-api',
            name: 'Orders API',
            hasViz: false,
            hasGraph: true,
            builtAt: null,
            vizPath: '',
          },
        ],
      },
      graft: {
        available: true,
        projects: [
          {
            id: 3,
            slug: 'swarmery',
            name: 'Swarmery',
            graphDir: 'graft',
            hasGraph: true,
            builtAt: iso(40 * MIN),
            nodes: 1842,
            edges: 5310,
          },
          {
            id: 1,
            slug: 'orders-api',
            name: 'Orders API',
            graphDir: 'graft',
            hasGraph: false,
            builtAt: null,
            nodes: 0,
            edges: 0,
          },
        ],
      },
      architecture: {
        projects: archProjects,
      },
    };
  },

  // ── Connectors (MCP servers) ──
  async connectors(): Promise<ConnectorsResponse> {
    await delay(90);
    return {
      connectors: [
        {
          name: 'serena',
          transport: 'stdio',
          scope: 'user',
          status: 'connected',
          detail: 'uvx --from git+https://github.com/oraios/serena serena start-mcp-server',
          source: '~/.claude.json',
        },
        {
          name: 'context7',
          transport: 'http',
          scope: 'user',
          status: 'connected',
          detail: 'https://mcp.context7.com/mcp',
          source: '~/.claude.json',
        },
        {
          name: 'playwright',
          transport: 'stdio',
          scope: 'local',
          status: 'needs_auth',
          detail: 'npx @playwright/mcp@latest',
          source: '.mcp.json',
        },
      ],
    };
  },

  // ── Accounts (multi-account, phase 7) ──
  async accounts(): Promise<AccountsResponse> {
    await delay(90);
    return { accounts: mockAccounts.map((a) => ({ ...a, projects: [...a.projects] })) };
  },
  async createAccount(key: string): Promise<ProvisionResponse> {
    await delay(150);
    const account: Account = {
      key,
      configDir: `~/.claude-${key}`,
      isDefault: false,
      connected: false,
      runnable: null,
      plan: '',
      ingested: false,
      projects: [],
    };
    mockAccounts = [...mockAccounts, account];
    return {
      account,
      loginCommand: `CLAUDE_CONFIG_DIR=~/.claude-${key} claude`,
      hint: 'restart the daemon to ingest this account',
    };
  },
  async deleteAccount(key: string): Promise<RemoveAccountResponse> {
    await delay(120);
    mockAccounts = mockAccounts.filter((a) => a.key !== key);
    return { ok: true };
  },
  async projectAccount(id: number | string): Promise<AccountBinding> {
    await delay(80);
    const account = mockBindings.get(String(id)) ?? '';
    return bindingFor(account);
  },
  async putProjectAccount(id: number | string, account: string): Promise<AccountBinding> {
    await delay(120);
    // Persisted for the session (same as the server's settings-file write), so
    // the readiness banner's alert state is reachable in mock mode: bind a
    // project to `nabu-org` (runnable:false) and the banner must appear.
    mockBindings.set(String(id), account);
    return bindingFor(account);
  },

  // ── Routines (fusion phase 7) ──
  async routines(): Promise<Routine[]> {
    await delay(120);
    return mockRoutines.map((r) => ({ ...r, steps: [...r.steps] }));
  },
  async routineRuns(id: string): Promise<RoutineRun[]> {
    await delay(100);
    return (mockRoutineRuns[id] ?? []).map((r) => ({ ...r }));
  },
  async createRoutine(input: RoutineInput): Promise<Routine> {
    await delay(120);
    const id = `R-${Math.random().toString(36).slice(2, 8)}`;
    const now = new Date().toISOString();
    const r: Routine = {
      id,
      projectId: input.projectId ?? null,
      name: input.name,
      cronExpr: input.cronExpr ?? '',
      enabled: input.enabled ?? true,
      catchUp: input.catchUp ?? 'skip',
      steps: input.steps ?? [],
      hasWebhook: input.webhook ?? false,
      ...(input.webhook ? { webhookToken: 'mocktoken00000000000000000000000' } : {}),
      timeoutSec: input.timeoutSec ?? 900,
      createdAt: now,
      updatedAt: now,
      lastRunAt: null,
      nextRunAt: input.cronExpr && (input.enabled ?? true) ? now : null,
    };
    mockRoutines.unshift(r);
    return { ...r };
  },
  async patchRoutine(id: string, input: Partial<RoutineInput>): Promise<Routine> {
    await delay(100);
    const r = mockRoutines.find((x) => x.id === id);
    if (!r) throw new Error(`mock: routine ${id} not found`);
    if (input.name !== undefined) r.name = input.name;
    if (input.cronExpr !== undefined) r.cronExpr = input.cronExpr;
    if (input.enabled !== undefined) r.enabled = input.enabled;
    if (input.catchUp !== undefined) r.catchUp = input.catchUp;
    if (input.steps !== undefined) r.steps = input.steps;
    if (input.timeoutSec !== undefined) r.timeoutSec = input.timeoutSec;
    r.nextRunAt = r.cronExpr && r.enabled ? new Date().toISOString() : null;
    r.updatedAt = new Date().toISOString();
    return { ...r };
  },
};

// In-memory routines fixtures (VITE_MOCK): seeded with the three canonical
// routines so the page renders offline.
const mockRoutines: Routine[] = [
  {
    id: 'R-nightl',
    projectId: null,
    name: 'nightly advisor re-run',
    cronExpr: '0 3 * * *',
    enabled: true,
    catchUp: 'skip',
    steps: [
      { type: 'command', name: 'advise', command: 'swarmery api POST /api/retro/advise' },
    ],
    hasWebhook: false,
    timeoutSec: 900,
    createdAt: '2026-07-24T00:00:00.000Z',
    updatedAt: '2026-07-24T00:00:00.000Z',
    lastRunAt: '2026-07-24T03:00:00.000Z',
    nextRunAt: '2026-07-25T03:00:00.000Z',
  },
  {
    id: 'R-weekly',
    projectId: null,
    name: 'weekly deps-check',
    cronExpr: '0 6 * * 1',
    enabled: true,
    catchUp: 'run_one',
    steps: [{ type: 'ai-prompt', name: 'deps', prompt: 'Run /deps-check and summarize outdated packages.' }],
    hasWebhook: true,
    timeoutSec: 1800,
    createdAt: '2026-07-24T00:00:00.000Z',
    updatedAt: '2026-07-24T00:00:00.000Z',
    lastRunAt: null,
    nextRunAt: '2026-07-27T06:00:00.000Z',
  },
];

const mockRoutineRuns: Record<string, RoutineRun[]> = {
  'R-nightl': [
    {
      id: 2,
      trigger: 'cron',
      status: 'ok',
      detail: '[{"name":"advise","type":"command","status":"ok","output":"advisor: 3 new"}]',
      startedAt: '2026-07-24T03:00:00.000Z',
      finishedAt: '2026-07-24T03:00:04.000Z',
    },
    {
      id: 1,
      trigger: 'manual',
      status: 'failed',
      detail: '[{"name":"advise","type":"command","status":"failed","error":"curl: (7) connection refused"}]',
      startedAt: '2026-07-23T03:00:00.000Z',
      finishedAt: '2026-07-23T03:00:01.000Z',
    },
  ],
};
