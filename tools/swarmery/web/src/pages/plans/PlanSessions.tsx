// The sessions of a plan, under its phases: one row each, newest first, named by the
// phase and the step it ran (lib/phaseRunName.ts), never by `s.title`, which is the
// start of a boilerplate service prompt.

import { t } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useMemo, useState } from 'react';
import { fetchSessions } from '../../api';
import type { Epic, Session } from '../../api/types';
import { StateGlyph } from '../../components/place/StateGlyph';
import { ErrorBox, Loading } from '../../components/ui';
import { fmtCost } from '../../lib/format';
import { phaseRunNames } from '../../lib/phaseRunName';
import { scopePlanSessions } from '../../lib/planSessionScope';
import { useSessionHref } from '../../lib/sessionHref';
import { modelShortName } from '../../lib/sessionModelChip';
import { useNowMs } from '../../lib/sessionState';
import { ageSpan, rowState, type RowState } from '../../lib/sessionsView';
import { useProjectWorkspace } from '../../workspace/ProjectContext';
import { PanelEmpty, PanelList, PanelRow, SectionHead, SectionLink } from '../today/panel';
import { useNow } from './phaseChips';

/** Every session of the plan — the plan-run controller, each phase run, and the
 * subagents under them — resolved server-side from the stamped run branch / worktree
 * cwd (?planTask=, see internal/api/session_plan_group.go), the same rule the Sessions
 * page groups by. The ledger reads its runs and costs from this, so the one fetch
 * feeds both. Run edges mint and end sessions; `epic` is already refetched on the
 * plan_updated WS frame, so a fingerprint of its run state is the cheapest live
 * trigger there is — no second subscription. */
export function usePlanSessions(epic: Epic): { sessions: Session[] | null; error: string | null } {
  const [sessions, setSessions] = useState<Session[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const runFingerprint =
    epic.phases.map((p) => `${p.id}:${p.runState}:${p.runSessionUuid ?? ''}`).join('|') +
    `#${epic.planRun?.runState ?? ''}:${epic.planRun?.runSessionUuid ?? ''}`;
  useEffect(() => {
    let alive = true;
    setError(null);
    fetchSessions({ planTask: epic.taskId }, { limit: 200 })
      .then((page) => {
        if (alive) setSessions(page.sessions);
      })
      .catch((e: unknown) => {
        if (alive) setError(e instanceof Error ? e.message : String(e));
      });
    return () => {
      alive = false;
    };
  }, [epic.taskId, runFingerprint]);
  return { sessions, error };
}

const PLAN_ROWS = 6;

/** The whole plan's sessions, newest first, each named by its phase and step: the same
 * row Today and the Sessions list use, so one session looks the same everywhere. */
function PlanSessionRows({ sessions, now }: { sessions: readonly Session[]; now: number }): JSX.Element {
  const { t, i18n } = useLingui();
  const sessionHref = useSessionHref();
  const nowMs = useNowMs();
  const [all, setAll] = useState(false);
  const names = useMemo(() => phaseRunNames(sessions, i18n), [sessions, i18n]);
  const ordered = useMemo(() => [...sessions].sort((a, b) => b.startedAt.localeCompare(a.startedAt)), [sessions]);
  const rows = all ? ordered : ordered.slice(0, PLAN_ROWS);
  const more = String(ordered.length - PLAN_ROWS);
  return (
    <>
      <PanelList>
        {rows.map((s) => {
          const state = rowState(s, nowMs);
          return (
            <PanelRow
              key={s.id}
              testId="plan-session"
              to={sessionHref(s.sessionUuid)}
              glyph={<StateGlyph state={state} className={state === 'needs' ? 'animate-none!' : ''} />}
              title={names.get(s.id) ?? t`session`}
              summary={[
                ...(s.model === null ? [] : [modelShortName(s.model)]),
                stateWord(state),
                ...(s.costUsd == null ? [] : [fmtCost(s.costUsd)]),
              ].join(' · ')}
              age={s.endedAt === null ? ageSpan(now - Date.parse(s.startedAt)) : ageSpan(now - Date.parse(s.endedAt))}
            />
          );
        })}
      </PanelList>
      {!all && ordered.length > PLAN_ROWS && (
        <button
          type="button"
          onClick={() => setAll(true)}
          className="mt-2 min-h-6 bg-transparent p-0 text-[13px] text-ink-dim underline-offset-2 hover:text-ink hover:underline"
        >
          {t`Show ${more} more`}
        </button>
      )}
    </>
  );
}

function stateWord(state: RowState): string {
  switch (state) {
    case 'needs':
      return t`waits on you`;
    case 'working':
      return t`working`;
    case 'done':
      return t`finished`;
    case 'failed':
      return t`failed`;
    case 'stopped':
      return t`stopped`;
    case 'pending':
      return t`quiet`;
  }
}

/** Linked-only sessions (no `planGroup`: attached by the daemon, or inferred from the
 * files they edited), named generically and never by their title. */
function LinkedRows({ linked, now }: { linked: Epic['linkedSessions']; now: number }): JSX.Element {
  const { t } = useLingui();
  const sessionHref = useSessionHref();
  return (
    <PanelList>
      {linked.map((l) => (
        <PanelRow
          key={l.sessionUuid}
          testId="linked-session"
          to={sessionHref(l.sessionUuid)}
          glyph={<StateGlyph state={l.endedAt === null ? 'working' : 'done'} />}
          title={l.linkSource === 'heuristic' ? t`Inferred session` : t`Linked session`}
          summary={[
            l.linkSource === 'heuristic' ? t`edited files of this plan` : t`linked to this plan by the daemon`,
            ...(l.costUsd == null ? [] : [fmtCost(l.costUsd)]),
          ].join(' · ')}
          age={ageSpan(now - Date.parse(l.endedAt ?? l.startedAt))}
        />
      ))}
    </PanelList>
  );
}

/** The plan's sessions, under the ledger. A phase's own runs are on its page. */
export function PlanSessions({
  epic,
  sessions,
  err,
}: {
  epic: Epic;
  sessions: Session[] | null;
  err: string | null;
}): JSX.Element {
  const { t } = useLingui();
  const { slug } = useProjectWorkspace();
  const now = useNow(30_000);
  // Dedup of the two sources is one pure decision (lib/planSessionScope.ts).
  const view = useMemo(
    () => scopePlanSessions({ sessions: sessions ?? [], linked: epic.linkedSessions, activePhaseId: null, picked: null }),
    [sessions, epic.linkedSessions],
  );
  return (
    <section className="mt-[30px]" aria-label={t`plan sessions`}>
      <SectionHead label={t`Sessions of this plan`}>
        <SectionLink to={`/p/${encodeURIComponent(slug)}/sessions`}>
          <Trans>All sessions →</Trans>
        </SectionLink>
      </SectionHead>
      <div className="mt-2">
        {err !== null ? (
          <ErrorBox message={err} />
        ) : sessions === null ? (
          <Loading />
        ) : view.totalCount === 0 ? (
          <PanelEmpty>{t`No session has run this plan yet.`}</PanelEmpty>
        ) : (
          <>
            {view.sessions.length > 0 && <PlanSessionRows sessions={view.sessions} now={now} />}
            {view.linked.length > 0 && (
              <div className={view.sessions.length > 0 ? 'mt-1.5' : ''}>
                <LinkedRows linked={view.linked} now={now} />
              </div>
            )}
          </>
        )}
      </div>
    </section>
  );
}
