// @vitest-environment jsdom
//
// SC-7: the Spec tab's test-state chip — Verified / Partial / No coverage, with
// the backing test paths and the proving phase. A separate chip beside the
// phase claim, never the ✓; nothing at all when the daemon computed no state
// (quality off).

import { cleanup, render, screen } from '../../test/render';
import { afterEach, describe, expect, it } from 'vitest';
import { SpecTraceChip } from './SpecTraceChip';

afterEach(cleanup);

describe('SpecTraceChip', () => {
  it('renders verified with the tests and the phase', () => {
    render(
      <SpecTraceChip
        state="verified"
        tests={['internal/a/a_test.go', 'web/src/b.test.tsx']}
        testPhase={7}
      />,
    );
    const chip = screen.getByText('verified');
    expect(chip.className).toContain('text-green');
    expect(chip.getAttribute('data-tip')).toBe(
      'proved by phase 7: internal/a/a_test.go, web/src/b.test.tsx',
    );
    expect(screen.getByText('internal/a/a_test.go')).toBeTruthy();
    expect(screen.getByText('web/src/b.test.tsx')).toBeTruthy();
  });

  it('renders partial in amber', () => {
    render(<SpecTraceChip state="partial" tests={['a_test.go']} testPhase={3} />);
    const chip = screen.getByText('partial');
    expect(chip.className).toContain('text-amber');
    expect(chip.getAttribute('data-tip')).toBe(
      'tests from phase 3 are tagged but not proven test-first: a_test.go',
    );
  });

  it('renders no coverage when no test is tagged', () => {
    render(<SpecTraceChip state="none" tests={[]} testPhase={3} />);
    const chip = screen.getByText('no test');
    expect(chip.getAttribute('data-tip')).toBe('no test is tagged with this criterion');
  });

  it('renders nothing when the daemon computed no state', () => {
    const { container } = render(<SpecTraceChip state={null} tests={[]} testPhase={null} />);
    expect(container.textContent).toBe('');
  });
});
