// The projects open as tabs above the page (components/ProjectTabs.tsx), like an
// IDE's window tabs. Opening a project by any road adds its tab at the end; the tab
// remembers where in the project the operator was, so switching back returns there.
//
// An external store like lib/panels.ts: the workspace shell writes it, and both
// shells show it. It survives a reload through localStorage; storage can be blocked,
// so every read and write is guarded and the in-memory value stays the truth.

import { useSyncExternalStore } from 'react';

const STORAGE_KEY = 'swarmery.projectTabs';

export interface ProjectTab {
  /** The DB path slug (projectSlug.ts), the identity whatever form the URL used. */
  readonly slug: string;
  /** Path and query last shown in the project: where the tab leads. */
  readonly path: string;
}

function isTab(value: unknown): value is ProjectTab {
  if (typeof value !== 'object' || value === null) return false;
  const { slug, path } = value as Partial<ProjectTab>;
  return typeof slug === 'string' && slug !== '' && typeof path === 'string' && path.startsWith('/p/');
}

function readTabs(): readonly ProjectTab[] {
  try {
    const stored: unknown = JSON.parse(window.localStorage.getItem(STORAGE_KEY) ?? '[]');
    return Array.isArray(stored) ? stored.filter(isTab) : [];
  } catch {
    return [];
  }
}

let tabs = readTabs();
const listeners = new Set<() => void>();

function update(next: readonly ProjectTab[]): void {
  tabs = next;
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(tabs));
  } catch {
    // Blocked storage: the tabs work, they are just forgotten on reload.
  }
  for (const listener of listeners) listener();
}

/** Opens the project's tab, or moves an open one to where the project is now. */
export function visitProjectTab(slug: string, path: string): void {
  const open = tabs.find((tab) => tab.slug === slug);
  if (open === undefined) update([...tabs, { slug, path }]);
  else if (open.path !== path) update(tabs.map((tab) => (tab === open ? { slug, path } : tab)));
}

export function closeProjectTab(slug: string): void {
  if (tabs.some((tab) => tab.slug === slug)) update(tabs.filter((tab) => tab.slug !== slug));
}

/** Re-reads storage, for a test that seeds it after this module loaded. */
export function reloadProjectTabs(): void {
  tabs = readTabs();
  for (const listener of listeners) listener();
}

export function useProjectTabs(): readonly ProjectTab[] {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    () => tabs,
  );
}
