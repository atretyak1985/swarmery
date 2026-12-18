// The test-first decision's three answers are the daemon's own options, so the
// daemon leaves them unworded and this file is where the operator's words for
// them live — beside the guard's and the review's.
import { describe, expect, it } from 'vitest';
import type { ProviderTerms } from '../../api/types';
import { blockerTitle, optionLabel } from './phaseStateCopy';

describe('test-first decision options', () => {
  it.each([
    ['relaunch', 'Relaunch from a clean branch'],
    ['accept', 'Accept as is'],
    ['tdd-off', 'Turn the test-first check off for this phase'],
  ])('words %s', (id, label) => {
    expect(optionLabel({ id })).toBe(label);
  });

  it('keeps an agent-worded option as written', () => {
    expect(optionLabel({ id: 'relaunch', label: 'Start over' })).toBe('Start over');
  });
});

describe('already-landed', () => {
  const terms: ProviderTerms = { provider: 'Host A', change: 'Pull Request', changeShort: 'PR' };

  it('a phase that changed no files says no change request is needed', () => {
    expect(blockerTitle({ code: 'already-landed', params: { branch: 'swarm/phase-7', noChanges: true } }, terms)).toBe(
      'Nothing to land — this phase changed no files, so no Pull Request is needed. Close the phase to finish it',
    );
  });

  it('work landed by another road keeps its own words', () => {
    expect(blockerTitle({ code: 'already-landed', params: { branch: 'swarm/phase-7' } }, terms)).toBe(
      'Landed — the run branch can now be closed',
    );
  });
});
