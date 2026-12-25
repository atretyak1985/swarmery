// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '../../test/render';
import { ListSelect } from './ListSelect';

afterEach(cleanup);

describe('ListSelect', () => {
  it('offers each slice with its count, leaves a zero out, and hands back the picked id', () => {
    const onChange = vi.fn();
    render(
      <ListSelect
        slices={[
          { id: 'active', label: 'active', count: 3 },
          { id: 'done', label: 'done', count: 0 },
        ]}
        value="active"
        onChange={onChange}
        ariaLabel="plan status"
      />,
    );
    const select = screen.getByRole('combobox', { name: 'plan status' });
    expect(within(select).getAllByRole('option').map((o) => o.textContent)).toEqual(['active 3', 'done']);
    fireEvent.change(select, { target: { value: 'done' } });
    expect(onChange).toHaveBeenCalledWith('done');
  });
});
