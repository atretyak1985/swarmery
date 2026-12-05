// The access-missing blocker's checklist (plan phase 8, SC-16): an access-error
// stop listed what a human has to do — sign in, look at something themself,
// wait for a change request to merge — and the operator does each one and marks
// it here (POST …/decisions/{decisionId}/needs/{index}). The agent never gets
// the operator's credentials: a login command is typed into a NEW terminal at
// the prompt and left for the person to run (TermTab.input — no line ending).
//
// Retry stays disabled, with how many steps are left named next to it, for as
// long as the daemon's next action is restore-access; the mark that closes the
// last step answers the stop and the daemon hands back `retry`, at which point
// PhaseStateBlock renders its ordinary run/retry control instead of this panel.
// "Answer otherwise" reveals the stop's own answers (the caller's slot) for an
// operator who decides not to restore access at all.

import { Trans, useLingui } from '@lingui/react/macro';
import { type ReactNode, useId, useState } from 'react';
import { MarkNeedError, markNeed } from '../../api/phaseState';
import type { PhaseStateNeed, ProviderTerms } from '../../api/types';
import { fmtAgo } from '../../lib/format';
import { safeHref } from '../../lib/safeHref';
import { useWorkspaceTerminalInput } from '../../workspace/ProjectWorkspaceLayout';
import { NEUTRAL_TERMS } from './landingModel';
import { accessStepsLeft, actionLabel, needDoneByText } from './phaseStateCopy';

/** The daemon's cap on an operator-check note (phaserun.MarkNeed). */
export const NOTE_MAX = 4000;

const BTN =
  'rounded border border-line bg-surface px-2.5 py-1 font-mono text-[11px] text-ink-2 hover:border-brand/60 focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50';
const BTN_PRIMARY =
  'rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:bg-brand/10 focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50';

export interface RestoreAccessPanelProps {
  taskId: number;
  phaseId: number;
  decisionId: string;
  /** The agent's own reason for stopping, quoted once; null when it gave none. */
  reason: string | null;
  needs: readonly PhaseStateNeed[];
  terms: ProviderTerms | null;
  /** The stop's own answers, rendered under "Answer otherwise"; null hides the link. */
  answerOtherwise: ReactNode | null;
  /** Re-read the phase state (and whatever else the caller shows) after a mark. */
  onChanged: () => void;
}

export function RestoreAccessPanel({
  taskId,
  phaseId,
  decisionId,
  reason,
  needs,
  terms,
  answerOtherwise,
  onChanged,
}: RestoreAccessPanelProps): JSX.Element {
  const { t } = useLingui();
  const [answering, setAnswering] = useState(false);
  const left = needs.filter((n) => !n.done).length;
  const t2 = terms ?? NEUTRAL_TERMS;

  return (
    <div className="w-full space-y-2" data-testid="restore-access">
      {reason !== null && <blockquote className="border-l-2 border-line pl-2 text-[12.5px] text-ink-dim italic">“{reason}”</blockquote>}
      <p className="font-mono text-[11px] text-ink-dim">
        <Trans>The agent is not given your credentials — you do these steps yourself, and the next run learns the result.</Trans>
      </p>
      <ol aria-label={t`access steps`} className="m-0 list-none space-y-1.5 p-0">
        {needs.map((need) => (
          <NeedRow key={need.index} taskId={taskId} phaseId={phaseId} decisionId={decisionId} need={need} onChanged={onChanged} />
        ))}
      </ol>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          aria-disabled="true"
          onClick={(e) => e.preventDefault()}
          className="cursor-default rounded border border-line px-2.5 py-1 font-mono text-[11px] text-ink-dim opacity-60"
        >
          {actionLabel('retry', t2)}
        </button>
        <span className="font-mono text-[11px] text-ink-dim">{accessStepsLeft(left)}</span>
        {answerOtherwise !== null && (
          <button
            type="button"
            aria-expanded={answering}
            onClick={() => setAnswering((v) => !v)}
            className="ml-auto font-mono text-[11px] text-ink-faint underline hover:text-brand"
          >
            {t`Answer otherwise`}
          </button>
        )}
      </div>
      {answering && answerOtherwise}
    </div>
  );
}

/** One need: its own action while open, who closed it (and when, when known)
 *  once done. The state is said in text, not by color alone. */
function NeedRow({
  taskId,
  phaseId,
  decisionId,
  need,
  onChanged,
}: {
  taskId: number;
  phaseId: number;
  decisionId: string;
  need: PhaseStateNeed;
  onChanged: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const mark = (note?: string): void => {
    setBusy(true);
    setError(null);
    markNeed(taskId, phaseId, decisionId, need.index, note)
      .then(() => onChanged())
      .catch((e: unknown) => {
        if (e instanceof MarkNeedError && e.code === 'decision-closed') {
          // The stop was answered while this step was open (spec "Races"): say
          // so in one sentence and re-read what is true now.
          setError(t`The stop was already answered elsewhere — the phase state has been re-read.`);
          onChanged();
          return;
        }
        if (e instanceof MarkNeedError && e.code === 'note-required') {
          setError(t`Write what you saw before saving.`);
          return;
        }
        if (e instanceof MarkNeedError && e.code === 'phase-running') {
          setError(t`The phase is running — mark this step once its run has finished.`);
          onChanged();
          return;
        }
        setError(e instanceof Error ? e.message : String(e));
      })
      .finally(() => setBusy(false));
  };

  return (
    <li className="rounded-md border border-line bg-bg/40 px-2.5 py-2" data-testid={`need-${String(need.index)}`}>
      <div className="flex flex-wrap items-baseline gap-2">
        <span className={`font-mono text-[11px] ${need.done ? 'text-green' : 'text-ink-faint'}`}>
          {need.done ? `✓ ${t`done`}` : `○ ${t`not done yet`}`}
        </span>
        <span className="text-[12.5px] text-ink">{need.label}</span>
      </div>
      {need.done ? (
        <DoneDetail need={need} />
      ) : need.kind === 'login' ? (
        <LoginActions need={need} busy={busy} onDone={() => mark()} />
      ) : need.kind === 'operator-check' ? (
        <OperatorCheck busy={busy} error={error} onError={setError} onSave={(note) => mark(note)} />
      ) : need.kind === 'external' ? (
        <ExternalActions need={need} busy={busy} onDone={() => mark()} />
      ) : (
        <div className="mt-1.5">
          <button type="button" disabled={busy} onClick={() => mark()} className={BTN}>
            {t`Mark done`}
          </button>
        </div>
      )}
      {error !== null && need.kind !== 'operator-check' && (
        <p role="alert" className="mt-1 font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </li>
  );
}

function DoneDetail({ need }: { need: PhaseStateNeed }): JSX.Element {
  const href = need.kind === 'external' ? safeHref(need.ref) : null;
  return (
    <div className="mt-1 space-y-1 font-mono text-[10.5px] text-ink-dim">
      <div>
        <span>{needDoneByText(need.kind, need.doneBy)}</span>
        {need.doneAt !== undefined && need.doneAt !== '' && <span className="text-ink-faint"> · {fmtAgo(need.doneAt)}</span>}
        {href !== null && (
          <>
            {' · '}
            <a href={href} target="_blank" rel="noreferrer" className="hover:text-brand hover:underline">
              {need.ref} ↗
            </a>
          </>
        )}
      </div>
      {need.note !== undefined && need.note !== '' && (
        <blockquote className="border-l-2 border-line pl-2 font-sans text-[12px] whitespace-pre-wrap text-ink-2">{need.note}</blockquote>
      )}
    </div>
  );
}

function LoginActions({ need, busy, onDone }: { need: PhaseStateNeed; busy: boolean; onDone: () => void }): JSX.Element {
  const { t } = useLingui();
  const openWithInput = useWorkspaceTerminalInput();
  const [copied, setCopied] = useState(false);
  const command = need.command ?? '';
  return (
    <div className="mt-1.5 space-y-1.5">
      {command !== '' && (
        <div className="flex flex-wrap items-center gap-1.5">
          <code className="min-w-0 rounded border border-line bg-bg px-1.5 py-0.5 font-mono text-[11px] break-all text-ink-2">{command}</code>
          <button
            type="button"
            aria-label={t`Copy: ${command}`}
            onClick={() => {
              // navigator.clipboard is undefined on non-secure origins (plain-HTTP
              // LAN) — the command stays visible and selectable either way.
              void navigator.clipboard
                ?.writeText(command)
                .then(() => {
                  setCopied(true);
                  setTimeout(() => setCopied(false), 1500);
                })
                .catch(() => undefined);
            }}
            className={BTN}
          >
            {copied ? t`Copied` : t`Copy`}
          </button>
          {openWithInput !== null && (
            <button
              type="button"
              data-tip={t`Opens a new terminal with the command typed — you press Enter`}
              onClick={() => openWithInput(command)}
              className={BTN}
            >
              {t`Open in terminal`}
            </button>
          )}
        </div>
      )}
      <button type="button" disabled={busy} onClick={onDone} className={BTN_PRIMARY}>
        {busy ? t`saving…` : t`Done, I signed in`}
      </button>
    </div>
  );
}

function OperatorCheck({
  busy,
  error,
  onError,
  onSave,
}: {
  busy: boolean;
  error: string | null;
  onError: (msg: string | null) => void;
  onSave: (note: string) => void;
}): JSX.Element {
  const { t } = useLingui();
  const id = useId();
  const [note, setNote] = useState('');
  const save = (): void => {
    const trimmed = note.trim();
    // Empty is refused here, before anything is sent — the daemon would answer
    // 400 note-required anyway.
    if (trimmed === '') {
      onError(t`Write what you saw before saving.`);
      return;
    }
    onSave(trimmed);
  };
  return (
    <div className="mt-1.5 space-y-1.5">
      <label htmlFor={`${id}-note`} className="block font-mono text-[10.5px] text-ink-dim">
        <Trans>What you saw</Trans>
      </label>
      <textarea
        id={`${id}-note`}
        value={note}
        maxLength={NOTE_MAX}
        required
        rows={3}
        aria-invalid={error !== null}
        aria-describedby={error !== null ? `${id}-err` : undefined}
        onChange={(e) => {
          setNote(e.target.value);
          if (error !== null) onError(null);
        }}
        className="w-full rounded border border-line bg-bg px-2 py-1.5 text-[12px] text-ink focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand"
      />
      {error !== null && (
        <p id={`${id}-err`} role="alert" className="font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
      <div className="flex items-center gap-2">
        <button type="button" disabled={busy} onClick={save} className={BTN_PRIMARY}>
          {busy ? t`saving…` : t`Save the result`}
        </button>
        <span className="font-mono text-[10px] text-ink-faint">
          {note.length}/{NOTE_MAX}
        </span>
      </div>
    </div>
  );
}

function ExternalActions({ need, busy, onDone }: { need: PhaseStateNeed; busy: boolean; onDone: () => void }): JSX.Element {
  const { t } = useLingui();
  const href = safeHref(need.ref);
  return (
    <div className="mt-1.5 flex flex-wrap items-center gap-2">
      {href !== null && (
        <a href={href} target="_blank" rel="noreferrer" className="font-mono text-[11px] text-brand hover:underline">
          {need.ref} ↗
        </a>
      )}
      <span className="font-mono text-[11px] text-ink-dim">{t`Waiting for the merge`}</span>
      <button type="button" disabled={busy} onClick={onDone} className={BTN}>
        {busy ? t`saving…` : t`Already merged`}
      </button>
    </div>
  );
}
