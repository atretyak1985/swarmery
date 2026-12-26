// Pure rules of a plan phase's landing flow (the Review tab, the landing chip,
// the deps-unmerged "Open PR/MR" buttons). Every label is built from the
// provider's `terms` the daemon sends — nothing here, and nothing that calls
// it, branches on which provider a project uses (SC-11).

import { t } from '@lingui/core/macro';
import type { EpicPhase, PhaseLanding, PhaseLandingState, ProviderTerms } from '../../api/types';

/** The landing fields these rules read. `landing` is optional because a phase
 * fixture written before the landing lifecycle existed carries none; a
 * missing landing reads as `none`. */
export type LandingPhase = Pick<EpicPhase, 'runState' | 'runSessionUuid'> & {
  landing?: Pick<PhaseLanding, 'state'> | null;
};

/** The vocabulary for a host the daemon could not name — the API's own terms
 * for an unknown provider (repoprovider.TermsFor). The fallback when the
 * project's GET /vcs failed and a landing control has no other terms to read. */
// i18n-ignore — the daemon's own provider vocabulary (repoprovider.TermsFor),
// which every other landing label receives untranslated from GET /vcs (plan D7).
export const NEUTRAL_TERMS: Readonly<ProviderTerms> = Object.freeze({
  provider: 'Repository',
  change: 'Change request', // i18n-ignore — see above
  changeShort: 'CR',
});

function stateOf(phase: LandingPhase): PhaseLandingState {
  return phase.landing?.state ?? 'none';
}

/** The landing state in the operator's words, e.g. "PR open" / "MR open". */
export function landingLabel(state: PhaseLandingState, terms: ProviderTerms): string {
  switch (state) {
    case 'none':
      return t`not landed`;
    case 'ready':
      return t`ready to land`;
    case 'pushed':
      return t`pushed`;
    case 'pr_open': {
      const changeShort = terms.changeShort;
      return t`${changeShort} open`;
    }
    case 'merged':
      return t`merged`;
    case 'returned':
      return t`returned to agent`;
  }
}

/** The states a run branch can be pushed (and a change request opened) from:
 * nothing landed yet, already pushed (push again, or open the change request
 * now), or returned to the agent and re-run. */
const LANDABLE: ReadonlySet<PhaseLandingState> = new Set<PhaseLandingState>(['none', 'ready', 'pushed', 'returned']);

/**
 * Whether Push / Push + open <change> may be offered: the run is not live,
 * the phase has run at all (an idle phase has no branch), and the landing
 * lifecycle is not past the push (an open change request or a merge). The
 * server stays the judge — this only keeps dead buttons off the screen.
 */
export function canLand(phase: LandingPhase): boolean {
  if (phase.runState === 'running' || phase.runState === 'idle') return false;
  return LANDABLE.has(stateOf(phase));
}

/** Whether the phase can be sent back to its agent: not live, has run, not merged. */
export function canReturn(phase: LandingPhase): boolean {
  if (phase.runState === 'running' || phase.runState === 'idle') return false;
  return stateOf(phase) !== 'merged';
}

/**
 * Whether the phase panel shows a Review tab: the phase has ever run — a run
 * state other than idle, a run session, or any landing progress. This reads
 * only LandingPhase, so a caller (or fixture) without `runBranch` still gets an
 * answer; the phase DTO does carry `runBranch` now, and the push decision keys
 * on it (`landCriterionAction`). A phase that never ran has nothing to review;
 * the review endpoint's 409 `no-run-branch` covers the rest.
 */
export function hasReviewTab(phase: LandingPhase): boolean {
  // `?? null`: like `landing`, a fixture may omit runSessionUuid entirely.
  return phase.runState !== 'idle' || (phase.runSessionUuid ?? null) !== null || stateOf(phase) !== 'none';
}

/** The change-request link text, `${terms.changeShort} #<n>` ("PR #77"), or
 * null when no change request was opened. Without a number it is the bare
 * short term. */
export function prLinkText(landing: Pick<PhaseLanding, 'prUrl' | 'prNumber'>, terms: ProviderTerms): string | null {
  if (landing.prUrl === null || landing.prUrl === '') return null;
  return landing.prNumber !== null ? `${terms.changeShort} #${String(landing.prNumber)}` : terms.changeShort;
}

/** What an open `[LAND]` criterion on the Criteria tab offers. */
export type LandCriterionAction =
  /** A change request is open: link to it ("PR #12"). */
  | { kind: 'pr-link'; href: string; text: string }
  /** The change request is merged: link to it, with the merge time when known. */
  | { kind: 'merged'; href: string; text: string; landedAt: string | null }
  /** The run branch can be pushed and a change request opened. */
  | { kind: 'land' }
  /** The phase has a run branch, but not in a landable state (running, merged with no link…). */
  | { kind: 'review-only' }
  /** The daemon never ran the phase — there is no branch to land. */
  | { kind: 'no-run-branch' };

/** The phase fields `landCriterionAction` reads. */
export type LandCriterionPhase = LandingPhase & {
  runBranch: string;
  landing?: (Pick<PhaseLanding, 'state' | 'prUrl' | 'prNumber'> & Partial<Pick<PhaseLanding, 'landedAt'>>) | null;
};

/**
 * The action under a `[LAND]` criterion — the same rules the Review tab
 * applies (plan D1), in this order: an open or merged change request with a URL
 * is a link; no run branch means nothing to push; `canLand` offers Push + open
 * <change>; anything else only points at the Review tab.
 */
export function landCriterionAction(phase: LandCriterionPhase, terms: ProviderTerms): LandCriterionAction {
  const landing = phase.landing ?? null;
  if (landing !== null && (landing.state === 'pr_open' || landing.state === 'merged')) {
    const text = prLinkText(landing, terms);
    if (text !== null && landing.prUrl !== null) {
      return landing.state === 'merged'
        ? { kind: 'merged', href: landing.prUrl, text, landedAt: landing.landedAt ?? null }
        : { kind: 'pr-link', href: landing.prUrl, text };
    }
  }
  if (phase.runBranch === '') return { kind: 'no-run-branch' };
  if (canLand(phase)) return { kind: 'land' };
  return { kind: 'review-only' };
}

/** The phase id a phase-run branch names (`swarm/phase-123` → 123), or null for
 * any other branch. */
export function branchToPhaseId(branch: string): number | null {
  const m = /^swarm\/phase-(\d+)$/.exec(branch.trim());
  if (m === null) return null;
  const id = Number(m[1]);
  return Number.isSafeInteger(id) && id > 0 ? id : null;
}

/** What the phase card's landing chip shows: its text, and the change-request
 * URL when the chip is a link. */
export interface LandingChip {
  state: Exclude<PhaseLandingState, 'none'>;
  text: string;
  href: string | null;
}

/**
 * The phase card's landing chip, or null when there is nothing to say (the
 * phase has not reached the landing flow). An open change request with a URL
 * is a link labelled `prLinkText` ("PR #12"); a merge gets a check mark; every
 * other state is `landingLabel`.
 */
export function landingChip(
  landing: Pick<PhaseLanding, 'state' | 'prUrl' | 'prNumber'>,
  terms: ProviderTerms,
): LandingChip | null {
  const { state } = landing;
  if (state === 'none') return null;
  if (state === 'pr_open') {
    const text = prLinkText(landing, terms);
    if (text !== null && landing.prUrl !== null) return { state, text, href: landing.prUrl };
  }
  const label = landingLabel(state, terms);
  return { state, text: state === 'merged' ? `${label} ✓` : label, href: null };
}

/** The review-findings fields of a phase (migration 0123); both optional so an
 *  older daemon's payload, or a fixture, reads as "none". */
export interface FindingsPhase {
  reviewBlocks?: readonly unknown[] | undefined;
  legacyReview?: boolean | undefined;
  /** An open review decision is answered on the Review tab (phase 9). */
  reviewDecision?: unknown;
}

/** Whether the phase has anything for the Review tab's findings table: a
 *  `kind: review` round in its doc, or the D21 legacy badge. */
export function hasReviewFindings(phase: FindingsPhase): boolean {
  return (phase.reviewBlocks?.length ?? 0) > 0 || phase.legacyReview === true || phase.reviewDecision != null;
}

/** Whether the phase panel shows a Review tab at all: a run to land
 *  (hasReviewTab) or review findings to read — an interactive or backfilled
 *  review of a phase the daemon never ran still belongs on it. */
export function showsReviewTab(phase: LandingPhase & FindingsPhase): boolean {
  return hasReviewTab(phase) || hasReviewFindings(phase);
}

/** The fields isLandingInFlight reads. */
export type InFlightPhase = LandingPhase &
  Pick<EpicPhase, 'checkboxesDone' | 'checkboxesTotal' | 'landOpen' | 'manualOpen'>;

/** Whether a phase's own work is finished and its change request is open or
 * merged: every criterion a run closes is ticked (only `[LAND]` and `[MANUAL]`
 * may be open) — the same rule the daemon's settle applies. Such a phase has
 * nothing to run; a run would only re-cut the branch its change request is
 * built from. */
export function isLandingInFlight(phase: InFlightPhase): boolean {
  const state = stateOf(phase);
  if (state !== 'pr_open' && state !== 'merged') return false;
  if (phase.checkboxesTotal <= 0) return false;
  return phase.checkboxesDone + phase.landOpen + phase.manualOpen >= phase.checkboxesTotal;
}
