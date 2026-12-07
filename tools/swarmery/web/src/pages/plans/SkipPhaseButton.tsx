// Skip a phase the plan no longer needs, and undo it (plan phase 9 over the
// block-resolution plan's phase 8 routes).
//
// SkipPhaseButton is the state block's secondary action in every state but
// running, done and skipped: a reason in a field, then one confirm. A phase with
// dependents gets the D-5 question at skip time — the daemon answers 409
// `dependents-required` listing them, and the operator picks whether they may
// start without it (`release`) or are skipped with it (`skip-too`). A daemon
// without the route answers 404: the control hides itself — for every phase of
// the page, since the route is the daemon's, not the phase's.
//
// ReopenSkippedAction is a skipped phase's one action: a reason, then
// POST …/reopen, which puts it back to Pending.

import { Trans, useLingui } from '@lingui/react/macro';
import { useState, useSyncExternalStore } from 'react';
import { PhaseSkipError, reopenSkippedPhase, skipPhase } from '../../api/phaseState';
import type { PhaseSkipDependents, PhaseSkipRef } from '../../api/types';

/** The daemon's cap on a skip/reopen reason (phaserun, runes). */
export const SKIP_REASON_MAX = 500;

const BTN_QUIET =
  'rounded border border-line px-2.5 py-1 font-mono text-[11px] text-ink-dim hover:border-brand/60 hover:text-ink disabled:opacity-50';
const BTN_PRIMARY =
  'rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:bg-brand/10 disabled:cursor-default disabled:opacity-50';
const INPUT =
  'min-w-[16rem] flex-1 rounded border border-line bg-bg px-2 py-1 text-[12.5px] text-ink outline-none focus:border-brand';

// Whether this daemon serves POST …/skip. Module state: one 404 hides the
// control on every phase, and a remount does not ask again.
let skipUnavailable = false;
const listeners = new Set<() => void>();

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

function setSkipUnavailable(v: boolean): void {
  if (skipUnavailable === v) return;
  skipUnavailable = v;
  for (const fn of listeners) fn();
}

/** Tests only: forget a 404 seen by an earlier test. */
export function resetSkipAvailability(): void {
  setSkipUnavailable(false);
}

function errorText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

/** "#2 Orders, #3 Billing" — the dependents the D-5 question is about. */
function refsText(refs: readonly PhaseSkipRef[]): string {
  return refs.map((r) => `#${String(r.seq)} ${r.name}`.trim()).join(', ');
}

export function SkipPhaseButton({
  taskId,
  phaseId,
  onSkipped,
}: {
  taskId: number;
  phaseId: number;
  /** After the skip (or a refusal that means the state moved): re-read. */
  onSkipped: () => void;
}): JSX.Element | null {
  const { t } = useLingui();
  const unavailable = useSyncExternalStore(subscribe, () => skipUnavailable);
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dependents, setDependents] = useState<readonly PhaseSkipRef[] | null>(null);

  if (unavailable) return null;

  const close = (): void => {
    setOpen(false);
    setReason('');
    setError(null);
    setDependents(null);
  };

  const send = (answer?: PhaseSkipDependents): void => {
    const why = reason.trim();
    if (why === '') return;
    setBusy(true);
    setError(null);
    skipPhase(taskId, phaseId, answer === undefined ? { reason: why } : { reason: why, dependents: answer })
      .then(() => {
        close();
        onSkipped();
      })
      .catch((e: unknown) => {
        if (e instanceof PhaseSkipError && e.unavailable) {
          setSkipUnavailable(true);
          return;
        }
        if (e instanceof PhaseSkipError && e.code === 'dependents-required') {
          setDependents(e.dependents);
          return;
        }
        setError(errorText(e));
        if (e instanceof PhaseSkipError && e.code === 'phase-running') onSkipped();
      })
      .finally(() => setBusy(false));
  };

  const dependentList = dependents === null ? '' : refsText(dependents);

  if (!open) {
    return (
      <button
        type="button"
        onClick={() => setOpen(true)}
        data-tip={t`settle this phase without doing it — the plan goes on; reopen undoes it`}
        className={BTN_QUIET}
      >
        {t`Skip phase`}
      </button>
    );
  }

  return (
    <div role="group" aria-label={t`skip the phase`} className="flex w-full flex-wrap items-center gap-2">
      <input
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        placeholder={t`why the plan no longer needs it (required)`}
        aria-label={t`why the phase is skipped`}
        maxLength={SKIP_REASON_MAX}
        className={INPUT}
      />
      {dependents === null ? (
        <button type="button" disabled={busy || reason.trim() === ''} onClick={() => send()} className={BTN_PRIMARY}>
          {busy ? t`skipping…` : t`Skip the phase`}
        </button>
      ) : (
        <>
          <span className="w-full font-mono text-[11px] text-ink-dim">
            {t`Phases depend on this one: ${dependentList}. What happens to them?`}
          </span>
          <button type="button" disabled={busy} onClick={() => send('release')} className={BTN_PRIMARY}>
            {t`Let them start without it`}
          </button>
          <button type="button" disabled={busy} onClick={() => send('skip-too')} className={BTN_QUIET}>
            {t`Skip them too`}
          </button>
        </>
      )}
      <button type="button" disabled={busy} onClick={close} className="font-mono text-[11px] text-ink-dim hover:text-ink">
        <Trans>Cancel</Trans>
      </button>
      {error !== null && (
        <p role="alert" className="w-full font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </div>
  );
}

/** A skipped phase's one action: say why, then reopen it to Pending. */
export function ReopenSkippedAction({
  taskId,
  phaseId,
  startOpen = false,
  onReopened,
}: {
  taskId: number;
  phaseId: number;
  /** Open straight on the reason field (the ledger's expanded row). */
  startOpen?: boolean;
  onReopened: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [open, setOpen] = useState(startOpen);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const send = (): void => {
    const why = reason.trim();
    if (why === '') return;
    setBusy(true);
    setError(null);
    reopenSkippedPhase(taskId, phaseId, why)
      .then(() => {
        setOpen(false);
        setReason('');
        onReopened();
      })
      .catch((e: unknown) => setError(errorText(e)))
      .finally(() => setBusy(false));
  };

  if (!open) {
    return (
      <button type="button" data-primary="action" onClick={() => setOpen(true)} className={BTN_PRIMARY}>
        {t`Reopen the phase`}
      </button>
    );
  }
  return (
    <div data-primary="action" role="group" aria-label={t`reopen the phase`} className="flex w-full flex-wrap items-center gap-2">
      <input
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        placeholder={t`why it is needed after all (required)`}
        aria-label={t`why the phase is reopened`}
        maxLength={SKIP_REASON_MAX}
        className={INPUT}
      />
      <button type="button" disabled={busy || reason.trim() === ''} onClick={send} className={BTN_PRIMARY}>
        {busy ? t`reopening…` : t`Reopen`}
      </button>
      {!startOpen && (
        <button type="button" disabled={busy} onClick={() => setOpen(false)} className="font-mono text-[11px] text-ink-dim hover:text-ink">
          <Trans>Cancel</Trans>
        </button>
      )}
      {error !== null && (
        <p role="alert" className="w-full font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </div>
  );
}
