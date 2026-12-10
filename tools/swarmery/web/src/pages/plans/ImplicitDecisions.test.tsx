// @vitest-environment jsdom
//
// ImplicitDecisions: the Review tab's "Decisions the doc did not make" — what the
// executor declared in its Completion Report, and what the reviewer found that the
// executor did not declare, marked as such. Advice only; nothing at all when both
// lists are empty.

import { cleanup, render, screen, within } from '../../test/render';
import { afterEach, describe, expect, it } from 'vitest';
import type { ImplicitDecision } from '../../api/types';
import { ImplicitDecisions } from './ImplicitDecisions';

afterEach(cleanup);

const declared: ImplicitDecision[] = [{ what: 'an empty export returns 204', file: 'src/export/handler.ts', line: 41 }];
const undeclared: ImplicitDecision[] = [
  { what: 'a missing bucket is created on first write', file: 'src/export/writer.ts', line: 88 },
];

describe('ImplicitDecisions', () => {
  it('lists both kinds and marks only the undeclared one', () => {
    render(<ImplicitDecisions declared={declared} undeclared={undeclared} />);
    const section = screen.getByRole('region', { name: 'Decisions the doc did not make' });
    const items = within(section).getAllByRole('listitem');
    expect(items).toHaveLength(2);

    const missing = items.find((li) => li.textContent?.includes('a missing bucket is created on first write'));
    expect(missing).toBeTruthy();
    expect(within(missing as HTMLElement).getByText('not declared')).toBeTruthy();
    expect(missing?.textContent).toContain('src/export/writer.ts:88');

    const ok = items.find((li) => li.textContent?.includes('an empty export returns 204'));
    expect(ok).toBeTruthy();
    expect(within(ok as HTMLElement).queryByText('not declared')).toBeNull();
    expect(ok?.textContent).toContain('src/export/handler.ts:41');
  });

  it('renders a declared line with no file as its words alone', () => {
    render(<ImplicitDecisions declared={[{ what: 'rows sort by date', file: '', line: 0 }]} undeclared={[]} />);
    const item = screen.getByRole('listitem');
    expect(item.textContent).toContain('rows sort by date');
    expect(item.textContent).not.toContain(':0');
  });

  it('renders nothing when neither list has an item', () => {
    const { container } = render(<ImplicitDecisions declared={[]} undeclared={[]} />);
    expect(container.textContent).toBe('');
  });
});
