// @vitest-environment jsdom
//
// The run-plan panel. The claims: the agent picker offers only agents that may be
// handed a whole plan (frontmatter `planExecutor: true`), and the orchestrate mode
// is offered and runs with what the operator picked.

import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SystemItem } from '../../api/types';
import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import type { PlanRun } from '../../api/types';
import { PlanRunDialog, PlanRunLive } from './PlanRunControls';

const fetchSystemItems = vi.hoisted(() => vi.fn());
const setPlanAutopilot = vi.hoisted(() => vi.fn());
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  setPlanAutopilot,
}));
vi.mock('../../api/system', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api/system')>()),
  fetchSystemItems,
}));

const agent = (name: string, planExecutor: boolean): SystemItem => ({ name, planExecutor }) as unknown as SystemItem;

afterEach(() => {
  cleanup();
  fetchSystemItems.mockReset();
  setPlanAutopilot.mockReset();
});

describe('PlanRunDialog', () => {
  it('lists only plan-executor agents', async () => {
    fetchSystemItems.mockResolvedValue([
      agent('tech-lead', true),
      agent('code-reviewer', false),
      agent('implementation-agent', true),
      agent('tech-lead', true), // same name in two scopes — listed once
    ]);
    const { container } = render(
      <PlanRunDialog initialAgent="" initialMode="orchestrate" onRun={() => undefined} onCancel={() => undefined} />,
    );
    await waitFor(() => {
      const opts = [...container.querySelectorAll('#plan-run-agents option')].map((o) => o.getAttribute('value'));
      expect(opts).toEqual(['implementation-agent', 'tech-lead']);
    });
  });

  it('starts with the mode it was given and runs with it', async () => {
    fetchSystemItems.mockResolvedValue([]);
    const onRun = vi.fn();
    render(<PlanRunDialog initialAgent="tech-lead" initialMode="orchestrate" onRun={onRun} onCancel={() => undefined} />);
    expect(screen.getByRole('radio', { name: 'orchestrate' }).getAttribute('aria-checked')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: '▶ Run' }));
    await waitFor(() => expect(onRun).toHaveBeenCalledWith('tech-lead', 'orchestrate'));
  });

  it('offers autopilot and runs with it', async () => {
    fetchSystemItems.mockResolvedValue([]);
    const onRun = vi.fn();
    render(<PlanRunDialog initialAgent="" initialMode="orchestrate" onRun={onRun} onCancel={() => undefined} />);
    fireEvent.click(screen.getByRole('radio', { name: 'autopilot' }));
    fireEvent.click(screen.getByRole('button', { name: '▶ Run' }));
    await waitFor(() => expect(onRun).toHaveBeenCalledWith('', 'autopilot'));
  });
});

describe('PlanRunLive', () => {
  const run = (autopilot: boolean): PlanRun => ({
    agent: 'tech-lead',
    mode: 'orchestrate',
    runState: 'running',
    runSessionUuid: null,
    runStartedAt: null,
    runError: null,
    autopilot,
    runEvents: [],
  });

  it('marks an autopilot run and turns the switch off', async () => {
    setPlanAutopilot.mockResolvedValue(undefined);
    render(<PlanRunLive run={run(true)} taskId={7} phases={[]} now={0} busy={false} onCancel={() => undefined} />);
    expect(screen.getByText('· autopilot')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'turn off' }));
    await waitFor(() => expect(setPlanAutopilot).toHaveBeenCalledWith(7, false));
    expect(screen.queryByText('· autopilot')).toBeNull();
  });

  it('says nothing about autopilot on an ordinary run', () => {
    render(<PlanRunLive run={run(false)} taskId={7} phases={[]} now={0} busy={false} onCancel={() => undefined} />);
    expect(screen.queryByText('· autopilot')).toBeNull();
  });
});
