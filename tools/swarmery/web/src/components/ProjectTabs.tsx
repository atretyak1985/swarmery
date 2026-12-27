// The open projects as tabs above the page, in both shells (lib/projectTabs.ts). A
// click returns to where the project was left; × or a middle click closes the tab.
// The "+" after them opens another project.
// Desktop only: below `desk` there is no room for it. In the macOS app the strip
// moves up into the window's title bar (index.css), still starting where the sidebar
// ends: nearer when it is collapsed.

import { useLingui } from '@lingui/react/macro';
import { Link, useNavigate } from 'react-router-dom';
import { projectLabel } from '../lib/format';
import { findProject } from '../lib/projectSlug';
import { PANEL_EASE, usePanels } from '../lib/panels';
import { closeProjectTab, useProjectTabs } from '../lib/projectTabs';
import { useScope } from '../lib/scope';
import { ProjectSwitcher } from '../workspace/ProjectSwitcher';
import { ProjectTile } from './ProjectTile';

export function ProjectTabs({
  currentSlug,
  subPath = '',
}: {
  /** The URL slug of the project on screen, or null in the fleet shell. */
  currentSlug: string | null;
  /** The page inside the project ("/plans"), kept when "+" opens another one. */
  subPath?: string;
}): JSX.Element {
  const { t } = useLingui();
  const navigate = useNavigate();
  const { projects, refreshProjects } = useScope();
  const { nav: navCollapsed } = usePanels();
  const current = findProject(projects, currentSlug);
  // A project gone from the list (archived, removed) has no tab.
  const open = useProjectTabs().flatMap((tab) => {
    const project = projects.find((p) => p.slug === tab.slug);
    return project === undefined ? [] : [{ ...tab, label: projectLabel(project.name, project.slug) }];
  });

  const close = (slug: string): void => {
    const index = open.findIndex((tab) => tab.slug === slug);
    const neighbour = open[index + 1] ?? open[index - 1];
    closeProjectTab(slug);
    if (slug === current?.slug) navigate(neighbour?.path ?? '/');
  };

  return (
    <div
      data-nav-collapsed={navCollapsed}
      className={`project-tabs mb-2 hidden h-8 shrink-0 items-stretch gap-1 transition-[left] desk:flex ${PANEL_EASE}`}
    >
    <nav
      aria-label={t`open projects`}
      className="flex min-w-0 items-stretch gap-1 overflow-x-auto [scrollbar-width:none]"
    >
      {open.map((tab) => {
        const active = tab.slug === current?.slug;
        const { label } = tab;
        return (
          <div
            key={tab.slug}
            className={`group relative flex w-[200px] min-w-[110px] shrink rounded-lg transition-colors ${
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
              className="flex min-w-0 flex-1 items-center justify-center gap-2 rounded-lg px-7 text-[12px] font-medium"
            >
              <ProjectTile slug={tab.slug} label={label} className="h-4 w-4 rounded-md text-[11px]" />
              <span className="min-w-0 truncate">{label}</span>
            </Link>
            <button
              type="button"
              onClick={() => close(tab.slug)}
              aria-label={t`close ${label}`}
              className={`absolute top-1/2 right-1.5 grid h-[18px] w-[18px] -translate-y-1/2 place-items-center rounded-md text-[13px] leading-none text-ink-3 transition-opacity group-hover:opacity-100 hover:bg-base-sel hover:text-ink focus-visible:opacity-100 ${
                active ? '' : 'opacity-0'
              }`}
            >
              <span aria-hidden="true">×</span>
            </button>
          </div>
        );
      })}
    </nav>
    {/* Outside the scroller, which would clip its menu. */}
    <ProjectSwitcher
      projects={projects}
      currentSlug={currentSlug}
      subPath={subPath}
      onRefresh={refreshProjects}
    />
    </div>
  );
}
