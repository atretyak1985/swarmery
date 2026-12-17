// SC-10: the remark's quote format — pure functions, so the selection plumbing
// jsdom cannot model well stays out of it.

import { describe, expect, it } from 'vitest';
import { appendQuote, formatQuote, MAX_QUOTE_CHARS } from './stageQuote';

describe('stageQuote', () => {
  it('SC-10: prefixes every line with "> " and ends with "— <path>"', () => {
    expect(formatQuote({ path: 'spec.md', text: 'one\ntwo' })).toBe('> one\n> two\n— spec.md\n');
  });

  it('SC-10: keeps a blank line inside the fragment as a bare ">"', () => {
    expect(formatQuote({ path: 'a.md', text: 'one\n\ntwo' })).toBe('> one\n>\n> two\n— a.md\n');
  });

  it('SC-10: appendQuote keeps the remark and separates it with a blank line', () => {
    expect(appendQuote('too vague:', { path: 'spec.md', text: 'x' })).toBe('too vague:\n\n> x\n— spec.md\n');
  });

  it('SC-10: appendQuote on an empty remark is the quote alone', () => {
    expect(appendQuote('  \n', { path: 'spec.md', text: 'x' })).toBe('> x\n— spec.md\n');
  });

  it('SC-10: cuts text longer than MAX_QUOTE_CHARS', () => {
    const q = formatQuote({ path: 'r.md', text: 'a'.repeat(MAX_QUOTE_CHARS + 50) });
    const body = q.split('\n')[0] ?? '';
    expect(body.length).toBeLessThanOrEqual(MAX_QUOTE_CHARS + 3);
    expect(body.endsWith('…')).toBe(true);
  });
});
