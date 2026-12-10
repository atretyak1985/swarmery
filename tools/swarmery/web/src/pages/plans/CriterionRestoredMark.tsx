// The "restored" marker on a criterion of the phase's criteria list (frozen
// criteria, proportional quality gates phase 3 → this view in phase 9).
//
// At quality standard and up the executor may tick a criterion but never edit
// it: every copy-back puts the lent labels back and records what it undid as
// the run's `criteria_tampered` event ({"edits": CriterionEdit[]}). The list
// shows the RESTORED text — the doc as the plan wrote it — so without a marker
// the operator could not tell that the executor tried to change it, nor what it
// wrote instead. The tooltip carries the executor's words; the marker is
// focusable and labelled, so it is not a hover-only fact.

import { t } from '@lingui/core/macro';
import { useLingui } from '@lingui/react/macro';
import type { CriterionEdit, RunEvent } from '../../api/types';

/** A criterion label compared without its whitespace differences. */
function norm(s: string): string {
  return s.replace(/\s+/g, ' ').trim();
}

function isEdit(v: unknown): v is CriterionEdit {
  if (typeof v !== 'object' || v === null) return false;
  const k = (v as { kind?: unknown }).kind;
  return k === 'reworded' || k === 'added' || k === 'deleted';
}

/** The run's restored criteria, keyed by their (normalised) lent label: the
 *  latest `criteria_tampered` event's reworded and deleted edits. The daemon
 *  writes a new event whenever the run's set of edits grows, each carrying the
 *  whole set, so the latest is the run's answer. An added criterion was kept
 *  (unticked), not restored, and is left out. An unreadable detail yields an
 *  empty map — the marker is decoration, never a reason for the list to fail. */
export function restoredCriteria(events: readonly RunEvent[]): Map<string, CriterionEdit> {
  const out = new Map<string, CriterionEdit>();
  const latest = [...events].reverse().find((e) => e.kind === 'criteria_tampered');
  if (latest === undefined) return out;
  let parsed: unknown;
  try {
    parsed = JSON.parse(latest.detail);
  } catch {
    return out;
  }
  const edits = (parsed as { edits?: unknown } | null)?.edits;
  if (!Array.isArray(edits)) return out;
  for (const e of edits) {
    if (!isEdit(e) || e.kind === 'added' || (e.before ?? '') === '') continue;
    out.set(norm(e.before ?? ''), e);
  }
  return out;
}

/** What the tooltip says the executor did. */
function editTip(e: CriterionEdit): string {
  if (e.kind === 'deleted') return t`restored: the executor deleted this criterion; the copy-back put it back unticked`;
  const after = e.after ?? '';
  return t`restored: the executor reworded this criterion to "${after}"; the copy-back put the original back`;
}

export function CriterionRestoredMark({
  text,
  events,
  restored,
}: {
  /** The criterion's line text as the doc holds it. */
  text: string;
  events?: readonly RunEvent[];
  /** Precomputed restoredCriteria(events) — a list passes one map for all rows. */
  restored?: Map<string, CriterionEdit>;
}): JSX.Element | null {
  const { t } = useLingui();
  const map = restored ?? restoredCriteria(events ?? []);
  const edit = map.get(norm(text));
  if (edit === undefined) return null;
  const tip = editTip(edit);
  return (
    <span
      data-testid="criterion-restored"
      data-tip={tip}
      aria-label={tip}
      // biome-ignore lint/a11y/noNoninteractiveTabindex: the tooltip is the point; a keyboard user must reach it too.
      tabIndex={0}
      className="mt-0.5 inline-block rounded border border-amber/40 px-1.5 py-px font-mono text-[10px] text-amber focus-visible:outline focus-visible:outline-2 focus-visible:outline-amber"
    >
      {t`restored`}
    </span>
  );
}
