import { describe, expect, it } from 'vitest';
import type { Session } from '../api/types';
import { i18n } from '../i18n';
import { phaseRunNames } from './phaseRunName';

const run = (id: number, title: string, startedAt: string, planGroup: Session['planGroup'] | null = {
  taskId: 9,
  title: 'Rate limiter',
  role: 'phase',
  phaseId: 3,
  phaseSeq: 13,
  phaseName: 'Move the plans',
}): Session => ({ id, title, startedAt, planGroup }) as unknown as Session;

const EXECUTOR = 'You are executing ONE phase of an approved plan';

describe('phaseRunNames', () => {
  it('names a run by its phase and step, never by its prompt', () => {
    const name = phaseRunNames([run(1, EXECUTOR, '2026-12-01T10:00:00Z')], i18n).get(1) ?? '';
    expect(name).toMatch(/^Phase 13 · /);
    expect(name).not.toContain('You are');
  });

  it('counts the earlier attempts, oldest first, and leaves the one that counts plain', () => {
    const names = phaseRunNames(
      [run(3, EXECUTOR, '2026-12-01T12:00:00Z'), run(1, EXECUTOR, '2026-12-01T10:00:00Z'), run(2, EXECUTOR, '2026-12-01T11:00:00Z')],
      i18n,
    );
    expect(names.get(1)).toMatch(/, attempt 1$/);
    expect(names.get(2)).toMatch(/, attempt 2$/);
    expect(names.get(3)).not.toContain('attempt');
  });

  it('does not count one plan’s attempts with another’s, and skips a session no plan ran', () => {
    const other = { taskId: 10, title: 'x', role: 'phase', phaseId: 4, phaseSeq: 13, phaseName: 'y' } as Session['planGroup'];
    const names = phaseRunNames(
      [run(1, EXECUTOR, '2026-12-01T10:00:00Z'), run(2, EXECUTOR, '2026-12-01T11:00:00Z', other), run(3, 'hello', '2026-12-01T12:00:00Z', null)],
      i18n,
    );
    expect(names.get(1)).not.toContain('attempt');
    expect(names.get(2)).not.toContain('attempt');
    expect(names.has(3)).toBe(false);
  });
});
