// @vitest-environment jsdom
//
// Round-2 review finding R1-2: the check can fail to RUN — an unreadable
// history, a temp root it cannot write, no git boundary — and that is neither a
// pass nor a verdict about the phase's commits. It now arrives as `error`, it
// holds the phase like a failure, and the block must say what stopped it instead
// of claiming "the test-first check did not pass", which would send the operator
// to read a diff that is fine.

import { cleanup, render, screen } from '../../test/render';
import { afterEach, describe, expect, it } from 'vitest';
import type { TddDetail } from '../../api/types';
import { TddVerdict } from './TddVerdict';

afterEach(cleanup);

const BLOCKED: TddDetail = {
  class: 'blocked',
  check: '',
  files: [],
  commit: '',
  output: '',
  suite: '',
  reason: 'a temporary worktree could not be created: mkdir /var/folders/x/root.txt: not a directory',
};

describe('TddVerdict, error verdict', () => {
  it('says the check could not run, and why', () => {
    render(<TddVerdict mode="on" verdict="error" detail={BLOCKED} />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    expect(block.textContent).toContain('could not run');
    expect(block.textContent).toContain('a temporary worktree could not be created');
  });

  it('does not claim the tests failed', () => {
    render(<TddVerdict mode="on" verdict="error" detail={BLOCKED} />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    // The four check labels are about the phase's own history; an error is not
    // one of them, and borrowing their words would misdirect the operator.
    expect(block.textContent).not.toContain('did not pass');
    expect(block.textContent).not.toContain('first commit');
  });

  it('says the phase is held until the check can run', () => {
    render(<TddVerdict mode="on" verdict="error" detail={BLOCKED} />);
    expect(screen.getByRole('status', { name: 'TDD check' }).textContent).toContain('held');
  });

  it('tolerates an error with no detail at all', () => {
    render(<TddVerdict mode="on" verdict="error" detail={null} />);
    expect(screen.getByRole('status', { name: 'TDD check' }).textContent).toContain('could not run');
  });

  it('never mislabels a blocked class as fixable', () => {
    render(<TddVerdict mode="on" verdict="error" detail={BLOCKED} />);
    expect(screen.getByRole('status', { name: 'TDD check' }).textContent).not.toContain('the next run on this branch');
  });
});
