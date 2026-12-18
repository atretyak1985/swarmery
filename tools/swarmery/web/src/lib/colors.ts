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
// for neutral/done text) and every color reads on the dark background.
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
