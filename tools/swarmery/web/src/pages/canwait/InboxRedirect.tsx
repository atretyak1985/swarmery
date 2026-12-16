// The retired Inbox's addresses (plan D-9). The page is gone: what it held is
// decided in Needs you (its lower section for what can wait, its queue for a
// permission) or on Learning (lessons, the classifier's labels). Old links —
// bookmarks, notifications, a Today row from before — land on the place that
// decides them now:
//
//   /inbox                              → needs-you?section=later
//   ?tab=approvals                      → needs-you?tab=approvals
//   ?tab=advisor|proposals|alerts|
//        reviews|retire                 → needs-you?section=later&kind=<tab>
//   ?tab=handled                        → needs-you?section=handled
//   ?tab=classifier|lessons             → learning?tab=<tab>
//   anything else                       → needs-you?section=later
//
// The same under /p/:slug. The rest of the old query rides along (a permission's
// `&request=`); `?scope=` does not, the target's shell sets its own.

import { useState } from 'react';
import { Navigate, useLocation, useParams } from 'react-router-dom';
import { useScope } from '../../lib/scope';

/** [old `?tab=`, target below the scope root, the target's own query]. */
const TARGETS: readonly [string, string, Record<string, string>][] = [
  ['approvals', 'needs-you', { tab: 'approvals' }],
  ['advisor', 'needs-you', { section: 'later', kind: 'advisor' }],
  ['proposals', 'needs-you', { section: 'later', kind: 'proposals' }],
  ['alerts', 'needs-you', { section: 'later', kind: 'alerts' }],
  ['reviews', 'needs-you', { section: 'later', kind: 'reviews' }],
  ['retire', 'needs-you', { section: 'later', kind: 'retire' }],
  ['handled', 'needs-you', { section: 'handled' }],
  ['classifier', 'learning', { tab: 'classifier' }],
  ['lessons', 'learning', { tab: 'lessons' }],
];

const FALLBACK: [string, Record<string, string>] = ['needs-you', { section: 'later' }];

/** Where an old Inbox URL goes, below the scope root (`needs-you?…`). */
export function inboxTarget(search: string): string {
  const old = new URLSearchParams(search);
  const row = TARGETS.find(([tab]) => tab === old.get('tab'));
  const [place, own] = row === undefined ? FALLBACK : [row[1], row[2]];
  const q = new URLSearchParams(own);
  for (const [key, value] of old) {
    if (key !== 'tab' && key !== 'scope' && !q.has(key)) q.append(key, value);
  }
  return `${place}?${q.toString()}`;
}

/** The route element of the old Inbox paths, fleet and project. Under a
 * project it waits for the scope to settle on it first, as main.tsx's
 * ProjectTabRedirect does: on a cold visit the workspace provider rewrites the
 * query with ?scope= before then, so the first render's query is the one read. */
export function InboxRedirect(): JSX.Element | null {
  const { slug } = useParams<{ slug?: string }>();
  const { search } = useLocation();
  const [initialSearch] = useState(search);
  const { scope } = useScope();
  if (slug !== undefined && scope !== slug) return null;
  const root = slug === undefined ? '' : `/p/${slug}`;
  return <Navigate to={`${root}/${inboxTarget(initialSearch)}`} replace />;
}
