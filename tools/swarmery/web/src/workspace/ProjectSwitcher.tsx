// The "+" after the project tabs (components/ProjectTabs.tsx), in both shells: opens
// a menu with a search input, the filtered project list and an "All projects →" link
// to the project list page. Selecting a project navigates to /p/{slug} (preserving
// the current sub-route tab where possible), which opens its tab. Opening the menu,
// or its refresh button, fetches the project list again. Distinct from
// ProjectDropdown (that filters fleet scope; this NAVIGATES).

import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import type { Project } from '../api/types';
import { projectLabel } from '../lib/format';
import { displaySlug, findProject, sameNamePaths } from '../lib/projectSlug';
import { ProjectTile } from '../components/ProjectTile';
import { isOnboarded, loadOnboardedOnly, saveOnboardedOnly } from '../lib/onboardedFilter';

/** The menu's width, px; keep in step with its `w-[240px]` class. */
const MENU_WIDTH = 240;

export function ProjectSwitcher({
  projects,
  currentSlug,
  /** Current workspace sub-tab (e.g. "board") to preserve across a switch. */
  subPath,
  onRefresh,
}: {
  projects: Project[];
  /** The project in scope, or null for All projects (no project). */
  currentSlug: string | null;
  subPath: string;
  /** Fetches the project list again; rejects when that fails. */
  onRefresh: () => Promise<void>;
}): JSX.Element {
  const navigate = useNavigate();
  const { t } = useLingui();
  const [open, setOpen] = useState(false);
  const [alignRight, setAlignRight] = useState(false);
  const [query, setQuery] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [refreshFailed, setRefreshFailed] = useState(false);
  const [onboardedOnly, setOnboardedOnly] = useState(loadOnboardedOnly);
  const rootRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  const current = findProject(projects, currentSlug);
  const paths = useMemo(() => sameNamePaths(projects), [projects]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    // The current project always stays in the list even when the onboarded-
    // only filter would otherwise drop it — this is a NAVIGATION control, and
    // hiding the project the operator is standing in from its own switcher
    // (e.g. a sub-repo the daemon demoted under its umbrella) would
    // strand them with no way back short of "All projects →".
    const base = onboardedOnly
      ? projects.filter((p) => p.id === current?.id || isOnboarded(p))
      : projects;
    const rows = q === ''
      ? base
      : base.filter((p) =>
          [p.name, p.slug].some((v) => v != null && v.toLowerCase().includes(q)),
        );
    return [...rows].sort((a, b) => projectLabel(a.name, a.slug).localeCompare(projectLabel(b.name, b.slug)));
  }, [projects, query, onboardedOnly, current]);

  useEffect(() => {
    if (!open) return undefined;
    inputRef.current?.focus();
    const onPointerDown = (e: MouseEvent): void => {
      if (rootRef.current !== null && !rootRef.current.contains(e.target as Node)) setOpen(false);
    };
    const onKeyDown = (e: KeyboardEvent): void => {
      if (e.key === 'Escape') {
        setOpen(false);
        buttonRef.current?.focus();
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  const refresh = useCallback((): void => {
    setRefreshing(true);
    setRefreshFailed(false);
    onRefresh()
      .catch(() => setRefreshFailed(true))
      .finally(() => setRefreshing(false));
  }, [onRefresh]);

  // A project attached since the list was fetched shows up without pressing refresh.
  useEffect(() => {
    if (open) refresh();
  }, [open, refresh]);

  const focusOption = (delta: 1 | -1): void => {
    const options = menuRef.current?.querySelectorAll<HTMLButtonElement>('[role="option"]');
    if (options === undefined || options.length === 0) return;
    const list = Array.from(options);
    const idx = list.indexOf(document.activeElement as HTMLButtonElement);
    const next = list[(idx + delta + list.length) % list.length];
    next?.focus();
  };

  const go = (slug: string): void => {
    setOpen(false);
    setQuery('');
    navigate(`/p/${slug}${subPath}`);
  };

  return (
    <div ref={rootRef} className="relative flex shrink-0 items-center">
      <button
        ref={buttonRef}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={t`open a project`}
        onClick={() => {
          // Beside many tabs the button nears the window's edge: open leftwards there.
          const left = buttonRef.current?.getBoundingClientRect().left ?? 0;
          setAlignRight(left + MENU_WIDTH > window.innerWidth);
          setOpen((v) => !v);
        }}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown' && open) {
            e.preventDefault();
            focusOption(1);
          }
        }}
        data-tip={t`open a project`}
        className="grid h-[26px] w-[26px] place-items-center rounded-[7px] text-ink-3 transition-colors hover:bg-base-sel hover:text-ink aria-expanded:bg-base-sel aria-expanded:text-ink"
      >
        <svg aria-hidden="true" viewBox="0 0 12 12" className="h-3 w-3 stroke-current" strokeWidth={1.4} strokeLinecap="round">
          <path d="M6 1.5v9M1.5 6h9" />
        </svg>
      </button>
      {open && (
        <div
          ref={menuRef}
          className={`absolute top-full z-30 mt-1 max-h-[70vh] w-[240px] overflow-hidden rounded-[11px] border border-line-strong bg-field shadow-[0_16px_34px_rgba(0,0,0,0.5)] ${
            alignRight ? 'right-0' : 'left-0'
          }`}
        >
          <div className="flex items-center gap-1.5 border-b border-line p-2">
            <input
              ref={inputRef}
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'ArrowDown') {
                  e.preventDefault();
                  focusOption(1);
                }
              }}
              placeholder={t`search projects…`}
              aria-label={t`search projects`}
              className="min-w-0 flex-1 rounded-[8px] border border-line bg-surface px-2.5 py-1.5 font-mono text-[11px] text-ink outline-none placeholder:text-ink-faint focus:border-ink-dim"
            />
            {/* Not `disabled` while busy: that would drop the keyboard focus. */}
            <button
              type="button"
              onClick={() => {
                if (!refreshing) refresh();
              }}
              aria-busy={refreshing}
              aria-label={t`refresh the project list`}
              title={t`refresh the project list`}
              className="grid h-[26px] w-[26px] shrink-0 place-items-center rounded-[7px] text-ink-3 transition-colors hover:bg-base-sel hover:text-ink"
            >
              <svg
                aria-hidden="true"
                viewBox="0 0 12 12"
                className={`h-3 w-3 fill-none stroke-current ${refreshing ? 'animate-spin' : ''}`}
                strokeWidth={1.4}
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="M10.5 6a4.5 4.5 0 1 1-1.3-3.2L10.5 4M10.5 1.5V4H8" />
              </svg>
            </button>
          </div>
          {refreshFailed && (
            <div role="alert" className="border-b border-line px-3 py-1.5 font-mono text-[10px] text-red">
              <Trans>could not refresh the project list</Trans>
            </div>
          )}
          <div
            role="listbox"
            aria-label={t`projects`}
            onKeyDown={(e) => {
              if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
                e.preventDefault();
                focusOption(e.key === 'ArrowDown' ? 1 : -1);
              }
            }}
            className="max-h-[46vh] overflow-y-auto py-1"
          >
            {filtered.length === 0 ? (
              <div className="px-3 py-2 font-mono text-[11px] text-ink-faint">
                <Trans>no match</Trans>
              </div>
            ) : (
              filtered.map((p) => (
                <button
                  key={p.id}
                  type="button"
                  role="option"
                  aria-selected={p.id === current?.id}
                  onClick={() => go(displaySlug(p, projects))}
                  className={`flex w-full items-center gap-2 px-3 py-2 text-left font-mono text-[11px] transition-colors hover:bg-surface2 ${
                    p.id === current?.id ? 'bg-surface2 text-ink' : 'text-ink-3'
                  }`}
                >
                  <ProjectTile slug={p.slug} label={projectLabel(p.name, p.slug)} />
                  <span className="min-w-0 flex-1 truncate">
                    {projectLabel(p.name, p.slug)}
                    {paths.has(p.id) && (
                      <span className="block truncate text-[9.5px] text-ink-faint" title={paths.get(p.id)}>
                        {paths.get(p.id)}
                      </span>
                    )}
                  </span>
                  {p.id === current?.id && <span aria-hidden="true">✓</span>}
                </button>
              ))
            )}
          </div>
          <label className="flex w-full cursor-pointer items-center gap-1.5 border-t border-line px-3 py-1.5 font-mono text-[10px] text-ink-faint transition-colors hover:text-ink-dim">
            <input
              type="checkbox"
              checked={onboardedOnly}
              onChange={(e) => {
                setOnboardedOnly(e.target.checked);
                saveOnboardedOnly(e.target.checked);
              }}
              className="accent-brand"
            />
            <Trans>onboarded only</Trans>
          </label>
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              navigate('/projects');
            }}
            className="flex w-full items-center gap-2 border-t border-line px-3 py-2 text-left font-mono text-[11px] text-ink-dim transition-colors hover:bg-surface2 hover:text-ink"
          >
            <Trans>All projects →</Trans>
          </button>
        </div>
      )}
    </div>
  );
}
