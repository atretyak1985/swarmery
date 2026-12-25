import { describe, expect, it } from 'vitest';
import { projectColorMap, projectTextColor } from './colors';

const lightness = (color: string): number => Number(/(\d+)%\)$/.exec(color)?.[1]);
const hue = (color: string): string | undefined => /^hsl\((\d+)/.exec(color)?.[1];

describe('projectTextColor', () => {
  const colors = [...projectColorMap(['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h']).values()];

  it('keeps the hue and only moves the lightness: darker on light, lighter on dark', () => {
    for (const color of colors) {
      if (!color.startsWith('hsl(')) continue;
      expect(hue(projectTextColor(color, 'light'))).toBe(hue(color));
      expect(lightness(projectTextColor(color, 'light'))).toBeLessThanOrEqual(lightness(color));
      expect(lightness(projectTextColor(color, 'dark'))).toBeGreaterThanOrEqual(lightness(color));
    }
  });

  it('settles: a colour that already reads is left alone', () => {
    const once = projectTextColor('hsl(48, 80%, 60%)', 'light');
    expect(once).not.toBe('hsl(48, 80%, 60%)');
    expect(projectTextColor(once, 'light')).toBe(once);
  });

  it('gives back what it cannot read', () => {
    expect(projectTextColor('var(--color-brand)', 'light')).toBe('var(--color-brand)');
  });
});
