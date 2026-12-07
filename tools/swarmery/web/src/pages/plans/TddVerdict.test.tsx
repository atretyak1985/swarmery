// @vitest-environment jsdom
//
// The TDD verdict block: for a failed deterministic test-first check it names
// WHICH check failed, the files it failed on, the commit it judged and the tail
// of what the suite printed — the four facts that say what to do next. A phase
// that never opted in, or one that passed, shows nothing but its row.

import { cleanup, render, screen } from '../../test/render';
import { afterEach, describe, expect, it } from 'vitest';
import type { TddDetail } from '../../api/types';
import { TddVerdict, tddCheckLabel } from './TddVerdict';

afterEach(cleanup);

const FROZEN: TddDetail = {
  class: 'fixable',
  check: 'frozen',
  files: ['internal/tddcheck/run_test.go', 'web/src/widget.test.tsx'],
  commit: 'abc1234def',
  output: 'FAIL\tinternal/tddcheck\t0.3s\n',
  suite: 'go',
};

describe('TddVerdict', () => {
  it('renders the failed check, the files, the commit and the output tail', () => {
    render(<TddVerdict mode="on" verdict="fail" detail={FROZEN} />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    expect(block.textContent).toContain('test files changed after the first commit');
    expect(block.textContent).toContain('internal/tddcheck/run_test.go');
    expect(block.textContent).toContain('web/src/widget.test.tsx');
    // The commit is shown short — a 40-char SHA in a 10px mono row is noise.
    expect(block.textContent).toContain('abc1234');
    expect(block.textContent).toContain('FAIL');
    expect(block.textContent).toContain('go');
  });

  it('names every check in the closed set', () => {
    for (const check of ['tests-only', 'red', 'green', 'frozen'] as const) {
      render(<TddVerdict mode="on" verdict="fail" detail={{ ...FROZEN, check }} />);
      expect(screen.getByRole('status', { name: 'TDD check' }).textContent).toContain(tddCheckLabel(check));
      cleanup();
    }
  });

  it('separates a history failure from a fixable one', () => {
    render(<TddVerdict mode="on" verdict="fail" detail={{ ...FROZEN, class: 'history', check: 'red' }} />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    // A history failure cannot be fixed by more work on this branch, and the
    // block has to say so rather than offering a retry the operator will waste.
    expect(block.textContent).toContain('history');
  });

  it('shows a passing check as a chip and nothing else', () => {
    render(<TddVerdict mode="on" verdict="pass" detail={null} />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    expect(block.textContent).toContain('test-first');
    expect(block.querySelector('pre')).toBeNull();
  });

  it('says so when the project configures no suites', () => {
    render(<TddVerdict mode="on" verdict="not-applicable" detail={null} />);
    expect(screen.getByRole('status', { name: 'TDD check' }).textContent).toContain('no test suites');
  });

  it('renders nothing for a phase that did not opt in', () => {
    const { container } = render(<TddVerdict mode="off" verdict={null} detail={null} />);
    expect(container.textContent).toBe('');
  });

  it('renders a waiting state for an opted-in phase with no verdict yet', () => {
    render(<TddVerdict mode="on" verdict={null} detail={null} />);
    expect(screen.getByRole('status', { name: 'TDD check' }).textContent).toContain('not checked');
  });

  it('tolerates a detail with nothing in it', () => {
    render(<TddVerdict mode="on" verdict="fail" detail={{ class: '', check: '', files: [], commit: '', output: '', suite: '' }} />);
    expect(screen.getByRole('status', { name: 'TDD check' })).toBeTruthy();
  });
});
