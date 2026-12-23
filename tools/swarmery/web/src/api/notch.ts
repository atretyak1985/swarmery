// Typed client for /api/notch: the on/off switch of the notch companion
// (tools/notch, macOS only). Go DTO: internal/api/notch.go.
//
// Both routes are behind requireDashboardSession, so the read goes through
// operatorRead (apiFetch adds the session on writes only).

import { MOCK } from '../api';
import { apiFetch, operatorRead } from '../lib/dashboardSession';

export interface NotchStatus {
  /** False on a machine without the notch, and everywhere but macOS. */
  installed: boolean;
  /** It starts at login. */
  enabled: boolean;
  /** False while enabled when Quit was chosen in its own menu. */
  running: boolean;
}

const PATH = '/api/notch';

async function answer(request: Promise<Response>): Promise<NotchStatus> {
  const res = await request;
  if (!res.ok) throw new Error(`${PATH}: ${String(res.status)}`);
  return (await res.json()) as NotchStatus;
}

export async function fetchNotch(): Promise<NotchStatus> {
  if (MOCK) return { installed: false, enabled: false, running: false };
  return answer(operatorRead(PATH));
}

export async function setNotchEnabled(enabled: boolean): Promise<NotchStatus> {
  return answer(
    apiFetch(PATH, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled }),
    }),
  );
}
