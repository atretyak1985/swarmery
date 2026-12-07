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
  /** What to send, or null while nothing is picked (or an own answer is empty). */
  payload: { option: string; note: string } | null;
}

export function usePhaseDecisionAnswer(
  options: readonly PhaseStateOption[],
  allowOwn: boolean,
): PhaseDecisionAnswer {
  const [picked, setPicked] = useState<string | null>(null);
  const [note, setNoteRaw] = useState('');

  // The daemon's own answers to a criterion-impossible stop (hand over, split
  // off) lead the list, each saying what it does: they are the ways on that
  // need no new run of the same doc, which would only stop again.
  const daemonFirst = [
    ...options.filter((o) => DAEMON_STOP_OPTIONS.includes(o.id)),
    ...options.filter((o) => !DAEMON_STOP_OPTIONS.includes(o.id)),
  ];
  const choices: DecisionOption[] = daemonFirst.map((o) => {
    const consequence = daemonOptionNote(o.id) ?? optionConsequence(o);
    return consequence === null
      ? { id: o.id, label: optionLabel(o) }
      : { id: o.id, label: optionLabel(o), consequence };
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
  const payload = current === null || (own && text === '') ? null : { option: current, note: text };

  return {
    choices,
    picked: current,
    pick: setPicked,
    note,
    setNote: (next) => setNoteRaw(next.slice(0, DECISION_NOTE_MAX)),
    notePlaceholder: own ? t`your answer, in your own words (required)` : t`a note for the agent (optional)`,
    payload,
  };
}
