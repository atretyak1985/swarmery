// The Code place's open files, one tab each, over the viewer. The list and
// the active tab are CodePlace's state (the active file is the URL's ?file=);
// this component only draws them and reports clicks. × or a middle click
// closes a tab; closing the active one hands focus to a neighbour (closeTab).

import { useLingui } from '@lingui/react/macro';

/** `tabs` with `path` appended, unless it is already open (then `tabs` itself). */
export function openTab(tabs: readonly string[], path: string): readonly string[] {
  return tabs.includes(path) ? tabs : [...tabs, path];
}

/**
 * `tabs` without `path`, and what is active after: the same tab when an
 * inactive one closed; otherwise the right neighbour, the left one when the
 * closed tab was last, or null when it was the only one.
 */
export function closeTab(
  tabs: readonly string[],
  active: string | null,
  path: string,
): { tabs: string[]; active: string | null } {
  const i = tabs.indexOf(path);
  const rest = tabs.filter((p) => p !== path);
  if (active !== path) return { tabs: rest, active };
  return { tabs: rest, active: rest[i] ?? rest[i - 1] ?? null };
}

function baseName(path: string): string {
  return path.slice(path.lastIndexOf('/') + 1);
}

export interface FileTabsProps {
  tabs: readonly string[];
  active: string | null;
  onActivate: (path: string) => void;
  onClose: (path: string) => void;
}

export function FileTabs({ tabs, active, onActivate, onClose }: FileTabsProps): JSX.Element | null {
  const { t } = useLingui();
  if (tabs.length === 0) return null;
  return (
    <div role="tablist" aria-label={t`Open files`} className="flex shrink-0 overflow-x-auto border-b border-line bg-surface">
      {tabs.map((path) => {
        const selected = path === active;
        const name = baseName(path);
        return (
          <div
            key={path}
            role="tab"
            aria-selected={selected}
            tabIndex={selected ? 0 : -1}
            title={path}
            onClick={() => {
              onActivate(path);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                onActivate(path);
              } else if (e.key === 'Delete') {
                e.preventDefault();
                onClose(path);
              }
            }}
            onMouseDown={(e) => {
              // Keeps the browser's middle-click autoscroll from starting.
              if (e.button === 1) e.preventDefault();
            }}
            onAuxClick={(e) => {
              if (e.button !== 1) return;
              e.preventDefault();
              onClose(path);
            }}
            className={`group flex max-w-[220px] shrink-0 cursor-pointer items-center gap-1.5 border-r border-line px-3 py-1.5 font-mono text-[12px] transition-colors ${
              selected ? 'bg-bg text-ink shadow-[inset_0_-2px_0_var(--color-brand)]' : 'text-ink-dim hover:text-ink'
            }`}
          >
            <span className="min-w-0 truncate">{name}</span>
            <button
              type="button"
              aria-label={t`Close ${name}`}
              tabIndex={-1}
              onClick={(e) => {
                e.stopPropagation();
                onClose(path);
              }}
              className="shrink-0 rounded px-0.5 text-ink-faint opacity-60 transition-opacity hover:bg-surface2 hover:text-ink group-hover:opacity-100"
            >
              ×
            </button>
          </div>
        );
      })}
    </div>
  );
}
