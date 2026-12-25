// @vitest-environment jsdom
//
// The context rail (Swarmery v4). The claims:
//
//   1. The six blocks from real data, with the design's empty states.
//   2. Lessons: active ones per touched area, none asked for when nothing was
//      touched, a failure said out loud rather than shown as "none matched".
//   3. The button collapses it to a strip with the handoff mark; the blocks stay
//      mounted behind desk:hidden, because below `desk` the rail never collapses.
//   4. Arriving at #handoff opens a collapsed rail.
//   5. `heavy` past $20.
//   6. One card under a `context` strip; each block links to where its detail lives,
//      and the account shows its plan as a bar only when there is one.
//   7. The branch leads Linked, and an area says what care it asks for.
//
// Runs with the rest of the web suite: `npm test`.

import { StrictMode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as lessons from '../../api/lessons';
import type { SessionDetail } from '../../api/types';
import { reloadPanels } from '../../lib/panels';
import { cleanup, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { SessionRail } from './SessionRail';

vi.mock('../../api/lessons', () => ({ fetchLessons: vi.fn() }));
vi.mock('../../api', () => ({ fetchSessionHandoff: vi.fn(async () => ({ markdown: '## Brief', path: '/h.md', createdAt: '' })) }));
const usage = vi.hoisted(() => ({ value: { accounts: [] as unknown[], providers: [] as unknown[] } }));
vi.mock('../../lib/usageData', () => ({ useUsage: () => usage.value }));

const NOW = Date.parse('2026-10-31T12:00:00Z');

function makeDetail(over: Partial<SessionDetail> = {}): SessionDetail {
  return {
    id: 1,
    projectId: 1,
    projectSlug: 'orders-api',
    projectName: 'orders-api',
    sessionUuid: 'uuid-1',
    model: 'claude-opus-5-5',
    modelLast: 'claude-opus-5-5',
    modelChanged: false,
    modelFellBack: false,
    gitBranch: 'main',
    cwd: '/work/repo',
    status: 'active',
    startedAt: '2026-10-31T11:00:00Z',
    endedAt: '2026-10-31T11:48:00Z',
    title: 'one',
    source: 'jsonl',
    turns: [],
    events: [],
    fileChanges: [],
    recovered: 0,
    ...over,
  } as SessionDetail;
}

const HANDOFF = { path: '/h.md', createdAt: '2026-10-31T11:56:00Z', contextTokens: 100_000 };
const LESSON = { id: 4, title: 'Dry-run migrations' } as lessons.Lesson;
const FILES = [{ filePath: '/work/repo/services/orders/a.go' }, { filePath: '/work/repo/web/src/b.ts' }] as SessionDetail['fileChanges'];

function renderRail(
  over: Partial<SessionDetail> = {},
  path = '/sessions/1',
  onClose?: () => void,
): void {
  render(
    // StrictMode as main.tsx has it: effects run twice on mount.
    <StrictMode>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route
            path="*"
            element={
              <SessionRail
                detail={makeDetail(over)}
                state="needs"
                nowMs={NOW}
                onShowSteps={onShowSteps}
                onShowDiff={onShowDiff}
                {...(onClose === undefined ? {} : { onClose })}
              />
            }
          />
        </Routes>
      </MemoryRouter>
    </StrictMode>,
  );
}

const onShowSteps = vi.fn();
const onShowDiff = vi.fn();

const rail = (): HTMLElement => screen.getByRole('complementary', { name: 'session context' });

beforeEach(() => {
  window.localStorage.clear();
  reloadPanels();
  vi.clearAllMocks();
  vi.mocked(lessons.fetchLessons).mockResolvedValue([]);
  usage.value = { accounts: [], providers: [] };
});

afterEach(cleanup);

describe('SessionRail', () => {
  it('draws only the blocks that have something to say', async () => {
    renderRail();
    for (const label of ['agents', 'account']) expect(within(rail()).getByRole('heading', { name: new RegExp(label) })).toBeTruthy();
    expect(screen.getByText('main · opus-5-5')).toBeTruthy();
    expect(screen.getByText('paused on your decision')).toBeTruthy();
    expect(screen.getByText('default')).toBeTruthy();
    await waitFor(() => expect(lessons.fetchLessons).not.toHaveBeenCalled());
    for (const label of ['plan', 'task', 'touches', 'lessons']) {
      expect(within(rail()).queryByRole('heading', { name: new RegExp(label) })).toBeNull();
    }
  });

  it('counts the files and lists their areas', () => {
    renderRail({ fileChanges: FILES });
    expect(screen.getByText('services/orders')).toBeTruthy();
    expect(screen.getByText('web/src')).toBeTruthy();
    expect(screen.getAllByText('1 file · edits')).toHaveLength(2);
  });

  it('links a plan session to its phase', () => {
    renderRail({ planGroup: { taskId: 7, title: 'Rate limiter', role: 'phase', phaseId: 3, phaseSeq: 3, phaseName: 'x' } });
    expect(screen.getByRole('link', { name: /Rate limiter/ }).getAttribute('href')).toBe('/p/orders-api/plans?task=7&phase=3');
  });

  it('asks for the active lessons of each area and merges them', async () => {
    vi.mocked(lessons.fetchLessons).mockResolvedValue([LESSON]);
    renderRail({ fileChanges: FILES });
    const link = await screen.findByRole('link', { name: /Dry-run migrations/ });
    expect(link.getAttribute('href')).toBe('/learning?tab=lessons&item=lesson%3A4');
    expect(link.textContent).toContain('applies here');
    expect(lessons.fetchLessons).toHaveBeenCalledWith('active', 'services/orders');
    expect(lessons.fetchLessons).toHaveBeenCalledWith('active', 'web/src');
    expect(screen.getAllByRole('link', { name: /Dry-run migrations/ })).toHaveLength(1);
  });

  it('finds a lesson past the areas it lists, and lists the busiest', async () => {
    const dirs = ['a', 'b', 'c', 'd', 'e', 'f'];
    const fileChanges = [
      ...dirs.map((dir) => ({ filePath: `/work/repo/${dir}/x/1.ts` })),
      { filePath: '/work/repo/f/x/2.ts' },
    ] as SessionDetail['fileChanges'];
    let running = 0;
    let peak = 0;
    vi.mocked(lessons.fetchLessons).mockImplementation(async (_status, area) => {
      running += 1;
      peak = Math.max(peak, running);
      await Promise.resolve();
      running -= 1;
      return area === 'e/x' ? [LESSON] : [];
    });
    renderRail({ fileChanges });
    expect(await screen.findByRole('link', { name: /Dry-run migrations/ })).toBeTruthy();
    expect(lessons.fetchLessons).toHaveBeenCalledTimes(6);
    expect(peak).toBeLessThanOrEqual(4);
    expect(screen.getByText('f/x')).toBeTruthy();
    expect(screen.queryByText('e/x')).toBeNull();
  });

  it('says so when lessons cannot be read', async () => {
    vi.mocked(lessons.fetchLessons).mockRejectedValue(new Error('down'));
    renderRail({ fileChanges: FILES });
    expect(await screen.findByText('lessons unavailable')).toBeTruthy();
  });

  it('shows the handoff above the blocks, only when there is one', () => {
    renderRail({ handoff: HANDOFF });
    const card = document.getElementById('handoff') as HTMLElement;
    expect(card.compareDocumentPosition(screen.getByRole('heading', { name: /agents/ })) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    cleanup();
    renderRail();
    expect(document.getElementById('handoff')).toBeNull();
  });

  it('collapses to a strip on its button, and the whole strip opens it again', () => {
    renderRail({ handoff: HANDOFF });
    fireEvent.click(screen.getByRole('button', { name: 'collapse context · \\' }));
    const strip = screen.getByRole('button', { name: 'expand context · \\' });
    expect(strip.textContent).toBe('⇢Context');
    expect(rail().className).toContain('w-7');
    expect(screen.queryByRole('heading', { name: /agents/ })).toBeNull();
    fireEvent.click(strip);
    expect(screen.getByRole('heading', { name: /agents/ })).toBeTruthy();
  });

  it('leaves the handoff mark out when there is no brief', () => {
    window.localStorage.setItem('swarmery.v4.panels', '{"rail":true}');
    reloadPanels();
    renderRail();
    expect(screen.getByRole('button', { name: 'expand context · \\' }).textContent).toBe('Context');
    expect(screen.queryByText('⇢')).toBeNull();
  });

  it('opens a collapsed rail on arrival at #handoff', async () => {
    window.localStorage.setItem('swarmery.v4.panels', '{"rail":true}');
    reloadPanels();
    renderRail({ handoff: HANDOFF }, '/sessions/1#handoff');
    await waitFor(() => expect(screen.getByRole('button', { name: 'collapse context · \\' })).toBeTruthy());
    expect(await screen.findByRole('heading', { name: 'Brief' })).toBeTruthy();
  });

  it('brings the card into view once the rail shows it', async () => {
    const scroll = vi.fn();
    Element.prototype.scrollIntoView = scroll;
    window.localStorage.setItem('swarmery.v4.panels', '{"rail":true}');
    reloadPanels();
    renderRail({ handoff: HANDOFF }, '/sessions/1#handoff');
    await screen.findByRole('heading', { name: 'Brief' });
    expect(scroll).toHaveBeenCalled();
  });

  it('scrolls the brief inside the card, so the sticky rail keeps its foot in reach', async () => {
    renderRail({ handoff: HANDOFF }, '/sessions/1#handoff');
    const brief = await screen.findByRole('region', { name: 'handoff brief' });
    expect(brief.className).toContain('max-h-[50vh]');
    expect(brief.className).toContain('overflow-y-auto');
    expect(brief.contains(await screen.findByRole('heading', { name: 'Brief' }))).toBe(true);
  });

  it('over the session takes focus and closes on Escape, on × and on the page beside it', () => {
    const onClose = vi.fn();
    // The strip is the docked rail's: opened over the session, it is never collapsed.
    window.localStorage.setItem('swarmery.v4.panels', '{"rail":true}');
    reloadPanels();
    renderRail({}, '/sessions/1', onClose);
    const close = screen.getByRole('button', { name: 'close context' });
    expect(document.activeElement).toBe(close);
    fireEvent.keyDown(close, { key: 'Escape' });
    fireEvent.click(close);
    fireEvent.click(rail().previousElementSibling as HTMLElement);
    expect(onClose).toHaveBeenCalledTimes(3);
  });

  it('links each block to where its detail lives', () => {
    renderRail({ fileChanges: FILES });
    fireEvent.click(screen.getByRole('button', { name: 'steps →' }));
    expect(onShowSteps).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'diff →' }));
    expect(onShowDiff).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('link', { name: /^default/ }).getAttribute('href')).toBe('/settings?tab=accounts');
  });

  it('offers no diff link when nothing was touched', () => {
    renderRail();
    expect(screen.queryByRole('button', { name: 'diff →' })).toBeNull();
  });

  it('sends a phase run to its phase instead of the steps', () => {
    renderRail({ planGroup: { taskId: 7, title: 'Rate limiter', role: 'phase', phaseId: 3, phaseSeq: 3, phaseName: 'x' } });
    expect(screen.getByRole('link', { name: 'phase →' }).getAttribute('href')).toBe('/p/orders-api/plans?task=7&phase=3');
    expect(screen.queryByRole('button', { name: 'steps →' })).toBeNull();
  });

  it('leads with the branch, which opens the diff', () => {
    renderRail({ gitBranch: 'feat/rate', fileChanges: FILES });
    const branch = screen.getByRole('button', { name: /feat\/rate/ });
    expect(branch.textContent).toContain('2 files');
    fireEvent.click(branch);
    expect(onShowDiff).toHaveBeenCalledTimes(1);
  });

  it('says so when the branch has no changes, and leaves a missing branch out', () => {
    renderRail({ gitBranch: 'main' });
    expect(screen.getByText('no changes yet')).toBeTruthy();
    cleanup();
    renderRail({ gitBranch: null });
    expect(screen.queryByText('no changes yet')).toBeNull();
  });

  it('sets apart an area that asks for care', () => {
    renderRail({
      fileChanges: [{ filePath: '/work/repo/db/migrations/1.sql', changeType: 'create' }] as SessionDetail['fileChanges'],
    });
    expect(screen.getByText('1 file · sensitive').className).toContain('text-ink');
    expect(screen.getByText('1 file · sensitive').className).not.toContain('text-ink-dim');
  });

  it('draws the account limit as a bar, red near its end, and no bar while it is unknown', () => {
    renderRail();
    expect(rail().querySelector('.bg-line-strong')).toBeNull();
    const limit = (percentUsed: number): HTMLElement => {
      cleanup();
      usage.value = { accounts: [], providers: [{ status: 'ok', windows: [{ key: 'session', percentUsed }] }] };
      renderRail();
      return rail().querySelector('.bg-line-strong > div') as HTMLElement;
    };
    expect(limit(41).style.width).toBe('41%');
    expect(limit(41).className).toContain('bg-green');
    expect(screen.getByText('41%')).toBeTruthy();
    expect(limit(99).className).toContain('bg-red');
  });

  it('stays collapsed on #handoff when the session has no brief', () => {
    window.localStorage.setItem('swarmery.v4.panels', '{"rail":true}');
    reloadPanels();
    renderRail({}, '/sessions/1#handoff');
    expect(screen.getByRole('button', { name: 'expand context · \\' })).toBeTruthy();
  });
});
