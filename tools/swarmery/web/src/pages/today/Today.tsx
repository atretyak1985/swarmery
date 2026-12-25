// Today (handoff §3) — the home of both scopes: `/` (All projects) and `/p/:slug`
// (one project). The list column is the event feed, what happened (EventFeed); the
// detail is the day: the loop, what waits on you, what is live, the week's spend.
// The previous home, the fleet command deck or the project overview, sits under
// "Today in detail", open by default by the operator's word, so nothing it did is
// lost; the toggle folds it away.
//
// The deck arrives as the `detail` prop: main.tsx lazy-loads ProjectOverview,
// and a static import here would pull it into the fleet's initial bundle.
//
// Data is existing fetchers only (Canvas v3 D3 — no new endpoint): epics,
// sessions, recommendations, the needs-you queue and what can wait
// below it (useLaterItems).

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useParams } from 'react-router-dom';
import { fetchEpics, fetchProjectRecommendations, fetchRecommendations, fetchSessions } from '../../api';
import type { Epic, Recommendation, Session, WSMessage } from '../../api/types';
import { DetailHeader } from '../../components/place/DetailHeader';
import { PlaceLayout } from '../../components/place/PlaceLayout';
import { useOperatorSessions } from '../../lib/daemonSessions';
import { fmtEyebrowClock } from '../../lib/format';
import { loadLastProject } from '../../lib/lastProject';
import { phaseHeldByDecision } from '../../lib/needsYou';
import { useSessionHref } from '../../lib/sessionHref';
import { gatesBySession, rowState } from '../../lib/sessionsView';
import { useNowMs } from '../../lib/sessionState';
import { useMediaQuery } from '../../lib/useMediaQuery';
import { useNeedsYou } from '../../lib/useNeedsYou';
import { applySessionMessage, useLiveUpdates } from '../../lib/ws';
import { useProjectWorkspace } from '../../workspace/ProjectContext';
import type { InboxItem, InboxKind } from '../canwait/laterModel';
import { useLaterItems } from '../canwait/useLaterItems';
import { buildFeed, feedLinks, needsKey, phaseKey, sessionKey } from './feedModel';
import { EventFeed } from './EventFeed';
import { LIVE_ROWS, LiveNow, runningPhases } from './LiveNow';
import { LoopMap } from './LoopMap';
import { buildLoop, epicCounts, sessionOutcomes } from './loopModel';
import { SpendWeek } from './SpendWeek';
import { WaitingOnYou, waitingRows } from './WaitingOnYou';
import { Chevron } from '../../components/Chevron';

const SESSION_PAGE = 100;

/** --breakpoint-desk (index.css): from here up the feed is a column of its own. */
const DESK = '(min-width: 900px)';

/** Clock line, as Overview's EyebrowClock. The scope is the sidebar's to name. */
function EyebrowClock(): JSX.Element {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 30_000);
    return () => window.clearInterval(id);
  }, []);
  const text = fmtEyebrowClock(now);
  return (
    <div className="font-mono text-[11px] leading-[normal] tracking-[0.14em] text-ink-faint uppercase">
      {text}
    </div>
  );
}

function countKind(items: readonly InboxItem[], kind: InboxKind): number {
  return items.filter((i) => i.kind === kind).length;
}

function countStatus(recs: readonly Recommendation[], statuses: readonly string[]): number {
  return recs.filter((r) => statuses.includes(r.status)).length;
}

export function Today({ detail }: { detail: ReactNode }): JSX.Element {
  const { t } = useLingui();
  const { slug: routeSlug } = useParams<{ slug?: string }>();
  const slug = routeSlug ?? null;
  const { project, projectId } = useProjectWorkspace();
  const now = useNowMs();
  const later = useLaterItems(slug);
  const needs = useNeedsYou(slug);
  const sessionHref = useSessionHref();

  const [epics, setEpics] = useState<Epic[]>([]);
  const wide = useMediaQuery(DESK);
  const [allSessions, setSessions] = useState<Session[]>([]);
  const sessions = useOperatorSessions(allSessions, slug !== null);
  const [sessionsLoading, setSessionsLoading] = useState(true);
  const [recs, setRecs] = useState<Recommendation[]>([]);
  const [deckOpen, setDeckOpen] = useState(true);

  // A project scope waits for its numeric id; the fleet asks for every epic.
  const epicScopeReady = slug === null || projectId !== null;
  useEffect(() => {
    if (!epicScopeReady) return;
    let live = true;
    // No completion reports: Today never renders them, and they are most of the bytes.
    fetchEpics(projectId ?? undefined, { reportsFor: [] })
      .then((e) => {
        if (live) setEpics(e);
      })
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [epicScopeReady, projectId]);

  const loadSessions = useCallback((): void => {
    fetchSessions(slug === null ? {} : { project: slug }, { limit: SESSION_PAGE })
      .then((r) => setSessions(r.sessions))
      .catch(() => undefined)
      .finally(() => setSessionsLoading(false));
  }, [slug]);
  useEffect(loadSessions, [loadSessions]);

  const projectSlug = project?.slug ?? null;
  const onMessage = useCallback(
    (msg: WSMessage): void => {
      if (msg.type !== 'session_started' && msg.type !== 'session_updated') return;
      // Under a project, a frame from another project is not ours.
      if (slug !== null && msg.payload.projectSlug !== projectSlug) return;
      setSessions((prev) => applySessionMessage(prev, msg));
    },
    [slug, projectSlug],
  );
  useLiveUpdates(onMessage, loadSessions);

  useEffect(() => {
    let live = true;
    const status = 'verified,accepted,adopted';
    (slug === null ? fetchRecommendations(status) : fetchProjectRecommendations(slug, status))
      .then((r) => {
        if (live) setRecs(r.recommendations);
      })
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [slug]);

  const gates = useMemo(() => gatesBySession(needs.items), [needs.items]);
  const running = useMemo(
    () => sessions.filter((s) => rowState(s, now, gates.get(s.id)) === 'working'),
    [sessions, now, gates],
  );

  const stages = useMemo(() => {
    const counts = epicCounts(epics, now);
    return buildLoop(
      {
        epics,
        liveSessions: running.length,
        ...sessionOutcomes(sessions, now),
        askingSessions: gates.size,
        phaseDecisions: needs.items.filter(phaseHeldByDecision).length,
        stoppedPhases: counts.stoppedPhases,
        scoredRuns: counts.scoredRuns,
        farOffPlan: counts.farOffPlan,
        // Lesson candidates are decided on Learning: the Learn stage counts what
        // waits in Needs you's lower section (D-7).
        advisorFindings: countKind(later.items, 'advisor'),
        retirements: countKind(later.items, 'retire'),
        verifiedChanges: countStatus(recs, ['verified']),
        gatheringProof: countStatus(recs, ['accepted', 'adopted']),
      },
      slug,
      loadLastProject(),
    );
  }, [epics, now, running.length, sessions, gates, needs.items, later.items, recs, slug]);

  const links = useMemo(() => feedLinks(slug, sessionHref), [slug, sessionHref]);
  // One screen names a thing once: what the two panels list stays out of the feed.
  const shown = useMemo(() => {
    const phases = runningPhases(epics);
    return new Set([
      ...waitingRows(needs.items).map(needsKey),
      ...running.slice(0, LIVE_ROWS).map((s) => {
        const phase = phases.get(s.sessionUuid);
        return phase === undefined ? sessionKey(s.id) : phaseKey(phase.id);
      }),
    ]);
  }, [needs.items, running, epics]);
  const feed = useMemo(
    () => buildFeed({ sessions, needs: needs.items, epics, later: later.items, links, shown, nowMs: now }),
    [sessions, needs.items, epics, later.items, links, shown, now],
  );

  const liveCount = String(running.length);
  const waits =
    needs.count === 0
      ? t`Nothing waits on you`
      : plural(needs.count, {
          one: '# thing waits on you',
          few: '# things wait on you',
          many: '# things wait on you',
          other: '# things wait on you',
        });

  const events = <EventFeed events={feed} now={now} loading={sessionsLoading} />;

  return (
    <PlaceLayout
      // Below `desk` there is one column and the day is the answer, so it comes first:
      // the headline, what waits, the loop, and the feed after them.
      narrow="detail"
      list={wide ? events : null}
      detail={
        <div data-testid="today">
          <div className="@container px-4 pb-6 desk:px-7">
            <DetailHeader bleed>
              <EyebrowClock />
              <div className="mt-1.5 flex items-start gap-2.5">
                <h1 className="m-0 text-[22px] leading-[1.3] font-semibold tracking-[-0.015em] text-balance text-ink">
                  {waits}
                  <span className="hidden font-medium text-ink-dim @min-[480px]:inline"> · </span>
                  <span className="block font-medium text-ink-dim @min-[480px]:inline">{t`${liveCount} running`}</span>
                </h1>
                <button
                  type="button"
                  aria-label={t`How to read this page`}
                  data-tip={t`Every stage feeds the next. Numbers are the last 7 days; amber means something there is waiting on you.`}
                  className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-full border border-line-strong font-mono text-[12px] leading-none text-ink-dim transition-colors hover:text-ink"
                >
                  ?
                </button>
              </div>
            </DetailHeader>
            {/* Room for the loop's five cells: it leads. In a narrow pane its rows are
                tall, so what waits on the operator comes first. The order is the
                pane's own (a container query), and the DOM keeps the urgent one first. */}
            <div className="mt-[18px] grid grid-cols-1 gap-[22px] @min-[620px]:grid-cols-2">
              <WaitingOnYou
                items={needs.items}
                count={needs.count}
                loading={needs.loading}
                links={links}
                now={now}
                onResolved={needs.reload}
              />
              <div className="min-w-0 @min-[620px]:-order-1 @min-[620px]:col-span-2 @min-[620px]:mb-2">
                <LoopMap stages={stages} />
              </div>
              <LiveNow
                sessions={running}
                epics={epics}
                loading={sessionsLoading}
                now={now}
                sessionsHref={slug === null ? '/sessions' : `/p/${slug}/sessions`}
              />
            </div>
            <SpendWeek slug={slug} />
            {!wide && (
              <div className="mt-[22px] flex flex-col overflow-hidden rounded-xl border border-line">{events}</div>
            )}
            <button
              type="button"
              aria-expanded={deckOpen}
              onClick={() => setDeckOpen((open) => !open)}
              className="mt-6 flex min-h-6 w-full cursor-pointer items-center gap-2 border-none bg-transparent p-0 font-mono text-[11px] leading-[normal] tracking-[0.12em] text-ink-faint uppercase hover:text-ink-dim"
            >
              <Trans>Today in detail</Trans>
              <span aria-hidden="true" className="h-px flex-1 bg-line" />
              <span aria-hidden="true"><Chevron open={deckOpen} /></span>
            </button>
          </div>
          {deckOpen && <div data-testid="today-detail">{detail}</div>}
        </div>
      }
    />
  );
}
