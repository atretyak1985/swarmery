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
    expect(tabs).toEqual(['Overview', 'Criteria0/8', 'Runs2', 'Forecast', 'Document']);
    expect(screen.getByRole('tab', { name: 'Overview' }).getAttribute('aria-selected')).toBe('true');
    fireEvent.click(screen.getByRole('tab', { name: /Criteria/ }));
    expect(p.onTab).toHaveBeenCalledWith('criteria');
  });

  it('keeps the breadcrumb, name and tabs in one band, with the body under it', () => {
    renderPanel();
    const band = screen.getByRole('heading', { level: 3 }).parentElement?.parentElement as HTMLElement;
    expect(band.className).toContain('border-b');
    // The phase's own band (D-15): page colour, and sticky to the top of its OWN
    // scrolling island — the plan above it (the condensed PlanBar) is a separate,
    // non-scrolling island, so this band needs no parent band height to chain to.
    expect(band.className).toContain('bg-bg');
    expect(band.className).toContain('desk:sticky');
    expect(band.className).toContain('desk:top-0');
    expect(band.style.top).toBe('');
    expect(band.contains(screen.getByRole('tablist'))).toBe(true);
    expect(screen.getByRole('tablist').parentElement?.className).not.toContain('border-b');
    expect(band.contains(screen.getByRole('tabpanel'))).toBe(false);
  });

  it('shows the state sentence and the numbers line between the name and the tabs (D-16)', () => {
    renderPanel({
      stateLine: { state: 'working', lead: 'Executing', rest: 'running · 4m' },
      stats: [{ label: 'criteria', value: '0/8' }],
    });
    const lead = screen.getByText('Executing');
    expect(lead.parentElement?.textContent).toBe('Executing · running · 4m');
    expect(screen.getByText('0/8')).toBeTruthy();
    const band = screen.getByRole('heading', { level: 3 }).parentElement?.parentElement as HTMLElement;
    expect(band.contains(lead)).toBe(true);
    expect(band.contains(screen.getByRole('tablist'))).toBe(true);
  });

  it('opens folded to the breadcrumb, name and tabs, and remembers an unfold', () => {
    localStorage.clear();
    const folded = {
      stateLine: { state: 'working', lead: 'Executing', rest: 'running · 4m' },
      stats: [{ label: 'criteria', value: '0/8' }],
      onBack: vi.fn(),
    };
    renderPanel(folded);
    expect(screen.queryByText('Executing')).toBeNull();
    expect(screen.queryByText('0/8')).toBeNull();
    expect(screen.getByText('← all phases')).toBeTruthy();
    expect(screen.getByRole('heading', { level: 3 })).toBeTruthy();
    expect(screen.getByRole('tablist')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'expand phase header' }));
    expect(screen.getByText('Executing')).toBeTruthy();
    expect(screen.getByText('0/8')).toBeTruthy();
    cleanup();

    // A later visit opens the way it was left, and folds back.
    renderPanel(folded);
    expect(screen.getByText('Executing')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'collapse phase header' }));
    expect(screen.queryByText('Executing')).toBeNull();
    expect(screen.queryByText('0/8')).toBeNull();
  });

  it('stands the banner above the breadcrumb, inside the band', () => {
    renderPanel({ onBack: vi.fn(), banner: <p>blocked</p> });
    const banner = screen.getByText('blocked');
    const crumb = screen.getByText('phase 2 of 3');
    expect(banner.compareDocumentPosition(crumb) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByRole('heading', { level: 3 }).parentElement?.parentElement?.contains(banner)).toBe(true);
  });

  it('puts the actions on the tabs line; Edit is one of them, not a tab', () => {
    renderPanel({ actions: <button type="button">edit</button> });
    expect(screen.queryByRole('tab', { name: 'Edit' })).toBeNull();
    expect(screen.getByRole('button', { name: 'edit' })).toBeTruthy();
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
