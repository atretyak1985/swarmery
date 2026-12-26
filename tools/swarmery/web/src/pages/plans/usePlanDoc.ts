import { t } from '@lingui/core/macro';
import { useEffect, useRef, useState } from 'react';
import { fetchPlanDoc } from '../../api';
import type { EpicPhase } from '../../api/types';

/** The `version` of a phase's doc for usePlanDoc. docUpdatedAt alone is not
 * enough: it is the mtime of the plan's own file, and a tick recorded for a
 * merged plan ([LAND] at the merge, a hand tick) goes to the plan's overlay, so
 * only the criteria counts move. */
export function planDocVersion(
  phase: Pick<EpicPhase, 'docUpdatedAt' | 'checkboxesDone' | 'checkboxesTotal' | 'landOpen' | 'manualOpen'>,
): string {
  return [phase.docUpdatedAt ?? '', phase.checkboxesDone, phase.checkboxesTotal, phase.landOpen, phase.manualOpen].join('|');
}

/** Lazily fetches one plan doc; errors fold into the returned text (same
 * behaviour the old details modal had). `version` re-triggers the fetch when
 * the doc changes server-side (from a plan_updated refetch), keeping the shown
 * text until the fresh one arrives; only another doc blanks it. The
 * setter lets a local write (checkbox toggle, Save) adopt the server's response
 * without waiting for the next refetch. */
export function usePlanDoc(
  taskId: number,
  path: string,
  version: string | null,
): [string | null, (text: string) => void] {
  const [text, setText] = useState<string | null>(null);
  const shown = useRef<string | null>(null);
  useEffect(() => {
    let alive = true;
    const key = `${String(taskId)}/${path}`;
    if (shown.current !== key) setText(null);
    shown.current = key;
    fetchPlanDoc(taskId, path)
      .then((d) => {
        if (alive) setText(d.content);
      })
      .catch((e: unknown) => {
        if (alive) {
          const reason = e instanceof Error ? e.message : String(e);
          setText(t`failed to load ${path}: ${reason}`);
        }
      });
    return () => {
      alive = false;
    };
  }, [taskId, path, version]);
  return [text, setText];
}
