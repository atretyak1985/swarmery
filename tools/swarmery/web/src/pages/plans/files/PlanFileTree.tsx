// Files mode's right rail: the plan dir as a tree. A click on a file opens it
// (a new tab, or the tab it already has); a click on a folder unfolds it. The
// folders on the way to the open file unfold on their own. `marked` (the
// planning wizard's review stop: the files the stage just wrote) puts a dot on
// those files and unfolds their folders too.
//
// The rail is the session rail's twin (pages/detail/SessionRail): 220–260px,
// collapsing to a 28px strip through the same panel state (`rail` in
// lib/panels — one right-rail preference for the app, toggled by the same
// shortcut), and a header in the same "word · what it is" form.

import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useMemo, useState } from 'react';
import { PanelIcon } from '../../../components/PanelIcon';
import { Empty, ErrorBox, Loading } from '../../../components/ui';
import { togglePanel, usePanels } from '../../../lib/panels';
import { ancestorsOf, buildTree, type FileTreeNode } from './fileTree';
import type { PlanFilesList } from './usePlanFiles';

const INDENT_PX = 14;

export interface PlanFileTreeProps {
  list: PlanFilesList;
  onRetry: () => void;
  activePath: string | null;
  onOpen: (path: string) => void;
  marked?: ((path: string) => boolean) | undefined;
}

export function PlanFileTree({ list, onRetry, activePath, onOpen, marked }: PlanFileTreeProps): JSX.Element {
  const { t } = useLingui();
  const { rail: collapsed } = usePanels();
  const files = list.state === 'ready' ? list.files : null;
  const tree = useMemo(() => (files === null ? [] : buildTree(files)), [files]);

  const [expanded, setExpanded] = useState<ReadonlySet<string>>(
    () => new Set(activePath !== null ? ancestorsOf(activePath) : []),
  );
  // The open file's folders unfold, whichever way it was opened (a URL, a tab).
  useEffect(() => {
    if (activePath === null) return;
    const up = ancestorsOf(activePath);
    setExpanded((prev) => (up.every((d) => prev.has(d)) ? prev : new Set([...prev, ...up])));
  }, [activePath]);
  // The marked files' folders unfold once per listing — in the same render
  // the listing arrives in, so a marked file is never one frame late.
  const [unfoldedFor, setUnfoldedFor] = useState<typeof files>(null);
  if (files !== null && marked !== undefined && unfoldedFor !== files) {
    setUnfoldedFor(files);
    const up = files.filter((f) => f.type === 'file' && marked(f.path)).flatMap((f) => ancestorsOf(f.path));
    if (up.length > 0) setExpanded((prev) => (up.every((d) => prev.has(d)) ? prev : new Set([...prev, ...up])));
  }
  const toggle = (path: string): void =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });

  return (
    <aside
      aria-label={t`plan files`}
      className={`flex min-h-0 shrink-0 flex-col overflow-y-auto rounded-xl border border-line bg-bg ${
        collapsed ? 'desk:w-7' : 'desk:w-[220px] wide:w-[260px]'
      }`}
    >
      <div className={collapsed ? 'contents desk:hidden' : 'contents'}>
        <div className="sticky top-0 z-[2] flex items-center gap-2 border-b border-line bg-surface2 px-3.5 py-3 font-mono text-[10px] leading-[normal]">
          <span className="tracking-[0.12em] text-ink-2 uppercase">
            <Trans>files</Trans>
          </span>
          <span className="min-w-0 text-ink-faint">
            · <Trans>what this plan is made of</Trans>
          </span>
          <button
            type="button"
            onClick={() => togglePanel('rail')}
            aria-label={t`collapse plan files · \\`}
            data-tip={t`collapse plan files · \\`}
            className="ml-auto hidden h-5 w-[22px] shrink-0 place-items-center rounded-[5px] bg-transparent p-0 text-ink-dim transition-colors hover:bg-surface2 hover:text-ink desk:grid"
          >
            <PanelIcon side="right" />
          </button>
        </div>
        <div className="px-1.5 py-2">
          {list.state === 'loading' ? (
            <Loading label={t`files…`} />
          ) : list.state === 'error' ? (
            <ErrorBox message={list.error} onRetry={onRetry} />
          ) : tree.length === 0 ? (
            <Empty>
              <Trans>this plan has no files yet</Trans>
            </Empty>
          ) : (
            <ul role="tree" aria-label={t`plan files`} className="space-y-px">
              {tree.map((node) => (
                <TreeRow
                  key={node.path}
                  node={node}
                  level={1}
                  expanded={expanded}
                  activePath={activePath}
                  onToggle={toggle}
                  onOpen={onOpen}
                  marked={marked}
                />
              ))}
            </ul>
          )}
          {list.state === 'ready' && list.truncated && (
            <p className="mt-2 px-2 font-mono text-[10px] text-amber">
              <Trans>the list is cut short — the plan has more files than are shown</Trans>
            </p>
          )}
        </div>
      </div>
      {collapsed && (
        <button
          type="button"
          onClick={() => togglePanel('rail')}
          aria-label={t`expand plan files · \\`}
          data-tip={t`expand plan files · \\`}
          className="hidden flex-1 flex-col items-center gap-2.5 py-3.5 transition-colors hover:bg-surface2 desk:flex"
        >
          <PanelIcon side="right" className="text-ink-dim" />
          <span
            aria-hidden="true"
            className="rotate-180 font-mono text-[10px] leading-[normal] tracking-[0.12em] text-ink-faint uppercase [writing-mode:vertical-rl]"
          >
            <Trans>files</Trans>
          </span>
        </button>
      )}
    </aside>
  );
}

function TreeRow({
  node,
  level,
  expanded,
  activePath,
  onToggle,
  onOpen,
  marked,
}: {
  node: FileTreeNode;
  level: number;
  expanded: ReadonlySet<string>;
  activePath: string | null;
  onToggle: (path: string) => void;
  onOpen: (path: string) => void;
  marked?: ((path: string) => boolean) | undefined;
}): JSX.Element {
  const { t } = useLingui();
  const isDir = node.type === 'dir';
  const isMarked = !isDir && marked?.(node.path) === true;
  const open = isDir && expanded.has(node.path);
  const selected = !isDir && node.path === activePath;
  return (
    <li role="none">
      <button
        type="button"
        role="treeitem"
        aria-level={level}
        aria-expanded={isDir ? open : undefined}
        aria-selected={isDir ? undefined : selected}
        title={isMarked ? t`${node.path} — written by this stage` : node.path}
        data-marked={isMarked ? '' : undefined}
        onClick={() => (isDir ? onToggle(node.path) : onOpen(node.path))}
        style={{ paddingLeft: 6 + (level - 1) * INDENT_PX }}
        className={`flex w-full min-w-0 items-center gap-1.5 truncate rounded-md py-1 pr-2 text-left font-mono text-[11.5px] transition-colors ${
          selected ? 'bg-surface2 text-brand' : isDir ? 'text-ink-dim hover:text-ink' : 'text-ink hover:bg-surface2/60'
        }`}
      >
        <span aria-hidden="true" className="w-3 shrink-0 text-center text-ink-faint">
          {isDir ? (open ? '▾' : '▸') : ''}
        </span>
        {node.name}
        {isMarked && <span aria-hidden="true" className="ml-auto h-1.5 w-1.5 shrink-0 rounded-full bg-brand" />}
      </button>
      {open && node.children.length > 0 && (
        <ul role="group" className="space-y-px">
          {node.children.map((child) => (
            <TreeRow
              key={child.path}
              node={child}
              level={level + 1}
              expanded={expanded}
              activePath={activePath}
              onToggle={onToggle}
              onOpen={onOpen}
              marked={marked}
            />
          ))}
        </ul>
      )}
    </li>
  );
}
