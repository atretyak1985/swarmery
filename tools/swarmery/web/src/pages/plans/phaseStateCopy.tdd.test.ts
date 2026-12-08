// The test-first decision's three answers are the daemon's own options, so the
// daemon leaves them unworded and this file is where the operator's words for
// them live — beside the guard's and the review's.
import { describe, expect, it } from 'vitest';
import { optionLabel } from './phaseStateCopy';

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
