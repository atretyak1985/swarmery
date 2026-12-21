// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase, PhaseSurprise } from '../../api/types';
import { ForecastStory } from './ForecastStory';
import { PhaseCard } from './PhaseCard';
import { PhasePanel, type PhasePanelProps, phasePanelSubtitle } from './PhasePanel';

beforeEach(() => {
  // The header opens folded; these claims are about the unfolded band.
  localStorage.setItem('swarmery.phaseHeaderCollapsed', '0');
});

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const SURPRISE = {
  index: 0.72,
  top: 'size_miss',
  components: { size_miss: 1, duration_miss: 1 },
  weights: { size_miss: 0.15, duration_miss: 0.1 },
  detail: {
    forecastKind: 'posterior',
    forecastPostHoc: false,
    forecastAreas: ['apps/api/src/modules/bids'],
    actualAreas: [],
    unexpectedAreas: [],
    missedAreas: [],
    matchedAreas: [],
    forecastSize: 'L',
    actualSize: 'XS',
    sizeDistance: 3,
    forecastDuration: '90m-4h',
    actualDuration: '<30m',
    actualDurationS: 30,
    durationDistance: 2,
    forecastOutcome: 'done_with_concerns',
    actualOutcome: 'noop',
    testFailuresUnexpected: null,
    confidence: 0.55,
    majorMiss: true,
  },
  revision: null,
  summary: '',
  phaseId: 12,
  sessionUuid: 's-1',
  forecastDocHash: '',
  actualsSource: 'transcript',
  notifiedAt: null,
  autoVerifyAt: null,
  computedAt: '2026-09-27T10:00:00Z',
} as unknown as PhaseSurprise;

function phase(seq: number, over: Partial<EpicPhase> = {}): EpicPhase {
  return {
    id: 10 + seq,
    seq,
    name: `Phase ${String(seq)} name`,
    checkboxesDone: 0,
    checkboxesTotal: 8,
    runCheckboxesBefore: 0,
    runOutcome: 'noop',
    runState: 'idle',
    runError: null,
    runModel: null,
    docModel: null,
    runStartedAt: null,
    runEndedAt: null,
    docUpdatedAt: null,
    completionReport: null,
    forecasts: [],
    forecastLints: [],
    surprise: null,
    ...over,
  } as unknown as EpicPhase;
}

const scored = phase(2, { name: 'API: bidding mode, journal', surprise: SURPRISE });
const epic = { taskId: 7, title: 'Bids', phases: [phase(1), scored, phase(3)] } as unknown as Epic;

function renderPanel(over: Partial<PhasePanelProps> = {}) {
  const props: PhasePanelProps = {
    epic,
    phase: scored,
    tab: 'overview',
    onTab: vi.fn(),
    onPrev: vi.fn(),
    onNext: vi.fn(),
    children: (
      <>
        <PhaseCard phase={scored} primary={{ label: 'Retry run', onClick: vi.fn() }} />
        <ForecastStory phase={scored} />
      </>
    ),
    ...over,
  };
  render(
    <MemoryRouter>
      <PhasePanel {...props} />
    </MemoryRouter>,
  );
  return props;
}

describe('PhasePanel', () => {
  it('is a region titled by the phase (not a dialog), and says where the phase stands', () => {
    renderPanel();
    expect(screen.getByRole('region', { name: 'API: bidding mode, journal' })).toBeTruthy();
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(phasePanelSubtitle(epic, scored)).toBe('Phase 2 of 3 · 0/8 criteria');
    expect(screen.getByText('phase 2 of 3')).toBeTruthy();
  });

  it('the breadcrumb goes back to the plan', () => {
    const p = renderPanel({ onBack: vi.fn() });
    fireEvent.click(screen.getByRole('button', { name: '← all phases' }));
    expect(p.onBack).toHaveBeenCalledTimes(1);
  });

  it('takes focus on open so a keyboard user lands on the content', () => {
    renderPanel();
    expect(document.activeElement).toBe(screen.getByRole('region', { name: 'API: bidding mode, journal' }));
  });

  it('ArrowUp / ArrowDown step to the previous / next phase', () => {
    const p = renderPanel();
    fireEvent.keyDown(document, { key: 'ArrowDown' });
    fireEvent.keyDown(document, { key: 'ArrowUp' });
    expect(p.onNext).toHaveBeenCalledTimes(1);
    expect(p.onPrev).toHaveBeenCalledTimes(1);
  });

  it('the arrow buttons step too, and stand down at the ends', () => {
    const p = renderPanel({ onPrev: undefined });
    fireEvent.click(screen.getByRole('button', { name: 'next phase' }));
    expect(p.onNext).toHaveBeenCalledTimes(1);
    expect((screen.getByRole('button', { name: 'previous phase' }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('the arrows leave a text field alone', () => {
    const p = renderPanel({ children: <textarea aria-label="doc" /> });
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'doc' }), { key: 'ArrowDown' });
    expect(p.onNext).not.toHaveBeenCalled();
  });

  it('shows the five tabs with their counts and switches them (Runs holds the state block\'s detail, D-4)', () => {
    const p = renderPanel({ tab: 'overview', tabCounts: { criteria: '0/8', runs: '2' } });
    const tabs = screen.getAllByRole('tab').map((t) => t.textContent);
    expect(tabs).toEqual(['Overview', 'Criteria0/8', 'Runs2', 'Forecast and actual', 'Document']);
    expect(screen.getByRole('tab', { name: 'Overview' }).getAttribute('aria-selected')).toBe('true');
    fireEvent.click(screen.getByRole('tab', { name: /Criteria/ }));
    expect(p.onTab).toHaveBeenCalledWith('criteria');
  });

  it('keeps the breadcrumb, name and actions in one sticky band; the tabs and the body sit under it (mockup header, SC-10)', () => {
    renderPanel({ actions: <button type="button">edit</button> });
    const band = screen.getByRole('heading', { level: 1 }).closest('[class*="desk:sticky"]') as HTMLElement;
    expect(band).toBeTruthy();
    expect(band.className).toContain('border-b');
    // The phase's own band (D-15): page colour, and sticky to the top of its OWN
    // scrolling island — the plan's header is hidden on a phase page, so this
    // band needs no parent band height to chain to.
    expect(band.className).toContain('bg-bg');
    expect(band.className).toContain('desk:sticky');
    expect(band.className).toContain('desk:top-0');
    expect(band.style.top).toBe('');
    expect(band.contains(screen.getByRole('button', { name: 'edit' }))).toBe(true);
    expect(band.contains(screen.getByRole('tablist'))).toBe(false);
    expect(band.contains(screen.getByRole('tabpanel'))).toBe(false);
  });

  it('shows the state sentence directly under the big name, in the sticky band (D-16)', () => {
    renderPanel({
      stateLine: { state: 'working', lead: 'Executing', rest: 'running · 4m' },
    });
    const lead = screen.getByText('Executing');
    expect(lead.parentElement?.textContent).toBe('Executing · running · 4m');
    const heading = screen.getByRole('heading', { level: 1 });
    expect(heading.nextElementSibling?.contains(lead)).toBe(true);
    const band = heading.closest('[class*="desk:sticky"]') as HTMLElement;
    expect(band.contains(lead)).toBe(true);
    expect(band.contains(screen.getByRole('tablist'))).toBe(false);
  });

  it('the title is an h1, the actions sit before the tablist in DOM order, and the header carries no NumbersStrip (SC-10)', () => {
    renderPanel({
      actions: <button type="button">edit</button>,
      stateLine: { state: 'working', lead: 'Executing', rest: 'running · 4m' },
    });
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('API: bidding mode, journal');
    const action = screen.getByRole('button', { name: 'edit' });
    const tablist = screen.getByRole('tablist');
    expect(action.compareDocumentPosition(tablist) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    // NumbersStrip's own distinctive row (mono 17px value over a 9.5px label);
    // dropping the `stats` prop drops this shape from the header entirely.
    expect(document.querySelector('[class*="gap-[26px]"]')).toBeNull();
  });

  it('shows the pipeline card inside the header band, before the tabs, folding away with the header', () => {
    localStorage.clear();
    renderPanel({
      stateLine: { state: 'working', lead: 'Executing', rest: 'running · 4m' },
      pipeline: <div data-testid="pipeline-slot">pipeline</div>,
    });
    expect(screen.queryByTestId('pipeline-slot')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'expand phase header' }));
    const slot = screen.getByTestId('pipeline-slot');
    const tablist = screen.getByRole('tablist');
    expect(slot.compareDocumentPosition(tablist) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const band = screen.getByRole('heading', { level: 1 }).closest('[class*="desk:sticky"]') as HTMLElement;
    expect(band.contains(slot)).toBe(true);
  });

  it('shows the live-run link at the end of the state sentence when a run session exists', () => {
    renderPanel({
      stateLine: { state: 'working', lead: 'Executing', rest: 'running · 4m' },
      liveHref: '/s/abc',
    });
    const link = screen.getByRole('link', { name: /open the run live/ });
    expect(link.getAttribute('href')).toBe('/s/abc');
  });

  it('opens folded to the breadcrumb and the name, and remembers an unfold', () => {
    localStorage.clear();
    const folded = {
      stateLine: { state: 'working', lead: 'Executing', rest: 'running · 4m' },
      onBack: vi.fn(),
    };
    renderPanel(folded);
    expect(screen.queryByText('Executing')).toBeNull();
    expect(screen.getByText('← all phases')).toBeTruthy();
    expect(screen.getByRole('heading', { level: 1 })).toBeTruthy();
    expect(screen.getByRole('tablist')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'expand phase header' }));
    expect(screen.getByText('Executing')).toBeTruthy();
    cleanup();

    // A later visit opens the way it was left, and folds back.
    renderPanel(folded);
    expect(screen.getByText('Executing')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'collapse phase header' }));
    expect(screen.queryByText('Executing')).toBeNull();
  });

  it('stands the banner above the breadcrumb, inside the band', () => {
    renderPanel({ onBack: vi.fn(), banner: <p>blocked</p> });
    const banner = screen.getByText('blocked');
    const crumb = screen.getByText('phase 2 of 3');
    expect(banner.compareDocumentPosition(crumb) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByRole('heading', { level: 1 }).closest('[class*="desk:sticky"]')?.contains(banner)).toBe(true);
  });

  it('puts the actions beside the name, not on the tabs row; Edit is one of them, not a tab', () => {
    renderPanel({ actions: <button type="button">edit</button> });
    expect(screen.queryByRole('tab', { name: 'Edit' })).toBeNull();
    const action = screen.getByRole('button', { name: 'edit' });
    expect(screen.getByRole('tablist').contains(action)).toBe(false);
    expect(screen.getByRole('heading', { level: 1 }).closest('[class*="desk:sticky"]')?.contains(action)).toBe(true);
  });

  it('Overview renders the phase card and the forecast story, breakdown folded', () => {
    renderPanel();
    expect(screen.getByTestId('phase-card')).toBeTruthy();
    const story = screen.getByTestId('forecast-story');
    expect(story.textContent).toContain('what next');
    const fold = screen.getByText('show the score breakdown').closest('details');
    expect(fold).not.toBeNull();
    expect(fold?.open).toBe(false);
    expect(screen.getByRole('button', { name: 'Retry run' })).toBeTruthy();
  });
});
