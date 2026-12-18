// The Forecast tab (plan phase 2): the old Report tab's body, moved as-is —
// the forecast story, the prior/posterior breakdown and the Completion Report
// summary. Phase 5 redesigns it (a table, and the files endpoint of D-5).

import { Trans, useLingui } from '@lingui/react/macro';
import { useMemo } from 'react';
import type { EpicPhase } from '../../api/types';
import { Loading } from '../../components/ui';
import { Markdown } from '../../lib/markdown';
import { ForecastSection, RailSection } from './ForecastVsActual';
import { ForecastStory } from './ForecastStory';
import { PlainSummary } from './PlainSummary';
import { extractChecks, type Check } from './planDetailShell';
import { extractSection } from './planModel';

/** The phase's Completion Report, plus the doc's `## Execution record` — the
 * prose account of WHAT WAS DONE. Acceptance criteria are deliberately NOT
 * listed again here: they are the phase's contract, in full on Criteria; this
 * tab keeps only the one-line score, as context for the narrative. */
function PhaseSummary({
  taskId,
  phase,
  doc,
  reportsPending,
}: {
  taskId: number;
  phase: EpicPhase;
  doc: string | null;
  /** The list came without this plan's reports (fetched for the open plan
   * only) — null does not yet mean "none written". */
  reportsPending: boolean;
}): JSX.Element {
  const { t } = useLingui();
  const checks: Check[] = useMemo(() => (doc !== null ? extractChecks(doc) : []), [doc]);
  const execRecord = useMemo(
    // i18n-ignore — the doc's own `## Execution record` heading, matched in the markdown
    () => (doc !== null ? extractSection(doc, 'Execution record') : null),
    [doc],
  );

  if (doc === null || reportsPending) return <Loading label={t`summary…`} />;

  const done = checks.filter((c) => c.done).length;
  const total = checks.length;
  const score = (
    <div className="mb-3 font-mono text-[10.5px] text-ink-faint">
      <Trans>
        {done}/{total} acceptance criteria met · full list on the Criteria tab
      </Trans>
    </div>
  );

  if (phase.completionReport === null && execRecord === null) {
    return (
      <>
        {checks.length > 0 && score}
        <div className="font-mono text-[11.5px] text-ink-faint">
          <Trans>
            no summary of the work written — the executor left neither a{' '}
            <span className="text-ink-dim">## Completion Report</span> nor an{' '}
            <span className="text-ink-dim">## Execution record</span> section in this phase doc
          </Trans>
        </div>
      </>
    );
  }

  return (
    <>
      {phase.completionReport !== null && (
        <RailSection label={t`in plain words`}>
          <PlainSummary taskId={taskId} kind="phase-report" path={phase.docRelPath} version={phase.docUpdatedAt} />
        </RailSection>
      )}
      {checks.length > 0 && score}
      {phase.completionReport !== null && (
        <RailSection label={t`what was done`}>
          <Markdown text={phase.completionReport} softWrap />
        </RailSection>
      )}
      {execRecord !== null && (
        <RailSection label={t`execution record`}>
          <Markdown text={execRecord} softWrap />
        </RailSection>
      )}
    </>
  );
}

export function PhaseForecastTab({
  taskId,
  phase,
  doc,
  reportsPending,
}: {
  taskId: number;
  phase: EpicPhase;
  doc: string | null;
  reportsPending: boolean;
}): JSX.Element {
  return (
    <div className="space-y-5">
      <ForecastStory phase={phase} />
      {phase.surprise == null && <ForecastSection phase={phase} />}
      <PhaseSummary taskId={taskId} phase={phase} doc={doc} reportsPending={reportsPending} />
    </div>
  );
}
