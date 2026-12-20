// "відкласти на 1 год" (plan 097 phase 4): hides one blocking episode in this
// browser for an hour, the same mechanism as the reply Dismiss (lib/needsYou
// dismissKey / useNeedsYou) but on its own clock instead of forever — the item
// is back the moment that clock runs out, dismissed or not.
//
// Pure logic, no React: the page wires it through useState + localStorage the
// same way useNeedsYou wires dismissals.

const STORAGE_KEY = 'swarmery.needsYou.snoozed';
export const SNOOZE_MS = 60 * 60_000;

function load(): Record<string, number> {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (raw === null) return {};
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null) return {};
    const out: Record<string, number> = {};
    for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
      if (typeof value === 'number' && Number.isFinite(value)) out[key] = value;
    }
    return out;
  } catch {
    return {};
  }
}

function save(entries: Record<string, number>): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(entries));
  } catch {
    // storage disabled — the snooze holds until the next read only
  }
}

/** Hides `key` until `nowMs + SNOOZE_MS`. */
export function snoozeItem(key: string, nowMs: number): void {
  const entries = load();
  entries[key] = nowMs + SNOOZE_MS;
  save(entries);
}

/** Whether `key` is still hidden at `nowMs`. An expired entry reads as not
 *  snoozed but is left on disk — snoozeKeys below is what prunes it. */
export function isSnoozed(key: string, nowMs: number): boolean {
  const until = load()[key];
  return until !== undefined && until > nowMs;
}

/** Every key still snoozed at `nowMs`, pruning the rest from storage so the
 *  set does not grow without bound. */
export function snoozedKeys(nowMs: number): ReadonlySet<string> {
  const entries = load();
  const kept: Record<string, number> = {};
  const out = new Set<string>();
  for (const [key, until] of Object.entries(entries)) {
    if (until > nowMs) {
      kept[key] = until;
      out.add(key);
    }
  }
  if (Object.keys(kept).length !== Object.keys(entries).length) save(kept);
  return out;
}
