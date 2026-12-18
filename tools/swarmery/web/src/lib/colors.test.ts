// Project colors: a categorical palette, so a project list never reads as one
// gradient.

import { describe, expect, it } from 'vitest';
import { projectColor, projectColorMap } from './colors';

function hueOf(color: string): number {
  const match = /^hsl\((\d+), \d+%, \d+%\)$/.exec(color);
  if (match === null) throw new Error(`not an hsl color: ${color}`);
  return Number(match[1]);
}

/** Distance between two hues around the wheel, 0–180. */
function hueGap(a: number, b: number): number {
  const d = Math.abs(a - b) % 360;
  return d > 180 ? 360 - d : d;
}

const slugs = Array.from({ length: 24 }, (_, i) => `project-${String(i).padStart(2, '0')}`);

describe('projectColorMap', () => {
  it('gives every project of a two-dozen workspace its own color', () => {
    const colors = [...projectColorMap(slugs).values()];
    expect(new Set(colors).size).toBe(slugs.length);
  });

  it('keeps neighbours in the sorted list far apart in hue', () => {
    const hues = [...projectColorMap(slugs).values()].map(hueOf);
    for (let i = 1; i < hues.length; i += 1) {
      expect(hueGap(hues[i - 1] ?? 0, hues[i] ?? 0)).toBeGreaterThanOrEqual(60);
    }
  });

  it('starts with red, green and yellow', () => {
    const [first, second, third] = [...projectColorMap(slugs).values()].map(hueOf);
    expect([first, second, third]).toEqual([2, 135, 48]);
  });

  it('is stable for a set whatever order the slugs arrive in', () => {
    const reversed = projectColorMap([...slugs].reverse());
    for (const [slug, color] of projectColorMap(slugs)) expect(reversed.get(slug)).toBe(color);
  });
});

describe('projectColor', () => {
  it('is stable per slug and comes from the palette', () => {
    expect(projectColor('shop')).toBe(projectColor('shop'));
    expect(projectColor('shop')).toMatch(/^hsl\(\d+, \d+%, \d+%\)$/);
  });
});
