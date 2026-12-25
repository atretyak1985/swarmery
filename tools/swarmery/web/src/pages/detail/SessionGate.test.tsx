// @vitest-environment jsdom
//
// The session's gate card. A question with no options to pick leads to a written
// reply, so with a live terminal process and no link mod it has nowhere to go. A
// permission is answered on the card itself. The claims:
//
//   1. With a way in, the button opens the composer, and so do `e` and `x`.
//   2. Without one it is disabled, the keys do nothing, and the card says why.
//   3. A permission shows its command, allows on one press and denies on two.
//   4. A production deploy can only be denied from here.
//
// Runs with the rest of the web suite: `npm test`.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import * as api from '../../api';
import type { NeedsYouItem, SessionDetail } from '../../api/types';
import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { SessionGate } from './SessionGate';
import type { PaneActions } from './SessionPane';

vi.mock('../../api', () => ({
  fetchApprovals: vi.fn(async () => []),
  resolveApproval: vi.fn(async () => undefined),
  sendSessionMessage: vi.fn(async () => undefined),
}));

const BLOCKED =
  'running in a terminal without link control · answer there, turn on swarmery-link\'s "control" option, or stop it to reply here';

const ITEM = {
  kind: 'awaiting_reply',
  requestId: null,
  toolName: '',
  question: 'Run the store submit?',
  preview: '',
  blockingSince: '2026-10-31T11:00:00Z',
} as unknown as NeedsYouItem;

const SESSION = { id: 7, projectSlug: 'cars', projectName: 'cars', events: [] } as unknown as SessionDetail;

function renderGate(canCompose: boolean, item: NeedsYouItem = ITEM): { open: () => void; actions: { current: PaneActions } } {
  const open = vi.fn();
  const actions = { current: {} as PaneActions };
  render(
    <MemoryRouter>
      <SessionGate
        item={item}
        session={SESSION}
        onChanged={() => {}}
        onOpenComposer={open}
        canCompose={canCompose}
        actions={actions}
      />
    </MemoryRouter>,
  );
  return { open, actions };
}

const button = (name: RegExp): HTMLButtonElement => screen.getByRole('button', { name }) as HTMLButtonElement;

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('SessionGate, a question with no suggestions', () => {
  it('opens the way in from its button and both keys', () => {
    const { open, actions } = renderGate(true);
    fireEvent.click(button(/^Write a reply/));
    actions.current.primary?.();
    actions.current.secondary?.();
    expect(open).toHaveBeenCalledTimes(3);
    expect(screen.queryByText(BLOCKED)).toBeNull();
  });

  it('disables it and says why when nothing can reach the session', () => {
    const { open, actions } = renderGate(false);
    expect(button(/^Write a reply/).disabled).toBe(true);
    actions.current.primary?.();
    actions.current.secondary?.();
    expect(open).not.toHaveBeenCalled();
    expect(screen.getByText(BLOCKED)).toBeTruthy();
  });
});

describe('SessionGate, a permission', () => {
  const PERMISSION = { ...ITEM, kind: 'approval', requestId: 11, toolName: 'Bash', question: '', preview: 'go test ./...' } as NeedsYouItem;

  it('shows the command and allows it on one press', async () => {
    renderGate(true, PERMISSION);
    expect(screen.getByText('Claude wants to run a command:', { exact: false })).toBeTruthy();
    expect(screen.getByText('go test ./...')).toBeTruthy();
    fireEvent.click(button(/^Allow$/));
    await waitFor(() => expect(api.resolveApproval).toHaveBeenCalledWith(11, 'approve', undefined, undefined));
  });

  it('asks for the reason first, then denies with it', async () => {
    renderGate(true, PERMISSION);
    fireEvent.click(button(/^Deny$/));
    expect(api.resolveApproval).not.toHaveBeenCalled();
    fireEvent.change(screen.getByRole('textbox', { name: /why you deny/ }), { target: { value: ' use the fixture ' } });
    fireEvent.click(button(/^Deny and send$/));
    await waitFor(() => expect(api.resolveApproval).toHaveBeenCalledWith(11, 'deny', 'use the fixture', undefined));
  });

  it('offers a production deploy only a denial: the daemon refuses a remote approve', () => {
    renderGate(true, { ...PERMISSION, kind: 'prod_deploy_local' } as NeedsYouItem);
    expect(screen.queryByRole('button', { name: /allow/i })).toBeNull();
    expect(button(/^Deny$/)).toBeTruthy();
    expect(screen.getByText(/confirm it in the session's own terminal/)).toBeTruthy();
  });
});
