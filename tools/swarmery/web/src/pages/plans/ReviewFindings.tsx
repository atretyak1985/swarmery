// A phase's review findings on its Review tab, inline (migration 0123): every
// `kind: review` round of the phase doc as the daemon projected it — written by
// the daemon's review stage, run-plan's orchestrator, or backfilled by hand —
// grouped by round, oldest first, each finding with its type, location,
// criterion, whether a test caught it, its evidence and whether a later round
// resolved it. A phase finished before findings existed shows the «legacy
// review» badge instead (D21): information, never a blocker.
//
// D20: when the latest round is incomplete (`complete: false` — a reviewer that
// timed out, wrote no readable block, stopped early, or whose block disagrees
// with its verdict), the tab says so above the rounds: the phase is held, it is
// not a passed review, and only the operator can lift it — repeat the review or
// accept it as is. The daemon runs at most two rounds on its own (D42).

import { plural, t } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { answerPhaseDecision } from '../../api/guard';
import type { NeedsYouDecision, ReviewBlock, ReviewFinding } from '../../api/types';
import { fmtAgo } from '../../lib/format';

export interface ReviewFindingsProps {
  /** The doc's rounds, oldest first (`phase.reviewBlocks ?? []`). */
  blocks: readonly ReviewBlock[];
  /** D21: Done before review findings existed, and no block. */
  legacy: boolean;
  /** D20: why the latest round is incomplete (`phase.reviewHold`), "" or
   *  absent when it is complete. */
  hold?: string;
  /** The phase's open review decision (`phase.reviewDecision`): answered inline
   *  here — repeat the review or accept it as is. */
  decision?: NeedsYouDecision | null;
  /** Called after an answer was recorded (refetch the plan). */
  onAnswered?: () => void;
}

/** The inline answer to a review decision: the question and one button per
 *  option, POSTed to the phase's decision endpoint. */
export function ReviewDecisionActions({
  decision,
  onAnswered,
}: {
  decision: NeedsYouDecision;
  onAnswered?: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const answer = (option: string): void => {
    setBusy(option);
    setError(null);
    answerPhaseDecision(decision.taskId, decision.phaseId, decision.decisionId, option, '')
      .then(() => onAnswered?.())
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(null));
  };
  const id = decision.decisionId;
  return (
    <div role="group" aria-label={t`Review decision ${id}`} className="mt-2 border-t border-amber/30 pt-2">
      <p className="text-[11px] text-ink-2">
        <span className="mr-1 font-mono text-[10.5px] text-amber">{id}</span>
        {decision.question}
      </p>
      <div className="mt-1.5 flex flex-wrap gap-1.5">
        {decision.options.map((o) => (
          <button
            key={o.id}
            type="button"
            disabled={busy !== null}
            onClick={() => answer(o.id)}
            className="rounded border border-line bg-surface px-2 py-0.5 font-mono text-[10.5px] text-ink-2 hover:border-amber/60 focus-visible:outline focus-visible:outline-2 focus-visible:outline-amber disabled:opacity-50"
          >
            {busy === o.id ? t`answering…` : o.label}
          </button>
        ))}
      </div>
      {error !== null && (
        <p role="alert" className="mt-1 font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </div>
  );
}

/** The daemon's bound on automatic review rounds per cycle (D42). */
export const MAX_AUTO_REVIEW_ROUNDS = 2;

/** The rounds count line: "2 rounds" / "1 round" (plan round excluded). */
export function roundsText(blocks: readonly ReviewBlock[]): string {
  const n = blocks.filter((b) => b.round !== 'plan').length;
  return plural(n, { one: '# review round', few: '# review rounds', many: '# review rounds', other: '# review rounds' });
}

function HoldBanner({
  hold,
  decision,
  onAnswered,
}: {
  hold: string;
  decision: NeedsYouDecision | null;
  onAnswered?: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const max = String(MAX_AUTO_REVIEW_ROUNDS);
  return (
    <div role="status" aria-label={t`Review incomplete`} className="rounded-lg border border-amber/40 bg-amber/10 px-2.5 py-2">
      <div className="font-mono text-[10px] tracking-[0.14em] text-amber uppercase">
        <Trans>Review incomplete — not a passed review</Trans>
      </div>
      <p className="mt-1 font-mono text-[10.5px] break-words text-ink-2">{hold}</p>
      <p className="mt-1 text-[11px] text-ink-dim">
        <Trans>
          The phase is held until the operator decides: repeat the review, or accept it as is. The daemon runs at most{' '}
          {max} review rounds on its own.
        </Trans>
      </p>
      {decision !== null && <ReviewDecisionActions decision={decision} {...(onAnswered ? { onAnswered } : {})} />}
    </div>
  );
}

/** An open review decision with a complete latest round — a FAIL at round 2. */
function DecisionBanner({ decision, onAnswered }: { decision: NeedsYouDecision; onAnswered?: () => void }): JSX.Element {
  const { t } = useLingui();
  return (
    <div role="status" aria-label={t`Review did not settle`} className="rounded-lg border border-amber/40 bg-amber/10 px-2.5 py-2">
      <div className="font-mono text-[10px] tracking-[0.14em] text-amber uppercase">
        <Trans>Review did not settle — the operator decides</Trans>
      </div>
      <ReviewDecisionActions decision={decision} {...(onAnswered ? { onAnswered } : {})} />
    </div>
  );
}

const VERDICT_CLS: Record<ReviewBlock['verdict'], string> = {
  PASS: 'border-green/40 text-green',
  FAIL: 'border-red/40 text-red',
  INCONCLUSIVE: 'border-amber/40 text-amber',
};

const CHIP = 'rounded border px-1.5 py-px font-mono text-[9px]';

/** "daemon review" / "interactive review" / "backfilled" — the source chip. */
export function sourceText(source: ReviewBlock['source']): string {
  switch (source) {
    case 'daemon':
      return t`daemon review`;
    case 'backfill':
      return t`backfilled`;
    default:
      return t`interactive review`;
  }
}

/** "Round 2" / "Plan round". */
export function roundText(round: string): string {
  return round === 'plan' ? t`Plan round` : t`Round ${round}`;
}

/** A finding's type as the row labels it. `spec` blames the phase DOC, not the
 *  code (proportional quality gates, phase 4): a fix round cannot repair it, so
 *  it reads "doc problem" in its own tone rather than one more code type. */
export function findingTypeLabel(type: string): string {
  if (type === 'spec') return t`doc problem`;
  return type === '' ? '—' : type;
}

/** The finding's location: `file:line`, the bare file, or "—". */
function location(f: ReviewFinding): string {
  if (f.file === '') return '—';
  return f.line !== null ? `${f.file}:${String(f.line)}` : f.file;
}

/** D22: one finding as a row, not a table cell — id, a meta line (type ·
 *  location · criterion · whether a test caught it), the evidence clamped to
 *  three lines with an expander once it runs longer, and the resolution. */
function FindingRow({ f }: { f: ReviewFinding }): JSX.Element {
  const { t } = useLingui();
  const [expanded, setExpanded] = useState(false);
  const resolvedBy = f.resolvedBy;
  const evidence = f.evidence === '' ? '—' : f.evidence;
  const long = evidence.length > 160 || f.note.length > 160 || evidence.includes('\n') || f.note.includes('\n');
  return (
    <div
      data-testid="finding-row"
      className="grid grid-cols-[44px_minmax(0,1fr)_auto] items-start gap-3 border-t border-line/60 py-1.5"
    >
      <span className="font-mono text-[11px] font-bold text-ink-2">{f.id}</span>
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 font-mono text-[10px] text-ink-faint">
          <span
            data-testid="finding-type"
            data-tone={f.type === 'spec' ? 'spec' : 'code'}
            className={f.type === 'spec' ? 'rounded border border-brand/40 px-1 text-brand' : undefined}
            title={f.type === 'spec' ? t`the review says the phase doc itself is wrong — revise the plan, a rerun cannot fix it` : undefined}
          >
            {findingTypeLabel(f.type)}
          </span>
          <span className="break-all">{location(f)}</span>
          {f.criterion !== '' && <span className="text-ink-2">{f.criterion}</span>}
          {f.testCaught ? <span className="text-green">{t`test caught`}</span> : <span>{t`no test caught`}</span>}
        </div>
        <div className={`mt-0.5 text-[11px] break-words whitespace-pre-wrap text-ink-2 ${expanded ? '' : 'line-clamp-3'}`}>
          {evidence}
          {f.note !== '' && <span className="text-ink-faint"> — {f.note}</span>}
        </div>
        {long && (
          <button
            type="button"
            onClick={() => setExpanded((v) => !v)}
            className="mt-0.5 font-mono text-[10px] text-ink-faint transition-colors hover:text-brand"
          >
            {expanded ? t`show less` : t`show more`}
          </button>
        )}
      </div>
      <span className="font-mono text-[10.5px]">
        {resolvedBy !== null ? (
          <span className="text-green">{resolvedBy === 'plan' ? t`resolved in the plan round` : t`resolved in round ${resolvedBy}`}</span>
        ) : (
          <span className="text-amber">{t`open`}</span>
        )}
      </span>
    </div>
  );
}

function Round({ block }: { block: ReviewBlock }): JSX.Element {
  const { t } = useLingui();
  const title = roundText(block.round);
  const count = String(block.findings.length);
  return (
    <section aria-label={title} className="rounded-lg border border-line bg-surface/40 px-2.5 py-2">
      <div className="flex flex-wrap items-center gap-1.5">
        <h4 className="font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase">{title}</h4>
        <span className={`${CHIP} ${VERDICT_CLS[block.verdict]}`}>{block.verdict}</span>
        <span className={`${CHIP} border-line text-ink-dim`}>{sourceText(block.source)}</span>
        {!block.complete && <span className={`${CHIP} border-amber/40 text-amber`}>{t`incomplete`}</span>}
        {block.unparsable && (
          <span
            className={`${CHIP} border-amber/40 text-amber`}
            title={t`the reviewer wrote no readable kind: review block — its own words are in the doc`}
          >
            {t`unparsable`}
          </span>
        )}
        {block.writtenAt !== '' && (
          <span className="font-mono text-[10px] text-ink-faint" title={block.writtenAt}>
            {fmtAgo(block.writtenAt)}
          </span>
        )}
      </div>
      {block.scopeLeft.length > 0 && (
        <div className="mt-1 font-mono text-[10.5px] text-amber">
          <Trans>not reviewed: {block.scopeLeft.join(', ')}</Trans>
        </div>
      )}
      {block.findings.length === 0 ? (
        <p className="mt-1 font-mono text-[10.5px] text-ink-faint">
          <Trans>No findings.</Trans>
        </p>
      ) : (
        <div aria-label={t`${title}: ${count} findings`} className="mt-1.5">
          {block.findings.map((f) => (
            <FindingRow key={f.id} f={f} />
          ))}
        </div>
      )}
    </section>
  );
}

export function ReviewFindings({
  blocks,
  legacy,
  hold = '',
  decision = null,
  onAnswered,
}: ReviewFindingsProps): JSX.Element | null {
  const { t } = useLingui();
  const held = hold.trim() !== '';
  if (blocks.length === 0 && !legacy && !held && decision === null) return null;
  const answered = onAnswered ? { onAnswered } : {};
  return (
    <section aria-label={t`Review findings`} className="space-y-2">
      <div className="flex flex-wrap items-center gap-1.5">
        <h3 className="font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase">
          <Trans>Review findings</Trans>
        </h3>
        {legacy && (
          <span
            className={`${CHIP} border-line text-ink-dim`}
            title={t`finished before review findings were recorded — nothing is missing and nothing is required`}
          >
            {t`legacy review`}
          </span>
        )}
        {blocks.length > 0 && <span className="font-mono text-[10px] text-ink-faint">{roundsText(blocks)}</span>}
        {held && <span className={`${CHIP} border-amber/40 text-amber`}>{t`review incomplete`}</span>}
      </div>
      {held && <HoldBanner hold={hold} decision={decision} {...answered} />}
      {!held && decision !== null && <DecisionBanner decision={decision} {...answered} />}
      {blocks.map((b) => (
        <Round key={b.round} block={b} />
      ))}
    </section>
  );
}
