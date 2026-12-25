// @vitest-environment jsdom
//
// The phone's bottom bar, the same one over every project and inside one: the places
// used most, and the rest under More with whatever the shell adds there.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '../test/render';
import { MobileNav } from './Sidebar';

afterEach(cleanup);

function mount(): HTMLElement {
  render(
    <MemoryRouter initialEntries={['/p/orders-api/plans']}>
      <MobileNav slug="orders-api" needsYouCount={4}>
        <p>dispatcher active</p>
      </MobileNav>
      <p>the page</p>
    </MemoryRouter>,
  );
  return screen.getByRole('navigation', { name: 'primary (mobile)' });
}

const more = (): HTMLElement => screen.getByRole('button', { name: 'More' });

describe('MobileNav', () => {
  it('marks the open place and keeps the rest one press away', () => {
    const nav = mount();
    expect(within(nav).getByRole('link', { name: /Plans/ }).getAttribute('aria-current')).toBe('page');
    expect(within(nav).getByRole('link', { name: /Sessions/ }).getAttribute('href')).toBe('/p/orders-api/sessions');
    expect(within(nav).queryByRole('link', { name: /Settings/ })).toBeNull();
    fireEvent.click(more());
    expect(more().getAttribute('aria-expanded')).toBe('true');
    expect(within(nav).getByRole('link', { name: /Settings/ })).toBeTruthy();
    expect(within(nav).getByText('dispatcher active')).toBeTruthy();
  });

  it('closes on Escape with the focus back on More, and on a press outside', () => {
    mount();
    fireEvent.click(more());
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.queryByText('dispatcher active')).toBeNull();
    expect(document.activeElement).toBe(more());
    fireEvent.click(more());
    fireEvent.pointerDown(screen.getByText('the page'));
    expect(screen.queryByText('dispatcher active')).toBeNull();
  });
});
