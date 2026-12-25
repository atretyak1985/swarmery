// Every palette, in both modes, against WCAG AA (4.5:1) for the text it sets at 11 to
// 13px. Read from index.css itself, so a re-tuned token is checked the moment it moves.
// A palette block layers on its mode's block, which layers on @theme (index.css).

import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';

const css = readFileSync(resolve(process.cwd(), 'src/index.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

/** The custom properties of the block that opens with `head`. */
function block(head: string): Record<string, string> {
  const start = css.indexOf(`${head} {`);
  if (start < 0) return {};
  const body = css.slice(start, css.indexOf('\n}', start));
  return Object.fromEntries([...body.matchAll(/--color-([\w-]+):\s*([^;]+);/g)].map((m) => [m[1] as string, (m[2] as string).trim()]));
}

const PALETTES = ['swarm', ...new Set([...css.matchAll(/\[data-palette='(\w+)'\]/g)].map((m) => m[1] as string))];
const MODES = ['dark', 'light'] as const;

function tokens(palette: string, mode: (typeof MODES)[number]): Record<string, string> {
  return {
    ...block('@theme'),
    ...(mode === 'light' ? block(":root[data-mode='light']") : {}),
    ...block(`:root[data-palette='${palette}']`),
    ...(mode === 'light' ? block(`:root[data-palette='${palette}'][data-mode='light']`) : {}),
  };
}

type Rgb = readonly [number, number, number];

function rgb(value: string, all: Record<string, string>): Rgb {
  const mix = /^color-mix\(in srgb, var\(--color-([\w-]+)\) (\d+)%, var\(--color-([\w-]+)\)\)$/.exec(value);
  if (mix !== null) {
    const [a, b, share] = [rgb(all[mix[1] as string] ?? '', all), rgb(all[mix[3] as string] ?? '', all), Number(mix[2]) / 100];
    return [0, 1, 2].map((i) => (a[i] ?? 0) * share + (b[i] ?? 0) * (1 - share)) as unknown as Rgb;
  }
  const hex = /^#([0-9a-f]{6})$/i.exec(value)?.[1];
  if (hex === undefined) throw new Error(`cannot read the colour "${value}"`);
  return [0, 2, 4].map((i) => Number.parseInt(hex.slice(i, i + 2), 16)) as unknown as Rgb;
}

function luminance(c: Rgb): number {
  const [r, g, b] = c.map((v) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  }) as unknown as Rgb;
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function ratio(text: string, ground: string, all: Record<string, string>): number {
  const [hi, lo] = [luminance(rgb(all[text] ?? '', all)), luminance(rgb(all[ground] ?? '', all))].sort((a, b) => b - a) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

const INKS = ['ink', 'ink-2', 'ink-3', 'ink-dim', 'ink-faint'];
const HUES = ['brand', 'amber', 'green', 'red'];

function failures(texts: string[], grounds: string[], all: Record<string, string>): string[] {
  return texts.flatMap((text) =>
    grounds.flatMap((ground) => {
      const r = ratio(text, ground, all);
      return r >= 4.5 ? [] : [`${text} on ${ground}: ${r.toFixed(2)}`];
    }),
  );
}

describe.each(PALETTES.flatMap((palette) => MODES.map((mode) => [palette, mode] as const)))('%s, %s', (palette, mode) => {
  const all = tokens(palette, mode);

  it('reads every ink on every surface it lands on', () => {
    expect(failures(INKS, ['bg', 'surface', 'surface2'], all)).toEqual([]);
  });

  it('reads the state words on the page and on a card', () => {
    expect(failures(HUES, ['bg', 'surface'], all)).toEqual([]);
  });

  it('reads the ask on its own amber card', () => {
    expect(failures(['ink-2', 'brand'], ['brand-bg'], all)).toEqual([]);
  });
});
