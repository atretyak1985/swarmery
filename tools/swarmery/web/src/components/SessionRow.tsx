// One session in the list: the shared ListRow fed from the session (handoff §1).
// A glyph, the title, a project tag, one sentence, and the age. A session a plan ran is
// `Phase 13 · implementation`, with the plan under it. The
// chips the old card carried (model, context, cost, handoff, proc) moved to the
// detail's numbers strip, tabs and ⋯; the row keeps only state, plus at most ONE
// warning flag past a threshold (artboard 2a on v4, plan D-7): context, then a
// shared file, then the plan's limit (rowFlag). A running session the watchdog
// sampled also shows its process tree (ProcTreeChip) under the sentence: what
// it runs is what tells a pile of node processes' owner apart in the list.

import { useLingui } from '@lingui/react/macro';
import type { NeedsYouItem, Session } from '../api/types';
import { projectLabel } from '../lib/format';
import { useSessionHref } from '../lib/sessionHref';
import { phaseRunNames } from '../lib/phaseRunName';
import { rowAge, rowFlag, rowState, rowSummary, type RowFlag } from '../lib/sessionsView';
import { useNowMs } from '../lib/sessionState';
import { useSessionConflicts } from '../lib/swarm';
import { ProcTreeChip } from './ProcTreeChip';
import { ListRow, type SummaryTone } from './place/ListRow';
import { StateGlyph } from './place/StateGlyph';

export function SessionRow({
  session,
  now = null,
  gate,
  selected = false,
  hideProject = false,
  name,
  label,
  tag,
  note,
}: {
  session: Session;
  /** Live last action, fed by event_appended WS messages. */
  now?: string | null;
  /** The blocker the needs-you queue holds for this session. */
  gate?: NeedsYouItem | undefined;
  selected?: boolean;
  /** The list is scoped to one project, so naming it says nothing. */
  hideProject?: boolean;
  /** What to call a session a plan ran, when the host counts its attempts
   * (lib/phaseRunName.ts); absent, the row names it alone. */
  name?: string | undefined;
  /** A fan-out row names its role, not the run: `plan controller`, a phase. */
  label?: string;
  /** A fan-out row's role tag: `ctl`, `#5`. */
  tag?: string;
  /** Replaces the sentence: a controller explainer, a retry attempt. */
  note?: string | null;
}): JSX.Element {
  const { t, i18n } = useLingui();
  const nowMs = useNowMs();
  const sessionHref = useSessionHref();
  const state = rowState(session, nowMs, gate);
  const plan = session.planGroup != null;
  const heading = label ?? (plan ? (name ?? phaseRunNames([session], i18n).get(session.id) ?? null) : session.title);
  const fanOut = label !== undefined;
  const summary = fanOut
    ? (note ?? (now !== null && state === 'working' ? now : undefined))
    : rowSummary(session, state, nowMs, now, gate);
  const tone: SummaryTone = state === 'needs' ? 'needs' : state === 'failed' ? 'failed' : 'default';
  const place = hideProject ? undefined : projectLabel(session.projectName, session.projectSlug);
  const conflicts = useSessionConflicts(session.id);
  const flag = rowFlag(session, conflicts.length > 0);
  const flagText: Record<RowFlag, string> = { context: t`⚠ context`, conflict: t`⚠ conflict`, limit: t`⚠ limit` };
  return (
    <ListRow
      glyph={<StateGlyph state={state} />}
      title={heading ?? t`(untitled session)`}
      untitled={heading == null}
      tag={tag ?? place}
      flag={flag === null ? undefined : flagText[flag]}
      summary={summary ?? undefined}
      summaryTone={tone}
      footer={
        session.procTree == null ? undefined : (
          <span className="mt-1 flex">
            <ProcTreeChip tree={session.procTree} />
          </span>
        )
      }
      age={rowAge(session, state, nowMs, gate)}
      selected={selected}
      to={sessionHref(session.id)}
    />
  );
}
