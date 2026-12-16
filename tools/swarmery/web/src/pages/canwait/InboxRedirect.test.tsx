// @vitest-environment jsdom
//
// The retired Inbox's addresses (SC-6, plan D-9). Every old URL, with or
// without a tab, lands where its decision is made now:
//
//   1. /inbox (no tab, `all`, or a tab that never existed) → Needs you, on the
//      section of what can wait.
//   2. tab=approvals → Needs you on a permission (the always-allow control).
//   3. tab=advisor|proposals|alerts|reviews|retire → Needs you's lower section,
//      on that kind; tab=handled → what the agent closed.
//   4. tab=classifier|lessons → their Learning tab.
//   5. The same map under /p/:slug, which first waits for the scope to settle on
//      the project (the workspace provider rewrites the query with ?scope=), and
//      the rest of the old query rides along.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/canwait/InboxRedirect.test.tsx`.

import { cleanup, render, screen } from '../../test/render';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { InboxRedirect } from './InboxRedirect';

let scope: string | null = 'shop';
vi.mock('../../lib/scope', () => ({ useScope: () => ({ scope }) }));

function Where(): JSX.Element {
  const { pathname, search } = useLocation();
  return <output aria-label="where">{`${pathname}${search}`}</output>;
}

function visit(url: string): string | null {
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path="/inbox/*" element={<InboxRedirect />} />
        <Route path="/p/:slug/inbox/*" element={<InboxRedirect />} />
        <Route path="*" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  );
  return screen.queryByRole('status', { name: 'where' })?.textContent ?? null;
}

afterEach(() => {
  cleanup();
  scope = 'shop';
});

// [old query, target below the scope root] — plan D-9, row for row.
const D9: readonly [string, string][] = [
  ['', 'needs-you?section=later'],
  ['?tab=all', 'needs-you?section=later'],
  ['?tab=nonsense', 'needs-you?section=later'],
  ['?tab=approvals', 'needs-you?tab=approvals'],
  ['?tab=advisor', 'needs-you?section=later&kind=advisor'],
  ['?tab=proposals', 'needs-you?section=later&kind=proposals'],
  ['?tab=alerts', 'needs-you?section=later&kind=alerts'],
  ['?tab=reviews', 'needs-you?section=later&kind=reviews'],
  ['?tab=retire', 'needs-you?section=later&kind=retire'],
  ['?tab=handled', 'needs-you?section=handled'],
  ['?tab=classifier', 'learning?tab=classifier'],
  ['?tab=lessons', 'learning?tab=lessons'],
];

describe('InboxRedirect [SC-6]', () => {
  it.each(D9)('fleet /inbox%s → /%s', (query, target) => {
    expect(visit(`/inbox${query}`)).toBe(`/${target}`);
  });

  it.each(D9)('project /p/shop/inbox%s → /p/shop/%s', (query, target) => {
    expect(visit(`/p/shop/inbox${query}`)).toBe(`/p/shop/${target}`);
  });

  it('redirects a deeper old path the same way', () => {
    expect(visit('/inbox/whatever?tab=advisor')).toBe('/needs-you?section=later&kind=advisor');
  });

  it('keeps the rest of the old query and drops the scope it was rewritten with', () => {
    expect(visit('/inbox?tab=approvals&request=12')).toBe('/needs-you?tab=approvals&request=12');
    cleanup();
    expect(visit('/p/shop/inbox?tab=lessons&scope=shop')).toBe('/p/shop/learning?tab=lessons');
  });

  it('waits under a project until the scope is that project', () => {
    scope = 'other';
    expect(visit('/p/shop/inbox?tab=advisor')).toBeNull();
  });
});
