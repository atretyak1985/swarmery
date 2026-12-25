// The context beside the open session: the handoff brief first when there is one, then
// the branch, the plan or task it belongs to, who is working, the account, what it
// touched and the lessons that apply there. A block with nothing to say is not drawn.
// Real data only (D-5): no PR row, no pushed state, and lessons are what applies to these
// areas, because nothing records which lesson a session received.
//
// From `split` up it is an island beside the session with its own scroll, 236px, 28px
// collapsed (`\\` or the button). Below that there is no room for one: the session's
// «Context» button opens it over the session (`onClose`).

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Link, useLocation, useParams } from 'react-router-dom';
import { fetchLessons, type Lesson } from '../../api/lessons';
import type { SessionDetail } from '../../api/types';
import { PanelIcon } from '../../components/PanelIcon';
import { TruncatedText } from '../../components/TruncatedText';
import { fmtResetAt } from '../../components/usage/format';
import { setPanel, togglePanel, usePanels } from '../../lib/panels';
import { accountKey } from '../../lib/sessionAccount';
import {
  type AreaRisk,
  accountWindow,
  isHotHandoff,
  linkedRows,
  mapLimited,
  MAX_TOUCHED_AREAS,
  swarmRows,
  touchedAreas,
} from '../../lib/sessionRail';
import { plansTaskHref } from '../plans/plansUrl';
import { FLAG_LIMIT_PCT, type RowState } from '../../lib/sessionsView';
import { useUsage } from '../../lib/usageData';
import { HandoffCard } from './HandoffCard';

const MAX_LESSONS = 3;
/** Lessons are asked for per area, every area, and a daemon answers on one DB line. */
const LESSON_REQUESTS = 4;

const BLOCK_LINK = 'cursor-pointer bg-transparent p-0 text-ink-dim transition-colors hover:text-ink hover:underline';

/** An agent's state, in the line under its name. */
const AGENT_TONE: Partial<Record<string, string>> = { working: 'text-green', failed: 'text-red' };

/** Where a block's detail lives: a route, or a tab of the session itself. */
type BlockLink = { label: string; to: string } | { label: string; onClick: () => void };

function Block({
  label,
  count,
  link,
  value,
  barPercent,
  children,
}: {
  label: string;
  count?: number;
  link?: BlockLink | undefined;
  /** At the right of the label, where a link would be. */
  value?: string | undefined;
  barPercent?: number | null | undefined;
  children: ReactNode;
}): JSX.Element {
  return (
    <section className="flex flex-col gap-1 border-t border-line px-3.5 py-3">
      <div className="flex items-baseline justify-between gap-2 font-mono text-[11px] leading-[18px] text-ink-dim">
        <h3 className="m-0 font-normal tracking-[0.1em] text-ink-faint uppercase">
          {label}
          {count !== undefined && <span className="tracking-normal"> · {count}</span>}
        </h3>
        {value !== undefined && <span>{value}</span>}
        {link !== undefined &&
          ('to' in link ? (
            <Link to={link.to} className={BLOCK_LINK}>
              {link.label}
            </Link>
          ) : (
            <button type="button" onClick={link.onClick} className={BLOCK_LINK}>
              {link.label}
            </button>
          ))}
      </div>
      {barPercent !== undefined && barPercent !== null && (
        <div aria-hidden="true" className="h-1 overflow-hidden rounded-[2px] bg-line-strong">
          <div
            className={`h-full ${barPercent >= FLAG_LIMIT_PCT ? 'bg-red' : 'bg-green'}`}
            style={{ width: `${String(Math.min(100, Math.max(0, barPercent)))}%` }}
          />
        </div>
      )}
      {children}
    </section>
  );
}

function Row({
  text,
  sub,
  subTone = 'text-ink-dim',
  to,
  onClick,
}: {
  text: string;
  sub?: string;
  subTone?: string;
  to?: string | undefined;
  onClick?: (() => void) | undefined;
}): JSX.Element {
  const body = (
    <>
      <TruncatedText text={text} className="text-[13px] leading-[18px] text-ink" />
      {sub !== undefined && sub !== '' && <TruncatedText text={sub} className={`text-[12px] leading-4 ${subTone}`} />}
    </>
  );
  const link = 'block w-full cursor-pointer bg-transparent px-0 py-0.5 text-left transition-opacity hover:opacity-70';
  if (to !== undefined) {
    return (
      <Link to={to} className={link}>
        {body}
      </Link>
    );
  }
  if (onClick !== undefined) {
    return (
      <button type="button" onClick={onClick} className={link}>
        {body}
      </button>
    );
  }
  return <div className="py-0.5">{body}</div>;
}

function SwarmBlock({
  detail,
  state,
  nowMs,
  onShowSteps,
}: {
  detail: SessionDetail;
  state: RowState;
  nowMs: number;
  onShowSteps: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const { slug } = useParams<{ slug?: string }>();
  const swarm = swarmRows(detail, state, nowMs);
  const plan = detail.planGroup;
  const phase = plan?.role === 'phase' ? plan.phaseSeq : null;
  const link: BlockLink =
    plan != null && phase !== null
      ? { label: t`phase →`, to: plansTaskHref(slug ?? detail.projectSlug ?? '', plan.taskId, { phase }) }
      : { label: t`steps →`, onClick: onShowSteps };
  return (
    <Block label={t`agents`} count={swarm.total} link={link}>
      {swarm.rows.map((row) => (
        <Row key={row.key} text={row.name} sub={row.note} subTone={AGENT_TONE[row.state] ?? 'text-ink-dim'} />
      ))}
      {swarm.hidden > 0 && <Row text={t`+${swarm.hidden} earlier`} />}
    </Block>
  );
}

function BranchBlock({ detail, onShowDiff }: { detail: SessionDetail; onShowDiff: () => void }): JSX.Element | null {
  const { t } = useLingui();
  if (detail.gitBranch == null) return null;
  const files = touchedAreas(detail.fileChanges, detail.cwd).total;
  return (
    <Block label={t`branch`}>
      <Row
        text={detail.gitBranch}
        sub={
          files === 0
            ? t`no changes yet`
            : plural(files, { one: '# file', few: '# files', many: '# files', other: '# files' })
        }
        {...(files === 0 ? {} : { onClick: onShowDiff })}
      />
    </Block>
  );
}

/** The plan and the tracker task, when the session has one. */
function LinkedBlock({ detail }: { detail: SessionDetail }): JSX.Element | null {
  const { t } = useLingui();
  const { slug } = useParams<{ slug?: string }>();
  const rows = linkedRows(detail, slug ?? detail.projectSlug ?? '');
  if (rows.length === 0) return null;
  return (
    <Block label={detail.planGroup != null ? t`plan` : t`task`}>
      {rows.map((row) => (
        <Row key={row.key} text={row.text} sub={row.sub} to={row.to} />
      ))}
    </Block>
  );
}

function AccountBlock({ detail }: { detail: SessionDetail }): JSX.Element {
  const { t } = useLingui();
  const { accounts, providers } = useUsage();
  const key = accountKey(detail);
  const plan = accountWindow(accounts, providers, key);
  const percent = plan === null ? null : Math.round(plan.percentUsed);
  const at = plan?.resetAt === undefined ? '' : fmtResetAt(plan.resetAt, Date.now());
  const reset = at === '' ? (plan?.resetText ?? '') : t`the limit resets ${at}`;
  return (
    <Block
      label={t`account`}
      barPercent={percent}
      value={percent === null ? undefined : `${String(percent)}%`}
    >
      <Row text={key} sub={reset} to="/settings?tab=accounts" />
    </Block>
  );
}

const RISK_TONE: Record<AreaRisk, string> = {
  deletes: 'text-red',
  sensitive: 'text-ink',
  new: 'text-ink-dim',
  edits: 'text-ink-dim',
};

function TouchesBlock({ detail, onShowDiff }: { detail: SessionDetail; onShowDiff: () => void }): JSX.Element | null {
  const { t } = useLingui();
  const touched = touchedAreas(detail.fileChanges, detail.cwd);
  const riskLabel: Record<AreaRisk, string> = {
    deletes: t`deletes`,
    sensitive: t`sensitive`,
    new: t`new files`,
    edits: t`edits`,
  };
  if (touched.total === 0) return null;
  return (
    <Block label={t`touches`} count={touched.total} link={{ label: t`diff →`, onClick: onShowDiff }}>
      {touched.areas.slice(0, MAX_TOUCHED_AREAS).map(({ area, files, risk }) => (
        <Row
          key={area}
          text={area}
          sub={`${plural(files, { one: '# file', few: '# files', many: '# files', other: '# files' })} · ${riskLabel[risk]}`}
          subTone={RISK_TONE[risk]}
          onClick={onShowDiff}
        />
      ))}
    </Block>
  );
}

type LessonsState = readonly Lesson[] | 'loading' | 'failed';

/** The active lessons whose globs overlap the areas this session touched: the
 * injection matcher, one request per area. No area, no lessons: a session we cannot
 * place gets nothing rather than everything. */
function useAreaLessons(areas: readonly string[]): LessonsState {
  const [lessons, setLessons] = useState<LessonsState>('loading');
  const key = areas.join('\n');
  useEffect(() => {
    if (key === '') {
      setLessons([]);
      return undefined;
    }
    let live = true;
    mapLimited(key.split('\n'), LESSON_REQUESTS, (area) => fetchLessons('active', area))
      .then((found) => {
        if (!live) return;
        const byId = new Map(found.flat().map((lesson) => [lesson.id, lesson]));
        setLessons([...byId.values()]);
      })
      .catch(() => {
        if (live) setLessons('failed');
      });
    return () => {
      live = false;
    };
  }, [key]);
  return lessons;
}

function LessonsBlock({ detail }: { detail: SessionDetail }): JSX.Element | null {
  const { t } = useLingui();
  const { slug } = useParams<{ slug?: string }>();
  const areas = useMemo(
    () => touchedAreas(detail.fileChanges, detail.cwd).areas.map(({ area }) => area),
    [detail.fileChanges, detail.cwd],
  );
  const lessons = useAreaLessons(areas);
  const learning = slug === undefined ? '/learning' : `/p/${slug}/learning`;
  if (lessons === 'loading' || (lessons !== 'failed' && lessons.length === 0)) return null;
  return (
    <Block label={t`lessons`} link={{ label: t`learning →`, to: learning }}>
      {lessons === 'failed' ? (
        <Row text={t`lessons unavailable`} />
      ) : (
        lessons
          .slice(0, MAX_LESSONS)
          .map((lesson) => (
            <Row
              key={lesson.id}
              text={lesson.title}
              sub={t`applies here`}
              to={`${learning}?tab=lessons&item=${encodeURIComponent(`lesson:${String(lesson.id)}`)}`}
            />
          ))
      )}
    </Block>
  );
}

export function SessionRail({
  detail,
  state,
  nowMs,
  onShowSteps,
  onShowDiff,
  onClose,
}: {
  detail: SessionDetail;
  state: RowState;
  nowMs: number;
  onShowSteps: () => void;
  onShowDiff: () => void;
  /** Over the session instead of beside it: how it closes. */
  onClose?: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const { hash } = useLocation();
  const { rail } = usePanels();
  const over = onClose !== undefined;
  const collapsed = rail && !over;
  const hasHandoff = detail.handoff != null;
  const closeRef = useRef<HTMLButtonElement>(null);

  // A link to the brief has to land on the brief, not on a collapsed strip.
  useEffect(() => {
    if (hash === '#handoff' && hasHandoff) setPanel('rail', false);
  }, [hash, hasHandoff]);

  // Over the session it is a layer of its own: focus goes in, Escape closes it.
  useEffect(() => {
    if (over) closeRef.current?.focus({ preventScroll: true });
  }, [over]);

  if (collapsed) {
    return (
      <aside
        aria-label={t`session context`}
        className="flex min-h-0 w-7 shrink-0 flex-col overflow-hidden rounded-xl border border-line bg-bg"
      >
        {/* The whole strip expands, as in the design. */}
        <button
          type="button"
          onClick={() => togglePanel('rail')}
          aria-label={t`expand context · \\`}
          data-tip={t`expand context · \\`}
          className="flex flex-1 cursor-pointer flex-col items-center gap-2.5 py-3.5 transition-colors hover:bg-surface2"
        >
          <PanelIcon side="right" className="text-ink-dim" />
          {hasHandoff && (
            <span
              aria-hidden="true"
              className={`font-mono text-[11px] leading-[normal] ${isHotHandoff(detail) ? 'text-red' : 'text-ink'}`}
            >
              ⇢
            </span>
          )}
          <span aria-hidden="true" className="rotate-180 text-[12px] leading-[normal] text-ink-dim [writing-mode:vertical-rl]">
            <Trans>Context</Trans>
          </span>
        </button>
      </aside>
    );
  }

  return (
    <>
      {over && (
        <button
          type="button"
          tabIndex={-1}
          aria-hidden="true"
          onClick={onClose}
          className="absolute inset-0 z-30 cursor-default bg-ink/10 desk:rounded-xl"
        />
      )}
      <aside
        aria-label={t`session context`}
        onKeyDown={(e) => {
          if (!over || e.key !== 'Escape') return;
          e.stopPropagation();
          onClose();
        }}
        className={
          over
            ? 'absolute inset-y-0 right-0 z-30 flex w-[min(300px,86%)] flex-col overflow-y-auto border-l border-line bg-bg shadow-[-12px_0_30px_rgba(0,0,0,0.18)] desk:rounded-r-xl'
            : 'flex min-h-0 w-[236px] shrink-0 flex-col overflow-y-auto rounded-xl border border-line bg-bg'
        }
      >
        <div className="sticky top-0 z-[2] flex items-center justify-between bg-bg p-3.5">
          <h2 className="m-0 text-[15px] leading-6 font-semibold text-ink">
            <Trans>Context</Trans>
          </h2>
          <button
            ref={closeRef}
            type="button"
            onClick={over ? onClose : () => togglePanel('rail')}
            aria-label={over ? t`close context` : t`collapse context · \\`}
            data-tip={over ? undefined : t`collapse context · \\`}
            className="grid size-6 cursor-pointer place-items-center rounded-md bg-transparent p-0 text-ink-dim transition-colors hover:bg-surface2 hover:text-ink"
          >
            {over ? <span aria-hidden="true">×</span> : <PanelIcon side="right" />}
          </button>
        </div>
        {detail.handoff != null && (
          <HandoffCard sessionId={detail.id} handoff={detail.handoff} hot={isHotHandoff(detail)} nowMs={nowMs} />
        )}
        <BranchBlock detail={detail} onShowDiff={onShowDiff} />
        <LinkedBlock detail={detail} />
        <SwarmBlock detail={detail} state={state} nowMs={nowMs} onShowSteps={onShowSteps} />
        <AccountBlock detail={detail} />
        <TouchesBlock detail={detail} onShowDiff={onShowDiff} />
        <LessonsBlock detail={detail} />
      </aside>
    </>
  );
}
