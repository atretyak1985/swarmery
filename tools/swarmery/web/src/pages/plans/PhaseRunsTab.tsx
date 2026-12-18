// The Runs tab's own body (plan phase 4, SC-5, mockup artboard "Запуски"):
// each run as a bar on a timeline, and under it a table — model, duration,
// cost, tokens, criteria before → after, outcome — one row per run the daemon
// grouped under this phase (`phaseRuns`). The phase's review ledger —
// ReviewStateLedger / ReviewFindings / ImplicitDecisions — is phase-level data
// (no run-level link exists in the doc model, and this plan does not add one),
// so it renders under the run it most plausibly belongs to: the phase's own
// current run session (`phase.runSessionUuid`), falling back to the most
// recent run when that session was pruned or the phase never stamped one.

import { Fragment } from 'react';
import { Trans, useLingui } from '@lingui/react/macro';
import { Link, useNavigate } from 'react-router-dom';
import type { EpicPhase, ProviderTerms, Session } from '../../api/types';
import { fmtTokens } from '../../lib/format';
import { useSessionHref } from '../../lib/sessionHref';
import { modelShortName } from '../../lib/sessionModelChip';
import { ImplicitDecisions } from './ImplicitDecisions';
import { OrphanBranches } from './OrphanBranches';
import { phaseRuns } from './phaseLedgerModel';
import { isUnresolvedOutcome, RunCompletedChip, RunOutcomeChip } from './phaseChips';
import { runSpan } from './PhaseLedger';
import { fmtSpent } from './planModel';
import { ReviewFindings } from './ReviewFindings';
import { ReviewStateLedger } from './ReviewStateLedger';
import { timeline, type RunTimelineTone } from './runsTimelineModel';

const TONE_CLS: Record<RunTimelineTone, string> = {
  first: 'bg-blue',
  done: 'bg-green',
  continued: 'bg-ink-faint',
  failed: 'bg-red',
  running: 'bg-green motion-safe:animate-pulse',
};

/** The run the phase's review ledger belongs to: its stamped current run when
 *  that session is still among the loaded runs, else the most recent one. */
function ledgerOwner(runs: readonly Session[], runSessionUuid: string | null): string | null {
  if (runSessionUuid !== null && runs.some((r) => r.sessionUuid === runSessionUuid)) return runSessionUuid;
  return runs.at(-1)?.sessionUuid ?? null;
}

function hasReviewLedger(phase: EpicPhase): boolean {
  return (
    (phase.reviewBlocks?.length ?? 0) > 0 ||
    phase.legacyReview === true ||
    (phase.reviewHold ?? '') !== '' ||
    phase.reviewDecision != null ||
    (phase.declaredDecisions?.length ?? 0) > 0 ||
    (phase.undeclaredDecisions?.length ?? 0) > 0 ||
    phase.runBranch !== ''
  );
}

function OutcomeCell({ owner, phase, onOpen }: { owner: boolean; phase: EpicPhase; onOpen: () => void }): JSX.Element {
  if (!owner) return <span className="font-mono text-[10.5px] text-ink-faint">—</span>;
  if (isUnresolvedOutcome(phase.runOutcome)) {
    return <RunOutcomeChip phase={phase} outcome={phase.runOutcome} onOpen={onOpen} />;
  }
  if (phase.runOutcome === 'completed') return <RunCompletedChip phase={phase} />;
  return <span className="font-mono text-[10.5px] text-ink-faint">—</span>;
}

export interface PhaseRunsTabProps {
  taskId: number;
  phase: EpicPhase;
  sessions: readonly Session[] | null;
  now: number;
  terms: ProviderTerms | null;
  onDocChanged: () => void;
}

export function PhaseRunsTab({ taskId, phase, sessions, now, terms, onDocChanged }: PhaseRunsTabProps): JSX.Element {
  const { t } = useLingui();
  const sessionHref = useSessionHref();
  const navigate = useNavigate();
  const runs = phaseRuns(sessions, phase.id);

  if (runs.length === 0) {
    return (
      <div className="space-y-4">
        <p className="font-mono text-[11.5px] text-ink-faint">{t`this phase has not run yet`}</p>
        <OrphanBranches taskId={taskId} phaseId={phase.id} />
      </div>
    );
  }

  const segs = timeline(runs, now);
  const owner = ledgerOwner(runs, phase.runSessionUuid);
  const showLedger = hasReviewLedger(phase);

  return (
    <div id="phase-runs" className="space-y-4">
      <div aria-hidden="true" className="relative h-2 overflow-hidden rounded-full bg-line">
        {segs.map((s) => (
          <span
            key={s.sessionUuid}
            title={s.label}
            className={`absolute top-0 h-full rounded-full ${TONE_CLS[s.tone]}`}
            style={{ left: `${String(s.leftPct)}%`, width: `${String(s.widthPct)}%` }}
          />
        ))}
      </div>
      <table className="w-full border-collapse text-left">
        <thead>
          <tr className="border-b border-line font-mono text-[10px] tracking-[0.1em] text-ink-faint uppercase">
            <th className="py-1.5 pr-2 font-normal">
              <Trans>run</Trans>
            </th>
            <th className="py-1.5 pr-2 font-normal">
              <Trans>model</Trans>
            </th>
            <th className="py-1.5 pr-2 font-normal">
              <Trans>duration</Trans>
            </th>
            <th className="py-1.5 pr-2 font-normal">
              <Trans>cost</Trans>
            </th>
            <th className="py-1.5 pr-2 font-normal">
              <Trans>tokens</Trans>
            </th>
            <th className="py-1.5 pr-2 font-normal">
              <Trans>criteria</Trans>
            </th>
            <th className="py-1.5 text-right font-normal">
              <Trans>outcome</Trans>
            </th>
          </tr>
        </thead>
        <tbody>
          {runs.map((r) => {
            const isOwner = r.sessionUuid === owner;
            return (
              <Fragment key={r.sessionUuid}>
                <tr data-testid="run-row" className="border-b border-line/60">
                  <td className="py-1.5 pr-2">
                    <Link to={sessionHref(r.sessionUuid)} className="text-ink-2 hover:text-brand hover:underline">
                      {r.title ?? r.sessionUuid.slice(0, 8)}
                    </Link>
                  </td>
                  <td className="py-1.5 pr-2 font-mono text-[11px] text-ink-dim">
                    {r.model !== null ? modelShortName(r.model) : '—'}
                  </td>
                  <td className="py-1.5 pr-2 font-mono text-[11px] text-ink-dim">{runSpan(r, now)}</td>
                  <td className="py-1.5 pr-2 font-mono text-[11px] text-ink-dim">
                    {r.costUsd != null ? fmtSpent(r.costUsd) : '—'}
                  </td>
                  <td className="py-1.5 pr-2 font-mono text-[11px] text-ink-dim">
                    {r.tokens != null ? fmtTokens(r.tokens) : '—'}
                  </td>
                  <td className="py-1.5 pr-2 font-mono text-[11px] text-ink-dim">
                    {isOwner
                      ? `${phase.runCheckboxesBefore !== null ? `${String(phase.runCheckboxesBefore)} → ` : ''}${String(phase.checkboxesDone)}/${String(phase.checkboxesTotal)}`
                      : '—'}
                  </td>
                  <td className="py-1.5 text-right">
                    <OutcomeCell owner={isOwner} phase={phase} onOpen={() => navigate(sessionHref(r.sessionUuid))} />
                  </td>
                </tr>
                {isOwner && showLedger && (
                  <tr>
                    <td colSpan={7} className="pb-3">
                      <div data-testid={`run-ledger-${r.sessionUuid}`} className="space-y-3 pt-1 pl-1">
                        {terms !== null && (
                          <ReviewStateLedger
                            taskId={taskId}
                            phaseId={phase.id}
                            runBranch={phase.runBranch}
                            landing={phase.landing ?? null}
                            terms={terms}
                            checkboxesDone={phase.checkboxesDone}
                            checkboxesTotal={phase.checkboxesTotal}
                            manualOpen={phase.manualOpen}
                            guard={null}
                            onRefreshed={onDocChanged}
                          />
                        )}
                        <ReviewFindings
                          blocks={phase.reviewBlocks ?? []}
                          legacy={phase.legacyReview === true}
                          hold={phase.reviewHold ?? ''}
                          decision={phase.reviewDecision ?? null}
                          onAnswered={onDocChanged}
                        />
                        <ImplicitDecisions
                          declared={phase.declaredDecisions ?? []}
                          undeclared={phase.undeclaredDecisions ?? []}
                        />
                      </div>
                    </td>
                  </tr>
                )}
              </Fragment>
            );
          })}
        </tbody>
      </table>
      <OrphanBranches taskId={taskId} phaseId={phase.id} />
    </div>
  );
}
