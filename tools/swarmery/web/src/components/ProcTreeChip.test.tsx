// @vitest-environment jsdom
//
// The process-tree chip (test-worker-budget phase 11): `12 procs · 3 workers ·
// 4.1 GB` for a running session's tree, amber with a ⚠ glyph and an "over
// budget" accessible name past a budget, nothing without a sample — and the
// chip's placement in the Sessions list row. Ukrainian strings too.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import type { Session, SessionProcTree } from '../api/types';
import { activate } from '../i18n';
import { act, cleanup, render, screen } from '../test/render';
import { fmtTreeBytes, ProcTreeChip, procTreeOverBudget } from './ProcTreeChip';
import { SessionRow } from './SessionRow';

afterEach(async () => {
  cleanup();
  await act(() => activate('en'));
});

const GIB = 1024 ** 3;
const MIB = 1024 ** 2;

function tree(over: Partial<SessionProcTree> = {}): SessionProcTree {
  return {
    procs: 12,
    workers: 3,
    rssBytes: 4.1 * GIB,
    sampledAt: new Date(Date.now() - 5_000).toISOString(),
    workerBudget: 4,
    memBudgetBytes: 8 * GIB,
    enforced: true,
    ...over,
  };
}

const chip = (): HTMLElement | null => screen.queryByTestId('proc-tree-chip');

describe('fmtTreeBytes', () => {
  it.each([
    [300 * MIB, '300 MB'],
    [1023 * MIB, '1,023 MB'],
    [GIB, '1.0 GB'],
    [4.1 * GIB, '4.1 GB'],
    [12.46 * GIB, '12.5 GB'],
  ])('%d bytes → %s', (bytes, text) => {
    expect(fmtTreeBytes(bytes)).toBe(text);
  });
});

describe('procTreeOverBudget', () => {
  it.each<[Partial<SessionProcTree>, boolean]>([
    [{}, false],
    [{ workers: 5 }, true],
    [{ workers: 4 }, false],
    [{ rssBytes: 6.5 * GIB }, true],
    [{ rssBytes: 6.4 * GIB }, false],
    [{ workers: 50, rssBytes: 50 * GIB, workerBudget: 0, memBudgetBytes: 0 }, false],
  ])('%o → %s', (patch, over) => {
    expect(procTreeOverBudget(tree(patch))).toBe(over);
  });
});

describe('ProcTreeChip', () => {
  it('counts processes, workers and memory', () => {
    render(<ProcTreeChip tree={tree()} />);
    expect(chip()?.textContent).toBe('12 procs · 3 workers · 4.1 GB');
    expect(chip()?.getAttribute('data-over')).toBe('false');
    expect(chip()?.className).not.toContain('text-amber');
  });

  it('uses singular forms and MB under a gigabyte', () => {
    render(<ProcTreeChip tree={tree({ procs: 1, workers: 1, rssBytes: 412 * MIB })} />);
    expect(chip()?.textContent).toBe('1 proc · 1 worker · 412 MB');
  });

  it('says the whole sentence in its accessible name, budgets in the tooltip', () => {
    render(<ProcTreeChip tree={tree()} />);
    const el = screen.getByRole('img');
    const label = el.getAttribute('aria-label') ?? '';
    expect(label).toMatch(/^12 processes, 3 of them test workers, 4\.1 GB of memory — /);
    expect(label).not.toContain('over budget');
    const tip = el.getAttribute('data-tip') ?? '';
    expect(tip).toContain('budget: test workers 4, memory 8.0 GB (enforced)');
    expect(tip).toContain('sampled 5 s ago');
  });

  it('turns amber with a ⚠ glyph and an over-budget name past the worker budget', () => {
    render(<ProcTreeChip tree={tree({ workers: 9 })} />);
    const el = chip();
    expect(el?.getAttribute('data-over')).toBe('true');
    expect(el?.className).toContain('text-amber');
    expect(el?.textContent).toBe('⚠12 procs · 9 workers · 4.1 GB');
    expect(el?.querySelector('[aria-hidden="true"]')?.textContent).toBe('⚠');
    expect(el?.getAttribute('aria-label')).toMatch(/^over budget: 12 processes, 9 of them test workers/);
  });

  it('turns amber past 80% of the memory budget', () => {
    render(<ProcTreeChip tree={tree({ rssBytes: 7 * GIB })} />);
    expect(chip()?.getAttribute('data-over')).toBe('true');
    expect(chip()?.textContent?.startsWith('⚠')).toBe(true);
  });

  it('names a stats-only session and a rule that is off', () => {
    render(<ProcTreeChip tree={tree({ enforced: false, memBudgetBytes: 0 })} />);
    expect(chip()?.getAttribute('data-tip')).toContain('budget: test workers 4, memory off (stats only, not enforced)');
  });

  it('is focusable only when the host asks', () => {
    render(<ProcTreeChip tree={tree()} />);
    expect(chip()?.hasAttribute('tabindex')).toBe(false);
    cleanup();
    render(<ProcTreeChip tree={tree()} focusable />);
    expect(chip()?.tabIndex).toBe(0);
  });

  it('renders nothing without a sample', () => {
    render(<ProcTreeChip tree={undefined} />);
    expect(chip()).toBeNull();
    cleanup();
    render(<ProcTreeChip tree={null} />);
    expect(chip()).toBeNull();
  });

  it('speaks Ukrainian', async () => {
    await act(() => activate('uk'));
    render(<ProcTreeChip tree={tree({ workers: 9 })} />);
    expect(chip()?.textContent).toBe('⚠12 процесів · 9 воркерів · 4,1 ГБ');
    expect(chip()?.getAttribute('aria-label')).toMatch(/^понад бюджет: 12 процесів, із них 9 тестових воркерів/);
  });
});

describe('SessionRow process-tree chip', () => {
  const session = (over: Partial<Session>): Session =>
    ({
      id: 3,
      projectId: 1,
      projectSlug: 'demo',
      projectName: 'demo',
      sessionUuid: 'uuid-3',
      model: 'claude-opus-5-5',
      gitBranch: 'main',
      cwd: '/work/demo',
      status: 'active',
      startedAt: new Date(Date.now() - 60_000).toISOString(),
      endedAt: null,
      title: 'running tests',
      source: 'jsonl',
      ...over,
    }) as Session;

  it('shows the chip on a running session with a sample', () => {
    render(
      <MemoryRouter>
        <SessionRow session={session({ procTree: tree() })} />
      </MemoryRouter>,
    );
    expect(chip()?.textContent).toBe('12 procs · 3 workers · 4.1 GB');
  });

  it('shows no chip without a sample', () => {
    render(
      <MemoryRouter>
        <SessionRow session={session({})} />
      </MemoryRouter>,
    );
    expect(chip()).toBeNull();
  });
});
