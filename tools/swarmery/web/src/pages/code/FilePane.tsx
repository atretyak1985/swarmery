// The Code place's right pane for the active file: its content in the
// read-only viewer, or — for a file git sees as changed — its working-tree
// diff, behind a File / Diff switch.
//
// Nothing here is editable, so a markdown file opens rendered (Preview); its
// raw text stays one click away under File.
//
// What cannot be shown says why instead: a binary file, a file over 1 MB, a
// secret file (the server answers 403 code=secret_file and sends no content).
//
// Fresh without a reload: every POLL_MS, while the tab is visible, the file is
// asked for again and re-rendered only when its hash changed. Only the active
// tab has a pane, so only the active file is polled.
//
// CodeViewer (CodeMirror) is lazy: it and every language pack stay out of the
// entry chunk (scripts/check-entry-chunk.mjs).

import { Trans, useLingui } from '@lingui/react/macro';
import { lazy, type ReactNode, Suspense, useEffect, useRef, useState } from 'react';
import { fetchSourceDiff, fetchSourceFile, SourceError } from '../../api/source';
import type { SourceDiff, SourceFile, SourceStatus } from '../../api/types';
import { splitPatch } from '../../components/DiffView';
import { Empty, ErrorBox, Loading } from '../../components/ui';
import { Markdown } from '../../lib/markdown';
import { POLL_MS } from './useSourceTree';

const CodeViewer = lazy(() => import('./CodeViewer'));

type Failed = { status: 'error'; message: string; secret: boolean };

function failed(err: unknown): Failed {
  const secret = err instanceof SourceError && err.code === 'secret_file';
  return { status: 'error', message: err instanceof Error ? err.message : String(err), secret };
}

type Load<T> = { status: 'loading' } | Failed | { status: 'ok'; value: T };

export interface FilePaneProps {
  slug: string;
  rootId: string;
  /** Root-relative path of the open file. */
  path: string;
  /** Its git change state; a non-null one offers the Diff view. */
  status: SourceStatus | null;
  /** Shown at the left of the pane's toolbar (the path's breadcrumbs). */
  header?: ReactNode;
}

function lineClass(line: string): string {
  if (line.startsWith('+++') || line.startsWith('---')) return 'text-ink-faint';
  if (line.startsWith('+')) return 'text-green';
  if (line.startsWith('-')) return 'text-red';
  if (line.startsWith('@@')) return 'text-blue';
  if (line.startsWith(' ') || line === '') return 'text-ink-2';
  return 'text-ink-faint';
}

function PatchView({ diff }: { diff: SourceDiff }): JSX.Element {
  const sections = splitPatch(diff.patch);
  return (
    <div data-testid="source-diff" className="h-full overflow-auto">
      {sections.length === 0 ? (
        <Empty>
          <Trans>No changes against HEAD.</Trans>
        </Empty>
      ) : (
        sections.map((s, i) => (
          <pre
            key={`${s.path}-${String(i)}`}
            className="m-0 border-b border-line px-3 py-2 font-mono text-[12px] leading-relaxed last:border-b-0"
          >
            {s.body.split('\n').map((line, j) => (
              <span key={String(j)} className={`block whitespace-pre ${lineClass(line)}`}>
                {`${line}\n`}
              </span>
            ))}
          </pre>
        ))
      )}
      {diff.truncated && (
        <p className="px-3 py-2 font-mono text-[11px] text-ink-faint">
          <Trans>diff truncated — open a terminal to read the rest</Trans>
        </p>
      )}
    </div>
  );
}

type Mode = 'preview' | 'file' | 'diff';

function isMarkdownPath(path: string): boolean {
  return /\.(md|markdown)$/i.test(path);
}

function initialMode(path: string): Mode {
  return isMarkdownPath(path) ? 'preview' : 'file';
}

function ModeSwitch({
  mode,
  modes,
  onMode,
}: {
  mode: Mode;
  modes: readonly Mode[];
  onMode: (m: Mode) => void;
}): JSX.Element {
  const { t } = useLingui();
  const labels: Record<Mode, string> = { preview: t`Preview`, file: t`File`, diff: t`Diff` };
  const btn = (m: Mode): JSX.Element => (
    <button
      key={m}
      type="button"
      aria-pressed={mode === m}
      onClick={() => {
        onMode(m);
      }}
      className={`rounded px-2 py-0.5 font-mono text-[11px] transition-colors ${
        mode === m ? 'bg-surface2 text-ink' : 'text-ink-dim hover:text-ink'
      }`}
    >
      {labels[m]}
    </button>
  );
  return (
    <div role="group" aria-label={t`View`} className="flex shrink-0 gap-0.5 rounded-md border border-line p-0.5">
      {modes.map(btn)}
    </div>
  );
}

export function FilePane({ slug, rootId, path, status, header }: FilePaneProps): JSX.Element {
  const { t } = useLingui();
  const [file, setFile] = useState<Load<SourceFile>>({ status: 'loading' });
  const [diff, setDiff] = useState<Load<SourceDiff>>({ status: 'loading' });
  const markdown = isMarkdownPath(path);
  const [mode, setMode] = useState<Mode>(() => initialMode(path));
  const hashRef = useRef<string | null>(null);

  // A new file: load it, then poll it while the tab is visible.
  useEffect(() => {
    let live = true;
    hashRef.current = null;
    setFile({ status: 'loading' });
    setDiff({ status: 'loading' });
    setMode(initialMode(path));
    const load = (): void => {
      fetchSourceFile(slug, rootId, path)
        .then((f) => {
          if (!live || f.hash === hashRef.current) return;
          hashRef.current = f.hash;
          setFile({ status: 'ok', value: f });
        })
        .catch((err: unknown) => {
          if (!live) return;
          hashRef.current = null;
          const next = failed(err);
          // The same refusal on every poll is not a new state.
          setFile((prev) => (prev.status === 'error' && prev.message === next.message ? prev : next));
        });
    };
    load();
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') load();
    }, POLL_MS);
    return () => {
      live = false;
      window.clearInterval(id);
    };
  }, [slug, rootId, path]);

  const hash = file.status === 'ok' ? file.value.hash : null;
  const showDiff = status !== null && mode === 'diff';

  // The diff is (re)read on every switch to it and whenever the file changed.
  useEffect(() => {
    if (!showDiff) return;
    let live = true;
    // A diff already shown stays up while the fresh one loads.
    fetchSourceDiff(slug, rootId, path)
      .then((d) => {
        if (live) setDiff({ status: 'ok', value: d });
      })
      .catch((err: unknown) => {
        if (live) setDiff(failed(err));
      });
    return () => {
      live = false;
    };
  }, [showDiff, slug, rootId, path, hash]);

  let body: JSX.Element;
  if (showDiff) {
    if (diff.status === 'loading') body = <Loading label={t`loading diff…`} />;
    else if (diff.status === 'error') body = <ErrorBox message={diff.message} />;
    else body = <PatchView diff={diff.value} />;
  } else if (file.status === 'loading') body = <Loading label={t`loading file…`} />;
  else if (file.status === 'error')
    body = file.secret ? (
      <Empty>
        <Trans>Secret file — open it in a terminal.</Trans>
      </Empty>
    ) : (
      <ErrorBox message={file.message} />
    );
  else if (file.value.binary)
    body = (
      <Empty>
        <Trans>Binary file — nothing to show.</Trans>
      </Empty>
    );
  else if (file.value.truncated)
    body = (
      <Empty>
        <Trans>This file is larger than 1 MB — open it in a terminal.</Trans>
      </Empty>
    );
  else if (markdown && mode === 'preview')
    body = (
      <div data-testid="source-markdown" className="h-full overflow-auto px-5 py-4 text-[13px] leading-relaxed">
        {file.value.content === '' ? (
          <Empty>
            <Trans>This file is empty.</Trans>
          </Empty>
        ) : (
          <Markdown text={file.value.content} codeLabels />
        )}
      </div>
    );
  else
    body = (
      <Suspense fallback={<Loading label={t`loading viewer…`} />}>
        <CodeViewer content={file.value.content} language={file.value.language} />
      </Suspense>
    );

  const modes: Mode[] = [...(markdown ? (['preview'] as const) : []), 'file', ...(status !== null ? (['diff'] as const) : [])];

  return (
    <div className="flex h-full min-h-0 flex-col">
      {(header !== undefined || modes.length > 1) && (
        <div className="flex shrink-0 items-center gap-2 border-b border-line px-3 py-1.5">
          <div className="min-w-0 flex-1">{header}</div>
          {modes.length > 1 && <ModeSwitch mode={mode} modes={modes} onMode={setMode} />}
        </div>
      )}
      <div className="min-h-0 flex-1">{body}</div>
    </div>
  );
}
