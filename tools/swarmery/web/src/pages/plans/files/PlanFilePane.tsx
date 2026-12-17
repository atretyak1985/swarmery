// One open plan file. Markdown reads three ways — Preview (rendered), Source
// (the raw text) and Edit (the plan pages' DocEditor, only for a file the
// listing marks editable and a source that can save); any other file shows
// its source alone.
//
// Source is the default view: it shows the file exactly as the agent wrote
// it. The operator's last pick between Preview and Source is remembered
// (localStorage) for every file after it; Edit is never remembered, so a file
// never opens straight into an editor.
//
// Leaving Edit with unsaved text asks first. Switching tabs or modes moves the
// URL, where DocEditor's own navigation guard asks.

import { msg } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import { ErrorBox, Loading } from '../../../components/ui';
import { Markdown } from '../../../lib/markdown';
import { DocEditor, type DocEditorIO } from '../planDetailShell';
import type { PlanFileEntry, PlanFilesSource } from './planFilesSource';

export type PlanFileView = 'preview' | 'source' | 'edit';

const VIEW_KEY = 'swarmery.planFiles.view';

const VIEW_LABEL = {
  preview: msg`Preview`,
  source: msg`Source`,
  edit: msg`Edit`,
} as const;

function readView(): 'preview' | 'source' {
  try {
    return window.localStorage.getItem(VIEW_KEY) === 'preview' ? 'preview' : 'source';
  } catch {
    return 'source';
  }
}

function writeView(view: 'preview' | 'source'): void {
  try {
    window.localStorage.setItem(VIEW_KEY, view);
  } catch {
    // Blocked storage: the pick holds for this file only.
  }
}

export function isMarkdownPath(path: string): boolean {
  return /\.(md|markdown)$/i.test(path);
}

export interface PlanFilePaneProps {
  source: PlanFilesSource;
  path: string;
  /** The listing's entry for `path`; null while the listing loads, or when it
   * does not have the file. */
  entry: PlanFileEntry | null;
  /** Shown above the file's body (not while editing) — the plan page puts the
   * decision table over the README and the spec coverage over spec.md. */
  above?: ReactNode;
  onQuote?: ((quote: { path: string; text: string }) => void) | undefined;
}

export function PlanFilePane({ source, path, entry, above, onQuote }: PlanFilePaneProps): JSX.Element {
  const { t, i18n } = useLingui();
  const markdown = isMarkdownPath(path);
  const save = source.save;
  const canEdit = markdown && entry?.editable === true && save !== undefined;
  const views: PlanFileView[] = markdown ? (canEdit ? ['preview', 'source', 'edit'] : ['preview', 'source']) : [];
  const [view, setView] = useState<PlanFileView>(() => (markdown ? readView() : 'source'));
  const shown: PlanFileView = views.includes(view) ? view : 'source';

  // The file's text; `version` re-reads it (a retry, a save).
  const sourceRef = useRef(source);
  sourceRef.current = source;
  const [version, setVersion] = useState(0);
  const [doc, setDoc] = useState<{ state: 'loading' } | { state: 'error'; error: string } | { state: 'ready'; content: string }>({
    state: 'loading',
  });
  useEffect(() => {
    let alive = true;
    setDoc({ state: 'loading' });
    sourceRef.current
      .read(path)
      .then((d) => {
        if (alive) setDoc({ state: 'ready', content: d.content });
      })
      .catch((e: unknown) => {
        if (alive) setDoc({ state: 'error', error: e instanceof Error ? e.message : String(e) });
      });
    return () => {
      alive = false;
    };
  }, [path, version, source.key]);

  const dirty = useRef(false);
  const choose = (next: PlanFileView): void => {
    if (next === shown) return;
    if (shown === 'edit' && dirty.current && !window.confirm(t`Discard unsaved changes to ${path}?`)) return;
    dirty.current = false;
    setView(next);
    if (next !== 'edit') writeView(next);
  };

  const io = useMemo<DocEditorIO | null>(
    () =>
      save === undefined
        ? null
        : {
            load: () => sourceRef.current.read(path),
            save: async (content) => {
              await save(path, content);
              return { content };
            },
          },
    [save, path],
  );

  const bodyRef = useRef<HTMLDivElement>(null);
  const quote = (): void => {
    if (onQuote === undefined) return;
    const sel = window.getSelection();
    const text = sel?.toString().trim() ?? '';
    if (text === '') return;
    const inBody = bodyRef.current !== null && sel !== null && sel.anchorNode !== null && bodyRef.current.contains(sel.anchorNode);
    if (!inBody) return;
    onQuote({ path, text });
  };

  return (
    <div className="flex min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2">
        <span className="min-w-0 flex-1 truncate font-mono text-[10.5px] text-ink-faint" title={path}>
          {path}
        </span>
        {onQuote !== undefined && shown !== 'edit' && (
          <button
            type="button"
            // Pressing a button would collapse the selection before the click.
            onMouseDown={(e) => e.preventDefault()}
            onClick={quote}
            data-tip={t`select text in the file, then quote it`}
            className="rounded-md border border-line px-2 py-0.5 font-mono text-[10.5px] text-ink-dim transition-colors hover:text-brand"
          >
            <Trans>quote selection</Trans>
          </button>
        )}
        {views.length > 0 && (
          <div role="group" aria-label={t`file view`} className="inline-flex overflow-hidden rounded-md border border-line">
            {views.map((v) => (
              <button
                key={v}
                type="button"
                aria-pressed={shown === v}
                onClick={() => choose(v)}
                className={`px-2.5 py-0.5 font-mono text-[10.5px] transition-colors ${
                  shown === v ? 'bg-surface2 text-brand' : 'text-ink-dim hover:text-ink'
                }`}
              >
                {i18n._(VIEW_LABEL[v])}
              </button>
            ))}
          </div>
        )}
      </div>
      <div ref={bodyRef} className="px-4 py-3 text-[13px] leading-relaxed">
        {shown === 'edit' && io !== null ? (
          <DocEditor
            io={io}
            path={path}
            version={null}
            onSaved={() => setVersion((v) => v + 1)}
            onDirtyChange={(d) => {
              dirty.current = d;
            }}
          />
        ) : doc.state === 'loading' ? (
          <Loading label={t`file…`} />
        ) : doc.state === 'error' ? (
          <ErrorBox message={doc.error} onRetry={() => setVersion((v) => v + 1)} />
        ) : (
          <>
            {above}
            {doc.content === '' ? (
              <p className="font-mono text-[11px] text-ink-faint">
                <Trans>this file is empty</Trans>
              </p>
            ) : shown === 'preview' ? (
              <Markdown text={doc.content} />
            ) : (
              <pre className="font-mono text-[12px] leading-relaxed whitespace-pre-wrap break-words text-ink">
                {doc.content}
              </pre>
            )}
          </>
        )}
      </div>
    </div>
  );
}
