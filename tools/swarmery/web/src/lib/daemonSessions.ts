// The daemon's own sessions: the headless runs it starts for itself (handoff files,
// digests, judges) in the System project. Their only name is the prompt they were
// given, and nobody waits for them, so a page about the operator's day leaves them out.
// They stay on the System project's own pages and in Sessions.

import { useMemo } from 'react';
import type { Session } from '../api/types';
import { useScope } from './scope';

/** `sessions` without the daemon's own. A page scoped to one project shows all of its
 * sessions, whichever project that is. */
export function useOperatorSessions<T extends readonly Session[] | null>(sessions: T, scoped: boolean): T | Session[] {
  const { projects } = useScope();
  return useMemo(() => {
    if (sessions === null || scoped) return sessions;
    const system = new Set(projects.filter((p) => p.isSystem).map((p) => p.slug));
    return system.size === 0 ? sessions : sessions.filter((s) => !system.has(s.projectSlug));
  }, [sessions, scoped, projects]);
}
