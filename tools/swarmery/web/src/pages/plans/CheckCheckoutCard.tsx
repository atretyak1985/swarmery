// The check checkout card and the ready commands (plan 102, SC-5, SC-6). One
// card per phase, above its manual criteria and only while a `[MANUAL]` box is
// open: «Prepare the check» asks the daemon for a detached checkout of the
// phase's code, and once it is there the card says where it lies, which branch
// it came from and which commit it is. Every command of a manual criterion
// then gets its own copy button whose text enters that directory first
// (`checkCommand`). The dashboard never runs a command and never ticks a
// criterion (AD-7): the operator pastes, checks, and ticks.

import { Trans, useLingui } from '@lingui/react/macro';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { copyText } from '../../components/CopyIdBadge';
import { checkCommand } from './checkCommand';
import type { CheckCheckoutView, ReadyCheckout } from './useCheckCheckout';

const BTN =
  'rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] font-semibold text-brand transition-colors hover:bg-brand/10 disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand';

export interface CheckCheckoutCardProps {
  view: CheckCheckoutView;
  /** How many `[MANUAL]` boxes of the phase are still open — 0 hides the card. */
  openManual: number;
  onPrepare: () => void;
}

function Fact({ label, children }: { label: string; children: ReactNode }): JSX.Element {
  return (
    <div className="flex min-w-0 flex-wrap items-baseline gap-2">
      <dt className="w-16 shrink-0 font-mono text-[10.5px] text-ink-dim">{label}</dt>
      <dd className="m-0 min-w-0 text-[12.5px] break-all text-ink-2">{children}</dd>
    </div>
  );
}

function Facts({ checkout }: { checkout: ReadyCheckout }): JSX.Element {
  const { t } = useLingui();
  return (
    <dl className="m-0 flex flex-col gap-1">
      <Fact label={t`path`}>
        <code className="font-mono text-[12px]">{checkout.path}</code>
      </Fact>
      <Fact label={t`branch`}>
        <code className="font-mono text-[12px]">{checkout.ref}</code>
      </Fact>
      <Fact label={t`commit`}>
        <code className="font-mono text-[12px]">{checkout.commit.slice(0, 7)}</code> {checkout.subject}
      </Fact>
    </dl>
  );
}

export function CheckCheckoutCard({ view, openManual, onPrepare }: CheckCheckoutCardProps): JSX.Element | null {
  const { t } = useLingui();
  if (openManual <= 0) return null;

  const checkout = 'checkout' in view ? view.checkout : null;
  const busy = view.state === 'preparing' || view.state === 'loading';
  const label =
    view.state === 'preparing'
      ? t`Preparing the check…`
      : checkout !== null
        ? t({ message: 'Update', context: 'check checkout: prepare it again on the newest code' })
        : t`Prepare the check`;

  return (
    <section
      data-testid="check-checkout-card"
      aria-label={t`check checkout`}
      aria-busy={busy}
      className="flex w-full flex-col gap-2 rounded-md border border-line bg-surface2/40 px-3 py-2.5"
    >
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-[12.5px] text-ink">
          <Trans>The code for the manual checks, in a directory of its own</Trans>
        </span>
        <button type="button" disabled={busy} onClick={onPrepare} className={`${BTN} ml-auto`}>
          {label}
        </button>
      </div>

      {view.state === 'refused' && (
        <div role="alert" className="rounded border border-amber/50 bg-amber/5 px-2.5 py-1.5 text-[12px] text-ink">
          <p className="m-0">
            {view.code === 'check-checkout-dirty' ? (
              <Trans>
                First commit or remove the changes in that directory, then press Update again. The checkout holds work
                made in it, so it was left as it is.
              </Trans>
            ) : (
              <Trans>
                First commit or remove the changes in that directory, then press Update again. A commit was made in the
                checkout, so it was left as it is.
              </Trans>
            )}
          </p>
          {view.files.length > 0 && (
            <ul className="m-0 mt-1 list-none p-0 font-mono text-[11px] text-ink-2">
              {view.files.map((f) => (
                <li key={f}>{f}</li>
              ))}
            </ul>
          )}
        </div>
      )}

      {view.state === 'error' && (
        <p role="alert" className="m-0 font-mono text-[10.5px] text-red">
          {view.message}
        </p>
      )}

      {view.state === 'ready' && view.offline && (
        <p role="alert" className="m-0 rounded border border-amber/50 bg-amber/5 px-2.5 py-1.5 text-[12px] text-ink">
          <Trans>The remote could not be reached: the code may be out of date. Press Update to try again.</Trans>
        </p>
      )}

      {checkout !== null && (
        <>
          <Facts checkout={checkout} />
          {checkout.dirtyFiles.length > 0 && view.state !== 'refused' && (
            <p className="m-0 text-[12px] text-amber">
              {t`The checkout holds changes, so Update will be refused until they are committed or removed: ${checkout.dirtyFiles.join(', ')}`}
            </p>
          )}
          <p className="m-0 font-mono text-[10.5px] text-ink-dim">
            <Trans>Dependencies are not installed in it: install them there if a check needs them.</Trans>
          </p>
        </>
      )}
    </section>
  );
}

/** One command copy button: the clipboard gets `checkCommand` of the command. */
function CopyCommand({ command, checkout }: { command: string; checkout: ReadyCheckout }): JSX.Element {
  const { t } = useLingui();
  const [state, setState] = useState<'idle' | 'ok' | 'failed'>('idle');
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (timer.current !== null) clearTimeout(timer.current);
    },
    [],
  );
  return (
    <button
      type="button"
      aria-label={t`copy: ${command}`}
      data-tip={t`copy it, ready to paste in any directory`}
      onClick={(e) => {
        e.preventDefault();
        e.stopPropagation();
        void copyText(checkCommand(command, checkout)).then((ok) => {
          if (timer.current !== null) clearTimeout(timer.current);
          setState(ok ? 'ok' : 'failed');
          timer.current = setTimeout(() => setState('idle'), ok ? 1500 : 2500);
        });
      }}
      className={`shrink-0 rounded border px-1.5 py-px font-mono text-[10px] transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand ${
        state === 'ok'
          ? 'border-green/40 bg-green/10 text-green'
          : state === 'failed'
            ? 'border-red/40 bg-red/10 text-red'
            : 'border-line text-ink-2 hover:border-line-strong hover:text-ink'
      }`}
    >
      <span aria-hidden="true">{state === 'ok' ? '✓' : state === 'failed' ? '✕' : '⧉'}</span>
      <span aria-live="polite" className="sr-only">
        {state === 'ok' ? t`copied` : state === 'failed' ? t`copy failed` : ''}
      </span>
    </button>
  );
}

/** A manual criterion's commands, each on its own code line — with a copy
 *  button once the checkout is ready, without one before. */
export function CheckCommands({
  commands,
  checkout,
}: {
  commands: readonly string[];
  checkout: ReadyCheckout | null;
}): JSX.Element | null {
  if (commands.length === 0) return null;
  return (
    <ul className="m-0 mt-1 flex list-none flex-col gap-1 p-0">
      {commands.map((c, i) => (
        // a criterion may repeat a command; the index keeps the keys apart
        <li key={`${String(i)}-${c}`} className="flex min-w-0 items-center gap-1.5">
          <code className="block w-fit min-w-0 rounded bg-surface2 px-1.5 py-0.5 font-mono text-[12px] break-all text-ink-2">
            {c}
          </code>
          {checkout !== null && <CopyCommand command={c} checkout={checkout} />}
        </li>
      ))}
    </ul>
  );
}
