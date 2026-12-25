// Stable per-project accent color (Redesign rails/rows): hashed by slug so a
// project keeps its color across screens and reloads.
//
// Projects are told apart by HUE FAMILY, not by a step along one wheel: an even
// spread over a couple of dozen projects puts neighbours ten degrees apart, and
// the list reads as one gradient. So the colors come from a short categorical
// palette — red, green, yellow, blue, … — ordered so that every entry sits far
// from the one before it. Past one lap of the palette the same hues come back
// in a second and third shade, which is still a clear step from their
// neighbours in the list.
//
// Red and green are in on purpose: a project dot is an identity mark beside a
// name, never a status light, and leaving them out is what collapsed the
// palette into shades of one color.
//
// Saturation and lightness are pinned so nothing lands on gray/white (reserved
// for neutral/done text). These are the mark's colors: a dot, a tile, a chart line.
// A NAME set in its project's color goes through projectTextColor, because one
// lightness cannot read on both a dark and a light page.
const PALETTE_HUES: readonly number[] = [
  2, // red
  135, // green
  48, // yellow
  215, // blue
  26, // orange
  272, // violet
  186, // cyan
  328, // pink
  88, // lime
  240, // indigo
  164, // teal
  300, // magenta
];

// Shade laps: the base palette, then a lighter and softer one, then a deeper one.
const SHADES: ReadonlyArray<readonly [saturation: number, lightness: number]> = [
  [74, 62],
  [58, 76],
  [62, 50],
];

function paletteColor(index: number): string {
  const hue = PALETTE_HUES[index % PALETTE_HUES.length] ?? 0;
  const [saturation, lightness] = SHADES[Math.floor(index / PALETTE_HUES.length) % SHADES.length] ?? [74, 62];
  return `hsl(${hue}, ${saturation}%, ${lightness}%)`;
}

// Avalanche hash (xmur3-style). The old `hash * 31 + char` mixed poorly, so
// unrelated slugs clustered into the same narrow hue band (most projects came
// out purple). This spreads slugs evenly across the wheel.
function hashSlug(slug: string): number {
  let hash = 1779033703 ^ slug.length;
  for (let i = 0; i < slug.length; i += 1) {
    hash = Math.imul(hash ^ slug.charCodeAt(i), 3432918353);
    hash = (hash << 13) | (hash >>> 19);
  }
  hash = Math.imul(hash ^ (hash >>> 16), 2246822507);
  hash = Math.imul(hash ^ (hash >>> 13), 3266489909);
  return (hash ^ (hash >>> 16)) >>> 0;
}

// Stand-alone color for a single slug (used where the full project list isn't
// available). Stable per slug, but two unrelated slugs can still share a color.
export function projectColor(slug: string): string {
  return paletteColor(hashSlug(slug) % (PALETTE_HUES.length * SHADES.length));
}

// Guaranteed-distinct colors for a *known* set of slugs (up to the palette's
// 36 hue-and-shade pairs; past that they repeat): each project takes the next
// palette entry, so neighbours in a sorted project list always contrast.
// Slugs are sorted first, so a project's color is stable for a given set and
// only shifts when the set's membership changes. Prefer this wherever the whole
// project list is in hand (e.g. the project switcher).
export function projectColorMap(slugs: readonly string[]): Map<string, string> {
  const ordered = [...new Set(slugs)].sort((a, b) => a.localeCompare(b));
  const map = new Map<string, string>();
  for (const [i, slug] of ordered.entries()) {
    map.set(slug, paletteColor(i));
  }
  return map;
}

/** 4.5:1 is WCAG AA for text; a little over it, so rounding never lands under. */
const TEXT_CONTRAST = 4.6;
// The raised surface hardest to read on, over every palette of a mode (index.css
// --color-surface2): the darkest light one, the lightest dark one. A name that reads
// there reads on every card and page, so the palette need not be known here.
const HARDEST_GROUND = { light: '#dce8f0', dark: '#28201c' } as const;

type Rgb = readonly [number, number, number];

function hslToRgb(h: number, s: number, l: number): Rgb {
  const sat = s / 100;
  const light = l / 100;
  const a = sat * Math.min(light, 1 - light);
  const channel = (n: number): number => {
    const k = (n + h / 30) % 12;
    return Math.round((light - a * Math.max(-1, Math.min(k - 3, 9 - k, 1))) * 255);
  };
  return [channel(0), channel(8), channel(4)];
}

function hexToRgb(hex: string): Rgb {
  const at = (i: number): number => Number.parseInt(hex.slice(i, i + 2), 16);
  return [at(1), at(3), at(5)];
}

function luminance(rgb: Rgb): number {
  const [r, g, b] = rgb.map((v) => {
    const c = v / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  }) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG contrast ratio, 1–21. */
export function contrastRatio(a: Rgb, b: Rgb): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

/** The project's color as text in a mode: the same hue, its lightness moved only as
 * far as reading needs. Anything that is not one of ours comes back untouched. */
export function projectTextColor(color: string, mode: 'light' | 'dark'): string {
  const match = /^hsl\((\d+), (\d+)%, (\d+)%\)$/.exec(color);
  if (match === null) return color;
  const [hue, saturation, start] = match.slice(1).map(Number) as [number, number, number];
  const ground = hexToRgb(HARDEST_GROUND[mode]);
  const step = mode === 'light' ? -1 : 1;
  let lightness = start;
  while (
    lightness > 0 &&
    lightness < 100 &&
    contrastRatio(hslToRgb(hue, saturation, lightness), ground) < TEXT_CONTRAST
  ) {
    lightness += step;
  }
  return `hsl(${hue}, ${saturation}%, ${lightness}%)`;
}
