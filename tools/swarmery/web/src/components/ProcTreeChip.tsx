// Process-tree chip (test-worker-budget phase 11): what a running session's
// process tree holds right now — processes, test workers among them, and their
// resident memory — as the daemon's watchdog last sampled it (sessionDTO
// .procTree, internal/procbudget). Renders nothing when the daemon sends no
// sample (ended session, no watchdog, an older daemon).
//
// Amber when the tree runs more test workers than its budget, or holds more
// than 80% of its memory budget. Colour is never the only signal: the amber
// state leads with a ⚠ glyph and the accessible name says "over budget". The
// tooltip names the budgets, whether they are enforced, and the sample's age.
//
// Inside a list row (a link) the chip must stay non-interactive, so it is
// focusable only where the host asks for it (the session detail header).

import { plural, t as tr } from '@lingui/core/macro';
import { useLingui } from '@lingui/react/macro';
import type { SessionProcTree } from '../api/types';
import { fmtAgo, fmtNum } from '../lib/format';

const MIB = 1024 * 1024;
const GIB = 1024 * MIB;

/** Share of the memory budget past which the chip turns amber. */
export const MEM_WARN_SHARE = 0.8;

/** Bytes → whole MB below 1 GB, GB with one decimal from 1 GB up (binary units). */
export function fmtTreeBytes(bytes: number): string {
  if (bytes < GIB) {
    const mb = fmtNum(Math.round(bytes / MIB));
    return tr`${mb} MB`;
  }
  const gb = fmtNum(bytes / GIB, { minimumFractionDigits: 1, maximumFractionDigits: 1 });
  return tr`${gb} GB`;
}

/** True when the tree is past a budget that is on (0 = that rule off). */
export function procTreeOverBudget(tree: SessionProcTree): boolean {
  const workers = tree.workerBudget > 0 && tree.workers > tree.workerBudget;
  const memory = tree.memBudgetBytes > 0 && tree.rssBytes > tree.memBudgetBytes * MEM_WARN_SHARE;
  return workers || memory;
}

export function ProcTreeChip({
  tree,
  focusable = false,
  className = '',
}: {
  tree: SessionProcTree | null | undefined;
  /** Focusable for the keyboard tooltip; leave off inside a link row. */
  focusable?: boolean;
  className?: string;
}): JSX.Element | null {
  const { t } = useLingui();
  if (tree == null) return null;

  const over = procTreeOverBudget(tree);
  const procs = plural(tree.procs, { one: '# proc', few: '# procs', many: '# procs', other: '# procs' });
  const workers = plural(tree.workers, {
    one: '# worker',
    few: '# workers',
    many: '# workers',
    other: '# workers',
  });
  const memory = fmtTreeBytes(tree.rssBytes);
  const text = `${procs} · ${workers} · ${memory}`;

  const workerBudget = tree.workerBudget > 0 ? String(tree.workerBudget) : t`off`;
  const memBudget = tree.memBudgetBytes > 0 ? fmtTreeBytes(tree.memBudgetBytes) : t`off`;
  const ago = fmtAgo(tree.sampledAt);
  const enforced = tree.enforced ? t`enforced` : t`stats only, not enforced`;
  const tip = t`budget: ${workerBudget} test workers, ${memBudget} memory (${enforced}) · sampled ${ago}`;

  const sentence = t`${tree.procs} processes, ${tree.workers} of them test workers, ${memory} of memory`;
  const label = over ? t`over budget: ${sentence}` : sentence;

  return (
    <span
      data-testid="proc-tree-chip"
      data-over={over ? 'true' : 'false'}
      role="img"
      tabIndex={focusable ? 0 : undefined}
      aria-label={`${label} — ${tip}`}
      data-tip={tip}
      className={`inline-flex shrink-0 items-center gap-1 rounded-full border px-[7px] py-0.5 font-mono text-[10px] whitespace-nowrap ${
        over ? 'border-amber/50 bg-amber/10 text-amber' : 'border-line-strong text-ink-3'
      } ${focusable ? 'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand' : ''} ${className}`}
    >
      {over && <span aria-hidden="true">⚠</span>}
      {text}
    </span>
  );
}
