// @vitest-environment jsdom
//
// A `type: spec` finding (proportional quality gates, phase 4 data, phase 9
// view) blames the phase DOC, not the code: it renders in its own tone with the
// label "doc problem", so the operator sees at a glance that a fix round cannot
// repair it. Every other type keeps its plain label.

import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ReviewBlock } from '../../api/types';
import { cleanup, render, screen } from '../../test/render';
import { ReviewFindings } from './ReviewFindings';

vi.mock('../../api/guard', () => ({ answerPhaseDecision: vi.fn() }));

afterEach(cleanup);

const ROUND: ReviewBlock = {
  round: '1',
  verdict: 'FAIL',
  complete: true,
  scopeLeft: [],
  checkedCallers: [],
  resolves: [],
  unparsable: false,
  source: 'daemon',
  writtenAt: '',
  findings: [
    {
      id: 'R1-1',
      type: 'spec',
      file: '',
      line: null,
      criterion: 'SC-2',
      testCaught: false,
      evidence: 'the criterion contradicts the Out of scope section',
      note: '',
      resolvedBy: null,
    },
    {
      id: 'R1-2',
      type: 'correctness',
      file: 'web/a.ts',
      line: 3,
      criterion: '',
      testCaught: false,
      evidence: 'off by one',
      note: '',
      resolvedBy: null,
    },
  ],
};

describe('ReviewFindings — spec findings', () => {
  it('labels a spec finding "doc problem" in its own tone', () => {
    render(<ReviewFindings blocks={[ROUND]} legacy={false} />);
    const [spec, code] = screen.getAllByTestId('finding-row');
    const label = (spec as HTMLElement).querySelector('[data-testid="finding-type"]') as HTMLElement;
    expect(label.textContent).toBe('doc problem');
    expect(label.dataset.tone).toBe('spec');
    const other = (code as HTMLElement).querySelector('[data-testid="finding-type"]') as HTMLElement;
    expect(other.textContent).toBe('correctness');
    expect(other.dataset.tone).not.toBe('spec');
  });
});
