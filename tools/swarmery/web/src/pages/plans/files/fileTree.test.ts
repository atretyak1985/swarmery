// buildTree — the flat plan-dir listing as a tree (sdd-repo-specs phase 5).

import { describe, expect, it } from 'vitest';
import { ancestorsOf, buildTree, type FileTreeNode } from './fileTree';
import type { PlanFileEntry } from './planFilesSource';

const MOD = '2026-12-10T10:00:00Z';
const file = (path: string): PlanFileEntry => ({ path, type: 'file', size: 1, modTime: MOD, editable: path.endsWith('.md') });
const dir = (path: string): PlanFileEntry => ({ path, type: 'dir', size: 0, modTime: MOD, editable: false });

const shape = (nodes: FileTreeNode[]): unknown =>
  nodes.map((n) => (n.type === 'dir' ? { [n.name]: shape(n.children) } : n.name));

describe('SC-8 — buildTree', () => {
  it('SC-8: nests contracts/a.md under contracts, dirs before files', () => {
    const tree = buildTree([file('README.md'), dir('contracts'), file('contracts/a.md'), file('spec.md')]);
    expect(shape(tree)).toEqual([{ contracts: ['a.md'] }, 'README.md', 'spec.md']);
    expect(tree[0]?.children[0]?.path).toBe('contracts/a.md');
  });

  it('SC-8: keeps the listing order within files and within dirs', () => {
    const tree = buildTree([file('b.md'), file('a.md'), dir('z'), dir('y'), file('y/2.md'), file('y/1.md')]);
    expect(shape(tree)).toEqual([{ z: [] }, { y: ['2.md', '1.md'] }, 'b.md', 'a.md']);
  });

  it('SC-8: makes up a dir the listing did not name', () => {
    const tree = buildTree([file('research/notes/interview-1.md')]);
    expect(shape(tree)).toEqual([{ research: [{ notes: ['interview-1.md'] }] }]);
    expect(tree[0]?.entry).toBeNull();
  });

  it('ancestorsOf lists every parent dir, outermost first', () => {
    expect(ancestorsOf('a/b/c.md')).toEqual(['a', 'a/b']);
    expect(ancestorsOf('README.md')).toEqual([]);
  });
});
