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
