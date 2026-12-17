// The Code place's folder tree — a WAI-ARIA tree view without a library.
//
// The rows are flat (aria-level / aria-setsize / aria-posinset carry the
// nesting) with one roving tab stop. Keys: ↑/↓ the visible neighbour, Home/End
// the ends, → expands a folder then steps into its first child, ← collapses a
// folder then steps out to the parent, Enter opens a file (or toggles a
// folder). A click toggles a folder and opens a file.
//
// A row reads chevron → icon → name: folders carry the fold chevron, files leave
// its column empty so every icon of one level lines up. A child level starts
// under its parent's icon.
//
// Marks: a git-ignored entry is dimmed, a secret carries the lock icon, a changed entry
// shows its status letter (A/M/D/U/R) on the right and its name in the status
// colour (deleted also struck through), a folder with changes below it a dot.

import { useLingui } from '@lingui/react/macro';
import { useMemo, useRef, useState } from 'react';
import type { SourceEntry, SourceStatus } from '../../api/types';
import { EntryIcon } from './EntryIcon';

/** Indent per nesting level, px. */
export const INDENT_PX = 19;
const BASE_PAD_PX = 6;
/** What a note line adds to reach the name column: the chevron and icon columns with their gaps. */
const NAME_COL_PX = 41;

const STATUS_LETTER: Record<SourceStatus, string> = {
  added: 'A',
  modified: 'M',
  deleted: 'D',
  untracked: 'U',
  renamed: 'R',
};

const STATUS_TONE: Record<SourceStatus, string> = {
  added: 'text-green',
  untracked: 'text-green',
  modified: 'text-blue',
  renamed: 'text-blue',
  deleted: 'text-red line-through',
};

export interface SourceTreeProps {
  /** path → children of every listed folder ("" = the root). */
  entries: Readonly<Record<string, SourceEntry[] | undefined>>;
  expanded: ReadonlySet<string>;
  /** path → the error of that folder's last listing. */
  errors: Readonly<Record<string, string | undefined>>;
  /** Root-relative path of the selected file, if any. */
  selectedPath: string | null;
  onExpand: (path: string) => void;
  onCollapse: (path: string) => void;
  /** A file was clicked or Enter was pressed on it. */
  onOpen: (path: string) => void;
}

interface ItemRow {
  kind: 'item';
  path: string;
  parent: string;
  entry: SourceEntry;
  level: number;
  posinset: number;
  setsize: number;
}

/** A non-focusable line under an expanded folder: still loading, failed, or empty. */
interface NoteRow {
  kind: 'note';
  key: string;
  level: number;
  note: 'loading' | 'empty' | 'error';
  text?: string | undefined;
}

type Row = ItemRow | NoteRow;

function joinPath(parent: string, name: string): string {
  return parent === '' ? name : `${parent}/${name}`;
}

function isDir(e: SourceEntry): boolean {
  return e.type === 'dir';
}

/** The visible rows, depth-first through the expanded folders. */
function flatten(props: Pick<SourceTreeProps, 'entries' | 'expanded' | 'errors'>): Row[] {
  const out: Row[] = [];
  const walk = (dir: string, level: number): void => {
    const list = props.entries[dir];
    const err = props.errors[dir];
    if (list === undefined) {
      // The root's own states are the page's to show.
      if (dir !== '') out.push({ kind: 'note', key: `${dir}#note`, level, note: err === undefined ? 'loading' : 'error', text: err });
      return;
    }
    if (err !== undefined && dir !== '') out.push({ kind: 'note', key: `${dir}#error`, level, note: 'error', text: err });
    if (list.length === 0 && dir !== '') out.push({ kind: 'note', key: `${dir}#empty`, level, note: 'empty' });
    list.forEach((entry, i) => {
      const path = joinPath(dir, entry.name);
      out.push({ kind: 'item', path, parent: dir, entry, level, posinset: i + 1, setsize: list.length });
      if (isDir(entry) && props.expanded.has(path)) walk(path, level + 1);
    });
  };
  walk('', 1);
  return out;
}

export function SourceTree(props: SourceTreeProps): JSX.Element {
  const { entries, expanded, errors, selectedPath, onExpand, onCollapse, onOpen } = props;
  const { t } = useLingui();
  const rows = useMemo(() => flatten({ entries, expanded, errors }), [entries, expanded, errors]);
  const items = useMemo(() => rows.filter((r): r is ItemRow => r.kind === 'item'), [rows]);
  const [focusPath, setFocusPath] = useState<string | null>(null);
  const refs = useRef(new Map<string, HTMLLIElement>());

  // The one tab stop: the focused row, else the selected one, else the first.
  const has = (p: string | null): p is string => p !== null && items.some((r) => r.path === p);
  const tabStop = has(focusPath) ? focusPath : has(selectedPath) ? selectedPath : (items[0]?.path ?? null);

  const focusRow = (path: string | undefined): void => {
    if (path === undefined) return;
    setFocusPath(path);
    refs.current.get(path)?.focus();
  };

  const toggle = (row: ItemRow): void => {
    if (expanded.has(row.path)) onCollapse(row.path);
    else onExpand(row.path);
  };

  const onKeyDown = (e: React.KeyboardEvent<HTMLLIElement>, row: ItemRow): void => {
    const i = items.findIndex((r) => r.path === row.path);
    const dir = isDir(row.entry);
    const open = dir && expanded.has(row.path);
    switch (e.key) {
      case 'ArrowDown':
        focusRow(items[i + 1]?.path);
        break;
      case 'ArrowUp':
        focusRow(items[i - 1]?.path);
        break;
      case 'Home':
        focusRow(items[0]?.path);
        break;
      case 'End':
        focusRow(items[items.length - 1]?.path);
        break;
      case 'ArrowRight':
        if (dir && !open) onExpand(row.path);
        else if (open) {
          const child = items[i + 1];
          if (child?.parent === row.path) focusRow(child.path);
        }
        break;
      case 'ArrowLeft':
        if (open) onCollapse(row.path);
        else if (row.parent !== '') focusRow(row.parent);
        break;
      case 'Enter':
        if (dir) toggle(row);
        else onOpen(row.path);
        break;
      default:
        return;
    }
    e.preventDefault();
  };

  return (
    <ul role="tree" aria-label={t`Source files`} className="py-1 text-[13px] select-none">
      {rows.map((row) => {
        const pad = `${String(BASE_PAD_PX + (row.level - 1) * INDENT_PX)}px`;
        if (row.kind === 'note') {
          return (
            <li
              key={row.key}
              role="none"
              style={{ paddingLeft: `${String(BASE_PAD_PX + (row.level - 1) * INDENT_PX + NAME_COL_PX)}px` }}
              className={`py-[3px] text-[12px] ${row.note === 'error' ? 'text-red' : 'text-ink-faint'}`}
            >
              {row.note === 'loading' ? t`loading…` : row.note === 'empty' ? t`(empty)` : row.text}
            </li>
          );
        }
        const { entry, path } = row;
        const dir = isDir(entry);
        const open = dir && expanded.has(path);
        const selected = path === selectedPath;
        const status = entry.status;
        const statusLabel =
          status === 'added'
            ? t`added`
            : status === 'modified'
              ? t`modified`
              : status === 'deleted'
                ? t`deleted`
                : status === 'untracked'
                  ? t`untracked`
                  : status === 'renamed'
                    ? t`renamed`
                    : '';
        return (
          <li
            key={path}
            ref={(el) => {
              if (el === null) refs.current.delete(path);
              else refs.current.set(path, el);
            }}
            role="treeitem"
            data-path={path}
            aria-level={row.level}
            aria-setsize={row.setsize}
            aria-posinset={row.posinset}
            aria-expanded={dir ? open : undefined}
            aria-selected={selected}
            tabIndex={path === tabStop ? 0 : -1}
            style={{ paddingLeft: pad }}
            onFocus={() => {
              setFocusPath(path);
            }}
            onClick={() => {
              setFocusPath(path);
              if (dir) toggle(row);
              else onOpen(path);
            }}
            onKeyDown={(e) => {
              onKeyDown(e, row);
            }}
            className={`flex h-6 cursor-pointer items-center rounded pr-2 outline-none focus-visible:ring-1 focus-visible:ring-brand ${
              selected ? 'bg-tree-sel text-ink' : 'text-ink-2 hover:bg-surface2'
            } ${entry.ignored ? 'opacity-60' : ''}`}
          >
            <span aria-hidden="true" className="mr-[5px] h-4 w-4 shrink-0 text-ink-dim">
              {dir && (
                <svg
                  data-chevron={open ? 'open' : 'closed'}
                  viewBox="0 0 16 16"
                  width="16"
                  height="16"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                >
                  <path d={open ? 'M3.5 6 8 10.5 12.5 6' : 'M6 3.5 10.5 8 6 12.5'} />
                </svg>
              )}
            </span>
            <EntryIcon entry={entry} />
            <span className={`ml-1 truncate ${status !== null ? STATUS_TONE[status] : ''}`}>{entry.name}</span>
            {entry.type === 'symlink' && (
              <span className="ml-1 shrink-0 text-ink-faint" data-tip={t`symbolic link`}>
                ↪
              </span>
            )}
            {entry.secret && (
              <span className="sr-only">{t`secret: content is not shown`}</span>
            )}
            {dir && entry.hasChanges && (
              <span
                data-testid="changes-dot"
                data-tip={t`changed files inside`}
                className="ml-1 h-1.5 w-1.5 shrink-0 rounded-full bg-blue"
              />
            )}
            {status !== null && (
              <span
                data-tip={statusLabel}
                className={`ml-auto shrink-0 pl-2 text-[11px] font-semibold ${STATUS_TONE[status].replace(' line-through', '')}`}
              >
                {STATUS_LETTER[status]}
              </span>
            )}
          </li>
        );
      })}
    </ul>
  );
}
