// @vitest-environment jsdom
//
// PhaseRunsTab: the window the inputs start from and refetch on, every row with
// its estimate suffix and cost, the highlighted reopen rows, the fallback line,
// and the error path.

import { cleanup, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../../api/phasereport';
import type { PhaseRunsReport } from '../../api/phasereport';
import { PhaseRunsTab, isDisagreementRow, isReopenRow, rowClass, rowLabel } from './PhaseRunsTab';

vi.mock('../../api/phasereport', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/phasereport')>();
  return { ...actual, fetchPhaseRunsReport: vi.fn() };
});

const REPORT: PhaseRunsReport = {
  from: '2026-09-01T00:00:00Z',
  to: '2026-09-30T23:59:59Z',
  rows: [
    { key: 'runs', label: 'phase runs', n: 91, estimated: false },
    { key: 'noop_push_pr', label: 'noop · waiting on push/PR', n: 16, estimated: true },
    { key: 'noop_cost', label: 'noop cost', n: 48, costUsd: 34.853, estimated: false },
    { key: 'reopens', label: 'reopened phases', n: 2, estimated: false },
    { key: 'reopens_operator', label: 'reopened · caught by operator', n: 2, estimated: false },
  ],
  fallbackRows: { n: 3, byOutcome: { noop: 1, completed: 2 } },
  notes: ['phase_reviews is absent: review runs read 0'],
};

afterEach(cleanup);
beforeEach(() => {
  vi.mocked(api.fetchPhaseRunsReport).mockReset();
});

describe('PhaseRunsTab', () => {
  it('fetches Health’s window and renders every row', async () => {
    vi.mocked(api.fetchPhaseRunsReport).mockResolvedValue(REPORT);
    render(<PhaseRunsTab from="2026-09-01" to="2026-09-30" />);
    expect(api.fetchPhaseRunsReport).toHaveBeenCalledWith('2026-09-01', '2026-09-30');

    const table = await screen.findByRole('table');
    const row = (label: string): HTMLElement => {
      const tr = within(table).getByRole('rowheader', { name: label }).closest('tr');
      if (tr === null) throw new Error(`no row ${label}`);
      return tr;
    };
    expect(within(row('phase runs')).getByText('91')).toBeTruthy();
    expect(within(row('noop · waiting on push/PR (est.)')).getByText('16')).toBeTruthy();
    expect(within(row('noop cost')).getByText('$34.85')).toBeTruthy();
    // The reopen rows are highlighted; the others are not.
    expect(row('reopened phases').className).toContain('bg-amber');
    expect(row('reopened · caught by operator').className).toContain('bg-amber');
    expect(row('phase runs').className).not.toContain('bg-amber');

    expect(screen.getByText(/3 more run\(s\) ended in the window with no actuals row \(completed 2, noop 1\)/)).toBeTruthy();
    expect(screen.getByText('phase_reviews is absent: review runs read 0')).toBeTruthy();
  });

  it('refetches when a date input changes', async () => {
    vi.mocked(api.fetchPhaseRunsReport).mockResolvedValue(REPORT);
    render(<PhaseRunsTab from="2026-09-01" to="2026-09-30" />);
    await screen.findByRole('table');
    fireEvent.change(screen.getByLabelText('from'), { target: { value: '2026-09-15' } });
    await waitFor(() => {
      expect(api.fetchPhaseRunsReport).toHaveBeenLastCalledWith('2026-09-15', '2026-09-30');
    });
    fireEvent.change(screen.getByLabelText('to'), { target: { value: '2026-09-20' } });
    await waitFor(() => {
      expect(api.fetchPhaseRunsReport).toHaveBeenLastCalledWith('2026-09-15', '2026-09-20');
    });
  });

  it('shows the server’s error', async () => {
    vi.mocked(api.fetchPhaseRunsReport).mockRejectedValue(new Error('phasereport: bad window: to is before from'));
    render(<PhaseRunsTab from="2026-09-30" to="2026-09-01" />);
    expect((await screen.findByRole('alert')).textContent).toBe('phasereport: bad window: to is before from');
    expect(screen.queryByRole('table')).toBeNull();
  });

  it('highlights the disagreement rows when they count something', async () => {
    vi.mocked(api.fetchPhaseRunsReport).mockResolvedValue({
      ...REPORT,
      rows: [
        { key: 'gates_paired', label: 'review + verifier on the same tree', n: 4, estimated: false },
        { key: 'gates_agree_pass', label: 'same tree · both pass', n: 2, estimated: false },
        { key: 'gates_review_pass_verify_fail', label: 'same tree · review pass, verifier fail', n: 1, estimated: false },
        { key: 'gates_review_fail_verify_pass', label: 'same tree · review fail, verifier pass', n: 0, estimated: false },
        {
          key: 'reopens_after_both_pass',
          label: 'reopened · after review and verifier both passed',
          n: 1,
          estimated: false,
        },
      ],
    });
    render(<PhaseRunsTab from="2026-09-01" to="2026-09-30" />);
    const table = await screen.findByRole('table');
    const row = (label: string): HTMLElement => {
      const tr = within(table).getByRole('rowheader', { name: label }).closest('tr');
      if (tr === null) throw new Error(`no row ${label}`);
      return tr;
    };
    expect(row('same tree · review pass, verifier fail').className).toContain('bg-amber/10 text-amber');
    expect(row('reopened · after review and verifier both passed').className).toContain('bg-amber/10 text-amber');
    // n = 0: still marked, but quiet.
    const quiet = row('same tree · review fail, verifier pass').className;
    expect(quiet).toContain('bg-amber/5');
    expect(quiet).not.toContain('text-amber');
    // Agreement rows are not highlighted.
    expect(row('same tree · both pass').className).not.toContain('bg-amber');
    expect(row('review + verifier on the same tree').className).not.toContain('bg-amber');
  });

  it('disagreement rows and their classes', () => {
    const r = (key: string, n: number) => ({ key, label: '', n, estimated: false });
    expect(isDisagreementRow(r('gates_review_pass_verify_fail', 0))).toBe(true);
    expect(isDisagreementRow(r('gates_review_fail_verify_pass', 0))).toBe(true);
    expect(isDisagreementRow(r('reopens_after_both_pass', 0))).toBe(true);
    expect(isDisagreementRow(r('gates_agree_pass', 3))).toBe(false);
    expect(isDisagreementRow(r('gates_paired', 3))).toBe(false);
    expect(isDisagreementRow(r('review_first_fail', 3))).toBe(false);
    expect(rowClass(r('gates_review_pass_verify_fail', 2))).toBe('bg-amber/10 text-amber');
    expect(rowClass(r('gates_review_pass_verify_fail', 0))).toBe('bg-amber/5 text-ink-2');
    expect(rowClass(r('gates_agree_fail', 2))).toBe('text-ink-2');
  });

  it('labels and reopen rows', () => {
    expect(rowLabel({ key: 'x', label: 'a', n: 1, estimated: true })).toBe('a (est.)');
    expect(rowLabel({ key: 'x', label: 'a', n: 1, estimated: false })).toBe('a');
    expect(isReopenRow({ key: 'reopens_none', label: '', n: 0, estimated: false })).toBe(true);
    expect(isReopenRow({ key: 'reopened', label: '', n: 0, estimated: false })).toBe(false);
  });
});
