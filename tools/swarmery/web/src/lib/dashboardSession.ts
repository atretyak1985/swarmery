// The dashboard session: the token the daemon asks for on every browser write
// and on every WebSocket upgrade.
//
// How the page gets one: `swarmery open` (or "Open dashboard" in the notch
// menu) opens the dashboard as `<base>/<path>#swarmery-unlock=<ticket>`, a
// short-lived ticket signed with the link token. On boot, and on every later
// hash change (the URL opened in a tab already on the dashboard), the page
// reads that fragment, strips it from the address bar at once (a reload or a copied URL
// never carries it), and trades it for a session token at
// POST /api/session/unlock. The token lives in localStorage, with an
// in-memory copy for a browser whose storage throws.
//
// This module is also the ONE place the app calls `fetch`: `apiFetch` adds the
// session header to every write and reports a `dashboard_locked` answer to
// whoever subscribed with `onDashboardLocked` (the global banner). A source
// scan test (dashboardSession.test.ts) fails on a `fetch` anywhere else.
// The one read that carries the session header is the GET /api/session probe
// (verifyStoredSession), which asks whether a stored session is still alive.

import { desktopDashboardLocked, isDesktop } from './desktopBridge';

export const SESSION_HEADER = 'X-Swarmery-Session';
export const SESSION_STORAGE_KEY = 'swarmery.session';
export const UNLOCK_FRAGMENT_KEY = 'swarmery-unlock';
export const UNLOCK_PATH = '/api/session/unlock';
/** The base WebSocket subprotocol every dashboard socket offers. */
export const WS_PROTOCOL = 'swarmery.v1';
const WS_SESSION_PREFIX = 'swarmery.session.';
const LOCKED_CODE = 'dashboard_locked';

/** The token when storage is unavailable, and a mirror of it otherwise. */
let memoryToken: string | null = null;

/** The session token, or null when this browser has not been unlocked. */
export function getSession(): string | null {
  try {
    const stored = window.localStorage.getItem(SESSION_STORAGE_KEY);
    if (stored !== null && stored !== '') return stored;
  } catch {
    // Storage blocked (private window, site data off): fall back to memory.
  }
  return memoryToken;
}

function setSession(token: string | null): void {
  memoryToken = token;
  try {
    if (token === null) window.localStorage.removeItem(SESSION_STORAGE_KEY);
    else window.localStorage.setItem(SESSION_STORAGE_KEY, token);
  } catch {
    // Storage blocked: the in-memory copy serves this tab.
  }
}

type LockedListener = () => void;
const lockedListeners = new Set<LockedListener>();
/** Whether the locked notice is up: raised by a refusal, lowered by a dismiss.
 * Module state, so the notice survives a switch between the two shells. */
let lockedNotice = false;

/** Subscribe to changes of the locked notice (useSyncExternalStore shape).
 * Returns the unsubscribe function. */
export function onDashboardLocked(listener: LockedListener): () => void {
  lockedListeners.add(listener);
  return () => {
    lockedListeners.delete(listener);
  };
}

/** True while the daemon's last refusal has not been dismissed. */
export function isLockedNoticeShown(): boolean {
  return lockedNotice;
}

/** Hide the locked notice until the next refusal. */
export function dismissLockedNotice(): void {
  lockedNotice = false;
  notifyLocked();
}

function notifyLocked(): void {
  for (const listener of lockedListeners) listener();
}

function emitLocked(): void {
  // Inside the desktop app there is no banner: the shell unlocks the page
  // itself with a fresh fragment (plan 097-desktop-app, D-8, AD-5).
  if (isDesktop()) {
    desktopDashboardLocked();
    return;
  }
  lockedNotice = true;
  notifyLocked();
}

/** The ticket in a location hash (`#swarmery-unlock=<ticket>`), or null. */
export function readUnlockTicket(hash: string): string | null {
  const raw = hash.startsWith('#') ? hash.slice(1) : hash;
  if (!raw.includes(`${UNLOCK_FRAGMENT_KEY}=`)) return null;
  const ticket = new URLSearchParams(raw).get(UNLOCK_FRAGMENT_KEY);
  return ticket !== null && ticket !== '' ? ticket : null;
}

/**
 * Consume an unlock fragment, if the page was opened with one. The fragment is
 * stripped synchronously, before the first await — call this before the router
 * reads the location. Resolves once the exchange is over; never rejects (a
 * failed unlock leaves the page locked and the banner explains on the next
 * refused write).
 */
export function consumeUnlockFragment(): Promise<void> {
  const ticket = readUnlockTicket(window.location.hash);
  if (ticket === null) return Promise.resolve();
  const { pathname, search } = window.location;
  window.history.replaceState(window.history.state, '', `${pathname}${search}`);
  return exchangeTicket(ticket);
}

/**
 * Keep consuming unlock fragments after boot. Opening the unlock URL in a tab
 * that already shows the dashboard is a same-document hash navigation: no
 * reload, so the boot-time consumeUnlockFragment never sees it. A `hashchange`
 * runs the same path (strip, exchange, store; a successful unlock lowers the
 * locked notice). Any other hash change is ignored. Returns the unsubscribe
 * function.
 */
export function watchUnlockFragment(): () => void {
  const onHashChange = (): void => {
    void consumeUnlockFragment();
  };
  window.addEventListener('hashchange', onHashChange);
  return () => window.removeEventListener('hashchange', onHashChange);
}

/**
 * Notice a session another tab of this browser stored. The banner's Unlock
 * button (and `swarmery open` typed while this tab is up) unlocks in a NEW
 * tab; localStorage is shared, so this tab is unlocked too and only has to
 * stop saying it is not. Returns the unsubscribe function.
 */
export function watchSessionStorage(): () => void {
  const onStorage = (e: StorageEvent): void => {
    if (e.key !== SESSION_STORAGE_KEY || e.newValue === null || e.newValue === '') return;
    memoryToken = e.newValue;
    if (lockedNotice) dismissLockedNotice();
  };
  window.addEventListener('storage', onStorage);
  return () => window.removeEventListener('storage', onStorage);
}

export const OPEN_PATH = '/api/session/open';

/** How a request to open an unlocked dashboard ended. */
export type UnlockRequestResult = 'opened' | 'cooldown' | 'failed';

/**
 * Ask the daemon to open an unlocked dashboard in the default browser — what
 * `swarmery open` does. The page gets no ticket and no session back: the new
 * tab redeems its own, and this one learns through watchSessionStorage.
 * Never rejects.
 */
export async function requestUnlock(): Promise<UnlockRequestResult> {
  try {
    const res = await fetch(OPEN_PATH, { method: 'POST' });
    if (res.ok) return 'opened';
    return res.status === 429 ? 'cooldown' : 'failed';
  } catch {
    return 'failed';
  }
}

/** The first render waits on the exchange; a daemon that never answers must
 * not hold the page blank. */
const UNLOCK_TIMEOUT_MS = 5_000;

async function exchangeTicket(ticket: string): Promise<void> {
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), UNLOCK_TIMEOUT_MS);
  try {
    const res = await fetch(UNLOCK_PATH, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ticket }),
      signal: abort.signal,
    });
    if (!res.ok) return;
    const body = (await res.json()) as { session?: unknown };
    if (typeof body.session !== 'string' || body.session === '') return;
    setSession(body.session);
    // Unlocked: the notice a refusal raised no longer applies.
    if (lockedNotice) dismissLockedNotice();
  } catch {
    // Daemon unreachable, timed out, or a malformed answer: stay locked.
  } finally {
    clearTimeout(timer);
  }
}

/** The subprotocols a dashboard WebSocket offers: the session rides as the
 * second one (a browser cannot set headers on an upgrade). */
export function wsProtocols(): string[] {
  const token = getSession();
  return token === null ? [WS_PROTOCOL] : [WS_PROTOCOL, `${WS_SESSION_PREFIX}${token}`];
}

/**
 * A socket closed before it ever opened.
 *
 * With no session to offer it was refused for want of one: the first refusal
 * of a streak (`firstOfStreak`, the default) says so through the locked
 * banner; a retry of the same streak stays quiet.
 *
 * With a session stored the refusal is ambiguous — a daemon restart, or a
 * session the daemon no longer accepts (a rotated link token) — so the page
 * asks GET /api/session (see verifyStoredSession) and drops the session only
 * when the daemon says it is dead.
 */
export function reportSocketRefused(firstOfStreak = true): void {
  if (getSession() !== null) {
    void verifyStoredSession();
    return;
  }
  if (firstOfStreak) emitLocked();
}

export const SESSION_CHECK_PATH = '/api/session';

/** The one probe in flight, shared by every concurrent caller. */
let probe: Promise<void> | null = null;

/**
 * Ask the daemon whether the stored session still verifies. This is the ONE
 * read that carries the session header: apiFetch never sends it on a GET, so
 * the probe builds its own request instead of going through apiFetch. Called
 * once at boot (main.tsx) and whenever a socket is refused while a session is
 * stored.
 *
 *   204                        the session is good: nothing changes
 *   401 {code:dashboard_locked} the session is dead: drop it, raise the banner
 *   anything else, or no answer the daemon is down or older: nothing changes
 *
 * A session replaced while the probe ran (a fresh unlock) is kept: only the
 * token that was asked about can be dropped. Never rejects.
 */
export function verifyStoredSession(): Promise<void> {
  if (probe !== null) return probe;
  const token = getSession();
  if (token === null) return Promise.resolve();
  const current = probeSession(token).finally(() => {
    if (probe === current) probe = null;
  });
  probe = current;
  return current;
}

async function probeSession(token: string): Promise<void> {
  let res: Response;
  try {
    res = await fetch(SESSION_CHECK_PATH, {
      method: 'GET',
      headers: { [SESSION_HEADER]: token },
      cache: 'no-store',
    });
  } catch {
    return; // Daemon unreachable: a restart is not a lock.
  }
  if (res.status !== 401) return;
  try {
    const body = (await res.json()) as { code?: unknown };
    if (body.code !== LOCKED_CODE) return;
  } catch {
    return;
  }
  if (getSession() !== token) return;
  setSession(null);
  emitLocked();
}

function methodOf(input: RequestInfo | URL, init: RequestInit | undefined): string {
  if (init?.method !== undefined) return init.method.toUpperCase();
  if (typeof Request !== 'undefined' && input instanceof Request) return input.method.toUpperCase();
  return 'GET';
}

function withSessionHeader(headers: HeadersInit | undefined, token: string): HeadersInit {
  if (headers === undefined) return { [SESSION_HEADER]: token };
  if (headers instanceof Headers) {
    const copy = new Headers(headers);
    copy.set(SESSION_HEADER, token);
    return copy;
  }
  if (Array.isArray(headers)) return [...headers, [SESSION_HEADER, token]];
  return { ...headers, [SESSION_HEADER]: token };
}

async function noteIfLocked(res: Response): Promise<void> {
  try {
    const body = (await res.json()) as { code?: unknown };
    if (body.code !== LOCKED_CODE) return;
  } catch {
    return;
  }
  // The daemon refused the token we sent (or there was none): drop it, so the
  // sockets stop offering a dead session.
  setSession(null);
  emitLocked();
}

/**
 * `fetch` for the dashboard API. Reads pass through untouched; a write
 * (anything but GET/HEAD) carries the session header when the page has one,
 * and a 401 `dashboard_locked` answer raises the locked banner. The caller
 * still receives the response and handles its error as before.
 */
export function apiFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const method = methodOf(input, init);
  if (method === 'GET' || method === 'HEAD') {
    return init === undefined ? fetch(input) : fetch(input, init);
  }
  const token = getSession();
  const base = init?.headers ?? (input instanceof Request ? input.headers : undefined);
  const sent = token === null ? init : { ...init, headers: withSessionHeader(base, token) };
  return fetch(input, sent).then((res) => {
    if (res.status === 401 && typeof res.clone === 'function') void noteIfLocked(res.clone());
    return res;
  });
}

/**
 * `fetch` for a read the daemon answers the operator alone (the routes behind
 * requireDashboardSession, where a GET needs the session too): the session
 * header rides along when the page has one, and a 401 `dashboard_locked`
 * answer raises the locked banner.
 */
export function operatorRead(input: string): Promise<Response> {
  const token = getSession();
  const init: RequestInit | undefined = token === null ? undefined : { headers: { [SESSION_HEADER]: token } };
  return (init === undefined ? fetch(input) : fetch(input, init)).then((res) => {
    if (res.status === 401 && typeof res.clone === 'function') void noteIfLocked(res.clone());
    return res;
  });
}

/** Test-only: forget the in-memory token and lower the locked notice. */
export function resetDashboardSessionForTests(): void {
  memoryToken = null;
  probe = null;
  dismissLockedNotice();
}
