// @vitest-environment jsdom
//
// The TDD block's quality-gates additions (proportional quality gates, phase 9):
//
//   - the `hollow` check is named in the operator's words, with its sub-rule
//     (read from the reason's `hollow/<rule>:` prefix), the file:line and the
//     pattern it matched;
//   - the verdict's remedy (`detail.fix`) is a "what to do" line placed BEFORE
//     the reason;
//   - an `error` verdict no longer says "run the phase again": the way on is the
//     open test-first decision in Needs you (its rerun-check answer).

import { afterEach, describe, expect, it } from 'vitest';
import type { TddDetail } from '../../api/types';
import { cleanup, render, screen, within } from '../../test/render';
import { TddVerdict, tddCheckLabel } from './TddVerdict';

afterEach(cleanup);

const HOLLOW: TddDetail = {
  class: 'history',
  check: 'hollow',
  files: ['web/src/widget.test.tsx'],
  commit: 'abc1234def',
  output: '',
  suite: 'web',
  reason: 'hollow/no-assert: web/src/widget.test.tsx adds tests in the run\'s first commit but no line matches an assertion pattern',
  fix: 'Relaunch and write tests that assert on the behaviour before the code exists.',
  line: 12,
  pattern: 'expect\\(',
};

describe('TddVerdict — hollow', () => {
  it('labels the hollow check in plain words', () => {
    expect(tddCheckLabel('hollow')).toBe('the tests can pass without proving anything');
  });

  it('renders the sub-rule, the file:line and the pattern', () => {
    render(<TddVerdict mode="on" verdict="fail" detail={HOLLOW} />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    expect(block.textContent).toContain('the tests can pass without proving anything');
    expect(within(block).getByTestId('tdd-hollow-rule').textContent).toContain('no-assert');
    expect(block.textContent).toContain('web/src/widget.test.tsx:12');
    expect(block.textContent).toContain('expect\\(');
  });

  it.each(['skip', 'runner-config', 'count'])('reads the %s sub-rule from the reason', (rule) => {
    render(<TddVerdict mode="on" verdict="fail" detail={{ ...HOLLOW, class: 'fixable', reason: `hollow/${rule}: something` }} />);
    expect(screen.getByTestId('tdd-hollow-rule').textContent).toContain(rule);
  });
});

describe('TddVerdict — what to do', () => {
  it('places the fix line before the reason', () => {
    render(<TddVerdict mode="on" verdict="fail" detail={HOLLOW} />);
    const fix = screen.getByTestId('tdd-fix');
    expect(fix.textContent).toContain(HOLLOW.fix as string);
    const reason = screen.getByTestId('tdd-reason');
    expect(fix.compareDocumentPosition(reason) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('renders no fix line when the verdict carries none', () => {
    render(<TddVerdict mode="on" verdict="fail" detail={{ ...HOLLOW, fix: '' }} />);
    expect(screen.queryByTestId('tdd-fix')).toBeNull();
  });
});

describe('TddVerdict — error', () => {
  const ERR: TddDetail = {
    class: 'blocked',
    check: '',
    files: [],
    commit: '',
    output: '',
    suite: '',
    reason: 'the suite command was not found',
    fix: 'Fix the suite command in .claude/project.json, then re-run the check.',
  };

  it('no longer says "run the phase again" and links to the open decision in Needs you', () => {
    render(<TddVerdict mode="on" verdict="error" detail={ERR} needsYouHref="/p/shop/needs-you" />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    expect(block.textContent).not.toContain('run the phase again');
    const link = within(block).getByRole('link', { name: /Needs you/ });
    expect(link.getAttribute('href')).toBe('/p/shop/needs-you');
    // The remedy is shown for an error too, before its reason.
    const fix = within(block).getByTestId('tdd-fix');
    expect(fix.compareDocumentPosition(within(block).getByTestId('tdd-reason')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});
