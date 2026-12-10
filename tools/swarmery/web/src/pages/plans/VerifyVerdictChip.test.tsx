// @vitest-environment jsdom
//
// verify-inconclusive-lifecycle phase 2: an inconclusive verdict the operator
// accepted without a re-grade reads `verify accepted` in a neutral tone, with
// the reason and the date in its tooltip — never `verify inconclusive`, and
// never anything that looks like a passing grade.

import { cleanup, render, screen } from '../../test/render';
import { afterEach, describe, expect, it } from 'vitest';
import { VerifyVerdictChip } from './VerifyVerdictChip';

afterEach(cleanup);

describe('VerifyVerdictChip', () => {
  it('renders an unaccepted inconclusive verdict in amber with the verifier detail', () => {
    render(<VerifyVerdictChip verdict="inconclusive" detail="timeout after 20m" />);
    const chip = screen.getByText('verify inconclusive');
    expect(chip.className).toContain('text-amber');
    expect(chip.getAttribute('data-tip')).toBe('timeout after 20m');
  });

  it('renders an accepted inconclusive verdict as `verify accepted`, neutral, reason and date in the tooltip', () => {
    render(
      <VerifyVerdictChip
        verdict="inconclusive"
        detail="timeout after 20m"
        accepted={{ at: '2026-12-10T14:03:00Z', reason: 'suite needs a GPU runner; checked by hand' }}
      />,
    );
    expect(screen.queryByText('verify inconclusive')).toBeNull();
    const chip = screen.getByText('verify accepted');
    expect(chip.className).not.toContain('text-amber');
    expect(chip.className).not.toContain('text-green');
    const tip = chip.getAttribute('data-tip') ?? '';
    expect(tip).toContain('suite needs a GPU runner; checked by hand');
    expect(tip).toContain('2026-12-10');
  });

  it('ignores an acceptance on a verdict that is not inconclusive', () => {
    render(<VerifyVerdictChip verdict="fail" detail={null} accepted={{ at: '2026-12-10T14:03:00Z', reason: 'x' }} />);
    expect(screen.getByText('verify failed')).toBeTruthy();
    expect(screen.queryByText('verify accepted')).toBeNull();
  });

  it('renders nothing for an ungraded phase', () => {
    const { container } = render(<VerifyVerdictChip verdict={null} detail={null} />);
    expect(container.textContent).toBe('');
  });
});
