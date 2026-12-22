// A window opened before a daemon upgrade still runs the previous build, and
// its lazy pages name chunk files the new daemon no longer has. Opening such a
// page fails until the document itself is loaded again.

const RELOADED_AT_KEY = 'swarmery.staleBuildReloadAt';

/** A chunk still missing this soon after a reload is not a stale build. */
const RETRY_AFTER_MS = 30_000;

/** What each engine says when a lazy chunk cannot be loaded. */
const CHUNK_LOAD_ERROR =
  /dynamically imported module|importing a module script failed|is not a valid javascript mime type|unable to preload css/i;

export function isChunkLoadError(error: unknown): boolean {
  return error instanceof Error && CHUNK_LOAD_ERROR.test(error.message);
}

/** Reloads the page when `error` is a missing chunk, at most once per
 * RETRY_AFTER_MS. Returns whether it reloaded. */
export function reloadForStaleBuild(
  error: unknown,
  now: number = Date.now(),
  reload: () => void = () => window.location.reload(),
): boolean {
  if (!isChunkLoadError(error)) return false;
  try {
    const last = Number(sessionStorage.getItem(RELOADED_AT_KEY) ?? 0);
    if (now - last < RETRY_AFTER_MS) return false;
    sessionStorage.setItem(RELOADED_AT_KEY, String(now));
  } catch {
    // Without storage nothing would stop a reload loop.
    return false;
  }
  reload();
  return true;
}
