// What a session that ran a plan's phase is called in a list: `Phase 13 ·
// implementation`, and `· attempt 1` on the earlier ones when the same step ran more
// than once. Its own title is the head of a boilerplate prompt, alike on every run.

import type { I18n } from '@lingui/core';
import { t } from '@lingui/core/macro';
import type { Session } from '../api/types';
import { runRole } from '../pages/plans/runsTimelineModel';
import { roleLabel } from '../pages/plans/runLabel';
import { planRowTitle } from './sessionsView';

type Named = Pick<Session, 'id' | 'title' | 'startedAt' | 'planGroup'>;

/** The phase and the step, or null for a session no plan ran. */
function baseName(s: Session, i18n: I18n): string | null {
  const g = s.planGroup;
  if (g == null) return null;
  const role = g.role === 'phase' ? runRole(s.title) : null;
  if (role === null || g.phaseSeq == null) return planRowTitle(s);
  const seq = String(g.phaseSeq);
  const step = roleLabel(role, i18n);
  return t`Phase ${seq} · ${step}`;
}

/** Names by session id. Attempts are counted among `sessions`, oldest first; the last
 * one is the run that counts, so it stays plain. */
export function phaseRunNames(sessions: readonly Session[], i18n: I18n): Map<number, string> {
  const same = new Map<string, Named[]>();
  for (const s of sessions) {
    const name = baseName(s, i18n);
    if (name === null) continue;
    const key = `${String(s.planGroup?.taskId)}:${name}`;
    same.set(key, [...(same.get(key) ?? []), s]);
  }
  const names = new Map<number, string>();
  for (const [key, rows] of same) {
    const name = key.slice(key.indexOf(':') + 1);
    const ordered = [...rows].sort((a, b) => a.startedAt.localeCompare(b.startedAt));
    ordered.forEach((s, i) => {
      const attempt = String(i + 1);
      names.set(s.id, i === ordered.length - 1 ? name : t`${name}, attempt ${attempt}`);
    });
  }
  return names;
}
