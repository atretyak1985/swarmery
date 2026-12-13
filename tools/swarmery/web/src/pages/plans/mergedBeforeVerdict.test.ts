// A phase whose PR merged before its own verdict could confirm the work
// (phasestate's merged-before-verdict, plan phase 9 / bloomblum 12.12.2026):
// the state block's copy for the blocker and its create-follow-up action.
import { describe, expect, it } from 'vitest';
import { actionLabel, blockerTitle, waitText } from './phaseStateCopy';
import { NEUTRAL_TERMS } from './landingModel';

describe('merged-before-verdict', () => {
  it('is worded, not the bare code, and names the verdict', () => {
    const title = blockerTitle({ code: 'merged-before-verdict', params: { verdict: 'fail', prNumber: 84 } }, NEUTRAL_TERMS);
    expect(title).not.toBe('merged-before-verdict');
    expect(title.toLowerCase()).toMatch(/verif|verdict|grade/);
  });

  it('labels the create-follow-up action, not the bare id', () => {
    const label = actionLabel('create-follow-up', NEUTRAL_TERMS);
    expect(label).not.toBe('create-follow-up');
    expect(label.toLowerCase()).toContain('follow-up');
  });

  it('words the verify-pending wait, not the default "waiting"', () => {
    const text = waitText('verify-pending');
    expect(text.length).toBeGreaterThan(0);
    expect(text).not.toBe('waiting');
  });
});
