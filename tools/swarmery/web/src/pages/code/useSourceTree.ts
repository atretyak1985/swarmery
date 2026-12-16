// The Code tree's data: one listing per loaded folder, keyed by its
// root-relative path ("" is the root itself), plus which folders are expanded.
//
// Fresh without a reload: every POLL_MS the hook re-asks for the expanded
// folders (the root listing included), but only while the tab is visible —
// a hidden tab asks for nothing, and coming back asks at once. Collapsed
// folders keep their last listing but drop out of the poll. A root change
// starts over from the new root's listing; answers for the old root are
// dropped on arrival.

import { useCallback, useEffect, useRef, useState } from 'react';
import { fetchSourceTree } from '../../api/source';
import type { SourceEntry } from '../../api/types';

/** How often the expanded folders are re-listed while the tab is visible. */
export const POLL_MS = 5000;

export interface SourceTreeState {
  /** path → its children, for every folder listed so far ("" = the root). */
  entries: Readonly<Record<string, SourceEntry[] | undefined>>;
  /** Expanded folders; always holds "" while a root is set. */
  expanded: ReadonlySet<string>;
  /** path → the server's error text for that folder's last listing. */
  errors: Readonly<Record<string, string | undefined>>;
  expand: (path: string) => void;
  /** Collapses `path` and every folder below it. */
  collapse: (path: string) => void;
  /** Re-lists every expanded folder now; `force` asks the server to recompute (refresh=1). */
  refresh: (force?: boolean) => void;
}

const ROOT_ONLY: ReadonlySet<string> = new Set(['']);

function sameListing(a: SourceEntry[] | undefined, b: SourceEntry[]): boolean {
  return a !== undefined && JSON.stringify(a) === JSON.stringify(b);
}

function errText(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

export function useSourceTree(slug: string, rootId: string | null): SourceTreeState {
  const [entries, setEntries] = useState<Record<string, SourceEntry[] | undefined>>({});
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(ROOT_ONLY);
  const [errors, setErrors] = useState<Record<string, string | undefined>>({});
  // The poll reads these between renders.
  const expandedRef = useRef<ReadonlySet<string>>(ROOT_ONLY);
  const genRef = useRef(0);
  const inFlight = useRef(new Set<string>());

  const load = useCallback(
    (paths: Iterable<string>, force: boolean): void => {
      if (rootId === null || slug === '') return;
      const gen = genRef.current;
      for (const path of paths) {
        // A slow folder is not asked again until its last answer is in.
        if (!force && inFlight.current.has(path)) continue;
        inFlight.current.add(path);
        fetchSourceTree(slug, rootId, path, force)
          .then((list) => {
            if (gen !== genRef.current) return;
            setEntries((prev) => (sameListing(prev[path], list) ? prev : { ...prev, [path]: list }));
            setErrors((prev) => (prev[path] === undefined ? prev : { ...prev, [path]: undefined }));
          })
          .catch((err: unknown) => {
            if (gen !== genRef.current) return;
            const msg = errText(err);
            setErrors((prev) => (prev[path] === msg ? prev : { ...prev, [path]: msg }));
          })
          .finally(() => {
            if (gen === genRef.current) inFlight.current.delete(path);
          });
      }
    },
    [slug, rootId],
  );

  // A new root (or project) starts over from its root listing.
  useEffect(() => {
    genRef.current += 1;
    inFlight.current = new Set();
    expandedRef.current = ROOT_ONLY;
    setExpanded(ROOT_ONLY);
    setEntries({});
    setErrors({});
    load([''], false);
  }, [load]);

  useEffect(() => {
    if (rootId === null || slug === '') return;
    const visible = (): boolean => document.visibilityState === 'visible';
    const id = window.setInterval(() => {
      if (visible()) load(expandedRef.current, false);
    }, POLL_MS);
    const onVisibility = (): void => {
      if (visible()) load(expandedRef.current, false);
    };
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      window.clearInterval(id);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, [load, rootId, slug]);

  const expand = useCallback(
    (path: string): void => {
      if (!expandedRef.current.has(path)) {
        const next = new Set(expandedRef.current);
        next.add(path);
        expandedRef.current = next;
        setExpanded(next);
      }
      load([path], false);
    },
    [load],
  );

  const collapse = useCallback((path: string): void => {
    if (path === '') return;
    const prefix = `${path}/`;
    const next = new Set([...expandedRef.current].filter((p) => p !== path && !p.startsWith(prefix)));
    if (next.size === expandedRef.current.size) return;
    expandedRef.current = next;
    setExpanded(next);
  }, []);

  const refresh = useCallback(
    (force = false): void => {
      load(expandedRef.current, force);
    },
    [load],
  );

  return { entries, expanded, errors, expand, collapse, refresh };
}
