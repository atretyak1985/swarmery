// Files mode: a plan's files instead of its phase list. The open file on the
// left, under a strip of tabs (every file opened, so a spec, its research and
// the technical plan stay side by side); the plan dir as a tree in a rail on
// the right.
//
// Where the files come from is a parameter (`source`): the plan page passes a
// saved plan's (epicFilesSource), the planning wizard its own. The active file
// is the caller's too (`activePath` — the URL, on the plan page); the open
// tabs persist per `source.key` (usePlanFiles).

import { Trans } from '@lingui/react/macro';
import type { ReactNode } from 'react';
import { Empty } from '../../../components/ui';
import { PlanFilePane } from './PlanFilePane';
import { PlanFileTabs } from './PlanFileTabs';
import { PlanFileTree } from './PlanFileTree';
import type { PlanFilesSource } from './planFilesSource';
import { usePlanFiles } from './usePlanFiles';

export interface PlanFilesViewProps {
  source: PlanFilesSource;
  activePath: string | null;
  onActivePathChange(path: string | null): void;
  /** Without it there is no quote button. */
  onQuote?(quote: { path: string; text: string }): void;
  /** Extra content over a file's body (not while editing), by path. */
  renderAbove?(path: string): ReactNode;
  /** Files the tree marks with a dot (and unfolds the folders of). */
  marked?(path: string): boolean;
}

export function PlanFilesView({
  source,
  activePath,
  onActivePathChange,
  onQuote,
  renderAbove,
  marked,
}: PlanFilesViewProps): JSX.Element {
  const files = usePlanFiles(source, activePath, onActivePathChange);
  const { list } = files;
  const entry =
    activePath !== null && list.state === 'ready' ? (list.files.find((f) => f.path === activePath) ?? null) : null;

  return (
    <div data-plan-files="" className="flex flex-col gap-2 desk:min-h-0 desk:flex-1 desk:flex-row">
      <section className="flex min-w-0 flex-col overflow-hidden rounded-xl border border-line bg-surface desk:min-h-0 desk:flex-1"
      >
        <PlanFileTabs open={files.open} active={activePath} onActivate={files.activate} onClose={files.close} />
        <div className="min-h-0 flex-1 desk:overflow-y-auto">
          {activePath !== null ? (
            <PlanFilePane
              key={`${source.key}\n${activePath}`}
              source={source}
              path={activePath}
              entry={entry}
              above={renderAbove?.(activePath)}
              onQuote={onQuote}
            />
          ) : (
            <div className="px-4 py-8">
              <Empty>
                {list.state === 'ready' && !list.files.some((f) => f.type === 'file') ? (
                  <Trans>this plan has no files yet</Trans>
                ) : (
                  <Trans>pick a file from the tree</Trans>
                )}
              </Empty>
            </div>
          )}
        </div>
      </section>
      <PlanFileTree
        list={list}
        onRetry={files.reload}
        activePath={activePath}
        onOpen={files.activate}
        marked={marked}
      />
    </div>
  );
}
