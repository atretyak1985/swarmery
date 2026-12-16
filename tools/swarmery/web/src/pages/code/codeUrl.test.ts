// @vitest-environment node
// The Code place's URL is its selection: `?root=` names the root id, `?file=`
// the root-relative file path. readCodeUrl/writeCodeUrl round-trip both and
// leave every other query key alone.

import { describe, expect, it } from 'vitest';
import { readCodeUrl, writeCodeUrl } from './codeUrl';

describe('codeUrl', () => {
  it('reads nothing from an empty query', () => {
    expect(readCodeUrl('')).toEqual({});
    expect(readCodeUrl('?root=&file=')).toEqual({});
  });

  it('round-trips root and file', () => {
    const sel = { root: 'a1b2c3d4e5f6', file: 'src/lib/a b.ts' };
    const qs = writeCodeUrl('', sel);
    expect(readCodeUrl(`?${qs.toString()}`)).toEqual(sel);
    expect(readCodeUrl(qs)).toEqual(sel);
  });

  it('keeps unrelated keys and drops a cleared one', () => {
    const qs = writeCodeUrl('?root=r1&file=a.ts&q=keep', { root: 'r2', file: undefined });
    expect(qs.get('q')).toBe('keep');
    expect(qs.get('root')).toBe('r2');
    expect(qs.has('file')).toBe(false);
  });
});
