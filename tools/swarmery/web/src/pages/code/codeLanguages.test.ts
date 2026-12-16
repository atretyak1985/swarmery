// loadLanguage — SourceFile.language → a CodeMirror language Extension,
// loaded by dynamic import() so no language pack lands in the entry chunk.
// An unknown or empty language is plain text (null).

import { describe, expect, it } from 'vitest';
import { loadLanguage } from './codeLanguages';

describe('loadLanguage', () => {
  it('resolves an Extension for a known language', async () => {
    const ext = await loadLanguage('go');
    expect(ext).not.toBeNull();
    expect(ext).toBeDefined();
  });

  it.each(['typescript', 'tsx', 'javascript', 'jsx', 'json', 'markdown', 'css', 'html', 'python', 'yaml', 'bash', 'swift'])(
    'resolves %s',
    async (lang) => {
      expect(await loadLanguage(lang)).not.toBeNull();
    },
  );

  it('an unknown or empty language is plain text (null)', async () => {
    expect(await loadLanguage('xyz')).toBeNull();
    expect(await loadLanguage('')).toBeNull();
  });
});
