// @vitest-environment jsdom
//
// A tick the daemon records in the plan's overlay leaves docUpdatedAt (the
// mirror file's mtime) as it was: the open page must still re-read the doc.

import { cleanup, render, screen, waitFor } from '../../test/render';
import { afterEach, expect, it, vi } from 'vitest';
import { planDocVersion, usePlanDoc } from './usePlanDoc';

const api = vi.hoisted(() => ({ fetchPlanDoc: vi.fn() }));
vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, fetchPlanDoc: api.fetchPlanDoc };
});

afterEach(cleanup);

const PHASE = {
  docUpdatedAt: '2026-12-26T17:56:05Z',
  checkboxesDone: 9,
  checkboxesTotal: 10,
  landOpen: 1,
  manualOpen: 0,
  runSessionUuid: 'run-1',
};

function Doc({ phase }: { phase: typeof PHASE }): JSX.Element {
  const [doc] = usePlanDoc(9, 'phase-6.md', planDocVersion(phase));
  return <p>{doc ?? 'loading'}</p>;
}

it('re-reads the doc when its criteria counts change under the same docUpdatedAt', async () => {
  api.fetchPlanDoc.mockResolvedValueOnce({ content: '- [ ] [LAND] merged' });
  api.fetchPlanDoc.mockResolvedValueOnce({ content: '- [x] [LAND] merged' });
  const { rerender } = render(<Doc phase={PHASE} />);
  await screen.findByText('- [ ] [LAND] merged');
  rerender(<Doc phase={{ ...PHASE, checkboxesDone: 10, landOpen: 0 }} />);
  await screen.findByText('- [x] [LAND] merged');
  rerender(<Doc phase={{ ...PHASE, checkboxesDone: 10, landOpen: 0 }} />);
  await waitFor(() => expect(api.fetchPlanDoc).toHaveBeenCalledTimes(2));
});
