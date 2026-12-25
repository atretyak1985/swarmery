// The one header band of a detail column (Swarmery v4): the page colour, a line under
// it, and 18px above whatever each place puts inside. A session, a plan and a phase
// keep their tabs in the band, so they sit on its foot (`flush`); the rest close it
// with 16px. The band is the first thing in the column, and a blocker or a notice
// stands above its content, inside it.
//
// `bleed` is for a band inside a padded column: it reaches back out to the column's
// edges, the design's `margin: 0 -28px`.
//
// The band stays put while the detail scrolls under it, from `desk` up: below it the
// list and the detail share one scroll and a tall band would take the screen. Its
// parent must hold the body too, because sticky stops at the parent's edge. Its height
// goes to `--detail-band-h`, for whatever anchors or sticks in the scroll beneath it.

import { Trans } from '@lingui/react/macro';
import { type ReactNode, useEffect, useRef } from 'react';
import { Link } from 'react-router-dom';

const BAND_HEIGHT_VAR = '--detail-band-h';

export function DetailHeader({
  banner,
  flush = false,
  bleed = false,
  children,
}: {
  /** Full-width strips above the content: BlockerBanner, NoticeBand. */
  banner?: ReactNode;
  /** Tabs close the band, so it has no foot of its own. */
  flush?: boolean;
  bleed?: boolean;
  children: ReactNode;
}): JSX.Element {
  const bandRef = useRef<HTMLDivElement | null>(null);
  useEffect(() => {
    const band = bandRef.current;
    if (band === null || typeof ResizeObserver === 'undefined') return;
    const root = document.documentElement;
    const observer = new ResizeObserver(() => {
      root.style.setProperty(BAND_HEIGHT_VAR, `${String(band.offsetHeight)}px`);
    });
    observer.observe(band);
    return () => {
      observer.disconnect();
      root.style.removeProperty(BAND_HEIGHT_VAR);
    };
  }, []);

  return (
    <div
      ref={bandRef}
      className={`shrink-0 border-b border-line bg-bg desk:sticky desk:top-0 desk:z-20 ${
        bleed ? '-mx-4 desk:-mx-7' : ''
      }`}
    >
      {banner}
      <div className={`px-4 pt-[18px] desk:px-7 ${flush ? '' : 'pb-4'}`}>{children}</div>
    </div>
  );
}

/** The way back to the list, or to the plan above a phase, at the head of the crumb
 * line. `always` for a phase: its plan is never beside it. */
export function CrumbBack({
  to,
  onClick,
  always = false,
  children,
}: {
  to?: string;
  onClick?: () => void;
  always?: boolean;
  children: ReactNode;
}): JSX.Element {
  const className = `shrink-0 cursor-pointer bg-transparent p-0 text-left whitespace-nowrap text-ink transition-colors hover:underline ${
    always ? '' : 'split:hidden'
  }`;
  const body = (
    <>
      <span aria-hidden="true">← </span>
      {children}
    </>
  );
  return to === undefined ? (
    <button type="button" onClick={onClick} className={className}>
      {body}
    </button>
  ) : (
    <Link to={to} onClick={onClick} className={className}>
      {body}
    </Link>
  );
}

/** Where the banner's call to action goes: another page (`to`), or a control on
 *  this one (`onClick` — e.g. the phase's own answer form, which a link to the
 *  current URL would never reach). */
type BlockerTarget = { to: string; onClick?: undefined } | { onClick: () => void; to?: undefined };

const BANNER_CLASS =
  'flex w-full items-center gap-2.5 border-b border-brand bg-brand-bg px-4 py-[9px] text-left text-[13px] leading-[normal] text-ink focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand desk:px-7';

/** What blocks on the operator, above everything else on a plan or a phase. */
export function BlockerBanner({
  lead,
  detail,
  cta,
  ...target
}: BlockerTarget & {
  lead: string;
  /** Grey, after the lead: `2 guard stops, 1 manual check`. */
  detail?: string | undefined;
  /** The right-hand call to action; `Needs you →` when absent (the queue). */
  cta?: string | undefined;
}): JSX.Element {
  const body = (
    <>
      <span aria-hidden="true" className="h-2 w-2 shrink-0 animate-blink-dot rounded-full bg-brand" />
      <span className="min-w-0">
        <b className="font-semibold">{lead}</b>
        {detail !== undefined && detail !== '' && <span className="text-ink-dim"> · {detail}</span>}
      </span>
      <span className="ml-auto font-mono text-[11px] whitespace-nowrap text-brand">
        {cta ?? <Trans>Needs you →</Trans>}
      </span>
    </>
  );
  if (target.onClick !== undefined) {
    return (
      <button type="button" onClick={target.onClick} className={BANNER_CLASS}>
        {body}
      </button>
    );
  }
  return (
    <Link to={target.to} className={BANNER_CLASS}>
      {body}
    </Link>
  );
}

/** A plain state line above the band's content: paused, archived. */
export function NoticeBand({ children }: { children: ReactNode }): JSX.Element {
  return (
    <div className="border-b border-line px-4 py-2 font-mono text-[11px] leading-[normal] text-ink-dim desk:px-7">
      {children}
    </div>
  );
}
