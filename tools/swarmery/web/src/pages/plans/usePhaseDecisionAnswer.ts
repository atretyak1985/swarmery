// The one answer form for a phase decision (POST …/phases/{id}/decisions/{did}),
// whether it is answered in the phase's state block (PhaseStateBlock) or on the
// Needs you page (NeedsYou's phase card): which option is picked, the note, and
// whether there is something to send. Both render it through DecisionCard, so
// the two never disagree about what an answer is.
//
// An agent-declared stop (blocker.params.source === "stop") also takes the
// operator's own answer: option `other` with the text in the note, which the
// daemon then requires (Go internal/phaserun/stopdecision.go answerStopDecision).
// Every other decision takes its note as optional free text.

import { t } from '@lingui/core/macro';
import { useState } from 'react';
import type { PhaseStateBlocker, PhaseStateOption } from '../../api/types';
import type { DecisionOption } from '../../components/place/DecisionCard';
import { DAEMON_STOP_OPTIONS, daemonOptionNote, optionConsequence, optionLabel, paramStr } from './phaseStateCopy';

/** The option id the daemon reads as "the operator's own answer, in the note". */
export const OWN_ANSWER = 'other';

/** The daemon's cap on a decision note. */
export const DECISION_NOTE_MAX = 2000;

/** The element id of the phase's answer controls (PhaseStateBlock), which the
 *  banner and the head's "answer it" move the operator to. */
export const PHASE_ANSWER_ID = 'phase-answer';

/** An agent-declared stop: the one decision that takes an answer of your own. */
export function isStopDecision(blocker: PhaseStateBlocker): boolean {
  return paramStr(blocker.params, 'source') === 'stop';
}

/**
 * Scroll the phase's answer controls into view and focus the first one. False
 * when they are not on the page (the state is still loading).
 */
export function focusPhaseAnswer(): boolean {
  const root = document.getElementById(PHASE_ANSWER_ID);
  if (root === null) return false;
  root.scrollIntoView?.({ block: 'center', behavior: 'smooth' });
  const first = root.querySelector<HTMLElement>(
    'input:not(:disabled), button:not(:disabled), textarea:not(:disabled), a[href]',
  );
  (first ?? root).focus({ preventScroll: true });
  return true;
}

export interface PhaseDecisionAnswer {
  /** The options as DecisionCard lists them; a stop's own answer comes last. */
  choices: readonly DecisionOption[];
  picked: string | null;
  pick: (id: string) => void;
  note: string;
  setNote: (next: string) => void;
  /** The field's hint, which says when the note is required. */
  notePlaceholder: string;
  /** The picked option needs the operator's own paths (allow on a pathless stop). */
  needsPaths: boolean;
  /** The paths field's raw text: entries split on commas, spaces or newlines. */
  paths: string;
  setPaths: (next: string) => void;
  /** What to send, or null while nothing is picked (or an own answer is empty,
   *  or a pathless allow has no paths). */
  payload: { option: string; note: string; paths: string[] } | null;
}

/** The paths field's entries: split on commas and whitespace, blanks dropped. */
export function splitPaths(raw: string): string[] {
  return raw
    .split(/[\s,]+/)
    .map((p) => p.trim())
    .filter((p) => p !== '');
}

export function usePhaseDecisionAnswer(
  options: readonly PhaseStateOption[],
  allowOwn: boolean,
): PhaseDecisionAnswer {
  // The recommended option preselects (plan 097 phase 4); with none, nothing is
  // picked and the answer stays disabled until the operator picks one. Keyed on
  // the option ids so a new decision (different options under a mounted form)
  // re-preselects instead of keeping a stale pick. Done while rendering, never
  // in an effect: an effect lands after the first paint, so the form would show
  // one frame with nothing picked and could overwrite a pick made in that gap.
  const optionsKey = options.map((o) => o.id).join(',');
  const recommended = options.find((o) => o.recommended === true)?.id ?? null;
  const [picked, setPicked] = useState<string | null>(recommended);
  const [note, setNoteRaw] = useState('');
  const [paths, setPaths] = useState('');
  const [pickedFor, setPickedFor] = useState(optionsKey);
  if (pickedFor !== optionsKey) {
    setPickedFor(optionsKey);
    setPicked(recommended);
    setNoteRaw('');
    setPaths('');
  }

  // The daemon's own answers to a criterion-impossible stop (hand over, split
  // off) lead the list, each saying what it does: they are the ways on that
  // need no new run of the same doc, which would only stop again.
  const daemonFirst = [
    ...options.filter((o) => DAEMON_STOP_OPTIONS.includes(o.id)),
    ...options.filter((o) => !DAEMON_STOP_OPTIONS.includes(o.id)),
  ];
  const choices: DecisionOption[] = daemonFirst.map((o) => {
    const consequence = daemonOptionNote(o.id) ?? optionConsequence(o);
    const base = { id: o.id, label: optionLabel(o), ...(consequence === null ? {} : { consequence }) };
    return o.recommended === true ? { ...base, recommended: true } : base;
  });
  if (allowOwn) {
    choices.push({
      id: OWN_ANSWER,
      label: t`My own answer`,
      consequence: t`write it in the field below; the agent gets your words`,
    });
  }

  // A pick that is no longer one of the choices (the options changed under a
  // mounted form) counts as no pick, so it can never be sent.
  const current = picked !== null && choices.some((c) => c.id === picked) ? picked : null;
  const own = current === OWN_ANSWER;
  const text = note.trim();
  const needsPaths = current !== null && options.some((o) => o.id === current && o.needsPaths === true);
  const entries = needsPaths ? splitPaths(paths) : [];
  const payload =
    current === null || (own && text === '') || (needsPaths && entries.length === 0)
      ? null
      : { option: current, note: text, paths: entries };

  return {
    choices,
    picked: current,
    pick: setPicked,
    note,
    setNote: (next) => setNoteRaw(next.slice(0, DECISION_NOTE_MAX)),
    notePlaceholder: own ? t`your answer, in your own words (required)` : t`a note for the agent (optional)`,
    needsPaths,
    paths,
    setPaths,
    payload,
  };
}
