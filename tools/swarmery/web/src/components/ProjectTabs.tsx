// The open projects as tabs above the page, in both shells (lib/projectTabs.ts). A
// click returns to where the project was left; × or a middle click closes the tab.
// One tab says nothing the sidebar's title does not, so the strip starts at two.
// Desktop only: below `desk` there is no room for it.

import { useLingui } from '@lingui/react/macro';
import { Link, useNavigate } from 'react-router-dom';
import { projectLabel } from '../lib/format';
import { findProject } from '../lib/projectSlug';
import { closeProjectTab, useProjectTabs } from '../lib/projectTabs';
import { useScope } from '../lib/scope';
import { ProjectTile } from './ProjectTile';

export function ProjectTabs({
  currentSlug,
}: {
  /** The URL slug of the project on screen, or null in the fleet shell. */
  currentSlug: string | null;
}): JSX.Element | null {
  const { t } = useLingui();
  const navigate = useNavigate();
  const { projects } = useScope();
  const current = findProject(projects, currentSlug);
  // A project gone from the list (archived, removed) has no tab.
  const open = useProjectTabs().flatMap((tab) => {
    const project = projects.find((p) => p.slug === tab.slug);
    return project === undefined ? [] : [{ ...tab, label: projectLabel(project.name, project.slug) }];
  });
  if (open.length < 2) return null;

  const close = (slug: string): void => {
    const index = open.findIndex((tab) => tab.slug === slug);
    const neighbour = open[index + 1] ?? open[index - 1];
    closeProjectTab(slug);
    if (slug === current?.slug && neighbour !== undefined) navigate(neighbour.path);
  };

  return (
    <nav
      aria-label={t`open projects`}
      className="mb-2 hidden h-8 shrink-0 items-stretch gap-1 overflow-x-auto [scrollbar-width:none] desk:flex"
    >
      {open.map((tab) => {
        const active = tab.slug === current?.slug;
        const { label } = tab;
        return (
          <div
            key={tab.slug}
            className={`group relative flex max-w-[260px] min-w-[110px] flex-1 rounded-[8px] transition-colors ${
              active ? 'bg-bg text-ink' : 'text-ink-3 hover:bg-base-sel/50 hover:text-ink'
            }`}
          >
            <Link
              to={tab.path}
              aria-current={active ? 'page' : undefined}
              title={label}
              onAuxClick={(e) => {
                if (e.button !== 1) return;
                e.preventDefault();
                close(tab.slug);
              }}
              className="flex min-w-0 flex-1 items-center justify-center gap-2 rounded-[8px] px-7 text-[12px] font-medium"
            >
              <ProjectTile slug={tab.slug} label={label} className="h-4 w-4 rounded-[4px] text-[10px]" />
              <span className="min-w-0 truncate">{label}</span>
            </Link>
            <button
              type="button"
              onClick={() => close(tab.slug)}
              aria-label={t`close ${label}`}
              className={`absolute top-1/2 right-1.5 grid h-[18px] w-[18px] -translate-y-1/2 place-items-center rounded-[4px] text-[13px] leading-none text-ink-3 transition-opacity group-hover:opacity-100 hover:bg-base-sel hover:text-ink focus-visible:opacity-100 ${
                active ? '' : 'opacity-0'
              }`}
            >
              <span aria-hidden="true">×</span>
            </button>
          </div>
        );
      })}
    </nav>
  );
}
