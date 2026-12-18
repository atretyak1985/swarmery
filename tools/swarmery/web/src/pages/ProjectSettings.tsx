// Project settings (/p/:slug/settings): the same frame as /settings, with what
// belongs to one project: its identity and archive/detach actions (ProjectActions),
// its plugin toggles (ProjectPlugins), and how its sessions run (the permission
// preset and, on a multi-account machine, the account picker), and how strictly
// the daemon checks its phases (QualityTab). Scoped by the
// workspace project id.
//
// Under those rows sits a second group, System: every row of /settings
// (appearance, palette, language, accounts, …), so opening a project never hides
// a setting. The sidebar's Settings link leads here while a project is open.

import { useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useState } from 'react';
import type { ProjectDetail as ProjectDetailData } from '../api/types';
import { fetchProject } from '../api';
import { AccountSelector } from '../components/AccountSelector';
import { PageDetail, PagePlace, usePlaceParams } from '../components/place/PageDetail';
import { PermissionPresets } from '../components/PermissionPresets';
import { ProjectActions } from '../components/ProjectActions';
import { ProjectPlugins } from '../components/ProjectPlugins';
import { QualityTab } from '../components/quality/QualityTab';
import { Empty, ErrorBox, Loading } from '../components/ui';
import { useProjectWorkspace } from '../workspace/ProjectContext';
import { SETTINGS_TABS, SettingsDetail, type SettingsTab, useSettingsRows } from './Settings';

const PROJECT_TABS = ['project', 'plugins', 'sessions', 'quality'] as const;
type ProjectTab = (typeof PROJECT_TABS)[number];
type AnyTab = ProjectTab | SettingsTab;
const ALL_TABS: readonly AnyTab[] = [...PROJECT_TABS, ...SETTINGS_TABS];

function isProjectTab(tab: AnyTab): tab is ProjectTab {
  return (PROJECT_TABS as readonly string[]).includes(tab);
}

function DetailBody({
  tab,
  data,
  reload,
}: {
  tab: ProjectTab;
  data: ProjectDetailData;
  reload: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const { project } = data;
  const marketplace = project.plugin?.marketplace ?? '';

  if (tab === 'plugins') {
    return (
      <PageDetail
        kind={t`settings`}
        meta={t`plugins`}
        title={t`Plugins`}
        lead={
          project.plugin?.managed === true
            ? null
            : project.plugin === null
              ? t`telemetry-only — no .claude/settings.json to manage plugins for`
              : t`the swarmery plugin is not enabled for this project`
        }
      >
        {project.plugin?.managed === true && (
          <div className="mt-[18px]">
            <ProjectPlugins projectId={project.id} />
          </div>
        )}
      </PageDetail>
    );
  }
  if (tab === 'quality') {
    return (
      <PageDetail
        kind={t`settings`}
        meta={t`quality`}
        title={t`Quality`}
        lead={t`How strictly the daemon checks this project's phases, and why phases came to you.`}
      >
        <div className="mt-[18px]">
          <QualityTab projectId={project.id} projectSlug={project.slug} />
        </div>
      </PageDetail>
    );
  }
  if (tab === 'sessions') {
    return (
      <PageDetail
        kind={t`settings`}
        meta={t`sessions`}
        title={t`Sessions`}
        lead={t`What its runs may do without asking, and which account they use.`}
      >
        {/* The preset applies to dispatch and approvals whatever the plugin state. */}
        <div className="mt-[18px]">
          <PermissionPresets projectId={project.id} />
        </div>
        {/* Invisible on a single-account machine: its own return-null guard. */}
        <div className="mt-[18px]">
          <AccountSelector projectId={project.id} />
        </div>
      </PageDetail>
    );
  }
  return (
    <PageDetail
      kind={t`settings`}
      meta={t`project`}
      title={project.name ?? project.slug}
      kv={[
        { k: t`path`, v: project.path },
        ...(marketplace !== '' ? [{ k: t`marketplace`, v: marketplace }] : []),
      ]}
    >
      <div className="mt-[22px]">
        <ProjectActions project={project} onChanged={reload} />
      </div>
    </PageDetail>
  );
}

export function ProjectSettings(): JSX.Element {
  const { t } = useLingui();
  const { projectId, loading: projLoading } = useProjectWorkspace();
  const { tab, pick } = usePlaceParams<AnyTab>(ALL_TABS, 'project');
  const systemRows = useSettingsRows();
  // The open group follows the selected row until the operator opens the other.
  const [opened, setOpened] = useState<'project' | 'system' | null>(null);
  const openGroup = opened ?? (isProjectTab(tab) ? 'project' : 'system');
  const [data, setData] = useState<ProjectDetailData | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback((): void => {
    if (projectId === null) return;
    fetchProject(projectId)
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)));
  }, [projectId]);

  useEffect(() => {
    setData(null);
    load();
  }, [load]);

  const detail = (): JSX.Element => {
    // A system row needs nothing from the project: it shows while that loads.
    if (!isProjectTab(tab)) return <SettingsDetail key={tab} tab={tab} />;
    if (projLoading && projectId === null) return <Loading label={t`workspace…`} />;
    if (projectId === null) return <Empty>{t`unknown project`}</Empty>;
    if (error !== null) return <ErrorBox message={error} onRetry={load} />;
    if (data === null) return <Loading label={t`settings…`} />;
    return <DetailBody tab={tab} data={data} reload={load} />;
  };

  return (
    <PagePlace
      title={t`Settings`}
      sub={data?.project.name ?? data?.project.slug ?? ''}
      searchHint={t`filter settings`}
      groups={[
        {
          key: 'project',
          label: t`Project`,
          items: [
            { key: 'project', glyph: '⚙', title: t`Project`, summary: t`path · archive · detach` },
            { key: 'plugins', glyph: '⚙', title: t`Plugins`, summary: t`which packs this project enables` },
            { key: 'sessions', glyph: '⚙', title: t`Sessions`, summary: t`auto-approve preset · account` },
            { key: 'quality', glyph: '⚙', title: t`Quality`, summary: t`quality level · test suites · hand-overs` },
          ],
        },
        { key: 'system', label: t`System`, items: systemRows },
      ]}
      openGroup={openGroup}
      selected={tab}
      onOpenGroup={(group) => setOpened(group === 'system' ? 'system' : 'project')}
      onSelect={(key, group) => {
        setOpened(group === 'system' ? 'system' : 'project');
        pick(key as AnyTab);
      }}
      detail={detail()}
    />
  );
}
