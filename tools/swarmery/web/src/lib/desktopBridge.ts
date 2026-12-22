// The bridge between the dashboard and the swarmery desktop app (plan
// specs/097-desktop-app, contracts/desktop-bridge.md, AD-4).
//
// Inside the app the shell injects a global object into the page; in a
// browser there is none, every function here is a no-op and `isDesktop()` is
// false, so the dashboard in a browser behaves exactly as before. This is the
// ONE file in src/ that names that object (desktopBridge.test.ts scans for it).
//
// What crosses the bridge: notifications (show / take down), the "dashboard
// locked" signal, the UI language, and one event back — `navigate` to an
// in-app route. Never a ticket, a session token or the link token: the shell
// hands a fresh ticket to the page only as an URL fragment, which
// dashboardSession.ts redeems the usual way.

/** The bridge version this SPA speaks; the daemon announces the same number
 * as `desktopBridge` in /api/health (internal/api/health.go, a Go test keeps
 * the two equal). */
export const DESKTOP_BRIDGE_VERSION = 1;

/** The event the shell sends to move the page to a route. */
export const NAVIGATE_EVENT = 'swarmery://navigate';

interface ShellGlobal {
  core: { invoke: (cmd: string, args?: Record<string, unknown>) => Promise<unknown> };
  event: { listen: (event: string, cb: (e: { payload: unknown }) => void) => Promise<() => void> };
}

function shell(): ShellGlobal | null {
  if (typeof window === 'undefined') return null;
  const g = (window as unknown as { __TAURI__?: Partial<ShellGlobal> }).__TAURI__;
  if (g === undefined || g === null) return null;
  if (typeof g.core?.invoke !== 'function' || typeof g.event?.listen !== 'function') return null;
  return g as ShellGlobal;
}

/** True when the page runs inside the desktop app. */
export function isDesktop(): boolean {
  return shell() !== null;
}

const TAG = /^[A-Za-z0-9:_-]{1,128}$/;

/** The same route rule the shell checks (core/src/bridge.rs valid_route). */
export function isAppRoute(route: string): boolean {
  if (route.length === 0 || route.length > 512 || !route.startsWith('/')) return false;
  if (route[1] === '/' || route[1] === '\\') return false;
  if (route.includes('\\') || route.includes('://')) return false;
  for (let i = 0; i < route.length; i++) {
    const c = route.charCodeAt(i);
    if (c < 0x20 || c === 0x7f) return false;
  }
  return true;
}

function clip(s: string, max: number): string {
  return Array.from(s).slice(0, max).join('');
}

function send(cmd: string, args?: Record<string, unknown>): void {
  const g = shell();
  if (g === null) return;
  void g.core.invoke(cmd, args).catch(() => {
    // The shell refused or is gone: nothing the page can do.
  });
}

export interface DesktopNotification {
  tag: string;
  title: string;
  body: string;
  route: string;
}

/** Show a system notification through the app. Returns false (and sends
 * nothing) in a browser or for a message the shell would refuse. */
export function desktopNotify(n: DesktopNotification): boolean {
  if (shell() === null) return false;
  const title = clip(n.title, 200);
  if (!TAG.test(n.tag) || title.length === 0 || !isAppRoute(n.route)) return false;
  send('notify', { tag: n.tag, title, body: clip(n.body, 500), route: n.route });
  return true;
}

/** Take down the notification with `tag`, if it is still shown. */
export function desktopCloseNotification(tag: string): void {
  if (TAG.test(tag)) send('close_notification', { tag });
}

/** The page's session stopped working: the shell unlocks it again (AD-5). */
export function desktopDashboardLocked(): void {
  send('dashboard_locked');
}

/** Tell the shell the UI language, for its own screens and tray menu. */
export function desktopSetLocale(locale: string): void {
  if (locale === 'en' || locale === 'uk') send('set_locale', { locale });
}

/** Class on <html> while the page runs under the window's title bar; index.css
 * keeps the room for the window buttons on it. */
export const TITLEBAR_CLASS = 'desktop-titlebar';

/** Ask the shell to let the page under the window's title bar (macOS). Only a
 * shell that did it answers true; a browser, Windows and an older app keep the
 * layout as it is. */
export async function desktopOverlayTitlebar(): Promise<void> {
  const g = shell();
  if (g === null) return;
  try {
    if ((await g.core.invoke('overlay_titlebar')) === true) {
      document.documentElement.classList.add(TITLEBAR_CLASS);
    }
  } catch {
    // An app without this command: the system title bar stays.
  }
}

/** Follow the shell's `navigate` events (a tray or notification click).
 * Returns the unsubscribe function; a no-op in a browser. */
export function onDesktopNavigate(go: (route: string) => void): () => void {
  const g = shell();
  if (g === null) return () => {};
  let unlisten: (() => void) | null = null;
  let stopped = false;
  void g.event
    .listen(NAVIGATE_EVENT, (e) => {
      const route = (e.payload as { route?: unknown } | null)?.route;
      if (typeof route === 'string' && isAppRoute(route)) go(route);
    })
    .then((u) => {
      if (stopped) u();
      else unlisten = u;
    })
    .catch(() => {});
  return () => {
    stopped = true;
    if (unlisten !== null) unlisten();
  };
}
