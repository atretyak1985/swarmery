// The classifier's label queue for Learning → Classifier: the open queue
// (`fetchLabelQueue('all', scope)` — a classifier question is about one session,
// so a project scope narrows it to that project's sessions) plus the triage
// agent's open classifier verdicts and its audit, attached per session group.
//
// `reload` refetches both: answering a sampled question changes the audit.

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { fetchLabelQueue, type QueueItem } from '../../api/decisions';
import type { TriageAudit } from '../../api/triage';
import { useTriage } from '../canwait/useTriage';
import { attachClassifierSuggestions, groupClassifier, type ClassifierGroup } from './classifierQueueModel';

export interface ClassifierQueueState {
  groups: ClassifierGroup[];
  loading: boolean;
  /** The queue's fetch failed on the latest load. */
  error: string | null;
  /** How often the agent's audit-sample labels matched the operator's. */
  audit: TriageAudit | null;
  reload: () => void;
}

export function useClassifierQueue(scope: string | null): ClassifierQueueState {
  const [queue, setQueue] = useState<QueueItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  // Drops a slow response that lands after a newer load (or a scope switch).
  const generation = useRef(0);

  const loadQueue = useCallback((): void => {
    generation.current += 1;
    const mine = generation.current;
    fetchLabelQueue('all', scope)
      .then((items) => {
        if (mine !== generation.current) return;
        setQueue(items);
        setError(null);
      })
      .catch((e: unknown) => {
        if (mine !== generation.current) return;
        setError(e instanceof Error ? e.message : String(e));
      })
      .finally(() => {
        if (mine === generation.current) setLoading(false);
      });
  }, [scope]);

  useEffect(() => {
    setLoading(true);
    loadQueue();
  }, [loadQueue]);

  // A finished triage run changed what is open: refetch the queue too.
  const triage = useTriage(scope, loadQueue);
  const reloadTriage = triage.reload;
  const reload = useCallback((): void => {
    loadQueue();
    reloadTriage();
  }, [loadQueue, reloadTriage]);

  const groups = useMemo(
    () => attachClassifierSuggestions(groupClassifier(queue), triage.open),
    [queue, triage.open],
  );

  return { groups, loading, error, audit: triage.audit, reload };
}
