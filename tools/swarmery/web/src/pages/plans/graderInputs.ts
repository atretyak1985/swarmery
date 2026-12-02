// What a grader (reviewer or verifier) was shown, as one plain-text line for the
// Runs tab. Pure: it reads the recorded GraderInputs and says nothing the record
// does not. `{}` / absent / no `v` means the daemon recorded nothing.

import { i18n } from '@lingui/core';
import { t } from '@lingui/core/macro';
import type { GraderInputs } from '../../api/types';

function stripped(tag: string): string {
  switch (tag) {
    case 'completion-report':
      return t`the executor's report`;
    case 'forecast-posterior':
      return t`its forecast`;
    case 'review':
      return t`earlier reviews`;
    default:
      return tag;
  }
}

function hint(tag: string): string {
  switch (tag) {
    case 'guard-summary':
      return t`Guard summary`;
    case 'look-first':
      return t`Look first`;
    case 'check-first':
      return t`Check first`;
    case 'blast-radius':
      return t`Blast radius`;
    case 'focus-hint':
      return t`Focus hint`;
    case 'round2-brief':
      return t`Round-2 brief`;
    default:
      return tag;
  }
}

function conjunction(items: string[]): string {
  return new Intl.ListFormat(i18n.locale === 'uk' ? 'uk' : 'en-GB', { style: 'long', type: 'conjunction' }).format(items);
}

/** True when the daemon recorded these inputs (a record carries `v`). */
export function hasGraderInputs(inputs: GraderInputs | null | undefined): inputs is GraderInputs {
  return inputs !== null && inputs !== undefined && inputs.v !== undefined;
}

/** One line: what the grader saw. "inputs not recorded" when nothing was kept. */
export function graderInputsSummary(inputs: GraderInputs | null | undefined): string {
  if (!hasGraderInputs(inputs)) return t`inputs not recorded`;
  const parts: string[] = [];
  const docStripped = inputs.docStripped ?? [];
  const hints = inputs.hints ?? [];
  if (docStripped.length > 0) {
    const what = conjunction(docStripped.map(stripped));
    parts.push(t`saw: the document without ${what}`);
  } else if (hints.includes('round2-brief')) {
    parts.push(t`saw: round-2 brief`);
  } else {
    parts.push(t`saw: the whole document`);
  }
  if (inputs.diffBase !== undefined && inputs.diffBase !== '') {
    const base = inputs.diffBase.slice(0, 7);
    parts.push(t`diff from ${base}`);
  }
  const shown = hints.filter((h) => h !== 'round2-brief' || docStripped.length > 0);
  if (shown.length > 0) {
    const names = shown.map(hint).join(', ');
    parts.push(t`hints: ${names}`);
  }
  if (inputs.manual === true) parts.push(t`manual repeat`);
  return parts.join(' · ');
}

/** True when both records name the same non-empty model. */
export function sameGraderModel(a: GraderInputs | null | undefined, b: GraderInputs | null | undefined): boolean {
  const ma = a?.model ?? '';
  return ma !== '' && ma === (b?.model ?? '');
}
