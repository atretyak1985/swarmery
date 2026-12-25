// The loop (handoff §3): five joined cells, Plan → Run → Measure → Learn → Change.
// A whole cell opens the place behind its stage. One with something waiting on the
// operator takes the accent.
//
// The loop has two shapes and nothing between: five across, or, where its own pane is
// too narrow for that, five full-width rows in order. It measures its pane, not the
// window (the sidebar and the list can both be collapsed), and it never wraps: a grid
// that wraps leaves empty cells and breaks the order the loop is there to show.

import { useLingui } from '@lingui/react/macro';
import { Link } from 'react-router-dom';
import { fmtCount, type Stage } from './loopModel';

function StageCell({ stage }: { stage: Stage }): JSX.Element {
  const hot = stage.waiting;
  return (
    <Link
      to={stage.href}
      data-testid={`stage-${stage.id}`}
      data-waiting={hot ? 'true' : 'false'}
      data-tip={stage.linkLabel}
      className={`grid min-w-0 grid-cols-[114px_minmax(0,1fr)] content-start gap-x-3 px-3.5 py-2.5 leading-[normal] transition-colors hover:bg-surface2 focus-visible:-outline-offset-2 @min-[600px]:flex @min-[600px]:flex-col @min-[600px]:px-3 @min-[600px]:py-3.5 ${
        hot ? 'bg-brand-bg' : 'bg-surface'
      }`}
    >
      <div
        className={`pt-1 font-mono text-[11px] tracking-[0.1em] whitespace-nowrap uppercase @min-[600px]:pt-0 ${hot ? 'text-brand' : 'text-ink-faint'}`}
      >
        {stage.step} · {stage.title}
      </div>
      <div className="col-start-2 flex min-w-0 flex-col @min-[600px]:flex-1">
        <div className="flex flex-wrap items-baseline gap-x-1.5 @min-[600px]:mt-1.5">
          <span
            className={`font-mono text-[16px] leading-[1.25] font-medium @min-[600px]:text-[22px] ${hot ? 'text-brand' : 'text-ink'}`}
          >
            {fmtCount(stage.n)}
          </span>
          <span className="text-[12px] text-ink-dim">{stage.unit}</span>
        </div>
        {stage.sentence !== '' && (
          <div className="mt-0.5 text-[12px] leading-[1.45] text-ink-dim @min-[600px]:mt-1.5">{stage.sentence}</div>
        )}
        {stage.alert !== '' && (
          <div className="mt-0.5 text-[12px] leading-[1.45] font-medium text-brand @min-[600px]:mt-auto @min-[600px]:pt-2.5">
            {stage.alert} <span aria-hidden="true">→</span>
          </div>
        )}
      </div>
    </Link>
  );
}

export function LoopMap({ stages }: { stages: readonly Stage[] }): JSX.Element {
  const { t } = useLingui();
  return (
    <div className="@container min-w-0">
      <section
        aria-label={t`The loop, this week`}
        data-testid="loop-map"
        className="grid grid-cols-1 gap-px overflow-hidden rounded-lg border border-line bg-line @min-[600px]:grid-cols-5"
      >
        {stages.map((s) => (
          <StageCell key={s.id} stage={s} />
        ))}
      </section>
    </div>
  );
}
