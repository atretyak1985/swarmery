// @vitest-environment jsdom
//
// The Document tab (plan phase 6, SC-7): an outline on the left, the
// rendered doc on the right — the Copy-paste Agent Prompt folded into a
// closed <details>, an empty Completion Report shown as a visible stub
// instead of silently vanishing, and an `edit` button that opens the same
// DocEditor the tab used to show outright.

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

describe('PhaseDocTab', () => {
  it('shows the outline and the prompt folded into a closed details block', () => {
    render(
      <PhaseDocTab
        taskId={1}
        docRelPath="phase-6.md"
        docUpdatedAt={null}
        doc={DOC}
        editable
        onSaved={vi.fn()}
        onTab={vi.fn()}
      />,
    );
    expect(screen.getByRole('link', { name: /goal/i })).toBeTruthy();

    const details = document.querySelector('details');
    expect(details).not.toBeNull();
    expect(details?.hasAttribute('open')).toBe(false);
    expect(details?.textContent).toContain('fill ## Completion Report with what shipped');
  });

  it('shows a visible stub for an empty Completion Report', () => {
    render(
      <PhaseDocTab
        taskId={1}
        docRelPath="phase-6.md"
        docUpdatedAt={null}
        doc={DOC}
        editable
        onSaved={vi.fn()}
        onTab={vi.fn()}
      />,
    );
    expect(screen.getByText(/still empty/i)).toBeTruthy();
  });

  it('renders Acceptance Criteria as a one-line switch to the criteria tab', () => {
    const onTab = vi.fn();
    render(
      <PhaseDocTab
        taskId={1}
        docRelPath="phase-6.md"
        docUpdatedAt={null}
        doc={DOC}
        editable
        onSaved={vi.fn()}
        onTab={onTab}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: /acceptance criteria/i }));
    expect(onTab).toHaveBeenCalledWith('criteria');
  });

  it('edit opens the same DocEditor the tab used to show outright', () => {
    render(
      <PhaseDocTab
        taskId={1}
        docRelPath="phase-6.md"
        docUpdatedAt={null}
        doc={DOC}
        editable
        onSaved={vi.fn()}
        onTab={vi.fn()}
      />,
    );
    expect(screen.queryByTestId('doc-editor')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /^edit$/i }));
    expect(screen.getByTestId('doc-editor')).toBeTruthy();
    expect(screen.getByText('editor for phase-6.md')).toBeTruthy();
  });

  it('hides edit when the phase is not editable', () => {
    render(
      <PhaseDocTab
        taskId={1}
        docRelPath="phase-6.md"
        docUpdatedAt={null}
        doc={DOC}
        editable={false}
        onSaved={vi.fn()}
        onTab={vi.fn()}
      />,
    );
    expect(screen.queryByRole('button', { name: /^edit$/i })).toBeNull();
  });
});
