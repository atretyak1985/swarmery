// The human label of a phase run: its stage («тести спершу», «реалізація», …)
// when the daemon's prompt says which, else the session's own title.

import type { I18n } from '@lingui/core';
import { msg } from '@lingui/core/macro';
import type { MessageDescriptor } from '@lingui/core';
import type { Session } from '../../api/types';
import { runRole, type RunRole } from './runsTimelineModel';

const ROLE_LABEL: Record<RunRole, MessageDescriptor> = {
  tests: msg`tests first`,
  implement: msg`implementation`,
  guard: msg`guard check`,
  verify: msg`verification`,
  review: msg`review`,
};

export function roleLabel(role: RunRole, i18n: I18n): string {
  return i18n._(ROLE_LABEL[role]);
}

export function runLabel(run: Pick<Session, 'title' | 'why' | 'sessionUuid'>, i18n: I18n): string {
  const role = runRole(run.title);
  if (role !== null) return roleLabel(role, i18n);
  return run.title ?? run.why ?? run.sessionUuid.slice(0, 8);
}
