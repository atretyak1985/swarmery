// Files mode's state: the plan dir listing, and the open tabs.
//
// The open tabs `{open, active}` live in sessionStorage under
// `swarmery.planFiles.<source.key>`, so leaving Files mode (back to Phases),
// a remount, or a reload keeps them. The ACTIVE file is the caller's
// `activePath` (the URL, on the plan page): this hook never holds it apart
// from the store, it only
//   - adds `activePath` to the open tabs when it is not there yet;
//   - with no `activePath`, asks for the stored active tab back — or, the very
//     first time a source is opened (nothing stored), for its README.md (else
//     its first file) once the listing is in;
//   - on a tab's close, hands the active tab to a neighbour.
// Closing the last tab stores `{open: [], active: null}`: that is a choice, and
// the README is not re-opened over it.

import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { closeTab, openTab } from '../../code/FileTabs';
import type { PlanFileEntry, PlanFilesSource } from './planFilesSource';

export interface PlanFilesTabs {
  open: string[];
  active: string | null;
}

export const PLAN_FILES_STORAGE_PREFIX = 'swarmery.planFiles.';

function readTabs(key: string): PlanFilesTabs | null {
  try {
    const raw = window.sessionStorage.getItem(PLAN_FILES_STORAGE_PREFIX + key);
    if (raw === null) return null;
    const v = JSON.parse(raw) as Partial<PlanFilesTabs> | null;
    const open = Array.isArray(v?.open) ? v.open.filter((p): p is string => typeof p === 'string' && p !== '') : [];
    const active = typeof v?.active === 'string' && open.includes(v.active) ? v.active : null;
    return { open, active };
  } catch {
    return null;
  }
}

function writeTabs(key: string, tabs: PlanFilesTabs): void {
  try {
    window.sessionStorage.setItem(PLAN_FILES_STORAGE_PREFIX + key, JSON.stringify(tabs));
  } catch {
    // Blocked storage: the tabs still work, they just do not survive a remount.
  }
}

export type PlanFilesList =
  | { state: 'loading' }
  | { state: 'error'; error: string }
  | { state: 'ready'; files: PlanFileEntry[]; truncated: boolean };

export interface UsePlanFiles {
  list: PlanFilesList;
  reload: () => void;
  /** The open tabs, in opening order; always holds `activePath`. */
  open: string[];
  /** A tree click or a tab click: make `path` the active file. */
  activate: (path: string) => void;
  close: (path: string) => void;
}

export function usePlanFiles(
  source: PlanFilesSource,
  activePath: string | null,
  onActivePathChange: (path: string | null) => void,
): UsePlanFiles {
  const key = source.key;
  // The latest source and callback: the caller may build both inline, and
  // neither may restart a fetch or an effect on its own.
  const sourceRef = useRef(source);
  sourceRef.current = source;
  const changeRef = useRef(onActivePathChange);
  changeRef.current = onActivePathChange;

  // ── the listing ──
  const [list, setList] = useState<{ key: string; value: PlanFilesList }>({ key, value: { state: 'loading' } });
  const [listVersion, setListVersion] = useState(0);
  useEffect(() => {
    let alive = true;
    setList({ key, value: { state: 'loading' } });
    sourceRef.current
      .list()
      .then((r) => {
        if (!alive) return;
        // An answer without a list (an older daemon's fallback) reads as empty.
        const files = Array.isArray(r.files) ? r.files : [];
        setList({ key, value: { state: 'ready', files, truncated: r.truncated === true } });
      })
      .catch((e: unknown) => {
        if (alive) setList({ key, value: { state: 'error', error: e instanceof Error ? e.message : String(e) } });
      });
    return () => {
      alive = false;
    };
  }, [key, listVersion]);
  const reload = useCallback(() => setListVersion((v) => v + 1), []);
  const listNow: PlanFilesList = list.key === key ? list.value : { state: 'loading' };

  // ── the tabs ──
  // Re-read when the source changes under a mounted view (another plan).
  const [stored, setStored] = useState<{ key: string; tabs: PlanFilesTabs | null }>(() => ({
    key,
    tabs: readTabs(key),
  }));
  let tabs = stored.tabs;
  if (stored.key !== key) {
    tabs = readTabs(key);
    setStored({ key, tabs });
  }
  const storedOpen = tabs?.open ?? [];
  const open = activePath !== null ? [...openTab(storedOpen, activePath)] : storedOpen;

  const save = useCallback(
    (next: PlanFilesTabs): void => {
      writeTabs(key, next);
      setStored({ key, tabs: next });
    },
    [key],
  );

  // The URL's file joins the tabs and becomes the stored active one. A layout
  // effect: the store must hold the file before a click can reach its tab, or
  // a close in that gap is overwritten by this write and the file reopens.
  const openKey = open.join('\n');
  const tabsActive = tabs?.active ?? null;
  const inStore = activePath !== null && tabsActive === activePath && storedOpen.includes(activePath);
  useLayoutEffect(() => {
    if (activePath === null || inStore) return;
    save({ open: openKey.split('\n'), active: activePath });
  }, [activePath, openKey, inStore, save]);

  // No file named: the stored active tab back, or a first visit's default.
  const firstFile =
    listNow.state === 'ready'
      ? (listNow.files.find((f) => f.type === 'file' && f.path === 'README.md') ??
          listNow.files.find((f) => f.type === 'file'))?.path ?? null
      : null;
  const neverOpened = tabs === null;
  useEffect(() => {
    if (activePath !== null) return;
    if (tabsActive !== null) changeRef.current(tabsActive);
    else if (neverOpened && firstFile !== null) changeRef.current(firstFile);
  }, [activePath, tabsActive, neverOpened, firstFile]);

  const activate = useCallback((path: string): void => {
    changeRef.current(path);
  }, []);

  const close = (path: string): void => {
    const next = closeTab(open, activePath, path);
    save({ open: next.tabs, active: next.active });
    if (path === activePath) changeRef.current(next.active);
  };

  return { list: listNow, reload, open, activate, close };
}
