// The phase header's pipeline strip (plan phase 1, D-1): six steps derived purely
// from EpicPhase + PhaseState, the same facts PhaseStateBlock and the ledger
// already read, so the strip never disagrees with either about the same phase.
//
// Each step's status comes from its own fields, independent of the others — the
// one exception is a skipped phase (blocker `skipped`), which marks every
// not-done step `skipped` rather than leaving it in whatever state it was
// caught at. An unknown status is never produced: a field this file does not
// recognize falls through to `waiting`, so a newer daemon's addition is visible
// as "not accounted for yet" instead of silently matching the wrong step.

import { plural, t } from '@lingui/core/macro';
import { depsOf } from '../../api/phaseState';
import type { EpicPhase, PhaseState } from '../../api/types';
import type { PhaseTab } from './PhasePanel';

export type PipelineStepKey = 'deps' | 'tests-first' | 'implement' | 'verify' | 'review' | 'land';

export type PipelineStepStatus = 'done' | 'active' | 'blocked' | 'waiting' | 'skipped' | 'off';

export interface PipelineStep {
  key: PipelineStepKey;
  label: string;
  status: PipelineStepStatus;
  /** One line — a dependency, a branch, a finding count, a PR; '' when there is
   *  nothing to add past the mark and the name. */
  meta: string;
  /** The phase's own tab the step's detail lives on; null when it has none. */
  target: PhaseTab | null;
}

const KEYS: readonly PipelineStepKey[] = ['deps', 'tests-first', 'implement', 'verify', 'review', 'land'];

const STEP_TARGET: Record<PipelineStepKey, PhaseTab | null> = {
  deps: null,
  'tests-first': 'review',
  implement: 'criteria',
  verify: 'review',
  review: 'review',
  land: 'review',
};

function stepLabel(key: PipelineStepKey): string {
  switch (key) {
    case 'deps':
      return t`Dependencies`;
    case 'tests-first':
      return t`Tests first`;
    case 'implement':
      return t`Implement`;
    case 'verify':
      return t`Verify`;
    case 'review':
      return t`Review`;
    case 'land':
      return t`Land`;
  }
}

interface RawStep {
  status: PipelineStepStatus;
  meta: string;
}

/** Done once the phase is no longer blocked on its own dependencies; blocked
 *  while it is. The daemon's `deps` blocker only holds while a dependency is
 *  unresolved, so "every dependency is done" and "blocker.code !== 'deps'" are
 *  the same fact read two ways. */
function depsStep(state: PhaseState): RawStep {
  if (state.blocker.code !== 'deps') return { status: 'done', meta: '' };
  const list = depsOf(state.blocker.params)
    .map((d) => (d.seq > 0 ? String(d.seq) : d.name))
    .filter((s) => s !== '')
    .join(', ');
  return { status: 'blocked', meta: list === '' ? '' : t`waiting on phase ${list}` };
}

function testsFirstStep(phase: EpicPhase): RawStep {
  if (phase.tddMode !== 'on') return { status: 'off', meta: '' };
  const verdict = phase.tddVerdict;
  if (verdict === 'pass') return { status: 'done', meta: '' };
  if (verdict === 'not-applicable') return { status: 'done', meta: t`not applicable` };
  if (verdict === 'fail' || verdict === 'error') return { status: 'blocked', meta: phase.tddDetail?.reason ?? '' };
  return { status: 'waiting', meta: '' };
}

function implementStep(phase: EpicPhase, state: PhaseState): RawStep {
  if (state.blocker.code === 'running') return { status: 'active', meta: '' };
  if (phase.runState === 'done') return { status: 'done', meta: phase.runBranch };
  if (phase.runState === 'failed' || phase.runState === 'blocked') return { status: 'blocked', meta: phase.runError ?? '' };
  return { status: 'waiting', meta: '' };
}

function verifyStep(phase: EpicPhase, state: PhaseState): RawStep {
  if (phase.verifyMode === 'off') return { status: 'off', meta: '' };
  const v = state.checks.verifyVerdict;
  if (v === '') return { status: 'waiting', meta: '' };
  if (v === 'pass') return { status: 'done', meta: state.checks.verifyDetail };
  return { status: 'blocked', meta: state.checks.verifyDetail };
}

function reviewStep(state: PhaseState): RawStep {
  const findings = state.checks.reviewFindings;
  const meta =
    findings > 0
      ? plural(findings, { one: '# open finding', few: '# open findings', many: '# open findings', other: '# open findings' })
      : '';
  const v = state.checks.reviewVerdict;
  if (v === '') return { status: 'waiting', meta };
  if (v === 'pass') return { status: 'done', meta };
  return { status: 'blocked', meta };
}

function landStep(phase: EpicPhase, state: PhaseState): RawStep {
  // `?? null` / `?.`: a fixture predating the landing lifecycle (migration
  // 0103), like a phase doc fixture elsewhere in this file, carries none.
  const landing = phase.landing ?? null;
  const prNumber = landing?.prNumber ?? null;
  const prMeta = prNumber !== null ? `#${String(prNumber)}` : '';
  if (landing?.state === 'merged') return { status: 'done', meta: prMeta };
  const error = landing?.error ?? null;
  if (state.blocker.code === 'branch-conflict' || error !== null) {
    return { status: 'blocked', meta: error ?? '' };
  }
  if (landing?.state === 'pr_open') return { status: 'active', meta: prMeta };
  return { status: 'waiting', meta: '' };
}

const RAW_STEP: Record<PipelineStepKey, (phase: EpicPhase, state: PhaseState) => RawStep> = {
  deps: (_phase, state) => depsStep(state),
  'tests-first': (phase) => testsFirstStep(phase),
  implement: (phase, state) => implementStep(phase, state),
  verify: (phase, state) => verifyStep(phase, state),
  review: (_phase, state) => reviewStep(state),
  land: (phase, state) => landStep(phase, state),
};

/** The phase header's pipeline strip: the six steps, in order, each with its
 *  status and a one-line `meta`. A skipped phase (blocker `skipped`) downgrades
 *  every not-done step to `skipped` — a step already `done` stays `done`. */
export function phasePipeline(phase: EpicPhase, state: PhaseState): PipelineStep[] {
  const skipped = state.blocker.code === 'skipped';
  return KEYS.map((key) => {
    const raw = RAW_STEP[key](phase, state);
    const status: PipelineStepStatus = skipped && raw.status !== 'done' ? 'skipped' : raw.status;
    return { key, label: stepLabel(key), status, meta: raw.meta, target: STEP_TARGET[key] };
  });
}
