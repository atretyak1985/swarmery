// The Criteria tab's pure logic (plan phase-3-criteria-tab): split a
// criterion's label into prose, its own command line and its `SC-n` tags, and
// render the one-line evidence a row shows for its tick state.

import { t } from '@lingui/core/macro';
import type { EpicPhase, PhaseLanding } from '../../api/types';
import type { Check } from './planDetailShell';
import type { CriterionKind } from './PhaseCriteriaTab';

/** A backtick span starting with one of these reads as a command, not prose —
 *  the doc's own verify/copy-paste-prompt vocabulary. */
const COMMAND_PREFIX_RE = /^(go|npm|npx|bash|make|grep|rg|git|cd)\s/;

/** A backtick span that is nothing but an `SC-n` reference. */
const TAG_RE = /^SC-\d+$/i;

export interface SplitCriterion {
  /** The label with its command and tag spans removed, whitespace collapsed.
   *  Any other backtick span (a filename, a flag) stays, inline code and all. */
  prose: string;
  /** The first command-looking backtick span, unquoted; null when none. */
  command: string | null;
  /** Every `SC-n` backtick span, in order, uppercased. */
  tags: string[];
}

/** `splitCriterion` pulls the FIRST command-looking backtick span out as
 *  `command` and every `SC-n` span out as a tag — both removed from `prose` so
 *  the tab can render the command as its own code line and the tags as chips,
 *  without doubling either into the running text. */
export function splitCriterion(text: string): SplitCriterion {
  const tags: string[] = [];
  let command: string | null = null;
  const removeSpans: Array<[number, number]> = [];
  const re = /`([^`]*)`/g;
  let m: RegExpExecArray | null = re.exec(text);
  while (m !== null) {
    const content = m[1] ?? '';
    if (command === null && COMMAND_PREFIX_RE.test(content)) {
      command = content;
      removeSpans.push([m.index, m.index + m[0].length]);
    } else if (TAG_RE.test(content)) {
      tags.push(content.toUpperCase());
      removeSpans.push([m.index, m.index + m[0].length]);
    }
    m = re.exec(text);
  }
  let prose = text;
  for (const [start, end] of [...removeSpans].sort((a, b) => b[0] - a[0])) {
    prose = prose.slice(0, start) + prose.slice(end);
  }
  prose = prose.replace(/\s+/g, ' ').trim();
  // A removed span can orphan the sentence's own closing punctuation (`` `npm
  // test`. `` → "passes ."): drop it rather than leave a dangling mark with a
  // gap in front of it.
  prose = prose.replace(/\s+([.,;:!?])$/, '');
  return { prose, command, tags };
}

/** What `criterionEvidence` needs beyond the check and the phase: the class
 *  already resolved (so it is computed once per row, not re-derived), and —
 *  when known — the run that ticked this exact criterion. No data links a
 *  tick to a specific run today (sessions carry no sequence number, only a
 *  uuid), so `tickedInRun` is always absent for now; the branch stays here for
 *  when that data exists. */
export interface CriterionEvidenceState {
  kind: CriterionKind;
  tickedInRun?: number;
}

/** One line of evidence for a criterion row: who/what closed it, or — while
 *  open — what would. */
export function criterionEvidence(
  c: Check,
  phase: Pick<EpicPhase, 'verifyVerdict' | 'verifyDetail'> & { landing?: Pick<PhaseLanding, 'state'> | null },
  state: CriterionEvidenceState,
): string {
  if (c.done) return state.tickedInRun !== undefined ? t`marked in run #${state.tickedInRun}` : t`marked`;
  if (state.kind === 'manual') return t`you mark it`;
  if (state.kind === 'land') {
    return phase.landing?.state === 'merged' ? t`merged, not ticked in the doc yet` : t`closes when it lands`;
  }
  if (phase.verifyVerdict !== null && (phase.verifyDetail ?? '') !== '') {
    return (phase.verifyDetail ?? '').split('\n')[0] ?? '';
  }
  return t`the verifier has not run yet`;
}
