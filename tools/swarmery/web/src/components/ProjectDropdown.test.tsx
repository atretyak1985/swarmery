// @vitest-environment jsdom
//
// Two projects may share a name (two folders called "orders"): the menu then
// shows each one's path, and only theirs.

import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Project } from '../api/types';
import { cleanup, fireEvent, render, screen } from '../test/render';
import { ProjectDropdown } from './ProjectDropdown';

const project = (id: number, name: string, path: string): Project =>
  ({ id, name, path, slug: path.replaceAll('/', '-'), tags: [], pinned: false }) as unknown as Project;

const projects = [
  project(1, 'orders', '/Users/dev/projects/orders'),
  project(2, 'orders', '/Users/dev/specs/orders'),
  project(3, 'billing', '/Users/dev/projects/billing'),
];

afterEach(cleanup);

describe('ProjectDropdown', () => {
  it('shows the path of projects that share a name', () => {
    const onChange = vi.fn();
    render(<ProjectDropdown projects={projects} value={null} onChange={onChange} />);
    fireEvent.click(screen.getByRole('button', { name: 'filter by project' }));

    expect(screen.getByText('~/projects/orders')).toBeTruthy();
    expect(screen.queryByText('~/projects/billing')).toBeNull();

    fireEvent.click(screen.getByText('~/specs/orders'));
    expect(onChange).toHaveBeenCalledWith('-Users-dev-specs-orders');
  });
});
