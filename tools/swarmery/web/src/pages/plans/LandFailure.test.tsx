// @vitest-environment jsdom
//
// A refused land shows what to DO first: the numbered steps, or one button when
// the dashboard can do it, with the daemon's own words folded under "Details".

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProviderTerms, VcsInfo } from '../../api/types';
import { cleanup, fireEvent, render, screen, waitFor, within } from '../../test/render';

const api = vi.hoisted(() => ({ landPhase: vi.fn() }));
vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, landPhase: api.landPhase };
});
vi.mock('../../components/VcsSignInDialog', () => ({
  VcsSignInDialog: ({ onClose }: { onClose: (signedIn: boolean) => void }) => (
    <button type="button" onClick={() => onClose(true)}>
      finish sign-in
    </button>
  ),
}));

const { LandError } = await import('../../api');
const { LandFailure, LandSignInContext, unblockText } = await import('./LandFailure');

afterEach(cleanup);
beforeEach(() => {
  api.landPhase.mockReset();
});

const TERMS: ProviderTerms = { provider: 'Host A', change: 'pull request', changeShort: 'PR' };
const LENT = 'specs/101-demo/README.md';
const lentErr = (): InstanceType<typeof LandError> =>
  new LandError(409, { error: 'raw lent refusal', code: 'lent-files-in-diff', paths: [LENT] }, 'land failed');

describe('LandFailure', () => {
  it('gives the steps and the command, and folds the raw refusal', () => {
    render(
      <LandFailure
        terms={TERMS}
        err={
          new LandError(
            422,
            {
              error: 'remote branch has diverged',
              code: 'remote-diverged',
              hint: 'origin/x has commits this branch does not, land again:\ngit fetch origin && git rebase origin/x',
              detail: '! [rejected]',
            },
            'land failed',
          )
        }
      />,
    );
    expect(screen.getByText('How to unblock')).toBeTruthy();
    expect(screen.getAllByRole('listitem')).toHaveLength(3);
    expect(screen.getByTestId('unblock-command').textContent).toBe('git fetch origin && git rebase origin/x');
    const details = screen.getByTestId('unblock-details') as HTMLDetailsElement;
    expect(details.open).toBe(false);
    expect(within(details).getByText(/! \[rejected\]/)).toBeTruthy();
  });

  it('extra plan files: one button strips the branch, then lands again', async () => {
    api.landPhase.mockResolvedValue({});
    const retry = vi.fn();
    render(<LandFailure err={lentErr()} terms={TERMS} fix={{ taskId: 9, phaseId: 7, retry }} />);
    expect(screen.getByTestId('unblock-details').textContent).toContain(LENT);
    fireEvent.click(screen.getByRole('button', { name: 'Remove the extra files and open a PR' }));
    await waitFor(() => expect(retry).toHaveBeenCalledTimes(1));
    expect(api.landPhase).toHaveBeenCalledWith(9, 7, { action: 'strip' });
  });

  it('files that came from a dependency: no second strip, the way out is its merge', async () => {
    api.landPhase.mockRejectedValue(lentErr());
    const retry = vi.fn();
    render(<LandFailure err={lentErr()} terms={TERMS} fix={{ taskId: 9, phaseId: 7, retry }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Remove the extra files and open a PR' }));
    expect(await screen.findByText(/Merge the phases this one builds on/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Remove the extra files/ })).toBeNull();
    expect(retry).not.toHaveBeenCalled();
  });

  it('not signed in: the button opens the sign-in and lands again after it', () => {
    const retry = vi.fn();
    const err = new LandError(422, { error: 'not authenticated', code: 'not-authenticated', hint: 'x:\nhostcli login' }, 'f');
    render(
      <LandSignInContext.Provider value={{ projectId: 1, vcs: {} as VcsInfo }}>
        <LandFailure err={err} terms={TERMS} fix={{ taskId: 9, phaseId: 7, retry }} />
      </LandSignInContext.Provider>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Sign in and try again' }));
    fireEvent.click(screen.getByRole('button', { name: 'finish sign-in' }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it('not signed in, with no dialog to open: the terminal command', () => {
    const err = new LandError(422, { error: 'not authenticated', code: 'not-authenticated', hint: 'x:\nhostcli login' }, 'f');
    render(<LandFailure err={err} terms={TERMS} />);
    expect(screen.queryByRole('button', { name: 'Sign in and try again' })).toBeNull();
    expect(screen.getByTestId('unblock-command').textContent).toBe('hostcli login');
  });

  it('a failed strip: the command as it is, with no branch to switch to first', () => {
    const err = new LandError(422, { error: 'could not strip', code: 'strip-failed', hint: "x:\ngit -C '/wt' status" }, 'f');
    render(<LandFailure err={err} terms={TERMS} />);
    expect(screen.getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      'Run this command in a terminal: it works from any directory.',
      'Open the pull request again.',
    ]);
    expect(screen.getByTestId('unblock-command').textContent).toBe("git -C '/wt' status");
  });

  it('a code it does not know still says what the daemon said', () => {
    render(<LandFailure err={new LandError(500, { error: 'disk full' }, 'land failed')} terms={TERMS} />);
    expect(screen.getByRole('alert').textContent).toContain('disk full');
  });
});

describe('unblockText', () => {
  it('numbers the steps when there are several', () => {
    const text = unblockText(lentErr(), TERMS);
    expect(text).toMatch(/^1\. .+ 2\. /);
    expect(text).not.toContain('raw lent refusal');
  });
});
