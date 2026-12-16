// The Code place's read-only file viewer: CodeMirror 6 with line numbers,
// folding, the active line and search (Mod-F), and no way to edit: the state
// is readOnly and the view not editable.
//
// Loaded lazily — FilePane mounts it through React.lazy, so CodeMirror and its
// language packs live in their own chunks, never in the entry chunk
// (scripts/check-entry-chunk.mjs guards that).
//
// The theme is built from the dashboard's CSS tokens (index.css), which every
// palette and the light/dark mode re-tint; the editor follows them for free.
// A new `content` replaces the document in place; the view is created once.

import { defaultKeymap } from '@codemirror/commands';
import { foldGutter, foldKeymap, HighlightStyle, syntaxHighlighting } from '@codemirror/language';
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search';
import { Compartment, EditorState, type Extension } from '@codemirror/state';
import { EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers } from '@codemirror/view';
import { tags } from '@lezer/highlight';
import { useEffect, useRef } from 'react';
import { loadLanguage } from './codeLanguages';

const v = (token: string): string => `var(--color-${token})`;

const theme = EditorView.theme({
  '&': { height: '100%', color: v('ink-2'), backgroundColor: v('bg'), fontSize: '12.5px' },
  '.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: '1.6' },
  '.cm-content': { caretColor: v('brand') },
  '.cm-gutters': { backgroundColor: v('surface'), color: v('ink-faint'), borderRight: `1px solid ${v('line')}` },
  '.cm-activeLine': { backgroundColor: v('surface2') },
  '.cm-activeLineGutter': { backgroundColor: v('surface2'), color: v('ink-dim') },
  '.cm-foldPlaceholder': { backgroundColor: v('surface2'), border: `1px solid ${v('line-strong')}`, color: v('ink-dim') },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection': { backgroundColor: v('line-strong') },
  '.cm-searchMatch': { backgroundColor: v('brand-bg'), outline: `1px solid ${v('brand')}` },
  '.cm-searchMatch.cm-searchMatch-selected': { backgroundColor: v('line-stronger') },
  '.cm-selectionMatch': { backgroundColor: v('surface2') },
  '.cm-panels': { backgroundColor: v('surface'), color: v('ink-2') },
  '.cm-panels.cm-panels-top': { borderBottom: `1px solid ${v('line')}` },
  '.cm-panel.cm-search input, .cm-panel.cm-search button': { color: v('ink-2') }, // i18n-ignore — CSS selector
  '.cm-textfield': { backgroundColor: v('field'), border: `1px solid ${v('line-strong')}` },
  '.cm-button': { backgroundImage: 'none', backgroundColor: v('field'), border: `1px solid ${v('line-strong')}` },
});

const highlight = HighlightStyle.define([
  { tag: [tags.keyword, tags.modifier, tags.operatorKeyword, tags.controlKeyword], color: v('purple') },
  { tag: [tags.string, tags.special(tags.string), tags.regexp], color: v('green') },
  { tag: [tags.number, tags.bool, tags.null, tags.atom], color: v('amber') },
  { tag: [tags.comment, tags.meta], color: v('ink-faint'), fontStyle: 'italic' },
  { tag: [tags.typeName, tags.className, tags.namespace], color: v('blue') },
  { tag: [tags.function(tags.variableName), tags.function(tags.propertyName)], color: v('brand') },
  { tag: [tags.propertyName, tags.attributeName], color: v('ink') },
  { tag: [tags.heading, tags.strong], color: v('ink'), fontWeight: '600' },
  { tag: tags.emphasis, fontStyle: 'italic' },
  { tag: [tags.link, tags.url], color: v('blue'), textDecoration: 'underline' },
  { tag: [tags.tagName], color: v('red') },
  { tag: tags.invalid, color: v('red') },
]);

function baseExtensions(language: Compartment): Extension[] {
  return [
    EditorState.readOnly.of(true),
    EditorView.editable.of(false),
    // A non-editable editor is not focusable on its own; a tab stop lets the
    // keymaps below (Mod-F search, folding, select-all) reach it.
    EditorView.contentAttributes.of({ tabindex: '0' }),
    lineNumbers(),
    foldGutter(),
    highlightActiveLine(),
    highlightActiveLineGutter(),
    highlightSelectionMatches(),
    search({ top: true }),
    keymap.of([...searchKeymap, ...foldKeymap, ...defaultKeymap]),
    syntaxHighlighting(highlight),
    theme,
    language.of([]),
  ];
}

export default function CodeViewer({ content, language }: { content: string; language: string }): JSX.Element {
  const host = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView | null>(null);
  const langSlot = useRef(new Compartment());

  // One view for the component's life.
  useEffect(() => {
    if (host.current === null) return;
    const ed = new EditorView({
      parent: host.current,
      state: EditorState.create({ doc: '', extensions: baseExtensions(langSlot.current) }),
    });
    view.current = ed;
    return () => {
      ed.destroy();
      view.current = null;
    };
  }, []);

  // A new content replaces the document in place.
  useEffect(() => {
    const ed = view.current;
    if (ed === null || ed.state.doc.toString() === content) return;
    ed.dispatch({ changes: { from: 0, to: ed.state.doc.length, insert: content } });
  }, [content]);

  // The language pack arrives asynchronously; a stale answer is dropped.
  useEffect(() => {
    let live = true;
    loadLanguage(language)
      .then((ext) => {
        if (live) view.current?.dispatch({ effects: langSlot.current.reconfigure(ext ?? []) });
      })
      .catch(() => {
        /* the pack failed to load: the file stays plain text */
      });
    return () => {
      live = false;
    };
  }, [language]);

  return <div ref={host} data-testid="code-viewer" className="h-full min-h-0 overflow-hidden" />;
}
