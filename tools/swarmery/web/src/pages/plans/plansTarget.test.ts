// LEGACY_PHASE_TABS (plan phase 2, D-3): the five tabs the phase page used to
// have (`story`, `plain`, `review`, `report`, `edit`) collapse into the new
// five (`overview`, `criteria`, `runs`, `forecast`, `doc`); every retired slug
// still has to open its matching new tab when an old bookmark or run-event
// link is parsed, so this is exercised two ways — the mapping table itself,
// and a URL actually carrying each old slug through `parsePlansRoute`.

import { describe, expect, it } from 'vitest';
import { parsePlansRoute } from './plansUrl';
import { LEGACY_PHASE_TABS } from './plansTarget';

describe('LEGACY_PHASE_TABS', () => {
  it.each([
    ['story', 'overview'],
    ['plain', 'overview'],
    ['review', 'runs'],
    ['report', 'forecast'],
    ['edit', 'doc'],
  ] as const)('%s -> %s', (slug, want) => {
    expect(LEGACY_PHASE_TABS[slug]).toBe(want);
  });
});

describe('an old phase-tab URL (plan phase 2, D-3)', () => {
  it.each([
    ['story', 'overview'],
    ['plain', 'overview'],
    ['review', 'runs'],
    ['report', 'forecast'],
    ['edit', 'doc'],
  ] as const)('/phase/3/%s parses as the %s tab, flagged for a silent replace', (slug, want) => {
    const route = parsePlansRoute({ plan: 'ext', seq: '3', phaseTab: slug }, '');
    expect(route.detail).toEqual({ kind: 'phase', seq: 3, tab: want });
    expect(route.invalidTab).toBe(true);
  });

  it('a current tab is not flagged invalid', () => {
    const route = parsePlansRoute({ plan: 'ext', seq: '3', phaseTab: 'criteria' }, '');
    expect(route.detail).toEqual({ kind: 'phase', seq: 3, tab: 'criteria' });
    expect(route.invalidTab).toBe(false);
  });
});
