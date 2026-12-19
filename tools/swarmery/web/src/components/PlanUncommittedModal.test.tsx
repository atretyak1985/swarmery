// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from '../test/render';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PlanUncommittedModal } from './PlanUncommittedModal';

afterEach(() => {
  cleanup();
});

describe('PlanUncommittedModal', () => {
  const files = Array.from({ length: 14 }, (_, i) => `specs/097-plan/mockup/f${String(i)}.png`);

  it('names the directory, lists the files and prints the commit commands', () => {
    render(
      <PlanUncommittedModal
        uncommitted={{ planDir: 'specs/097-plan', files, message: 'the plan is not committed' }}
        onClose={() => {}}
        onRetry={() => {}}
      />,
    );
    expect(screen.getByRole('dialog')).toBeTruthy();
    expect(screen.getByText('specs/097-plan/mockup/f0.png')).toBeTruthy();
    expect(screen.queryByText('specs/097-plan/mockup/f13.png')).toBeNull();
    expect(screen.getByText('git add specs/097-plan')).toBeTruthy();
    expect(screen.getByText('git commit -m "docs(specs): plan 097-plan"')).toBeTruthy();
  });

  it('replays the start and closes', () => {
    const onRetry = vi.fn();
    const onClose = vi.fn();
    render(
      <PlanUncommittedModal
        uncommitted={{ planDir: 'specs/097-plan', files: files.slice(0, 2), message: '' }}
        onClose={onClose}
        onRetry={onRetry}
      />,
    );
    const buttons = screen.getAllByRole('button');
    fireEvent.click(buttons[buttons.length - 1] as HTMLElement);
    expect(onRetry).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
