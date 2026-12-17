// The source-browser client (GET /api/projects/{id}/source/{roots,tree,file,diff}):
// each call hits its path with the root id and the root-relative path as query
// parameters, unwraps the Go DTO, and a non-2xx answer becomes a SourceError
// carrying the server's `error` text, its `code` when present, and the status.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/api/source.test.ts`.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SESSION_STORAGE_KEY, resetDashboardSessionForTests } from '../lib/dashboardSession';
import { SourceError, fetchSourceDiff, fetchSourceFile, fetchSourceRoots, fetchSourceTree } from './source';

const fetchMock = vi.fn<(input: string, init?: RequestInit) => Promise<Response>>();

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}

function called(i = 0): URL {
  const [url] = fetchMock.mock.calls[i] ?? [];
  return new URL(url ?? '', 'http://dash.local');
}

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  window.localStorage.setItem(SESSION_STORAGE_KEY, 'sess-src');
});
afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  resetDashboardSessionForTests();
});

const ROOT = { id: 'a1b2c3d4e5f6', path: '/w/shop', repo: '/w/shop', branch: 'main', kind: 'checkout', isMain: true };

describe('source api', () => {
  it('fetchSourceRoots: GET …/source/roots and unwraps roots', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { roots: [ROOT] }));
    await expect(fetchSourceRoots('shop')).resolves.toEqual([ROOT]);
    expect(called().pathname).toBe('/api/projects/shop/source/roots');
  });

  it('every read carries the dashboard session: the routes answer the operator alone', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { roots: [] }));
    await fetchSourceRoots('shop');
    const init = fetchMock.mock.calls[0]?.[1];
    expect(new Headers(init?.headers).get('X-Swarmery-Session')).toBe('sess-src');
  });

  it('fetchSourceTree: root + path in the query, entries unwrapped, refresh only when asked', async () => {
    const entry = {
      name: 'a.ts',
      type: 'file',
      size: 3,
      ignored: false,
      secret: false,
      status: 'modified',
      hasChanges: false,
    };
    fetchMock.mockResolvedValueOnce(reply(200, { root: ROOT.id, path: 'src/lib', entries: [entry] }));
    await expect(fetchSourceTree('shop', ROOT.id, 'src/lib')).resolves.toEqual([entry]);
    expect(called().pathname).toBe('/api/projects/shop/source/tree');
    expect(called().searchParams.get('root')).toBe(ROOT.id);
    expect(called().searchParams.get('path')).toBe('src/lib');
    expect(called().searchParams.has('refresh')).toBe(false);

    fetchMock.mockResolvedValueOnce(reply(200, { root: ROOT.id, path: '', entries: [] }));
    await expect(fetchSourceTree('shop', ROOT.id, '', true)).resolves.toEqual([]);
    expect(called(1).searchParams.get('path')).toBe('');
    expect(called(1).searchParams.get('refresh')).toBe('1');
  });

  it('fetchSourceFile and fetchSourceDiff address the file the same way', async () => {
    fetchMock.mockResolvedValueOnce(
      reply(200, {
        root: ROOT.id,
        path: 'src/a.ts',
        content: 'x',
        size: 1,
        binary: false,
        truncated: false,
        language: 'typescript',
        hash: 'h',
      }),
    );
    await expect(fetchSourceFile('shop', ROOT.id, 'src/a.ts')).resolves.toMatchObject({ content: 'x', language: 'typescript' });
    expect(called().pathname).toBe('/api/projects/shop/source/file');
    expect(called().searchParams.get('path')).toBe('src/a.ts');

    fetchMock.mockResolvedValueOnce(reply(200, { patch: '@@', truncated: false }));
    await expect(fetchSourceDiff('shop', ROOT.id, 'src/a.ts')).resolves.toMatchObject({ patch: '@@' });
    expect(called(1).pathname).toBe('/api/projects/shop/source/diff');
    expect(called(1).searchParams.get('root')).toBe(ROOT.id);
  });

  it('turns a non-2xx answer into a SourceError with the server text and code', async () => {
    fetchMock.mockResolvedValueOnce(reply(403, { error: 'secret file: content is not served', code: 'secret_file' }));
    const err = await fetchSourceFile('shop', ROOT.id, '.env').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(SourceError);
    expect((err as SourceError).message).toBe('secret file: content is not served');
    expect((err as SourceError).code).toBe('secret_file');
    expect((err as SourceError).status).toBe(403);

    fetchMock.mockResolvedValueOnce(reply(404, { error: 'root not found' }));
    const err2 = await fetchSourceTree('shop', 'gone', '').catch((e: unknown) => e);
    expect((err2 as Error).message).toBe('root not found');
    expect((err2 as SourceError).code).toBeUndefined();
  });

  it('keeps an error without a JSON body readable', async () => {
    fetchMock.mockResolvedValueOnce(new Response('boom', { status: 500 }));
    const err = await fetchSourceRoots('shop').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(SourceError);
    expect((err as SourceError).status).toBe(500);
    expect((err as Error).message).toContain('500');
  });
});
