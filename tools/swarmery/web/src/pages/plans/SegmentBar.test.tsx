// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import type { EpicPhase } from '../../api/types';
import { cleanup, render } from '../../test/render';
import { runningShare, SegmentBar } from './SegmentBar';

afterEach(cleanup);

const phase = (done: number, total: number): EpicPhase => ({ checkboxesDone: done, checkboxesTotal: total }) as EpicPhase;

describe('SegmentBar', () => {
  it('never draws a phase under way as empty or finished', () => {
    expect(runningShare(phase(0, 9))).toBeGreaterThan(0);
    expect(runningShare(phase(9, 9))).toBeLessThan(1);
    expect(runningShare(phase(5, 10))).toBe(0.5);
    expect(runningShare(phase(0, 0))).toBe(0.5);
  });

  it('part-fills only a phase under way', () => {
    const { container } = render(<SegmentBar phase={phase(5, 10)} state="running" className="h-1" />);
    const fill = container.querySelector<HTMLElement>('[data-state="running"] > span');
    expect(fill?.style.width).toBe('50%');
    expect(fill?.className).toContain('bg-green');
    cleanup();
    const landed = render(<SegmentBar phase={phase(10, 10)} state="landed" className="h-1" />).container;
    expect(landed.querySelector('[data-state="landed"]')?.childElementCount).toBe(0);
  });
});
