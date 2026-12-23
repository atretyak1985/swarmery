// A phase's own page, the one true header of its own island (D-15, D-17): a
// sticky band with the blocker banner over it when one waits on the operator,
// a breadcrumb back to the plan with ↑/↓, the big name, the state sentence
// (D-16) and the actions beside it, the pipeline card under them, and the five
// tabs on the band's foot, so they stay put while the body scrolls. The shell
// only: the body and every handler stay in PhaseDetailPanel, which owns the
// doc, the checkbox writes and the runs. The way back is the breadcrumb and
// Escape.
//
// The header band is `sticky top-0` of its OWN scrolling island, the only one
// on a phase page (the plan's header is hidden there) — so it needs no
// `--detail-parent-band-h`. The island drops its top padding on a phase page
// (EpicDetail), so the band starts at the island's top edge with no gap.

import type { MessageDescriptor } from '@lingui/core';
import { msg, plural, t } from '@lingui/core/macro';
import { useLingui } from '@lingui/react/macro';
import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import type { Epic, EpicPhase } from '../../api/types';
import { DetailHeader } from '../../components/place/DetailHeader';
import type { GlyphState } from '../../components/place/StateGlyph';
import { nextTabIndex } from '../../components/Tabs';
import { modelShortName } from '../../lib/sessionModelChip';

/** The state sentence's dot and lead, in the state's colour (handoff §4). */
const STATE_DOT: Partial<Record<GlyphState, string>> = {
  needs: 'animate-blink-dot bg-amber',
  working: 'animate-pulse bg-green',
  done: 'bg-ink-dim',
  failed: 'bg-red',
};
const STATE_TEXT: Partial<Record<GlyphState, string>> = {
  needs: 'text-amber',
  working: 'text-green',
  done: 'text-ink-dim',
  failed: 'text-red',
};

export type PhaseTab = 'overview' | 'criteria' | 'runs' | 'forecast' | 'doc';

/** The phase page's tabs; labels are message descriptors, resolved with `i18n._()`
 * where they render. All five render — unlike the retired `edit`, `doc` is a
 * real view (D-3), not an action in disguise. */
export const PHASE_TABS: readonly { id: PhaseTab; label: MessageDescriptor }[] = [
  { id: 'overview', label: msg`Overview` },
  { id: 'criteria', label: msg`Criteria` },
  { id: 'runs', label: msg`Runs` },
  { id: 'forecast', label: msg`Forecast and actual` },
  { id: 'doc', label: msg`Document` },
];

/** "Phase 3 of 4 · 6/8 criteria · opus" — where the phase stands, in one line. */
export function phasePanelSubtitle(epic: Epic, phase: EpicPhase): string {
  const at = epic.phases.findIndex((p) => p.seq === phase.seq);
  const position = String(at + 1);
  const count = String(epic.phases.length);
  const seq = String(phase.seq);
  const done = String(phase.checkboxesDone);
  const parts = [
    at >= 0 ? t`Phase ${position} of ${count}` : t`Phase ${seq}`,
    plural(phase.checkboxesTotal, {
      one: `${done}/# criterion`,
      few: `${done}/# criteria`,
      many: `${done}/# criteria`,
      other: `${done}/# criteria`,
    }),
  ];
  const model = phase.runModel ?? phase.docModel;
  if (model !== null) parts.push(modelShortName(model));
  return parts.join(' · ');
}

/** True when a key press belongs to a text field, not to the page. */
function typingIn(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName);
}

export interface PhasePanelProps {
  epic: Epic;
  phase: EpicPhase;
  tab: PhaseTab;
  onTab: (tab: PhaseTab) => void;
  /** Step to the previous / next phase (↑ / ↓); undefined at the ends. */
  onPrev?: (() => void) | undefined;
  onNext?: (() => void) | undefined;
  /** Back to the plan; the breadcrumb's link. */
  onBack?: (() => void) | undefined;
  /** The stage word and its colour class, in the breadcrumb. */
  stage?: { label: string; tone: string } | undefined;
  /** The URL of each tab — when given, the tabs are real links (their click
   * navigates; `onTab` then only serves callers without it). */
  hrefFor?: ((tab: PhaseTab) => string) | undefined;
  /** The BlockerBanner, above the band's content. */
  banner?: ReactNode;
  /** The state sentence (D-16): a dot, a lead word, and the ledger's own note —
   * `phaseLedgerModel.phaseStateLine`. Directly under the name. */
  stateLine?: { state: GlyphState; lead: string; rest: string } | undefined;
  /** The live run's session link, at the end of the state sentence — shown only
   * while a run session exists for this phase. */
  liveHref?: string | undefined;
  /** The pipeline card (`PhasePipeline`), inside the header band under the
   * name, like the plan header's own strip; folds away with the state sentence
   * when the header is collapsed. */
  pipeline?: ReactNode;
  /** The small number beside a tab's label. */
  tabCounts?: Partial<Record<PhaseTab, string>> | undefined;
  /** Beside the name, in the header band — never on the tabs row. */
  actions?: ReactNode;
  children: ReactNode;
}

const NAV_BUTTON =
  'h-5 w-[22px] cursor-pointer rounded-[5px] border border-line bg-transparent p-0 font-mono text-[11px] leading-none text-ink-dim transition-colors hover:text-ink disabled:cursor-default disabled:opacity-40';

const HEADER_COLLAPSED_KEY = 'swarmery.phaseHeaderCollapsed';

/** Folded unless the operator unfolded it last time; folded too when storage
 * is unavailable (Safari private mode throws on access, not just on write). */
function readStoredCollapsed(): boolean {
  try {
    return localStorage.getItem(HEADER_COLLAPSED_KEY) !== '0';
  } catch {
    return true;
  }
}

export function PhasePanel({
  epic,
  phase,
  tab,
  onTab,
  onPrev,
  onNext,
  onBack,
  stage,
  hrefFor,
  banner,
  stateLine,
  liveHref,
  pipeline,
  tabCounts = {},
  actions,
  children,
}: PhasePanelProps): JSX.Element {
  const { t, i18n } = useLingui();
  const panelRef = useRef<HTMLElement | null>(null);
  const tabRefs = useRef<Partial<Record<PhaseTab, HTMLElement | null>>>({});
  const titleId = useId();
  // Folded, the band keeps its breadcrumb, name and actions and gives the state
  // sentence and the pipeline card back to the body. One choice for every phase,
  // kept across visits, apart from the plan header's own.
  const [collapsed, setCollapsed] = useState(readStoredCollapsed);
  const toggleCollapsed = (): void => {
    const next = !collapsed;
    setCollapsed(next);
    try {
      localStorage.setItem(HEADER_COLLAPSED_KEY, next ? '1' : '0');
    } catch {
      // The choice then lasts for this visit only.
    }
  };
  // Latest handlers without re-running the listener effect (callers pass arrows).
  // Synced in the layout phase, like the listener below, so a key pressed right
  // after a commit never reaches a stale handler.
  const handlers = useRef({ onPrev, onNext });
  useLayoutEffect(() => {
    handlers.current = { onPrev, onNext };
  });

  // Opening a phase moves focus onto its page (the ledger line that opened it is
  // gone), so a keyboard user lands where the content is.
  useEffect(() => {
    panelRef.current?.focus({ preventScroll: true });
  }, []);

  // ↑/↓ step through the plan's phases from anywhere on the page, except while
  // typing in a field (the Edit tab's textarea, the criteria filter). Installed
  // in the layout phase so the shortcut exists as soon as the panel's DOM does:
  // a passive effect can run after the panel is already visible.
  useLayoutEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent): void => {
      if (typingIn(e.target)) return;
      const { onPrev: prev, onNext: next } = handlers.current;
      if (e.key === 'ArrowUp' && prev !== undefined) {
        e.preventDefault();
        prev();
      } else if (e.key === 'ArrowDown' && next !== undefined) {
        e.preventDefault();
        next();
      }
    };
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('keydown', onKey);
    };
  }, []);

  const tabs = PHASE_TABS;
  const label = PHASE_TABS.find((def) => def.id === tab);
  const at = epic.phases.findIndex((p) => p.seq === phase.seq);
  const position = String(at + 1);
  const count = String(epic.phases.length);
  const branch = phase.runBranch ?? '';
  const current = tabs.findIndex((def) => def.id === tab);

  const onTabsKey = (e: KeyboardEvent<HTMLDivElement>): void => {
    const next = nextTabIndex(e.key, Math.max(current, 0), tabs.length);
    if (next === null) return;
    const target = tabs[next];
    if (target === undefined) return;
    e.preventDefault();
    const el = tabRefs.current[target.id];
    el?.focus();
    if (hrefFor !== undefined) el?.click();
    else onTab(target.id);
  };

  return (
    <section ref={panelRef} aria-labelledby={titleId} tabIndex={-1} className="outline-none">
      <DetailHeader bleed flush banner={banner}>
        <div className="flex min-w-0 items-center gap-2 font-mono text-[12px] leading-[normal] text-ink-dim">
          {onBack !== undefined && (
            <>
              <button
                type="button"
                onClick={onBack}
                data-tip={t`back to the plan (Esc)`}
                className="shrink-0 cursor-pointer bg-transparent p-0 text-left whitespace-nowrap text-ink-3 transition-colors hover:text-brand"
              >
                {t`← all phases`}
              </button>
              <span aria-hidden="true">·</span>
            </>
          )}
          <span className="shrink-0 whitespace-nowrap">{at >= 0 ? t`phase ${position} of ${count}` : `#${String(phase.seq)}`}</span>
          {stage !== undefined && (
            <>
              <span aria-hidden="true">·</span>
              <span className={`shrink-0 whitespace-nowrap ${stage.tone}`}>{stage.label}</span>
            </>
          )}
          {branch !== '' && (
            <>
              <span aria-hidden="true">·</span>
              <span className="min-w-0 truncate">{branch}</span>
            </>
          )}
          <span className="ml-auto inline-flex shrink-0 gap-0.5">
            <button
              type="button"
              onClick={onPrev}
              disabled={onPrev === undefined}
              aria-label={t`previous phase`}
              data-tip={t`previous phase · ↑`}
              className={NAV_BUTTON}
            >
              ↑
            </button>
            <button
              type="button"
              onClick={onNext}
              disabled={onNext === undefined}
              aria-label={t`next phase`}
              data-tip={t`next phase · ↓`}
              className={NAV_BUTTON}
            >
              ↓
            </button>
            <button
              type="button"
              onClick={toggleCollapsed}
              aria-expanded={!collapsed}
              aria-label={collapsed ? t`expand phase header` : t`collapse phase header`}
              data-tip={collapsed ? t`show the state and the pipeline card` : t`fold the header down to its name`}
              className={`${NAV_BUTTON} ml-1`}
            >
              <span aria-hidden="true">{collapsed ? '▾' : '▴'}</span>
            </button>
          </span>
        </div>
        <div className="mt-2 flex flex-wrap items-start justify-between gap-4">
          <div className="flex min-w-0 flex-1 flex-col gap-2">
            <h1
              id={titleId}
              className="m-0 text-[28px] leading-[1.25] font-semibold tracking-[-0.01em] text-balance text-ink"
            >
              {phase.name}
            </h1>
            {!collapsed && stateLine !== undefined && (
              <div className="flex flex-wrap items-center gap-2.5 text-[14px] leading-normal text-ink-2">
                <span
                  aria-hidden="true"
                  className={`size-[9px] shrink-0 rounded-full ${STATE_DOT[stateLine.state] ?? 'bg-ink-faint'}`}
                />
                <span>
                  <b className={`font-semibold ${STATE_TEXT[stateLine.state] ?? 'text-ink-faint'}`}>{stateLine.lead}</b> ·{' '}
                  {stateLine.rest}
                </span>
                {liveHref !== undefined && (
                  <Link to={liveHref} className="font-mono text-[12px] text-brand hover:underline">
                    {t`open the run live →`}
                  </Link>
                )}
              </div>
            )}
          </div>
          {actions !== undefined && <div className="flex flex-wrap gap-2">{actions}</div>}
        </div>
        {!collapsed && pipeline !== undefined && <div className="mt-4">{pipeline}</div>}
        <nav aria-label={t`phase sections`} className="mt-2.5">
          <div
            role="tablist"
            aria-label={t`phase details tabs`}
            onKeyDown={onTabsKey}
            className="flex flex-wrap items-center gap-0.5"
          >
            {tabs.map((def, i) => {
              const selected = def.id === tab;
              const text = i18n._(def.label);
              const ref = (el: HTMLElement | null): void => {
                tabRefs.current[def.id] = el;
              };
              const className = `-mb-px inline-flex min-h-11 cursor-pointer items-center gap-1.5 border-b-2 bg-transparent px-3.5 text-[14px] leading-[normal] whitespace-nowrap transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand ${
                selected ? 'border-brand text-ink' : 'border-transparent text-ink-dim hover:text-ink'
              }`;
              const tabIndex = selected || (current === -1 && i === 0) ? 0 : -1;
              const body = (
                <>
                  {text}
                  {tabCounts[def.id] !== undefined && (
                    <span className="font-mono text-[11px] text-ink-dim">{tabCounts[def.id]}</span>
                  )}
                </>
              );
              return hrefFor !== undefined ? (
                <Link
                  key={def.id}
                  ref={ref}
                  to={hrefFor(def.id)}
                  role="tab"
                  aria-selected={selected}
                  tabIndex={tabIndex}
                  className={className}
                >
                  {body}
                </Link>
              ) : (
                <button
                  key={def.id}
                  ref={ref}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  tabIndex={tabIndex}
                  onClick={() => onTab(def.id)}
                  className={className}
                >
                  {body}
                </button>
              );
            })}
          </div>
        </nav>
      </DetailHeader>
      <div
        role="tabpanel"
        aria-label={label === undefined ? tab : i18n._(label.label)}
        className="mt-[18px] text-[13px] leading-relaxed"
      >
        {children}
      </div>
    </section>
  );
}
