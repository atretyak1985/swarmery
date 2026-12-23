// @vitest-environment jsdom
//
// The one sidebar (Canvas v3 phase 1). The claims:
//
//   1. It renders the ten places in both scopes — no Inbox row (SC-7) — and
//      numeric badges only on Needs you and Sessions.
//   2. Under All projects the project-only places (Plans, Knowledge) are still
//      there, dimmed, and link through the last-visited project — or to the
//      project list when none was ever opened.
//   3. Sessions shows a live dot while a session is live and nothing needs you.
//   4. ⌘K / Ctrl+K opens the command palette (the sidebar owns the listener).
//   5. 1–5 go to the main places (2 is Needs you), t flips the theme, and neither
//      fires in a field.
//   6. useSidebarSignals feeds Needs you = the queue's undismissed count, Sessions
//      = the distinct sessions held up in that queue; it no longer loads what can
//      wait (that is Needs you's lower section, SC-7).
//   7. The button and `[` collapse the rail to 56px of icon buttons: the Needs you badge
//      stays, every row keeps a name, and what has no room goes. `]` and `\` reach
//      the other two panels from here, and the active place's badge is published
//      for the collapsed list.
//
// Runs with the rest of the web suite: `npm test` (vitest, also a swarmery-ci
// step). On its own: `npx vitest run src/components/Sidebar.test.tsx`.
// web/tsconfig.json EXCLUDES *.test.tsx, and vitest transpiles without type
// checking, so NOTHING type-checks this file — treat its types as documentation.

import { act, cleanup, fireEvent, render, screen, within } from '../test/render';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Sidebar, sessionsNeedingYou, useSidebarSignals } from './Sidebar';
import { fetchApprovals, fetchSessions, fetchStatsOverview } from '../api';
import type { NeedsYouItem } from '../api/types';
import { reloadPanels, setListBadge, useListBadge, usePanels } from '../lib/panels';
import { ThemeProvider } from '../lib/theme';

vi.mock('../api', () => ({
  fetchApprovals: vi.fn(async () => [{ id: 1 }, { id: 2 }]),
  fetchRecommendations: vi.fn(async () => ({ recommendations: [] })),
  fetchProjectRecommendations: vi.fn(async () => ({ recommendations: [] })),
  fetchStatsOverview: vi.fn(async () => ({ active: 1, waiting_approval: 0 })),
  fetchSessions: vi.fn(async () => ({ sessions: [{ id: 1 }], nextCursor: null })),
}));

vi.mock('../lib/ws', () => ({ useLiveUpdates: () => undefined }));

// The Needs you badge is the queue's own count; NeedsYou.test.tsx covers the queue.
vi.mock('../lib/useNeedsYou', () => ({
  useNeedsYou: () => ({
    items: [
      { kind: 'approval', sessionId: 7 },
      { kind: 'question', sessionId: 7 },
      { kind: 'phase', sessionId: 0 },
    ],
    count: 3,
    loading: false,
    error: null,
    reload: () => undefined,
    dismiss: () => undefined,
  }),
}));

// The palette is its own feature; here it only has to appear.
vi.mock('./CommandPalette', () => ({
  CommandPalette: () => <div role="dialog" aria-label="command palette" />,
}));

// The footer has its own suite and its own pollers.
vi.mock('./HealthFooter', () => ({ HealthFooter: () => null }));

function Where(): JSX.Element {
  return <output aria-label="where">{useLocation().pathname}</output>;
}

function renderSidebar(
  props: {
    slug: string | null;
    needsYouCount?: number;
    sessionsNeedCount?: number;
    liveSessions?: boolean;
  },
  path = '/',
): void {
  render(
    <MemoryRouter initialEntries={[path]}>
      <ThemeProvider>
        <Sidebar
          slug={props.slug}
          needsYouCount={props.needsYouCount ?? 0}
          sessionsNeedCount={props.sessionsNeedCount ?? 0}
          liveSessions={props.liveSessions ?? false}
        />
        <Where />
      </ThemeProvider>
    </MemoryRouter>,
  );
}

function rail(): HTMLElement {
  return screen.getByRole('navigation', { name: 'primary' });
}

function row(name: string): HTMLElement {
  return within(rail()).getByRole('link', { name: new RegExp(`^${name}`) });
}

beforeEach(() => {
  window.localStorage.clear();
  reloadPanels();
  setListBadge(null);
  vi.clearAllMocks();
});

afterEach(cleanup);

describe('Sidebar', () => {
  it('renders the nine rows in both scopes, with no Inbox and no Dashboard row [SC-7]', () => {
    const labels = ['Needs you', 'Sessions', 'Plans', 'Health', 'Learning', 'Knowledge', 'Docs', 'System', 'Settings'];
    renderSidebar({ slug: null });
    for (const label of labels) expect(row(label)).toBeTruthy();
    expect(within(rail()).getAllByRole('link', { name: /^(Needs you|Sessions|Plans|Health|Learning|Knowledge|Docs|System|Settings)/ })).toHaveLength(9);
    expect(within(rail()).queryByRole('link', { name: /^Inbox/ })).toBeNull();
    expect(within(rail()).queryByRole('link', { name: /^Dashboard/ })).toBeNull();
    cleanup();
    renderSidebar({ slug: 'shop' }, '/p/shop');
    for (const label of labels) expect(row(label)).toBeTruthy();
    expect(within(rail()).queryByRole('link', { name: /^Inbox/ })).toBeNull();
    expect(row('Plans').getAttribute('href')).toBe('/p/shop/plans');
    expect(row('Docs').getAttribute('href')).toBe('/docs');
    expect(row('Needs you').getAttribute('href')).toBe('/p/shop/needs-you');
  });

  it('shows no numeric badge while nothing needs you', () => {
    renderSidebar({ slug: null, liveSessions: true });
    const numeric = within(rail())
      .getAllByRole('link')
      .filter((a) => /\d/.test(a.textContent ?? ''));
    expect(numeric).toHaveLength(0);
  });

  it('shows the Needs you count badge alone, and hides it at zero', () => {
    renderSidebar({ slug: null, needsYouCount: 4 });
    const numeric = within(rail())
      .getAllByRole('link')
      .filter((a) => /\d/.test(a.textContent ?? ''));
    expect(numeric.map((a) => a.textContent)).toEqual(['Needs you4']);
    expect(within(row('Needs you')).getByLabelText('4 waiting')).toBeTruthy();
    cleanup();
    renderSidebar({ slug: null, needsYouCount: 0 });
    expect(row('Needs you').textContent).toBe('Needs you');
  });

  it('keeps amber for what blocks: Needs you and Sessions', () => {
    renderSidebar({ slug: null, needsYouCount: 7, sessionsNeedCount: 2 });
    expect(within(row('Needs you')).getByText('7').className).toContain('text-brand');
    expect(within(row('Sessions')).getByText('2').className).toContain('text-brand');
  });

  it('never badges System', () => {
    renderSidebar({ slug: null, needsYouCount: 7, sessionsNeedCount: 2 });
    expect(row('System').textContent).toBe('System');
  });

  it('is the 196px rail', () => {
    renderSidebar({ slug: null });
    expect(rail().className).toContain('w-[196px]');
  });

  it('titles the rail with the scope instead of the wordmark, and the title opens the project list', () => {
    renderSidebar({ slug: 'shop' }, '/p/shop');
    expect(within(rail()).queryByRole('link', { name: /swarmery home|back to all projects/ })).toBeNull();
    expect(within(rail()).queryByText('swarmery')).toBeNull();
    const title = within(rail()).getAllByRole('button')[0];
    expect(title.getAttribute('aria-label')).toBe('switch project');
    expect(title.querySelector('span:last-child')?.textContent).toBe('Shop');
    expect(within(rail()).getAllByRole('button', { name: 'switch project' })).toHaveLength(1);
    fireEvent.click(title);
    expect(screen.getByRole('textbox', { name: 'search projects' })).toBeTruthy();
    expect(screen.getByRole('listbox', { name: 'projects' })).toBeTruthy();
  });

  it('dims project-only places under All projects and routes them through the last project', () => {
    window.localStorage.setItem('swarmery.lastProject', 'shop');
    renderSidebar({ slug: null });
    for (const name of ['Plans', 'Knowledge']) expect(row(name).getAttribute('title')).toContain('opens in a project');
    for (const name of ['Needs you', 'Sessions', 'Health']) {
      expect(row(name).className).not.toContain('opacity-60');
    }
    expect(row('Plans').getAttribute('href')).toBe('/p/shop/plans');
    expect(row('Knowledge').getAttribute('href')).toBe('/p/shop/knowledge');
  });

  it('sends project-only places to the project list when no project was ever opened', () => {
    renderSidebar({ slug: null });
    expect(row('Plans').getAttribute('href')).toBe('/projects');
  });

  it('shows the switcher in its All-projects state in the fleet shell', () => {
    renderSidebar({ slug: null });
    expect(screen.getByRole('button', { name: 'switch project' }).textContent).toContain('All projects');
    cleanup();
    renderSidebar({ slug: 'shop' }, '/p/shop');
    // The title starts with a capital and is set larger than the rows under it.
    const title = screen.getByRole('button', { name: 'switch project' });
    expect(title.querySelector('span:last-child')?.textContent).toBe('Shop');
    expect(title.querySelector('span:last-child')?.className).toContain('text-[16px]');
  });

  it('renders project-only places like any other row, explaining the hop only under All projects', () => {
    renderSidebar({ slug: null });
    expect(row('Plans').className).not.toContain('opacity-60');
    expect(row('Knowledge').className).not.toContain('opacity-60');
    cleanup();
    renderSidebar({ slug: 'shop' }, '/p/shop');
    expect(row('Plans').getAttribute('title')).toBeNull();
  });

  it('shows the Sessions live dot only while sessions are live', () => {
    renderSidebar({ slug: null, liveSessions: false });
    expect(screen.queryByRole('img', { name: 'live sessions' })).toBeNull();
    cleanup();
    renderSidebar({ slug: null, liveSessions: true });
    expect(within(row('Sessions')).getByRole('img', { name: 'live sessions' })).toBeTruthy();
  });

  it('gives the Sessions row the badge instead of the dot when sessions need you', () => {
    renderSidebar({ slug: null, liveSessions: true, sessionsNeedCount: 2 });
    expect(screen.queryByRole('img', { name: 'live sessions' })).toBeNull();
    expect(within(row('Sessions')).getByText('2')).toBeTruthy();
  });

  it('marks the place owning the current path, including absorbed pages', () => {
    renderSidebar({ slug: 'shop' }, '/p/shop/serena');
    expect(row('Knowledge').getAttribute('aria-current')).toBe('page');
    expect(row('Sessions').getAttribute('aria-current')).toBeNull();
  });

  it('opens the command palette on ⌘K and Ctrl+K, and from the footer button', () => {
    renderSidebar({ slug: null });
    expect(screen.queryByRole('dialog', { name: 'command palette' })).toBeNull();
    fireEvent.keyDown(window, { key: 'k', metaKey: true });
    expect(screen.getByRole('dialog', { name: 'command palette' })).toBeTruthy();
    fireEvent.keyDown(window, { key: 'k', ctrlKey: true }); // toggles closed
    expect(screen.queryByRole('dialog', { name: 'command palette' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Search & actions/ }));
    expect(screen.getByRole('dialog', { name: 'command palette' })).toBeTruthy();
  });

  it('goes to the four main rows on 1–4, in the design order [SC-7]', () => {
    renderSidebar({ slug: 'shop' }, '/p/shop');
    const where = (): string | null => screen.getByRole('status', { name: 'where' }).textContent;
    const expected: [string, string][] = [
      ['1', '/p/shop/code'],
      ['2', '/p/shop/plans'],
      ['3', '/p/shop/sessions'],
      ['4', '/p/shop/needs-you'],
      // 5 has no row behind it since the Dashboard row went: it stays put.
      ['5', '/p/shop/needs-you'],
    ];
    for (const [key, path] of expected) {
      fireEvent.keyDown(window, { key });
      expect(where()).toBe(path);
    }
  });

  it('flips the theme on t, and carries no theme or language button — both live in Settings', () => {
    renderSidebar({ slug: null });
    const before = document.documentElement.dataset.mode;
    fireEvent.keyDown(window, { key: 't' });
    expect(document.documentElement.dataset.mode).not.toBe(before);
    expect(screen.queryByRole('button', { name: 'theme' })).toBeNull();
    expect(screen.queryByRole('button', { name: /switch the interface/ })).toBeNull();
  });

  it('leaves 1–5 and t alone while typing in a field', () => {
    renderSidebar({ slug: 'shop' }, '/p/shop');
    const before = document.documentElement.dataset.mode;
    const field = document.body.appendChild(document.createElement('input'));
    fireEvent.keyDown(field, { key: '4' });
    fireEvent.keyDown(field, { key: 't' });
    field.remove();
    expect(screen.getByRole('status', { name: 'where' }).textContent).toBe('/p/shop');
    expect(document.documentElement.dataset.mode).toBe(before);
  });
});

function PanelsProbe(): JSX.Element {
  const panels = usePanels();
  return <output aria-label="panels">{`${panels.nav}|${panels.list}|${panels.rail}|${useListBadge()}`}</output>;
}

describe('collapsing the rail', () => {
  function collapse(): void {
    fireEvent.click(screen.getByRole('button', { name: 'collapse sidebar · [' }));
  }

  it('collapses to 56px on the button and comes back on `[`', () => {
    renderSidebar({ slug: null });
    collapse();
    expect(rail().className).toContain('w-[56px]');
    expect(within(rail()).queryByRole('button', { name: 'switch project' })).toBeNull();
    fireEvent.keyDown(window, { key: '[' });
    expect(rail().className).toContain('w-[196px]');
    expect(within(rail()).getByRole('button', { name: 'switch project' })).toBeTruthy();
  });

  it('shows only the mark when collapsed, and a click on it expands the rail', () => {
    renderSidebar({ slug: null });
    collapse();
    const mark = within(rail()).getByRole('button', { name: 'expand sidebar · [' });
    expect(mark.textContent).toBe('S');
    expect(mark.querySelector('svg')).toBeNull();
    expect(within(rail()).queryByRole('button', { name: 'theme' })).toBeNull();
    fireEvent.click(mark);
    expect(rail().className).toContain('w-[196px]');
    expect(within(rail()).getByRole('button', { name: 'collapse sidebar · [' })).toBeTruthy();
  });

  it('shows the current project initial as the collapsed mark', () => {
    renderSidebar({ slug: 'acme' }, '/p/acme');
    collapse();
    expect(within(rail()).getByRole('button', { name: 'expand sidebar · [' }).textContent).toBe('A');
  });

  it('keeps the Needs you badge and names every row by its label', () => {
    renderSidebar({ slug: null, needsYouCount: 4 });
    collapse();
    expect(within(row('Needs you')).getByText('4')).toBeTruthy();
    expect(row('Needs you').getAttribute('aria-label')).toBe('Needs you · 4 waiting');
    for (const label of ['Sessions', 'Plans', 'Health', 'Docs', 'Settings']) {
      expect(row(label).getAttribute('aria-label')).toBe(label);
    }
    expect(screen.getByRole('button', { name: 'Search & actions' })).toBeTruthy();
  });

  it('rules off the Improve section when collapsed, in place of its label', () => {
    renderSidebar({ slug: null });
    expect(within(rail()).queryByRole('separator')).toBeNull();
    collapse();
    const rule = within(rail()).getByRole('separator');
    expect(row('Needs you').compareDocumentPosition(rule) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(rule.compareDocumentPosition(row('Health')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('keeps the live dot, and says so in the row name', () => {
    renderSidebar({ slug: null, liveSessions: true });
    collapse();
    expect(row('Sessions').getAttribute('aria-label')).toBe('Sessions · live sessions');
    expect(screen.getByRole('img', { name: 'live sessions' })).toBeTruthy();
  });

  it('drops what has no room, and the keyboard still flips the theme', () => {
    renderSidebar({ slug: null });
    collapse();
    expect(screen.queryByText('Improve')).toBeNull();
    expect(screen.queryByRole('button', { name: 'theme' })).toBeNull();
    const before = document.documentElement.dataset.mode;
    fireEvent.keyDown(window, { key: 't' });
    expect(document.documentElement.dataset.mode).not.toBe(before);
  });

  it('owns the list and rail keys too, and stays out of a field', () => {
    render(
      <MemoryRouter>
        <ThemeProvider>
          <Sidebar slug={null} liveSessions={false} />
          <PanelsProbe />
        </ThemeProvider>
      </MemoryRouter>,
    );
    fireEvent.keyDown(window, { key: ']' });
    fireEvent.keyDown(window, { key: '\\' });
    expect(screen.getByRole('status', { name: 'panels' }).textContent).toBe('false|true|true|null');
    const field = document.body.appendChild(document.createElement('input'));
    fireEvent.keyDown(field, { key: '[' });
    field.remove();
    expect(screen.getByRole('status', { name: 'panels' }).textContent).toBe('false|true|true|null');
  });

  it('publishes the active place badge for the collapsed list', () => {
    render(
      <MemoryRouter initialEntries={['/needs-you']}>
        <ThemeProvider>
          <Sidebar slug={null} needsYouCount={4} liveSessions={false} />
          <PanelsProbe />
        </ThemeProvider>
      </MemoryRouter>,
    );
    expect(screen.getByRole('status', { name: 'panels' }).textContent).toBe('false|false|false|4');
  });
});

describe('sessionsNeedingYou', () => {
  const item = (kind: string, sessionId: number): NeedsYouItem => ({ kind, sessionId }) as NeedsYouItem;

  it('counts one session once, however many requests it holds', () => {
    expect(sessionsNeedingYou([item('approval', 1), item('question', 1), item('awaiting_reply', 2)])).toBe(2);
  });

  it('leaves out phases and failures: they wait on you without being held-up sessions', () => {
    expect(sessionsNeedingYou([item('phase', 0), item('stalled_phase', 0), item('failed', 3)])).toBe(0);
  });
});

function SignalsProbe({ scope = null }: { scope?: string | null }): JSX.Element {
  const s = useSidebarSignals(scope);
  // The signal names lead, so a count added back for what can wait shows up here.
  return (
    <output>{`${Object.keys(s).sort().join(',')}|${s.needsYouCount}|${s.sessionsNeedCount}|${String(s.liveSessions)}`}</output>
  );
}

describe('useSidebarSignals', () => {
  it('counts the whole queue and the sessions held up in it, and loads nothing that can wait [SC-7]', async () => {
    render(
      <MemoryRouter>
        <SignalsProbe />
      </MemoryRouter>,
    );
    await act(async () => {
      await Promise.resolve();
    });
    expect(screen.getByRole('status').textContent).toBe('liveSessions,needsYouCount,sessionsNeedCount|3|1|true');
    expect(fetchApprovals).not.toHaveBeenCalled();
  });

  // The live dot is a now-property: one active session is enough. It must come
  // from the cheap one-row sessions page, never from stats/overview, whose
  // 14-day series held the daemon's single DB connection for seconds on every
  // page and every session update.
  it('asks for one active session, not the overview stats', async () => {
    render(
      <MemoryRouter>
        <SignalsProbe />
      </MemoryRouter>,
    );
    await act(async () => {
      await Promise.resolve();
    });
    expect(fetchSessions).toHaveBeenCalledWith({ status: 'active' }, { limit: 1 });
    expect(fetchStatsOverview).not.toHaveBeenCalled();
  });

  // Inside a project the list shows that project only, so a live session of
  // another project must not light the dot over an empty Working tab.
  it('asks for the scoped project only inside a project', async () => {
    render(
      <MemoryRouter>
        <SignalsProbe scope="carsfinders" />
      </MemoryRouter>,
    );
    await act(async () => {
      await Promise.resolve();
    });
    expect(fetchSessions).toHaveBeenCalledWith({ project: 'carsfinders', status: 'active' }, { limit: 1 });
  });

  it('turns the live dot off when no session is active', async () => {
    vi.mocked(fetchSessions).mockResolvedValueOnce({ sessions: [], nextCursor: null } as never);
    render(
      <MemoryRouter>
        <SignalsProbe />
      </MemoryRouter>,
    );
    await act(async () => {
      await Promise.resolve();
    });
    expect(screen.getByRole('status').textContent).toBe('liveSessions,needsYouCount,sessionsNeedCount|3|1|false');
  });
});
