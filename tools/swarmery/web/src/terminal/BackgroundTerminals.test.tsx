// The terminal session list's rows must tell terminals apart: the too-many
// overlay used to show three identical "proj · claude · ." rows.

import { cleanup, render, screen } from '../test/render';
import { afterEach, describe, expect, it } from 'vitest';
import type { DockTermSession } from '../api/types';
import { shortCwd, tailPath, TermSessionList } from './BackgroundTerminals';
import { termWsUrl } from './termSocket';

afterEach(cleanup);

const ROOT = '/Volumes/Work/swarmery';
const NOW = Date.parse('2026-12-06T12:00:00Z');
const minutesAgo = (n: number): string => new Date(NOW - n * 60_000).toISOString();

const claudeRow = (id: string, extra: Partial<DockTermSession>): DockTermSession => ({
  id,
  cwd: ROOT,
  startedAt: '2026-12-06T08:00:00Z',
  attached: false,
  foreground: 'claude',
  project: 'swarmery',
  projectPath: ROOT,
  ...extra,
});

describe('shortCwd', () => {
  it('shows the real folder instead of "." for a terminal at the project root', () => {
    expect(shortCwd(ROOT, ROOT)).toBe('…/Work/swarmery');
  });
  it('keeps a short path under the project relative', () => {
    expect(shortCwd(`${ROOT}/web`, ROOT)).toBe('web');
  });
  it('shortens a long worktree path to its tail', () => {
    expect(shortCwd(`${ROOT}/.claude/worktrees/term-cap-rows`, ROOT)).toBe('…/worktrees/term-cap-rows');
  });
  it('shortens an absolute path outside the project', () => {
    expect(shortCwd('/Users/me/code/other/app', ROOT)).toBe('…/other/app');
  });
  it('tailPath leaves a short path alone', () => {
    expect(tailPath('/tmp/alpha')).toBe('/tmp/alpha');
  });
});

describe('termWsUrl', () => {
  it('carries the tab label and the Claude session as hints, only when set', () => {
    const url = new URL(termWsUrl('/a b', { label: 'claude', session: '0b9f2c1e-7a34-4d58-9e61-3f2a8c5d7b10' }));
    expect(url.searchParams.get('cwd')).toBe('/a b');
    expect(url.searchParams.get('label')).toBe('claude');
    expect(url.searchParams.get('session')).toBe('0b9f2c1e-7a34-4d58-9e61-3f2a8c5d7b10');
    expect(new URL(termWsUrl('/a')).search).toBe('?cwd=%2Fa');
  });
});

describe('TermSessionList rows', () => {
  it('names each Claude terminal by its session title, where it sits and when it was last active', () => {
    const sessions: DockTermSession[] = [
      claudeRow('a', { sessionTitle: 'Fix the login redirect', lastActiveAt: minutesAgo(3), attached: true }),
      claudeRow('b', { sessionTitle: 'Plan the billing rewrite', lastActiveAt: minutesAgo(125), cwd: `${ROOT}/.claude/worktrees/billing` }),
      claudeRow('c', { label: 'claude (2)', lastActiveAt: minutesAgo(0) }),
    ];
    render(<TermSessionList sessions={sessions} projectPath={ROOT} showProject now={NOW} onClose={() => undefined} />);

    const rows = screen.getAllByRole('listitem').map((li) => li.textContent ?? '');
    expect(rows[0]).toContain('Fix the login redirect');
    expect(rows[0]).toContain('…/Work/swarmery');
    expect(rows[0]).toContain('in use');
    expect(rows[0]).toContain('active 3 min ago');
    expect(rows[1]).toContain('Plan the billing rewrite');
    expect(rows[1]).toContain('…/worktrees/billing');
    expect(rows[1]).toContain('active 2 h ago');
    // No session title yet: the tab's own label stands in.
    expect(rows[2]).toContain('claude (2)');
    expect(rows[2]).toContain('active just now');
    // The three rows no longer read the same.
    expect(new Set(rows).size).toBe(3);
    expect(screen.getByRole('button', { name: 'close Fix the login redirect' })).toBeDefined();
  });

  it('falls back to the foreground process, then "shell", and omits activity when unknown', () => {
    const sessions: DockTermSession[] = [
      { id: 'x', cwd: '/tmp/x', startedAt: '2026-12-06T08:00:00Z', attached: false, foreground: 'vim' },
      { id: 'y', cwd: '/tmp/y', startedAt: '2026-12-06T08:00:00Z', attached: false },
    ];
    render(<TermSessionList sessions={sessions} projectPath="" now={NOW} onClose={() => undefined} />);
    const rows = screen.getAllByRole('listitem').map((li) => li.textContent ?? '');
    expect(rows[0]).toContain('vim');
    expect(rows[1]).toContain('shell');
    expect(screen.queryByTestId('term-session-activity')).toBeNull();
  });
});
