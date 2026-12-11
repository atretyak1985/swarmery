// @vitest-environment jsdom
//
// Project settings → Quality (proportional quality gates, phase 9). The claims:
//
//   (a) the `quality` key is edited through the generated config form — its enum
//       is a select — and saving writes ONE key through PUT …/config/quality;
//   (b) the test suites are read-only, with the line that says where to edit
//       them (D-8: never in the UI);
//   (c) the kill switch (SWARMERY_QUALITY_GATES, from /api/health) is shown,
//       read-only, with where it is set;
//   (d) the project's review hand-overs are counted by cause.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectPluginRow } from '../../api/types';
import { cleanup, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { QualityTab } from './QualityTab';

const api = vi.hoisted(() => ({
  fetchProjectPlugins: vi.fn(),
  putProjectConfig: vi.fn(),
  fetchHealth: vi.fn(),
  fetchReviewHandovers: vi.fn(),
}));
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  ...api,
}));

const QUALITY_SCHEMA = {
  type: 'object',
  properties: {
    level: {
      type: 'string',
      enum: ['off', 'standard', 'strict', 'auto'],
      default: 'off',
      description: 'The project quality level.',
    },
  },
};

function coreRow(over: Partial<ProjectPluginRow> = {}): ProjectPluginRow {
  return {
    name: 'core',
    description: 'core',
    enabled: true,
    locked: true,
    status: 'ok',
    configStatus: 'ok',
    configKey: 'quality',
    configSchema: QUALITY_SCHEMA,
    configCurrent: { level: 'standard' },
    ...over,
  };
}

function serve(rows: ProjectPluginRow[], gates: 'on' | 'off' = 'on'): void {
  api.fetchProjectPlugins.mockResolvedValue({ marketplaceVersion: '1', marketplaceName: 'swarmery', canWrite: true, plugins: rows });
  api.fetchHealth.mockResolvedValue({ status: 'ok', version: '0.2.2', db_size_bytes: 1, watching: true, qualityGates: gates });
  api.fetchReviewHandovers.mockResolvedValue({
    handoversByCause: { spec: 9, executor: 9, incomplete: 9, 'test-writer': 9 },
    byProject: [
      { projectSlug: 'other', handoversByCause: { spec: 7, executor: 7, incomplete: 7, 'test-writer': 7 } },
      { projectSlug: 'shop', handoversByCause: { spec: 2, executor: 3, incomplete: 1, 'test-writer': 4 } },
    ],
    byPlan: [],
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  api.putProjectConfig.mockResolvedValue({ key: 'quality', written: true, changed: true });
});
afterEach(cleanup);

describe('QualityTab', () => {
  it('edits the level through the generated form and saves one key', async () => {
    serve([coreRow()]);
    render(<QualityTab projectId={5} projectSlug="shop" />);
    const select = (await screen.findByLabelText('level')) as HTMLSelectElement;
    expect(select.tagName).toBe('SELECT');
    expect(select.value).toBe('standard');
    expect(Array.from(select.options).map((o) => o.value)).toEqual(expect.arrayContaining(['off', 'standard', 'strict', 'auto']));
    fireEvent.change(select, { target: { value: 'strict' } });
    fireEvent.click(screen.getByRole('button', { name: 'save quality level' }));
    await waitFor(() => expect(api.putProjectConfig).toHaveBeenCalledTimes(1));
    expect(api.putProjectConfig).toHaveBeenCalledWith(5, 'quality', { level: 'strict' });
  });

  it('shows the test suites read-only with where to edit them', async () => {
    serve([
      coreRow({
        configKey: 'tdd',
        configSchema: { type: 'object', properties: {} },
        configCurrent: {
          suites: [
            { name: 'web', globs: ['web/src/**/*.test.tsx'], command: 'npm test -- {files}', hollow: { assert: ['expect\\('] } },
            { name: 'go', globs: ['**/*_test.go'], command: 'go test {dirs}' },
          ],
        },
      }),
    ]);
    render(<QualityTab projectId={5} projectSlug="shop" />);
    const suites = await screen.findByRole('region', { name: 'Test suites' });
    expect(suites.textContent).toContain('web');
    expect(suites.textContent).toContain('web/src/**/*.test.tsx');
    expect(suites.textContent).toContain('npm test -- {files}');
    expect(suites.textContent).toContain('go test {dirs}');
    // The hollow overrides, where a suite declares them.
    expect(suites.textContent).toContain('hollow');
    expect(suites.textContent).toContain('edit in .claude/project.json');
    // Read-only: nothing to type into.
    expect(within(suites).queryAllByRole('textbox')).toHaveLength(0);
  });

  it('shows the kill switch state and where it is set', async () => {
    serve([coreRow()], 'off');
    render(<QualityTab projectId={5} projectSlug="shop" />);
    const gates = await screen.findByTestId('quality-gates-state');
    await waitFor(() => expect(gates.textContent).toContain('off'));
    expect(gates.textContent).toContain('SWARMERY_QUALITY_GATES');
    expect(gates.textContent).toContain('Settings → This machine');
  });

  it("counts this project's review hand-overs by cause", async () => {
    serve([coreRow()]);
    render(<QualityTab projectId={5} projectSlug="shop" />);
    const counts = await screen.findByRole('region', { name: 'Hand-overs by cause' });
    await waitFor(() => expect(within(counts).getByTestId('handover-spec').textContent).toContain('2'));
    expect(within(counts).getByTestId('handover-executor').textContent).toContain('3');
    expect(within(counts).getByTestId('handover-incomplete').textContent).toContain('1');
    expect(within(counts).getByTestId('handover-test-writer').textContent).toContain('4');
    expect(api.fetchReviewHandovers).toHaveBeenCalledWith('shop');
  });
});
