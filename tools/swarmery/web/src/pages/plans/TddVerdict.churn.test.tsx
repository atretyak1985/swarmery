// @vitest-environment jsdom
//
// Pre-existing test churn (quality-gates phase 13): the TDD check lists every
// edited hunk of a test that existed before the run. The block shows that list
// collapsed under "Old tests changed (n)", on a pass as on a failure; a deleted
// or weakened old test is a failure of its own check, `churn`.

import { cleanup, render, screen } from '../../test/render';
import { afterEach, describe, expect, it } from 'vitest';
import type { TddDetail } from '../../api/types';
import { TddVerdict, tddCheckLabel } from './TddVerdict';

afterEach(cleanup);

const PASS_WITH_CHURN: TddDetail = {
  class: '',
  check: '',
  files: [],
  commit: '',
  output: '',
  suite: '',
  reason: '',
  churn: [
    { file: 'web/src/old.test.ts', line: 5, kind: 'changed', old: 'expect(add(2, 2)).toBe(4)', new: 'expect(add(2, 2)).toBe(5)' },
    { file: 'internal/app/old_test.go', line: 12, kind: 'changed', old: 'want := 3', new: 'want := 4' },
  ],
};

describe('TddVerdict, old tests changed', () => {
  it('lists the churn collapsed, with its count, on a pass', () => {
    render(<TddVerdict mode="on" verdict="pass" detail={PASS_WITH_CHURN} />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    const details = block.querySelector('details');
    expect(details).not.toBeNull();
    // Collapsed by default: the list is a reviewer's read, not the headline.
    expect(details?.open).toBe(false);
    expect(details?.querySelector('summary')?.textContent).toContain('Old tests changed (2)');
    expect(details?.textContent).toContain('web/src/old.test.ts:5');
    expect(details?.textContent).toContain('toBe(4)');
    expect(details?.textContent).toContain('toBe(5)');
    expect(details?.textContent).toContain('internal/app/old_test.go:12');
  });

  it('shows no list when nothing old changed', () => {
    render(<TddVerdict mode="on" verdict="pass" detail={{ ...PASS_WITH_CHURN, churn: [] }} />);
    expect(screen.getByRole('status', { name: 'TDD check' }).querySelector('details')).toBeNull();
  });

  it('names a churn failure and still lists the entries', () => {
    const fail: TddDetail = {
      ...PASS_WITH_CHURN,
      class: 'fixable',
      check: 'churn',
      files: ['internal/app/old_test.go'],
      churn: [{ file: 'internal/app/old_test.go', line: 5, kind: 'deleted', old: 'func TestOld(t *testing.T) {', new: '' }],
    };
    render(<TddVerdict mode="on" verdict="fail" detail={fail} />);
    const block = screen.getByRole('status', { name: 'TDD check' });
    expect(block.textContent).toContain(tddCheckLabel('churn'));
    expect(tddCheckLabel('churn')).not.toBe(tddCheckLabel(''));
    expect(block.querySelector('details summary')?.textContent).toContain('Old tests changed (1)');
    expect(block.textContent).toContain('TestOld');
  });
});
