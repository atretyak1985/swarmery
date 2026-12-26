import { t } from '@lingui/core/macro';
import { useCallback, useEffect, useRef, useState } from 'react';
import { fetchPlanDoc } from '../../api';
import type { EpicPhase } from '../../api/types';

const NONE_DEFERRED: ReadonlySet<number> = new Set();

/** The `version` of a phase's doc for usePlanDoc. docUpdatedAt alone is not
 * enough: it is the mtime of the plan's own file, and a tick recorded for a
 * merged plan ([LAND] at the merge, a hand tick) goes to the plan's overlay, so
 * only the criteria counts move. The run is part of it too: a new one drops the
 * ticks that waited for the last one's checks. */
export function planDocVersion(
  phase: Pick<EpicPhase, 'docUpdatedAt' | 'checkboxesDone' | 'checkboxesTotal' | 'landOpen' | 'manualOpen' | 'runSessionUuid'>,
): string {
  return [
    phase.docUpdatedAt ?? '',
    phase.checkboxesDone,
    phase.checkboxesTotal,
    phase.landOpen,
    phase.manualOpen,
    phase.runSessionUuid ?? '',
  ].join('|');
}

/** Lazily fetches one plan doc; errors fold into the returned text (same
 * behaviour the old details modal had). `version` re-triggers the fetch when
 * the doc changes server-side (from a plan_updated refetch), keeping the shown
 * text until the fresh one arrives; only another doc blanks it. The
 * setter lets a local write (checkbox toggle, Save) adopt the server's response
 * without waiting for the next refetch. `deferred` holds the 0-based lines whose
 * tick the daemon keeps until the run's review and verification end. */
export function usePlanDoc(
  taskId: number,
  path: string,
  version: string | null,
): [doc: string | null, setDoc: (text: string, deferredLines?: readonly number[]) => void, deferred: ReadonlySet<number>] {
  const [text, setText] = useState<string | null>(null);
  const [deferred, setDeferred] = useState<ReadonlySet<number>>(NONE_DEFERRED);
  const adopt = useCallback((next: string, deferredLines?: readonly number[]): void => {
    setText(next);
    setDeferred(deferredLines === undefined ? NONE_DEFERRED : new Set(deferredLines));
  }, []);
  const shown = useRef<string | null>(null);
  useEffect(() => {
    let alive = true;
    const key = `${String(taskId)}/${path}`;
    if (shown.current !== key) {
      setText(null);
      setDeferred(NONE_DEFERRED);
    }
    shown.current = key;
    fetchPlanDoc(taskId, path)
      .then((d) => {
        if (alive) adopt(d.content, d.deferredLines);
      })
      .catch((e: unknown) => {
        if (alive) {
          const reason = e instanceof Error ? e.message : String(e);
          adopt(t`failed to load ${path}: ${reason}`);
        }
      });
    return () => {
      alive = false;
    };
  }, [taskId, path, version, adopt]);
  return [text, adopt, deferred];
}
