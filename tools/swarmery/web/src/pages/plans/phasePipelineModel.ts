// The phase header's pipeline strip (plan phase 1, D-1): six steps derived purely
// from EpicPhase + PhaseState, the same facts PhaseStateBlock and the ledger
// already read, so the strip never disagrees with either about the same phase.
//
// Each step's status comes from its own fields, independent of the others, with
// two exceptions: a skipped phase (blocker `skipped`) marks every not-done step
// `skipped` rather than leaving it in whatever state it was caught at, and a
// run whose test-writer session is still writing keeps `implement` waiting. An unknown status is never produced: a field this file does not
// recognize falls through to `waiting`, so a newer daemon's addition is visible
// as "not accounted for yet" instead of silently matching the wrong step.

import { plural, t } from '@lingui/core/macro';
import { depsOf } from '../../api/phaseState';
import type { EpicPhase, PhaseState } from '../../api/types';
import { compactSpan } from '../../lib/sessionsView';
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
  'tests-first': 'runs',
  implement: 'criteria',
  verify: 'runs',
  review: 'runs',
  land: 'runs',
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
      return t({ message: 'Verify', context: 'a step of the phase' });
    case 'review':
      return t`Review`;
    case 'land':
      return t({ message: 'Land', context: 'a step of the phase' });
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
function depsStep(phase: EpicPhase, state: PhaseState): RawStep {
  if (state.blocker.code !== 'deps') {
    const seqs = phase.dependsOn.map((seq) => `#${String(seq)}`).join(', ');
    return { status: 'done', meta: seqs === '' ? t`waits on nothing` : t`${seqs} landed` };
  }
  const list = depsOf(state.blocker.params)
    .map((d) => (d.seq > 0 ? String(d.seq) : d.name))
    .filter((s) => s !== '')
    .join(', ');
  return { status: 'blocked', meta: list === '' ? '' : t`waiting on phase ${list}` };
}

/** The step answers two different questions over a run's life, and says which:
 *  before the run ends, whether the failing tests exist yet (the strict
 *  test-writer session, when the run has one); after it, what the test-first
 *  check found in the history. The check only runs once the run settles, so a
 *  phase with no test-writer has nothing to report until then — its meta says
 *  so instead of leaving a bare "waiting" beside an active implement step. */
function testsFirstStep(phase: EpicPhase, state: PhaseState): RawStep {
  if (phase.tddMode !== 'on') return { status: 'off', meta: t`switched off` };
  const writer = phase.testWriter ?? null;
  if (writer?.state === 'running') return { status: 'active', meta: t`writing the failing tests` };
  const verdict = phase.tddVerdict;
  if (verdict === 'pass') return { status: 'done', meta: '' };
  if (verdict === 'not-applicable') return { status: 'done', meta: t`not applicable` };
  if (verdict === 'fail' || verdict === 'error') return { status: 'blocked', meta: phase.tddDetail?.reason ?? '' };
  if (writer?.state === 'failed') return { status: 'blocked', meta: writer.reason };
  if (writer?.state === 'done') return { status: 'done', meta: t`tests written · rechecked after the run` };
  return { status: 'waiting', meta: state.blocker.code === 'running' ? t`checked after the run` : '' };
}

/** How long the run has been going, in one unit. */
function startedAgo(phase: EpicPhase, now: number): string {
  const at = phase.runStartedAt === null ? Number.NaN : Date.parse(phase.runStartedAt);
  if (Number.isNaN(at)) return '';
  const span = compactSpan(now - at);
  return t`going for ${span}`;
}

/** `running` covers the whole run, the test-writer session included; the
 *  executor has not started while that session is still writing. */
function implementStep(phase: EpicPhase, state: PhaseState, now: number): RawStep {
  if (state.blocker.code === 'running') {
    return phase.testWriter?.state === 'running' ? { status: 'waiting', meta: '' } : { status: 'active', meta: startedAgo(phase, now) };
  }
  if (phase.runState === 'done') return { status: 'done', meta: phase.runBranch };
  if (phase.runState === 'failed' || phase.runState === 'blocked') return { status: 'blocked', meta: phase.runError ?? '' };
  return { status: 'waiting', meta: '' };
}

function verifyStep(phase: EpicPhase, state: PhaseState): RawStep {
  if (phase.verifyMode === 'off') return { status: 'off', meta: t`switched off` };
  const v = state.checks.verifyVerdict;
  if (v === '') {
    const total = phase.checkboxesTotal;
    const meta = plural(total, { one: '# criterion', few: '# criteria', many: '# criteria', other: '# criteria' });
    return { status: 'waiting', meta: total > 0 ? meta : '' };
  }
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
  if (v === '') return { status: 'waiting', meta: meta === '' ? t`after verification` : meta };
  if (v === 'pass') return { status: 'done', meta };
  return { status: 'blocked', meta };
}

/** `landing.error` is "<code>: <the tool's words>"; the strip has room for what
 *  is wrong, and the action below the strip says what to do about it. */
function landingErrorNote(error: string): string {
  switch (error.split(':', 1)[0]) {
    case 'lent-files-in-diff':
      return t`extra plan files in the branch`;
    case 'not-authenticated':
      return t`sign in to the code host`;
    case 'merge-conflict':
      return t`conflicts with the base branch`;
    case 'merge-blocked':
      return t`the host's rules hold the merge`;
    default:
      return error;
  }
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
    return { status: 'blocked', meta: error === null ? '' : landingErrorNote(error) };
  }
  if (landing?.state === 'pr_open') return { status: 'active', meta: prMeta };
  return { status: 'waiting', meta: t`nothing sent yet` };
}

const RAW_STEP: Record<PipelineStepKey, (phase: EpicPhase, state: PhaseState, now: number) => RawStep> = {
  deps: (phase, state) => depsStep(phase, state),
  'tests-first': (phase, state) => testsFirstStep(phase, state),
  implement: implementStep,
  verify: (phase, state) => verifyStep(phase, state),
  review: (_phase, state) => reviewStep(state),
  land: (phase, state) => landStep(phase, state),
};

/** The phase header's pipeline strip: the six steps, in order, each with its
 *  status and a one-line `meta`. A skipped phase (blocker `skipped`) downgrades
 *  every not-done step to `skipped` — a step already `done` stays `done`. */
export function phasePipeline(phase: EpicPhase, state: PhaseState, now: number = Date.now()): PipelineStep[] {
  const skipped = state.blocker.code === 'skipped';
  return KEYS.map((key) => {
    const raw = RAW_STEP[key](phase, state, now);
    const status: PipelineStepStatus = skipped && raw.status !== 'done' ? 'skipped' : raw.status;
    return { key, label: stepLabel(key), status, meta: raw.meta, target: STEP_TARGET[key] };
  });
}
