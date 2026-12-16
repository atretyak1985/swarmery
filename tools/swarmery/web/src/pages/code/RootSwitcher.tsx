// Which checkout the Code tree shows: a native <select> over the project's
// roots. A Kind=project root (a project folder that is not itself a repo)
// reads "Whole project" and comes first; every repository is an <optgroup>
// holding its main checkout ("main checkout") and its worktrees (by branch, or
// by folder when detached). ⟳ re-lists the tree with refresh=1.

import { useLingui } from '@lingui/react/macro';
import type { SourceRoot } from '../../api/types';

/** The root shown when the URL names none: the main checkout, else the project root, else the first. */
export function defaultRootId(roots: readonly SourceRoot[]): string | null {
  const main = roots.find((r) => r.kind === 'checkout' && r.isMain);
  if (main !== undefined) return main.id;
  const project = roots.find((r) => r.kind === 'project');
  if (project !== undefined) return project.id;
  return roots[0]?.id ?? null;
}

function baseName(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts[parts.length - 1] ?? path;
}

/** Roots per repository, in first-seen order. */
function groupByRepo(roots: readonly SourceRoot[]): [string, SourceRoot[]][] {
  const groups = new Map<string, SourceRoot[]>();
  for (const r of roots) {
    if (r.kind === 'project') continue;
    const key = r.repo !== '' ? r.repo : r.path;
    const list = groups.get(key);
    if (list === undefined) groups.set(key, [r]);
    else list.push(r);
  }
  return [...groups.entries()];
}

export function RootSwitcher({
  roots,
  value,
  onChange,
  onRefresh,
}: {
  roots: readonly SourceRoot[];
  value: string | null;
  onChange: (id: string) => void;
  onRefresh: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const label = (r: SourceRoot): string => {
    if (r.kind === 'checkout' && r.isMain) return t`main checkout`;
    if (r.branch !== '') return r.branch;
    const folder = baseName(r.path);
    return t`detached · ${folder}`;
  };
  return (
    <div className="flex min-w-0 items-center gap-1.5">
      <select
        aria-label={t`Source root`}
        value={value ?? ''}
        onChange={(e) => {
          onChange(e.target.value);
        }}
        className="min-w-0 flex-1 truncate rounded-md border border-line-strong bg-field px-2 py-1 text-[12px] text-ink-2"
      >
        {roots
          .filter((r) => r.kind === 'project')
          .map((r) => (
            <option key={r.id} value={r.id} title={r.path}>
              {t`Whole project`}
            </option>
          ))}
        {groupByRepo(roots).map(([repo, list]) => (
          <optgroup key={repo} label={baseName(repo)}>
            {list.map((r) => (
              <option key={r.id} value={r.id} title={r.path}>
                {label(r)}
              </option>
            ))}
          </optgroup>
        ))}
      </select>
      <button
        type="button"
        onClick={onRefresh}
        aria-label={t`Refresh tree`}
        data-tip={t`Refresh tree`}
        className="shrink-0 rounded-md border border-line-strong bg-field px-2 py-1 text-[12px] text-ink-3 hover:bg-surface2 hover:text-ink"
      >
        ⟳
      </button>
    </div>
  );
}
