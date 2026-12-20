// @vitest-environment jsdom
//
// The Document tab (plan phase 14, SC-15): a contents nav card and an article
// card matching the mockup — the doc's file name and age at the bottom of the
// nav, a Covers/Depends on meta row beside the edit button, the acceptance
// criteria rendered as one counted button into the Criteria tab (no raw [x]
// list), and the prompt folded into a closed <details> whose summary carries
// its line count.

import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '../../test/render';
import { PhaseDocTab } from './PhaseDocTab';

vi.mock('./planDetailShell', () => ({
  DocEditor: (props: { taskId: number; path: string }) => (
    <div data-testid="doc-editor">editor for {props.path}</div>
  ),
}));

afterEach(cleanup);

const DOC = [
  '# Phase 6 — Document tab',
  '',
  '**Covers:** SC-7',
  '**Repo:** `swarmery` · **Depends on:** 2 · **Estimate:** S',
  '',
  '## Goal',
  '',
  'Rebuild `PhaseDocTab.tsx`.',
  '',
  '## Copy-paste Agent Prompt',
  '',
  '```',
  'When every box is ticked, fill ## Completion Report with what shipped.',
  '```',
  '',
  '## Acceptance Criteria',
  '',
  '- [ ] First box',
  '- [x] Second box',
  '',
  '## Completion Report',
  '',
  '',
].join('\n');

function renderTab(overrides: Partial<Parameters<typeof PhaseDocTab>[0]> = {}): void {
  render(
    <PhaseDocTab
      taskId={1}
      docRelPath="phase-6.md"
      docUpdatedAt={null}
      doc={DOC}
      editable
      onSaved={vi.fn()}
      onTab={vi.fn()}
      {...overrides}
    />,
  );
}

describe('PhaseDocTab', () => {
  it('shows the outline and the prompt folded into a closed details block', () => {
    renderTab();
    const nav = screen.getByRole('navigation', { name: /document outline/i });
    const links = Array.from(nav.querySelectorAll('a')).map((a) => a.getAttribute('href'));
    expect(links).toHaveLength(4);
    expect(screen.getByRole('link', { name: /goal/i })).toBeTruthy();

    const details = document.querySelector('details');
    expect(details).not.toBeNull();
    expect(details?.hasAttribute('open')).toBe(false);
    expect(details?.textContent).toContain('fill ## Completion Report with what shipped');
  });

  it('carries the prompt line count in the details summary', () => {
    renderTab();
    expect(document.querySelector('details > summary')?.textContent).toMatch(/show prompt · 1 line/i);
  });

  it('shows a visible stub sentence for an empty Completion Report', () => {
    renderTab();
    expect(screen.getByText(/executor fills this section/i)).toBeTruthy();
  });

  it('renders the acceptance criteria section as one counted button that opens the Criteria tab, with no raw checkbox text', () => {
    const onTab = vi.fn();
    renderTab({ onTab });
    const button = screen.getByRole('button', { name: /2 criteria, 1 done/i });
    fireEvent.click(button);
    expect(onTab).toHaveBeenCalledWith('criteria');
    expect(screen.queryByText(/\[x\]/i)).toBeNull();
    expect(screen.queryByText(/\[ \]/)).toBeNull();
  });

  it('treats a lower-case "Acceptance criteria" heading the same (older docs)', () => {
    renderTab({ doc: DOC.replace('## Acceptance Criteria', '## Acceptance criteria') });
    expect(screen.getByRole('button', { name: /2 criteria, 1 done/i })).toBeTruthy();
    expect(screen.queryByText(/\[x\]/i)).toBeNull();
  });

  it('names the doc file and its age at the bottom of the contents nav', () => {
    renderTab({ docRelPath: 'plans/phase-6.md', docUpdatedAt: '2024-01-01T00:00:00.000Z' });
    expect(screen.getByText(/phase-6\.md/)).toBeTruthy();
    expect(screen.getByText(/changed/i)).toBeTruthy();
  });

  it('shows the Covers/Depends on meta row beside the edit button', () => {
    renderTab();
    expect(screen.getByText(/Covers: SC-7/)).toBeTruthy();
    expect(screen.getByText(/Depends on: 2/)).toBeTruthy();
  });

  it('edit opens the same DocEditor the tab used to show outright', () => {
    renderTab();
    expect(screen.queryByTestId('doc-editor')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /^edit$/i }));
    expect(screen.getByTestId('doc-editor')).toBeTruthy();
    expect(screen.getByText('editor for phase-6.md')).toBeTruthy();
  });

  it('hides edit when the phase is not editable', () => {
    renderTab({ editable: false });
    expect(screen.queryByRole('button', { name: /^edit$/i })).toBeNull();
  });
});
