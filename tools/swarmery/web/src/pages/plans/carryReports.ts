import type { Epic } from '../../api/types';

/**
 * Merge a fresh epic list over the previous one, keeping completion reports the
 * daemon left out this time.
 *
 * The Plans page asks `/api/epics` for the open plan's reports only (they are
 * most of the payload). A plan the operator viewed earlier then comes back
 * `reportsOmitted`, and so does a plan just opened whose own fetch has not
 * landed yet. Carrying the reports already in hand, phase by phase, keeps both
 * from flashing "no report written" — the next fetch for the open plan replaces
 * them with fresh ones.
 *
 * A carried epic keeps `reportsOmitted: true` only when nothing was carried.
 */
export function carryReports(prev: readonly Epic[] | null, next: Epic[]): Epic[] {
  if (prev === null || prev.length === 0) return next;
  const before = new Map(prev.map((e) => [e.taskId, e]));
  return next.map((e) => {
    if (e.reportsOmitted !== true) return e;
    const old = before.get(e.taskId);
    if (old === undefined || old.reportsOmitted === true) return e;
    const reports = new Map(old.phases.map((p) => [p.id, p.completionReport]));
    return {
      ...e,
      reportsOmitted: false,
      phases: e.phases.map((p) => ({ ...p, completionReport: reports.get(p.id) ?? null })),
    };
  });
}
