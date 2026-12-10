// The Plans page asks only for the open plan's completion reports. The claims: a
// trimmed plan keeps the reports already in hand (no "no report" flash), a full
// plan always wins with its fresh reports, and nothing is invented for a plan
// never loaded with reports.

import { describe, expect, it } from 'vitest';
import type { Epic } from '../../api/types';
import { carryReports } from './carryReports';

function epic(taskId: number, reports: (string | null)[], reportsOmitted?: boolean): Epic {
  return {
    taskId,
    ...(reportsOmitted !== undefined ? { reportsOmitted } : {}),
    phases: reports.map((completionReport, i) => ({ id: taskId * 100 + i, completionReport })),
  } as unknown as Epic;
}

const reportsOf = (e: Epic | undefined): (string | null)[] => (e?.phases ?? []).map((p) => p.completionReport);

describe('carryReports', () => {
  it('returns the fresh list untouched when there is nothing before it', () => {
    const next = [epic(1, [null], true)];
    expect(carryReports(null, next)).toBe(next);
  });

  it('carries the reports of a plan viewed earlier into its trimmed row', () => {
    const prev = [epic(1, ['shipped A', null])];
    const [got] = carryReports(prev, [epic(1, [null, null], true)]);
    expect(reportsOf(got)).toEqual(['shipped A', null]);
    expect(got?.reportsOmitted).toBe(false);
  });

  it('prefers the fresh reports of a plan sent in full', () => {
    const prev = [epic(1, ['old'])];
    const [got] = carryReports(prev, [epic(1, ['new'])]);
    expect(reportsOf(got)).toEqual(['new']);
  });

  it('leaves a plan never loaded with reports marked omitted', () => {
    const prev = [epic(1, [null], true)];
    const [got] = carryReports(prev, [epic(1, [null], true)]);
    expect(got?.reportsOmitted).toBe(true);
    expect(reportsOf(got)).toEqual([null]);
  });

  it('gives a phase new since the last fetch no report rather than a neighbour’s', () => {
    const prev = [epic(1, ['A'])];
    const [got] = carryReports(prev, [epic(1, [null, null], true)]);
    expect(reportsOf(got)).toEqual(['A', null]);
  });
});
