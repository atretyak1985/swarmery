// Where Files mode reads a plan's files from. The view (PlanFilesView) only
// knows this interface, so the same tree + tabs + pane can show a saved plan
// (epicFilesSource, below) or a plan still being written by the planning
// wizard (its own source, elsewhere).

import { fetchPlanDoc, fetchPlanFiles, savePlanDoc } from '../../../api';
import type { PlanFileEntry as PlanFileEntryDTO } from '../../../api/types';

export type PlanFileEntry = PlanFileEntryDTO;

export interface PlanFilesSource {
  /** Key of the open-tabs store, e.g. "epic:<taskId>". */
  key: string;
  list(): Promise<{ files: PlanFileEntry[]; truncated: boolean }>;
  read(path: string): Promise<{ content: string }>;
  /** Absent → the source is read-only (no Edit view). */
  save?(path: string, content: string): Promise<void>;
}

/** A saved plan's files: GET /api/epics/{taskId}/files, and its docs endpoint
 * for nested paths. `onSaved` runs after every successful write, so the page
 * can refetch the plan (a phase doc's checkboxes drive the rollup). */
export function epicFilesSource(taskId: string | number, opts: { onSaved?: () => void } = {}): PlanFilesSource {
  const id = Number(taskId);
  return {
    key: `epic:${String(taskId)}`,
    list: () => fetchPlanFiles(id),
    read: (path) => fetchPlanDoc(id, path),
    save: async (path, content) => {
      await savePlanDoc(id, path, content);
      opts.onSaved?.();
    },
  };
}
