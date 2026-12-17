// The flat plan-dir listing as a tree. Pure.
//
// The daemon lists dirs first, then files, per level; that order is kept, and
// a level the listing interleaves is still split dirs-then-files (stable), so
// the tree never depends on the listing being well-sorted. A file whose parent
// dir is missing from the listing still lands under that dir: the dir node is
// made up on the way.

import type { PlanFileEntry } from './planFilesSource';

export interface FileTreeNode {
  /** The last path segment. */
  name: string;
  /** Plan-relative, "/"-separated. */
  path: string;
  type: 'file' | 'dir';
  /** The listing entry; null for a dir the listing did not name itself. */
  entry: PlanFileEntry | null;
  /** Dirs only; [] for a file. */
  children: FileTreeNode[];
}

export function buildTree(entries: readonly PlanFileEntry[]): FileTreeNode[] {
  const root: FileTreeNode[] = [];
  const dirs = new Map<string, FileTreeNode>();

  const childrenOf = (dirPath: string): FileTreeNode[] => {
    if (dirPath === '') return root;
    return ensureDir(dirPath).children;
  };
  function ensureDir(path: string): FileTreeNode {
    const known = dirs.get(path);
    if (known !== undefined) return known;
    const slash = path.lastIndexOf('/');
    const node: FileTreeNode = { name: path.slice(slash + 1), path, type: 'dir', entry: null, children: [] };
    dirs.set(path, node);
    childrenOf(slash < 0 ? '' : path.slice(0, slash)).push(node);
    return node;
  }

  for (const entry of entries) {
    const path = entry.path.split('/').filter((s) => s !== '').join('/');
    if (path === '') continue;
    if (entry.type === 'dir') {
      ensureDir(path).entry = entry;
      continue;
    }
    const slash = path.lastIndexOf('/');
    childrenOf(slash < 0 ? '' : path.slice(0, slash)).push({
      name: path.slice(slash + 1),
      path,
      type: 'file',
      entry,
      children: [],
    });
  }

  const order = (nodes: FileTreeNode[]): FileTreeNode[] => {
    const sorted = [...nodes.filter((n) => n.type === 'dir'), ...nodes.filter((n) => n.type === 'file')];
    for (const n of sorted) if (n.type === 'dir') n.children = order(n.children);
    return sorted;
  };
  return order(root);
}

/** Every ancestor dir of a path, outermost first: "a/b/c.md" → ["a", "a/b"]. */
export function ancestorsOf(path: string): string[] {
  const parts = path.split('/');
  const out: string[] = [];
  for (let i = 1; i < parts.length; i++) out.push(parts.slice(0, i).join('/'));
  return out;
}

/** The file name of a path. */
export function baseName(path: string): string {
  return path.slice(path.lastIndexOf('/') + 1);
}
