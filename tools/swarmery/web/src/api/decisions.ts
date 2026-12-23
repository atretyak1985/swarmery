// A session's labels from the local classifier (Go: internal/api/decisions.go).
// Advisory data. MOCK mode serves fixture data so the view renders offline.

import { MOCK } from '../api';
import { apiFetch } from '../lib/dashboardSession';

export interface SessionLabel {
  sessionUuid: string;
  taskType: string;
  outcome: string;
  failureCause: string;
  backend: string;
  labeledAt: string;
}

async function jsonOrThrow<T>(res: Response, what: string): Promise<T> {
  if (!res.ok) {
    throw new Error(`${what}: ${String(res.status)}`);
  }
  return (await res.json()) as T;
}

/** GET /api/decisions/labels/{uuid} — a session's D2 labels, or null. */
export async function fetchSessionLabels(uuid: string): Promise<SessionLabel | null> {
  if (MOCK) {
    return {
      sessionUuid: uuid,
      taskType: 'bugfix',
      outcome: 'shipped',
      failureCause: 'none',
      backend: 'local',
      labeledAt: '2026-09-23T12:00:00Z',
    };
  }
  const path = `/api/decisions/labels/${encodeURIComponent(uuid)}`;
  const body = await jsonOrThrow<{ labels: SessionLabel | null }>(await apiFetch(path), `GET ${path}`);
  return body.labels;
}
