// Matches a phase's forecast `files` globs against the files its run actually
// changed (api/phasereport's fetchPhaseFiles), for the Forecast and actual
// tab's files row and file list (plan phase 5, D-5). Glob rules mirror the
// phase doc's own forecast `files` list: `*` matches within one path segment,
// `**` matches across segments, and a glob with no wildcard matches only that
// exact path. Pure — no fetch, no React — so every rule is unit-tested.

export type ForecastFileStatus = 'planned-changed' | 'planned-untouched' | 'unplanned';

export interface ForecastFileRow {
  path: string;
  status: ForecastFileStatus;
}

const GLOB_SPECIAL = /[.+^${}()|[\]\\]/;

/** `pattern` (one forecast `files` entry) → a RegExp matching the whole path. */
function globToRegExp(pattern: string): RegExp {
  let out = '';
  for (let i = 0; i < pattern.length; i++) {
    const c = pattern[i] ?? '';
    if (c === '*') {
      if (pattern[i + 1] === '*') {
        out += '.*';
        i++; // consume the second *
      } else {
        out += '[^/]*';
      }
    } else if (GLOB_SPECIAL.test(c)) {
      out += `\\${c}`;
    } else {
      out += c;
    }
  }
  return new RegExp(`^${out}$`);
}

/** Whether `pattern` matches `path` under the rules above. */
export function globMatches(pattern: string, path: string): boolean {
  return globToRegExp(pattern).test(path);
}

/** Classify every changed path against the forecast's globs (planned-changed
 *  when some glob matches it, unplanned otherwise), then list every glob that
 *  matched nothing as planned-untouched, keyed by the glob itself — there is
 *  no changed path to key it by. Order: changed paths in their given order,
 *  then untouched globs in their given order. */
export function classifyForecastFiles(plannedGlobs: readonly string[], changedPaths: readonly string[]): ForecastFileRow[] {
  const rows: ForecastFileRow[] = [];
  const matchedGlobs = new Set<string>();
  for (const path of changedPaths) {
    const glob = plannedGlobs.find((g) => globMatches(g, path));
    if (glob !== undefined) matchedGlobs.add(glob);
    rows.push({ path, status: glob === undefined ? 'unplanned' : 'planned-changed' });
  }
  for (const glob of plannedGlobs) {
    if (!matchedGlobs.has(glob)) rows.push({ path: glob, status: 'planned-untouched' });
  }
  return rows;
}

/** The Forecast tab's «Файли: план проти змін» rows (plan 001 phase 13,
 *  mockup tab-forecast.png): every planned glob in its given order — changed
 *  when some changed path matches it, untouched otherwise — then every changed
 *  path no glob planned. Unlike classifyForecastFiles it names a planned glob
 *  once, not each file under it, as the mockup does. */
export function planVsChangeRows(plannedGlobs: readonly string[], changedPaths: readonly string[]): ForecastFileRow[] {
  const planned: ForecastFileRow[] = plannedGlobs.map((glob) => ({
    path: glob,
    status: changedPaths.some((p) => globMatches(glob, p)) ? 'planned-changed' : 'planned-untouched',
  }));
  const unplanned: ForecastFileRow[] = changedPaths
    .filter((p) => !plannedGlobs.some((g) => globMatches(g, p)))
    .map((path) => ({ path, status: 'unplanned' }));
  return [...planned, ...unplanned];
}

/** The path-like words of a forecast risk (`internal/planstate`,
 *  `workspace/plans/{YYYY}/…`), cut at the first wildcard or placeholder. */
function riskPaths(risk: string): string[] {
  return risk
    .split(/[\s,;:()'"`]+/)
    .filter((w) => w.includes('/'))
    .map((w) => w.replace(/[{*…].*$/, '').replace(/[./]+$/, ''))
    .filter((w) => w.length > 0 && w.includes('/'));
}

/** Whether a changed path sits at or under a path the risk text names — the
 *  risks card's «зачеплено» (touched) status. A risk naming no path is never
 *  touched: nothing ties it to a file. */
export function riskTouched(risk: string, changedPaths: readonly string[]): boolean {
  const paths = riskPaths(risk);
  return paths.some((rp) => changedPaths.some((p) => p === rp || p.startsWith(`${rp}/`)));
}

/** The forecast areas the changed files fall under — what «areas changed»
 *  reads while a run is unscored (a scored run's own `actualAreas` wins).
 *  Shared by the Overview's forecast card and the Forecast tab's table, so the
 *  two never disagree. */
export function areasTouched(areas: readonly string[], changed: readonly string[]): string[] {
  return areas.filter((a) => changed.some((p) => p === a || p.startsWith(`${a}/`)));
}
