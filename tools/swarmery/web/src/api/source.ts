// Typed client for the source browser — GET /api/projects/{id}/source/{roots,
// tree,file,diff} (Go: internal/api/source.go). A root is addressed by the id
// the roots call gives it, never by a path; every path below it is relative.
//
// Every route is operator-only, reads included, so each call carries the
// dashboard session (operatorRead).
//
// A non-2xx answer becomes a SourceError carrying the server's `error` text,
// its machine `code` (e.g. "secret_file") when it sent one, and the status.

import { t } from '@lingui/core/macro';
import { MOCK } from '../api';
import { operatorRead } from '../lib/dashboardSession';
import type { SourceDiff, SourceEntry, SourceFile, SourceRoot } from './types';

/** A refused source call: the server's message, its code and the HTTP status. */
export class SourceError extends Error {
  readonly status: number;
  readonly code: string | undefined;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = 'SourceError';
    this.status = status;
    this.code = code;
  }
}

function sourceUrl(slug: string, what: string, params?: Record<string, string>): string {
  const base = `/api/projects/${encodeURIComponent(slug)}/source/${what}`;
  if (params === undefined) return base;
  return `${base}?${new URLSearchParams(params).toString()}`;
}

async function getJSON<T>(url: string): Promise<T> {
  const res = await operatorRead(url);
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: unknown; code?: unknown } | null;
    const message =
      typeof body?.error === 'string' && body.error !== ''
        ? body.error
        : t`source request failed: ${{ status: res.status }}`;
    const code = typeof body?.code === 'string' ? body.code : undefined;
    throw new SourceError(message, res.status, code);
  }
  return (await res.json()) as T;
}

/** GET …/source/roots — the project's checkout, its worktrees, nested repos. */
export async function fetchSourceRoots(slug: string): Promise<SourceRoot[]> {
  if (MOCK) return [];
  const body = await getJSON<{ roots: SourceRoot[] | null }>(sourceUrl(slug, 'roots'));
  return body.roots ?? [];
}

/** GET …/source/tree — one folder level; `refresh` asks the server to drop its cached git state. */
export async function fetchSourceTree(
  slug: string,
  root: string,
  path: string,
  refresh = false,
): Promise<SourceEntry[]> {
  if (MOCK) return [];
  const params: Record<string, string> = { root, path };
  if (refresh) params.refresh = '1';
  const body = await getJSON<{ entries: SourceEntry[] | null }>(sourceUrl(slug, 'tree', params));
  return body.entries ?? [];
}

/** GET …/source/file — one file's content (a secret answers 403 code=secret_file). */
export async function fetchSourceFile(slug: string, root: string, path: string): Promise<SourceFile> {
  if (MOCK) return { content: '', size: 0, binary: false, truncated: false, language: '', hash: '' };
  return getJSON<SourceFile>(sourceUrl(slug, 'file', { root, path }));
}

/** GET …/source/diff — the file's working-tree patch. */
export async function fetchSourceDiff(slug: string, root: string, path: string): Promise<SourceDiff> {
  if (MOCK) return { patch: '', truncated: false };
  return getJSON<SourceDiff>(sourceUrl(slug, 'diff', { root, path }));
}
