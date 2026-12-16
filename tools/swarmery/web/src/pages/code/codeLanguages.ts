// SourceFile.language (Go: srctree.LanguageFor) → a CodeMirror language
// Extension. Every pack is reached through a dynamic import(), never a static
// one: a static import would pull the pack into whichever chunk imports this
// module, and the entry chunk must stay free of CodeMirror (check-entry-chunk).
// A language without a pack here is plain text: null.

import type { StreamParser } from '@codemirror/language';
import type { Extension } from '@codemirror/state';

type Loader = () => Promise<Extension>;

/** A CodeMirror 5 mode (legacy-modes) wrapped as a language. */
async function legacy(load: () => Promise<StreamParser<unknown>>): Promise<Extension> {
  const [{ StreamLanguage }, mode] = await Promise.all([import('@codemirror/language'), load()]);
  return StreamLanguage.define(mode);
}

const js = (opts: { typescript?: boolean; jsx?: boolean }): Loader => async () =>
  (await import('@codemirror/lang-javascript')).javascript(opts);

const LOADERS: Readonly<Record<string, Loader>> = {
  typescript: js({ typescript: true }),
  tsx: js({ typescript: true, jsx: true }),
  javascript: js({}),
  jsx: js({ jsx: true }),
  json: async () => (await import('@codemirror/lang-json')).json(),
  markdown: async () => (await import('@codemirror/lang-markdown')).markdown(),
  css: async () => (await import('@codemirror/lang-css')).css(),
  scss: async () => (await import('@codemirror/lang-css')).css(),
  html: async () => (await import('@codemirror/lang-html')).html(),
  go: async () => (await import('@codemirror/lang-go')).go(),
  python: async () => (await import('@codemirror/lang-python')).python(),
  yaml: async () => (await import('@codemirror/lang-yaml')).yaml(),
  bash: () => legacy(async () => (await import('@codemirror/legacy-modes/mode/shell')).shell),
  swift: () => legacy(async () => (await import('@codemirror/legacy-modes/mode/swift')).swift),
};

/** The language Extension for `lang`, or null (plain text) when there is none. */
export async function loadLanguage(lang: string): Promise<Extension | null> {
  const load = Object.hasOwn(LOADERS, lang) ? LOADERS[lang] : undefined;
  return load === undefined ? null : load();
}
