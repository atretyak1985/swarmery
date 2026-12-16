// The open file's path above the viewer, one segment per folder. A folder
// segment is a button: CodePlace unfolds that folder in the tree.

import { useLingui } from '@lingui/react/macro';
import { Fragment } from 'react';

export function Breadcrumbs({ path, onFolder }: { path: string; onFolder: (dir: string) => void }): JSX.Element {
  const { t } = useLingui();
  const parts = path.split('/');
  const last = parts.length - 1;
  return (
    <nav aria-label={t`File path`} className="flex min-w-0 items-center overflow-hidden font-mono text-[11.5px] text-ink-dim">
      {parts.map((part, i) => {
        const dir = parts.slice(0, i + 1).join('/');
        return (
          <Fragment key={dir}>
            {i > 0 && (
              <span aria-hidden="true" className="px-0.5 text-ink-faint">
                /
              </span>
            )}
            {i === last ? (
              <span aria-current="page" className="truncate text-ink">
                {part}
              </span>
            ) : (
              <button
                type="button"
                onClick={() => {
                  onFolder(dir);
                }}
                className="shrink-0 rounded px-0.5 transition-colors hover:bg-surface2 hover:text-ink"
              >
                {part}
              </button>
            )}
          </Fragment>
        );
      })}
    </nav>
  );
}
