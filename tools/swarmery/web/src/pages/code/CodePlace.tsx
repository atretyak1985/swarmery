// The Code place — /p/:slug/code. A resizable left pane holds the root
// switcher over the project's folder tree; the right pane holds the open
// files as tabs, the active one's path (breadcrumbs) and its FilePane.
//
// The URL is the selection (codeUrl.ts): `?root=` the root id, `?file=` the
// active file. A file named in the URL has its folders unfolded on arrival
// and opens a tab. The tab list itself is page state: a root switch closes
// every tab. The tree width is the operator's (localStorage, 200–600 px, 300
// by default).

import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';
import { fetchSourceRoots } from '../../api/source';
import type { SourceEntry, SourceRoot, SourceStatus } from '../../api/types';
import { Empty, ErrorBox, Loading } from '../../components/ui';
import { Breadcrumbs } from './Breadcrumbs';
import { readCodeUrl, writeCodeUrl } from './codeUrl';
import { FilePane } from './FilePane';
import { closeTab, FileTabs, openTab } from './FileTabs';
import { RootSwitcher, defaultRootId } from './RootSwitcher';
import { SourceTree } from './SourceTree';
import { useSourceTree } from './useSourceTree';

export const TREE_WIDTH_KEY = 'swarmery.code.treeWidth';
export const TREE_WIDTH_MIN = 200;
export const TREE_WIDTH_MAX = 600;
export const TREE_WIDTH_DEFAULT = 300;
/** px moved by one arrow key on the resize handle. */
const TREE_WIDTH_STEP = 16;

function clampWidth(w: number): number {
  return Math.min(TREE_WIDTH_MAX, Math.max(TREE_WIDTH_MIN, Math.round(w)));
}

function loadWidth(): number {
  try {
    const raw = window.localStorage.getItem(TREE_WIDTH_KEY);
    const n = raw === null ? Number.NaN : Number(raw);
    return Number.isFinite(n) ? clampWidth(n) : TREE_WIDTH_DEFAULT;
  } catch {
    return TREE_WIDTH_DEFAULT;
  }
}

function saveWidth(w: number): void {
  try {
    window.localStorage.setItem(TREE_WIDTH_KEY, String(w));
  } catch {
    /* storage unavailable (private mode): the width just does not persist */
  }
}

/** The folders above a root-relative file path: "a/b/c.ts" → ["a", "a/b"]. */
function ancestors(file: string): string[] {
  const parts = file.split('/');
  const out: string[] = [];
  for (let i = 1; i < parts.length; i += 1) out.push(parts.slice(0, i).join('/'));
  return out;
}

type RootsState = { status: 'loading' } | { status: 'error'; message: string } | { status: 'ok'; roots: SourceRoot[] };

/** The git status the tree listed for `file` (null until its folder is listed). */
function statusOf(entries: Readonly<Record<string, SourceEntry[] | undefined>>, file: string): SourceStatus | null {
  const cut = file.lastIndexOf('/');
  const dir = cut < 0 ? '' : file.slice(0, cut);
  const name = file.slice(cut + 1);
  return entries[dir]?.find((e) => e.name === name)?.status ?? null;
}

function ResizeHandle({ width, onWidth }: { width: number; onWidth: (w: number) => void }): JSX.Element {
  const { t } = useLingui();
  const drag = useRef<{ x: number; w: number } | null>(null);
  return (
    // A focusable separator is a widget: it takes the arrow keys and the drag.
    <div
      role="separator"
      aria-label={t`Resize the file tree`}
      aria-orientation="vertical"
      aria-valuenow={width}
      aria-valuemin={TREE_WIDTH_MIN}
      aria-valuemax={TREE_WIDTH_MAX}
      tabIndex={0}
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        e.preventDefault();
        drag.current = { x: e.clientX, w: width };
        try {
          e.currentTarget.setPointerCapture(e.pointerId);
        } catch {
          /* no pointer capture (jsdom, a synthetic pointer) */
        }
      }}
      onPointerMove={(e) => {
        const d = drag.current;
        if (d !== null) onWidth(clampWidth(d.w + e.clientX - d.x));
      }}
      onPointerUp={(e) => {
        drag.current = null;
        try {
          e.currentTarget.releasePointerCapture(e.pointerId);
        } catch {
          /* capture was never taken */
        }
      }}
      onPointerCancel={() => {
        drag.current = null;
      }}
      onKeyDown={(e) => {
        if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
        e.preventDefault();
        onWidth(clampWidth(width + (e.key === 'ArrowRight' ? TREE_WIDTH_STEP : -TREE_WIDTH_STEP)));
      }}
      className="w-1 shrink-0 cursor-col-resize bg-line transition-colors hover:bg-brand/60 focus-visible:bg-brand focus-visible:outline-none"
    />
  );
}

export function CodePlace(): JSX.Element {
  const { slug = '' } = useParams<{ slug: string }>();
  const { t } = useLingui();
  const [searchParams, setSearchParams] = useSearchParams();
  const sel = readCodeUrl(searchParams);

  const [roots, setRoots] = useState<RootsState>({ status: 'loading' });
  const [width, setWidth] = useState(loadWidth);

  useEffect(() => {
    if (slug === '') return;
    let live = true;
    setRoots({ status: 'loading' });
    fetchSourceRoots(slug)
      .then((list) => {
        if (live) setRoots({ status: 'ok', roots: list });
      })
      .catch((err: unknown) => {
        if (live) setRoots({ status: 'error', message: err instanceof Error ? err.message : String(err) });
      });
    return () => {
      live = false;
    };
  }, [slug]);

  const rootList = roots.status === 'ok' ? roots.roots : [];
  // A ?root= that is not (or no longer) one of the project's roots falls back to the default.
  const rootId =
    sel.root !== undefined && rootList.some((r) => r.id === sel.root) ? sel.root : defaultRootId(rootList);
  const tree = useSourceTree(slug, rootId);
  const selectedPath = sel.file ?? null;

  // The open tabs, for this root; the active one is the URL's ?file=. A new
  // root starts over from the active file alone (none after a root switch,
  // which clears ?file=; the URL's file when the roots first arrive).
  const [tabs, setTabs] = useState<readonly string[]>([]);
  const [tabsRoot, setTabsRoot] = useState(rootId);
  if (tabsRoot !== rootId) {
    setTabsRoot(rootId);
    setTabs(selectedPath === null ? [] : [selectedPath]);
  }
  useEffect(() => {
    if (selectedPath !== null) setTabs((prev) => openTab(prev, selectedPath));
  }, [selectedPath]);

  // Unfold the folders of a file named in the URL, once per root + file.
  const unfolded = useRef('');
  const { expand } = tree;
  useEffect(() => {
    if (rootId === null || selectedPath === null) return;
    const key = `${rootId}\n${selectedPath}`;
    if (unfolded.current === key) return;
    unfolded.current = key;
    for (const dir of ancestors(selectedPath)) expand(dir);
  }, [rootId, selectedPath, expand]);

  const onWidth = useCallback((w: number): void => {
    setWidth(w);
    saveWidth(w);
  }, []);

  const onRoot = (id: string): void => {
    setSearchParams(writeCodeUrl(searchParams, { root: id, file: undefined }));
  };
  const onOpen = (path: string): void => {
    setSearchParams(writeCodeUrl(searchParams, { root: rootId ?? undefined, file: path }));
  };
  const onCloseTab = (path: string): void => {
    const next = closeTab(tabs, selectedPath, path);
    setTabs(next.tabs);
    if (next.active !== selectedPath)
      setSearchParams(writeCodeUrl(searchParams, { root: rootId ?? undefined, file: next.active ?? undefined }));
  };
  const onFolder = (dir: string): void => {
    for (const d of [...ancestors(dir), dir]) expand(d);
  };

  const rootListing = tree.entries[''];
  const rootError = tree.errors[''];
  let body: JSX.Element;
  if (roots.status === 'loading') body = <Loading label={t`loading roots…`} />;
  else if (roots.status === 'error') body = <ErrorBox message={roots.message} />;
  else if (rootList.length === 0)
    body = (
      <Empty>
        <Trans>This project has no source folder to show.</Trans>
      </Empty>
    );
  else if (rootListing === undefined && rootError !== undefined)
    body = (
      <ErrorBox
        message={rootError}
        onRetry={() => {
          tree.refresh(true);
        }}
      />
    );
  else if (rootListing === undefined) body = <Loading label={t`loading tree…`} />;
  else if (rootListing.length === 0)
    body = (
      <Empty>
        <Trans>This folder is empty.</Trans>
      </Empty>
    );
  else
    body = (
      <SourceTree
        entries={tree.entries}
        expanded={tree.expanded}
        errors={tree.errors}
        selectedPath={selectedPath}
        onExpand={tree.expand}
        onCollapse={tree.collapse}
        onOpen={onOpen}
      />
    );

  return (
    <div className="flex h-full min-h-0 w-full">
      <aside style={{ width }} className="flex min-h-0 shrink-0 flex-col border-r border-line bg-surface">
        {roots.status === 'ok' && rootList.length > 0 && (
          <div className="border-b border-line p-2">
            <RootSwitcher
              roots={rootList}
              value={rootId}
              onChange={onRoot}
              onRefresh={() => {
                tree.refresh(true);
              }}
            />
          </div>
        )}
        <div className="min-h-0 flex-1 overflow-auto px-1">{body}</div>
      </aside>
      <ResizeHandle width={width} onWidth={onWidth} />
      <section data-testid="code-viewer-slot" className="flex min-h-0 min-w-0 flex-1 flex-col">
        <FileTabs tabs={tabs} active={selectedPath} onActivate={onOpen} onClose={onCloseTab} />
        {selectedPath === null || rootId === null ? (
          <p className="p-4 text-[12.5px] text-ink-dim">
            <Trans>Pick a file in the tree.</Trans>
          </p>
        ) : (
          <div className="min-h-0 flex-1">
            <FilePane
              key={`${rootId}\n${selectedPath}`}
              slug={slug}
              rootId={rootId}
              path={selectedPath}
              status={statusOf(tree.entries, selectedPath)}
              header={<Breadcrumbs path={selectedPath} onFolder={onFolder} />}
            />
          </div>
        )}
      </section>
    </div>
  );
}
